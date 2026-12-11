<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  nextTick,
  onMounted,
  ref,
  watch,
} from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { api } from '../api'
import { readCache, readCacheStale, writeCache } from '../cache'
import ListSkeleton from '../components/ListSkeleton.vue'
import RangeCustom from '../components/RangeCustom.vue'
import RangeStats from '../components/RangeStats.vue'
import RangeStatsSkeleton from '../components/RangeStatsSkeleton.vue'
import RangeTabs from '../components/RangeTabs.vue'
import { enrichChargeAddresses, enrichChargeMapPlaces } from '../geocode'
import { chargeMapSummary, t, unitLabel } from '../i18n'
import {
  RANGE_OPTIONS,
  formatRangeDate,
  localDateKey,
  addDays,
  normalizeDateRange,
  readRangePreference,
  writeRangePreference,
} from '../range'
import type { RangeValue } from '../range'
import { usePageLoading } from '../refresh'
import type { ChargeMapPlace, ChargePage, ChargeSummary } from '../types'
import { loadPrimaryVehicle } from '../vehicles'
import {
  chargeLevelLabel,
  chargePlaceDetail,
  chargePlaceName,
  chargeTypeLabel,
  formatCompactDuration,
  formatDateTime,
  formatKWh,
} from '../utils'

const PAGE_SIZE = 20
const CHARGE_PAGE_CACHE_TTL = 2 * 60 * 1000
const CHARGE_PAGE_STALE_TTL = 15 * 60 * 1000
const CHARGE_MAP_CACHE_TTL = 5 * 60 * 1000
type RangeMode = RangeValue | 'date'
type ChargeViewMode = 'list' | 'map'
const savedRange = readRangePreference('charges')
const LocationMap = defineAsyncComponent(
  () => import('../components/LocationMap.vue'),
)

const route = useRoute()
const router = useRouter()
const initialDate = validDate(typeof route.query.date === 'string' ? route.query.date : '')
const initialLoading = ref(true)
const refreshing = ref(false)
const loadingMore = ref(false)
const error = ref('')
const charges = ref<ChargeSummary[]>([])
const total = ref(0)
const totalEnergyKWh = ref(0)
const fastEnergyKWh = ref(0)
const slowEnergyKWh = ref(0)
const totalDurationMin = ref(0)
const activeDays = ref(0)
const hasMore = ref(false)
const chargeMap = ref<ChargeMapPlace[]>([])
const chargeMapTruncated = ref(false)
const chargeMapLoading = ref(false)
const chargeMapError = ref('')
const viewMode = ref<ChargeViewMode>('list')
const chargeMapRangeKey = ref('')
const modeBar = ref<HTMLElement | null>(null)
const rangeMode = ref<RangeMode>(initialDate ? 'date' : savedRange.mode)
const dateFilter = ref(initialDate)
const customStart = ref(savedRange.start)
const customEnd = ref(savedRange.end)
let vehicleID: number | null = null
let requestVersion = 0
let chargeMapVersion = 0

function validDate(value: string): string {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) ? value : ''
}

const filterRange = computed(() => {
  if (dateFilter.value) {
    return { start: dateFilter.value, end: dateFilter.value }
  }
  if (rangeMode.value === 'custom') {
    return normalizeDateRange(customStart.value, customEnd.value)
  }
  const today = new Date()
  const offset =
    rangeMode.value === 'today' ? 0 : rangeMode.value === '7' ? -6 : -29
  return {
    start: localDateKey(addDays(today, offset)),
    end: localDateKey(today),
  }
})

const rangeLabel = computed(() => {
  if (dateFilter.value) {
    return formatRangeDate(dateFilter.value)
  }
  if (rangeMode.value === 'today') {
    return t('range.today')
  }
  if (rangeMode.value === '7') {
    return t('range.last7')
  }
  if (rangeMode.value === '30') {
    return t('range.last30')
  }
  return `${formatRangeDate(customStart.value)} - ${formatRangeDate(customEnd.value)}`
})

