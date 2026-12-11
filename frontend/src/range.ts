import { localeTag } from './i18n'
import type { MessageKey } from './i18n'

export type RangeValue = 'today' | '7' | '30' | 'custom'

export interface RangeOption {
  value: RangeValue
  labelKey: MessageKey
}

export const RANGE_OPTIONS: RangeOption[] = [
  { value: 'today', labelKey: 'range.today' },
  { value: '7', labelKey: 'range.7days' },
  { value: '30', labelKey: 'range.30days' },
  { value: 'custom', labelKey: 'range.custom' },
]

export const DEFAULT_RANGE: RangeValue = '7'
const RANGE_PREFERENCE_PREFIX = 'xtesla:range:'

export type RangeScope = 'drives' | 'charges'

export interface RangePreference {
  mode: RangeValue
  start: string
  end: string
}

function isRangeValue(value: unknown): value is RangeValue {
  return (
    value === 'today' ||
    value === '7' ||
    value === '30' ||
    value === 'custom'
  )
}

function isDateKey(value: unknown): value is string {
  return typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value)
}

export function localDateKey(date: Date): string {
  return [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-')
}

export function addDays(date: Date, days: number): Date {
  const result = new Date(date)
  result.setDate(result.getDate() + days)
  return result
}

export function formatRangeDate(value: string): string {
  const [year, month, day] = value.split('-').map(Number)
  if (!year || !month || !day) {
    return value
  }
  return new Intl.DateTimeFormat(localeTag(), {
    month: 'short',
    day: 'numeric',
  }).format(new Date(year, month - 1, day))
}

export function defaultCustomRange(days = 7): {
  start: string
  end: string
} {
  const today = new Date()
  return {
    start: localDateKey(addDays(today, -(days - 1))),
    end: localDateKey(today),
  }
}

export function normalizeDateRange(start: string, end: string): {
  start: string
  end: string
} {
  return start <= end ? { start, end } : { start: end, end: start }
}

export function readRangePreference(scope: RangeScope): RangePreference {
  const fallback = defaultCustomRange()
  try {
    const raw = window.sessionStorage.getItem(
      `${RANGE_PREFERENCE_PREFIX}${scope}`,
    )
    if (!raw) {
      return { mode: DEFAULT_RANGE, ...fallback }
    }
    const parsed = JSON.parse(raw) as Partial<RangePreference>
    const mode = isRangeValue(parsed.mode) ? parsed.mode : DEFAULT_RANGE
    const start = isDateKey(parsed.start) ? parsed.start : fallback.start
    const end = isDateKey(parsed.end) ? parsed.end : fallback.end
    return { mode, ...normalizeDateRange(start, end) }
  } catch {
    return { mode: DEFAULT_RANGE, ...fallback }
  }
}

export function writeRangePreference(
  scope: RangeScope,
  mode: RangeValue,
  start: string,
  end: string,
) {
  try {
    window.sessionStorage.setItem(
      `${RANGE_PREFERENCE_PREFIX}${scope}`,
      JSON.stringify({ mode, start, end }),
    )
  } catch {
    return
  }
}
