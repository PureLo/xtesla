<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import MonthCalendar from '../components/MonthCalendar.vue'
import { groupShortDrives } from '../driveMerge'
import { enrichDriveAddresses } from '../geocode'
import type {
  CalendarStats,
  DriveSummary,
  MonthStat,
  StatsTotals,
} from '../types'
import { usePageLoading } from '../refresh'
import {
  driveEndLabel,
  driveStartLabel,
  formatDuration,
  formatKm,
  formatNumber,
  formatTime,
} from '../utils'

type StatsMode = 'year' | 'month'
type StateKind = 'drive' | 'charge' | 'park'

interface SummaryCard {
  key: string
  label: string
  value: string
  unit?: string
  foot: string
}

const now = new Date()
const loading = ref(true)
const calendarLoading = ref(false)
const error = ref('')
const calendar = ref<CalendarStats | null>(null)
const viewMode = ref<StatsMode>('month')
const year = ref(now.getFullYear())
const month = ref(now.getMonth() + 1)
const selectedDate = ref('')
const statsView = ref<HTMLElement | null>(null)
const dayDrives = ref<DriveSummary[]>([])
const dayDrivesTotal = ref(0)
const dayDrivesLoading = ref(false)
const dayDrivesError = ref('')
let vehicleID: number | null = null
let requestVersion = 0
let dayDrivesVersion = 0
let fitFrame = 0
let fitViewportKey = ''
let stableFitScale = 1
let lastFitMode: StatsMode | '' = ''
let lastFitMonthKey = ''

const yearOptions = computed(() => {
  const values = new Set<number>(calendar.value?.years ?? [])
  values.add(now.getFullYear())
  values.add(year.value)
  return [...values].sort((a, b) => b - a)
})

const selectedMonthKey = computed(
  () => `${year.value}-${String(month.value).padStart(2, '0')}`,
)

const activeMonthCount = computed(
  () =>
    calendar.value?.months.filter(
      (item) => item.drives > 0 || item.charges > 0,
    ).length ?? 0,
)

const activeDayCount = computed(
  () =>
    calendar.value?.days.filter(
      (day) => day.drives > 0 || day.charges > 0,
    ).length ?? 0,
)

const activeTotals = computed<StatsTotals | null>(() => {
  if (!calendar.value) {
    return null
  }
  return viewMode.value === 'year'
    ? calendar.value.year_totals
    : calendar.value.month_totals
})

const daysInMonth = computed(
  () => new Date(year.value, month.value, 0).getDate(),
)

const monthlyAverageTrips = computed(() => {
  if (!calendar.value || activeMonthCount.value === 0) {
    return 0
  }
  return calendar.value.year_totals.drives / activeMonthCount.value
})

const averageTripsPerActiveDay = computed(() => {
  if (!calendar.value || activeDayCount.value === 0) {
    return 0
  }
  return calendar.value.month_totals.drives / activeDayCount.value
})

const averageTripDistance = computed(() => {
  if (!calendar.value?.month_totals.drives) {
    return 0
  }
  return (
    calendar.value.month_totals.distance_km /
    calendar.value.month_totals.drives
  )
})

const dailyAverageDistance = computed(() => {
  if (!calendar.value) {
    return 0
  }
  return calendar.value.month_totals.distance_km / daysInMonth.value
})

const maximumMonthDistance = computed(() =>
  Math.max(0, ...(calendar.value?.months.map((item) => item.distance_km) ?? [0])),
)