function formatEnergyShare(value: number): string {
  if (value >= 1000) {
    return `${(value / 1000).toFixed(1).replace(/\.0$/, '')}k`
  }
  if (value >= 10) {
    return String(Math.round(value))
  }
  return value.toFixed(1).replace(/\.0$/, '')
}

const stats = computed(() => {
  const count = total.value
  return [
    {
      key: 'charges',
      label: t('charges.count'),
      value: String(count),
      unit: unitLabel('unit.times', count),
    },
    {
      key: 'energy',
      label: t('charges.fastSlowKwh'),
      value: `${formatEnergyShare(fastEnergyKWh.value)}/${formatEnergyShare(slowEnergyKWh.value)}`,
    },
    {
      key: 'duration',
      label: t('charges.duration'),
      value: formatCompactDuration(totalDurationMin.value),
    },
    {
      key: 'active-days',
      label: t('charges.activeDays'),
      value: String(activeDays.value),
      unit: unitLabel('unit.days', activeDays.value),
    },
  ]
})

const mappedCharges = computed(() =>
  chargeMap.value.reduce((sum, place) => sum + place.charges, 0),
)

const chargeMapMarkers = computed(() =>
  chargeMap.value.map((place) => ({
    name: chargeMapPlaceName(place),
    label: String(place.charges),
    lat: place.latitude,
    lng: place.longitude,
    color: chargeMarkerColor(place.charger_type),
  })),
)

function chargeMapPlaceName(place: ChargeMapPlace): string {
  const name = place.name?.trim()
  if (name && name !== '未命名充电地点') {
    return name
  }
  if (place.charger_type === 'fast') {
    return t('common.fastChargingPlace')
  }
  if (place.charger_type === 'slow') {
    return t('common.slowChargingPlace')
  }
  return t('common.chargingPlace')
}

function chargeMarkerColor(type: ChargeMapPlace['charger_type']): string {
  if (type === 'fast') {
    return '#7a5818'
  }
  if (type === 'slow') {
    return '#2e5c75'
  }
  return '#6b7280'
}

const chargeMapCenter = computed(() => {
  const first = chargeMap.value[0]
  return first ? { lat: first.latitude, lng: first.longitude } : null
})

function cacheKey(id: number, start: string, end: string): string {
  return `xtesla:cache:charges:v2:${id}:${start}:${end}:${PAGE_SIZE}`
}

function chargeMapCacheKey(id: number, start: string, end: string): string {
  return `xtesla:cache:charge-map:v2:${id}:${start}:${end}`
}

function applyChargeMap(
  places: ChargeMapPlace[],
  truncated: boolean,
  cacheKey?: string,
) {
  chargeMap.value = places
  chargeMapTruncated.value = truncated
  const version = chargeMapVersion
  void enrichChargeMapPlaces(places).then(() => {
    if (version === chargeMapVersion) {
      chargeMap.value = [...places]
      if (cacheKey) {
        writeCache(
          cacheKey,
          { places, truncated },
          CHARGE_MAP_CACHE_TTL,
        )
      }
    }
  })
}

function openChargeMapPlace(index: number) {
  const place = chargeMap.value[index]
  if (!place?.latest_charge_id) {
    return
  }
  void router.push(`/charges/${place.latest_charge_id}`)
}

async function loadChargeMap(start: string, end: string) {
  if (!vehicleID) {
    return
  }
  const version = ++chargeMapVersion
  chargeMapRangeKey.value = `${start}:${end}`
  chargeMap.value = []
  chargeMapTruncated.value = false
  chargeMapError.value = ''

  const key = chargeMapCacheKey(vehicleID, start, end)
  const cached = readCache<{ places: ChargeMapPlace[]; truncated: boolean }>(key)
  if (cached) {
    applyChargeMap(cached.places, cached.truncated)
    chargeMapLoading.value = false
    return
  }

  chargeMapLoading.value = true
  try {
    const result = await api.chargeMap(vehicleID, start, end)
    if (version !== chargeMapVersion) {
      return
    }
    applyChargeMap(result.places, result.truncated, key)
    writeCache(key, result, CHARGE_MAP_CACHE_TTL)
  } catch (loadError) {
    if (version === chargeMapVersion) {
      chargeMapError.value =
        loadError instanceof Error
          ? loadError.message
          : t('error.chargeMapLoad')
    }
  } finally {
    if (version === chargeMapVersion) {
      chargeMapLoading.value = false
    }
  }
}

