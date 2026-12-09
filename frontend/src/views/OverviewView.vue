<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import LocationMap from '../components/LocationMap.vue'
import { enrichDriveAddresses } from '../geocode'
import { usePageLoading } from '../refresh'
import type { DriveSummary, VehicleStatus } from '../types'
import { amapMarkerURL } from '../utils/geo'
import {
  driveEndLabel,
  driveEndName,
  driveStartLabel,
  driveStartName,
  formatAge,
  formatDateTime,
  formatKm,
  formatNumber,
  formatTemp,
  statusLabel,
  statusTone,
} from '../utils'

const loading = ref(true)
const refreshing = ref(false)
const error = ref('')
const status = ref<VehicleStatus | null>(null)
const recentDrives = ref<DriveSummary[]>([])
let vehicleID: number | null = null
let timer: number | undefined

const battery = computed(() => status.value?.battery_level ?? 0)
const fullRangeKm = computed(() => {
  const range = status.value?.rated_range_km ?? status.value?.ideal_range_km
  const level = status.value?.battery_level ?? status.value?.usable_battery_level
  if (range == null || level == null || range <= 0 || level <= 0) {
    return null
  }
  return (range / level) * 100
})
const batteryColor = computed(() => {
  const level = status.value?.battery_level
  if (level == null) {
    return '#8a94a3'
  }
  if (level < 20) {
    return '#cf6b6b'
  }
  if (level < 40) {
    return '#d2a44f'
  }
  return '#6f9d7f'
})
const batteryStyle = computed(() => ({
  background: `conic-gradient(${batteryColor.value} ${battery.value}%, rgba(255,255,255,.18) 0)`,
  '--battery-color': batteryColor.value,
}))
const tone = computed(() => (status.value ? statusTone(status.value) : 'offline'))
const hasLocation = computed(
  () => status.value?.latitude != null && status.value?.longitude != null,
)
const mapURL = computed(() => {
  if (!status.value?.latitude || !status.value?.longitude) {
    return ''
  }
  return amapMarkerURL(status.value.latitude, status.value.longitude)
})

