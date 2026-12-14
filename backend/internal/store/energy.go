package store

import (
	"context"
	"fmt"
	"time"
)

func (s *Store) BatteryRangeHistory(
	ctx context.Context,
	carID int,
	startDate string,
	endDate string,
	maxPoints int,
) (BatteryRangeHistory, error) {
	start, err := time.ParseInLocation("2006-01-02", startDate, s.loc)
	if err != nil {
		return BatteryRangeHistory{}, err
	}
	end, err := time.ParseInLocation("2006-01-02", endDate, s.loc)
	if err != nil {
		return BatteryRangeHistory{}, err
	}
	if start.After(end) {
		return BatteryRangeHistory{}, fmt.Errorf("start date after end date")
	}
	if maxPoints < 2 {
		maxPoints = 240
	}

	rows, err := s.pool.Query(ctx, `
		WITH sampled AS (
			SELECT
				date,
				battery_level,
				usable_battery_level,
				coalesce(
					rated_battery_range_km,
					ideal_battery_range_km
				)::float8 AS range_km,
				row_number() OVER (ORDER BY date) AS rn,
				(count(*) OVER ())::int AS total
			FROM positions
			WHERE car_id = $1
			  AND date >= $2
			  AND date < $3
			  AND battery_level IS NOT NULL
			  AND coalesce(
				rated_battery_range_km,
				ideal_battery_range_km
			  ) IS NOT NULL
		)
		SELECT date, battery_level, usable_battery_level, range_km, total
		FROM sampled
		WHERE
			total <= $4
			OR rn = 1
			OR rn = total
			OR (rn - 1) % GREATEST(ceil(total::numeric / $4)::int, 1) = 0
		ORDER BY date`,
		carID,
		start.UTC(),
		end.AddDate(0, 0, 1).UTC(),
		maxPoints,
	)
	if err != nil {
		return BatteryRangeHistory{}, err
	}
	defer rows.Close()

	points := make([]BatteryRangePoint, 0, maxPoints)
	totalPoints := 0
	for rows.Next() {
		var (
			point BatteryRangePoint
			at    time.Time
			total int
		)
		if err := rows.Scan(
			&at,
			&point.BatteryLevel,
			&point.UsableBatteryLevel,
			&point.RangeKM,
			&total,
		); err != nil {
			return BatteryRangeHistory{}, err
		}
		point.At = normalizeTime(at)
		points = append(points, point)
		totalPoints = total
	}
	if err := rows.Err(); err != nil {
		return BatteryRangeHistory{}, err
	}

	return BatteryRangeHistory{
		Start:       startDate,
		End:         endDate,
		Points:      points,
		PointCount:  len(points),
		TotalPoints: totalPoints,
		Downsampled: totalPoints > len(points),
	}, nil
}
