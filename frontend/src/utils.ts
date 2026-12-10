import type { ChargeSummary, DriveSummary, VehicleStatus } from './types'

const dateTimeFormatter = new Intl.DateTimeFormat('zh-CN', {
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
})

const timeFormatter = new Intl.DateTimeFormat('zh-CN', {
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
})

export function formatDateTime(value: string | null | undefined): string {
  if (!value) {
    return '--'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '--'
  }
  return dateTimeFormatter.format(date)
}

export function formatTime(value: string | null | undefined): string {
  if (!value) {
    return '--'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '--'
  }
  return timeFormatter.format(date)
}

export function formatKm(value: number | null | undefined, digits = 1): string {
  if (value == null || Number.isNaN(value)) {
    return '--'
  }
  return `${value.toFixed(digits)} km`
}

export function formatNumber(value: number | null | undefined, digits = 0): string {
  if (value == null || Number.isNaN(value)) {
    return '--'
  }
  return value.toFixed(digits)
}

export function formatTemp(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value)) {
    return '--'
  }
  return `${value.toFixed(1)}°C`
}

export function formatKWh(value: number | null | undefined, digits = 1): string {
  if (value == null || Number.isNaN(value)) {
    return '--'
  }
  return `${value.toFixed(digits)} kWh`
}

export function formatPower(value: number | null | undefined, digits = 0): string {
  if (value == null || Number.isNaN(value)) {
    return '--'
  }
  return `${value.toFixed(digits)} kW`
}

export function formatCost(value: number | null | undefined): string {
  if (value == null || Number.isNaN(value)) {
    return '--'
  }
  return `¥${value.toFixed(2)}`
}

export function formatDuration(minutes: number | null | undefined): string {
  if (minutes == null || Number.isNaN(minutes)) {
    return '--'
  }
  if (minutes < 60) {
    return `${Math.max(0, Math.round(minutes))} 分钟`
  }
  const hours = Math.floor(minutes / 60)
  const rest = Math.round(minutes % 60)
  return rest > 0 ? `${hours} 小时 ${rest} 分钟` : `${hours} 小时`
}

export function formatCompactDuration(
  minutes: number | null | undefined,
): string {
  if (minutes == null || Number.isNaN(minutes)) {
    return '--'
  }
  const value = Math.max(0, Math.round(minutes))
  if (value < 60) {
    return `${value}分钟`
  }
  const hours = Math.floor(value / 60)
  const rest = value % 60
  if (hours < 24) {
    return rest > 0 ? `${hours}时${rest}分` : `${hours}小时`
  }
  const days = Math.floor(hours / 24)
  const restHours = hours % 24
  return restHours > 0 ? `${days}天${restHours}时` : `${days}天`
}

export function formatAge(seconds: number | null | undefined): string {
  if (seconds == null) {
    return '暂无数据'
  }
  if (seconds < 60) {
    return '刚刚'
  }
  if (seconds < 3600) {
    return `${Math.floor(seconds / 60)} 分钟前`
  }
  if (seconds < 86400) {
    return `${Math.floor(seconds / 3600)} 小时前`
  }
  return `${Math.floor(seconds / 86400)} 天前`
}

export function statusLabel(status: VehicleStatus): string {
  if (status.is_charging) {
    return '充电中'
  }
  if (status.is_driving) {
    return '行驶中'
  }
  switch (status.state) {
    case 'online':
      return '在线'
    case 'asleep':
      return '休眠'
    case 'offline':
      return '离线'
    default:
      return '未知'
  }
}

export function statusTone(status: VehicleStatus): string {
  if (status.is_charging) {
    return 'charging'
  }
  if (status.is_driving) {
    return 'driving'
  }
  return status.state === 'online' ? 'online' : 'offline'
}

export function driveTitle(drive: DriveSummary): string {
  return (
    drive.start_address ||
    drive.end_address ||
    formatCoordinatePlace(
      drive.start_latitude,
      drive.start_longitude,
    ) ||
    formatCoordinatePlace(drive.end_latitude, drive.end_longitude) ||
    `行程 #${drive.id}`
  )
}

export function driveStartName(drive: DriveSummary): string {
  return (
    drive.start_address?.trim() ||
    formatCoordinatePlace(drive.start_latitude, drive.start_longitude) ||
    '起点'
  )
}

export function driveEndName(drive: DriveSummary): string {
  return (
    drive.end_address?.trim() ||
    formatCoordinatePlace(drive.end_latitude, drive.end_longitude) ||
    '终点'
  )
}

export function driveStartLabel(drive: DriveSummary): string {
  return (
    compactKnownPlace(drive.start_place) ||
    compactPlaceName(drive.start_address) ||
    formatCoordinatePlace(drive.start_latitude, drive.start_longitude) ||
    '起点'
  )
}

export function driveEndLabel(drive: DriveSummary): string {
  return (
    compactKnownPlace(drive.end_place) ||
    compactPlaceName(drive.end_address) ||
    formatCoordinatePlace(drive.end_latitude, drive.end_longitude) ||
    '终点'
  )
}

export function driveStartDetail(drive: DriveSummary): string {
  return detailPlaceName(
    drive.start_place,
    drive.start_address,
    drive.start_latitude,
    drive.start_longitude,
    '起点',
  )
}

export function driveEndDetail(drive: DriveSummary): string {
  return detailPlaceName(
    drive.end_place,
    drive.end_address,
    drive.end_latitude,
    drive.end_longitude,
    '终点',
  )
}

