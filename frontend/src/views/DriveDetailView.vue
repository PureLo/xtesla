<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { api } from '../api'
import { readCacheStale, writeCache } from '../cache'
import DriveChart from '../components/DriveChart.vue'
import LocationMap from '../components/LocationMap.vue'
import { enrichDriveAddresses } from '../geocode'
import { t, unitLabel } from '../i18n'
import { usePageLoading } from '../refresh'
import type { DriveDetail } from '../types'
import {
  averageSpeed,
  driveEndDetail,
  driveEndName,
  driveStartDetail,
  driveStartName,
  formatDateTime,
  formatDuration,
  formatKm,
  formatNumber,
} from '../utils'

const route = useRoute()
const loading = ref(true)
const refreshing = ref(false)
const error = ref('')
const detail = ref<DriveDetail | null>(null)
const DRIVE_DETAIL_CACHE_TTL = 10 * 60 * 1000
const DRIVE_DETAIL_STALE_TTL = 2 * 60 * 60 * 1000

const avgSpeed = computed(() =>
  detail.value ? averageSpeed(detail.value.drive) : null,
)
const mapPoints = computed(
  () =>
    detail.value?.points.map((point) => ({
      lat: point.latitude,
      lng: point.longitude,
    })) ?? [],
)
const startPoint = computed(() => {
  const points = detail.value?.points
  return points && points.length > 0 ? points[0] : null
})
const hasMap = computed(
  () => startPoint.value != null || detail.value?.drive.start_latitude != null,
)
const mapLat = computed(
  () => detail.value?.drive.start_latitude ?? startPoint.value?.latitude ?? null,
)
const mapLng = computed(
  () => detail.value?.drive.start_longitude ?? startPoint.value?.longitude ?? null,
)

async function loadDrive() {
  refreshing.value = true
  const driveID = Number(route.params.id)
  if (!Number.isInteger(driveID) || driveID <= 0) {
    error.value = t('error.invalidDrive')
    loading.value = false
    refreshing.value = false
    return
  }
  error.value = ''
  const key = `xtesla:cache:drive:v2:${driveID}`
  const cached = readCacheStale<DriveDetail>(
    key,
    DRIVE_DETAIL_STALE_TTL,
  )
  if (cached) {
    detail.value = cached
    loading.value = false
  }
  try {
    const fresh = await api.drive(driveID)
    detail.value = fresh
    writeCache(key, fresh, DRIVE_DETAIL_CACHE_TTL)
    void enrichDriveAddresses([detail.value.drive])
  } catch (loadError) {
    error.value =
      loadError instanceof Error ? loadError.message : t('error.loadFailed')
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

usePageLoading(computed(() => loading.value || refreshing.value))
onMounted(loadDrive)
</script>

<template>
  <section class="view">
    <RouterLink to="/drives" class="back-link">
      {{ t('detail.backDrives') }}
    </RouterLink>

    <template v-if="loading">
      <article class="card detail-route-skeleton">
        <div class="skeleton-record-route">
          <span class="skeleton skeleton-pin"></span>
          <span class="skeleton skeleton-line skeleton-record-place"></span>
        </div>
        <span class="skeleton detail-route-line"></span>
        <div class="skeleton-record-route">
          <span class="skeleton skeleton-pin"></span>
          <span class="skeleton skeleton-line skeleton-record-place short"></span>
        </div>
      </article>
      <div class="metric-grid detail-metrics">
        <article
          v-for="index in 4"
          :key="index"
          class="metric-card card detail-metric-skeleton"
        >
          <span class="skeleton skeleton-line"></span>
          <strong class="skeleton skeleton-line"></strong>
        </article>
      </div>
      <article class="card">
        <div class="section-head">
          <h2>{{ t('detail.tripTrack') }}</h2>
        </div>
        <span class="skeleton detail-map-skeleton"></span>
      </article>
    </template>

    <div v-else-if="error" class="state-card error-state">
      <p>{{ error }}</p>
      <RouterLink to="/drives" class="button">
        {{ t('detail.backList') }}
      </RouterLink>
    </div>

    <template v-else-if="detail">
      <article class="card trip-route-card">
        <div class="trip-route-stop">
          <span class="trip-route-marker start" aria-hidden="true">
            {{ t('map.startShort') }}
          </span>
          <div class="trip-route-copy">
            <div class="trip-route-meta">
              <span>{{ t('detail.startPoint') }}</span>
              <time :datetime="detail.drive.start_date">
                {{ formatDateTime(detail.drive.start_date) }}
              </time>
            </div>
            <p
              class="trip-route-address"
              :title="driveStartName(detail.drive)"
            >
              {{ driveStartDetail(detail.drive) }}
            </p>
          </div>
        </div>

        <div class="trip-route-connector" aria-hidden="true"></div>

        <div class="trip-route-stop">
          <span class="trip-route-marker end" aria-hidden="true">
            {{ t('map.endShort') }}
          </span>
          <div class="trip-route-copy">
            <div class="trip-route-meta">
              <span>{{ t('detail.endPoint') }}</span>
              <time
                v-if="detail.drive.end_date"
                :datetime="detail.drive.end_date"
              >
                {{ formatDateTime(detail.drive.end_date) }}
              </time>
              <span v-else class="trip-route-active">
                {{ t('common.inProgress') }}
              </span>
            </div>
            <p
              class="trip-route-address"
              :title="driveEndName(detail.drive)"
            >
              {{ driveEndDetail(detail.drive) }}
            </p>
          </div>
        </div>
      </article>

      <div class="metric-grid detail-metrics">
        <article class="metric-card card">
          <span>{{ t('detail.distance') }}</span>
          <strong>{{ formatKm(detail.drive.distance_km) }}</strong>
        </article>
        <article class="metric-card card">
          <span>{{ t('detail.duration') }}</span>
          <strong>{{ formatDuration(detail.drive.duration_min) }}</strong>
        </article>
        <article class="metric-card card">
          <span>{{ t('detail.avgSpeed') }}</span>
          <strong>{{ formatNumber(avgSpeed, 0) }}<small> km/h</small></strong>
        </article>
        <article class="metric-card card">
          <span>{{ t('detail.maxSpeed') }}</span>
          <strong>{{ detail.drive.speed_max_kmh ?? '--' }}<small> km/h</small></strong>
        </article>
      </div>

      <article v-if="hasMap" class="card">
        <div class="section-head">
          <h2>{{ t('detail.tripTrack') }}</h2>
          <span>{{ detail.points.length }} {{ unitLabel('unit.samples', detail.points.length) }}</span>
        </div>
        <LocationMap
          :lat="mapLat"
          :lng="mapLng"
          :points="mapPoints"
          height="260px"
        />
      </article>

      <article v-if="detail.points.length > 1" class="card">
        <div class="section-head">
          <h2>{{ t('detail.speedBattery') }}</h2>
        </div>
        <DriveChart :points="detail.points" />
      </article>
    </template>
  </section>
</template>
