<script setup lang="ts">
withDefaults(
  defineProps<{
    tone: 'drive' | 'charge' | 'sentry'
    count?: number
  }>(),
  {
    count: 4,
  },
)
</script>

<template>
  <div class="range-stats" :class="`tone-${tone}`" aria-hidden="true">
    <article
      v-for="index in count"
      :key="index"
      class="range-stat card skeleton-kpi"
    >
      <span class="skeleton skeleton-line skeleton-kpi-label"></span>
      <span class="skeleton skeleton-line skeleton-kpi-value"></span>
      <span class="skeleton skeleton-line skeleton-kpi-foot"></span>
    </article>
  </div>
</template>