function ensureChargeMap() {
  if (!vehicleID) {
    return
  }
  const range = filterRange.value
  const key = `${range.start}:${range.end}`
  if (chargeMapRangeKey.value === key && !chargeMapError.value) {
    return
  }
  void loadChargeMap(range.start, range.end)
}

async function setViewMode(mode: ChargeViewMode) {
  if (viewMode.value === mode) {
    return
  }
  const previousTop = modeBar.value?.getBoundingClientRect().top
  viewMode.value = mode
  if (mode === 'map') {
    ensureChargeMap()
  }
  await nextTick()

  const bar = modeBar.value
  if (bar && previousTop != null) {
    const delta = bar.getBoundingClientRect().top - previousTop
    if (Math.abs(delta) > 1) {
      window.scrollBy(0, delta)
    }
  }

  const content = document.querySelector(
    '.charge-map-card, .charge-list, .state-card',
  )
  if (!content) {
    return
  }
  const rect = content.getBoundingClientRect()
  const offset = 64
  if (rect.top < offset || rect.top > window.innerHeight * 0.55) {
    window.scrollTo({
      top: Math.max(0, window.scrollY + rect.top - offset),
      behavior: 'smooth',
    })
  }
}

function applyPage(page: ChargePage, replace: boolean) {
  if (replace) {
    charges.value = page.items
  } else {
    charges.value.push(...page.items)
  }
  total.value = page.total
  totalEnergyKWh.value = page.total_energy_kwh
  fastEnergyKWh.value = page.fast_energy_kwh
  slowEnergyKWh.value = page.slow_energy_kwh
  totalDurationMin.value = page.total_duration_min
  activeDays.value = page.active_days
  hasMore.value = page.has_more
  void enrichChargeAddresses(charges.value)
}

async function loadPage(reset: boolean, initial = false) {
  if (!vehicleID) {
    return
  }
  const version = ++requestVersion
  const range = filterRange.value
  if (reset) {
    chargeMapVersion += 1
    chargeMapRangeKey.value = ''
    chargeMap.value = []
    chargeMapTruncated.value = false
    chargeMapError.value = ''
    chargeMapLoading.value = false
    if (viewMode.value === 'map') {
      ensureChargeMap()
    }
  }
  if (initial) {
    initialLoading.value = true
  } else if (reset) {
    refreshing.value = true
  } else {
    loadingMore.value = true
  }
  error.value = ''

  try {
    const offset = reset ? 0 : charges.value.length
    const key = cacheKey(vehicleID, range.start, range.end)
    if (reset) {
      const cached = readCacheStale<ChargePage>(key, CHARGE_PAGE_STALE_TTL)
      if (cached) {
        applyPage(cached, true)
        initialLoading.value = false
      }
    }
    const page = await api.charges(
      vehicleID,
      PAGE_SIZE,
      offset,
      range.start,
      range.end,
    )
    if (version !== requestVersion) {
      return
    }
    applyPage(page, reset)
    if (reset) {
      writeCache(key, page, CHARGE_PAGE_CACHE_TTL)
    }
  } catch (loadError) {
    if (version === requestVersion) {
      error.value =
        loadError instanceof Error ? loadError.message : t('error.loadFailed')
    }
  } finally {
    if (version === requestVersion) {
      initialLoading.value = false
      refreshing.value = false
    }
    loadingMore.value = false
  }
}

async function initialLoad() {
  initialLoading.value = true
  error.value = ''
  try {
    const vehicle = await loadPrimaryVehicle()
    if (!vehicle) {
      error.value = t('error.noVehicle')
      return
    }
    vehicleID = vehicle.id
    await loadPage(true, true)
  } catch (loadError) {
    error.value =
      loadError instanceof Error ? loadError.message : t('error.loadFailed')
  } finally {
    initialLoading.value = false
  }
}

