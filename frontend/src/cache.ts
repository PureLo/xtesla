interface CacheEntry<T> {
  expiresAt: number
  value: T
}

export function readCache<T>(key: string): T | null {
  try {
    const raw = window.localStorage.getItem(key)
    if (!raw) {
      return null
    }
    const entry = JSON.parse(raw) as CacheEntry<T>
    if (
      typeof entry?.expiresAt !== 'number' ||
      entry.expiresAt <= Date.now()
    ) {
      window.localStorage.removeItem(key)
      return null
    }
    return entry.value
  } catch {
    return null
  }
}

export function readCacheStale<T>(
  key: string,
  maxStaleMs = 24 * 60 * 60 * 1000,
): T | null {
  try {
    const raw = window.localStorage.getItem(key)
    if (!raw) {
      return null
    }
    const entry = JSON.parse(raw) as CacheEntry<T>
    if (typeof entry?.expiresAt !== 'number') {
      window.localStorage.removeItem(key)
      return null
    }
    if (entry.expiresAt + maxStaleMs <= Date.now()) {
      window.localStorage.removeItem(key)
      return null
    }
    return entry.value
  } catch {
    return null
  }
}

export function writeCache<T>(key: string, value: T, ttlMs: number): void {
  try {
    const entry: CacheEntry<T> = {
      expiresAt: Date.now() + ttlMs,
      value,
    }
    window.localStorage.setItem(key, JSON.stringify(entry))
  } catch {
    // Cache is an optimization; quota or privacy settings can block writes.
  }
}
