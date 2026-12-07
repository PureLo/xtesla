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
	Heading            *int       `json:"heading"`
	Latitude           *float64   `json:"latitude"`
	Longitude          *float64   `json:"longitude"`
	TPMS               TPMS       `json:"tpms"`
	LastUpdated        *time.Time `json:"last_updated"`
	DataAgeSeconds     *int64     `json:"data_age_seconds"`
	Stale              bool       `json:"stale"`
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

type DriveDetail struct {
	Drive  DriveSummary `json:"drive"`
	Points []DrivePoint `json:"points"`
}

type TrackSegment struct {
	DriveID     int          `json:"drive_id"`
	StartDate   time.Time    `json:"start_date"`
	EndDate     *time.Time   `json:"end_date"`
	DistanceKM  *float64     `json:"distance_km"`
	DurationMin *int         `json:"duration_min"`
	Points      []DrivePoint `json:"points"`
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
	Items           []DriveSummary `json:"items"`
	Total           int            `json:"total"`
	TotalDistanceKM float64        `json:"total_distance_km"`
	Limit           int            `json:"limit"`
	Offset          int            `json:"offset"`
	HasMore         bool           `json:"has_more"`
}

type MonthStat struct {
	Month             string  `json:"month"`
	Drives            int     `json:"drives"`
	DistanceKM        float64 `json:"distance_km"`
	DurationMin       int64   `json:"duration_min"`
	DriveRangeLossKM  float64 `json:"drive_range_loss_km"`
	Charges           int     `json:"charges"`
	ChargeDurationMin int64   `json:"charge_duration_min"`
	ChargeRangeGainKM float64 `json:"charge_range_gain_km"`
	ParkedDurationMin int64   `json:"parked_duration_min"`
	ParkedRangeLossKM float64 `json:"parked_range_loss_km"`
}

type StatsTotals struct {
	Drives            int     `json:"drives"`
	DistanceKM        float64 `json:"distance_km"`
	DurationMin       int64   `json:"duration_min"`
	DriveRangeLossKM  float64 `json:"drive_range_loss_km"`
	Charges           int     `json:"charges"`
	ChargeDurationMin int64   `json:"charge_duration_min"`
	ChargeRangeGainKM float64 `json:"charge_range_gain_km"`
	ParkedDurationMin int64   `json:"parked_duration_min"`
	ParkedRangeLossKM float64 `json:"parked_range_loss_km"`
}

type Stats struct {
	Months []MonthStat `json:"months"`
	Totals StatsTotals `json:"totals"`
}

type CalendarDay struct {
	Date              string  `json:"date"`
	Drives            int     `json:"drives"`
	DistanceKM        float64 `json:"distance_km"`
	DurationMin       int64   `json:"duration_min"`
	DriveRangeLossKM  float64 `json:"drive_range_loss_km"`
	Charges           int     `json:"charges"`
	ChargeDurationMin int64   `json:"charge_duration_min"`
	ChargeRangeGainKM float64 `json:"charge_range_gain_km"`
	ParkedDurationMin int64   `json:"parked_duration_min"`
	ParkedRangeLossKM float64 `json:"parked_range_loss_km"`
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
