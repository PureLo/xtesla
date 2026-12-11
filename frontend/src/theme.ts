import { ref } from 'vue'

export type Theme = 'light' | 'dark'

const THEME_STORAGE_KEY = 'xtesla:theme'
const systemTheme = window.matchMedia('(prefers-color-scheme: dark)')

function storedTheme(): Theme | null {
  try {
    const value = window.localStorage.getItem(THEME_STORAGE_KEY)
    return value === 'light' || value === 'dark' ? value : null
  } catch {
    return null
  }
}

function preferredTheme(): Theme {
  return storedTheme() ?? (systemTheme.matches ? 'dark' : 'light')
}

export const theme = ref<Theme>(preferredTheme())

function applyTheme(value: Theme) {
  const root = document.documentElement
  root.dataset.theme = value
  root.style.colorScheme = value
  document
    .querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', value === 'dark' ? '#0c1118' : '#f2f5f8')
}

export function setTheme(value: Theme) {
  theme.value = value
  applyTheme(value)
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, value)
  } catch {
    return
  }
}

export function initTheme() {
  const saved = storedTheme()
  theme.value = preferredTheme()
  applyTheme(theme.value)
  systemTheme.addEventListener('change', (event) => {
    if (storedTheme()) {
      return
    }
    theme.value = event.matches ? 'dark' : 'light'
    applyTheme(theme.value)
  })
}
