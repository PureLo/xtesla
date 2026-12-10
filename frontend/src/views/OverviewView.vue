<script setup lang="ts">
import {
  computed,
  defineAsyncComponent,
  onMounted,
  onUnmounted,
  ref,
} from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import ListSkeleton from '../components/ListSkeleton.vue'
import { enrichDriveAddresses } from '../geocode'
import { defaultCustomRange } from '../range'
import { usePageLoading } from '../refresh'
import type {
  BatteryRangePoint,
  BatteryRangeHistory,
  DriveSummary,
  SentryAlert,
  VehicleStatus,
} from '../types'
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
  statusTone,
} from '../utils'
import { loadPrimaryVehicle } from '../vehicles'

const BatteryRangeChart = defineAsyncComponent(
  () => import('../components/BatteryRangeChart.vue'),
)
const LocationMap = defineAsyncComponent(
  () => import('../components/LocationMap.vue'),
)

const loading = ref(true)
const refreshing = ref(false)
const error = ref('')
const statusLoading = ref(true)
const recentDrivesLoading = ref(true)
const historyLoading = ref(true)
const alertLoading = ref(true)
const statusError = ref('')
const recentDrivesError = ref('')
const historyError = ref('')
const status = ref<VehicleStatus | null>(null)
const recentDrives = ref<DriveSummary[]>([])
const batteryHistory = ref<BatteryRangeHistory | null>(null)
const sentryAlert = ref<SentryAlert | null>(null)
const historyRange = defaultCustomRange(7)
let vehicleID: number | null = null
let timer: number | undefined

interface VehicleStatusTag {
  key: string
  label: string
  tone: 'charging' | 'driving' | 'parked' | 'online' | 'offline' | 'active'
}

const battery = computed(() => status.value?.battery_level ?? 0)
const sentryAlertEvents = computed(() => sentryAlert.value?.event_count ?? 0)
const sentryAlertTriggers = computed(() => sentryAlert.value?.trigger_count ?? 0)
const hasSentryAlert = computed(
  () => Boolean(sentryAlert.value?.available) && sentryAlertEvents.value > 0,
)
const sentryAlertLabel = computed(() => {
  const events = sentryAlertEvents.value
  const triggers = sentryAlertTriggers.value
  if (events === 0) {
    return ''
  }
  if (triggers > events) {
    return `上次行驶后新增 ${events} 条 · ${triggers} 次触发`
  }
  return `上次行驶后新增 ${events} 条记录`
})
const historyPoints = computed<BatteryRangePoint[]>(() => {
  const points = [...(batteryHistory.value?.points ?? [])]
  const current = status.value
  if (!current?.last_updated) {
    return points
  }
  const timestamp = new Date(current.last_updated).getTime()
  if (Number.isNaN(timestamp)) {
    return points
  }
  const last = points[points.length - 1]
  const lastTimestamp = last ? new Date(last.at).getTime() : 0
  const range = current.rated_range_km ?? current.ideal_range_km
  if (
    timestamp <= lastTimestamp ||
    (current.battery_level == null && range == null)
  ) {
    return points
  }
  points.push({
    at: current.last_updated,
    battery_level: current.battery_level,
    range_km: range,
  })
  return points
})
const vehicleStatusTags = computed<VehicleStatusTag[]>(() => {
  const current = status.value
  if (!current) {
    return []
  }
  const connection =
    current.state === 'online'
      ? '在线'
      : current.state === 'asleep'
        ? '休眠'
        : current.state === 'offline'
          ? '离线'
          : '状态未知'
  const motion = current.is_charging
    ? { label: '充电中', tone: 'charging' as const }
    : current.is_driving
      ? { label: '行驶中', tone: 'driving' as const }
      : { label: '驻车', tone: 'parked' as const }
  const tags: VehicleStatusTag[] = [
    {
      key: 'motion',
      label: motion.label,
      tone: motion.tone,
    },
  ]
  if (current.is_climate_on) {
    tags.push({
      key: 'climate',
      label: '空调开启',
      tone: 'active',
    })
  }
  if (current.is_battery_heater_on) {
    tags.push({
      key: 'battery-heater',
      label: '电池预热',
      tone: 'active',
    })
  }
  if (current.is_front_defroster_on || current.is_rear_defroster_on) {
    tags.push({
      key: 'defroster',
      label: '除霜开启',
      tone: 'active',
    })
  }
  if (current.fan_status != null && current.fan_status > 0) {
    tags.push({
      key: 'fan',
      label: `风扇 ${current.fan_status} 档`,
      tone: 'active',
    })
  }
  tags.push({
    key: 'connection',
    label: connection,
    tone: current.state === 'online' ? 'online' : 'offline',
  })
  return tags
})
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