const summaryCards = computed<SummaryCard[]>(() => {
  const data = calendar.value
  if (!data) {
    return []
  }

  if (viewMode.value === 'year') {
    return [
      {
        key: 'distance',
        label: '年度里程',
        value: formatNumber(data.year_totals.distance_km, 0),
        unit: 'km',
        foot: `${activeMonthCount.value} 个月有行程`,
      },
      {
        key: 'drives',
        label: '年度行程',
        value: String(data.year_totals.drives),
        unit: '次',
        foot: `月均 ${formatNumber(monthlyAverageTrips.value, 0)} 次`,
      },
      {
        key: 'duration',
        label: '年度时长',
        value: String(Math.round(data.year_totals.duration_min / 60)),
        unit: '小时',
        foot: `月均 ${formatDuration(
          data.year_totals.duration_min / Math.max(1, activeMonthCount.value),
        )}`,
      },
      {
        key: 'months',
        label: '活跃月份',
        value: String(activeMonthCount.value),
        unit: '个月',
        foot: '全年共 12 个月',
      },
    ]
  }

  return [
    {
      key: 'distance',
      label: '本月里程',
      value: formatNumber(data.month_totals.distance_km, 1),
      unit: 'km',
      foot: `${activeDayCount.value} 天有行程`,
    },
    {
      key: 'drives',
      label: '本月行程',
      value: String(data.month_totals.drives),
      unit: '次',
      foot: `单日平均 ${formatNumber(averageTripsPerActiveDay.value, 1)} 次`,
    },
    {
      key: 'duration',
      label: '本月时长',
      value: formatCompactDuration(data.month_totals.duration_min),
      foot: `单次平均 ${formatDuration(
        data.month_totals.duration_min / Math.max(1, data.month_totals.drives),
      )}`,
    },
    {
      key: 'average-distance',
      label: '单次均里程',
      value: formatNumber(averageTripDistance.value, 1),
      unit: 'km',
      foot: `日均 ${formatKm(dailyAverageDistance.value, 1)}`,
    },
  ]
})

const selectedDay = computed(
  () => calendar.value?.days.find((day) => day.date === selectedDate.value) ?? null,
)

const dayDriveGroups = computed(() => groupShortDrives(dayDrives.value))

const selectedDayLabel = computed(() => {
  if (!selectedDate.value) {
    return '选择日期'
  }
  const [, monthValue, dayValue] = selectedDate.value.split('-')
  return `${Number(monthValue)} 月 ${Number(dayValue)} 日`
})

const selectedWeekday = computed(() => {
  if (!selectedDate.value) {
    return ''
  }
  const date = new Date(`${selectedDate.value}T00:00:00`)
  return new Intl.DateTimeFormat('zh-CN', { weekday: 'short' }).format(date)
})

