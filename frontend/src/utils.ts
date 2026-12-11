import { isEnglish, localeTag, t } from './i18n'
import type { ChargeSummary, DriveSummary, VehicleStatus } from './types'

export function formatDateTime(value: string | null | undefined): string {
  if (!value) {
    return '--'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '--'
  }
  return new Intl.DateTimeFormat(localeTag(), {
    month: isEnglish() ? 'short' : '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(date)
}

export function formatTime(value: string | null | undefined): string {
  if (!value) {
    return '--'
  }
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '--'
  }
  return new Intl.DateTimeFormat(localeTag(), {
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(date)
}

export function formatMonthDay(value: string): string {
  const [year, month, day] = value.split('-').map(Number)
  if (!year || !month || !day) {
    return value
  }
  return new Intl.DateTimeFormat(localeTag(), {
    month: 'short',
    day: 'numeric',
  }).format(new Date(year, month - 1, day))
}

export function formatMonthName(month: number): string {
  if (!Number.isInteger(month) || month < 1 || month > 12) {
    return '--'
  }
  return new Intl.DateTimeFormat(localeTag(), {
    month: 'short',
  }).format(new Date(2024, month - 1, 1))
}

export function formatWeekday(value: string): string {
  const date = /^\d{4}-\d{2}-\d{2}$/.test(value)
    ? new Date(`${value}T00:00:00`)
    : new Date(value)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  return new Intl.DateTimeFormat(localeTag(), { weekday: 'short' }).format(date)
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
    return t('duration.minutes', {
      minutes: Math.max(0, Math.round(minutes)),
    })
  }
  const hours = Math.floor(minutes / 60)
  const rest = Math.round(minutes % 60)
  return rest > 0
    ? t('duration.hoursMinutes', { hours, minutes: rest })
    : t('duration.hours', { hours })
}

export function formatCompactDuration(
  minutes: number | null | undefined,
): string {
  if (minutes == null || Number.isNaN(minutes)) {
    return '--'
  }
  const value = Math.max(0, Math.round(minutes))
  if (value < 60) {
    return t('duration.compactMinutes', { minutes: value })
  }
  const hours = Math.floor(value / 60)
  const rest = value % 60
  if (hours < 24) {
    return rest > 0
      ? t('duration.compactHoursMinutes', { hours, minutes: rest })
      : t('duration.compactHours', { hours })
  }
  const days = Math.floor(hours / 24)
  const restHours = hours % 24
  return restHours > 0
    ? t('duration.compactDaysHours', { days, hours: restHours })
    : t('duration.compactDays', { days })
}

export function formatAge(seconds: number | null | undefined): string {
  if (seconds == null) {
    return t('common.noData')
  }
  if (seconds < 60) {
    return t('common.justNow')
  }
  if (seconds < 3600) {
    return t('common.minutesAgo', { n: Math.floor(seconds / 60) })
  }
  if (seconds < 86400) {
    return t('common.hoursAgo', { n: Math.floor(seconds / 3600) })
  }
  return t('common.daysAgo', { n: Math.floor(seconds / 86400) })
}

export function statusLabel(status: VehicleStatus): string {
  if (status.is_charging) {
    return t('common.chargingNow')
  }
  if (status.is_driving) {
    return t('common.driving')
  }
  switch (status.state) {
    case 'online':
      return t('common.online')
    case 'asleep':
      return t('common.asleep')
    case 'offline':
      return t('common.offline')
    default:
      return t('common.unknown')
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
    t('drives.view', { id: drive.id })
  )
}

export function driveStartName(drive: DriveSummary): string {
  return (
    drive.start_address?.trim() ||
    formatCoordinatePlace(drive.start_latitude, drive.start_longitude) ||
    t('detail.startPoint')
  )
}

export function driveEndName(drive: DriveSummary): string {
  return (
    drive.end_address?.trim() ||
    formatCoordinatePlace(drive.end_latitude, drive.end_longitude) ||
    t('detail.endPoint')
  )
}

export function driveStartLabel(drive: DriveSummary): string {
  return (
    compactKnownPlace(drive.start_place) ||
    compactPlaceName(drive.start_address) ||
    formatCoordinatePlace(drive.start_latitude, drive.start_longitude) ||
    t('detail.startPoint')
  )
}

export function driveEndLabel(drive: DriveSummary): string {
  return (
    compactKnownPlace(drive.end_place) ||
    compactPlaceName(drive.end_address) ||
    formatCoordinatePlace(drive.end_latitude, drive.end_longitude) ||
    t('detail.endPoint')
  )
}

export function driveStartDetail(drive: DriveSummary): string {
  return detailPlaceName(
    drive.start_place,
    drive.start_address,
    drive.start_latitude,
    drive.start_longitude,
    t('detail.startPoint'),
  )
}

export function driveEndDetail(drive: DriveSummary): string {
  return detailPlaceName(
    drive.end_place,
    drive.end_address,
    drive.end_latitude,
    drive.end_longitude,
    t('detail.endPoint'),
  )
}

export function driveRoute(drive: DriveSummary): string {
  if (
    !drive.start_address &&
    !drive.end_address &&
    drive.start_latitude == null &&
    drive.end_latitude == null
  ) {
    return t('drives.view', { id: drive.id })
  }
  const start = driveStartLabel(drive)
  const end = driveEndLabel(drive)
  return `${start} → ${end}`
}

export function chargePlaceName(charge: ChargeSummary): string {
  return (
    compactPlaceName(charge.address) ||
    formatCoordinatePlace(charge.latitude, charge.longitude) ||
    t('common.noData')
  )
}

export function chargePlaceDetail(charge: ChargeSummary): string {
  return (
    charge.address?.trim() ||
    formatCoordinatePlace(charge.latitude, charge.longitude) ||
    t('common.noData')
  )
}

export function chargeTypeLabel(value: ChargeSummary['charger_type']): string {
  if (value === 'fast') {
    return t('charges.fast')
  }
  if (value === 'slow') {
    return t('charges.slow')
  }
  return t('common.charging')
}

export function chargeLevelLabel(charge: ChargeSummary): string {
  const start = charge.start_battery_level
  const end = charge.end_battery_level
  if (start == null && end == null) {
    return '--'
  }
  const startLabel = start == null ? '--' : `${start}%`
  const endLabel =
    end == null ? (charge.ongoing ? t('common.chargingNow') : '--') : `${end}%`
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
