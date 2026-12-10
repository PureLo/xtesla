<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute } from 'vue-router'
import { api } from '../api'
import { readCacheStale, writeCache } from '../cache'
import ChargeChart from '../components/ChargeChart.vue'
import LocationMap from '../components/LocationMap.vue'
import { enrichChargeAddresses } from '../geocode'
import { usePageLoading } from '../refresh'
import type { ChargeDetail } from '../types'
import { amapMarkerURL } from '../utils/geo'
import {
  chargeLevelLabel,
  chargePlaceDetail,
  chargeTypeLabel,
  formatCost,
  formatDateTime,
  formatDuration,
  formatKm,
  formatKWh,
  formatPower,
} from '../utils'

const route = useRoute()
const loading = ref(true)
const error = ref('')
const detail = ref<ChargeDetail | null>(null)
const CHARGE_DETAIL_CACHE_TTL = 10 * 60 * 1000
const CHARGE_DETAIL_STALE_TTL = 2 * 60 * 60 * 1000

const charge = computed(() => detail.value?.charge ?? null)
const hasMap = computed(
  () => charge.value?.latitude != null && charge.value?.longitude != null,
)
const mapURL = computed(() => {
  const item = charge.value
  if (!item?.latitude || !item?.longitude) {
    return ''
  }
  return amapMarkerURL(item.latitude, item.longitude, '充电位置')
})
const batteryBarStyle = computed(() => {
  const item = charge.value
  const start = Math.max(0, Math.min(100, item?.start_battery_level ?? 0))
  const end = Math.max(start, Math.min(100, item?.end_battery_level ?? start))
  return {
    background: `linear-gradient(90deg, #e7ebf0 0 ${start}%, #be8a32 ${start}% ${end}%, #e7ebf0 ${end}% 100%)`,
  }
})
const rangeGainLabel = computed(() => {
  const value = charge.value?.range_gain_km
  if (value == null) {
    return '--'
  }
  return `+${formatKm(value, 1)}`
})

async function loadCharge() {
  const chargeID = Number(route.params.id)
  if (!Number.isInteger(chargeID) || chargeID <= 0) {
    error.value = '无效的充电 ID'
    loading.value = false
    return
  }
  error.value = ''
  const key = `xtesla:cache:charge:v2:${chargeID}`
  const cached = readCacheStale<ChargeDetail>(
    key,
    CHARGE_DETAIL_STALE_TTL,
  )
  if (cached) {
    detail.value = cached
    loading.value = false
  } else {
    loading.value = true
  }
  try {
    const fresh = await api.charge(chargeID)
    detail.value = fresh
    writeCache(key, fresh, CHARGE_DETAIL_CACHE_TTL)
    if (detail.value) {
      void enrichChargeAddresses([detail.value.charge])
    }
  } catch (loadError) {
    error.value = loadError instanceof Error ? loadError.message : '加载失败'
  } finally {
    loading.value = false
  }
}

usePageLoading(loading)
onMounted(loadCharge)
</script>

<template>
  <section class="view charge-detail-view">
    <RouterLink to="/charges" class="back-link">‹ 返回充电</RouterLink>

    <template v-if="loading">
      <article class="card charge-hero charge-hero-skeleton">
        <div class="skeleton-record-head">
          <span class="skeleton skeleton-line"></span>
          <span class="skeleton skeleton-line"></span>
        </div>
        <span class="skeleton skeleton-line charge-skeleton-address"></span>
        <span class="skeleton charge-skeleton-battery"></span>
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
          <h2>充电位置</h2>
        </div>
        <span class="skeleton charge-map-skeleton"></span>
      </article>
    </template>

    <div v-else-if="error" class="state-card error-state">
      <p>{{ error }}</p>
      <RouterLink to="/charges" class="button">返回列表</RouterLink>
    </div>

    <template v-else-if="detail && charge">
      <article class="card charge-hero">
        <div class="charge-hero-top">
          <div class="charge-hero-tags">
            <span class="charge-type" :class="charge.charger_type || 'unknown'">
              {{ chargeTypeLabel(charge.charger_type) }}
            </span>
            <span v-if="charge.ongoing" class="charge-live">充电中</span>
          </div>
          <time :datetime="charge.start_date">
            {{ formatDateTime(charge.start_date) }}
          </time>
        </div>

        <p class="charge-hero-address">{{ chargePlaceDetail(charge) }}</p>

        <div class="charge-battery">
          <div class="charge-battery-head">
            <strong>
              {{ charge.start_battery_level ?? '--' }}<small>%</small>
            </strong>
            <span>
              {{
                charge.ongoing
                  ? '充电中'
                  : formatDuration(charge.duration_min)
              }}
            </span>
            <strong>
              {{ charge.end_battery_level ?? '--' }}<small>%</small>
            </strong>
          </div>
          <div class="charge-battery-track" :style="batteryBarStyle"></div>
          <div class="charge-battery-foot">
            <span>开始电量</span>
            <span>{{ charge.ongoing ? '充电中' : '结束电量' }}</span>
          </div>
        </div>
      </article>

      <div class="metric-grid detail-metrics">
        <article class="metric-card card">
          <span>充电量</span>
          <strong>{{ formatKWh(charge.energy_added_kwh) }}</strong>
        </article>
        <article class="metric-card card">
          <span>充电时长</span>
          <strong>{{ formatDuration(charge.duration_min) }}</strong>
        </article>
        <article class="metric-card card">
          <span>续航增加</span>
          <strong>{{ rangeGainLabel }}</strong>
        </article>
        <article class="metric-card card">
          <span>最大功率</span>
          <strong>{{ formatPower(charge.max_power_kw) }}</strong>
        </article>
      </div>

      <article v-if="hasMap" class="card">
        <div class="section-head">
          <h2>充电位置</h2>
          <a v-if="mapURL" :href="mapURL" target="_blank" rel="noreferrer">
            地图打开
          </a>
        </div>
        <LocationMap
          :lat="charge.latitude"
          :lng="charge.longitude"
          height="180px"
        />
      </article>

      <article v-if="detail.points.length > 1" class="card">
        <div class="section-head">
          <h2>功率与电量</h2>
          <span>{{ detail.points.length }} 个采样点</span>
        </div>
        <ChargeChart :points="detail.points" />
      </article>

      <article class="card charge-info-card">
        <div class="section-head">
          <h2>充电信息</h2>
          <span>{{ charge.sample_count }} 个采样点</span>
        </div>
        <dl class="charge-info-list">
          <div>
            <dt>开始时间</dt>
            <dd>{{ formatDateTime(charge.start_date) }}</dd>
          </div>
          <div>
            <dt>结束时间</dt>
            <dd>
              {{ charge.end_date ? formatDateTime(charge.end_date) : '充电中' }}
            </dd>
          </div>
          <div>
            <dt>起止电量</dt>
            <dd>{{ chargeLevelLabel(charge) }}</dd>
          </div>
          <div>
            <dt>平均功率</dt>
            <dd>{{ formatPower(charge.avg_power_kw, 1) }}</dd>
          </div>
          <div>
            <dt>电网电量</dt>
            <dd>{{ formatKWh(charge.energy_used_kwh) }}</dd>
          </div>
          <div>
            <dt>充电费用</dt>
            <dd>{{ formatCost(charge.cost) }}</dd>
          </div>
        </dl>
      </article>
    </template>
  </section>
</template>
