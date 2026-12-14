package store

import (
	"context"
	"fmt"
	"time"
)

const chargeDurationExpr = `coalesce(
	cp.duration_min,
	case
		when cp.end_date is not null
		then greatest(0, floor(extract(epoch from (cp.end_date - cp.start_date)) / 60))::int
	end,
	case
		when cp.end_date is null and cp.start_date < now()
		then greatest(0, floor(extract(epoch from (now() - cp.start_date)) / 60))::int
	end
)`

const chargeEnergyExpr = `coalesce(
	cp.charge_energy_added,
	stats.max_energy_added,
	0
)`

const fastChargeCondition = `(
	stats.sample_count > 0
	AND (
		coalesce(stats.fast_charge, false)
		OR coalesce(stats.max_power, 0) >= 25
	)
)`

const slowChargeCondition = `(
	stats.sample_count > 0
	AND NOT (
		coalesce(stats.fast_charge, false)
		OR coalesce(stats.max_power, 0) >= 25
	)
)`

const chargeStatsLateral = `
	LEFT JOIN LATERAL (
		SELECT
			max(c.charger_power)::int AS max_power,
			avg(c.charger_power) FILTER (WHERE c.charger_power > 0)::float8 AS avg_power,
			count(*)::int AS sample_count,
			bool_or(coalesce(c.fast_charger_present, false)) AS fast_charge,
			max(c.charge_energy_added)::float8 AS max_energy_added,
			max(c.battery_level)::int AS max_battery,
			(array_agg(c.ideal_battery_range_km ORDER BY c.date DESC)
				FILTER (WHERE c.ideal_battery_range_km IS NOT NULL))[1]::float8 AS last_ideal_range,
			(array_agg(c.rated_battery_range_km ORDER BY c.date DESC)
				FILTER (WHERE c.rated_battery_range_km IS NOT NULL))[1]::float8 AS last_rated_range
		FROM charges c
		WHERE c.charging_process_id = cp.id
	) stats ON true`

const chargeSelect = `
	SELECT
		cp.id,
		cp.start_date,
		cp.end_date,
		` + chargeDurationExpr + ` AS duration_min,
		coalesce(cp.charge_energy_added, stats.max_energy_added)::float8,
		cp.charge_energy_used::float8,
		cp.cost::float8,
		cp.start_battery_level,
		coalesce(cp.end_battery_level, stats.max_battery)::int,
		coalesce(cp.start_ideal_range_km, cp.start_rated_range_km)::float8,
		coalesce(
			cp.end_ideal_range_km,
			cp.end_rated_range_km,
			stats.last_ideal_range,
			stats.last_rated_range
		)::float8,
		nullif(trim(a.display_name), ''),
		p.latitude::float8,
		p.longitude::float8,
		stats.max_power,
		stats.avg_power,
		coalesce(stats.sample_count, 0),
		coalesce(stats.fast_charge, false)
	FROM charging_processes cp
	LEFT JOIN addresses a ON a.id = cp.address_id
	LEFT JOIN positions p ON p.id = cp.position_id` + chargeStatsLateral

func scanCharge(row scanner) (ChargeSummary, error) {
	var (
		charge       ChargeSummary
		startDate    time.Time
		endDate      *time.Time
		startRange   *float64
		endRange     *float64
		address      *string
		latitude     *float64
		longitude    *float64
		maxPower     *int
		fastCharge   bool
		sampleCount  int
		durationMin  *int
		energyAdded  *float64
		energyUsed   *float64
		cost         *float64
		startBattery *int
		endBattery   *int
		avgPower     *float64
	)

	err := row.Scan(
		&charge.ID,
		&startDate,
		&endDate,
		&durationMin,
		&energyAdded,
		&energyUsed,
		&cost,
		&startBattery,
		&endBattery,
		&startRange,
		&endRange,
		&address,
		&latitude,
		&longitude,
		&maxPower,
		&avgPower,
		&sampleCount,
		&fastCharge,
	)
	if err != nil {
		return ChargeSummary{}, err
	}

	charge.StartDate = normalizeTime(startDate)
	charge.EndDate = normalizeTimePtr(endDate)
	charge.Ongoing = endDate == nil
	charge.DurationMin = durationMin
	charge.EnergyAddedKWh = energyAdded
	charge.EnergyUsedKWh = energyUsed
	charge.Cost = cost
	charge.StartBatteryLevel = startBattery
	charge.EndBatteryLevel = endBattery
	charge.StartRangeKM = startRange
	charge.EndRangeKM = endRange
	charge.RangeGainKM = chargeRangeGain(startRange, endRange)
	charge.MaxPowerKW = maxPower
	charge.AvgPowerKW = avgPower
	charge.ChargerType = classifyCharge(fastCharge, maxPower, sampleCount)
	charge.Address = address
	charge.Latitude = latitude
	charge.Longitude = longitude
	charge.SampleCount = sampleCount
	return charge, nil
}