export function driveRoute(drive: DriveSummary): string {
  if (
    !drive.start_address &&
    !drive.end_address &&
    drive.start_latitude == null &&
    drive.end_latitude == null
  ) {
    return `行程 #${drive.id}`
  }
  const start = driveStartLabel(drive)
  const end = driveEndLabel(drive)
  return `${start} → ${end}`
}

export function chargePlaceName(charge: ChargeSummary): string {
  return (
    compactPlaceName(charge.address) ||
    formatCoordinatePlace(charge.latitude, charge.longitude) ||
    '未记录地点'
  )
}

export function chargePlaceDetail(charge: ChargeSummary): string {
  return (
    charge.address?.trim() ||
    formatCoordinatePlace(charge.latitude, charge.longitude) ||
    '未记录地点'
  )
}

export function chargeTypeLabel(value: ChargeSummary['charger_type']): string {
  if (value === 'fast') {
    return '快充'
  }
  if (value === 'slow') {
    return '慢充'
  }
  return '充电'
}

export function chargeLevelLabel(charge: ChargeSummary): string {
  const start = charge.start_battery_level
  const end = charge.end_battery_level
  if (start == null && end == null) {
    return '--'
  }
  const startLabel = start == null ? '--' : `${start}%`
  const endLabel =
    end == null ? (charge.ongoing ? '充电中' : '--') : `${end}%`
  return `${startLabel} → ${endLabel}`
}

const ADMIN_PREFIXES = [
  /^中国/,
  /^[\u4e00-\u9fa5]{2,8}?(?:特别行政区|自治区|省)/,
  /^[\u4e00-\u9fa5]{2,10}?(?:自治州|地区|盟|市)/,
  /^[\u4e00-\u9fa5]{2,8}?(?:区|县|旗)/,
  /^[\u4e00-\u9fa5]{2,8}?(?:街道|镇|乡)/,
]

const PREFIX_PATTERNS = {
  province: /^([\u4e00-\u9fa5]{2,8}?(?:特别行政区|自治区|省))/,
  city: /^([\u4e00-\u9fa5]{2,10}?(?:自治州|地区|盟|市))/,
  district: /^([\u4e00-\u9fa5]{2,8}?(?:区|县|旗))/,
  street: /^([\u4e00-\u9fa5]{2,8}?(?:街道|镇|乡))/,
}

function detailPlaceName(
  place: string | null | undefined,
  address: string | null | undefined,
  latitude: number | null | undefined,
  longitude: number | null | undefined,
  fallback: string,
): string {
  const name = place?.trim()
  const full = address?.trim()
  if (name && full) {
    const prefix = administrativePrefix(full)
    const combined = prefix
      ? prefix.includes(name)
        ? prefix
        : `${prefix}${name}`
      : full
    return elideMiddle(combined, 30)
  }
  if (full) {
    return elideMiddle(full, 30)
  }
  if (name) {
    return elideMiddle(name, 30)
  }
  return (
    formatCoordinatePlace(latitude, longitude) ||
    fallback
  )
}

function administrativePrefix(address: string): string {
  if (address.includes(',')) {
    return commaAddressPrefix(address)
  }
  let rest = address.replace(/\s+/g, '').replace(/^中国/, '')
  let prefix = ''
  for (const pattern of [
    PREFIX_PATTERNS.province,
    PREFIX_PATTERNS.city,
    PREFIX_PATTERNS.district,
    PREFIX_PATTERNS.street,
  ]) {
    const match = rest.match(pattern)
    if (!match) {
      continue
    }
    prefix += match[1]
    rest = rest.slice(match[0].length)
  }
  return prefix
}

function commaAddressPrefix(address: string): string {
  const parts = address
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean)
    .reverse()
  let province = ''
  let city = ''
  let district = ''
  let street = ''
  for (const part of parts) {
    if (!province && /(特别行政区|自治区|省)$/.test(part)) {
      province = part
    } else if (!city && /(自治州|地区|盟|市)$/.test(part)) {
      city = part
    } else if (!district && /(区|县|旗)$/.test(part)) {
      district = part
    } else if (!street && /(街道|镇|乡)$/.test(part)) {
      street = part
    }
  }
  return `${province}${city}${district}${street}`
}

export function compactPlaceName(value: string | null | undefined): string {
  const address = value?.trim()
  if (!address) {
    return ''
  }
  let place = address.replace(/\s+/g, '')
  for (const prefix of ADMIN_PREFIXES) {
    const next = place.replace(prefix, '')
    if (next !== place && next) {
      place = next
    }
  }
  return elideMiddle(place || address, 14)
}

function compactKnownPlace(value: string | null | undefined): string {
  const place = value?.trim()
  if (!place) {
    return ''
  }
  return elideMiddle(place, 18)
}

function elideMiddle(value: string, limit: number): string {
  const runes = Array.from(value)
  if (runes.length <= limit) {
    return value
  }
  const head = Math.max(4, Math.floor(limit / 3))
  const tail = limit - head - 1
  return `${runes.slice(0, head).join('')}…${runes.slice(-tail).join('')}`
}

function formatCoordinatePlace(
  latitude: number | null | undefined,
  longitude: number | null | undefined,
): string {
  if (latitude == null || longitude == null) {
    return ''
  }
  return `${latitude.toFixed(4)}, ${longitude.toFixed(4)}`
}

export function averageSpeed(drive: DriveSummary): number | null {
  if (!drive.distance_km || !drive.duration_min || drive.duration_min <= 0) {
    return null
  }
  return (drive.distance_km / drive.duration_min) * 60
}
