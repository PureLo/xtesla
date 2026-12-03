import type { DriveSummary } from './types'
import { wgs84ToGcj02 } from './utils/geo'

const MAX_CACHE_ENTRIES = 500
const MAX_CONCURRENT = 4
const CACHE_TTL_MS = 24 * 60 * 60 * 1000

interface CachedAddress {
  address: string
  expiresAt: number
}

const cache = new Map<string, CachedAddress>()
const inFlight = new Map<string, Promise<string>>()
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

function getCached(key: string): string | undefined {
  const entry = cache.get(key)
  if (!entry) {
    return undefined
  }
  if (entry.expiresAt <= Date.now()) {
    cache.delete(key)
    return undefined
  }
  return entry.address
}

function setCached(key: string, address: string) {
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

async function reverseGeocode(
  latitude: number,
  longitude: number,
): Promise<string> {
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
      throw new Error('反向地理编码未启用')
    }
    const point = wgs84ToGcj02(latitude, longitude)
    const response = await fetch(
      `/api/geocode/reverse?lat=${point.lat.toFixed(6)}&lng=${point.lng.toFixed(6)}`,
    )
    if (!response.ok) {
      throw new Error('反向地理编码请求失败')
    }
    const payload = (await response.json()) as {
      enabled?: boolean
      address?: string
    }
    if (payload.enabled === false) {
      disabled = true
      throw new Error('反向地理编码未启用')
    }
    const name = payload.address?.trim()
    if (!name || name === '[]') {
      throw new Error('高德未返回地址')
    }
    setCached(key, name)
    return name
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
    const name = await reverseGeocode(latitude, longitude)
    if (kind === 'start') {
      drive.start_address = name
    } else {
      drive.end_address = name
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
