import { computed, ref } from 'vue'

export type Theme = 'light' | 'dark'
export type ThemePreference = Theme | 'system'

const THEME_STORAGE_KEY = 'xtesla:theme'
const systemTheme = window.matchMedia('(prefers-color-scheme: dark)')
const systemDark = ref(systemTheme.matches)

function storedTheme(): ThemePreference | null {
  try {
    const value = window.localStorage.getItem(THEME_STORAGE_KEY)
    return value === 'light' || value === 'dark' || value === 'system'
      ? value
      : null
  } catch {
    return null
  }
}

function systemPreference(): Theme {
  return systemDark.value ? 'dark' : 'light'
}

export const themePreference = ref<ThemePreference>(
  storedTheme() ?? 'system',
)
export const theme = computed<Theme>(() =>
  themePreference.value === 'system'
    ? systemPreference()
    : themePreference.value,
)

function applyTheme(value: Theme) {
  const root = document.documentElement
  root.dataset.theme = value
  root.style.colorScheme = value
  document
    .querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', value === 'dark' ? '#0c1118' : '#f2f5f8')
}

export function setTheme(value: ThemePreference) {
  themePreference.value = value
  applyTheme(theme.value)
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, value)
  } catch {
    return
  }
}

export function initTheme() {
  themePreference.value = storedTheme() ?? 'system'
  applyTheme(theme.value)
  systemTheme.addEventListener('change', (event) => {
    systemDark.value = event.matches
    if (themePreference.value !== 'system') {
      return
    }
    applyTheme(theme.value)
  })
}
