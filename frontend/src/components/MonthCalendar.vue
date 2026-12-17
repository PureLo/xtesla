<script setup lang="ts">
import { computed } from 'vue'
import { localeTag, t } from '../i18n'
import type { CalendarDay } from '../types'
import { formatKWh, formatMonthName, formatNumber } from '../utils'

interface CalendarCell {
  date: string
  day: number
  stat: CalendarDay | null
  today: boolean
  inMonth: boolean
}

const props = withDefaults(
  defineProps<{
    year: number
    month: number
    days: CalendarDay[]
    selectedDate?: string
    rangeStart?: string
    rangeEnd?: string
    loading?: boolean
  }>(),
  {
    selectedDate: '',
    rangeStart: '',
    rangeEnd: '',
    loading: false,
  },
)

const emit = defineEmits<{
  select: [date: string]
  shift: [offset: number]
}>()

const weekdays = computed(() => {
  const formatter = new Intl.DateTimeFormat(localeTag(), {
    weekday: 'narrow',
  })
  return Array.from({ length: 7 }, (_, index) => {
    const date = new Date(2024, 0, 1 + index)
    return formatter.format(date)
  })
})

const today = localDateKey(new Date())
const normalizedRange = computed(() => {
  let start = props.rangeStart
  let end = props.rangeEnd
  if (!start) {
    start = end
  }
  if (!end) {
    end = start
  }
  if (!start || !end) {
    return { start: '', end: '' }
  }
  return start <= end ? { start, end } : { start: end, end: start }
})

const cells = computed<CalendarCell[]>(() => {
  const firstWeekday =
    (new Date(props.year, props.month - 1, 1).getDay() + 6) % 7
  const monthDays = new Date(props.year, props.month, 0).getDate()
  const weekCount = Math.max(
    5,
    Math.ceil((firstWeekday + monthDays) / 7),
  )
  const statsByDate = new Map(props.days.map((day) => [day.date, day]))
  const result: CalendarCell[] = []
  const gridStart = new Date(props.year, props.month - 1, 1 - firstWeekday)

  for (let index = 0; index < weekCount * 7; index += 1) {
    const dateValue = new Date(gridStart)
    dateValue.setDate(gridStart.getDate() + index)
    const date = localDateKey(dateValue)
    const inMonth =
      dateValue.getFullYear() === props.year &&
      dateValue.getMonth() === props.month - 1
    result.push({
      date,
      day: dateValue.getDate(),
      stat: inMonth ? (statsByDate.get(date) ?? null) : null,
      today: inMonth && date === today,
      inMonth,
    })
  }
  return result
})

