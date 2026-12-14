<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { BatteryRangePoint } from '../types'
import { locale, localeTag, t } from '../i18n'
import { theme } from '../theme'

echarts.use([LineChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

const RANGE_COLOR = '#2f7d68'
const BATTERY_COLOR = '#d08a3e'

const props = defineProps<{
  points: BatteryRangePoint[]
}>()

const chartElement = ref<HTMLDivElement | null>(null)
let chart: ReturnType<typeof echarts.init> | null = null

function resize() {
  chart?.resize()
}

function hideTooltip() {
  chart?.dispatchAction({ type: 'hideTip' })
}

function spanLabelFormat(spanMs: number): (value: number) => string {
  const spanHours = spanMs / 3_600_000
  return (value: number) => {
    const date = new Date(value)
    if (Number.isNaN(date.getTime())) {
      return ''
    }
    if (spanHours <= 24) {
      return date.toLocaleTimeString(localeTag(), {
        hour: '2-digit',
        minute: '2-digit',
        hour12: false,
      })
    }
    if (spanHours <= 24 * 7) {
      return `${date.getMonth() + 1}/${date.getDate()} ${date.toLocaleTimeString(
        localeTag(),
        { hour: '2-digit', hour12: false },
      )}${t('chart.hourShort')}`
    }
    if (spanHours <= 24 * 120) {
      return `${date.getMonth() + 1}/${date.getDate()}`
    }
    if (spanHours <= 24 * 730) {
      return `${String(date.getFullYear()).slice(-2)}/${date.getMonth() + 1}`
    }
    return String(date.getFullYear())
  }
}

function knownPoints(pick: (point: BatteryRangePoint) => number | null): [number, number][] {
  const data: [number, number][] = []
  for (const point of props.points) {
    const timestamp = new Date(point.at).getTime()
    const value = pick(point)
    if (Number.isNaN(timestamp) || value == null || !Number.isFinite(value)) {
      continue
    }
    data.push([timestamp, value])
  }
  return data
}

function alignedData(known: [number, number][], timeline: number[]): [number, number | null][] {
  const data: [number, number | null][] = []
  let index = 0
  for (const timestamp of timeline) {
    while (index < known.length && known[index][0] < timestamp) {
      index += 1
    }
    if (index < known.length && known[index][0] === timestamp) {
      data.push([timestamp, known[index][1]])
      continue
    }
    const previous = index > 0 ? known[index - 1] : null
    const next = index < known.length ? known[index] : null
    if (!previous || !next) {
      data.push([timestamp, null])
      continue
    }
    const ratio = (timestamp - previous[0]) / (next[0] - previous[0])
    data.push([timestamp, previous[1] + (next[1] - previous[1]) * ratio])
  }
  return data
}

function chartTimeline(): number[] {
  const timestamps = new Set<number>()
  for (const point of props.points) {
    if (point.battery_level == null && point.range_km == null) {
      continue
    }
    const timestamp = new Date(point.at).getTime()
    if (!Number.isNaN(timestamp)) {
      timestamps.add(timestamp)
    }
  }
  return [...timestamps].sort((a, b) => a - b)
}

function actualFullRange(
  battery: [number, number | null][],
  range: [number, number | null][],
): number | null {
  const estimate = (minLevel: number) => {
    const values: number[] = []
    for (let index = 0; index < battery.length; index += 1) {
      const level = battery[index][1]
      const km = range[index]?.[1]
      if (level == null || km == null || level < minLevel || level > 100 || km <= 0) {
        continue
      }
      values.push((km / level) * 100)
    }
    return values.length ? Math.ceil(Math.max(...values)) : null
  }
  return estimate(50) ?? estimate(20)
}

function formatRange(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) {
    return '--'
  }
  const digits = Math.abs(value) >= 100 ? 0 : 1
  return `${value.toFixed(digits)} km`
}

function formatBattery(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(value)) {
    return '--'
  }
  return `${value.toFixed(0)}%`
}

function tooltipFormatter(params: unknown): string {
  const values = Array.isArray(params) ? params : [params]
  const items = values
    .map((item) => item as { seriesName?: string; value?: [number, number | null] })
    .filter((item) => Array.isArray(item.value))
  if (!items.length) {
    return ''
  }
  const timestamp = items[0].value?.[0]
  if (timestamp == null) {
    return ''
  }
  const date = new Date(timestamp)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  const dateLabel = `${date.getFullYear()}/${date.getMonth() + 1}/${date.getDate()} ${date.toLocaleTimeString(
    localeTag(),
    { hour: '2-digit', minute: '2-digit', hour12: false },
  )}`
  const rows = items
    .map((item) => {
      const value = item.value?.[1]
      if (item.seriesName === t('chart.remainingBattery')) {
        return `<span style="color:${BATTERY_COLOR}">●</span> ${t('chart.remainingBattery')} <strong>${formatBattery(value)}</strong>`
      }
      if (item.seriesName === t('chart.remainingRange')) {
        return `<span style="color:${RANGE_COLOR}">●</span> ${t('chart.remainingRange')} <strong>${formatRange(value)}</strong>`
      }
      return ''
    })
    .filter(Boolean)
    .join('<br/>')
  const textColor = theme.value === 'dark' ? '#e6edf6' : '#121826'
  const mutedColor = theme.value === 'dark' ? '#93a0b2' : '#8a94a3'
  return `<div style="font-size:11px;line-height:1.7;color:${textColor}"><span style="color:${mutedColor}">${dateLabel}</span><br/>${rows}</div>`
}

