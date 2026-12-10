package store

import (
	"context"
	"fmt"
	"time"
)

const driveSelect = `
	SELECT
		d.id,
		d.start_date,
		d.end_date,
		d.distance,
		d.duration_min,
		d.speed_max,
		sa.display_name,
		ea.display_name,
		sp.latitude::float8,
		sp.longitude::float8,
		ep.latitude::float8,
		ep.longitude::float8
	FROM drives d
	LEFT JOIN addresses sa ON sa.id = d.start_address_id
	LEFT JOIN addresses ea ON ea.id = d.end_address_id
	LEFT JOIN positions sp ON sp.id = d.start_position_id
	LEFT JOIN positions ep ON ep.id = d.end_position_id`

func scanDrive(row scanner) (DriveSummary, error) {
	var (
		drive     DriveSummary
		startDate time.Time
		endDate   *time.Time
	)
	err := row.Scan(
		&drive.ID,
		&startDate,
		&endDate,
		&drive.DistanceKM,
		&drive.DurationMin,
		&drive.SpeedMaxKMH,
		&drive.StartAddress,
		&drive.EndAddress,
		&drive.StartLatitude,
		&drive.StartLongitude,
		&drive.EndLatitude,
		&drive.EndLongitude,
	)
	if err != nil {
		return DriveSummary{}, err
	}

	drive.StartDate = normalizeTime(startDate)
	drive.EndDate = normalizeTimePtr(endDate)
	return drive, nil
}

func (s *Store) ListDrives(
	ctx context.Context,
	carID int,
	startDate,
	endDate string,
	limit,
	offset int,
) (DrivePage, error) {
	where := "d.car_id = $1"
	args := []any{carID}
	if startDate != "" {
		day, err := time.ParseInLocation("2006-01-02", startDate, s.loc)
		if err != nil {
			return DrivePage{}, err
		}
		where += fmt.Sprintf(" AND d.start_date >= $%d", len(args)+1)
		args = append(args, day.UTC())
	}
	if endDate != "" {
		day, err := time.ParseInLocation("2006-01-02", endDate, s.loc)
		if err != nil {
			return DrivePage{}, err
		}
		where += fmt.Sprintf(" AND d.start_date < $%d", len(args)+1)
		args = append(args, day.AddDate(0, 0, 1).UTC())
	}

	var (
		total            int
		totalDistanceKM  float64
		totalDurationMin int64
		activeDays       int
	)
	if err := s.pool.QueryRow(
		ctx,
		`SELECT
			count(*),
			coalesce(sum(d.distance), 0)::float8,
			coalesce(sum(d.duration_min), 0)::bigint,
			count(DISTINCT ((d.start_date AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Shanghai')::date)
		FROM drives d
		WHERE `+where,
		args...,
	).Scan(&total, &totalDistanceKM, &totalDurationMin, &activeDays); err != nil {
		return DrivePage{}, err
	}

	limitIndex := len(args) + 1
	offsetIndex := len(args) + 2
	listArgs := append(append([]any{}, args...), limit, offset)
	query := fmt.Sprintf(`%s
		WHERE %s
		ORDER BY d.start_date DESC, d.id DESC
		LIMIT $%d OFFSET $%d`,
		driveSelect,
		where,
		limitIndex,
		offsetIndex,
	)
	rows, err := s.pool.Query(ctx, query, listArgs...)
	if err != nil {
		return DrivePage{}, err
	}
	defer rows.Close()

	items := make([]DriveSummary, 0, limit)
	for rows.Next() {
		drive, err := scanDrive(rows)
		if err != nil {
			return DrivePage{}, err
		}
		items = append(items, drive)
	}
	if err := rows.Err(); err != nil {
		return DrivePage{}, err
	}

	return DrivePage{
		Items:            items,
		Total:            total,
		TotalDistanceKM:  totalDistanceKM,
		TotalDurationMin: totalDurationMin,
		ActiveDays:       activeDays,
		Limit:            limit,
		Offset:           offset,
		HasMore:          offset+len(items) < total,
	}, nil
}

func (s *Store) LastDriveEnd(ctx context.Context, carID int) (*time.Time, error) {
	var endDate time.Time
	err := s.pool.QueryRow(ctx, `
		SELECT end_date
		FROM drives
		WHERE car_id = $1 AND end_date IS NOT NULL
		ORDER BY end_date DESC
		LIMIT 1`, carID).Scan(&endDate)
	if isNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	normalized := normalizeTime(endDate)
	return &normalized, nil
}

func (s *Store) DriveByID(ctx context.Context, driveID int) (DriveDetail, error) {
	drive, err := scanDrive(s.pool.QueryRow(ctx, driveSelect+` WHERE d.id = $1`, driveID))
	if isNotFound(err) {
		return DriveDetail{}, ErrNotFound
	}
	if err != nil {
		return DriveDetail{}, err
	}

	points, err := s.drivePoints(ctx, driveID, 400)
	if err != nil {
		return DriveDetail{}, err
	}

	return DriveDetail{Drive: drive, Points: points}, nil
}

