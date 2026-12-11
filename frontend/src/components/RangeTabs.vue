<script setup lang="ts">
import { t } from '../i18n'
import type { MessageKey } from '../i18n'

export interface RangeOption {
  value: string
  labelKey: MessageKey
}

defineProps<{
  modelValue: string
  options: RangeOption[]
  ariaLabel?: string
}>()

const emit = defineEmits<{
  'update:modelValue': [value: string]
}>()
</script>

<template>
  <div class="range-tabs" role="tablist" :aria-label="ariaLabel">
    <button
      v-for="option in options"
      :key="option.value"
      type="button"
      role="tab"
      :class="{ active: modelValue === option.value }"
      :aria-selected="modelValue === option.value"
      @click="emit('update:modelValue', option.value)"
    >
      {{ t(option.labelKey) }}
    </button>
  </div>
</template>
