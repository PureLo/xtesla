<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { api } from '../api'
import { readCacheStale, writeCache } from '../cache'
import { t, unitLabel } from '../i18n'
import ListSkeleton from '../components/ListSkeleton.vue'
import RangeCustom from '../components/RangeCustom.vue'
import RangeStats from '../components/RangeStats.vue'
import RangeStatsSkeleton from '../components/RangeStatsSkeleton.vue'
import RangeTabs from '../components/RangeTabs.vue'
import {
  DEFAULT_RANGE,
  RANGE_OPTIONS,
  defaultCustomRange,
  formatRangeDate,
  normalizeDateRange,
} from '../range'
import type { RangeValue } from '../range'
import { usePageLoading } from '../refresh'
import type { SentryEvent, SentryPage } from '../types'
import {
  formatDateTime,
  formatDuration,
  formatNumber,
  formatTime,
  formatWeekday,
} from '../utils'
import { loadPrimaryVehicle } from '../vehicles'

const PAGE_SIZE = 30
const SENTRY_PAGE_CACHE_TTL = 60 * 1000
const SENTRY_PAGE_STALE_TTL = 10 * 60 * 1000
const MAX_SENTRY_REFRESH_POLLS = 12
const customRange = defaultCustomRange()

const initialLoading = ref(true)
const refreshing = ref(false)
const loadingMore = ref(false)
const error = ref('')
const sentry = ref<SentryPage | null>(null)
const rangeMode = ref<RangeValue>(DEFAULT_RANGE)
const customStart = ref(customRange.start)
const customEnd = ref(customRange.end)
let vehicleID: number | null = null
let requestVersion = 0

const sentryDays = computed(() => {
  if (rangeMode.value === 'today') {
    return 1
  }
  if (rangeMode.value === '7') {
    return 7
  }
  if (rangeMode.value === '30') {
    return 30
  }
  return 0
})

