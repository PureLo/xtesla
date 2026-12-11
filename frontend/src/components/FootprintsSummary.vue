<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { RouterLink } from 'vue-router'
import { t } from '../i18n'
import type { Footprints } from '../types'
import { formatKm, formatNumber } from '../utils'
const LocationMap = defineAsyncComponent(() => import('./LocationMap.vue'))

const props = defineProps<{
  footprints: Footprints | null
  loading?: boolean
}>()

const places = computed(
  () =>
    props.footprints?.provinces.flatMap((province) =>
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
  return first ? { lat: first.lat, lng: first.lng } : null
})

const hasMap = computed(
  () => places.value.length > 0 && mapCenter.value != null,
)

const averageTripKm = computed(() => {
  const summary = props.footprints?.summary
  if (!summary || summary.total_drives === 0) {
    return null
  }
  return summary.distance_km / summary.total_drives
})

const rangeLabel = computed(() => {
  const summary = props.footprints?.summary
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
</script>

<template>
  <section class="stats-footprints">
    <div class="section-head stats-footprints-head">
      <div class="stats-footprints-head-main">
        <h2>{{ t('footprints.title') }}</h2>
      </div>
      <RouterLink to="/footprints" class="stats-footprints-link">
        {{ t('footprints.viewAll') }}
      </RouterLink>
    </div>

    <template v-if="(loading ?? false) && !footprints">
      <div class="footprint-summary footprint-summary-skeleton" aria-hidden="true">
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

      <article class="card footprint-map-card stats-footprints-map-card">
        <div class="section-head">
          <h2>{{ t('footprints.visitedCities') }}</h2>
          <span class="skeleton skeleton-line stats-footprints-meta-skeleton"></span>
        </div>
        <span class="skeleton stats-footprints-map-skeleton"></span>
      </article>
    </template>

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

      <article class="card footprint-map-card stats-footprints-map-card async-reveal">
        <div class="section-head">
          <h2>{{ t('footprints.visitedCities') }}</h2>
          <span>{{ t('footprints.cityCount', { count: places.length }) }}</span>
        </div>
        <div v-if="hasMap && mapCenter" class="footprint-map-body stats-footprints-map">
          <Suspense>
            <LocationMap
              :lat="mapCenter.lat"
              :lng="mapCenter.lng"
              :places="places"
              :place-padding="24"
              height="100%"
            />
            <template #fallback>
              <span class="skeleton stats-footprints-map-skeleton"></span>
            </template>
          </Suspense>
        </div>
        <p v-else class="empty-text">{{ t('footprints.noCities') }}</p>
      </article>
    </template>

    <p v-else class="stats-footprints-empty">{{ t('footprints.noData') }}</p>
  </section>
</template>

<style scoped>
.stats-footprints {
  --footprint-accent: #4f7d5f;
  --footprint-accent-rgb: 79, 125, 95;
  --footprint-soft: #eef5f0;
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.stats-footprints-head {
  align-items: baseline;
  gap: 8px;
  flex: none;
}

.stats-footprints-head-main {
  display: flex;
  min-width: 0;
  flex: 1;
  align-items: baseline;
  gap: 10px;
}

.stats-footprints-head-main h2 {
  flex: none;
}

.stats-footprints-link {
  flex: none;
  color: var(--footprint-accent);
  font-size: 10px;
  font-weight: 700;
}

.stats-footprints-meta-skeleton {
  width: 50px;
  height: 8px;
}

.stats-footprints-map-card {
  display: block;
  flex: none;
  padding: 10px;
}

.stats-footprints-map-card .section-head {
  flex: none;
  margin-bottom: 7px;
}

.stats-footprints-map-card .section-head h2 {
  font-size: 14px;
}

.stats-footprints-map-card .section-head > span {
  font-size: 9px;
}

.stats-footprints-map {
  height: 170px;
  flex: none;
}

.stats-footprints-map-skeleton {
  width: 100%;
  height: 170px;
  border-radius: 14px;
}

.stats-footprints-empty {
  margin: 0;
  color: var(--muted);
  font-size: 11px;
}

@media (min-width: 640px) {
  .stats-footprints-map {
    height: 210px;
  }

  .stats-footprints-map-skeleton {
    height: 210px;
  }
}
</style>
