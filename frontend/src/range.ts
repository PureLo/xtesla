export type RangeValue = 'today' | '7' | '30' | 'custom'

export interface RangeOption {
  value: RangeValue
  label: string
}

export const RANGE_OPTIONS: RangeOption[] = [
  { value: 'today', label: '今天' },
  { value: '7', label: '7 天' },
  { value: '30', label: '30 天' },
  { value: 'custom', label: '自定义' },
]

export const DEFAULT_RANGE: RangeValue = '7'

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
  const [, month, day] = value.split('-')
  return `${Number(month)} 月 ${Number(day)} 日`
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