function localDateKey(date: Date): string {
  return [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-')
}

function defaultSelectedDate(result: CalendarStats): string {
  const isCurrentMonth =
    result.year === now.getFullYear() && result.month === now.getMonth() + 1
  if (isCurrentMonth) {
    return localDateKey(now)
  }
  const lastDriveDay = [...result.days]
    .reverse()
    .find((day) => day.drives > 0)
  return (
    lastDriveDay?.date ??
    `${result.year}-${String(result.month).padStart(2, '0')}-01`
  )
}

async function loadCalendar(
  targetYear: number,
  targetMonth: number,
  preferredDate = '',
) {
  if (!vehicleID) {
    return
  }
  const version = ++requestVersion
  calendarLoading.value = true
  error.value = ''
  try {
    const result = await api.calendar(vehicleID, targetYear, targetMonth)
    if (version !== requestVersion) {
      return
    }
    calendar.value = result
    year.value = result.year
    month.value = result.month
    const prefix = `${result.year}-${String(result.month).padStart(2, '0')}`
    selectedDate.value = preferredDate.startsWith(prefix)
      ? preferredDate
      : defaultSelectedDate(result)
  } catch (loadError) {
    if (version === requestVersion) {
      error.value =
        loadError instanceof Error ? loadError.message : '加载失败'
    }
  } finally {
    if (version === requestVersion) {
      calendarLoading.value = false
    }
  }
}

async function loadStats() {
  error.value = ''
  loading.value = true
  try {
    const vehicles = await api.vehicles()
    if (vehicles.length === 0) {
      error.value = 'TeslaMate 中还没有车辆数据'
      return
    }
    vehicleID = vehicles[0].id
    await loadCalendar(
      now.getFullYear(),
      now.getMonth() + 1,
      localDateKey(now),
    )
  } catch (loadError) {
    error.value = loadError instanceof Error ? loadError.message : '加载失败'
  } finally {
    loading.value = false
  }
}

function onYearChange(event: Event) {
  const nextYear = Number((event.target as HTMLSelectElement).value)
  if (Number.isInteger(nextYear)) {
    void loadCalendar(nextYear, month.value)
  }
}

function shiftMonth(offset: number) {
  const target = new Date(year.value, month.value - 1 + offset, 1)
  void loadCalendar(target.getFullYear(), target.getMonth() + 1)
}

function openMonth(targetMonth: number) {
  if (!Number.isInteger(targetMonth) || targetMonth < 1 || targetMonth > 12) {
    return
  }
  viewMode.value = 'month'
  month.value = targetMonth
  selectedDate.value = ''
  void loadCalendar(year.value, targetMonth)
}

function selectDay(date: string) {
  selectedDate.value = date
}

async function loadDayDrives() {
  if (viewMode.value !== 'month' || !vehicleID || !selectedDate.value) {
    dayDrives.value = []
    dayDrivesTotal.value = 0
    dayDrivesError.value = ''
    return
  }
  const version = ++dayDrivesVersion
  dayDrivesLoading.value = true
  dayDrivesError.value = ''
  try {
    const page = await api.drives(
      vehicleID,
      20,
      0,
      selectedDate.value,
      selectedDate.value,
    )
    if (version !== dayDrivesVersion) {
      return
    }
    dayDrives.value = page.items
    dayDrivesTotal.value = page.total
    void enrichDriveAddresses(dayDrives.value)
  } catch (loadError) {
    if (version === dayDrivesVersion) {
      dayDrivesError.value =
        loadError instanceof Error ? loadError.message : '行程加载失败'
    }
  } finally {
    if (version === dayDrivesVersion) {
      dayDrivesLoading.value = false
    }
  }
}

function monthBarWidth(item: MonthStat): string {
  if (!item.drives || maximumMonthDistance.value <= 0) {
    return '0%'
  }
  const ratio = item.distance_km / maximumMonthDistance.value
  return `${Math.max(6, Math.min(100, ratio * 100))}%`
}

function rangeShare(stats: StatsTotals | MonthStat, kind: StateKind): string {
  const drive = Math.max(0, stats.drive_range_loss_km)
  const charge = Math.max(0, stats.charge_range_gain_km)
  const park = Math.max(0, stats.parked_range_loss_km)
  const total = drive + charge + park
  if (total === 0) {
    return '0%'
  }
  const value =
    kind === 'drive' ? drive : kind === 'charge' ? charge : park
  return `${(value / total) * 100}%`
}

function formatCompactDuration(minutes: number | null | undefined): string {
  if (minutes == null || Number.isNaN(minutes)) {
    return '--'
  }
  const value = Math.max(0, Math.round(minutes))
  if (value < 60) {
    return `${value} 分`
  }
  const hours = Math.floor(value / 60)
  if (hours < 24) {
    const rest = value % 60
    return rest > 0 ? `${hours} 时 ${rest} 分` : `${hours} 时`
  }
  const days = Math.floor(hours / 24)
  const restHours = hours % 24
  return restHours > 0 ? `${days} 天 ${restHours} 时` : `${days} 天`
}

function formatRangeDelta(
  value: number | null | undefined,
  direction: 'loss' | 'gain',
): string {
  const amount = Math.max(0, value ?? 0)
  if (amount === 0) {
    return '0 km'
  }
  const sign = direction === 'gain' ? '+' : '−'
  const digits = amount < 10 ? 1 : 0
  return `${sign}${formatNumber(amount, digits)} km`
}

function scheduleViewportFit() {
  window.cancelAnimationFrame(fitFrame)
  const element = statsView.value
  if (!element) {
    return
  }

  if (!window.matchMedia('(max-width: 639px)').matches) {
    element.style.removeProperty('zoom')
    element.style.removeProperty('height')
    return
  }

  fitFrame = window.requestAnimationFrame(() => {
    fitFrame = window.requestAnimationFrame(() => {
      const tabbar = document.querySelector<HTMLElement>('.tabbar')
      const viewBottom =
        tabbar?.getBoundingClientRect().top ?? window.innerHeight
      const available = viewBottom - element.getBoundingClientRect().top - 4
      element.style.height = 'auto'
      const naturalHeight = element.scrollHeight
      if (available <= 0) {
        element.style.removeProperty('height')
        return
      }

      const viewportKey = `${available}:${window.innerWidth}`
      if (viewportKey !== fitViewportKey) {
        fitViewportKey = viewportKey
        stableFitScale = 1
        lastFitMode = ''
        lastFitMonthKey = ''
      }

      const fitScale = Math.max(
        0.65,
        Math.min(1, available / Math.max(1, naturalHeight)),
      )
      const monthKey = `${year.value}-${month.value}`
      const modeChanged = viewMode.value !== lastFitMode
      const monthChanged =
        viewMode.value === 'month' && monthKey !== lastFitMonthKey

      if (!lastFitMode) {
        stableFitScale = fitScale
      } else if (monthChanged && !modeChanged) {
        stableFitScale = fitScale
      } else if (fitScale < stableFitScale - 0.004) {
        stableFitScale = fitScale
      }
      lastFitMode = viewMode.value
      lastFitMonthKey = monthKey

      element.style.height = `${available / stableFitScale}px`
      if (stableFitScale < 1) {
        element.style.setProperty('zoom', stableFitScale.toFixed(4))
      }
    })
  })
}

function onViewAnimationEnd(event: AnimationEvent) {
  if (event.target === statsView.value) {
    scheduleViewportFit()
  }
}

usePageLoading(computed(() => loading.value || calendarLoading.value))
watch(
  [selectedDate, viewMode],
  () => {
    void loadDayDrives()
  },
  { flush: 'post' },
)
watch(
  [
    calendar,
    viewMode,
    selectedDate,
    loading,
    calendarLoading,
    error,
    dayDrives,
    dayDrivesLoading,
    dayDrivesError,
  ],
  async () => {
    await nextTick()
    scheduleViewportFit()
  },
  { flush: 'post' },
)

onMounted(() => {
  void loadStats()
  statsView.value?.addEventListener('animationend', onViewAnimationEnd)
  window.addEventListener('resize', scheduleViewportFit)
  window.visualViewport?.addEventListener('resize', scheduleViewportFit)
})

onUnmounted(() => {
  window.cancelAnimationFrame(fitFrame)
  statsView.value?.removeEventListener('animationend', onViewAnimationEnd)
  window.removeEventListener('resize', scheduleViewportFit)
  window.visualViewport?.removeEventListener('resize', scheduleViewportFit)
})
</script>

<template>
  <section ref="statsView" class="view stats-view">
    <header class="view-head stats-head">
      <div>
        <p class="eyebrow">DRIVING INSIGHTS</p>
        <h1>统计</h1>
      </div>
      <div v-if="calendar" class="stats-controls">
        <div class="stats-mode-switch" role="tablist" aria-label="统计视图">
          <button
            type="button"
            role="tab"
            :class="{ active: viewMode === 'year' }"
            :aria-selected="viewMode === 'year'"
            @click="viewMode = 'year'"
          >
            年度
          </button>
          <button
            type="button"
            role="tab"
            :class="{ active: viewMode === 'month' }"
            :aria-selected="viewMode === 'month'"
            @click="viewMode = 'month'"
          >
            月度
          </button>
        </div>
        <select
          class="year-select"
          :value="year"
          aria-label="选择统计年份"
          @change="onYearChange"
        >
          <option v-for="item in yearOptions" :key="item" :value="item">
            {{ item }} 年
          </option>
        </select>
      </div>
    </header>

    <div v-if="loading" class="state-card">
      <span class="spinner"></span>
      <p>正在汇总行程数据...</p>
    </div>

    <div v-else-if="error && !calendar" class="state-card error-state">
      <p>{{ error }}</p>
      <button class="button" type="button" @click="loadStats">重试</button>
    </div>

    <template v-else-if="calendar">
      <p v-if="error" class="inline-error">{{ error }}</p>

      <article v-if="activeTotals" class="card state-overview">
        <div class="section-head">
          <h2>车辆状态</h2>
          <span>
            {{ viewMode === 'year' ? '年度累计' : `${month} 月累计` }}
          </span>
        </div>
        <div class="state-kpi-grid">
          <div class="state-kpi drive">
            <span class="state-name"><i></i>行<em>续航损耗</em></span>
            <strong>
              {{ formatRangeDelta(activeTotals.drive_range_loss_km, 'loss') }}
            </strong>
            <small>
              {{ formatCompactDuration(activeTotals.duration_min) }} ·
              {{ activeTotals.drives }} 次行驶
            </small>
          </div>
          <div class="state-kpi charge">
            <span class="state-name"><i></i>充<em>续航增加</em></span>
            <strong>
              {{ formatRangeDelta(activeTotals.charge_range_gain_km, 'gain') }}
            </strong>
            <small>
              {{ formatCompactDuration(activeTotals.charge_duration_min) }} ·
              {{ activeTotals.charges }} 次充电
            </small>
          </div>
          <div class="state-kpi park">
            <span class="state-name"><i></i>停<em>续航损耗</em></span>
            <strong>
              {{ formatRangeDelta(activeTotals.parked_range_loss_km, 'loss') }}
            </strong>
            <small>
              {{ formatCompactDuration(activeTotals.parked_duration_min) }} 驻车
            </small>
          </div>
        </div>
        <div class="state-share-bar" aria-hidden="true">
          <i class="drive" :style="{ width: rangeShare(activeTotals, 'drive') }"></i>
          <i
            class="charge"
            :style="{ width: rangeShare(activeTotals, 'charge') }"
          ></i>
          <i class="park" :style="{ width: rangeShare(activeTotals, 'park') }"></i>
        </div>
      </article>

      <div class="metric-grid stats-summary-grid">
        <article
          v-for="card in summaryCards"
          :key="card.key"
          class="metric-card card"
        >
          <span>{{ card.label }}</span>
          <strong>
            {{ card.value }}<small v-if="card.unit"> {{ card.unit }}</small>
          </strong>
          <small class="metric-foot">{{ card.foot }}</small>
        </article>
      </div>

      <div class="stats-mode-body">
        <Transition name="stats-swap" mode="out-in">
          <div
            v-if="viewMode === 'year'"
            key="year"
            class="stats-mode-panel year-panel"
          >
            <article class="card year-overview-card">
              <div class="section-head stats-panel-head">
                <div>
                  <p class="eyebrow">YEARLY OVERVIEW</p>
                  <h2>{{ calendar.year }} 年月度概览</h2>
                </div>
                <span>点击月份查看日历</span>
              </div>
              <div class="year-month-grid">
                <button
                  v-for="item in calendar.months"
                  :key="item.month"
                  class="year-month-card"
                  :class="{
                    active: item.month === selectedMonthKey,
                    empty: item.drives === 0 && item.charges === 0,
                  }"
                  type="button"
                  :aria-label="`${item.month}，行 ${item.drives} 次，续航损耗 ${formatRangeDelta(item.drive_range_loss_km, 'loss')}，充 ${item.charges} 次，续航增加 ${formatRangeDelta(item.charge_range_gain_km, 'gain')}，停 ${formatCompactDuration(item.parked_duration_min)}，续航损耗 ${formatRangeDelta(item.parked_range_loss_km, 'loss')}，行驶 ${formatKm(item.distance_km)}`"
                  @click="openMonth(Number(item.month.slice(5)))"
                >
                  <span class="year-month-top">
                    <span>{{ Number(item.month.slice(5)) }} 月</span>
                    <small>{{ item.drives }} 次</small>
                  </span>
                  <strong>{{ formatKm(item.distance_km, 1) }}</strong>
                  <span class="year-month-meter">
                    <i :style="{ width: monthBarWidth(item) }"></i>
                  </span>
                  <small class="year-month-duration">
                    行驶 {{ formatDuration(item.duration_min) }}
                  </small>
                  <span class="year-month-states">
                    <span
                      v-if="item.drive_range_loss_km > 0"
                      class="year-month-state drive"
                    >
                      <i :style="{ width: rangeShare(item, 'drive') }"></i>
                      <b>
                        行 {{ formatRangeDelta(item.drive_range_loss_km, 'loss') }}
                      </b>
                    </span>
                    <span v-else class="year-month-state placeholder"></span>
                    <span
                      v-if="item.charge_range_gain_km > 0"
                      class="year-month-state charge"
                    >
                      <i :style="{ width: rangeShare(item, 'charge') }"></i>
                      <b>
                        充
                        {{ formatRangeDelta(item.charge_range_gain_km, 'gain') }}
                      </b>
                    </span>
                    <span v-else class="year-month-state placeholder"></span>
                    <span
                      v-if="item.parked_range_loss_km > 0"
                      class="year-month-state park"
                    >
                      <i :style="{ width: rangeShare(item, 'park') }"></i>
                      <b>
                        停 {{ formatRangeDelta(item.parked_range_loss_km, 'loss') }}
                      </b>
                    </span>
                    <span v-else class="year-month-state placeholder"></span>
                  </span>
                </button>
              </div>
            </article>
          </div>

          <div v-else key="month" class="stats-mode-panel month-panel">
            <article class="card calendar-card">
          <div class="calendar-title stats-panel-head">
            <div>
              <p class="eyebrow">MONTHLY CALENDAR</p>
              <h2>{{ year }} 年 {{ month }} 月</h2>
            </div>
            <span v-if="calendarLoading" class="calendar-updating">
              更新中...
            </span>
          </div>

          <MonthCalendar
            :year="year"
            :month="month"
            :days="calendar.days"
            :selected-date="selectedDate"
            :loading="calendarLoading"
            @select="selectDay"
            @shift="shiftMonth"
          />

          <div class="selected-day-panel">
            <div class="selected-day-top">
              <div>
                <span>{{ selectedDayLabel }} · {{ selectedWeekday }}</span>
                <strong>{{ formatKm(selectedDay?.distance_km ?? 0, 1) }}</strong>
              </div>
              <small>
                {{ selectedDay?.drives ?? 0 }} 次 ·
                {{ formatDuration(selectedDay?.duration_min ?? 0) }}
              </small>
            </div>
            <div class="selected-day-states">
              <div class="selected-day-state drive">
                <span class="selected-day-state-label"><i></i>行</span>
                <strong>
                  {{
                    formatRangeDelta(
                      selectedDay?.drive_range_loss_km ?? 0,
                      'loss',
                    )
                  }}
                </strong>
                <small>
                  {{ selectedDay?.drives ?? 0 }} 次 ·
                  {{ formatCompactDuration(selectedDay?.duration_min ?? 0) }}
                </small>
              </div>
              <div class="selected-day-state charge">
                <span class="selected-day-state-label"><i></i>充</span>
                <strong>
                  {{
                    formatRangeDelta(
                      selectedDay?.charge_range_gain_km ?? 0,
                      'gain',
                    )
                  }}
                </strong>
                <small>
                  {{ selectedDay?.charges ?? 0 }} 次 ·
                  {{
                    formatCompactDuration(
                      selectedDay?.charge_duration_min ?? 0,
                    )
                  }}
                </small>
              </div>
              <div class="selected-day-state park">
                <span class="selected-day-state-label"><i></i>停</span>
                <strong>
                  {{
                    formatRangeDelta(
                      selectedDay?.parked_range_loss_km ?? 0,
                      'loss',
                    )
                  }}
                </strong>
                <small>
                  {{ formatCompactDuration(selectedDay?.parked_duration_min ?? 0) }}
                  驻车
                </small>
              </div>
            </div>
          </div>

          <div class="calendar-legend">
            <span class="state-legend">
              <i class="drive"></i>行
              <i class="charge"></i>充
              <i class="park"></i>停
            </span>
            <span class="legend-note">条内为续航里程 km</span>
          </div>
            </article>

            <article class="card day-drive-card">
              <div class="section-head">
                <h2>当天行程</h2>
                <span>
                  {{ selectedDayLabel }} · {{ dayDriveGroups.length }} 组 /
                  {{ dayDrivesTotal }} 段
                </span>
              </div>

              <div v-if="dayDrivesLoading" class="day-drive-state">
                <span class="spinner small"></span>
                <span>正在读取行程...</span>
              </div>
              <div v-else-if="dayDrivesError" class="day-drive-state error">
                {{ dayDrivesError }}
              </div>
              <p v-else-if="dayDrives.length === 0" class="day-drive-state">
                当天暂无行程
              </p>
              <div v-else class="day-drive-strip">
                <RouterLink
                  v-for="group in dayDriveGroups"
                  :key="group.key"
                  class="day-drive-item"
                  :to="`/drives/${group.start.id}`"
                >
                  <span class="day-drive-top">
                    <b>
                      #{{ group.start.id
                      }}<template v-if="group.merged">–{{ group.end.id }}</template>
                    </b>
                    <span>
                      <template v-if="group.merged">
                        {{ group.drives.length }} 段 ·
                      </template>
                      {{ formatTime(group.start.start_date) }}
                    </span>
                  </span>
                  <span class="day-drive-route">
                    {{ driveStartLabel(group.start) }} → {{ driveEndLabel(group.end) }}
                  </span>
                  <span class="day-drive-metrics">
                    {{ formatKm(group.distanceKm) }} ·
                    {{ formatDuration(group.durationMin) }}
                  </span>
                </RouterLink>
              </div>
            </article>
          </div>
        </Transition>
      </div>
    </template>
  </section>
</template>
