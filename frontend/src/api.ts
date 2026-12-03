import type {
  CalendarStats,
  DriveDetail,
  DrivePage,
  Footprints,
  Stats,
  TrackRange,
  Vehicle,
  VehicleStatus,
} from './types'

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
    if (response.status === 401 && !path.startsWith('/api/auth/')) {
      window.dispatchEvent(new CustomEvent('xtesla:unauthorized'))
    }
    let message = `请求失败（${response.status}）`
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
  authSession: () =>
    request<{ authenticated: boolean }>('/api/auth/session'),
  authLogout: () =>
    request<{ authenticated: boolean }>('/api/auth/logout', {
      method: 'POST',
    }),
  vehicles: () => request<Vehicle[]>('/api/vehicles'),
  status: (vehicleID: number) => request<VehicleStatus>(`/api/vehicles/${vehicleID}/status`),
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
}
