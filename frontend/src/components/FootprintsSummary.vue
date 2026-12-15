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
  return `${formatMonth(summary.first_drive_at)}–${formatMonth(summary.last_drive_at)}`
})

function formatMonth(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '--'
  }
  return `${String(date.getFullYear()).slice(2)}.${String(date.getMonth() + 1).padStart(2, '0')}`
}
</script>

<template>
  <section class="stats-footprints">
    <article class="card stats-footprints-card">
      <div class="section-head stats-footprints-head">
        <div class="stats-footprints-head-main">
          <h2>{{ t('footprints.title') }}</h2>
        </div>
        <RouterLink to="/footprints" class="stats-footprints-link">
          {{ t('footprints.viewAll') }}
          <span aria-hidden="true">›</span>
        </RouterLink>
      </div>

      <template v-if="(loading ?? false) && !footprints">
        <div class="stats-footprints-metrics" aria-hidden="true">
          <div
            v-for="index in 4"
            :key="index"
            class="footprint-metric"
          >
            <span class="skeleton skeleton-line stats-footprints-skeleton-label footprint-metric-label"></span>
            <span class="skeleton skeleton-line stats-footprints-skeleton-value footprint-metric-value"></span>
            <span class="skeleton skeleton-line stats-footprints-skeleton-foot footprint-metric-foot"></span>
          </div>
        </div>
        <div class="stats-footprints-map-block" aria-hidden="true">
          <span class="skeleton skeleton-line stats-footprints-skeleton-map-title"></span>
          <span class="skeleton stats-footprints-map-skeleton"></span>
        </div>
      </template>

      <template v-else-if="footprints">
        <div class="stats-footprints-metrics async-reveal">
          <div class="footprint-metric">
            <span class="footprint-metric-label">{{ t('footprints.totalDistanceShort') }}</span>
            <strong class="footprint-metric-value">
              {{ formatNumber(footprints.summary.distance_km, 0) }}
              <small>km</small>
            </strong>
            <small class="footprint-metric-foot">{{ rangeLabel }}</small>
          </div>
          <div class="footprint-metric">
            <span class="footprint-metric-label">{{ t('footprints.tripHistoryShort') }}</span>
            <strong class="footprint-metric-value">{{ footprints.summary.total_drives }}</strong>
            <small class="footprint-metric-foot">
              {{
                t('footprints.avgPerTrip', {
                  distance: formatKm(averageTripKm, 0),
                })
              }}
            </small>
          </div>
          <div class="footprint-metric">
            <span class="footprint-metric-label">{{ t('footprints.provinces') }}</span>
            <strong class="footprint-metric-value">{{ footprints.summary.province_count }}</strong>
            <small class="footprint-metric-foot">{{ t('footprints.basedOnTrips') }}</small>
          </div>
          <div class="footprint-metric">
            <span class="footprint-metric-label">{{ t('footprints.cities') }}</span>
            <strong class="footprint-metric-value">{{ footprints.summary.city_count }}</strong>
            <small class="footprint-metric-foot">{{ t('footprints.unique') }}</small>
          </div>
        </div>

        <div class="stats-footprints-map-block async-reveal">
          <div class="stats-footprints-map-meta">
            <span>{{ t('footprints.visitedCities') }}</span>
            <small>
              {{ t('footprints.cityCount', { count: places.length }) }}
            </small>
          </div>
          <div v-if="hasMap && mapCenter" class="stats-footprints-map">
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
          <p v-else class="stats-footprints-empty">{{ t('footprints.noCities') }}</p>
        </div>
      </template>

      <p v-else class="stats-footprints-empty">{{ t('footprints.noData') }}</p>
    </article>
  </section>
</template>

<style scoped>
.stats-footprints {
  --footprint-accent: #4f7d5f;
  --footprint-accent-rgb: 79, 125, 95;
  --footprint-soft: #eef5f0;
  display: block;
}

.stats-footprints-card {
  display: grid;
  grid-template-columns: minmax(0, 1.618fr) minmax(0, 1fr);
  gap: 8px 10px;
  overflow: hidden;
  padding: 11px 12px 12px;
}

.stats-footprints-head {
  grid-column: 1 / -1;
  align-items: center;
  gap: 8px;
  flex: none;
  margin-bottom: 0;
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
  position: relative;
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 2px;
  color: var(--footprint-accent);
  font-size: 9px;
  font-weight: 700;
}

.stats-footprints-link::after {
  position: absolute;
  inset: -8px -5px;
  content: "";
}

.stats-footprints-link span {
  font-size: 13px;
  line-height: 1;
}

.stats-footprints-metrics {
  display: grid;
  min-width: 0;
  grid-column: 2;
  grid-row: 2;
  grid-template-columns: minmax(0, 1fr);
  grid-template-rows: repeat(4, minmax(0, 1fr));
  border-left: 1px solid var(--line);
  padding-left: 10px;
}

