package store

import "time"

type Vehicle struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	Model         string `json:"model"`
	MarketingName string `json:"marketing_name"`
	TrimBadging   string `json:"trim_badging"`
	VINSuffix     string `json:"vin_suffix"`
}

type TPMS struct {
	FL *float64 `json:"fl"`
	FR *float64 `json:"fr"`
	RL *float64 `json:"rl"`
	RR *float64 `json:"rr"`
}

type VehicleStatus struct {
	Vehicle            Vehicle    `json:"vehicle"`
	State              string     `json:"state"`
	IsCharging         bool       `json:"is_charging"`
	IsDriving          bool       `json:"is_driving"`
	BatteryLevel       *int       `json:"battery_level"`
	UsableBatteryLevel *int       `json:"usable_battery_level"`
	RatedRangeKM       *float64   `json:"rated_range_km"`
	IdealRangeKM       *float64   `json:"ideal_range_km"`
	OdometerKM         *float64   `json:"odometer_km"`
	InsideTempC        *float64   `json:"inside_temp_c"`
	OutsideTempC       *float64   `json:"outside_temp_c"`
	SpeedKMH           *int       `json:"speed_kmh"`
	PowerKW            *int       `json:"power_kw"`
	IsClimateOn        *bool      `json:"is_climate_on"`
	IsBatteryHeaterOn  *bool      `json:"is_battery_heater_on"`
	IsFrontDefrosterOn *bool      `json:"is_front_defroster_on"`
	IsRearDefrosterOn  *bool      `json:"is_rear_defroster_on"`
	FanStatus          *int       `json:"fan_status"`
	SentryMode         *bool      `json:"sentry_mode"`
	Heading            *int       `json:"heading"`
	Latitude           *float64   `json:"latitude"`
	Longitude          *float64   `json:"longitude"`
	TPMS               TPMS       `json:"tpms"`
	LastUpdated        *time.Time `json:"last_updated"`
	DataAgeSeconds     *int64     `json:"data_age_seconds"`
	Stale              bool       `json:"stale"`
}

type ActivitySegment struct {
	Kind            string    `json:"kind"`
	StartDate       time.Time `json:"start_date"`
	EndDate         time.Time `json:"end_date"`
	DurationSeconds int64     `json:"duration_seconds"`
}

type VehicleActivity struct {
	StartDate       time.Time         `json:"start_date"`
	EndDate         time.Time         `json:"end_date"`
	DurationSeconds int64             `json:"duration_seconds"`
	DrivingSeconds  int64             `json:"driving_seconds"`
	ChargingSeconds int64             `json:"charging_seconds"`
	ParkedSeconds   int64             `json:"parked_seconds"`
	Segments        []ActivitySegment `json:"segments"`
}

type DriveSummary struct {
	ID             int        `json:"id"`
	StartDate      time.Time  `json:"start_date"`
	EndDate        *time.Time `json:"end_date"`
	DistanceKM     *float64   `json:"distance_km"`
	DurationMin    *int       `json:"duration_min"`
	SpeedMaxKMH    *int       `json:"speed_max_kmh"`
	StartAddress   *string    `json:"start_address"`
	EndAddress     *string    `json:"end_address"`
	StartLatitude  *float64   `json:"start_latitude"`
	StartLongitude *float64   `json:"start_longitude"`
	EndLatitude    *float64   `json:"end_latitude"`
	EndLongitude   *float64   `json:"end_longitude"`
}

type DrivePoint struct {
	At           time.Time `json:"at"`
	Latitude     float64   `json:"latitude"`
	Longitude    float64   `json:"longitude"`
	SpeedKMH     *int      `json:"speed_kmh"`
	BatteryLevel *int      `json:"battery_level"`
	PowerKW      *int      `json:"power_kw"`
}

type TrackPoint struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type DriveDetail struct {
	Drive                     DriveSummary `json:"drive"`
	Points                    []DrivePoint `json:"points"`
	TotalPoints               int          `json:"total_points"`
	Downsampled               bool         `json:"downsampled"`
	RangeLossKM               *float64     `json:"range_loss_km,omitempty"`
	EnergyConsumedKWh         *float64     `json:"energy_consumed_kwh,omitempty"`
	AvgConsumptionKWhPer100KM *float64     `json:"avg_consumption_kwh_per_100km,omitempty"`
}

