<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import { readCacheStale, writeCache } from '../cache'
import ListSkeleton from '../components/ListSkeleton.vue'
import RangeCustom from '../components/RangeCustom.vue'
import RangeStats from '../components/RangeStats.vue'
import RangeStatsSkeleton from '../components/RangeStatsSkeleton.vue'
import RangeTabs from '../components/RangeTabs.vue'
import { groupShortDrives } from '../driveMerge'
import { enrichDriveAddresses } from '../geocode'
import { t, unitLabel } from '../i18n'
import {
  RANGE_OPTIONS,
  addDays,
  formatRangeDate,
  localDateKey,
  normalizeDateRange,
  readRangePreference,
  writeRangePreference,
} from '../range'
import type { RangeValue } from '../range'
import { usePageLoading } from '../refresh'
import type { DrivePage, DriveSummary, TrackRange } from '../types'
import { loadPrimaryVehicle } from '../vehicles'
import {
  driveEndLabel,
  driveEndName,
  driveStartLabel,
  driveStartName,
  formatCompactDuration,
  formatDateTime,
  formatDuration,
  formatKm,
  formatNumber,
} from '../utils'

const PAGE_SIZE = 20
const DRIVE_PAGE_CACHE_TTL = 2 * 60 * 1000
const DRIVE_PAGE_STALE_TTL = 15 * 60 * 1000
type FilterMode = RangeValue
const savedRange = readRangePreference('drives')
const LocationMap = defineAsyncComponent(
  () => import('../components/LocationMap.vue'),
)

const initialLoading = ref(true)
const refreshing = ref(false)
const loadingMore = ref(false)
const error = ref('')
const drives = ref<DriveSummary[]>([])
const total = ref(0)
const totalDistanceKm = ref(0)
const totalDurationMin = ref(0)
const activeDays = ref(0)
const hasMore = ref(false)
const filterMode = ref<FilterMode>(savedRange.mode)
const customStart = ref(savedRange.start)
const customEnd = ref(savedRange.end)
const rangeTracks = ref<TrackRange | null>(null)
const tracksLoading = ref(true)
const tracksError = ref('')
let vehicleID: number | null = null
let requestVersion = 0
let tracksVersion = 0

const filterRange = computed(() => {
  const today = new Date()
  if (filterMode.value === 'custom') {
    return normalizeDateRange(customStart.value, customEnd.value)
  }
  const offset =
    filterMode.value === 'today' ? 0 : filterMode.value === '7' ? -6 : -29
  return {
    start: localDateKey(addDays(today, offset)),
    end: localDateKey(today),
  }
})

const trackRange = computed(() => {
  const range = filterRange.value
  if (range.start) {
    return range
  }
  return {
    start: '2000-01-01',
    end: localDateKey(new Date()),
  }
})

const rangeLabel = computed(() => {
  if (filterMode.value === 'today') {
    return t('range.today')
  }
  if (filterMode.value === '7') {
    return t('range.last7')
  }
  if (filterMode.value === '30') {
    return t('range.last30')
  }
  return `${formatRangeDate(customStart.value)} - ${formatRangeDate(customEnd.value)}`
})

const stats = computed(() => {
  const count = total.value
  return [
    {
      key: 'drives',
      label: t('drives.count'),
      value: String(count),
      unit: unitLabel('unit.times', count),
    },
    {
      key: 'distance',
      label: t('drives.distance'),
      value: formatNumber(
        totalDistanceKm.value,
        totalDistanceKm.value >= 100 ? 0 : 1,
      ),
      unit: 'km',
    },
    {
      key: 'duration',
      label: t('drives.duration'),
      value: formatCompactDuration(totalDurationMin.value),
    },
    {
      key: 'active-days',
      label: t('drives.activeDays'),
      value: String(activeDays.value),
      unit: unitLabel('unit.days', activeDays.value),
    },
  ]
})

