import { api } from './api'
import { readCache, writeCache } from './cache'
import type { Footprints } from './types'

const FOOTPRINTS_CACHE_TTL = 24 * 60 * 60 * 1000
const MAX_REFRESH_POLLS = 20

export function footprintsCacheKey(vehicleID: number): string {
  return `xtesla:cache:footprints:v1:${vehicleID}`
}

export interface FootprintsLoadOptions {
  refresh?: boolean
  onUpdate?: (value: Footprints) => void
  isCancelled?: () => boolean
}

function hasContent(value: Footprints): boolean {
  return (
    (value.summary?.total_drives ?? 0) > 0 ||
    (value.provinces?.length ?? 0) > 0
  )
}

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms))
}

function pollDelay(value: Footprints): number {
  const retryAfter = value.retry_after_ms ?? 600
  return Math.min(1500, Math.max(300, retryAfter))
}

export async function loadFootprintsData(
  vehicleID: number,
  options: FootprintsLoadOptions = {},
): Promise<Footprints> {
  const key = footprintsCacheKey(vehicleID)
  if (!options.refresh) {
    const cached = readCache<Footprints>(key)
    if (cached) {
      options.onUpdate?.(cached)
    }
  }

  let result = await api.footprints(vehicleID, options.refresh)
  if (hasContent(result) || !result.refreshing) {
    options.onUpdate?.(result)
    writeCache(key, result, FOOTPRINTS_CACHE_TTL)
  }

  for (
    let attempt = 0;
    result.refreshing &&
    attempt < MAX_REFRESH_POLLS &&
    !options.isCancelled?.();
    attempt++
  ) {
    await wait(pollDelay(result))
    if (options.isCancelled?.()) {
      break
    }
    try {
      result = await api.footprints(vehicleID)
    } catch {
      break
    }
    if (hasContent(result) || !result.refreshing) {
      options.onUpdate?.(result)
      writeCache(key, result, FOOTPRINTS_CACHE_TTL)
    }
  }

  return result
}
