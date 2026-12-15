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
import { t } from '../i18n'
import { useNearViewport } from '../nearViewport'
import { defaultCustomRange } from '../range'
import { usePageLoading } from '../refresh'
import type {
  ActivitySegment,
  BatteryRangePoint,
  BatteryRangeHistory,
  DriveSummary,
  SentryAlert,
  VehicleActivity,
  VehicleStatus,
} from '../types'
import { amapMarkerURL } from '../utils/geo'
import {
  driveEndLabel,
  driveEndName,
  driveStartLabel,
  driveStartName,
  formatAge,
  formatCompactDuration,
  formatDateTime,
  formatKm,
  formatNumber,
  formatTime,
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
const activityLoading = ref(true)
const recentDrivesLoading = ref(true)
const historyLoading = ref(true)
const alertLoading = ref(true)
const statusError = ref('')
const activityError = ref('')
const recentDrivesError = ref('')
const historyError = ref('')
const status = ref<VehicleStatus | null>(null)
const activity = ref<VehicleActivity | null>(null)
const recentDrives = ref<DriveSummary[]>([])
const batteryHistory = ref<BatteryRangeHistory | null>(null)
const sentryAlert = ref<SentryAlert | null>(null)
const historyRange = defaultCustomRange(7)
const { target: energyCard, visible: energyVisible } = useNearViewport()
const { target: locationCard, visible: locationVisible } = useNearViewport()
let vehicleID: number | null = null
let timer: number | undefined
let alertRequestVersion = 0

interface VehicleStatusTag {
  key: string
  label: string
  tone:
    | 'charging'
    | 'driving'
    | 'parked'
    | 'online'
    | 'offline'
    | 'active'
    | 'sentry'
    | 'sentry-off'
}

interface ActivityPart {
  kind: ActivitySegment['kind']
  label: string
  seconds: number
  percentLabel: string
  duration: string
}

type TireKey = 'fl' | 'fr' | 'rl' | 'rr'

interface TireReading {
  key: TireKey
  label: string
  value: string
  warning: boolean
  missing: boolean
}

const TIRE_LOW_BAR = 2.5
const SENTRY_ALERT_POLL_MS = 600
const MAX_SENTRY_ALERT_POLLS = 12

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
    return t('overview.sentryNew', { events, triggers })
  }
  return t('overview.sentryNewEvents', { events })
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
    usable_battery_level: current.usable_battery_level,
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
      ? t('common.online')
      : current.state === 'asleep'
        ? t('common.asleep')
        : current.state === 'offline'
          ? t('common.offline')
          : t('common.unknownState')
  const motion = current.is_charging
    ? { label: t('common.chargingNow'), tone: 'charging' as const }
    : current.is_driving
      ? { label: t('common.driving'), tone: 'driving' as const }
      : { label: t('common.parked'), tone: 'parked' as const }
  const tags: VehicleStatusTag[] = [
    {
      key: 'motion',
      label: motion.label,
      tone: motion.tone,
    },
  ]
  if (current.sentry_mode != null) {
    tags.push({
      key: 'sentry',
      label: current.sentry_mode
        ? t('overview.sentryOn')
        : t('overview.sentryOff'),
      tone: current.sentry_mode ? 'sentry' : 'sentry-off',
    })
  }
  const isOnline = current.state === 'online'
  const liveClimate = isOnline && current.is_climate_on === true
  if (liveClimate) {
    tags.push({
      key: 'climate',
      label: t('overview.climate'),
      tone: 'active',
    })
  }
  if (isOnline && current.is_battery_heater_on) {
    tags.push({
      key: 'battery-heater',
      label: t('overview.batteryHeater'),
      tone: 'active',
    })
  }
  if (
    isOnline &&
    (current.is_front_defroster_on || current.is_rear_defroster_on)
  ) {
    tags.push({
      key: 'defroster',
      label: t('overview.defrost'),
      tone: 'active',
    })
  }
  if (
    liveClimate &&
    current.fan_status != null &&
    current.fan_status > 0
  ) {
    tags.push({
      key: 'fan',
      label: t('overview.fan', { level: current.fan_status }),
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
  const level = status.value?.usable_battery_level ?? status.value?.battery_level
  if (range == null || level == null || range <= 0 || level <= 0) {
    return null
  }
  return (range / level) * 100
})
const displayedRangeKm = computed(
  () => status.value?.rated_range_km ?? status.value?.ideal_range_km ?? null,
)
const tireSummaryLabel = computed(() => {
  const tpms = status.value?.tpms
  if (!tpms) {
    return t('overview.tirePressure')
  }
  return [
    t('overview.tirePressure'),
    `${t('overview.frontAxle')} ${t('overview.frontLeft')} ${formatNumber(tpms.fl, 1)} / ${t('overview.frontRight')} ${formatNumber(tpms.fr, 1)}`,
    `${t('overview.rearAxle')} ${t('overview.rearLeft')} ${formatNumber(tpms.rl, 1)} / ${t('overview.rearRight')} ${formatNumber(tpms.rr, 1)}`,
  ].join(' · ')
})
const tireReadings = computed<TireReading[]>(() => {
  const tpms = status.value?.tpms
  const defs: {
    key: TireKey
    labelKey:
      | 'overview.frontLeft'
      | 'overview.frontRight'
      | 'overview.rearLeft'
      | 'overview.rearRight'
  }[] = [
    { key: 'fl', labelKey: 'overview.frontLeft' },
    { key: 'fr', labelKey: 'overview.frontRight' },
    { key: 'rl', labelKey: 'overview.rearLeft' },
    { key: 'rr', labelKey: 'overview.rearRight' },
  ]
  return defs.map(({ key, labelKey }) => {
    const reading = tpms?.[key] ?? null
    return {
      key,
      label: t(labelKey),
      value: formatNumber(reading, 1),
      warning: reading != null && reading < TIRE_LOW_BAR,
      missing: reading == null,
    }
  })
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
const activitySegments = computed(() =>
  (activity.value?.segments ?? []).filter(
    (segment) => segment.duration_seconds > 0,
  ),
)

function activityDuration(seconds: number): string {
  const minutes = seconds > 0 ? Math.max(1, Math.round(seconds / 60)) : 0
  return formatCompactDuration(minutes)
}

function formatTempShort(value: number | null): string {
  return value == null || Number.isNaN(value) ? '--' : `${value.toFixed(1)}°`
}

const activityParts = computed<ActivityPart[]>(() => {
  const current = activity.value
  const total = current?.duration_seconds ?? 0
  if (!current || total <= 0) {
    return []
  }
  const entries = [
    {
      kind: 'drive' as const,
      label: t('overview.activityDrive'),
      seconds: current.driving_seconds,
    },
    {
      kind: 'charge' as const,
      label: t('overview.activityCharge'),
      seconds: current.charging_seconds,
    },
    {
      kind: 'park' as const,
      label: t('overview.activityPark'),
      seconds: current.parked_seconds,
    },
  ]
  return entries.map((entry) => {
    const percent = (entry.seconds / total) * 100
    return {
      ...entry,
      percentLabel: `${percent >= 10 ? percent.toFixed(0) : percent.toFixed(1)}%`,
      duration: activityDuration(entry.seconds),
    }
  })
})
const activityAriaLabel = computed(() => {
  const parts = activityParts.value
  const value = (kind: ActivityPart['kind']) =>
    parts.find((part) => part.kind === kind)?.duration ??
    activityDuration(0)
  return t('overview.activityAria', {
    driving: value('drive'),
    charging: value('charge'),
    parked: value('park'),
  })
})

function activitySegmentTitle(segment: ActivitySegment): string {
  const labels: Record<ActivitySegment['kind'], string> = {
    drive: t('overview.activityDrive'),
    charge: t('overview.activityCharge'),
    park: t('overview.activityPark'),
  }
  return `${labels[segment.kind]} ${formatTime(segment.start_date)}–${formatTime(
    segment.end_date,
  )} · ${activityDuration(segment.duration_seconds)}`
}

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
      loadError instanceof Error ? loadError.message : t('error.statusLoad')
  } finally {
    statusLoading.value = false
  }
}

async function loadActivity() {
  if (!vehicleID) {
    return
  }
  activityLoading.value = true
  activityError.value = ''
  try {
    activity.value = await api.activity(vehicleID, 24)
  } catch (loadError) {
    activityError.value =
      loadError instanceof Error ? loadError.message : t('overview.noActivity')
  } finally {
    activityLoading.value = false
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
      loadError instanceof Error ? loadError.message : t('error.drivesLoad')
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
      loadError instanceof Error ? loadError.message : t('error.rangeLoad')
  } finally {
    historyLoading.value = false
  }
}

async function loadSentryAlert() {
  if (!vehicleID) {
    return
  }
  const version = ++alertRequestVersion
  alertLoading.value = true
  try {
    let alert = await api.sentryAlert(vehicleID)
    if (version !== alertRequestVersion) {
      return
    }
    if (alert.available && alert.event_count > 0) {
      sentryAlert.value = alert
    }
    for (
      let attempt = 0;
      alert.refreshing && attempt < MAX_SENTRY_ALERT_POLLS;
      attempt++
    ) {
      await new Promise((resolve) =>
        window.setTimeout(resolve, SENTRY_ALERT_POLL_MS),
      )
      if (version !== alertRequestVersion) {
        return
      }
      alert = await api.sentryAlert(vehicleID)
    }
    if (version === alertRequestVersion) {
      sentryAlert.value = alert
    }
  } catch {
    if (version === alertRequestVersion && !sentryAlert.value) {
      sentryAlert.value = null
    }
  } finally {
    if (version === alertRequestVersion) {
      alertLoading.value = false
    }
  }
}

async function loadOverview() {
  error.value = ''
  loading.value = true
  try {
    const vehicle = await loadPrimaryVehicle()
    if (!vehicle) {
      error.value = t('error.noVehicle')
      return
    }
    vehicleID = vehicle.id
    loading.value = false
    void loadStatus()
    void loadActivity()
    void loadRecentDrives()
    void loadBatteryHistory()
    void loadSentryAlert()
  } catch (loadError) {
    error.value =
      loadError instanceof Error ? loadError.message : t('error.loadFailed')
  } finally {
    loading.value = false
    if (!vehicleID) {
      statusLoading.value = false
      activityLoading.value = false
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
  await Promise.allSettled([loadStatus(), loadActivity(), loadSentryAlert()])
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
  alertRequestVersion++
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
      <button class="button" type="button" @click="loadOverview">
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else-if="!status">
      <article
        class="hero-card card hero-skeleton skeleton-shell"
        aria-busy="true"
        :aria-label="t('overview.loadingStatus')"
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
          <span class="skeleton hero-skeleton-vehicle"></span>
        </div>
        <span class="skeleton skeleton-line hero-skeleton-foot"></span>
      </article>

      <article class="card activity-card">
        <div class="section-head">
          <h2>{{ t('overview.activityTitle') }}</h2>
          <span>{{ t('overview.activityRolling') }}</span>
        </div>
        <span class="skeleton activity-skeleton"></span>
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
          <h2>{{ t('overview.energyRange') }}</h2>
          <span>{{ t('overview.last7BatteryRange') }}</span>
        </div>
        <span class="skeleton energy-chart-skeleton"></span>
      </article>

      <article class="card location-card">
        <div class="section-head">
          <h2>{{ t('overview.location') }}</h2>
          <span class="skeleton skeleton-line overview-skeleton-link"></span>
        </div>
        <span class="skeleton location-map-skeleton"></span>
        <span class="skeleton skeleton-line overview-skeleton-coordinate"></span>
      </article>

      <article class="card recent-card">
        <div class="section-head">
          <h2>{{ t('overview.recentTrips') }}</h2>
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
            <p class="eyebrow">{{ t('overview.currentVehicle') }}</p>
            <h2>{{ status.vehicle.name || `Tesla Model ${status.vehicle.model}` }}</h2>
            <p class="vehicle-meta">
              Model {{ status.vehicle.model }}
              <span v-if="status.vehicle.marketing_name">· {{ status.vehicle.marketing_name }}</span>
              <span v-if="status.vehicle.vin_suffix">· VIN …{{ status.vehicle.vin_suffix }}</span>
            </p>
          </div>
          <div class="hero-head-side">
            <div class="hero-status" :aria-label="t('overview.currentStatus')">
              <span
                v-for="tag in vehicleStatusTags"
                :key="tag.key"
                class="hero-status-pill"
                :class="`tone-${tag.tone}`"
              >
                {{ tag.label }}
              </span>
            </div>
            <div class="hero-quick-stats">
              <span>
                <small>{{ t('overview.insideTemp') }}</small>
                <strong>{{ formatTempShort(status.inside_temp_c) }}</strong>
              </span>
              <i class="hero-quick-divider" aria-hidden="true"></i>
              <span>
                <small>{{ t('overview.outsideTemp') }}</small>
                <strong>{{ formatTempShort(status.outside_temp_c) }}</strong>
              </span>
            </div>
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
              </div>
            </div>
            <div class="range-block">
              <span class="range-label">{{ t('overview.displayedRange') }}</span>
              <span
                class="range-value"
                :aria-label="t('overview.displayedRange')"
              >
                <strong>{{ formatNumber(displayedRangeKm, 0) }}</strong>
                <small>km</small>
              </span>
              <span
                class="range-full"
                :title="t('overview.fullChargeEstimate')"
              >
                {{
                  t('overview.fullChargeApprox', {
                    value: formatKm(fullRangeKm, 0),
                  })
                }}
              </span>
            </div>
          </div>

          <div class="hero-vehicle-visual">
            <span class="hero-car-stage">
              <img
                class="hero-car-photo"
                src="/vehicle-modely-official-480.webp"
                srcset="
                  /vehicle-modely-official-240.webp 240w,
                  /vehicle-modely-official-320.webp 320w,
                  /vehicle-modely-official-480.webp 480w,
                  /vehicle-modely-official-720.webp 720w
                "
                sizes="(min-width: 640px) 320px, (min-width: 560px) 240px, (max-width: 359px) 108px, 136px"
                width="817"
                height="357"
                alt=""
                aria-hidden="true"
                draggable="false"
                loading="eager"
                fetchpriority="high"
                decoding="async"
              />
            </span>
            <span
              class="hero-tire-summary"
              role="group"
              :aria-label="tireSummaryLabel"
              :title="tireSummaryLabel"
            >
              <span class="hero-tire-title">
                <small>{{ t('overview.tirePressureShort') }}</small>
                <em>{{ t('overview.tirePressureUnit') }}</em>
              </span>
              <span class="hero-tire-grid">
                <span
                  v-for="reading in tireReadings"
                  :key="reading.key"
                  class="hero-tire-cell"
                  :class="{
                    'is-warning': reading.warning,
                    'is-missing': reading.missing,
                  }"
                >
                  <small>{{ reading.label }}</small>
                  <strong>{{ reading.value }}</strong>
                </span>
              </span>
            </span>
          </div>
        </div>

        <div class="hero-foot">
          <span class="hero-foot-meta">
            <span>
              {{
                t('overview.lastUpdated', {
                  age: formatAge(status.data_age_seconds),
                })
              }}
            </span>
            <span v-if="status.stale" class="stale-note">
              {{ t('overview.maySleep') }}
            </span>
          </span>
          <span class="hero-foot-odometer">
            <small>{{ t('overview.totalOdometer') }}</small>
            <strong>{{ formatNumber(status.odometer_km, 0) }}</strong>
            <em>km</em>
          </span>
        </div>
      </article>

      <article class="card activity-card">
        <div class="section-head">
          <h2>{{ t('overview.activityTitle') }}</h2>
          <span>{{ t('overview.activityRolling') }}</span>
        </div>
        <span
          v-if="activityLoading && !activity"
          class="skeleton activity-skeleton"
          aria-hidden="true"
        ></span>
        <template v-else-if="activitySegments.length">
          <div
            class="activity-track"
            role="img"
            :aria-label="activityAriaLabel"
          >
            <span
              v-for="(segment, index) in activitySegments"
              :key="`${segment.start_date}-${index}`"
              class="activity-segment"
              :class="`is-${segment.kind}`"
              :style="{ flexGrow: segment.duration_seconds }"
              :title="activitySegmentTitle(segment)"
            ></span>
          </div>
          <div class="activity-legend">
            <div
              v-for="part in activityParts"
              :key="part.kind"
              class="activity-stat"
              :class="`is-${part.kind}`"
            >
              <span class="activity-stat-label">
                <i :class="`is-${part.kind}`"></i>
                {{ part.label }}
              </span>
              <strong>{{ part.duration }}</strong>
              <small>{{ part.percentLabel }}</small>
            </div>
          </div>
        </template>
        <p v-else class="empty-text">
          {{ activityError || t('overview.noActivity') }}
        </p>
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
            {{ t('overview.sentryRecords') }}
            <span v-if="hasSentryAlert" class="vehicle-shortcut-badge">
              {{ t('overview.newCount', { count: sentryAlertEvents }) }}
            </span>
          </strong>
          <small
            v-if="alertLoading && !sentryAlert"
            class="vehicle-shortcut-loading"
          >
            {{ t('overview.checkingNewRecords') }}
          </small>
          <small
            v-else-if="hasSentryAlert"
            class="vehicle-shortcut-alert-text"
          >
            {{ sentryAlertLabel }}
          </small>
          <small v-else>{{ t('overview.safetyEvents') }}</small>
        </span>
        <span class="chevron" aria-hidden="true">›</span>
      </RouterLink>

      <article ref="energyCard" class="card energy-card">
        <div class="section-head">
          <h2>{{ t('overview.energyRange') }}</h2>
          <span>{{ t('overview.last7BatteryRange') }}</span>
        </div>
        <span
          v-if="historyLoading"
          class="skeleton energy-chart-skeleton"
          aria-hidden="true"
        ></span>
        <div v-else-if="historyPoints.length > 1" class="async-reveal">
          <Suspense v-if="energyVisible">
            <BatteryRangeChart :points="historyPoints" />
            <template #fallback>
              <span class="skeleton energy-chart-skeleton"></span>
            </template>
          </Suspense>
          <span
            v-else
            class="skeleton energy-chart-skeleton"
            aria-hidden="true"
          ></span>
        </div>
        <p v-else class="empty-text">
          {{ historyError || t('overview.noBatteryRange') }}
        </p>
      </article>

      <p v-if="error || statusError" class="inline-error">
        {{ error || statusError }}
      </p>

      <article ref="locationCard" class="card location-card">
        <div class="section-head">
          <h2>{{ t('overview.location') }}</h2>
          <a v-if="mapURL" :href="mapURL" target="_blank" rel="noreferrer">
            {{ t('common.mapOpen') }}
          </a>
        </div>
        <Suspense v-if="hasLocation && locationVisible">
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
        <span
          v-else-if="hasLocation"
          class="skeleton location-map-skeleton"
          aria-hidden="true"
        ></span>
        <p v-else class="empty-text">{{ t('overview.noLocation') }}</p>
        <p v-if="hasLocation" class="coordinate">
          {{ status.latitude?.toFixed(6) }}, {{ status.longitude?.toFixed(6) }}
        </p>
      </article>

      <article class="card recent-card">
        <RouterLink
          to="/drives"
          class="section-head recent-head"
          :aria-label="t('overview.viewAllTrips')"
        >
          <h2>{{ t('overview.recentTrips') }}</h2>
          <span class="recent-head-more">
            {{ t('overview.allTrips') }}
            <span class="chevron" aria-hidden="true">›</span>
          </span>
        </RouterLink>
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
              :aria-label="t('overview.viewTrip', { id: drive.id })"
            >
              <span class="recent-tab-id">#{{ drive.id }}</span>
              <span class="recent-tab-time">
                {{ formatDateTime(drive.start_date) }}
              </span>
              <strong>{{ formatKm(drive.distance_km) }}</strong>
              <span class="recent-tab-chevron" aria-hidden="true">›</span>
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
          {{ recentDrivesError || t('overview.noTrips') }}
        </p>
      </article>
    </template>
  </section>
</template>
