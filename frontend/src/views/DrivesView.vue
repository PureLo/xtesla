<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import LocationMap from '../components/LocationMap.vue'
import MonthCalendar from '../components/MonthCalendar.vue'
import { groupShortDrives } from '../driveMerge'
import { enrichDriveAddresses } from '../geocode'
import { usePageLoading } from '../refresh'
import type { CalendarStats, DriveSummary, TrackRange } from '../types'
import {
  driveEndLabel,
  driveEndName,
  driveStartLabel,
  driveStartName,
  formatDateTime,
  formatDuration,
  formatKm,
} from '../utils'

const PAGE_SIZE = 20
type FilterMode = 'today' | 'week7' | 'month' | 'date'

const loading = ref(true)
const error = ref('')
const drives = ref<DriveSummary[]>([])
const total = ref(0)
const totalDistanceKm = ref(0)
const hasMore = ref(false)
const filterMode = ref<FilterMode>('today')
const todayKey = localDateKey(new Date())
const rangeStart = ref(todayKey)
const rangeEnd = ref(todayKey)
const awaitingRangeEnd = ref(false)
const filterYear = ref(new Date().getFullYear())
const filterMonth = ref(new Date().getMonth() + 1)
const filterCalendar = ref<CalendarStats | null>(null)
const filterCalendarLoading = ref(false)
const rangeTracks = ref<TrackRange | null>(null)
const tracksLoading = ref(false)
const tracksError = ref('')
let vehicleID: number | null = null
let requestVersion = 0
let calendarVersion = 0
let tracksVersion = 0

function localDateKey(date: Date): string {
  return [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
  ].join('-')
}

function addDays(date: Date, days: number): Date {
  const result = new Date(date)
  result.setDate(result.getDate() + days)
  return result
}

function formatRangeDate(value: string): string {
  const [, monthValue, dayValue] = value.split('-')
  return `${Number(monthValue)} 月 ${Number(dayValue)} 日`
}

const filterRange = computed(() => {
  const today = new Date()
  if (filterMode.value === 'date') {
    return {
      start: rangeStart.value <= rangeEnd.value ? rangeStart.value : rangeEnd.value,
      end: rangeStart.value <= rangeEnd.value ? rangeEnd.value : rangeStart.value,
    }
  }
  if (filterMode.value === 'today') {
    return { start: localDateKey(today), end: localDateKey(today) }
  }
  if (filterMode.value === 'month') {
    return {
      start: localDateKey(new Date(today.getFullYear(), today.getMonth(), 1)),
      end: localDateKey(today),
    }
  }
  return {
    start: localDateKey(addDays(today, -6)),
    end: localDateKey(today),
  }
})

const rangeLabel = computed(() => {
  const { start, end } = filterRange.value
  return start === end
    ? formatRangeDate(start)
    : `${formatRangeDate(start)} - ${formatRangeDate(end)}`
})

const countLabel = computed(() =>
  total.value > PAGE_SIZE ? `${PAGE_SIZE} / ${total.value}` : String(total.value),
)

const displayGroups = computed(() => groupShortDrives(drives.value))
const mergedTripCount = computed(() =>
  displayGroups.value.reduce(
    (count, group) => count + Math.max(0, group.drives.length - 1),
    0,
  ),
)
const trackPaths = computed(
  () =>
    rangeTracks.value?.drives
      .map((track) =>
        track.points.map((point) => ({
          lat: point.latitude,
          lng: point.longitude,
        })),
      )
      .filter((path) => path.length > 0) ?? [],
)
const trackStart = computed(() => trackPaths.value[0]?.[0] ?? null)

async function loadFirstPage() {
  const version = ++requestVersion
  error.value = ''
  loading.value = true
  drives.value = []
  total.value = 0
  totalDistanceKm.value = 0
  hasMore.value = false
  try {
    const vehicles = await api.vehicles()
    if (version !== requestVersion) {
      return
    }
    if (vehicles.length === 0) {
      error.value = 'TeslaMate 中还没有车辆数据'
      return
    }
    vehicleID = vehicles[0].id
    if (filterMode.value === 'date') {
      ensureFilterCalendar()
    }
    void loadTracks()
    const range = filterRange.value
    const page = await api.drives(
      vehicleID,
      PAGE_SIZE,
      0,
      range.start,
      range.end,
    )
    if (version !== requestVersion) {
      return
    }
    drives.value = page.items
    void enrichDriveAddresses(drives.value)
    total.value = page.total
    totalDistanceKm.value = page.total_distance_km
    hasMore.value = page.has_more
  } catch (loadError) {
    if (version === requestVersion) {
      error.value = loadError instanceof Error ? loadError.message : '加载失败'
    }
  } finally {
    if (version === requestVersion) {
      loading.value = false
    }
  }
}

