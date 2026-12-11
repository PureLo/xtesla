<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import { readCache, writeCache } from '../cache'
import LocationMap from '../components/LocationMap.vue'
import { provinceCitySummary, t } from '../i18n'
import { usePageLoading } from '../refresh'
import type { Footprints } from '../types'
import { formatDateTime, formatKm, formatNumber } from '../utils'

const loading = ref(true)
const refreshing = ref(false)
const error = ref('')
const footprints = ref<Footprints | null>(null)
const FOOTPRINTS_CACHE_TTL = 24 * 60 * 60 * 1000

const places = computed(
  () =>
    footprints.value?.provinces.flatMap((province) =>
      province.cities.flatMap((city) => {
        if (city.latitude == null || city.longitude == null) {
          return []
        }
        return [{
          name: city.name,
          visits: city.visits,
          lat: city.latitude,
          lng: city.longitude,
        }]
      }),
    ) ?? [],
)
const mapCenter = computed(() => {
  const first = places.value[0]
  if (!first) {
    return null
  }
  return { lat: first.lat, lng: first.lng }
})
const hasMap = computed(() => places.value.length > 0 && mapCenter.value != null)
const averageTripKm = computed(() => {
  const summary = footprints.value?.summary
  if (!summary || summary.total_drives === 0) {
    return null
  }
  return summary.distance_km / summary.total_drives
})
const rangeLabel = computed(() => {
  const summary = footprints.value?.summary
  if (!summary?.first_drive_at || !summary.last_drive_at) {
    return t('range.noFullRange')
  }
  return `${formatMonth(summary.first_drive_at)} – ${formatMonth(summary.last_drive_at)}`
})

function formatMonth(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '--'
  }
  return `${date.getFullYear()}.${String(date.getMonth() + 1).padStart(2, '0')}`
}