async function loadStatus() {
  if (!vehicleID) {
    return
  }
  statusLoading.value = true
  statusError.value = ''
  try {
    status.value = await api.status(vehicleID)
  } catch (loadError) {
    statusError.value =
      loadError instanceof Error ? loadError.message : '车辆状态加载失败'
  } finally {
    statusLoading.value = false
  }
}

async function loadRecentDrives() {
  if (!vehicleID) {
    return
  }
  recentDrivesLoading.value = true
  recentDrivesError.value = ''
  try {
    const drives = await api.drives(vehicleID, 3, 0)
    recentDrives.value = drives.items
    void enrichDriveAddresses(recentDrives.value)
  } catch (loadError) {
    recentDrivesError.value =
      loadError instanceof Error ? loadError.message : '行程加载失败'
  } finally {
    recentDrivesLoading.value = false
  }
}

async function loadBatteryHistory() {
  if (!vehicleID) {
    return
  }
  historyLoading.value = true
  historyError.value = ''
  try {
    batteryHistory.value = await api.batteryRange(
      vehicleID,
      historyRange.start,
      historyRange.end,
    )
  } catch (loadError) {
    historyError.value =
      loadError instanceof Error ? loadError.message : '续航曲线加载失败'
  } finally {
    historyLoading.value = false
  }
}

async function loadSentryAlert() {
  if (!vehicleID) {
    return
  }
  alertLoading.value = true
  try {
    sentryAlert.value = await api.sentryAlert(vehicleID)
  } catch {
    sentryAlert.value = null
  } finally {
    alertLoading.value = false
  }
}

async function loadOverview() {
  error.value = ''
  loading.value = true
  try {
    const vehicle = await loadPrimaryVehicle()
    if (!vehicle) {
      error.value = 'TeslaMate 中还没有车辆数据'
      return
    }
    vehicleID = vehicle.id
    loading.value = false
    void loadStatus()
    void loadRecentDrives()
    void loadBatteryHistory()
    void loadSentryAlert()
  } catch (loadError) {
    error.value = loadError instanceof Error ? loadError.message : '加载失败'
  } finally {
    loading.value = false
    if (!vehicleID) {
      statusLoading.value = false
      recentDrivesLoading.value = false
      historyLoading.value = false
      alertLoading.value = false
    }
  }
}

async function refreshStatus() {
  if (!vehicleID || refreshing.value) {
    return
  }
  refreshing.value = true
  await Promise.allSettled([loadStatus(), loadSentryAlert()])
  refreshing.value = false
}

function onVisibilityChange() {
  if (document.visibilityState === 'visible') {
    void refreshStatus()
  }
}

