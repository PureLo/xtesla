export interface Vehicle {
  id: number
  name: string
  model: string
  marketing_name: string
  trim_badging: string
  vin_suffix: string
}

export interface TPMS {
  fl: number | null
  fr: number | null
  rl: number | null
  rr: number | null
}

export interface VehicleStatus {
  vehicle: Vehicle
  state: string
  is_charging: boolean
  is_driving: boolean
  battery_level: number | null
  usable_battery_level: number | null
  rated_range_km: number | null
  ideal_range_km: number | null
  odometer_km: number | null
  inside_temp_c: number | null
  outside_temp_c: number | null
  speed_kmh: number | null
  power_kw: number | null
  heading: number | null
  latitude: number | null
  longitude: number | null
  tpms: TPMS
  last_updated: string | null
  data_age_seconds: number | null
  stale: boolean
}

export interface DriveSummary {
  id: number
  start_date: string
  end_date: string | null
  distance_km: number | null
  duration_min: number | null
  speed_max_kmh: number | null
  start_address: string | null
  end_address: string | null
  start_place?: string | null
  end_place?: string | null
  start_latitude: number | null
  start_longitude: number | null
  end_latitude: number | null
  end_longitude: number | null
}

export interface DrivePoint {
  at: string
  latitude: number
  longitude: number
  speed_kmh: number | null
  battery_level: number | null
  power_kw: number | null
}

export interface DriveDetail {
  drive: DriveSummary
  points: DrivePoint[]
}

export interface TrackSegment {
  drive_id: number
  start_date: string
  end_date: string | null
  distance_km: number | null
  duration_min: number | null
  points: DrivePoint[]
}

export interface TrackRange {
  start: string
  end: string
  drives: TrackSegment[]
  point_count: number
  truncated: boolean
}

export interface FootprintCity {
  name: string
  visits: number
  last_visited: string | null
  latitude: number | null
  longitude: number | null
}

export interface FootprintProvince {
  name: string
  cities: FootprintCity[]
}

export interface FootprintSummary {
  total_drives: number
  distance_km: number
  province_count: number
  city_count: number
  first_drive_at: string | null
  last_drive_at: string | null
}

export interface Footprints {
  summary: FootprintSummary
  provinces: FootprintProvince[]
}

export interface DrivePage {
  items: DriveSummary[]
  total: number
  total_distance_km: number
  limit: number
  offset: number
  has_more: boolean
}

export interface MonthStat {
  month: string
  drives: number
  distance_km: number
  duration_min: number
  drive_range_loss_km: number
  charges: number
  charge_duration_min: number
  charge_range_gain_km: number
  parked_duration_min: number
  parked_range_loss_km: number
}

export interface StatsTotals {
  drives: number
  distance_km: number
  duration_min: number
  drive_range_loss_km: number
  charges: number
  charge_duration_min: number
  charge_range_gain_km: number
  parked_duration_min: number
  parked_range_loss_km: number
}

export interface Stats {
  months: MonthStat[]
  totals: StatsTotals
}

export interface CalendarDay {
  date: string
  drives: number
  distance_km: number
  duration_min: number
  drive_range_loss_km: number
  charges: number
  charge_duration_min: number
  charge_range_gain_km: number
  parked_duration_min: number
  parked_range_loss_km: number
}

export interface CalendarStats {
  year: number
  month: number
  years: number[]
  year_totals: StatsTotals
  month_totals: StatsTotals
  months: MonthStat[]
  days: CalendarDay[]
}