async function loadFootprints(refresh = false) {
  if (refresh) {
    refreshing.value = true
  } else {
    loading.value = true
  }
  error.value = ''
  try {
    const vehicles = await api.vehicles()
    if (vehicles.length === 0) {
      error.value = t('error.noVehicle')
      return
    }
    const vehicleID = vehicles[0].id
    const cacheKey = `xtesla:cache:footprints:v1:${vehicleID}`
    if (!refresh) {
      const cached = readCache<Footprints>(cacheKey)
      if (cached) {
        footprints.value = cached
        loading.value = false
      }
    }
    const fresh = await api.footprints(vehicleID, refresh)
    footprints.value = fresh
    writeCache(cacheKey, fresh, FOOTPRINTS_CACHE_TTL)
  } catch (loadError) {
    error.value =
      loadError instanceof Error ? loadError.message : t('error.loadFailed')
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

usePageLoading(
  computed(() => loading.value && !footprints.value),
)
onMounted(() => {
  void loadFootprints()
})
</script>

<template>
  <section class="view footprints-view">
    <div class="view-head">
      <div class="footprints-head-actions">
        <RouterLink to="/stats" class="footprints-back-link">
          {{ t('footprints.back') }}
        </RouterLink>
        <span v-if="footprints" class="count-badge">
          {{ t('footprints.tripCount', { count: footprints.summary.total_drives }) }}
        </span>
      </div>
    </div>

    <template v-if="loading && !footprints">
      <div class="footprint-summary footprint-summary-skeleton">
        <article
          v-for="index in 4"
          :key="index"
          class="footprint-kpi card"
        >
          <span class="skeleton skeleton-line footprint-skeleton-label"></span>
          <span class="skeleton skeleton-line footprint-skeleton-value"></span>
          <span class="skeleton skeleton-line footprint-skeleton-foot"></span>
        </article>
      </div>

      <article class="card footprint-map-card footprint-map-skeleton">
        <div class="section-head">
          <h2>{{ t('footprints.cityMap') }}</h2>
          <span class="skeleton skeleton-line footprint-skeleton-meta"></span>
        </div>
        <span class="skeleton footprint-map-skeleton-body"></span>
      </article>

      <article class="card footprint-places-card footprint-places-skeleton">
        <div class="section-head">
          <h2>{{ t('footprints.provincesCities') }}</h2>
          <span class="skeleton skeleton-line footprint-skeleton-meta"></span>
        </div>
        <span
          v-for="index in 4"
          :key="index"
          class="skeleton skeleton-line footprint-skeleton-row"
        ></span>
      </article>
    </template>

    <div v-else-if="error && !footprints" class="state-card error-state">
      <p>{{ error }}</p>
      <button class="button" type="button" @click="loadFootprints(true)">
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else-if="footprints">
      <div class="footprint-summary async-reveal">
        <article class="footprint-kpi card">
          <span>{{ t('footprints.totalDistance') }}</span>
          <i class="footprint-kpi-icon">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="M5 19c4 0 4-14 8-14 2.5 0 4 2 4 4" />
              <circle cx="5" cy="19" r="1.5" />
              <circle cx="17" cy="9" r="1.5" />
            </svg>
          </i>
          <strong class="footprint-kpi-distance">
            <span>{{ formatNumber(footprints.summary.distance_km, 0) }}</span>
            <small>km</small>
          </strong>
          <small>{{ rangeLabel }}</small>
        </article>
        <article class="footprint-kpi card">
          <span>{{ t('footprints.tripHistory') }}</span>
          <i class="footprint-kpi-icon">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="M5 17h14M6 17l1.2-5.2A2 2 0 0 1 9.1 10h5.8a2 2 0 0 1 1.9 1.8L18 17" />
              <path d="M7 17v2m10-2v2M4 9h16" />
            </svg>
          </i>
          <strong>{{ footprints.summary.total_drives }}</strong>
          <small>
            {{
              t('footprints.avgPerTrip', {
                distance: formatKm(averageTripKm, 0),
              })
            }}
          </small>
        </article>
        <article class="footprint-kpi card">
          <span>{{ t('footprints.provinces') }}</span>
          <i class="footprint-kpi-icon">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="m4 6 5-2 6 2 5-2v14l-5 2-6-2-5 2V6Z" />
              <path d="M9 4v14m6-12v14" />
            </svg>
          </i>
          <strong>{{ footprints.summary.province_count }}</strong>
          <small>{{ t('footprints.basedOnTrips') }}</small>
        </article>
        <article class="footprint-kpi card">
          <span>{{ t('footprints.cities') }}</span>
          <i class="footprint-kpi-icon">
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="M4 20V9h6v11m0-7h6v7m0-4h4v4" />
              <path d="M7 12h.01M7 15h.01M13 15h.01" />
            </svg>
          </i>
          <strong>{{ footprints.summary.city_count }}</strong>
          <small>{{ t('footprints.unique') }}</small>
        </article>
      </div>

      <article class="card footprint-map-card async-reveal">
        <div class="section-head">
          <h2>{{ t('footprints.cityMap') }}</h2>
          <span>{{ t('footprints.cityCount', { count: places.length }) }}</span>
        </div>
        <div v-if="hasMap && mapCenter" class="footprint-map-body">
          <LocationMap
            :lat="mapCenter.lat"
            :lng="mapCenter.lng"
            :places="places"
            height="100%"
          />
        </div>
        <p v-else class="empty-text">{{ t('footprints.noCities') }}</p>
        <p class="footprint-note">
          {{ t('footprints.maskNote') }}
        </p>
      </article>

      <article class="card footprint-places-card async-reveal">
        <div class="section-head">
          <h2>{{ t('footprints.provincesCities') }}</h2>
          <span>
            {{
              provinceCitySummary(
                footprints.summary.province_count,
                footprints.summary.city_count,
              )
            }}
          </span>
        </div>

        <div v-if="footprints.provinces.length" class="province-list">
          <section
            v-for="province in footprints.provinces"
            :key="province.name"
            class="province-item"
          >
            <div class="province-head">
              <strong>{{ province.name }}</strong>
              <span>
                {{
                  t('footprints.cityInProvince', {
                    count: province.cities.length,
                  })
                }}
              </span>
            </div>
            <div class="city-pills">
              <span
                v-for="city in province.cities"
                :key="city.name"
                class="city-pill"
                :title="
                  city.last_visited
                    ? t('footprints.lastVisited', {
                        date: formatDateTime(city.last_visited),
                      })
                    : ''
                "
              >
                <span>{{ city.name }}</span>
                <small>
                  {{ t('footprints.visitedDays', { count: city.visits }) }}
                </small>
              </span>
            </div>
          </section>
        </div>
        <p v-else class="empty-text">{{ t('footprints.noProvinceData') }}</p>

        <p class="footprint-note">
          {{ t('footprints.sourceNote') }}
        </p>
      </article>
    </template>
  </section>
</template>