usePageLoading(
  computed(() => loading.value || (statusLoading.value && !status.value)),
)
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
    <div
      v-if="(error || statusError) && !status && !statusLoading"
      class="state-card error-state"
    >
      <p>{{ error || statusError }}</p>
      <button class="button" type="button" @click="loadOverview">重试</button>
    </div>

    <template v-else-if="!status">
      <article
        class="hero-card card hero-skeleton skeleton-shell"
        aria-busy="true"
        aria-label="正在读取车辆状态"
      >
        <div class="hero-skeleton-head">
          <div>
            <span class="skeleton skeleton-line hero-skeleton-kicker"></span>
            <span class="skeleton skeleton-line hero-skeleton-title"></span>
            <span class="skeleton skeleton-line hero-skeleton-meta"></span>
          </div>
          <span class="skeleton hero-skeleton-pill"></span>
        </div>
        <div class="hero-skeleton-main">
          <span class="skeleton hero-skeleton-orb"></span>
          <span class="hero-skeleton-range">
            <i class="skeleton skeleton-line"></i>
            <i class="skeleton skeleton-line"></i>
            <i class="skeleton skeleton-line"></i>
          </span>
          <span class="hero-skeleton-grid">
            <i v-for="index in 4" :key="index" class="skeleton"></i>
          </span>
          <span class="hero-skeleton-tires">
            <i v-for="index in 4" :key="index" class="skeleton skeleton-line"></i>
          </span>
        </div>
        <span class="skeleton skeleton-line hero-skeleton-foot"></span>
      </article>

      <div class="card vehicle-shortcut vehicle-shortcut-skeleton">
        <span class="skeleton hero-skeleton-shortcut-icon"></span>
        <span class="vehicle-shortcut-copy">
          <i class="skeleton skeleton-line"></i>
          <i class="skeleton skeleton-line short"></i>
        </span>
      </div>

      <article class="card energy-card">
        <div class="section-head">
          <h2>电量与续航</h2>
          <span>近 7 天 · 剩余电量 / 续航</span>
        </div>
        <span class="skeleton energy-chart-skeleton"></span>
      </article>

      <article class="card location-card">
        <div class="section-head">
          <h2>当前位置</h2>
          <span class="skeleton skeleton-line overview-skeleton-link"></span>
        </div>
        <span class="skeleton location-map-skeleton"></span>
        <span class="skeleton skeleton-line overview-skeleton-coordinate"></span>
      </article>

      <article class="card recent-card">
        <div class="section-head">
          <h2>最近行程</h2>
          <span class="skeleton skeleton-line overview-skeleton-link"></span>
        </div>
        <div class="recent-trips">
          <ListSkeleton kind="drive" :count="2" compact />
        </div>
      </article>
    </template>

    <template v-else>
      <article class="hero-card card" :class="`tone-${tone}`">
        <div class="hero-head">
          <div class="hero-head-main">
            <p class="eyebrow">当前车辆</p>
            <h2>{{ status.vehicle.name || `Tesla Model ${status.vehicle.model}` }}</h2>
            <p class="vehicle-meta">
              Model {{ status.vehicle.model }}
              <span v-if="status.vehicle.marketing_name">· {{ status.vehicle.marketing_name }}</span>
              <span v-if="status.vehicle.vin_suffix">· VIN …{{ status.vehicle.vin_suffix }}</span>
            </p>
          </div>
          <div class="hero-status" aria-label="当前车辆状态">
            <span
              v-for="tag in vehicleStatusTags"
              :key="tag.key"
              class="hero-status-pill"
              :class="`tone-${tag.tone}`"
            >
              {{ tag.label }}
            </span>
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

      <RouterLink
        to="/sentry"
        class="card vehicle-shortcut"
        :class="{ 'has-sentry-alert': hasSentryAlert }"
      >
        <span class="vehicle-shortcut-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24">
            <path d="M12 3 20 6v5c0 5-3.4 8.4-8 10-4.6-1.6-8-5-8-10V6l8-3Z" />
            <path d="m9 12 2 2 4-4" />
          </svg>
        </span>
        <span class="vehicle-shortcut-copy">
          <strong>
            哨兵记录
            <span v-if="hasSentryAlert" class="vehicle-shortcut-badge">
              新 {{ sentryAlertEvents }}
            </span>
          </strong>
          <small
            v-if="alertLoading && !sentryAlert"
            class="vehicle-shortcut-loading"
          >
            正在检查新记录…
          </small>
          <small
            v-else-if="hasSentryAlert"
            class="vehicle-shortcut-alert-text"
          >
            {{ sentryAlertLabel }}
          </small>
          <small v-else>查看车辆安全触发事件</small>
        </span>
        <span class="chevron" aria-hidden="true">›</span>
      </RouterLink>

      <article class="card energy-card">
        <div class="section-head">
          <h2>电量与续航</h2>
          <span>近 7 天 · 剩余电量 / 续航</span>
        </div>
        <span
          v-if="historyLoading"
          class="skeleton energy-chart-skeleton"
          aria-hidden="true"
        ></span>
        <div v-else-if="historyPoints.length > 1" class="async-reveal">
          <Suspense>
            <BatteryRangeChart :points="historyPoints" />
            <template #fallback>
              <span class="skeleton energy-chart-skeleton"></span>
            </template>
          </Suspense>
        </div>
        <p v-else class="empty-text">
          {{ historyError || '近 7 天暂无电量与续航数据' }}
        </p>
      </article>

      <p v-if="error || statusError" class="inline-error">
        {{ error || statusError }}
      </p>

      <article class="card location-card">
        <div class="section-head">
          <h2>当前位置</h2>
          <a v-if="mapURL" :href="mapURL" target="_blank" rel="noreferrer">地图打开</a>
        </div>
        <Suspense v-if="hasLocation">
          <LocationMap
            :lat="status.latitude"
            :lng="status.longitude"
            :heading="status.heading"
            height="136px"
          />
          <template #fallback>
            <span class="skeleton location-map-skeleton"></span>
          </template>
        </Suspense>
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
        <div v-if="recentDrivesLoading" class="recent-trips">
          <ListSkeleton kind="drive" :count="2" compact />
        </div>
        <div v-else-if="recentDrives.length" class="recent-trips async-reveal">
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
        <p v-else class="empty-text">
          {{ recentDrivesError || '暂无行程记录' }}
        </p>
      </article>
    </template>
  </section>
</template>
