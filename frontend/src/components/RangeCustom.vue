<script setup lang="ts">
import { computed } from 'vue'
import { t } from '../i18n'

const props = defineProps<{
  start: string
  end: string
}>()

const emit = defineEmits<{
  'update:start': [value: string]
  'update:end': [value: string]
  apply: []
}>()

const invalid = computed(
  () => !props.start || !props.end || props.start > props.end,
)

function updateStart(event: Event) {
  emit('update:start', (event.target as HTMLInputElement).value)
}

function updateEnd(event: Event) {
  emit('update:end', (event.target as HTMLInputElement).value)
}
</script>

<template>
  <div class="range-custom card">
    <label class="range-custom-field">
      <span>{{ t('common.start') }}</span>
      <input
        type="date"
        :value="start"
        :max="end || undefined"
        @change="updateStart"
      />
    </label>
    <span class="range-custom-separator">{{ t('common.to') }}</span>
    <label class="range-custom-field">
      <span>{{ t('common.end') }}</span>
      <input
        type="date"
        :value="end"
        :min="start || undefined"
        @change="updateEnd"
      />
    </label>
    <button
      class="button range-custom-apply"
      type="button"
      :disabled="invalid"
      @click="emit('apply')"
    >
      {{ t('common.apply') }}
    </button>
  </div>
</template>