function cacheKey(id: number, start: string, end: string): string {
  return `xtesla:cache:drives:v2:${id}:${start}:${end}:${PAGE_SIZE}`
}

function applyPage(page: DrivePage) {
  drives.value = page.items
  void enrichDriveAddresses(drives.value)
  total.value = page.total
  totalDistanceKm.value = page.total_distance_km
  totalDurationMin.value = page.total_duration_min
  activeDays.value = page.active_days
  hasMore.value = page.has_more
}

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

async function loadFirstPage(initial = false) {
  const version = ++requestVersion
  error.value = ''
  if (initial) {
    initialLoading.value = true
  } else {
    refreshing.value = true
  }
  try {
    const vehicle = await loadPrimaryVehicle()
    if (version !== requestVersion) {
      return
    }
    if (!vehicle) {
      error.value = t('error.noVehicle')
      tracksLoading.value = false
      return
    }
    vehicleID = vehicle.id
    void loadTracks()
    const range = filterRange.value
    const key = cacheKey(vehicleID, range.start, range.end)
    const cached = readCacheStale<DrivePage>(key, DRIVE_PAGE_STALE_TTL)
    if (cached) {
      applyPage(cached)
      initialLoading.value = false
    }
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
    applyPage(page)
    writeCache(key, page, DRIVE_PAGE_CACHE_TTL)
  } catch (loadError) {
    if (version === requestVersion) {
      error.value =
        loadError instanceof Error ? loadError.message : t('error.loadFailed')
      if (!vehicleID) {
        tracksLoading.value = false
      }
    }
  } finally {
    if (version === requestVersion) {
      initialLoading.value = false
      refreshing.value = false
    }
  }
}

async function loadMore() {
  if (
    !vehicleID ||
    loadingMore.value ||
    refreshing.value ||
    !hasMore.value
  ) {
    return
  }
  const version = requestVersion
  loadingMore.value = true
  error.value = ''
  try {
    const range = filterRange.value
    const page = await api.drives(
      vehicleID,
      PAGE_SIZE,
      drives.value.length,
      range.start,
      range.end,
    )
    if (version !== requestVersion) {
      return
    }
    drives.value.push(...page.items)
    void enrichDriveAddresses(drives.value)
    total.value = page.total
    totalDistanceKm.value = page.total_distance_km
    totalDurationMin.value = page.total_duration_min
    activeDays.value = page.active_days
    hasMore.value = page.has_more
  } catch (loadError) {
    if (version === requestVersion) {
      error.value =
        loadError instanceof Error ? loadError.message : t('error.loadFailed')
    }
  } finally {
    loadingMore.value = false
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
  const range = trackRange.value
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
        loadError instanceof Error ? loadError.message : t('error.tracksLoad')
    }
  } finally {
    if (version === tracksVersion) {
      tracksLoading.value = false
    }
  }
}

function setFilterMode(mode: string) {
  if (!RANGE_OPTIONS.some((range) => range.value === mode)) {
    return
  }
  if (filterMode.value === mode) {
    return
  }
  filterMode.value = mode as FilterMode
  persistFilter()
  void loadFirstPage()
}

function applyCustomRange() {
  const range = normalizeDateRange(customStart.value, customEnd.value)
  customStart.value = range.start
  customEnd.value = range.end
  persistFilter()
  void loadFirstPage()
}

function persistFilter() {
  writeRangePreference(
    'drives',
    filterMode.value,
    customStart.value,
    customEnd.value,
  )
}

usePageLoading(
  initialLoading,
)
onMounted(() => {
  void loadFirstPage(true)
})
</script>