async function loadTracks() {
  if (!vehicleID) {
    rangeTracks.value = null
    tracksError.value = ''
    tracksLoading.value = false
    return
  }
  const version = ++tracksVersion
  const range = filterRange.value
  tracksLoading.value = true
  tracksError.value = ''
  try {
    const result = await api.tracks(vehicleID, range.start, range.end)
    if (version !== tracksVersion) {
      return
    }
    rangeTracks.value = result
  } catch (loadError) {
    if (version === tracksVersion) {
      tracksError.value =
        loadError instanceof Error ? loadError.message : '轨迹加载失败'
    }
  } finally {
    if (version === tracksVersion) {
      tracksLoading.value = false
    }
  }
}

async function loadFilterCalendar(
  targetYear: number,
  targetMonth: number,
) {
  if (!vehicleID) {
    return
  }
  const version = ++calendarVersion
  filterCalendarLoading.value = true
  try {
    const result = await api.calendar(vehicleID, targetYear, targetMonth)
    if (version !== calendarVersion) {
      return
    }
    filterCalendar.value = result
    filterYear.value = result.year
    filterMonth.value = result.month
  } catch (loadError) {
    if (version === calendarVersion) {
      error.value =
        loadError instanceof Error ? loadError.message : '日历加载失败'
    }
  } finally {
    if (version === calendarVersion) {
      filterCalendarLoading.value = false
    }
  }
}

function ensureFilterCalendar() {
  if (!vehicleID) {
    return
  }
  if (
    filterCalendar.value?.year === filterYear.value &&
    filterCalendar.value?.month === filterMonth.value
  ) {
    return
  }
  void loadFilterCalendar(filterYear.value, filterMonth.value)
}

function setFilterMode(mode: FilterMode) {
  filterMode.value = mode
  if (mode === 'date') {
    ensureFilterCalendar()
  }
  void loadFirstPage()
}

function onCalendarSelect(date: string) {
  filterMode.value = 'date'
  if (!awaitingRangeEnd.value) {
    rangeStart.value = date
    rangeEnd.value = date
    awaitingRangeEnd.value = true
  } else {
    if (date < rangeStart.value) {
      rangeEnd.value = rangeStart.value
      rangeStart.value = date
    } else {
      rangeEnd.value = date
    }
    awaitingRangeEnd.value = false
  }
  void loadFirstPage()
}

async function shiftFilterMonth(offset: number) {
  const target = new Date(filterYear.value, filterMonth.value - 1 + offset, 1)
  await loadFilterCalendar(target.getFullYear(), target.getMonth() + 1)
}

usePageLoading(loading)
onMounted(loadFirstPage)
</script>