async function loadOverview() {
  error.value = ''
  try {
    const vehicles = await api.vehicles()
    if (vehicles.length === 0) {
      error.value = 'TeslaMate 中还没有车辆数据'
      return
    }
    vehicleID = vehicles[0].id
    const [vehicleStatus, drives] = await Promise.all([
      api.status(vehicleID),
      api.drives(vehicleID, 3, 0),
    ])
    status.value = vehicleStatus
    recentDrives.value = drives.items
    void enrichDriveAddresses(recentDrives.value)
  } catch (loadError) {
    error.value = loadError instanceof Error ? loadError.message : '加载失败'
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

async function refreshStatus() {
  if (!vehicleID || refreshing.value) {
    return
  }
  refreshing.value = true
  try {
    status.value = await api.status(vehicleID)
    error.value = ''
  } catch (refreshError) {
    error.value = refreshError instanceof Error ? refreshError.message : '刷新失败'
  } finally {
    refreshing.value = false
  }
}

function onVisibilityChange() {
  if (document.visibilityState === 'visible') {
    void refreshStatus()
  }
}

usePageLoading(computed(() => loading.value || refreshing.value))
onMounted(async () => {
  await loadOverview()
  timer = window.setInterval(() => {
    if (document.visibilityState === 'visible') {
      void refreshStatus()
    }
  }, 30_000)
  document.addEventListener('visibilitychange', onVisibilityChange)
})

onUnmounted(() => {
  if (timer) {
    window.clearInterval(timer)
  }
  document.removeEventListener('visibilitychange', onVisibilityChange)
})
</script>

<template>
  <section class="view overview-view">
    <header class="view-head">
      <div>
        <p class="eyebrow">VEHICLE STATUS</p>
        <h1>车辆</h1>
      </div>
      <span v-if="status" class="count-badge">{{ statusLabel(status) }}</span>
    </header>

    <div v-if="loading" class="state-card">
      <span class="spinner"></span>
      <p>正在读取车辆状态...</p>
    </div>

    <div v-else-if="error && !status" class="state-card error-state">
      <p>{{ error }}</p>
      <button class="button" type="button" @click="loadOverview">重试</button>
    </div>

    <template v-else-if="status">
      <article class="hero-card card" :class="`tone-${tone}`">
        <div class="hero-head">
          <div>
            <p class="eyebrow">当前车辆</p>
            <h2>{{ status.vehicle.name || `Tesla Model ${status.vehicle.model}` }}</h2>
            <p class="vehicle-meta">
              Model {{ status.vehicle.model }}
              <span v-if="status.vehicle.marketing_name">· {{ status.vehicle.marketing_name }}</span>
              <span v-if="status.vehicle.vin_suffix">· VIN …{{ status.vehicle.vin_suffix }}</span>
            </p>
          </div>
        </div>

        <div class="hero-main">
          <div class="hero-energy">
            <div
              class="battery-orb"
              :style="batteryStyle"
            >
              <div class="battery-orb-inner">
                <strong>{{ status.battery_level ?? '--' }}<small>%</small></strong>
                <span>电量</span>
              </div>
            </div>
            <div class="range-block">
              <span class="range-label">表显续航</span>
              <strong>{{ formatKm(status.rated_range_km, 0) }}</strong>
              <span class="range-sub">
                可用电量 {{ status.usable_battery_level ?? '--' }}%
              </span>
              <span
                class="range-full"
                title="按当前表显续航和电量折算的满电估算"
              >
                满电约 {{ formatKm(fullRangeKm, 0) }}
              </span>
            </div>
          </div>

          <div class="hero-side">
            <div class="hero-data-grid">
              <div>
                <span>总里程</span>
                <strong>
                  {{ formatNumber(status.odometer_km, 0) }}<small> km</small>
                </strong>
              </div>
              <div>
                <span>当前速度</span>
                <strong>
                  {{ formatNumber(status.speed_kmh, 0) }}<small> km/h</small>
                </strong>
              </div>
              <div>
                <span>车内温度</span>
                <strong>{{ formatTemp(status.inside_temp_c) }}</strong>
              </div>
              <div>
                <span>车外温度</span>
                <strong>{{ formatTemp(status.outside_temp_c) }}</strong>
              </div>
            </div>

            <div class="hero-tire-card">
              <div class="hero-tire-title">
                <span>胎压</span>
              </div>
              <div class="hero-tire-values">
                <div class="tire-position front-left">
                  <span>左前</span>
                  <strong>{{ formatNumber(status.tpms.fl, 1) }}<small>bar</small></strong>
                </div>
                <div class="tire-position front-right">
                  <span>右前</span>
                  <strong>{{ formatNumber(status.tpms.fr, 1) }}<small>bar</small></strong>
                </div>
                <div class="tire-position rear-left">
                  <span>左后</span>
                  <strong>{{ formatNumber(status.tpms.rl, 1) }}<small>bar</small></strong>
                </div>
                <div class="tire-position rear-right">
                  <span>右后</span>
                  <strong>{{ formatNumber(status.tpms.rr, 1) }}<small>bar</small></strong>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div class="hero-foot">
          <span>最后更新 {{ formatAge(status.data_age_seconds) }}</span>
          <span v-if="status.stale" class="stale-note">车辆可能处于休眠状态</span>
        </div>
      </article>

      <p v-if="error" class="inline-error">{{ error }}</p>

      <article class="card location-card">
        <div class="section-head">
          <h2>当前位置</h2>
          <a v-if="mapURL" :href="mapURL" target="_blank" rel="noreferrer">地图打开</a>
        </div>
        <LocationMap
          v-if="hasLocation"
          :lat="status.latitude"
          :lng="status.longitude"
          :heading="status.heading"
          height="136px"
        />
        <p v-else class="empty-text">暂无位置数据</p>
        <p v-if="hasLocation" class="coordinate">
          {{ status.latitude?.toFixed(6) }}, {{ status.longitude?.toFixed(6) }}
        </p>
      </article>

      <article class="card recent-card">
        <div class="section-head">
          <h2>最近行程</h2>
          <RouterLink to="/drives">全部</RouterLink>
        </div>
        <div v-if="recentDrives.length" class="recent-trips">
          <div class="recent-tabs">
            <RouterLink
              v-for="drive in recentDrives"
              :key="drive.id"
              class="recent-tab"
              :to="`/drives/${drive.id}`"
              :aria-label="`查看行程 #${drive.id} 详情`"
            >
              <span class="recent-tab-id">#{{ drive.id }}</span>
              <span class="recent-tab-time">
                {{ formatDateTime(drive.start_date) }}
              </span>
              <strong>{{ formatKm(drive.distance_km) }}</strong>
              <span class="recent-tab-route">
                <span :title="driveStartName(drive)">
                  {{ driveStartLabel(drive) }}
                </span>
                <span class="recent-tab-arrow">→</span>
                <span :title="driveEndName(drive)">
                  {{ driveEndLabel(drive) }}
                </span>
              </span>
            </RouterLink>
          </div>
        </div>
        <p v-else class="empty-text">暂无行程记录</p>
      </article>
    </template>
  </section>
</template>