func chargeRangeGain(startRange, endRange *float64) *float64 {
	if startRange == nil || endRange == nil {
		return nil
	}
	gain := *endRange - *startRange
	if gain < 0 {
		gain = 0
	}
	return &gain
}

func classifyCharge(fast bool, maxPower *int, sampleCount int) string {
	if sampleCount == 0 {
		return ""
	}
	if fast || (maxPower != nil && *maxPower >= 25) {
		return "fast"
	}
	return "slow"
}

func (s *Store) ListCharges(
	ctx context.Context,
	carID int,
	startDate,
	endDate string,
	limit,
	offset int,
) (ChargePage, error) {
	where := "cp.car_id = $1"
	args := []any{carID}
	if startDate != "" {
		day, err := time.ParseInLocation("2006-01-02", startDate, s.loc)
		if err != nil {
			return ChargePage{}, err
		}
		where += fmt.Sprintf(" AND cp.start_date >= $%d", len(args)+1)
		args = append(args, day.UTC())
	}
	if endDate != "" {
		day, err := time.ParseInLocation("2006-01-02", endDate, s.loc)
		if err != nil {
			return ChargePage{}, err
		}
		where += fmt.Sprintf(" AND cp.start_date < $%d", len(args)+1)
		args = append(args, day.AddDate(0, 0, 1).UTC())
	}

	var (
		total            int
		activeDays       int
		totalEnergyKWh   float64
		fastEnergyKWh    float64
		slowEnergyKWh    float64
		totalDurationMin int64
		totalCost        float64
	)
	if err := s.pool.QueryRow(
		ctx,
		`SELECT
			count(*),
			count(DISTINCT ((cp.start_date AT TIME ZONE 'UTC') AT TIME ZONE 'Asia/Shanghai')::date),
			coalesce(sum(coalesce(cp.charge_energy_added, stats.max_energy_added)), 0)::float8,
			coalesce(sum(CASE WHEN `+fastChargeCondition+` THEN `+chargeEnergyExpr+` ELSE 0 END), 0)::float8,
			coalesce(sum(CASE WHEN `+slowChargeCondition+` THEN `+chargeEnergyExpr+` ELSE 0 END), 0)::float8,
			coalesce(sum(`+chargeDurationExpr+`), 0)::bigint,
			coalesce(sum(cp.cost), 0)::float8
		FROM charging_processes cp`+chargeStatsLateral+`
		WHERE `+where,
		args...,
	).Scan(
		&total,
		&activeDays,
		&totalEnergyKWh,
		&fastEnergyKWh,
		&slowEnergyKWh,
		&totalDurationMin,
		&totalCost,
	); err != nil {
		return ChargePage{}, err
	}

	limitIndex := len(args) + 1
	offsetIndex := len(args) + 2
	listArgs := append(append([]any{}, args...), limit, offset)
	query := fmt.Sprintf(`%s
		WHERE %s
		ORDER BY cp.start_date DESC, cp.id DESC
		LIMIT $%d OFFSET $%d`,
		chargeSelect,
		where,
		limitIndex,
		offsetIndex,
	)
	rows, err := s.pool.Query(ctx, query, listArgs...)
	if err != nil {
		return ChargePage{}, err
	}
	defer rows.Close()

	items := make([]ChargeSummary, 0, limit)
	for rows.Next() {
		charge, err := scanCharge(rows)
		if err != nil {
			return ChargePage{}, err
		}
		items = append(items, charge)
	}
	if err := rows.Err(); err != nil {
		return ChargePage{}, err
	}

	return ChargePage{
		Items:            items,
		Total:            total,
		TotalEnergyKWh:   totalEnergyKWh,
		FastEnergyKWh:    fastEnergyKWh,
		SlowEnergyKWh:    slowEnergyKWh,
		TotalDurationMin: totalDurationMin,
		ActiveDays:       activeDays,
		TotalCost:        totalCost,
		Limit:            limit,
		Offset:           offset,
		HasMore:          offset+len(items) < total,
	}, nil
}

