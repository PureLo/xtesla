<script setup lang="ts">
type ViewMode = 'list' | 'map'

defineProps<{
  modelValue: ViewMode
  ariaLabel: string
  listLabel: string
  mapLabel: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: ViewMode]
}>()
</script>

<template>
  <div class="view-mode-switch" role="tablist" :aria-label="ariaLabel">
    <button
      type="button"
      role="tab"
      :class="{ active: modelValue === 'list' }"
      :aria-selected="modelValue === 'list'"
      @click="emit('update:modelValue', 'list')"
    >
      {{ listLabel }}
    </button>
    <button
      type="button"
      role="tab"
      :class="{ active: modelValue === 'map' }"
      :aria-selected="modelValue === 'map'"
      @click="emit('update:modelValue', 'map')"
    >
      {{ mapLabel }}
    </button>
  </div>
</template>