type ChargeSummary struct {
	ID                int        `json:"id"`
	StartDate         time.Time  `json:"start_date"`
	EndDate           *time.Time `json:"end_date"`
	Ongoing           bool       `json:"ongoing"`
	DurationMin       *int       `json:"duration_min"`
	EnergyAddedKWh    *float64   `json:"energy_added_kwh"`
	EnergyUsedKWh     *float64   `json:"energy_used_kwh"`
	Cost              *float64   `json:"cost"`
	StartBatteryLevel *int       `json:"start_battery_level"`
	EndBatteryLevel   *int       `json:"end_battery_level"`
	StartRangeKM      *float64   `json:"start_range_km"`
	EndRangeKM        *float64   `json:"end_range_km"`
	RangeGainKM       *float64   `json:"range_gain_km"`
	MaxPowerKW        *int       `json:"max_power_kw"`
	AvgPowerKW        *float64   `json:"avg_power_kw"`
	ChargerType       string     `json:"charger_type"`
	Address           *string    `json:"address"`
	Latitude          *float64   `json:"latitude"`
	Longitude         *float64   `json:"longitude"`
	SampleCount       int        `json:"sample_count"`
}

type ChargePoint struct {
	At             time.Time `json:"at"`
	BatteryLevel   *int      `json:"battery_level"`
	RangeKM        *float64  `json:"range_km"`
	EnergyAddedKWh float64   `json:"energy_added_kwh"`
	PowerKW        *int      `json:"power_kw"`
	Voltage        *int      `json:"voltage"`
	Current        *int      `json:"current"`
	Phases         *int      `json:"phases"`
}

type ChargeDetail struct {
	Charge      ChargeSummary `json:"charge"`
	Points      []ChargePoint `json:"points"`
	TotalPoints int           `json:"total_points"`
	Downsampled bool          `json:"downsampled"`
}

type ChargePage struct {
	ActiveDays       int             `json:"active_days"`
	FastEnergyKWh    float64         `json:"fast_energy_kwh"`
	SlowEnergyKWh    float64         `json:"slow_energy_kwh"`
	Items            []ChargeSummary `json:"items"`
	Total            int             `json:"total"`
	TotalEnergyKWh   float64         `json:"total_energy_kwh"`
	TotalDurationMin int64           `json:"total_duration_min"`
	TotalCost        float64         `json:"total_cost"`
	Limit            int             `json:"limit"`
	Offset           int             `json:"offset"`
	HasMore          bool            `json:"has_more"`
}

type ChargeMapPlace struct {
	Name           string  `json:"name"`
	Latitude       float64 `json:"latitude"`
	Longitude      float64 `json:"longitude"`
	Charges        int     `json:"charges"`
	EnergyKWh      float64 `json:"energy_kwh"`
	ChargerType    string  `json:"charger_type"`
	LatestChargeID int     `json:"latest_charge_id"`
}

type ChargeMap struct {
	Places    []ChargeMapPlace `json:"places"`
	Truncated bool             `json:"truncated"`
}

type BatteryRangePoint struct {
	At                 time.Time `json:"at"`
	BatteryLevel       *int      `json:"battery_level"`
	UsableBatteryLevel *int      `json:"usable_battery_level"`
	RangeKM            *float64  `json:"range_km"`
}

type BatteryRangeHistory struct {
	Start       string              `json:"start"`
	End         string              `json:"end"`
	Points      []BatteryRangePoint `json:"points"`
	PointCount  int                 `json:"point_count"`
	TotalPoints int                 `json:"total_points"`
	Downsampled bool                `json:"downsampled"`
}

type TrackSegment struct {
	DriveID     int          `json:"drive_id"`
	StartDate   time.Time    `json:"start_date"`
	EndDate     *time.Time   `json:"end_date"`
	DistanceKM  *float64     `json:"distance_km"`
	DurationMin *int         `json:"duration_min"`
	Points      []TrackPoint `json:"points"`
}

type TrackRange struct {
	Start      string         `json:"start"`
	End        string         `json:"end"`
	Drives     []TrackSegment `json:"drives"`
	PointCount int            `json:"point_count"`
	Truncated  bool           `json:"truncated"`
}

