package store

import (
	"context"
	"time"
)

type activityInterval struct {
	kind  string
	start time.Time
	end   time.Time
}

func (s *Store) VehicleActivity(
	ctx context.Context,
	carID int,
	hours int,
) (VehicleActivity, error) {
	if hours < 1 {
		hours = 24
	}
	if hours > 72 {
		hours = 72
	}

	end := normalizeTime(time.Now())
	start := end.Add(-time.Duration(hours) * time.Hour)

	rows, err := s.pool.Query(ctx, `
		SELECT kind, started_at, ended_at
		FROM (
			SELECT
				'drive'::text AS kind,
				greatest(d.start_date, $2::timestamptz) AS started_at,
				least(
					coalesce(d.end_date, $3::timestamptz),
					$3::timestamptz
				) AS ended_at
			FROM drives d
			WHERE d.car_id = $1
			  AND d.start_date < $3
			  AND coalesce(d.end_date, $3) > $2
			UNION ALL
			SELECT
				'charge'::text AS kind,
				greatest(cp.start_date, $2::timestamptz) AS started_at,
				least(
					coalesce(cp.end_date, $3::timestamptz),
					$3::timestamptz
				) AS ended_at
			FROM charging_processes cp
			WHERE cp.car_id = $1
			  AND cp.start_date < $3
			  AND coalesce(cp.end_date, $3) > $2
		) activity
		WHERE ended_at > started_at
		ORDER BY
			started_at,
			CASE kind WHEN 'charge' THEN 0 ELSE 1 END`,
		carID,
		start,
		end,
	)
	if err != nil {
		return VehicleActivity{}, err
	}
	defer rows.Close()

	intervals := make([]activityInterval, 0, 16)
	for rows.Next() {
		var (
			interval activityInterval
			started  time.Time
			ended    time.Time
		)
		if err := rows.Scan(&interval.kind, &started, &ended); err != nil {
			return VehicleActivity{}, err
		}
		interval.start = normalizeTime(started)
		interval.end = normalizeTime(ended)
		intervals = append(intervals, interval)
	}
	if err := rows.Err(); err != nil {
		return VehicleActivity{}, err
	}

	return buildVehicleActivity(intervals, start, end), nil
}

func buildVehicleActivity(
	intervals []activityInterval,
	start time.Time,
	end time.Time,
) VehicleActivity {
	result := VehicleActivity{
		StartDate: start,
		EndDate:   end,
		Segments:  make([]ActivitySegment, 0, len(intervals)*2+1),
	}
	if !end.After(start) {
		return result
	}

	cursor := start
	appendSegment := func(kind string, segmentStart, segmentEnd time.Time) {
		if !segmentEnd.After(segmentStart) {
			return
		}
		seconds := int64(segmentEnd.Sub(segmentStart) / time.Second)
		if seconds < 1 {
			return
		}
		last := len(result.Segments) - 1
		if last >= 0 &&
			result.Segments[last].Kind == kind &&
			result.Segments[last].EndDate.Equal(segmentStart) {
			result.Segments[last].EndDate = segmentEnd
			result.Segments[last].DurationSeconds += seconds
			return
		}
		result.Segments = append(result.Segments, ActivitySegment{
			Kind:            kind,
			StartDate:       segmentStart,
			EndDate:         segmentEnd,
			DurationSeconds: seconds,
		})
	}

	for _, interval := range intervals {
		if interval.start.After(end) {
			break
		}
		if interval.start.After(cursor) {
			appendSegment("park", cursor, interval.start)
		}
		segmentStart := interval.start
		if segmentStart.Before(cursor) {
			segmentStart = cursor
		}
		segmentEnd := interval.end
		if segmentEnd.After(end) {
			segmentEnd = end
		}
		if segmentEnd.After(segmentStart) {
			kind := interval.kind
			if kind != "drive" && kind != "charge" {
				kind = "park"
			}
			appendSegment(kind, segmentStart, segmentEnd)
			cursor = segmentEnd
		}
	}
	if cursor.Before(end) {
		appendSegment("park", cursor, end)
	}

	for _, segment := range result.Segments {
		result.DurationSeconds += segment.DurationSeconds
		switch segment.Kind {
		case "drive":
			result.DrivingSeconds += segment.DurationSeconds
		case "charge":
			result.ChargingSeconds += segment.DurationSeconds
		default:
			result.ParkedSeconds += segment.DurationSeconds
		}
	}
	return result
}
