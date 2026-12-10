<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import { readCache, readCacheStale, writeCache } from '../cache'
import FootprintsSummary from '../components/FootprintsSummary.vue'
import MonthCalendar from '../components/MonthCalendar.vue'
import { groupShortDrives } from '../driveMerge'
import { enrichDriveAddresses } from '../geocode'
import type {
  CalendarStats,
  DriveSummary,
  Footprints,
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
import { loadPrimaryVehicle } from '../vehicles'

type StatsMode = 'year' | 'month'
type StateKind = 'drive' | 'charge' | 'park'

const now = new Date()
const loading = ref(true)
const calendarLoading = ref(false)
const error = ref('')
const calendar = ref<CalendarStats | null>(null)
const viewMode = ref<StatsMode>('month')
const year = ref(now.getFullYear())
const month = ref(now.getMonth() + 1)
const selectedDate = ref('')
const footprints = ref<Footprints | null>(null)
const footprintsLoading = ref(true)
const dayDrives = ref<DriveSummary[]>([])
const dayDrivesTotal = ref(0)
const dayDrivesLoading = ref(false)
const dayDrivesError = ref('')
let vehicleID: number | null = null
let requestVersion = 0
let dayDrivesVersion = 0
const FOOTPRINTS_CACHE_TTL = 24 * 60 * 60 * 1000
const CALENDAR_CACHE_TTL = 5 * 60 * 1000
const CALENDAR_STALE_TTL = 24 * 60 * 60 * 1000

const yearOptions = computed(() => {
  const values = new Set<number>(calendar.value?.years ?? [])
  values.add(now.getFullYear())
  values.add(year.value)
  return [...values].sort((a, b) => b - a)
})

const displayYear = computed(() => calendar.value?.year ?? year.value)
const displayMonth = computed(() => calendar.value?.month ?? month.value)

const selectedMonthKey = computed(
  () => `${displayYear.value}-${String(displayMonth.value).padStart(2, '0')}`,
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

const activeAverageTripDistance = computed(() => {
  const totals = activeTotals.value
  if (!totals?.drives) {
    return 0
  }
  return totals.distance_km / totals.drives
})

const maximumMonthDistance = computed(() =>
  Math.max(0, ...(calendar.value?.months.map((item) => item.distance_km) ?? [0])),
)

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
  const key = `xtesla:cache:calendar:v2:${vehicleID}:${targetYear}-${targetMonth}`
  const cached = readCacheStale<CalendarStats>(key, CALENDAR_STALE_TTL)
  if (cached) {
    applyCalendar(cached, preferredDate)
  }
  try {
    const result = await api.calendar(vehicleID, targetYear, targetMonth)
    if (version !== requestVersion) {
      return
    }
    applyCalendar(result, preferredDate)
    writeCache(key, result, CALENDAR_CACHE_TTL)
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

function applyCalendar(result: CalendarStats, preferredDate = '') {
  calendar.value = result
  year.value = result.year
  month.value = result.month
  const prefix = `${result.year}-${String(result.month).padStart(2, '0')}`
  selectedDate.value = preferredDate.startsWith(prefix) ? preferredDate : ''
}

async function loadFootprints(id: number) {
  footprintsLoading.value = true
  const cacheKey = `xtesla:cache:footprints:v1:${id}`
  const cached = readCache<Footprints>(cacheKey)
  if (cached) {
    footprints.value = cached
  }
  try {
    const fresh = await api.footprints(id)
    footprints.value = fresh
    writeCache(cacheKey, fresh, FOOTPRINTS_CACHE_TTL)
  } catch {
    // 统计页不因足迹加载失败而阻塞
  } finally {
    footprintsLoading.value = false
  }
}

async function loadStats() {
  error.value = ''
  loading.value = true
  try {
    const vehicle = await loadPrimaryVehicle()
    if (!vehicle) {
      error.value = 'TeslaMate 中还没有车辆数据'
      footprintsLoading.value = false
      return
    }
    vehicleID = vehicle.id
    void loadFootprints(vehicleID)
    await loadCalendar(now.getFullYear(), now.getMonth() + 1)
  } catch (loadError) {
    error.value = loadError instanceof Error ? loadError.message : '加载失败'
    footprintsLoading.value = false
  } finally {
    loading.value = false
  }
}

function onYearChange(event: Event) {
  const nextYear = Number((event.target as HTMLSelectElement).value)
  if (Number.isInteger(nextYear)) {
    year.value = nextYear
    void loadCalendar(nextYear, month.value)
  }
}

function shiftMonth(offset: number) {
  const target = new Date(
    displayYear.value,
    displayMonth.value - 1 + offset,
    1,
  )
  const targetYear = target.getFullYear()
  const targetMonth = target.getMonth() + 1
  year.value = targetYear
  month.value = targetMonth
  void loadCalendar(targetYear, targetMonth)
}

function openMonth(targetMonth: number) {
  if (!Number.isInteger(targetMonth) || targetMonth < 1 || targetMonth > 12) {
    return
  }
  viewMode.value = 'month'
  year.value = displayYear.value
  month.value = targetMonth
  selectedDate.value = ''
  void loadCalendar(displayYear.value, targetMonth)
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

usePageLoading(
  computed(
    () =>
      loading.value ||
      (calendarLoading.value && !calendar.value) ||
      dayDrivesLoading.value,
  ),
)
watch(
  [selectedDate, viewMode],
  () => {
    void loadDayDrives()
  },
  { flush: 'post' },
)

onMounted(() => {
  void loadStats()
})
</script>

<template>
  <section class="view stats-view">
    <FootprintsSummary
      :footprints="footprints"
      :loading="footprintsLoading"
    />

    <header class="view-head stats-head">
      <div class="stats-head-actions">
        <div class="stats-controls">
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
      </div>
    </header>

    <div
      v-if="error && !calendar && !loading"
      class="state-card error-state"
    >
      <p>{{ error }}</p>
      <button class="button" type="button" @click="loadStats">重试</button>
    </div>

    <template v-else-if="calendar">
      <p v-if="error" class="inline-error">{{ error }}</p>

      <article
        v-if="activeTotals"
        class="card state-overview async-reveal"
      >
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
          <RouterLink
            to="/charges"
            class="state-kpi charge"
            aria-label="查看充电明细"
          >
            <span class="state-name"><i></i>充<em>续航增加</em></span>
            <strong>
              {{ formatRangeDelta(activeTotals.charge_range_gain_km, 'gain') }}
            </strong>
            <small>
              {{ formatCompactDuration(activeTotals.charge_duration_min) }} ·
              {{ activeTotals.charges }} 次充电
            </small>
          </RouterLink>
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
        <div class="state-overview-foot">
          <span>
            行驶
            <strong>
              {{ formatKm(activeTotals.distance_km, viewMode === 'year' ? 0 : 1) }}
            </strong>
          </span>
          <span>
            单次均
            <strong>{{ formatKm(activeAverageTripDistance, 1) }}</strong>
          </span>
          <span v-if="viewMode === 'year'">
            {{ activeMonthCount }} 个活跃月
          </span>
          <span v-else>{{ activeDayCount }} 天有行程</span>
        </div>
      </article>

      <div class="stats-mode-body async-reveal">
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
          <MonthCalendar
            :year="displayYear"
            :month="displayMonth"
            :days="calendar.days"
            :selected-date="selectedDate"
            :loading="calendarLoading"
            @select="selectDay"
            @shift="shiftMonth"
          />

          <div v-if="selectedDate" class="selected-day-panel">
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
            <RouterLink
              v-if="selectedDay && selectedDay.charges > 0"
              class="selected-day-charge-link"
              :to="`/charges?date=${selectedDate}`"
            >
              查看当天充电明细 · {{ selectedDay.charges }} 次
              <span aria-hidden="true">›</span>
            </RouterLink>
          </div>

          <div class="calendar-legend">
            <span class="state-legend">
              <i class="drive"></i>行
              <i class="charge"></i>充
              <i class="park"></i>停
            </span>
            <span class="legend-note">
              {{ selectedDate ? '条内为续航里程 km' : '点击日期看明细' }}
            </span>
          </div>
            </article>

            <article v-if="selectedDate" class="card day-drive-card">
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

    <div v-else class="stats-bootstrap" aria-busy="true" aria-label="正在加载统计">
      <article class="card state-overview stats-overview-skeleton">
        <div class="section-head">
          <span class="skeleton skeleton-line stats-skeleton-title"></span>
          <span class="skeleton skeleton-line stats-skeleton-meta"></span>
        </div>
        <div class="state-kpi-grid">
          <div
            v-for="index in 3"
            :key="index"
            class="state-kpi skeleton-state-kpi"
          >
            <span class="skeleton skeleton-line stats-skeleton-label"></span>
            <span class="skeleton skeleton-line stats-skeleton-value"></span>
            <span class="skeleton skeleton-line stats-skeleton-foot"></span>
          </div>
        </div>
        <span class="skeleton skeleton-line stats-skeleton-share"></span>
        <div class="state-overview-foot">
          <span
            v-for="index in 3"
            :key="index"
            class="skeleton skeleton-line stats-skeleton-foot"
          ></span>
        </div>
      </article>

      <article class="card calendar-card calendar-skeleton-card">
        <div class="calendar-toolbar">
          <span class="skeleton skeleton-line stats-skeleton-button"></span>
          <span class="skeleton skeleton-line stats-skeleton-month"></span>
          <span class="skeleton skeleton-line stats-skeleton-button"></span>
        </div>
        <div class="calendar-weekdays">
          <span
            v-for="index in 7"
            :key="index"
            class="skeleton skeleton-line stats-skeleton-weekday"
          ></span>
        </div>
        <div class="calendar-skeleton-grid">
          <span
            v-for="index in 35"
            :key="index"
            class="skeleton calendar-skeleton-day"
          ></span>
        </div>
      </article>
    </div>
  </section>
</template>