const rangeLabel = computed(() => {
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

const averagePerActiveDay = computed(() => {
  const summary = sentry.value?.summary
  if (!summary || summary.active_days === 0) {
    return '0'
  }
  return formatNumber(summary.triggers / summary.active_days, 1)
})

const lastDayLabel = computed(() => {
  const value = sentry.value?.summary.last_trigger_at
  if (!value) {
    return t('sentry.noRecent')
  }
  const target = new Date(value)
  if (Number.isNaN(target.getTime())) {
    return t('sentry.noRecent')
  }
  const today = new Date()
  const targetDay = new Date(
    target.getFullYear(),
    target.getMonth(),
    target.getDate(),
  )
  const todayDay = new Date(
    today.getFullYear(),
    today.getMonth(),
    today.getDate(),
  )
  const diff = Math.round(
    (todayDay.getTime() - targetDay.getTime()) / (24 * 60 * 60 * 1000),
  )
  if (diff === 0) {
    return t('sentry.today')
  }
  if (diff === 1) {
    return t('sentry.yesterday')
  }
  if (diff > 1 && diff < 7) {
    return t('sentry.daysAgo', { count: diff })
  }
  return `${target.getMonth() + 1}.${String(target.getDate()).padStart(2, '0')}`
})

const lastTimeLabel = computed(() => {
  const value = sentry.value?.summary.last_trigger_at
  return value ? formatDateTime(value) : t('sentry.noRecord')
})

const events = computed(() => sentry.value?.events ?? [])
const hasMore = computed(() => sentry.value?.has_more ?? false)
const trend = computed(() => sentry.value?.trend ?? [])
const stats = computed(() => {
  const summary = sentry.value?.summary
  return [
    {
      key: 'triggers',
      label: t('sentry.triggers'),
      value: String(summary?.triggers ?? 0),
      unit: unitLabel('unit.times', summary?.triggers ?? 0),
      foot: t('sentry.sessionsFoot', { count: summary?.sessions ?? 0 }),
    },
    {
      key: 'active-days',
      label: t('sentry.activeDays'),
      value: String(summary?.active_days ?? 0),
      unit: unitLabel('unit.days', summary?.active_days ?? 0),
      foot: t('sentry.dailyAvg', { value: averagePerActiveDay.value }),
    },
    {
      key: 'locations',
      label: t('sentry.locations'),
      value: String(summary?.locations ?? 0),
      unit: unitLabel('unit.places', summary?.locations ?? 0),
      foot: t('sentry.dedupe'),
    },
    {
      key: 'last-trigger',
      label: t('sentry.latestTrigger'),
      value: lastDayLabel.value,
      foot: lastTimeLabel.value,
    },
  ]
})
const trendMax = computed(() =>
  Math.max(1, ...trend.value.map((day) => day.count)),
)
const trendStartLabel = computed(() =>
  trend.value.length ? formatTrendDate(trend.value[0].date) : '--',
)
const trendEndLabel = computed(() =>
  trend.value.length
    ? formatTrendDate(trend.value[trend.value.length - 1].date)
    : '--',
)

function cacheKey(
  id: number,
  days: number,
  start: string,
  end: string,
): string {
  return `xtesla:cache:sentry:v2:${id}:${days}:${start}:${end}:${PAGE_SIZE}`
}

function formatTrendDate(value: string): string {
  const [, month, day] = value.split('-')
  return `${Number(month)}.${day}`
}

function trendBarHeight(count: number): string {
  if (count <= 0) {
    return '3px'
  }
  return `${Math.max(8, Math.round((count / trendMax.value) * 100))}%`
}

function eventMonthDay(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '--'
  }
  return `${date.getMonth() + 1}.${String(date.getDate()).padStart(2, '0')}`
}

function eventWeekday(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  return formatWeekday(value)
}

function eventTimeLabel(event: SentryEvent): string {
  if (event.trigger_count <= 1) {
    return `${formatTime(event.start_at)} · ${t('sentry.singleTrigger')}`
  }
  return `${formatTime(event.start_at)} – ${formatTime(event.end_at)} · ${formatDuration(
    event.duration_min,
  )}`
}

function wait(ms: number): Promise<void> {
  return new Promise((resolve) => window.setTimeout(resolve, ms))
}

async function loadSentry(reset: boolean, initial = false) {
  if (!vehicleID) {
    return
  }
  const version = ++requestVersion
  if (initial) {
    initialLoading.value = true
  } else if (reset) {
    refreshing.value = true
  } else {
    loadingMore.value = true
  }
  error.value = ''

  try {
    const offset = reset ? 0 : (sentry.value?.events.length ?? 0)
    const range =
      rangeMode.value === 'custom'
        ? normalizeDateRange(customStart.value, customEnd.value)
        : null
    const key = cacheKey(
      vehicleID,
      sentryDays.value,
      range?.start ?? '',
      range?.end ?? '',
    )
    if (reset) {
      const cached = readCacheStale<SentryPage>(key, SENTRY_PAGE_STALE_TTL)
      if (cached) {
        sentry.value = cached
        initialLoading.value = false
      }
    }
    const result = await api.sentry(
      vehicleID,
      sentryDays.value,
      PAGE_SIZE,
      offset,
      range?.start,
      range?.end,
    )
    if (version !== requestVersion) {
      return
    }
    if (reset || !sentry.value) {
      if (!result.refreshing || !sentry.value) {
        sentry.value = result
      }
      if (reset && !result.refreshing) {
        writeCache(key, result, SENTRY_PAGE_CACHE_TTL)
      }
    } else {
      sentry.value.events.push(...result.events)
      sentry.value.has_more = result.has_more
      sentry.value.total = result.total
    }
    if ((initial || reset) && result.refreshing) {
      let current = result
      for (
        let attempt = 0;
        current.refreshing && attempt < MAX_SENTRY_REFRESH_POLLS;
        attempt++
      ) {
        await wait(600)
        if (version !== requestVersion) {
          return
        }
        try {
          current = await api.sentry(
            vehicleID,
            sentryDays.value,
            PAGE_SIZE,
            offset,
            range?.start,
            range?.end,
          )
        } catch {
          break
        }
        if (current.events.length > 0 || !current.refreshing || !sentry.value) {
          sentry.value = current
          writeCache(key, current, SENTRY_PAGE_CACHE_TTL)
        }
        if (!current.refreshing) {
          break
        }
      }
    }
  } catch (loadError) {
    if (version === requestVersion) {
      error.value =
        loadError instanceof Error ? loadError.message : t('error.loadFailed')
    }
  } finally {
    if (version === requestVersion && (initial || reset)) {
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
    await loadSentry(true, true)
  } catch (loadError) {
    error.value =
      loadError instanceof Error ? loadError.message : t('error.loadFailed')
  } finally {
    initialLoading.value = false
  }
}

function setRange(value: string) {
  if (!RANGE_OPTIONS.some((range) => range.value === value)) {
    return
  }
  const next = value as RangeValue
  if (rangeMode.value === next) {
    return
  }
  rangeMode.value = next
  void loadSentry(true)
}

function applyCustomRange() {
  const range = normalizeDateRange(customStart.value, customEnd.value)
  customStart.value = range.start
  customEnd.value = range.end
  void loadSentry(true)
}

function loadMore() {
  if (loadingMore.value || refreshing.value || !hasMore.value) {
    return
  }
  void loadSentry(false)
}

usePageLoading(
  initialLoading,
)

onMounted(() => {
  void initialLoad()
})
</script>

<template>
  <section class="view sentry-view">
    <div class="view-head">
      <div class="sentry-head-actions">
        <RouterLink to="/" class="sentry-back-link">
          {{ t('sentry.back') }}
        </RouterLink>
        <span v-if="sentry?.available" class="count-badge">
          {{ t('sentry.badge', { range: rangeLabel, count: sentry.summary.triggers }) }}
        </span>
      </div>
    </div>

    <div class="range-toolbar">
      <RangeTabs
        :model-value="rangeMode"
        :options="RANGE_OPTIONS"
        :aria-label="t('range.ariaSentry')"
        @update:model-value="setRange"
      />
    </div>

    <RangeCustom
      v-if="rangeMode === 'custom'"
      v-model:start="customStart"
      v-model:end="customEnd"
      @apply="applyCustomRange"
    />

    <template v-if="initialLoading">
      <RangeStatsSkeleton tone="sentry" />

      <article class="card sentry-trend-card">
        <div class="section-head">
          <h2>{{ t('sentry.trend') }}</h2>
          <span class="skeleton skeleton-line sentry-skeleton-meta"></span>
        </div>
        <div class="sentry-trend-bars" aria-hidden="true">
          <span
            v-for="index in 30"
            :key="index"
            class="sentry-skeleton-bar skeleton"
            :style="{ height: `${18 + ((index * 7) % 38)}px` }"
          ></span>
        </div>
        <div class="sentry-trend-axis">
          <span class="skeleton skeleton-line sentry-skeleton-axis"></span>
          <span class="skeleton skeleton-line sentry-skeleton-axis"></span>
        </div>
      </article>

      <article class="card sentry-list-card sentry-list-skeleton">
        <div class="section-head">
          <h2>{{ t('sentry.records') }}</h2>
          <span class="skeleton skeleton-line sentry-skeleton-meta"></span>
        </div>
        <ListSkeleton kind="sentry" :count="5" compact />
      </article>
    </template>

    <div v-else-if="error && !sentry" class="state-card error-state">
      <p>{{ error }}</p>
      <button class="button" type="button" @click="initialLoad">
        {{ t('common.retry') }}
      </button>
    </div>

    <template v-else-if="sentry">
      <p v-if="error" class="inline-error">{{ error }}</p>

      <template v-if="sentry.available">
        <RangeStats
          :stats="stats"
          tone="sentry"
          :class="{ refreshing, 'async-reveal': !refreshing }"
        />

        <article class="card sentry-trend-card">
          <div class="section-head">
            <h2>{{ t('sentry.trend') }}</h2>
            <span>{{ t('sentry.daysCount', { count: trend.length }) }}</span>
          </div>
          <div class="sentry-trend-bars">
            <div
              v-for="day in trend"
              :key="day.date"
              class="sentry-trend-column"
              :title="`${day.date} · ${day.count} ${unitLabel('unit.times', day.count)}`"
            >
              <i
                class="sentry-trend-bar"
                :class="{ empty: day.count === 0 }"
                :style="{ height: trendBarHeight(day.count) }"
              ></i>
            </div>
          </div>
          <div class="sentry-trend-axis">
            <span>{{ trendStartLabel }}</span>
            <span>{{ trendEndLabel }}</span>
          </div>
        </article>

        <article class="card sentry-list-card async-reveal">
          <div class="section-head">
            <h2>{{ t('sentry.records') }}</h2>
            <span>{{ t('sentry.periodsCount', { count: sentry.total }) }}</span>
          </div>

          <div v-if="events.length" class="sentry-event-list">
            <article
              v-for="event in events"
              :key="event.id"
              class="sentry-event"
            >
              <div class="sentry-event-date">
                <strong>{{ eventMonthDay(event.start_at) }}</strong>
                <small>{{ eventWeekday(event.start_at) }}</small>
              </div>
              <div class="sentry-event-body">
                <strong :title="event.address">{{ event.address }}</strong>
                <span>{{ eventTimeLabel(event) }}</span>
              </div>
              <span
                class="sentry-event-count"
                :class="{ multiple: event.trigger_count > 1 }"
              >
                {{ event.trigger_count }} {{ unitLabel('unit.times', event.trigger_count) }}
              </span>
            </article>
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
          <p v-else class="empty-text">{{ t('sentry.noEvents') }}</p>
        </article>
      </template>

      <div v-else class="state-card sentry-unavailable">
        <span class="sentry-empty-icon">
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M12 3 20 6v5c0 5-3.4 8.4-8 10-4.6-1.6-8-5-8-10V6l8-3Z" />
            <path d="M9 9l6 6m0-6-6 6" />
          </svg>
        </span>
        <p>{{ sentry.reason || t('sentry.unavailable') }}</p>
        <small>{{ t('sentry.mountNote') }}</small>
      </div>
    </template>
  </section>
</template>
