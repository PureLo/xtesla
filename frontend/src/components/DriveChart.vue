<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import {
  GridComponent,
  LegendComponent,
  TooltipComponent,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { DrivePoint } from '../types'

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

const SPEED_COLOR = '#d81f2a'
const BATTERY_COLOR = '#2563eb'

const props = defineProps<{
  points: DrivePoint[]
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

  const labels = props.points.map((point) =>
    new Date(point.at).toLocaleTimeString('zh-CN', {
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    }),
  )

  chart.setOption({
    animationDuration: 300,
    tooltip: { trigger: 'axis' },
    legend: {
      top: 0,
      right: 0,
      itemWidth: 10,
      itemHeight: 10,
      textStyle: { color: '#6b7280', fontSize: 11 },
    },
    grid: { left: 38, right: 38, top: 34, bottom: 24 },
    xAxis: {
      type: 'category',
      data: labels,
      boundaryGap: false,
      axisLine: { lineStyle: { color: '#dfe5ec' } },
      axisLabel: { hideOverlap: true, color: '#8a94a3', fontSize: 10 },
      axisTick: { show: false },
    },
    yAxis: [
      {
        type: 'value',
        name: 'km/h',
        nameTextStyle: { color: '#8a94a3', fontSize: 10 },
        splitLine: { lineStyle: { color: '#edf1f5' } },
        axisLabel: { color: '#8a94a3', fontSize: 10 },
      },
      {
        type: 'value',
        name: '%',
        min: 0,
        max: 100,
        nameTextStyle: { color: '#8a94a3', fontSize: 10 },
        splitLine: { show: false },
        axisLabel: { color: '#8a94a3', fontSize: 10 },
      },
    ],
    series: [
      {
        name: '速度',
        type: 'line',
        color: SPEED_COLOR,
        data: props.points.map((point) => point.speed_kmh),
        showSymbol: false,
        smooth: true,
        itemStyle: { color: SPEED_COLOR },
        lineStyle: { width: 2, color: SPEED_COLOR },
        areaStyle: { color: 'rgba(216, 31, 42, 0.08)' },
      },
      {
        name: '电量',
        type: 'line',
        yAxisIndex: 1,
        color: BATTERY_COLOR,
        data: props.points.map((point) => point.battery_level),
        showSymbol: false,
        smooth: true,
        itemStyle: { color: BATTERY_COLOR },
        lineStyle: { width: 2, color: BATTERY_COLOR },
      },
    ],
  })
}

onMounted(() => {
  render()
  window.addEventListener('resize', resize)
})
watch(() => props.points, render, { deep: true })
onUnmounted(() => {
  window.removeEventListener('resize', resize)
  chart?.dispose()
  chart = null
})
</script>

<template>
  <div ref="chartElement" class="drive-chart"></div>
</template>

<style scoped>
.drive-chart {
  width: 100%;
  height: 220px;
}
</style>
