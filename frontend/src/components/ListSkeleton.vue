<script setup lang="ts">
withDefaults(
  defineProps<{
    kind?: 'drive' | 'charge' | 'sentry'
    count?: number
    compact?: boolean
  }>(),
  {
    kind: 'drive',
    count: 3,
    compact: false,
  },
)
</script>

<template>
  <div
    class="skeleton-list"
    :class="{ compact }"
    :data-kind="kind"
    aria-hidden="true"
  >
    <article
      v-for="index in count"
      :key="index"
      class="card skeleton-record"
    >
      <div class="skeleton-record-head">
        <span class="skeleton skeleton-line skeleton-record-meta"></span>
        <span class="skeleton skeleton-dot"></span>
      </div>
      <div class="skeleton-record-route">
        <span class="skeleton skeleton-pin"></span>
        <span class="skeleton skeleton-line skeleton-record-place"></span>
      </div>
      <div class="skeleton-record-route">
        <span class="skeleton skeleton-pin"></span>
        <span class="skeleton skeleton-line skeleton-record-place short"></span>
      </div>
      <div class="skeleton-record-metrics">
        <span v-for="metric in 3" :key="metric">
          <i class="skeleton skeleton-line skeleton-record-label"></i>
          <i class="skeleton skeleton-line skeleton-record-value"></i>
        </span>
      </div>
    </article>
  </div>
</template>
