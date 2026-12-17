<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import { readCache, readCacheStale, writeCache } from '../cache'
import FootprintsSummary from '../components/FootprintsSummary.vue'
import MonthCalendar from '../components/MonthCalendar.vue'
import { driveGroupLink, groupShortDrives } from '../driveMerge'
import { loadFootprintsData } from '../footprints'
import { enrichDriveAddresses } from '../geocode'
import { t, unitLabel } from '../i18n'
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
  formatCompactDuration,
  formatConsumption,
  formatDuration,
  formatKm,
  formatKWh,
  formatMonthDay,
  formatMonthName,
  formatNumber,
  formatTime,
  formatWeekday,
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
const CALENDAR_CACHE_TTL = 5 * 60 * 1000
const CALENDAR_STALE_TTL = 24 * 60 * 60 * 1000
let footprintsCancelled = false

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

const activeTotals = computed<StatsTotals | null>(() => {
  if (!calendar.value) {
    return null
  }
  return viewMode.value === 'year'
    ? calendar.value.year_totals
    : calendar.value.month_totals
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
    return t('stats.selectDate')
  }
  return formatMonthDay(selectedDate.value)
})

const selectedWeekday = computed(() => {
  if (!selectedDate.value) {
    return ''
  }
  return formatWeekday(selectedDate.value)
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
  const key = `xtesla:cache:calendar:v3:${vehicleID}:${targetYear}-${targetMonth}`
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
        loadError instanceof Error ? loadError.message : t('error.loadFailed')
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
  try {
    await loadFootprintsData(id, {
      isCancelled: () => footprintsCancelled,
      onUpdate: (value) => {
        footprints.value = value
      },
    })
  } catch {
    // 统计页不因足迹加载失败而阻塞
  } finally {
    if (!footprintsCancelled) {
      footprintsLoading.value = false
    }
  }
}

async function loadStats() {
  error.value = ''
  loading.value = true
  try {
    const vehicle = await loadPrimaryVehicle()
    if (!vehicle) {
      error.value = t('error.noVehicle')
      footprintsLoading.value = false
      return
    }
    vehicleID = vehicle.id
    void loadFootprints(vehicleID)
    await loadCalendar(now.getFullYear(), now.getMonth() + 1)
  } catch (loadError) {
    error.value =
      loadError instanceof Error ? loadError.message : t('error.loadFailed')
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
        loadError instanceof Error ? loadError.message : t('error.drivesLoad')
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

function monthEnergyLabel(item: MonthStat): string {
  return item.drives > 0 ? formatKWh(item.energy_consumed_kwh) : '--'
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
onBeforeUnmount(() => {
  footprintsCancelled = true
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
          <div
            class="stats-mode-switch"
            role="tablist"
            :aria-label="t('stats.modeAria')"
          >
            <button
              type="button"
              role="tab"
              :class="{ active: viewMode === 'year' }"
              :aria-selected="viewMode === 'year'"
              @click="viewMode = 'year'"
            >
              {{ t('stats.yearly') }}
            </button>
            <button
              type="button"
              role="tab"
              :class="{ active: viewMode === 'month' }"
              :aria-selected="viewMode === 'month'"
              @click="viewMode = 'month'"
            >
              {{ t('stats.monthly') }}
            </button>
          </div>
          <select
            class="year-select"
            :value="year"
            :aria-label="t('stats.selectYear')"
            @change="onYearChange"
          >
            <option v-for="item in yearOptions" :key="item" :value="item">
              {{ t('stats.yearOption', { year: item }) }}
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
      <button class="button" type="button" @click="loadStats">
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else-if="calendar">
      <p v-if="error" class="inline-error">{{ error }}</p>

      <article
        v-if="activeTotals"
        class="card state-overview async-reveal"
      >
        <div class="section-head state-overview-head">
          <div class="state-overview-title">
            <h2>{{ t('stats.vehicleStatus') }}</h2>
            <span>
              {{
                viewMode === 'year'
                  ? t('stats.yearlyTotal')
                  : t('stats.monthTotal')
              }}
            </span>
          </div>
        </div>
        <div class="state-kpi-grid">
          <div class="state-kpi drive">
            <span class="state-name">
              <i></i>{{ t('stats.drive') }}<em>{{ t('stats.rangeLoss') }}</em>
            </span>
            <strong>
              {{ formatRangeDelta(activeTotals.drive_range_loss_km, 'loss') }}
            </strong>
            <small>
              {{ formatCompactDuration(activeTotals.duration_min) }} ·
              {{ t('stats.drivesCount', { count: activeTotals.drives }) }}
            </small>
          </div>
          <RouterLink
            to="/charges"
            class="state-kpi charge"
            :aria-label="t('detail.chargingInfo')"
          >
            <span class="state-name">
              <i></i>{{ t('stats.charge') }}<em>{{ t('stats.rangeGain') }}</em>
            </span>
            <strong>
              {{ formatRangeDelta(activeTotals.charge_range_gain_km, 'gain') }}
            </strong>
            <small>
              {{ formatCompactDuration(activeTotals.charge_duration_min) }} ·
              {{ t('stats.chargesCount', { count: activeTotals.charges }) }}
            </small>
          </RouterLink>
          <div class="state-kpi park">
            <span class="state-name">
              <i></i>{{ t('stats.park') }}<em>{{ t('stats.rangeLoss') }}</em>
            </span>
            <strong>
              {{ formatRangeDelta(activeTotals.parked_range_loss_km, 'loss') }}
            </strong>
            <small>
              {{ formatCompactDuration(activeTotals.parked_duration_min) }}
              {{ t('stats.parked') }}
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
        <div class="state-energy-row">
          <div class="state-energy-item">
            <span>{{ t('stats.distance') }}</span>
            <strong>
              {{
                formatNumber(
                  activeTotals.distance_km,
                  viewMode === 'year' ? 0 : 1,
                )
              }}
              <small>km</small>
            </strong>
          </div>
          <div class="state-energy-item">
            <span>{{ t('stats.energyConsumed') }}</span>
            <strong>
              {{ formatNumber(activeTotals.energy_consumed_kwh, 1) }}
              <small>kWh</small>
            </strong>
          </div>
          <div class="state-energy-item">
            <span>{{ t('stats.avgConsumption') }}</span>
            <strong>
              {{
                formatNumber(
                  activeTotals.avg_consumption_kwh_per_100km,
                  1,
                )
              }}
              <small>kWh/100km</small>
            </strong>
          </div>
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
                  <p class="eyebrow">{{ t('stats.yearlyEyebrow') }}</p>
                  <h2>
                    {{ t('stats.yearlyOverview', { year: calendar.year }) }}
                  </h2>
                </div>
                <span>{{ t('stats.clickMonth') }}</span>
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
                  :aria-label="
                    t('stats.monthCardAria', {
                      month: formatMonthName(Number(item.month.slice(5))),
                      drives: item.drives,
                      driveLoss: formatRangeDelta(
                        item.drive_range_loss_km,
                        'loss',
                      ),
                      charges: item.charges,
                      chargeGain: formatRangeDelta(
                        item.charge_range_gain_km,
                        'gain',
                      ),
                      parked: formatCompactDuration(item.parked_duration_min),
                      parkLoss: formatRangeDelta(
                        item.parked_range_loss_km,
                        'loss',
                      ),
                      distance: formatKm(item.distance_km),
                      energy: formatKWh(item.energy_consumed_kwh),
                      consumption: formatConsumption(
                        item.avg_consumption_kwh_per_100km,
                      ),
                    })
                  "
                  @click="openMonth(Number(item.month.slice(5)))"
                >
                  <span class="year-month-top">
                    <span>
                      {{ formatMonthName(Number(item.month.slice(5))) }}
                    </span>
                    <small>
                      {{ item.drives }} {{ unitLabel('unit.times', item.drives) }}
                    </small>
                  </span>
                  <strong>{{ formatKm(item.distance_km, 1) }}</strong>
                  <span class="year-month-meter">
                    <i :style="{ width: monthBarWidth(item) }"></i>
                  </span>
                  <small class="year-month-duration">
                    {{ t('stats.driving') }}
                    {{ formatDuration(item.duration_min) }}
                  </small>
                  <small class="year-month-energy">
                    {{ monthEnergyLabel(item) }}
                    <span class="year-month-rate">
                      · {{ formatConsumption(item.avg_consumption_kwh_per_100km) }}
                    </span>
                  </small>
                  <span class="year-month-states">
                    <span
                      v-if="item.drive_range_loss_km > 0"
                      class="year-month-state drive"
                    >
                      <i :style="{ width: rangeShare(item, 'drive') }"></i>
                      <b>
                        {{ t('stats.driveShort') }}
                        {{ formatRangeDelta(item.drive_range_loss_km, 'loss') }}
                      </b>
                    </span>
                    <span v-else class="year-month-state placeholder"></span>
                    <span
                      v-if="item.charge_range_gain_km > 0"
                      class="year-month-state charge"
                    >
                      <i :style="{ width: rangeShare(item, 'charge') }"></i>
                      <b>
                        {{ t('stats.chargeShort') }}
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
                        {{ t('stats.parkShort') }}
                        {{ formatRangeDelta(item.parked_range_loss_km, 'loss') }}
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
          <div class="section-head stats-panel-head calendar-panel-head">
            <div>
              <p class="eyebrow">{{ t('stats.monthlyEyebrow') }}</p>
              <h2>{{ t('stats.monthlyCalendar') }}</h2>
            </div>
            <span>
              {{
                selectedDate ? t('stats.barsHint') : t('stats.clickDateHint')
              }}
            </span>
          </div>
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
                {{ selectedDay?.drives ?? 0 }} {{ unitLabel('unit.times', selectedDay?.drives ?? 0) }} ·
                {{ formatDuration(selectedDay?.duration_min ?? 0) }}
              </small>
            </div>
            <div class="selected-day-states">
              <div class="selected-day-state drive">
                <span class="selected-day-state-label">
                  <i></i>{{ t('stats.driveShort') }}
                </span>
                <strong>
                  {{
                    formatRangeDelta(
                      selectedDay?.drive_range_loss_km ?? 0,
                      'loss',
                    )
                  }}
                </strong>
                <small>
                  {{ selectedDay?.drives ?? 0 }} {{ unitLabel('unit.times', selectedDay?.drives ?? 0) }} ·
                  {{ formatCompactDuration(selectedDay?.duration_min ?? 0) }}
                </small>
              </div>
              <div class="selected-day-state charge">
                <span class="selected-day-state-label">
                  <i></i>{{ t('stats.chargeShort') }}
                </span>
                <strong>
                  {{
                    formatRangeDelta(
                      selectedDay?.charge_range_gain_km ?? 0,
                      'gain',
                    )
                  }}
                </strong>
                <small>
                  {{ selectedDay?.charges ?? 0 }} {{ unitLabel('unit.times', selectedDay?.charges ?? 0) }} ·
                  {{
                    formatCompactDuration(
                      selectedDay?.charge_duration_min ?? 0,
                    )
                  }}
                </small>
              </div>
              <div class="selected-day-state park">
                <span class="selected-day-state-label">
                  <i></i>{{ t('stats.parkShort') }}
                </span>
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
                  {{ t('stats.parked') }}
                </small>
              </div>
            </div>
            <div class="selected-day-energy">
              <span>
                {{ t('stats.energyConsumed') }}
                <strong>
                  {{ formatKWh(selectedDay?.energy_consumed_kwh ?? 0) }}
                </strong>
              </span>
              <span>
                {{ t('stats.avgConsumption') }}
                <strong>
                  {{
                    formatConsumption(
                      selectedDay?.avg_consumption_kwh_per_100km,
                    )
                  }}
                </strong>
              </span>
            </div>
            <RouterLink
              v-if="selectedDay && selectedDay.charges > 0"
              class="selected-day-charge-link"
              :to="`/charges?date=${selectedDate}`"
            >
              {{
                t('stats.dayCharges', {
                  count: selectedDay.charges,
                })
              }}
              <span aria-hidden="true">›</span>
            </RouterLink>
          </div>

          <div class="calendar-legend">
            <span class="state-legend">
              <i class="drive"></i>{{ t('stats.driveShort') }}
              <i class="charge"></i>{{ t('stats.chargeShort') }}
              <i class="park"></i>{{ t('stats.parkShort') }}
            </span>
          </div>
            </article>

            <article v-if="selectedDate" class="card day-drive-card">
              <div class="section-head">
                <h2>{{ t('stats.dayTrips') }}</h2>
                <span>
                  {{ selectedDayLabel }} ·
                  {{
                    t('stats.groupsSegments', {
                      groups: dayDriveGroups.length,
                      segments: dayDrivesTotal,
                    })
                  }}
                </span>
              </div>

              <div v-if="dayDrivesLoading" class="day-drive-state">
                <span class="spinner small"></span>
                <span>{{ t('stats.readingTrips') }}</span>
              </div>
              <div v-else-if="dayDrivesError" class="day-drive-state error">
                {{ dayDrivesError }}
              </div>
              <p v-else-if="dayDrives.length === 0" class="day-drive-state">
                {{ t('stats.noDayTrips') }}
              </p>
              <div v-else class="day-drive-strip">
                <RouterLink
                  v-for="group in dayDriveGroups"
                  :key="group.key"
                  class="day-drive-item"
                  :to="driveGroupLink(group)"
                >
                  <span class="day-drive-top">
                    <b>
                      #{{ group.start.id
                      }}<template v-if="group.merged">–{{ group.end.id }}</template>
                    </b>
                    <span>
                      <template v-if="group.merged">
                        {{ group.drives.length }} {{ unitLabel('unit.segments', group.drives.length) }} ·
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

    <div
      v-else
      class="stats-bootstrap"
      aria-busy="true"
      :aria-label="t('stats.loadingAria')"
    >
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
        <div class="state-energy-row">
          <span
            v-for="index in 3"
            :key="index"
            class="skeleton skeleton-state-energy"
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