func (s *Store) ChargeMap(
	ctx context.Context,
	carID int,
	startDate,
	endDate string,
) (ChargeMap, error) {
	where := "cp.car_id = $1 AND p.latitude IS NOT NULL AND p.longitude IS NOT NULL"
	args := []any{carID}
	if startDate != "" {
		day, err := time.ParseInLocation("2006-01-02", startDate, s.loc)
		if err != nil {
			return ChargeMap{}, err
		}
		where += fmt.Sprintf(" AND cp.start_date >= $%d", len(args)+1)
		args = append(args, day.UTC())
	}
	if endDate != "" {
		day, err := time.ParseInLocation("2006-01-02", endDate, s.loc)
		if err != nil {
			return ChargeMap{}, err
		}
		where += fmt.Sprintf(" AND cp.start_date < $%d", len(args)+1)
		args = append(args, day.AddDate(0, 0, 1).UTC())
	}

	const placeLimit = 200
	rows, err := s.pool.Query(ctx, `
		SELECT
			coalesce(nullif(trim(a.display_name), ''), '未命名充电地点'),
			avg(p.latitude)::float8,
			avg(p.longitude)::float8,
			count(*)::int,
			coalesce(sum(`+chargeEnergyExpr+`), 0)::float8,
			(array_agg(
				CASE
					WHEN stats.sample_count = 0 THEN ''
					WHEN coalesce(stats.fast_charge, false)
						OR coalesce(stats.max_power, 0) >= 25 THEN 'fast'
					ELSE 'slow'
				END
				ORDER BY cp.start_date DESC
			))[1],
			(array_agg(cp.id ORDER BY cp.start_date DESC))[1]::int
		FROM charging_processes cp
		LEFT JOIN addresses a ON a.id = cp.address_id
		LEFT JOIN positions p ON p.id = cp.position_id`+chargeStatsLateral+`
		WHERE `+where+`
		GROUP BY
			coalesce(nullif(trim(a.display_name), ''), '未命名充电地点'),
			round(p.latitude::numeric, 3),
			round(p.longitude::numeric, 3)
		ORDER BY count(*) DESC, max(cp.start_date) DESC
		LIMIT $`+fmt.Sprint(len(args)+1)+`
	`, append(args, placeLimit+1)...)
	if err != nil {
		return ChargeMap{}, err
	}
	defer rows.Close()

	places := make([]ChargeMapPlace, 0, placeLimit)
	for rows.Next() {
		var place ChargeMapPlace
		if err := rows.Scan(
			&place.Name,
			&place.Latitude,
			&place.Longitude,
			&place.Charges,
			&place.EnergyKWh,
			&place.ChargerType,
			&place.LatestChargeID,
		); err != nil {
			return ChargeMap{}, err
		}
		places = append(places, place)
	}
	if err := rows.Err(); err != nil {
		return ChargeMap{}, err
	}

	truncated := len(places) > placeLimit
	if truncated {
		places = places[:placeLimit]
	}
	return ChargeMap{Places: places, Truncated: truncated}, nil
}

func (s *Store) ChargeByID(ctx context.Context, chargeID int) (ChargeDetail, error) {
	charge, err := scanCharge(
		s.pool.QueryRow(ctx, chargeSelect+` WHERE cp.id = $1`, chargeID),
	)
	if isNotFound(err) {
		return ChargeDetail{}, ErrNotFound
	}
	if err != nil {
		return ChargeDetail{}, err
	}

	points, totalPoints, err := s.chargePoints(ctx, chargeID, 360)
	if err != nil {
		return ChargeDetail{}, err
	}

	return ChargeDetail{
		Charge:      charge,
		Points:      points,
		TotalPoints: totalPoints,
		Downsampled: totalPoints > len(points),
	}, nil
}

func (s *Store) chargePoints(
	ctx context.Context,
	chargeID int,
	maxPoints int,
) ([]ChargePoint, int, error) {
	if maxPoints < 1 {
		maxPoints = 360
	}

	rows, err := s.pool.Query(ctx, `
		WITH sampled AS (
			SELECT
				c.date,
				c.battery_level,
				coalesce(
					c.rated_battery_range_km,
					c.ideal_battery_range_km
				)::float8 AS range_km,
				c.charge_energy_added::float8 AS energy_added_kwh,
				c.charger_power,
				c.charger_voltage,
				c.charger_actual_current,
				c.charger_phases,
					count(*) OVER () AS total_points,
					row_number() OVER (ORDER BY c.date) AS rn
			FROM charges c
			WHERE c.charging_process_id = $1
		)
		SELECT
			date,
			battery_level,
			range_km,
			energy_added_kwh,
			charger_power,
			charger_voltage,
			charger_actual_current,
				charger_phases,
				total_points
		FROM sampled
		WHERE
				total_points <= $2
			OR rn = 1
				OR rn = total_points
				OR (rn - 1) % greatest(ceil(total_points::numeric / $2)::int, 1) = 0
		ORDER BY date`,
		chargeID,
		maxPoints,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	points := make([]ChargePoint, 0, maxPoints)
	totalPoints := 0
	for rows.Next() {
		var (
			point   ChargePoint
			at      time.Time
			power   *int
			voltage *int
			current *int
			phases  *int
		)
		if err := rows.Scan(
			&at,
			&point.BatteryLevel,
			&point.RangeKM,
			&point.EnergyAddedKWh,
			&power,
			&voltage,
			&current,
			&phases,
			&totalPoints,
		); err != nil {
			return nil, 0, err
		}
		point.At = normalizeTime(at)
		point.PowerKW = power
		point.Voltage = voltage
		point.Current = current
		point.Phases = phases
		points = append(points, point)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return points, totalPoints, rows.Err()
}
