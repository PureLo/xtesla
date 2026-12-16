<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { api } from '../api'
import { readCacheStale, writeCache } from '../cache'
import DriveChart from '../components/DriveChart.vue'
import LocationMap from '../components/LocationMap.vue'
import { enrichDriveAddresses } from '../geocode'
import { t, unitLabel } from '../i18n'
import { usePageLoading } from '../refresh'
import type { DriveDetail, DriveSummary } from '../types'
import {
  driveEndDetail,
  driveEndName,
  driveStartDetail,
  driveStartName,
  formatDateTime,
  formatDuration,
  formatKm,
  formatKWh,
  formatNumber,
} from '../utils'

const route = useRoute()
const loading = ref(true)
const refreshing = ref(false)
const error = ref('')
const detail = ref<DriveDetail | null>(null)
const segments = ref<DriveSummary[]>([])
const DRIVE_DETAIL_CACHE_TTL = 10 * 60 * 1000
const DRIVE_DETAIL_STALE_TTL = 2 * 60 * 60 * 1000
let loadVersion = 0

const groupIDs = computed(() => {
  const raw = route.query.group
  if (typeof raw !== 'string') {
    return []
  }
  const ids = raw.split(',').map((value) => Number(value.trim()))
  if (
    ids.length < 2 ||
    ids.some((id) => !Number.isInteger(id) || id <= 0)
  ) {
    return []
  }
  return [...new Set(ids)].slice(0, 20)
})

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

function sortDetails(details: DriveDetail[]): DriveDetail[] {
  return [...details].sort(
    (left, right) =>
      Date.parse(left.drive.start_date) - Date.parse(right.drive.start_date) ||
      left.drive.id - right.drive.id,
  )
}

function mergeDetails(details: DriveDetail[]): DriveDetail {
  const sorted = sortDetails(details)
  const first = sorted[0].drive
  const last = sorted[sorted.length - 1].drive
  let distance: number | null = null
  let duration: number | null = null
  let speedMax: number | null = null
  let rangeLoss: number | null = null
  let energyConsumed: number | null = null

  for (const item of sorted) {
    const drive = item.drive
    if (drive.distance_km != null) {
      distance = (distance ?? 0) + drive.distance_km
    }
    if (drive.duration_min != null) {
      duration = (duration ?? 0) + drive.duration_min
    }
    if (drive.speed_max_kmh != null) {
      speedMax =
        speedMax == null
          ? drive.speed_max_kmh
          : Math.max(speedMax, drive.speed_max_kmh)
    }
    if (item.range_loss_km != null) {
      rangeLoss = (rangeLoss ?? 0) + item.range_loss_km
    }
    if (item.energy_consumed_kwh != null) {
      energyConsumed = (energyConsumed ?? 0) + item.energy_consumed_kwh
    }
  }

  const points = sorted
    .flatMap((item) => item.points)
    .sort((left, right) => Date.parse(left.at) - Date.parse(right.at))
  const avgConsumption =
    energyConsumed != null && distance != null && distance > 0
      ? (energyConsumed / distance) * 100
      : null

  return {
    drive: {
      ...first,
      end_date: last.end_date,
      distance_km: distance,
      duration_min: duration,
      speed_max_kmh: speedMax,
      end_address: last.end_address,
      end_place: last.end_place,
      end_latitude: last.end_latitude,
      end_longitude: last.end_longitude,
    },
    points,
    range_loss_km: rangeLoss,
    energy_consumed_kwh: energyConsumed,
    avg_consumption_kwh_per_100km: avgConsumption,
  }
}

function applyDetails(details: DriveDetail[], version: number) {
  const sorted = sortDetails(details)
  segments.value = sorted.map((item) => item.drive)
  detail.value = mergeDetails(sorted)
  void enrichDriveAddresses(segments.value).then(() => {
    if (version === loadVersion) {
      detail.value = mergeDetails(sorted)
    }
  })
}

function cacheKey(driveID: number): string {
  return `xtesla:cache:drive:v3:${driveID}`
}

async function fetchDriveDetail(driveID: number): Promise<DriveDetail> {
  const cached = readCacheStale<DriveDetail>(
    cacheKey(driveID),
    DRIVE_DETAIL_STALE_TTL,
  )
  try {
    const fresh = await api.drive(driveID)
    writeCache(cacheKey(driveID), fresh, DRIVE_DETAIL_CACHE_TTL)
    return fresh
  } catch (loadError) {
    if (cached) {
      return cached
    }
    throw loadError
  }
}

