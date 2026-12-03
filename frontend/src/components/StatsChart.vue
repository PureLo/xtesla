<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { BarChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { MonthStat } from '../types'

echarts.use([BarChart, GridComponent, TooltipComponent, CanvasRenderer])

const props = defineProps<{
  months: MonthStat[]
}>()

const chartElement = ref<HTMLDivElement | null>(null)
let chart: ReturnType<typeof echarts.init> | null = null

function resize() {
  chart?.resize()
}

function render() {
  if (!chartElement.value) {
    return
  }
  if (!chart) {
    chart = echarts.init(chartElement.value)
  }

  chart.setOption({
    animationDuration: 350,
    tooltip: {
      trigger: 'axis',
      valueFormatter: (value: unknown) => `${Number(value).toFixed(1)} km`,
    },
    grid: { left: 40, right: 10, top: 20, bottom: 30 },
    xAxis: {
      type: 'category',
      data: props.months.map((month) => month.month.slice(5)),
      axisTick: { show: false },
      axisLine: { lineStyle: { color: '#dfe5ec' } },
      axisLabel: { color: '#8a94a3', fontSize: 11 },
    },
    yAxis: {
      type: 'value',
      name: 'km',
      nameTextStyle: { color: '#8a94a3', fontSize: 10 },
      axisLabel: { color: '#8a94a3', fontSize: 10 },
      splitLine: { lineStyle: { color: '#edf1f5' } },
    },
    series: [
      {
        type: 'bar',
        data: props.months.map((month) => Number(month.distance_km.toFixed(1))),
        barMaxWidth: 28,
        itemStyle: {
          color: '#168a4b',
          borderRadius: [8, 8, 0, 0],
        },
      },
    ],
  })
}

onMounted(() => {
  render()
  window.addEventListener('resize', resize)
})
watch(() => props.months, render, { deep: true })
onUnmounted(() => {
  window.removeEventListener('resize', resize)
  chart?.dispose()
  chart = null
})
</script>

<template>
  <div ref="chartElement" class="stats-chart"></div>
</template>

<style scoped>
.stats-chart {
  width: 100%;
  height: 220px;
}
</style>