<template>
  <section class="view">
    <header class="view-head">
      <div>
        <p class="eyebrow">DRIVING LOG</p>
        <h1>行程记录</h1>
      </div>
      <span v-if="total" class="count-badge">{{ countLabel }} 条</span>
    </header>

    <div class="drive-filter card">
      <div class="drive-filter-modes" role="tablist" aria-label="行程时间范围">
        <button
          type="button"
          role="tab"
          :class="{ active: filterMode === 'today' }"
          :aria-selected="filterMode === 'today'"
          @click="setFilterMode('today')"
        >
          当天
        </button>
        <button
          type="button"
          role="tab"
          :class="{ active: filterMode === 'week7' }"
          :aria-selected="filterMode === 'week7'"
          @click="setFilterMode('week7')"
        >
          7天
        </button>
        <button
          type="button"
          role="tab"
          :class="{ active: filterMode === 'month' }"
          :aria-selected="filterMode === 'month'"
          @click="setFilterMode('month')"
        >
          本月
        </button>
        <button
          type="button"
          role="tab"
          :class="{ active: filterMode === 'date' }"
          :aria-selected="filterMode === 'date'"
          @click="setFilterMode('date')"
        >
          自定义
        </button>
      </div>
      <div class="drive-filter-meta">
        <span>{{ rangeLabel }}</span>
        <span v-if="hasMore">最多显示 20 条</span>
      </div>
      <div v-if="!loading && !error" class="drive-filter-summary">
        <div>
          <span>筛选行程</span>
          <strong>{{ total }} 条</strong>
        </div>
        <div>
          <span>行驶里程</span>
          <strong>{{ formatKm(totalDistanceKm, 1) }}</strong>
        </div>
      </div>
      <p v-if="mergedTripCount > 0" class="drive-merge-hint">
        已将 {{ mergedTripCount }} 段相邻行程按短行程规则合并，原始入口保留
      </p>
      <div v-if="filterMode === 'date'" class="drive-calendar">
        <div class="drive-calendar-head">
          <span>
            {{ awaitingRangeEnd ? '请选择结束日期' : '选择日期区间' }}
          </span>
          <strong>{{ filterYear }} 年 {{ filterMonth }} 月</strong>
        </div>
        <MonthCalendar
          :year="filterYear"
          :month="filterMonth"
          :days="filterCalendar?.days ?? []"
          :range-start="rangeStart"
          :range-end="rangeEnd"
          :loading="filterCalendarLoading"
          @select="onCalendarSelect"
          @shift="shiftFilterMonth"
        />
      </div>
    </div>

    <article class="card day-track-card">
      <div class="section-head">
        <h2>筛选轨迹</h2>
        <span>
          {{ rangeLabel }}
          <template v-if="trackPaths.length">
            · {{ trackPaths.length }} 段
          </template>
        </span>
      </div>
      <p v-if="rangeTracks?.truncated" class="drive-merge-hint">
        轨迹较多，仅显示最近 80 段
      </p>
      <div v-if="tracksLoading" class="day-track-state">
        <span class="spinner small"></span>
        <span>正在读取轨迹...</span>
      </div>
      <p v-else-if="tracksError" class="day-track-state error">
        {{ tracksError }}
      </p>
      <p v-else-if="!trackStart" class="day-track-state">
        当前筛选范围暂无轨迹
      </p>
      <LocationMap
        v-else
        :lat="trackStart.lat"
        :lng="trackStart.lng"
        :tracks="trackPaths"
        height="220px"
        track-color="#d81f2a"
      />
    </article>

    <div v-if="loading" class="state-card">
      <span class="spinner"></span>
      <p>正在读取行程...</p>
    </div>

    <div v-else-if="error && drives.length === 0" class="state-card error-state">
      <p>{{ error }}</p>
      <button class="button" type="button" @click="loadFirstPage">重试</button>
    </div>

    <div v-else class="drive-list">
      <article
        v-for="group in displayGroups"
        :key="group.key"
        class="drive-card card"
        :class="{ merged: group.merged }"
      >
        <RouterLink
          class="drive-card-hit"
          :to="`/drives/${group.start.id}`"
        >
          <div class="drive-head">
            <div class="drive-copy">
              <p class="drive-date">
                <span v-if="group.merged">
                  #{{ group.start.id }}–{{ group.end.id }}
                </span>
                <span v-else>#{{ group.start.id }}</span>
                <span>{{ formatDateTime(group.start.start_date) }}</span>
                <span v-if="group.merged" class="drive-merge-badge">
                  {{ group.drives.length }} 段合并
                </span>
              </p>
              <div class="drive-place-row">
                <span class="drive-place-tag start">起</span>
                <span class="drive-place" :title="driveStartName(group.start)">
                  {{ driveStartLabel(group.start) }}
                </span>
              </div>
              <div class="drive-place-row">
                <span class="drive-place-tag end">终</span>
                <span class="drive-place" :title="driveEndName(group.end)">
                  {{ driveEndLabel(group.end) }}
                </span>
              </div>
            </div>
            <span class="chevron">›</span>
          </div>
          <div class="drive-metrics">
            <div>
              <span>距离</span>
              <strong>{{ formatKm(group.distanceKm) }}</strong>
            </div>
            <div>
              <span>时长</span>
              <strong>{{ formatDuration(group.durationMin) }}</strong>
            </div>
            <div>
              <span>最高</span>
              <strong>{{ group.speedMaxKmh ?? '--' }} km/h</strong>
            </div>
          </div>
        </RouterLink>
        <div v-if="group.merged" class="drive-merge-meta">
          <span>按短行程规则合并</span>
          <div class="drive-merge-raw">
            <RouterLink
              v-for="drive in group.drives"
              :key="drive.id"
              :to="`/drives/${drive.id}`"
            >
              #{{ drive.id }}
            </RouterLink>
          </div>
        </div>
      </article>

      <p v-if="displayGroups.length === 0" class="state-card">
        {{ rangeLabel }} 暂无行程记录
      </p>
      <p v-if="error" class="inline-error">{{ error }}</p>
    </div>
  </section>
</template>