function setRange(mode: string) {
  if (!RANGE_OPTIONS.some((range) => range.value === mode)) {
    return
  }
  rangeMode.value = mode as RangeValue
  dateFilter.value = ''
  persistFilter()
  if (route.query.date) {
    void router.replace({ path: '/charges' })
  }
  void loadPage(true)
}

function clearDate() {
  const preference = readRangePreference('charges')
  rangeMode.value = preference.mode
  customStart.value = preference.start
  customEnd.value = preference.end
  dateFilter.value = ''
  if (route.query.date) {
    void router.replace({ path: '/charges' })
  }
  void loadPage(true)
}

function applyCustomRange() {
  const range = normalizeDateRange(customStart.value, customEnd.value)
  customStart.value = range.start
  customEnd.value = range.end
  persistFilter()
  void loadPage(true)
}

function persistFilter() {
  if (rangeMode.value === 'date') {
    return
  }
  writeRangePreference(
    'charges',
    rangeMode.value,
    customStart.value,
    customEnd.value,
  )
}

function loadMore() {
  if (loadingMore.value || refreshing.value || !hasMore.value) {
    return
  }
  void loadPage(false)
}

watch(
  () => route.query.date,
  (value) => {
    const next = validDate(typeof value === 'string' ? value : '')
    if (next === dateFilter.value) {
      return
    }
    dateFilter.value = next
    if (next) {
      rangeMode.value = 'date'
    } else {
      const preference = readRangePreference('charges')
      rangeMode.value = preference.mode
      customStart.value = preference.start
      customEnd.value = preference.end
    }
    void loadPage(true)
  },
)

usePageLoading(
  initialLoading,
)
onMounted(initialLoad)
</script>