function localDateKey(date: Date): string {
  return [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-')
}

function select(cell: CalendarCell) {
  if (cell.inMonth) {
    emit('select', cell.date)
  }
}

function isRangeEndpoint(date: string): boolean {
  const range = normalizedRange.value
  return Boolean(range.start) && (date === range.start || date === range.end)
}

function isInRange(date: string): boolean {
  const range = normalizedRange.value
  return Boolean(range.start) && date >= range.start && date <= range.end
}

function isSelected(date: string): boolean {
  return date === props.selectedDate || isRangeEndpoint(date)
}

function dayLabel(cell: CalendarCell): string {
  if (!cell.stat) {
    return t('calendar.dayEmpty', {
      month: props.month,
      day: cell.day,
    })
  }
  return t('calendar.dayStats', {
    month: props.month,
    day: cell.day,
    drives: cell.stat.drives,
    driveLoss: formatRange(cell.stat.drive_range_loss_km, 'drive'),
    charges: cell.stat.charges,
    chargeGain: formatRange(cell.stat.charge_range_gain_km, 'charge'),
    parked: cell.stat.parked_duration_min,
    parkLoss: formatRange(cell.stat.parked_range_loss_km, 'park'),
    energy: formatKWh(cell.stat.energy_consumed_kwh),
  })
}

function stateRangeValue(stats: CalendarDay | null, kind: 'drive' | 'charge' | 'park'): number {
  if (!stats) {
    return 0
  }
  if (kind === 'drive') {
    return Math.max(0, stats.drive_range_loss_km ?? 0)
  }
  if (kind === 'charge') {
    return Math.max(0, stats.charge_range_gain_km ?? 0)
  }
  return Math.max(0, stats.parked_range_loss_km ?? 0)
}

function stateRangeShare(
  stats: CalendarDay | null,
  kind: 'drive' | 'charge' | 'park',
): string {
  const total =
    stateRangeValue(stats, 'drive') +
    stateRangeValue(stats, 'charge') +
    stateRangeValue(stats, 'park')
  if (total === 0) {
    return '0%'
  }
  return `${(stateRangeValue(stats, kind) / total) * 100}%`
}

function stateCount(stats: CalendarDay | null): number {
  if (!stats) {
    return 0
  }
  return (
    Number(stateRangeValue(stats, 'drive') > 0) +
    Number(stateRangeValue(stats, 'charge') > 0) +
    Number(stateRangeValue(stats, 'park') > 0)
  )
}

function placeholderCount(stats: CalendarDay | null): number {
  return 3 - stateCount(stats)
}

function formatRange(
  value: number | null | undefined,
  kind: 'drive' | 'charge' | 'park',
  withUnit = true,
): string {
  const amount = Math.max(0, value ?? 0)
  const label =
    kind === 'drive'
      ? t('stats.driveShort')
      : kind === 'charge'
        ? t('stats.chargeShort')
        : t('stats.parkShort')
  const unit = withUnit ? 'km' : ''
  if (amount === 0) {
    return `${label}0${unit}`
  }
  const sign = kind === 'charge' ? '+' : '−'
  const digits = amount < 10 ? 1 : 0
  return `${label}${sign}${formatNumber(amount, digits)}${unit}`
}
</script>

<template>
  <div class="calendar-toolbar">
    <button
      class="month-nav"
      type="button"
      :aria-label="t('calendar.prevMonth')"
      :disabled="loading"
      @click="emit('shift', -1)"
    >
      ‹
    </button>
    <strong>{{ formatMonthName(month) }}</strong>
    <button
      class="month-nav"
      type="button"
      :aria-label="t('calendar.nextMonth')"
      :disabled="loading"
      @click="emit('shift', 1)"
    >
      ›
    </button>
  </div>

  <div class="calendar-weekdays">
    <span v-for="weekday in weekdays" :key="weekday">{{ weekday }}</span>
  </div>
  <div class="calendar-grid" :class="{ loading }">
    <template v-for="cell in cells" :key="cell.date">
      <button
        v-if="cell.inMonth"
        class="calendar-day"
        :class="{
          selected: isSelected(cell.date),
          'in-range': isInRange(cell.date) && !isRangeEndpoint(cell.date),
          today: cell.today,
        }"
        type="button"
        :aria-label="dayLabel(cell)"
        :aria-pressed="isSelected(cell.date)"
        @click="select(cell)"
      >
        <span>{{ cell.day }}</span>
        <span class="calendar-state-bars" aria-hidden="true">
          <span
            v-if="stateRangeValue(cell.stat, 'drive') > 0"
            class="calendar-state-track drive"
          >
            <i :style="{ width: stateRangeShare(cell.stat, 'drive') }"></i>
            <b>{{
              formatRange(cell.stat?.drive_range_loss_km, 'drive', false)
            }}</b>
          </span>
          <span
            v-if="stateRangeValue(cell.stat, 'charge') > 0"
            class="calendar-state-track charge"
          >
            <i :style="{ width: stateRangeShare(cell.stat, 'charge') }"></i>
            <b>{{
              formatRange(cell.stat?.charge_range_gain_km, 'charge', false)
            }}</b>
          </span>
          <span
            v-if="stateRangeValue(cell.stat, 'park') > 0"
            class="calendar-state-track park"
          >
            <i :style="{ width: stateRangeShare(cell.stat, 'park') }"></i>
            <b>{{
              formatRange(cell.stat?.parked_range_loss_km, 'park', false)
            }}</b>
          </span>
          <span
            v-for="slot in placeholderCount(cell.stat)"
            :key="`placeholder-${slot}`"
            class="calendar-state-track placeholder"
          ></span>
        </span>
      </button>
      <span v-else class="calendar-day outside" aria-hidden="true">
        <span>{{ cell.day }}</span>
      </span>
    </template>
  </div>
</template>