type FootprintCity struct {
	Name        string     `json:"name"`
	Visits      int        `json:"visits"`
	LastVisited *time.Time `json:"last_visited"`
	Latitude    *float64   `json:"latitude"`
	Longitude   *float64   `json:"longitude"`
}

type FootprintProvince struct {
	Name   string          `json:"name"`
	Cities []FootprintCity `json:"cities"`
}

type FootprintSummary struct {
	TotalDrives   int        `json:"total_drives"`
	DistanceKM    float64    `json:"distance_km"`
	ProvinceCount int        `json:"province_count"`
	CityCount     int        `json:"city_count"`
	FirstDriveAt  *time.Time `json:"first_drive_at"`
	LastDriveAt   *time.Time `json:"last_drive_at"`
}

type Footprints struct {
	Summary   FootprintSummary    `json:"summary"`
	Provinces []FootprintProvince `json:"provinces"`
}

type DrivePage struct {
	TotalDurationMin int64          `json:"total_duration_min"`
	ActiveDays       int            `json:"active_days"`
	Items            []DriveSummary `json:"items"`
	Total            int            `json:"total"`
	TotalDistanceKM  float64        `json:"total_distance_km"`
	Limit            int            `json:"limit"`
	Offset           int            `json:"offset"`
	HasMore          bool           `json:"has_more"`
}

type MonthStat struct {
	Month                     string   `json:"month"`
	Drives                    int      `json:"drives"`
	DistanceKM                float64  `json:"distance_km"`
	DurationMin               int64    `json:"duration_min"`
	DriveRangeLossKM          float64  `json:"drive_range_loss_km"`
	Charges                   int      `json:"charges"`
	ChargeDurationMin         int64    `json:"charge_duration_min"`
	ChargeRangeGainKM         float64  `json:"charge_range_gain_km"`
	ParkedDurationMin         int64    `json:"parked_duration_min"`
	ParkedRangeLossKM         float64  `json:"parked_range_loss_km"`
	EnergyConsumedKWh         float64  `json:"energy_consumed_kwh"`
	AvgConsumptionKWhPer100KM *float64 `json:"avg_consumption_kwh_per_100km,omitempty"`
}

type StatsTotals struct {
	Drives                    int      `json:"drives"`
	DistanceKM                float64  `json:"distance_km"`
	DurationMin               int64    `json:"duration_min"`
	DriveRangeLossKM          float64  `json:"drive_range_loss_km"`
	Charges                   int      `json:"charges"`
	ChargeDurationMin         int64    `json:"charge_duration_min"`
	ChargeRangeGainKM         float64  `json:"charge_range_gain_km"`
	ParkedDurationMin         int64    `json:"parked_duration_min"`
	ParkedRangeLossKM         float64  `json:"parked_range_loss_km"`
	EnergyConsumedKWh         float64  `json:"energy_consumed_kwh"`
	AvgConsumptionKWhPer100KM *float64 `json:"avg_consumption_kwh_per_100km,omitempty"`
}

type Stats struct {
	Months []MonthStat `json:"months"`
	Totals StatsTotals `json:"totals"`
}

type CalendarDay struct {
	Date                      string   `json:"date"`
	Drives                    int      `json:"drives"`
	DistanceKM                float64  `json:"distance_km"`
	DurationMin               int64    `json:"duration_min"`
	DriveRangeLossKM          float64  `json:"drive_range_loss_km"`
	Charges                   int      `json:"charges"`
	ChargeDurationMin         int64    `json:"charge_duration_min"`
	ChargeRangeGainKM         float64  `json:"charge_range_gain_km"`
	ParkedDurationMin         int64    `json:"parked_duration_min"`
	ParkedRangeLossKM         float64  `json:"parked_range_loss_km"`
	EnergyConsumedKWh         float64  `json:"energy_consumed_kwh"`
	AvgConsumptionKWhPer100KM *float64 `json:"avg_consumption_kwh_per_100km,omitempty"`
}

type CalendarStats struct {
	Year        int           `json:"year"`
	Month       int           `json:"month"`
	Years       []int         `json:"years"`
	YearTotals  StatsTotals   `json:"year_totals"`
	MonthTotals StatsTotals   `json:"month_totals"`
	Months      []MonthStat   `json:"months"`
	Days        []CalendarDay `json:"days"`
}