<template>
  <section class="view charges-view">
    <div class="range-toolbar">
      <RangeTabs
        :model-value="dateFilter ? '' : rangeMode"
        :options="RANGE_OPTIONS"
        :aria-label="t('range.ariaCharges')"
        @update:model-value="setRange"
      />
    </div>

    <RangeCustom
      v-if="!dateFilter && rangeMode === 'custom'"
      v-model:start="customStart"
      v-model:end="customEnd"
      @apply="applyCustomRange"
    />

    <div v-if="dateFilter" class="charge-date-chip">
      <span>
        {{ t('range.only', { date: formatRangeDate(dateFilter) }) }}
      </span>
      <button
        type="button"
        :aria-label="t('range.clearDate')"
        @click="clearDate"
      >
        ×
      </button>
    </div>

    <RangeStatsSkeleton
      v-if="initialLoading && !error"
      tone="charge"
    />
    <RangeStats
      v-else-if="!error || charges.length"
      :stats="stats"
      tone="charge"
      :class="{ refreshing, 'async-reveal': !refreshing }"
    />

    <div
      v-if="!error || charges.length"
      ref="modeBar"
      class="charge-mode-bar"
    >
      <div
        class="charge-mode-switch"
        role="tablist"
        :aria-label="t('charges.displayAria')"
      >
        <button
          type="button"
          role="tab"
          :class="{ active: viewMode === 'list' }"
          :aria-selected="viewMode === 'list'"
          @click="setViewMode('list')"
        >
          {{ t('charges.list') }}
        </button>
        <button
          type="button"
          role="tab"
          :class="{ active: viewMode === 'map' }"
          :aria-selected="viewMode === 'map'"
          @click="setViewMode('map')"
        >
          {{ t('charges.map') }}
        </button>
      </div>
    </div>

    <article
      v-if="viewMode === 'map' && (!error || charges.length)"
      class="card charge-map-card async-reveal"
    >
      <div class="section-head">
        <h2>{{ t('charges.mapTitle') }}</h2>
        <span v-if="chargeMap.length">
          {{
            chargeMapSummary(
              chargeMap.length,
              mappedCharges,
              chargeMapTruncated,
            )
          }}
        </span>
        <span v-else>{{ t('charges.currentRange') }}</span>
      </div>

      <div
        v-if="chargeMapLoading || (initialLoading && !chargeMap.length)"
        class="charge-map-body"
        aria-hidden="true"
      >
        <span class="skeleton charge-map-skeleton"></span>
      </div>

      <div v-else-if="chargeMapError" class="charge-map-state error">
        <span>{{ chargeMapError }}</span>
        <button
          class="button"
          type="button"
          @click="loadChargeMap(filterRange.start, filterRange.end)"
        >
          {{ t('common.retry') }}
        </button>
      </div>

      <template v-else-if="chargeMap.length && chargeMapCenter">
        <div class="charge-map-body">
          <Suspense>
            <LocationMap
              :lat="chargeMapCenter.lat"
              :lng="chargeMapCenter.lng"
              :markers="chargeMapMarkers"
              :marker-unit="t('unit.times')"
              :marker-action-label="t('charges.mapAction')"
              height="100%"
              @marker-open="openChargeMapPlace"
            />
            <template #fallback>
              <span class="skeleton charge-map-skeleton"></span>
            </template>
          </Suspense>
        </div>
      </template>

      <p v-else class="charge-map-empty">{{ t('charges.mapEmpty') }}</p>

      <p
        v-if="chargeMap.length || chargeMapLoading || (initialLoading && !error)"
        class="charge-map-note"
      >
        {{ t('charges.mapNote') }}{{
          chargeMapTruncated ? t('charges.mapNoteTruncated') : ''
        }}
      </p>
    </article>

    <template v-else-if="viewMode === 'list'">
      <ListSkeleton v-if="initialLoading" kind="charge" :count="3" />

      <div v-else-if="error && charges.length === 0" class="state-card error-state">
        <p>{{ error }}</p>
        <button class="button" type="button" @click="initialLoad">
          {{ t('common.retry') }}
        </button>
      </div>

      <template v-else>
        <p v-if="error" class="inline-error">{{ error }}</p>

        <div class="charge-list async-reveal">
          <article
            v-for="charge in charges"
            :key="charge.id"
            class="charge-card card"
            :class="{ ongoing: charge.ongoing }"
          >
            <RouterLink
              class="charge-card-hit"
              :to="`/charges/${charge.id}`"
              :aria-label="t('charges.view', { id: charge.id })"
            >
              <div class="charge-head">
                <div class="charge-copy">
                  <p class="charge-date">
                    <span>#{{ charge.id }}</span>
                    <span>{{ formatDateTime(charge.start_date) }}</span>
                    <span
                      class="charge-type"
                      :class="charge.charger_type || 'unknown'"
                    >
                      {{ chargeTypeLabel(charge.charger_type) }}
                    </span>
                    <span v-if="charge.ongoing" class="charge-live">
                      {{ t('common.chargingNow') }}
                    </span>
                  </p>
                  <div
                    class="charge-place-row"
                    :class="charge.charger_type || 'unknown'"
                  >
                    <svg viewBox="0 0 24 24" aria-hidden="true">
                      <path d="M12 21s7-5.2 7-11a7 7 0 1 0-14 0c0 5.8 7 11 7 11Z" />
                      <circle cx="12" cy="10" r="2.2" />
                    </svg>
                    <span
                      class="charge-place"
                      :title="chargePlaceDetail(charge)"
                    >
                      {{ chargePlaceName(charge) }}
                    </span>
                  </div>
                </div>
                <span class="chevron">›</span>
              </div>
              <div class="charge-metrics">
                <div>
                  <span>{{ t('charges.energy') }}</span>
                  <strong>{{ formatKWh(charge.energy_added_kwh) }}</strong>
                </div>
                <div>
                  <span>{{ t('drives.durationShort') }}</span>
                  <strong>{{ formatCompactDuration(charge.duration_min) }}</strong>
                </div>
                <div>
                  <span>{{ t('charges.battery') }}</span>
                  <strong>{{ chargeLevelLabel(charge) }}</strong>
                </div>
              </div>
            </RouterLink>
          </article>

          <p v-if="charges.length === 0" class="state-card">
            {{ t('charges.noRecords', { range: rangeLabel }) }}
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
        </div>
      </template>
    </template>

    <div v-else class="state-card error-state">
      <p>{{ error }}</p>
      <button class="button" type="button" @click="initialLoad">
        {{ t('common.retry') }}
      </button>
    </div>
  </section>
</template>
