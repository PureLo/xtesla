package store

import (
	"context"
	"math"
	"time"
)

const vehicleColumns = `
	id,
	coalesce(name, ''),
	coalesce(model, ''),
	coalesce(marketing_name, ''),
	coalesce(trim_badging, ''),
	coalesce(right(vin, 6), '')`

func scanVehicle(row scanner) (Vehicle, error) {
	var vehicle Vehicle
	err := row.Scan(
		&vehicle.ID,
		&vehicle.Name,
		&vehicle.Model,
		&vehicle.MarketingName,
		&vehicle.TrimBadging,
		&vehicle.VINSuffix,
	)
	return vehicle, err
}

func (s *Store) ListVehicles(ctx context.Context) ([]Vehicle, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT `+vehicleColumns+`
		FROM cars
		ORDER BY display_priority, id
		LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	vehicles := make([]Vehicle, 0, 1)
	for rows.Next() {
		vehicle, err := scanVehicle(rows)
		if err != nil {
			return nil, err
		}
		vehicles = append(vehicles, vehicle)
	}
	return vehicles, rows.Err()
}

func (s *Store) GetVehicle(ctx context.Context, carID int) (Vehicle, error) {
	vehicle, err := scanVehicle(s.pool.QueryRow(ctx, `
		SELECT `+vehicleColumns+`
		FROM cars
		WHERE id = $1`, carID))
	if isNotFound(err) {
		return Vehicle{}, ErrNotFound
	}
	return vehicle, err
}

func (s *Store) VehicleStatus(ctx context.Context, carID int) (VehicleStatus, error) {
	vehicle, err := s.GetVehicle(ctx, carID)
	if err != nil {
		return VehicleStatus{}, err
	}

	status := VehicleStatus{
		Vehicle: vehicle,
		State:   "unknown",
	}

	var state string
	err = s.pool.QueryRow(ctx, `
		SELECT state::text
		FROM states
		WHERE car_id = $1 AND end_date IS NULL
		ORDER BY start_date DESC
		LIMIT 1`, carID).Scan(&state)
	if err != nil && !isNotFound(err) {
		return VehicleStatus{}, err
	}
	if err == nil {
		status.State = state
	}

	err = s.pool.QueryRow(ctx, `
		SELECT
			EXISTS (SELECT 1 FROM drives WHERE car_id = $1 AND end_date IS NULL),
			EXISTS (SELECT 1 FROM charging_processes WHERE car_id = $1 AND end_date IS NULL)`,
		carID).Scan(&status.IsDriving, &status.IsCharging)
	if err != nil {
		return VehicleStatus{}, err
	}

	var (
		lastUpdated time.Time
		latitude    *float64
		longitude   *float64
	)
	err = s.pool.QueryRow(ctx, `
		SELECT
			date,
			battery_level,
			usable_battery_level,
			rated_battery_range_km::float8,
			ideal_battery_range_km::float8,
			odometer,
			inside_temp::float8,
			outside_temp::float8,
			latitude::float8,
			longitude::float8,
			speed,
			power,
			is_climate_on,
			coalesce(battery_heater_on, battery_heater),
			is_front_defroster_on,
			is_rear_defroster_on,
			fan_status,
			tpms_pressure_fl::float8,
			tpms_pressure_fr::float8,
			tpms_pressure_rl::float8,
			tpms_pressure_rr::float8
		FROM positions
		WHERE car_id = $1
		ORDER BY date DESC
		LIMIT 1`, carID).Scan(
		&lastUpdated,
		&status.BatteryLevel,
		&status.UsableBatteryLevel,
		&status.RatedRangeKM,
		&status.IdealRangeKM,
		&status.OdometerKM,
		&status.InsideTempC,
		&status.OutsideTempC,
		&latitude,
		&longitude,
		&status.SpeedKMH,
		&status.PowerKW,
		&status.IsClimateOn,
		&status.IsBatteryHeaterOn,
		&status.IsFrontDefrosterOn,
		&status.IsRearDefrosterOn,
		&status.FanStatus,
		&status.TPMS.FL,
		&status.TPMS.FR,
		&status.TPMS.RL,
		&status.TPMS.RR,
	)
	if err != nil && !isNotFound(err) {
		return VehicleStatus{}, err
	}
	if err == nil {
		normalized := normalizeTime(lastUpdated)
		status.Latitude = latitude
		status.Longitude = longitude
		status.LastUpdated = &normalized

		age := int64(time.Since(normalized).Seconds())
		if age < 0 {
			age = 0
		}
		status.DataAgeSeconds = &age
		status.Stale = age > int64((15 * time.Minute).Seconds())
	}

	if status.SpeedKMH != nil && *status.SpeedKMH > 1 {
		var previousLatitude, previousLongitude float64
		err = s.pool.QueryRow(ctx, `
			SELECT latitude::float8, longitude::float8
			FROM positions
			WHERE car_id = $1
			ORDER BY date DESC
			OFFSET 1
			LIMIT 1`, carID).Scan(&previousLatitude, &previousLongitude)
		if err == nil && status.Latitude != nil && status.Longitude != nil {
			heading := int(math.Round(bearingDegrees(
				previousLatitude,
				previousLongitude,
				*status.Latitude,
				*status.Longitude,
			)))
			if heading >= 360 {
				heading -= 360
			}
			status.Heading = &heading
		}
	}

	return status, nil
}

func bearingDegrees(
	startLatitude float64,
	startLongitude float64,
	endLatitude float64,
	endLongitude float64,
) float64 {
	startLat := startLatitude * math.Pi / 180
	endLat := endLatitude * math.Pi / 180
	deltaLng := (endLongitude - startLongitude) * math.Pi / 180
	y := math.Sin(deltaLng) * math.Cos(endLat)
	x := math.Cos(startLat)*math.Sin(endLat) -
		math.Sin(startLat)*math.Cos(endLat)*math.Cos(deltaLng)
	degrees := math.Atan2(y, x) * 180 / math.Pi
	if degrees < 0 {
		degrees += 360
	}
	return degrees
}