function render() {
  if (!chartElement.value) {
    return
  }
  if (!chart) {
    chart = echarts.init(chartElement.value)
  }

  const times = props.points
    .map((point) => new Date(point.at).getTime())
    .filter((value) => !Number.isNaN(value))
  const first = times.length ? Math.min(...times) : Date.now()
  const last = times.length ? Math.max(...times) : Date.now()
  const formatAxisLabel = spanLabelFormat(Math.max(0, last - first))
  const timeline = chartTimeline()
  const rangeKnown = knownPoints((point) => point.range_km)
  const batteryKnown = knownPoints((point) => point.battery_level)
  const usableKnown = knownPoints(
    (point) => point.usable_battery_level ?? point.battery_level,
  )
  const batteryAligned = alignedData(batteryKnown, timeline)
  const usableAligned = alignedData(usableKnown, timeline)
  const rangeAligned = alignedData(rangeKnown, timeline)
  const fullRangeAxisMax = actualFullRange(usableAligned, rangeAligned)
  const axisColor = theme.value === 'dark' ? '#93a0b2' : '#8a94a3'
  const axisLine = theme.value === 'dark' ? '#344050' : '#dfe5ec'
  const splitLine = theme.value === 'dark' ? '#263140' : '#edf1f5'
  const legendColor = theme.value === 'dark' ? '#93a0b2' : '#8a94a3'
  const tooltipBackground =
    theme.value === 'dark' ? 'rgba(16, 22, 30, 0.96)' : 'rgba(255, 255, 255, 0.98)'
  const tooltipBorder = theme.value === 'dark' ? '#394656' : '#dfe5ec'
  const tooltipText = theme.value === 'dark' ? '#e6edf6' : '#121826'

  chart.setOption({
    animationDuration: 300,
    legend: {
      top: 0,
      right: 0,
      itemWidth: 10,
      itemHeight: 6,
      itemGap: 10,
      textStyle: { color: legendColor, fontSize: 9 },
    },
    tooltip: {
      trigger: 'axis',
      confine: true,
      backgroundColor: tooltipBackground,
      borderColor: tooltipBorder,
      borderWidth: 1,
      padding: [8, 10],
      textStyle: { color: tooltipText, fontSize: 11 },
      extraCssText:
        'border-radius:10px;box-shadow:0 10px 26px rgba(8,12,18,0.18);',
      formatter: tooltipFormatter,
    },
    grid: { left: 40, right: 42, top: 24, bottom: 26 },
    xAxis: {
      type: 'time',
      min: first,
      max: last,
      axisLine: { lineStyle: { color: axisLine } },
      axisLabel: {
        hideOverlap: true,
        color: axisColor,
        fontSize: 10,
        formatter: formatAxisLabel,
      },
      axisTick: { show: false },
      splitLine: { show: false },
    },
    yAxis: [
      {
        type: 'value',
        min: 0,
        max: 100,
        interval: 25,
        position: 'left',
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { lineStyle: { color: splitLine } },
        axisLabel: {
          color: BATTERY_COLOR,
          fontSize: 9,
          formatter: '{value}%',
        },
      },
      {
        type: 'value',
        min: 0,
        max: fullRangeAxisMax ?? undefined,
        interval: fullRangeAxisMax ? fullRangeAxisMax / 4 : undefined,
        position: 'right',
        axisLine: { show: false },
        axisTick: { show: false },
        splitLine: { show: false },
        axisLabel: {
          color: RANGE_COLOR,
          fontSize: 9,
          formatter: '{value}',
        },
      },
    ],
    series: [
      {
        name: t('chart.remainingBattery'),
        type: 'line',
        yAxisIndex: 0,
        color: BATTERY_COLOR,
        data: batteryAligned,
        showSymbol: false,
        smooth: true,
        connectNulls: true,
        itemStyle: { color: BATTERY_COLOR },
        lineStyle: { width: 1.6, color: BATTERY_COLOR, type: 'dashed' },
        z: 3,
      },
      {
        name: t('chart.remainingRange'),
        type: 'line',
        yAxisIndex: 1,
        color: RANGE_COLOR,
        data: rangeAligned,
        showSymbol: false,
        smooth: true,
        connectNulls: false,
        itemStyle: { color: RANGE_COLOR },
        lineStyle: { width: 2, color: RANGE_COLOR },
        areaStyle: { color: 'rgba(47, 125, 104, 0.08)' },
        z: 2,
      },
    ],
  })
}

onMounted(() => {
  render()
  window.addEventListener('resize', resize)
  window.addEventListener('scroll', hideTooltip, { passive: true })
  window.addEventListener('touchmove', hideTooltip, { passive: true })
})
watch([() => props.points, theme, locale], render, { deep: true })
onUnmounted(() => {
  window.removeEventListener('resize', resize)
  window.removeEventListener('scroll', hideTooltip)
  window.removeEventListener('touchmove', hideTooltip)
  chart?.dispose()
  chart = null
})
</script>

<template>
  <div ref="chartElement" class="battery-range-chart"></div>
</template>

<style scoped>
.battery-range-chart {
  width: 100%;
  height: 170px;
}

@media (max-width: 639px) {
  .battery-range-chart {
    height: 156px;
  }
}
</style>
