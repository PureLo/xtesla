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
import type { ChargePoint } from '../types'
import { locale, localeTag, t } from '../i18n'
import { theme } from '../theme'

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

const POWER_COLOR = '#be8a32'
const BATTERY_COLOR = '#2563eb'

const props = defineProps<{
  points: ChargePoint[]
}>()

const chartElement = ref<HTMLDivElement | null>(null)
let chart: ReturnType<typeof echarts.init> | null = null

function resize() {
  chart?.resize()
}

function timeLabel(value: string, includeDate: boolean): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) {
    return '--'
  }
  const time = date.toLocaleTimeString(localeTag(), {
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  })
  if (!includeDate) {
    return time
  }
  return `${date.getMonth() + 1}/${date.getDate()} ${time}`
}

function render() {
  if (!chartElement.value) {
    return
  }
  if (!chart) {
    chart = echarts.init(chartElement.value)
  }

  const first = props.points[0]
  const last = props.points[props.points.length - 1]
  const spanMinutes =
    first && last
      ? Math.abs(new Date(last.at).getTime() - new Date(first.at).getTime()) /
        60_000
      : 0
  const labels = props.points.map((point) =>
    timeLabel(point.at, spanMinutes > 12 * 60),
  )
  const axisColor = theme.value === 'dark' ? '#93a0b2' : '#8a94a3'
  const axisLine = theme.value === 'dark' ? '#344050' : '#dfe5ec'
  const splitLine = theme.value === 'dark' ? '#263140' : '#edf1f5'
  const legendColor = theme.value === 'dark' ? '#a7b3c4' : '#6b7280'

  chart.setOption({
    animationDuration: 300,
    tooltip: { trigger: 'axis' },
    legend: {
      top: 0,
      right: 0,
      itemWidth: 10,
      itemHeight: 10,
      textStyle: { color: legendColor, fontSize: 11 },
    },
    grid: { left: 38, right: 38, top: 34, bottom: 24 },
    xAxis: {
      type: 'category',
      data: labels,
      boundaryGap: false,
      axisLine: { lineStyle: { color: axisLine } },
      axisLabel: { hideOverlap: true, color: axisColor, fontSize: 10 },
      axisTick: { show: false },
    },
    yAxis: [
      {
        type: 'value',
        name: 'kW',
        min: 0,
        nameTextStyle: { color: axisColor, fontSize: 10 },
        splitLine: { lineStyle: { color: splitLine } },
        axisLabel: { color: axisColor, fontSize: 10 },
      },
      {
        type: 'value',
        name: '%',
        min: 0,
        max: 100,
        nameTextStyle: { color: axisColor, fontSize: 10 },
        splitLine: { show: false },
        axisLabel: { color: axisColor, fontSize: 10 },
      },
    ],
    series: [
      {
        name: t('chart.chargingPower'),
        type: 'line',
        color: POWER_COLOR,
        data: props.points.map((point) => point.power_kw),
        showSymbol: false,
        smooth: true,
        connectNulls: true,
        itemStyle: { color: POWER_COLOR },
        lineStyle: { width: 2, color: POWER_COLOR },
        areaStyle: { color: 'rgba(190, 138, 50, 0.12)' },
      },
      {
        name: t('chart.battery'),
        type: 'line',
        yAxisIndex: 1,
        color: BATTERY_COLOR,
        data: props.points.map((point) => point.battery_level),
        showSymbol: false,
        smooth: true,
        connectNulls: true,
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
watch([() => props.points, theme, locale], render, { deep: true })
onUnmounted(() => {
  window.removeEventListener('resize', resize)
  chart?.dispose()
  chart = null
})
</script>

<template>
  <div ref="chartElement" class="charge-chart"></div>
</template>

<style scoped>
.charge-chart {
  width: 100%;
  height: 220px;
}
</style>
