import {
  computed,
  onUnmounted,
  readonly,
  ref,
  watch,
  type Ref,
} from 'vue'

const pageLoading = ref(false)
const reloading = ref(false)
const refreshBusy = readonly(
  computed(() => pageLoading.value || reloading.value),
)
let activeOwner = 0
const PRESERVED_CACHE_PREFIXES = ['xtesla:cache:district:']

export function usePageLoading(loading: Ref<boolean>) {
  const owner = ++activeOwner

  const stop = watch(
    loading,
    (value) => {
      if (owner === activeOwner) {
        pageLoading.value = value
      }
    },
    { immediate: true },
  )

  onUnmounted(() => {
    stop()
    if (owner === activeOwner) {
      pageLoading.value = false
    }
  })
}

async function clearPageCache() {
  try {
    const preserved = new Map<string, string>()
    for (let index = 0; index < window.localStorage.length; index++) {
      const key = window.localStorage.key(index)
      if (
        key &&
        PRESERVED_CACHE_PREFIXES.some((prefix) => key.startsWith(prefix))
      ) {
        const value = window.localStorage.getItem(key)
        if (value != null) {
          preserved.set(key, value)
        }
      }
    }
    window.localStorage.clear()
    for (const [key, value] of preserved) {
      try {
        window.localStorage.setItem(key, value)
      } catch {
        // A single oversized entry should not block the page refresh.
      }
    }
  } catch {
    // Storage may be blocked by browser privacy settings.
  }
  try {
    window.sessionStorage.clear()
  } catch {
    // Storage may be blocked by browser privacy settings.
  }

  if ('caches' in window) {
    try {
      const keys = await window.caches.keys()
      await Promise.all(keys.map((key) => window.caches.delete(key)))
    } catch {
      // Cache Storage may be unavailable in private browser modes.
    }
  }

  if ('serviceWorker' in navigator) {
    try {
      const registrations = await navigator.serviceWorker.getRegistrations()
      await Promise.all(
        registrations.map((registration) => registration.unregister()),
      )
    } catch {
      // No service worker is required for the application to run.
    }
  }
}

export function useTopbarRefresh() {
  async function refreshPage() {
    if (refreshBusy.value) {
      return
    }
    reloading.value = true
    await clearPageCache()
    window.location.reload()
    window.setTimeout(() => {
      reloading.value = false
    }, 1500)
  }

  return {
    refreshBusy,
    refreshPage,
  }
}
