import type { DriveSummary, VehicleStatus } from './types'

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

export function driveRoute(drive: DriveSummary): string {
  if (
    !drive.start_address &&
    !drive.end_address &&
    drive.start_latitude == null &&
    drive.end_latitude == null
  ) {
    return `行程 #${drive.id}`
  }
  const start = driveStartName(drive)
  const end = driveEndName(drive)
  return `${start} → ${end}`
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
