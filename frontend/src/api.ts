import type {
  BatteryRangeHistory,
  CalendarStats,
  ChargeDetail,
  ChargeMap,
  ChargePage,
  DriveDetail,
  DrivePage,
  Footprints,
  SentryAlert,
  SentryPage,
  Stats,
  TrackRange,
  VehicleActivity,
  Vehicle,
  VehicleStatus,
} from './types'
import { t } from './i18n'

const baseURL = import.meta.env.VITE_API_BASE ?? ''

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message)
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  if (init.body) {
    headers.set('Content-Type', 'application/json')
  }

  const response = await fetch(`${baseURL}${path}`, {
    ...init,
    headers,
  })

  if (!response.ok) {
    let message = t('error.requestFailed', { status: response.status })
    try {
      const body = (await response.json()) as { error?: string }
      if (body.error) {
        message = body.error
      }
    } catch {
      // Keep the HTTP status fallback.
    }
    throw new ApiError(message, response.status)
  }

  return (await response.json()) as T
}

export const api = {
  vehicles: () => request<Vehicle[]>('/api/vehicles'),
  status: (vehicleID: number) => request<VehicleStatus>(`/api/vehicles/${vehicleID}/status`),
  activity: (vehicleID: number, hours = 24) =>
    request<VehicleActivity>(
      `/api/vehicles/${vehicleID}/activity?hours=${hours}`,
    ),
  batteryRange: (
    vehicleID: number,
    start: string,
    end: string,
    limit = 240,
  ) => {
    const params = new URLSearchParams({
      start,
      end,
      limit: String(limit),
    })
    return request<BatteryRangeHistory>(
      `/api/vehicles/${vehicleID}/battery-range?${params.toString()}`,
    )
  },
  drives: (
    vehicleID: number,
    limit: number,
    offset: number,
    start = '',
    end = '',
  ) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    })
    if (start) {
      params.set('start', start)
    }
    if (end) {
      params.set('end', end)
    }
    return request<DrivePage>(
      `/api/vehicles/${vehicleID}/drives?${params.toString()}`,
    )
  },
  drive: (driveID: number) => request<DriveDetail>(`/api/drives/${driveID}`),
  charges: (
    vehicleID: number,
    limit: number,
    offset: number,
    start = '',
    end = '',
  ) => {
    const params = new URLSearchParams({
      limit: String(limit),
      offset: String(offset),
    })
    if (start) {
      params.set('start', start)
    }
    if (end) {
      params.set('end', end)
    }
    return request<ChargePage>(
      `/api/vehicles/${vehicleID}/charges?${params.toString()}`,
    )
  },
  chargeMap: (vehicleID: number, start: string, end: string) => {
    const params = new URLSearchParams({ start, end })
    return request<ChargeMap>(
      `/api/vehicles/${vehicleID}/charges/map?${params.toString()}`,
    )
  },
  charge: (chargeID: number) =>
    request<ChargeDetail>(`/api/charges/${chargeID}`),
  stats: (vehicleID: number, months = 6) =>
    request<Stats>(`/api/vehicles/${vehicleID}/stats?months=${months}`),
  calendar: (vehicleID: number, year: number, month: number) =>
    request<CalendarStats>(
      `/api/vehicles/${vehicleID}/calendar?year=${year}&month=${month}`,
    ),
  tracks: (vehicleID: number, start: string, end: string) => {
    const params = new URLSearchParams({ start, end })
    return request<TrackRange>(
      `/api/vehicles/${vehicleID}/tracks?${params.toString()}`,
    )
  },
  footprints: (vehicleID: number, refresh = false) =>
    request<Footprints>(
      `/api/vehicles/${vehicleID}/footprints${refresh ? '?refresh=1' : ''}`,
    ),
  sentry: (
    vehicleID: number,
    days: number,
    limit: number,
    offset: number,
    start = '',
    end = '',
  ) => {
    const params = new URLSearchParams({
      days: String(days),
      limit: String(limit),
      offset: String(offset),
    })
    if (start) {
      params.set('start', start)
    }
    if (end) {
      params.set('end', end)
    }
    return request<SentryPage>(
      `/api/vehicles/${vehicleID}/sentry?${params.toString()}`,
    )
  },
  sentryAlert: (vehicleID: number) =>
    request<SentryAlert>(`/api/vehicles/${vehicleID}/sentry/alert`),
}