func (s *Store) Tracks(
	ctx context.Context,
	carID int,
	startDate string,
	endDate string,
	maxDrives int,
	maxPointsPerDrive int,
) (TrackRange, error) {
	start, err := time.ParseInLocation("2006-01-02", startDate, s.loc)
	if err != nil {
		return TrackRange{}, err
	}
	end, err := time.ParseInLocation("2006-01-02", endDate, s.loc)
	if err != nil {
		return TrackRange{}, err
	}
	if start.After(end) {
		return TrackRange{}, fmt.Errorf("start date after end date")
	}
	if maxDrives < 1 {
		maxDrives = 80
	}
	if maxPointsPerDrive < 1 {
		maxPointsPerDrive = 64
	}

	rows, err := s.pool.Query(ctx, `
		WITH range_drives AS (
			SELECT id, start_date, end_date, distance, duration_min
			FROM drives
			WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
			ORDER BY start_date DESC, id DESC
			LIMIT $4
		), sampled AS (
			SELECT
				d.id AS drive_id,
				d.start_date,
				d.end_date,
				d.distance,
				d.duration_min,
				p.date AS at,
				p.latitude::float8 AS latitude,
				p.longitude::float8 AS longitude,
				p.speed,
				p.battery_level,
				p.power,
				row_number() OVER (PARTITION BY d.id ORDER BY p.date) AS rn,
				count(*) OVER (PARTITION BY d.id) AS total
			FROM range_drives d
			JOIN positions p ON p.drive_id = d.id
		)
		SELECT
			drive_id,
			start_date,
			end_date,
			distance,
			duration_min,
			at,
			latitude,
			longitude,
			speed,
			battery_level,
			power
		FROM sampled
		WHERE
			total <= $5
			OR rn = 1
			OR rn = total
			OR (rn - 1) % GREATEST(ceil(total::numeric / $5)::int, 1) = 0
		ORDER BY start_date DESC, drive_id DESC, at`,
		carID,
		start.UTC(),
		end.AddDate(0, 0, 1).UTC(),
		maxDrives+1,
		maxPointsPerDrive,
	)
	if err != nil {
		return TrackRange{}, err
	}
	defer rows.Close()

	tracks := make([]TrackSegment, 0, maxDrives+1)
	indexByDrive := make(map[int]int)
	for rows.Next() {
		var (
			driveID     int
			startDate   time.Time
			endDate     *time.Time
			distance    *float64
			durationMin *int
			at          time.Time
			latitude    float64
			longitude   float64
			speed       *int
			battery     *int
			power       *int
		)
		if err := rows.Scan(
			&driveID,
			&startDate,
			&endDate,
			&distance,
			&durationMin,
			&at,
			&latitude,
			&longitude,
			&speed,
			&battery,
			&power,
		); err != nil {
			return TrackRange{}, err
		}

		index, ok := indexByDrive[driveID]
		if !ok {
			index = len(tracks)
			indexByDrive[driveID] = index
			tracks = append(tracks, TrackSegment{
				DriveID:     driveID,
				StartDate:   normalizeTime(startDate),
				EndDate:     normalizeTimePtr(endDate),
				DistanceKM:  distance,
				DurationMin: durationMin,
				Points:      make([]DrivePoint, 0, maxPointsPerDrive+1),
			})
		}
		tracks[index].Points = append(tracks[index].Points, DrivePoint{
			At:           normalizeTime(at),
			Latitude:     latitude,
			Longitude:    longitude,
			SpeedKMH:     speed,
			BatteryLevel: battery,
			PowerKW:      power,
		})
	}
	if err := rows.Err(); err != nil {
		return TrackRange{}, err
	}

	truncated := len(tracks) > maxDrives
	if truncated {
		tracks = tracks[:maxDrives]
	}
	pointCount := 0
	for _, track := range tracks {
		pointCount += len(track.Points)
	}

	return TrackRange{
		Start:      startDate,
		End:        endDate,
		Drives:     tracks,
		PointCount: pointCount,
		Truncated:  truncated,
	}, nil
}

func (s *Store) drivePoints(ctx context.Context, driveID, maxPoints int) ([]DrivePoint, error) {
	rows, err := s.pool.Query(ctx, `
		WITH sampled AS (
			SELECT
				date,
				latitude::float8 AS latitude,
				longitude::float8 AS longitude,
				speed,
				battery_level,
				power,
				row_number() OVER (ORDER BY date) AS rn,
				count(*) OVER () AS total
			FROM positions
			WHERE drive_id = $1
		)
		SELECT date, latitude, longitude, speed, battery_level, power
		FROM sampled
		WHERE
			total <= $2
			OR rn = 1
			OR rn = total
			OR (rn - 1) % GREATEST(ceil(total::numeric / $2)::int, 1) = 0
		ORDER BY date`, driveID, maxPoints)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	points := make([]DrivePoint, 0, maxPoints+1)
	for rows.Next() {
		var (
			point DrivePoint
			at    time.Time
		)
		if err := rows.Scan(
			&at,
			&point.Latitude,
			&point.Longitude,
			&point.SpeedKMH,
			&point.BatteryLevel,
			&point.PowerKW,
		); err != nil {
			return nil, err
		}
		point.At = normalizeTime(at)
		points = append(points, point)
	}
	return points, rows.Err()
}
