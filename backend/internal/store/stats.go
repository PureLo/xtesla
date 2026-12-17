package store

import (
	"context"
	"sort"
	"time"
)

func (s *Store) MonthlyStats(ctx context.Context, carID, months int) (Stats, error) {
	if months < 1 {
		months = 6
	}
	if months > 24 {
		months = 24
	}

	now := time.Now().In(s.loc)
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, s.loc).AddDate(0, -(months - 1), 0)

	rows, err := s.pool.Query(ctx, `
		SELECT
			to_char((start_date AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM'),
			count(*),
			coalesce(sum(distance), 0),
			coalesce(sum(duration_min), 0)
		FROM drives
		WHERE car_id = $1 AND start_date >= $2
		GROUP BY 1`, carID, first.UTC())
	if err != nil {
		return Stats{}, err
	}
	defer rows.Close()

	type row struct {
		drives      int
		distanceKM  float64
		durationMin int64
	}
	byMonth := make(map[string]row, months)
	for rows.Next() {
		var (
			month string
			value row
		)
		if err := rows.Scan(&month, &value.drives, &value.distanceKM, &value.durationMin); err != nil {
			return Stats{}, err
		}
		byMonth[month] = value
	}
	if err := rows.Err(); err != nil {
		return Stats{}, err
	}

	rangeByDay, err := s.dailyRangeStats(
		ctx,
		carID,
		first,
		first.AddDate(0, months, 0),
	)
	if err != nil {
		return Stats{}, err
	}
	energyRate, err := s.driveEnergyRateKWhPerKM(ctx, carID)
	if err != nil {
		return Stats{}, err
	}

	result := Stats{Months: make([]MonthStat, 0, months)}
	for i := 0; i < months; i++ {
		month := first.AddDate(0, i, 0).Format("2006-01")
		value := byMonth[month]
		monthRange := summarizeRangeStats(rangeByDay, month)
		monthEnergy := energyFromRange(monthRange.DriveRangeLossKM, energyRate)
		result.Months = append(result.Months, MonthStat{
			Month:                     month,
			Drives:                    value.drives,
			DistanceKM:                value.distanceKM,
			DurationMin:               value.durationMin,
			EnergyConsumedKWh:         monthEnergy,
			AvgConsumptionKWhPer100KM: averageEnergyConsumption(monthEnergy, value.distanceKM),
		})
		result.Totals.Drives += value.drives
		result.Totals.DistanceKM += value.distanceKM
		result.Totals.DurationMin += value.durationMin
	}
	totalRange := summarizeRangeStats(rangeByDay, "")
	totalEnergy := energyFromRange(totalRange.DriveRangeLossKM, energyRate)
	result.Totals.EnergyConsumedKWh = totalEnergy
	result.Totals.AvgConsumptionKWhPer100KM = averageEnergyConsumption(
		totalEnergy,
		result.Totals.DistanceKM,
	)

	return result, nil
}