<template>
  <section class="view drives-view">
    <div class="range-toolbar">
      <RangeTabs
        :model-value="filterMode"
        :options="RANGE_OPTIONS"
        :aria-label="t('range.ariaDrives')"
        @update:model-value="setFilterMode"
      />
    </div>

    <RangeCustom
      v-if="filterMode === 'custom'"
      v-model:start="customStart"
      v-model:end="customEnd"
      @apply="applyCustomRange"
    />

    <RangeStatsSkeleton
      v-if="initialLoading && !error"
      tone="drive"
    />
    <RangeStats
      v-else-if="!error || drives.length"
      :stats="stats"
      tone="drive"
      :class="{ refreshing, 'async-reveal': !refreshing }"
    />

    <p v-if="mergedTripCount > 0" class="drive-merge-hint">
      {{ t('drives.mergedHint', { count: mergedTripCount }) }}
    </p>

    <article class="card day-track-card">
      <div class="section-head">
        <h2>{{ t('drives.filterTracks') }}</h2>
        <span>
          {{ rangeLabel }}
          <template v-if="trackPaths.length">
            · {{ trackPaths.length }} {{ unitLabel('unit.segments', trackPaths.length) }}
          </template>
        </span>
      </div>
      <p v-if="rangeTracks?.truncated" class="drive-merge-hint">
        {{ t('drives.tooManyTracks') }}
      </p>
      <div v-if="tracksLoading" class="day-track-state">
        <span class="spinner small"></span>
        <span>{{ t('drives.readingTracks') }}</span>
      </div>
      <p v-else-if="tracksError" class="day-track-state error">
        {{ tracksError }}
      </p>
      <p v-else-if="!trackStart" class="day-track-state">
        {{ t('drives.noTracks') }}
      </p>
      <Suspense v-else>
        <LocationMap
          :lat="trackStart.lat"
          :lng="trackStart.lng"
          :tracks="trackPaths"
          height="220px"
          track-color="#d81f2a"
        />
        <template #fallback>
          <div class="skeleton day-track-map-skeleton"></div>
        </template>
      </Suspense>
    </article>

    <ListSkeleton v-if="initialLoading" kind="drive" :count="3" />

    <div v-else-if="error && drives.length === 0" class="state-card error-state">
      <p>{{ error }}</p>
      <button class="button" type="button" @click="loadFirstPage(true)">
        {{ t('common.retry') }}
      </button>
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
                  {{ t('drives.merged', { count: group.drives.length }) }}
                </span>
              </p>
              <div class="drive-place-row">
                <span class="drive-place-tag start">
                  {{ t('map.startShort') }}
                </span>
                <span class="drive-place" :title="driveStartName(group.start)">
                  {{ driveStartLabel(group.start) }}
                </span>
              </div>
              <div class="drive-place-row">
                <span class="drive-place-tag end">
                  {{ t('map.endShort') }}
                </span>
                <span class="drive-place" :title="driveEndName(group.end)">
                  {{ driveEndLabel(group.end) }}
                </span>
              </div>
            </div>
            <span class="chevron">›</span>
          </div>
          <div class="drive-metrics">
            <div>
              <span>{{ t('drives.distanceShort') }}</span>
              <strong>{{ formatKm(group.distanceKm) }}</strong>
            </div>
            <div>
              <span>{{ t('drives.durationShort') }}</span>
              <strong>{{ formatDuration(group.durationMin) }}</strong>
            </div>
            <div>
              <span>{{ t('drives.maxShort') }}</span>
              <strong>{{ group.speedMaxKmh ?? '--' }} km/h</strong>
            </div>
          </div>
        </RouterLink>
        <div v-if="group.merged" class="drive-merge-meta">
          <span>{{ t('drives.mergedByRule') }}</span>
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
        {{ t('drives.noRecords', { range: rangeLabel }) }}
      </p>
      <button
        v-if="hasMore"
        class="button load-more"
        type="button"
        :disabled="loadingMore"
        @click="loadMore"
      >
        {{ loadingMore ? t('common.loading') : t('common.loadMore') }}
      </button>
      <p v-if="error" class="inline-error">{{ error }}</p>
    </div>
  </section>
</template>
