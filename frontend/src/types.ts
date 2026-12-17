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
  is_climate_on: boolean | null
  is_battery_heater_on: boolean | null
  is_front_defroster_on: boolean | null
  is_rear_defroster_on: boolean | null
  fan_status: number | null
  sentry_mode: boolean | null
  heading: number | null
  latitude: number | null
  longitude: number | null
  tpms: TPMS
  last_updated: string | null
  data_age_seconds: number | null
  stale: boolean
}

export type ActivityKind = 'drive' | 'charge' | 'park'

export interface ActivitySegment {
  kind: ActivityKind
  start_date: string
  end_date: string
  duration_seconds: number
}

export interface VehicleActivity {
  start_date: string
  end_date: string
  duration_seconds: number
  driving_seconds: number
  charging_seconds: number
  parked_seconds: number
  segments: ActivitySegment[]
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
  total_points?: number
  downsampled?: boolean
  range_loss_km?: number | null
  energy_consumed_kwh?: number | null
  avg_consumption_kwh_per_100km?: number | null
}

export interface ChargeSummary {
  id: number
  start_date: string
  end_date: string | null
  ongoing: boolean
  duration_min: number | null
  energy_added_kwh: number | null
  energy_used_kwh: number | null
  cost: number | null
  start_battery_level: number | null
  end_battery_level: number | null
  start_range_km: number | null
  end_range_km: number | null
  range_gain_km: number | null
  max_power_kw: number | null
  avg_power_kw: number | null
  charger_type: 'fast' | 'slow' | ''
  address: string | null
  latitude: number | null
  longitude: number | null
  sample_count: number
}

export interface ChargePoint {
  at: string
  battery_level: number | null
  range_km: number | null
  energy_added_kwh: number
  power_kw: number | null
  voltage: number | null
  current: number | null
  phases: number | null
}

export interface ChargeDetail {
  charge: ChargeSummary
  points: ChargePoint[]
  total_points?: number
  downsampled?: boolean
}

export interface ChargePage {
  active_days: number
  fast_energy_kwh: number
  slow_energy_kwh: number
  items: ChargeSummary[]
  total: number
  total_energy_kwh: number
  total_duration_min: number
  total_cost: number
  limit: number
  offset: number
  has_more: boolean
}

export interface ChargeMapPlace {
  name: string
  latitude: number
  longitude: number
  charges: number
  energy_kwh: number
  charger_type: 'fast' | 'slow' | ''
  latest_charge_id: number
}

export interface ChargeMap {
  places: ChargeMapPlace[]
  truncated: boolean
}

export interface SentryAlert {
  available: boolean
  reason?: string
  refreshing?: boolean
  event_count: number
  trigger_count: number
  latest_at: string | null
  last_drive_end: string | null
}

export interface BatteryRangePoint {
  at: string
  battery_level: number | null
  usable_battery_level?: number | null
  range_km: number | null
}

export interface BatteryRangeHistory {
  start: string
  end: string
  points: BatteryRangePoint[]
  point_count: number
  total_points: number
  downsampled: boolean
}

export interface TrackSegment {
  drive_id: number
  start_date: string
  end_date: string | null
  distance_km: number | null
  duration_min: number | null
  points: TrackPoint[]
}

export interface TrackPoint {
  latitude: number
  longitude: number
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
  refreshing?: boolean
  stale?: boolean
  updated_at?: string | null
  retry_after_ms?: number
}

export interface DrivePage {
  total_duration_min: number
  active_days: number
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
  energy_consumed_kwh: number
  avg_consumption_kwh_per_100km?: number | null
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
  energy_consumed_kwh: number
  avg_consumption_kwh_per_100km?: number | null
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
  energy_consumed_kwh: number
  avg_consumption_kwh_per_100km?: number | null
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

export interface SentryDay {
  date: string
  count: number
}

export interface SentrySummary {
  triggers: number
  sessions: number
  active_days: number
  locations: number
  first_trigger_at: string | null
  last_trigger_at: string | null
}

export interface SentryEvent {
  id: number
  start_at: string
  end_at: string
  duration_min: number
  trigger_count: number
  address: string
}

export interface SentryPage {
  available: boolean
  reason?: string
  refreshing?: boolean
  days: number
  summary: SentrySummary
  trend: SentryDay[]
  events: SentryEvent[]
  total: number
  limit: number
  offset: number
  has_more: boolean
}