async function loadDrive() {
  const version = ++loadVersion
  refreshing.value = true
  const driveID = Number(route.params.id)
  if (!Number.isInteger(driveID) || driveID <= 0) {
    error.value = t('error.invalidDrive')
    loading.value = false
    refreshing.value = false
    return
  }
  error.value = ''
  const ids = groupIDs.value.length > 1 ? groupIDs.value : [driveID]
  const cached = ids.map((id) =>
    readCacheStale<DriveDetail>(cacheKey(id), DRIVE_DETAIL_STALE_TTL),
  )
  if (cached.every((item) => item != null)) {
    applyDetails(cached as DriveDetail[], version)
    loading.value = false
  } else {
    loading.value = true
    detail.value = null
    segments.value = []
  }
  try {
    const fresh = await Promise.all(ids.map((id) => fetchDriveDetail(id)))
    if (version !== loadVersion) {
      return
    }
    applyDetails(fresh, version)
  } catch (loadError) {
    if (version === loadVersion && !detail.value) {
      error.value =
        loadError instanceof Error ? loadError.message : t('error.loadFailed')
    }
  } finally {
    if (version === loadVersion) {
      loading.value = false
      refreshing.value = false
    }
  }
}

usePageLoading(computed(() => loading.value || refreshing.value))
watch(
  () => [route.params.id, route.query.group],
  () => {
    void loadDrive()
  },
  { immediate: true },
)
</script>

<template>
  <section class="view drive-detail-view">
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
          v-for="index in 6"
          :key="index"
          class="metric-card card detail-metric-skeleton"
        >
          <span class="skeleton skeleton-line"></span>
          <strong class="skeleton skeleton-line"></strong>
        </article>
      </div>
      <article class="card drive-detail-map-card">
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

        <div
          v-if="segments.length > 1"
          class="drive-merge-meta detail-merge-meta"
        >
          <span>
            {{ t('drives.merged', { count: segments.length }) }} ·
            {{ t('drives.mergedByRule') }}
          </span>
          <div class="drive-merge-raw">
            <RouterLink
              v-for="segment in segments"
              :key="segment.id"
              :to="`/drives/${segment.id}`"
              :aria-label="t('drives.view', { id: segment.id })"
              :title="t('drives.view', { id: segment.id })"
            >
              #{{ segment.id }}
            </RouterLink>
          </div>
        </div>
      </article>

      <div class="metric-grid detail-metrics">
        <article class="metric-card card">
          <span>{{ t('detail.distance') }}</span>
          <strong>{{ formatKm(detail.drive.distance_km) }}</strong>
        </article>
        <article class="metric-card card">
          <span>{{ t('detail.rangeLoss') }}</span>
          <strong>{{ formatKm(detail.range_loss_km) }}</strong>
        </article>
        <article class="metric-card card">
          <span>{{ t('detail.energyConsumed') }}</span>
          <strong>{{ formatKWh(detail.energy_consumed_kwh) }}</strong>
        </article>
        <article class="metric-card card">
          <span>{{ t('detail.avgConsumption') }}</span>
          <strong>{{ formatNumber(detail.avg_consumption_kwh_per_100km, 1) }}<small> kWh/100km</small></strong>
        </article>
        <article class="metric-card card">
          <span>{{ t('detail.duration') }}</span>
          <strong>{{ formatDuration(detail.drive.duration_min) }}</strong>
        </article>
        <article class="metric-card card">
          <span>{{ t('detail.maxSpeed') }}</span>
          <strong>{{ detail.drive.speed_max_kmh ?? '--' }}<small> km/h</small></strong>
        </article>
      </div>

      <article v-if="hasMap" class="card drive-detail-map-card">
        <div class="section-head">
          <h2>{{ t('detail.tripTrack') }}</h2>
          <span>{{ detail.points.length }} {{ unitLabel('unit.samples', detail.points.length) }}</span>
        </div>
        <LocationMap
          :lat="mapLat"
          :lng="mapLng"
          :points="mapPoints"
          height="clamp(180px, 27dvh, 260px)"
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