func (s *Store) CalendarStats(ctx context.Context, carID, year, month int) (CalendarStats, error) {
	now := time.Now().In(s.loc)
	if year < 2000 || year > 2100 {
		year = now.Year()
	}
	if month < 1 || month > 12 {
		month = int(now.Month())
	}

	result := CalendarStats{
		Year:  year,
		Month: month,
		Years: make([]int, 0, 4),
		Days:  make([]CalendarDay, 0, 31),
	}

	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT extract(year FROM (started_at AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Shanghai')::int
		FROM (
			SELECT start_date AS started_at FROM drives WHERE car_id = $1
			UNION ALL
			SELECT start_date AS started_at FROM charging_processes WHERE car_id = $1
		) activity
		ORDER BY 1 DESC`, carID)
	if err != nil {
		return CalendarStats{}, err
	}
	yearSet := map[int]bool{now.Year(): true, year: true}
	for rows.Next() {
		var value int
		if err := rows.Scan(&value); err != nil {
			rows.Close()
			return CalendarStats{}, err
		}
		yearSet[value] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CalendarStats{}, err
	}
	rows.Close()
	for value := range yearSet {
		result.Years = append(result.Years, value)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(result.Years)))

	yearStartLocal := time.Date(year, time.January, 1, 0, 0, 0, 0, s.loc)
	yearEndLocal := yearStartLocal.AddDate(1, 0, 0)
	rangeByDay, err := s.dailyRangeStats(ctx, carID, yearStartLocal, yearEndLocal)
	if err != nil {
		return CalendarStats{}, err
	}
	energyRate, err := s.driveEnergyRateKWhPerKM(ctx, carID)
	if err != nil {
		return CalendarStats{}, err
	}
	yearRange := summarizeRangeStats(rangeByDay, "")
	result.YearTotals.DriveRangeLossKM = yearRange.DriveRangeLossKM
	result.YearTotals.ChargeRangeGainKM = yearRange.ChargeRangeGainKM
	result.YearTotals.ParkedRangeLossKM = yearRange.ParkedRangeLossKM
	result.YearTotals.EnergyConsumedKWh = energyFromRange(
		yearRange.DriveRangeLossKM,
		energyRate,
	)

	if err := s.pool.QueryRow(ctx, `
		SELECT count(*), coalesce(sum(distance), 0), coalesce(sum(duration_min), 0)
		FROM drives
		WHERE car_id = $1 AND start_date >= $2 AND start_date < $3`,
		carID, yearStartLocal.UTC(), yearEndLocal.UTC()).Scan(
		&result.YearTotals.Drives,
		&result.YearTotals.DistanceKM,
		&result.YearTotals.DurationMin,
	); err != nil {
		return CalendarStats{}, err
	}
	result.YearTotals.AvgConsumptionKWhPer100KM = averageEnergyConsumption(
		result.YearTotals.EnergyConsumedKWh,
		result.YearTotals.DistanceKM,
	)

	if err := s.pool.QueryRow(ctx, `
		SELECT
			count(*),
			coalesce(sum(coalesce(
				duration_min,
				greatest(0, floor(extract(epoch FROM (now() - start_date)) / 60))
			)), 0)::bigint
		FROM charging_processes
		WHERE car_id = $1 AND start_date >= $2 AND start_date < $3`,
		carID, yearStartLocal.UTC(), yearEndLocal.UTC()).Scan(
		&result.YearTotals.Charges,
		&result.YearTotals.ChargeDurationMin,
	); err != nil {
		return CalendarStats{}, err
	}
	result.YearTotals.ParkedDurationMin = parkedDurationMinutes(
		yearStartLocal,
		yearEndLocal,
		now,
		result.YearTotals.DurationMin+result.YearTotals.ChargeDurationMin,
	)

	yearRows, err := s.pool.Query(ctx, `
		SELECT
			to_char((start_date AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM'),
			count(*),
			coalesce(sum(distance), 0),
			coalesce(sum(duration_min), 0)
		FROM drives
		WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
		GROUP BY 1`,
		carID, yearStartLocal.UTC(), yearEndLocal.UTC())
	if err != nil {
		return CalendarStats{}, err
	}

	monthsByKey := make(map[string]MonthStat, 12)
	for yearRows.Next() {
		var item MonthStat
		if err := yearRows.Scan(
			&item.Month,
			&item.Drives,
			&item.DistanceKM,
			&item.DurationMin,
		); err != nil {
			yearRows.Close()
			return CalendarStats{}, err
		}
		monthsByKey[item.Month] = item
	}
	if err := yearRows.Err(); err != nil {
		yearRows.Close()
		return CalendarStats{}, err
	}
	yearRows.Close()

	chargeYearRows, err := s.pool.Query(ctx, `
		SELECT
			to_char((start_date AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM'),
			count(*),
			coalesce(sum(coalesce(
				duration_min,
				greatest(0, floor(extract(epoch FROM (now() - start_date)) / 60))
			)), 0)::bigint
		FROM charging_processes
		WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
		GROUP BY 1`,
		carID, yearStartLocal.UTC(), yearEndLocal.UTC())
	if err != nil {
		return CalendarStats{}, err
	}

	type chargeStat struct {
		charges     int
		durationMin int64
	}
	chargesByMonth := make(map[string]chargeStat, 12)
	for chargeYearRows.Next() {
		var (
			month string
			item  chargeStat
		)
		if err := chargeYearRows.Scan(&month, &item.charges, &item.durationMin); err != nil {
			chargeYearRows.Close()
			return CalendarStats{}, err
		}
		chargesByMonth[month] = item
	}
	if err := chargeYearRows.Err(); err != nil {
		chargeYearRows.Close()
		return CalendarStats{}, err
	}
	chargeYearRows.Close()

	result.Months = make([]MonthStat, 0, 12)
	for index := 0; index < 12; index++ {
		monthStart := time.Date(year, time.Month(index+1), 1, 0, 0, 0, 0, s.loc)
		monthEnd := monthStart.AddDate(0, 1, 0)
		key := monthStart.Format("2006-01")
		item, ok := monthsByKey[key]
		if !ok {
			item = MonthStat{Month: key}
		}
		charge := chargesByMonth[key]
		monthRange := summarizeRangeStats(rangeByDay, key)
		monthEnergy := energyFromRange(monthRange.DriveRangeLossKM, energyRate)
		item.Charges = charge.charges
		item.ChargeDurationMin = charge.durationMin
		item.DriveRangeLossKM = monthRange.DriveRangeLossKM
		item.ChargeRangeGainKM = monthRange.ChargeRangeGainKM
		item.ParkedRangeLossKM = monthRange.ParkedRangeLossKM
		item.EnergyConsumedKWh = monthEnergy
		item.AvgConsumptionKWhPer100KM = averageEnergyConsumption(
			monthEnergy,
			item.DistanceKM,
		)
		item.ParkedDurationMin = parkedDurationMinutes(
			monthStart,
			monthEnd,
			now,
			item.DurationMin+item.ChargeDurationMin,
		)
		result.Months = append(result.Months, item)
	}

	monthStartLocal := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, s.loc)
	monthEndLocal := monthStartLocal.AddDate(0, 1, 0)
	daysByDate := make(map[string]*CalendarDay, 31)
	dayRows, err := s.pool.Query(ctx, `
		SELECT
			to_char((start_date AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD'),
			count(*),
			coalesce(sum(distance), 0),
			coalesce(sum(duration_min), 0)
		FROM drives
		WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
		GROUP BY 1
		ORDER BY 1`, carID, monthStartLocal.UTC(), monthEndLocal.UTC())
	if err != nil {
		return CalendarStats{}, err
	}

	for dayRows.Next() {
		var (
			date        string
			drives      int
			distanceKM  float64
			durationMin int64
		)
		if err := dayRows.Scan(&date, &drives, &distanceKM, &durationMin); err != nil {
			dayRows.Close()
			return CalendarStats{}, err
		}
		day := daysByDate[date]
		if day == nil {
			day = &CalendarDay{Date: date}
			daysByDate[date] = day
		}
		day.Drives = drives
		day.DistanceKM = distanceKM
		day.DurationMin = durationMin
	}
	if err := dayRows.Err(); err != nil {
		dayRows.Close()
		return CalendarStats{}, err
	}
	dayRows.Close()

	chargeDayRows, err := s.pool.Query(ctx, `
		SELECT
			to_char((start_date AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD'),
			count(*),
			coalesce(sum(coalesce(
				duration_min,
				greatest(0, floor(extract(epoch FROM (now() - start_date)) / 60))
			)), 0)::bigint
		FROM charging_processes
		WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
		GROUP BY 1
		ORDER BY 1`, carID, monthStartLocal.UTC(), monthEndLocal.UTC())
	if err != nil {
		return CalendarStats{}, err
	}

	for chargeDayRows.Next() {
		var (
			date        string
			charges     int
			durationMin int64
		)
		if err := chargeDayRows.Scan(&date, &charges, &durationMin); err != nil {
			chargeDayRows.Close()
			return CalendarStats{}, err
		}
		day := daysByDate[date]
		if day == nil {
			day = &CalendarDay{Date: date}
			daysByDate[date] = day
		}
		day.Charges = charges
		day.ChargeDurationMin = durationMin
	}
	if err := chargeDayRows.Err(); err != nil {
		chargeDayRows.Close()
		return CalendarStats{}, err
	}
	chargeDayRows.Close()

	includeRangeOnlyDays(daysByDate, rangeByDay, monthStartLocal.Format("2006-01"))

	dates := make([]string, 0, len(daysByDate))
	for date := range daysByDate {
		dates = append(dates, date)
	}
	sort.Strings(dates)

	for _, date := range dates {
		day := daysByDate[date]
		dayRange := rangeByDay[date]
		day.DriveRangeLossKM = dayRange.DriveRangeLossKM
		day.ChargeRangeGainKM = dayRange.ChargeRangeGainKM
		day.ParkedRangeLossKM = dayRange.ParkedRangeLossKM
		day.EnergyConsumedKWh = energyFromRange(
			dayRange.DriveRangeLossKM,
			energyRate,
		)
		day.AvgConsumptionKWhPer100KM = averageEnergyConsumption(
			day.EnergyConsumedKWh,
			day.DistanceKM,
		)
		dayStart, err := time.ParseInLocation("2006-01-02", date, s.loc)
		if err != nil {
			continue
		}
		day.ParkedDurationMin = parkedDurationMinutes(
			dayStart,
			dayStart.AddDate(0, 0, 1),
			now,
			day.DurationMin+day.ChargeDurationMin,
		)
		result.Days = append(result.Days, *day)
		result.MonthTotals.Drives += day.Drives
		result.MonthTotals.DistanceKM += day.DistanceKM
		result.MonthTotals.DurationMin += day.DurationMin
		result.MonthTotals.Charges += day.Charges
		result.MonthTotals.ChargeDurationMin += day.ChargeDurationMin
	}
	monthRange := summarizeRangeStats(rangeByDay, monthStartLocal.Format("2006-01"))
	monthEnergy := energyFromRange(
		monthRange.DriveRangeLossKM,
		energyRate,
	)
	result.MonthTotals.DriveRangeLossKM = monthRange.DriveRangeLossKM
	result.MonthTotals.ChargeRangeGainKM = monthRange.ChargeRangeGainKM
	result.MonthTotals.ParkedRangeLossKM = monthRange.ParkedRangeLossKM
	result.MonthTotals.EnergyConsumedKWh = monthEnergy
	result.MonthTotals.AvgConsumptionKWhPer100KM = averageEnergyConsumption(
		monthEnergy,
		result.MonthTotals.DistanceKM,
	)
	result.MonthTotals.ParkedDurationMin = parkedDurationMinutes(
		monthStartLocal,
		monthEndLocal,
		now,
		result.MonthTotals.DurationMin+result.MonthTotals.ChargeDurationMin,
	)

	return result, nil
}

func (s *Store) driveEnergyRateKWhPerKM(
	ctx context.Context,
	carID int,
) (float64, error) {
	var rate float64
	err := s.pool.QueryRow(ctx, `
		SELECT coalesce(
			(
				SELECT
					sum(charge_energy_added)::float8
					/ nullif(sum(range_gain_km), 0)::float8
				FROM (
					SELECT
						charge_energy_added::float8,
						(
							coalesce(end_ideal_range_km, end_rated_range_km)
							- coalesce(start_ideal_range_km, start_rated_range_km)
						)::float8 AS range_gain_km
					FROM charging_processes
					WHERE car_id = $1
					  AND charge_energy_added IS NOT NULL
					  AND charge_energy_added > 0
					  AND coalesce(start_ideal_range_km, start_rated_range_km) IS NOT NULL
					  AND coalesce(end_ideal_range_km, end_rated_range_km) IS NOT NULL
				) samples
				WHERE range_gain_km > 20
			),
			(SELECT efficiency::float8 FROM cars WHERE id = $1),
			0
		)`, carID).Scan(&rate)
	if err != nil {
		return 0, err
	}
	if rate < 0 {
		return 0, nil
	}
	return rate, nil
}

func energyFromRange(rangeLossKM, rateKWhPerKM float64) float64 {
	if rangeLossKM <= 0 || rateKWhPerKM <= 0 {
		return 0
	}
	return rangeLossKM * rateKWhPerKM
}

func averageEnergyConsumption(energyKWh, distanceKM float64) *float64 {
	if energyKWh <= 0 || distanceKM <= 0 {
		return nil
	}
	value := (energyKWh / distanceKM) * 100
	return &value
}

func includeRangeOnlyDays(
	daysByDate map[string]*CalendarDay,
	rangeByDay map[string]dailyRangeStats,
	prefix string,
) {
	for date, stats := range rangeByDay {
		if prefix != "" && (len(date) < len(prefix) || date[:len(prefix)] != prefix) {
			continue
		}
		if stats.DriveRangeLossKM == 0 &&
			stats.ChargeRangeGainKM == 0 &&
			stats.ParkedRangeLossKM == 0 {
			continue
		}
		if daysByDate[date] == nil {
			daysByDate[date] = &CalendarDay{Date: date}
		}
	}
}

type dailyRangeStats struct {
	DriveRangeLossKM  float64
	ChargeRangeGainKM float64
	ParkedRangeLossKM float64
}

func (s *Store) dailyRangeStats(
	ctx context.Context,
	carID int,
	startLocal time.Time,
	endLocal time.Time,
) (map[string]dailyRangeStats, error) {
	rows, err := s.pool.Query(ctx, `
		WITH day_bounds AS (
			SELECT
				series.day::date AS day,
				(
					(series.day::timestamp AT TIME ZONE 'Asia/Shanghai')
					AT TIME ZONE 'UTC'
				) AS start_utc,
				(
					(((series.day::date + 1)::timestamp) AT TIME ZONE 'Asia/Shanghai')
					AT TIME ZONE 'UTC'
				) AS end_utc
			FROM generate_series($2::date, $3::date - 1, interval '1 day') AS series(day)
		),
		range_bounds AS (
			SELECT
				b.day,
				(
					SELECT p.ideal_battery_range_km::float8
					FROM positions p
					WHERE p.car_id = $1
					  AND p.ideal_battery_range_km IS NOT NULL
					  AND p.date < b.start_utc
					ORDER BY p.date DESC
					LIMIT 1
				) AS start_range,
				(
					SELECT p.ideal_battery_range_km::float8
					FROM positions p
					WHERE p.car_id = $1
					  AND p.ideal_battery_range_km IS NOT NULL
					  AND p.date < b.end_utc
					ORDER BY p.date DESC
					LIMIT 1
				) AS end_range
			FROM day_bounds b
		),
		process_ranges AS (
			SELECT
				'drive'::text AS kind,
				start_date,
				end_date,
				coalesce(start_ideal_range_km, start_rated_range_km)::float8 AS start_range,
				coalesce(end_ideal_range_km, end_rated_range_km)::float8 AS end_range
			FROM drives
			WHERE car_id = $1
			  AND start_date < $5
			  AND (end_date IS NULL OR end_date > $4)
			UNION ALL
			SELECT
				'charge'::text AS kind,
				start_date,
				end_date,
				coalesce(start_ideal_range_km, start_rated_range_km)::float8 AS start_range,
				coalesce(end_ideal_range_km, end_rated_range_km)::float8 AS end_range
			FROM charging_processes
			WHERE car_id = $1
			  AND start_date < $5
			  AND (end_date IS NULL OR end_date > $4)
		),
		process_segments AS (
			SELECT
				p.kind,
				b.day,
				CASE
					WHEN p.start_date >= b.start_utc THEN p.start_range
					ELSE (
						SELECT coalesce(pos.ideal_battery_range_km, pos.rated_battery_range_km)::float8
						FROM positions pos
						WHERE pos.car_id = $1
						  AND pos.date >= p.start_date
						  AND pos.date < b.start_utc
						  AND coalesce(pos.ideal_battery_range_km, pos.rated_battery_range_km) IS NOT NULL
						ORDER BY pos.date DESC
						LIMIT 1
					)
				END AS segment_start_range,
				CASE
					WHEN p.end_date IS NOT NULL AND p.end_date <= b.end_utc THEN p.end_range
					ELSE (
						SELECT coalesce(pos.ideal_battery_range_km, pos.rated_battery_range_km)::float8
						FROM positions pos
						WHERE pos.car_id = $1
						  AND pos.date >= p.start_date
						  AND pos.date < b.end_utc
						  AND coalesce(pos.ideal_battery_range_km, pos.rated_battery_range_km) IS NOT NULL
						ORDER BY pos.date DESC
						LIMIT 1
					)
				END AS segment_end_range
			FROM process_ranges p
			JOIN day_bounds b
			  ON p.start_date < b.end_utc
			 AND (p.end_date IS NULL OR p.end_date > b.start_utc)
			WHERE p.start_range IS NOT NULL
			  AND p.end_range IS NOT NULL
		),
		drive_daily AS (
			SELECT
				day,
				sum(greatest(0, segment_start_range - segment_end_range))::float8 AS range_loss
			FROM process_segments
			WHERE kind = 'drive'
			  AND segment_start_range IS NOT NULL
			  AND segment_end_range IS NOT NULL
			GROUP BY day
		),
		charge_daily AS (
			SELECT
				day,
				sum(greatest(0, segment_end_range - segment_start_range))::float8 AS range_gain
			FROM process_segments
			WHERE kind = 'charge'
			  AND segment_start_range IS NOT NULL
			  AND segment_end_range IS NOT NULL
			GROUP BY day
		)
		SELECT
			to_char(b.day, 'YYYY-MM-DD'),
			coalesce(d.range_loss, 0)::float8,
			coalesce(c.range_gain, 0)::float8,
			greatest(
				0,
				coalesce(r.start_range, r.end_range, 0)
				- coalesce(r.end_range, r.start_range, 0)
				+ coalesce(c.range_gain, 0)
				- coalesce(d.range_loss, 0)
			)::float8
		FROM day_bounds b
		LEFT JOIN range_bounds r ON r.day = b.day
		LEFT JOIN drive_daily d ON d.day = b.day
		LEFT JOIN charge_daily c ON c.day = b.day
		ORDER BY b.day`,
		carID,
		startLocal.Format("2006-01-02"),
		endLocal.Format("2006-01-02"),
		startLocal.UTC(),
		endLocal.UTC(),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[string]dailyRangeStats, 366)
	for rows.Next() {
		var (
			day   string
			stats dailyRangeStats
		)
		if err := rows.Scan(
			&day,
			&stats.DriveRangeLossKM,
			&stats.ChargeRangeGainKM,
			&stats.ParkedRangeLossKM,
		); err != nil {
			return nil, err
		}
		result[day] = stats
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func summarizeRangeStats(byDay map[string]dailyRangeStats, prefix string) dailyRangeStats {
	var result dailyRangeStats
	for date, value := range byDay {
		if prefix != "" && (len(date) < len(prefix) || date[:len(prefix)] != prefix) {
			continue
		}
		result.DriveRangeLossKM += value.DriveRangeLossKM
		result.ChargeRangeGainKM += value.ChargeRangeGainKM
		result.ParkedRangeLossKM += value.ParkedRangeLossKM
	}
	return result
}

func parkedDurationMinutes(
	periodStart time.Time,
	periodEnd time.Time,
	now time.Time,
	activeMinutes int64,
) int64 {
	if !now.After(periodStart) {
		return 0
	}
	if now.Before(periodEnd) {
		periodEnd = now
	}
	elapsedMinutes := int64(periodEnd.Sub(periodStart) / time.Minute)
	parkedMinutes := elapsedMinutes - activeMinutes
	if parkedMinutes < 0 {
		return 0
	}
	return parkedMinutes
}
