import type { ChargeSummary, DriveSummary } from './types'
import { t } from './i18n'
import { wgs84ToGcj02 } from './utils/geo'

const MAX_CACHE_ENTRIES = 500
const MAX_CONCURRENT = 4
const CACHE_TTL_MS = 24 * 60 * 60 * 1000
const MAX_PENDING_POLLS = 12

interface CachedAddress {
  address: string
  name: string
  expiresAt: number
}

interface ReverseGeocodeResult {
  address: string
  name: string
}

const cache = new Map<string, CachedAddress>()
const inFlight = new Map<string, Promise<ReverseGeocodeResult>>()
const queue: Array<() => void> = []
let activeRequests = 0
let disabled = false

try {
  window.localStorage.removeItem('xtesla:regeo:v1')
} catch {
  // 旧版本持久化缓存清理失败时忽略。
}

function cacheKey(latitude: number, longitude: number): string {
  return `${latitude.toFixed(5)},${longitude.toFixed(5)}`
}

function getCached(key: string): ReverseGeocodeResult | undefined {
  const entry = cache.get(key)
  if (!entry) {
    return undefined
  }
  if (entry.expiresAt <= Date.now()) {
    cache.delete(key)
    return undefined
  }
  return { address: entry.address, name: entry.name }
}

function setCached(key: string, address: string, name: string) {
  if (cache.size >= MAX_CACHE_ENTRIES) {
    const now = Date.now()
    for (const [cacheKey, entry] of cache) {
      if (entry.expiresAt <= now) {
        cache.delete(cacheKey)
      }
    }
    while (cache.size >= MAX_CACHE_ENTRIES) {
      const oldest = cache.keys().next().value
      if (oldest == null) {
        break
      }
      cache.delete(oldest)
    }
  }
  cache.set(key, {
    address,
    name,
    expiresAt: Date.now() + CACHE_TTL_MS,
  })
}

function runLimited<T>(task: () => Promise<T>): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    const run = () => {
      activeRequests += 1
      task()
        .then(resolve, reject)
        .finally(() => {
          activeRequests -= 1
          const next = queue.shift()
          next?.()
        })
    }
    if (activeRequests < MAX_CONCURRENT) {
      run()
    } else {
      queue.push(run)
    }
  })
}

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms))
}

async function reverseGeocode(
  latitude: number,
  longitude: number,
): Promise<ReverseGeocodeResult> {
  const key = cacheKey(latitude, longitude)
  const cached = getCached(key)
  if (cached) {
    return cached
  }
  const existing = inFlight.get(key)
  if (existing) {
    return existing
  }

  const request = runLimited(async () => {
    if (disabled) {
      throw new Error(t('error.geocodeDisabled'))
    }
    const point = wgs84ToGcj02(latitude, longitude)
    type ReversePayload = {
      enabled?: boolean
      address?: string
      name?: string
      pending?: boolean
      stale?: boolean
      retry_after_ms?: number
    }
    for (let attempt = 0; attempt <= MAX_PENDING_POLLS; attempt++) {
      const response = await fetch(
        `/api/geocode/reverse?lat=${point.lat.toFixed(6)}&lng=${point.lng.toFixed(6)}`,
      )
      if (!response.ok) {
        throw new Error(t('error.geocodeFailed'))
      }
      const payload = (await response.json()) as ReversePayload
      if (payload.enabled === false) {
        disabled = true
        throw new Error(t('error.geocodeDisabled'))
      }
      const name = payload.address?.trim()
      if (name && name !== '[]') {
        const place = payload.name?.trim() || ''
        setCached(key, name, place)
        return { address: name, name: place }
      }
      if (!payload.pending || attempt === MAX_PENDING_POLLS) {
        break
      }
      const delay = Math.min(
        1500,
        Math.max(300, payload.retry_after_ms ?? 600),
      )
      await wait(delay)
    }
    throw new Error(t('error.geocodeNoAddress'))
  }).finally(() => {
    inFlight.delete(key)
  })

  inFlight.set(key, request)
  return request
}

async function fillEndpoint(
  drive: DriveSummary,
  kind: 'start' | 'end',
) {
  const hasAddress = kind === 'start' ? drive.start_address : drive.end_address
  if (hasAddress?.trim()) {
    return
  }
  const latitude =
    kind === 'start' ? drive.start_latitude : drive.end_latitude
  const longitude =
    kind === 'start' ? drive.start_longitude : drive.end_longitude
  if (latitude == null || longitude == null) {
    return
  }

  try {
    const result = await reverseGeocode(latitude, longitude)
    if (kind === 'start') {
      drive.start_address = result.address
      drive.start_place = result.name
    } else {
      drive.end_address = result.address
      drive.end_place = result.name
    }
  } catch {
    // 反查失败时保留经纬度兜底展示。
  }
}

export async function enrichDriveAddresses(
  drives: DriveSummary[],
): Promise<void> {
  const tasks: Promise<void>[] = []
  for (const drive of drives) {
    tasks.push(fillEndpoint(drive, 'start'))
    tasks.push(fillEndpoint(drive, 'end'))
  }
  await Promise.all(tasks)
}

export async function enrichChargeAddresses(
  charges: ChargeSummary[],
): Promise<void> {
  await Promise.all(
    charges.map(async (charge) => {
      if (charge.address?.trim()) {
        return
      }
      if (charge.latitude == null || charge.longitude == null) {
        return
      }
      try {
        const result = await reverseGeocode(
          charge.latitude,
          charge.longitude,
        )
        charge.address = result.address
      } catch {
        // 反查失败时保留经纬度兜底展示。
      }
    }),
  )
}

export async function enrichChargeMapPlaces(
  places: Array<{ name?: string; latitude: number; longitude: number }>,
): Promise<void> {
  await Promise.all(
    places.map(async (place) => {
      if (
        place.name?.trim() &&
        place.name !== '未命名充电地点'
      ) {
        return
      }
      try {
        const result = await reverseGeocode(
          place.latitude,
          place.longitude,
        )
        place.name = result.name || result.address || place.name
      } catch {
        // 反查失败时保留原地点名。
      }
    }),
  )
}
