<script setup lang="ts">
export interface RangeStat {
  key: string
  label: string
  value: string
  unit?: string
  foot?: string
}

defineProps<{
  stats: RangeStat[]
  tone: 'drive' | 'charge' | 'sentry'
}>()
</script>

<template>
  <div class="range-stats" :class="`tone-${tone}`">
    <article
      v-for="stat in stats"
      :key="stat.key"
      :data-key="stat.key"
      class="range-stat card"
    >
      <span>{{ stat.label }}</span>
      <strong>
        {{ stat.value }}<small v-if="stat.unit"> {{ stat.unit }}</small>
      </strong>
      <small v-if="stat.foot" class="range-stat-foot">{{ stat.foot }}</small>
    </article>
  </div>
</template>
