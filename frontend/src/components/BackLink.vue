<script setup lang="ts">
import { RouterLink } from 'vue-router'

defineProps<{
  to: string
  label: string
}>()
</script>

<template>
  <RouterLink :to="to" class="page-back-link">
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path d="m15 18-6-6 6-6" />
    </svg>
    <span>{{ label }}</span>
  </RouterLink>
</template>

<style scoped>
.page-back-link {
  display: inline-flex;
  width: fit-content;
  min-height: 32px;
  flex: none;
  align-items: center;
  gap: 4px;
  padding: 0 11px 0 7px;
  border: 1px solid var(--line);
  border-radius: 10px;
  color: var(--cool-strong);
  background: var(--card);
  box-shadow: 0 2px 8px rgba(18, 24, 38, 0.05);
  font-size: 12px;
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
  transition:
    background-color 0.16s ease,
    border-color 0.16s ease,
    transform 0.12s ease;
  -webkit-tap-highlight-color: transparent;
}

.page-back-link svg {
  width: 14px;
  height: 14px;
  flex: none;
  fill: none;
  stroke: currentColor;
  stroke-linecap: round;
  stroke-linejoin: round;
  stroke-width: 2.2;
}

.page-back-link:active {
  background: var(--cool-soft);
  transform: scale(0.97);
}

@media (hover: hover) {
  .page-back-link:hover {
    border-color: rgba(var(--cool-rgb), 0.35);
    background: var(--cool-soft);
  }
}

@media (max-width: 639px) {
  .page-back-link {
    min-height: 30px;
    gap: 3px;
    padding: 0 9px 0 6px;
    border-radius: 9px;
    font-size: 11px;
  }

  .page-back-link svg {
    width: 13px;
    height: 13px;
  }
}

@media (prefers-reduced-motion: reduce) {
  .page-back-link {
    transition: none;
  }
}
</style>