.footprint-metric {
  display: grid;
  min-width: 0;
  grid-template-areas:
    "label value"
    "label foot";
  grid-template-columns: auto minmax(0, 1fr);
  align-content: center;
  align-items: center;
  gap: 1px 8px;
  padding: 3px 0;
  border-top: 1px solid var(--line);
}

.footprint-metric:first-child {
  border-top: 0;
}

.footprint-metric-label,
.footprint-metric-foot,
.footprint-metric-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.footprint-metric-label {
  grid-area: label;
  color: var(--muted);
  font-size: 9.5px;
  font-weight: 600;
  line-height: 1.2;
}

.footprint-metric-value {
  grid-area: value;
  justify-self: start;
  color: var(--text);
  font-size: 17px;
  font-variant-numeric: tabular-nums;
  font-weight: 800;
  line-height: 1.1;
  letter-spacing: -0.035em;
}

.footprint-metric:first-child .footprint-metric-value {
  color: var(--footprint-accent);
}

.footprint-metric-value small {
  margin-left: 1px;
  color: var(--muted);
  font-size: 8px;
  font-weight: 700;
  letter-spacing: 0;
}

.footprint-metric-foot {
  grid-area: foot;
  justify-self: start;
  color: var(--muted-2);
  font-size: 8px;
  font-weight: 500;
  line-height: 1.2;
}

.stats-footprints-map-block {
  display: flex;
  min-width: 0;
  grid-column: 1;
  grid-row: 2;
  flex-direction: column;
}

.stats-footprints-map-meta {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 5px;
}

.stats-footprints-map-meta span {
  color: var(--text);
  font-size: 10px;
  font-weight: 700;
}

.stats-footprints-map-meta small {
  color: var(--muted-2);
  font-size: 8px;
}

.stats-footprints-map {
  height: 132px;
  overflow: hidden;
  border-radius: 12px;
}

.stats-footprints-map-skeleton {
  display: block;
  width: 100%;
  height: 132px;
  border-radius: 12px;
}

.stats-footprints-empty {
  display: flex;
  min-height: 132px;
  align-items: center;
  justify-content: center;
  margin: 0;
  border-radius: 12px;
  color: var(--muted);
  background: var(--stats-soft);
  font-size: 11px;
}

.stats-footprints-skeleton-label {
  width: 56%;
  height: 7px;
}

.stats-footprints-skeleton-value {
  width: 72%;
  height: 14px;
}

.stats-footprints-skeleton-foot {
  width: 84%;
  height: 6px;
}

.stats-footprints-skeleton-map-title {
  width: 66px;
  height: 8px;
  margin-bottom: 5px;
}

@media (min-width: 360px) and (max-width: 389px) {
  .stats-footprints-metrics {
    padding-left: 8px;
  }

  .footprint-metric {
    column-gap: 6px;
  }

  .footprint-metric-label {
    font-size: 9px;
  }

  .footprint-metric-value {
    font-size: 16.5px;
  }

  .footprint-metric-value small {
    font-size: 7.5px;
  }
}

@media (max-width: 359px) {
  .stats-footprints-card {
    grid-template-columns: minmax(0, 1fr);
  }

  .stats-footprints-map-block {
    grid-column: 1;
    grid-row: 2;
  }

  .stats-footprints-map,
  .stats-footprints-map-skeleton {
    height: 122px;
  }

  .stats-footprints-metrics {
    grid-column: 1;
    grid-row: 3;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    grid-template-rows: none;
    border-left: 0;
    padding-top: 7px;
    padding-left: 0;
    border-top: 1px solid var(--line);
  }

  .footprint-metric {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    justify-content: center;
    gap: 2px;
    padding: 0 6px;
    border-top: 0;
  }

  .footprint-metric:nth-child(odd) {
    padding-left: 6px;
    border-left: 1px solid var(--line);
  }

  .footprint-metric:first-child {
    padding-left: 0;
    border-left: 0;
  }

  .footprint-metric:nth-child(even) {
    padding-right: 6px;
  }

  .footprint-metric:last-child {
    padding-right: 0;
  }

  .footprint-metric:nth-child(n + 3) {
    border-top: 0;
  }

  .footprint-metric-label,
  .footprint-metric-value,
  .footprint-metric-foot {
    grid-area: auto;
    justify-self: auto;
  }
}

@media (min-width: 640px) {
  .stats-footprints-card {
    padding: 16px;
  }

  .stats-footprints-map {
    height: 190px;
  }

  .stats-footprints-map-skeleton {
    height: 190px;
  }

  .stats-footprints-metrics {
    padding-left: 12px;
  }

  .footprint-metric {
    grid-template-areas: "label value foot";
    grid-template-columns: auto auto minmax(0, 1fr);
    align-content: center;
    align-items: baseline;
    gap: 0 10px;
    padding: 4px 0;
  }

  .footprint-metric-label {
    font-size: 10.5px;
  }

  .footprint-metric-value {
    font-size: 20px;
  }

  .footprint-metric-value small {
    font-size: 9px;
  }

  .footprint-metric-foot {
    align-self: center;
    justify-self: end;
    font-size: 9px;
  }
}
</style>
