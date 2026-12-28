<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, TooltipComponent, LegendComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { useAppStore } from '../../store/app'

echarts.use([LineChart, GridComponent, TooltipComponent, LegendComponent, CanvasRenderer])

const props = defineProps({
  samples: { type: Array, default: () => [] },
  legend: { type: Array, default: () => [] },
  unit: { type: String, default: '' },
  height: { type: Number, default: 240 }
})

const el = ref(null)
let chart = null
let observer = null
const { state } = useAppStore()

function pad(n) { return String(n).padStart(2, '0') }
function formatTime(ts, wide = false) {
  const d = new Date(ts)
  const hm = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  if (wide) return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${hm}`
  return `${hm}:${pad(d.getSeconds())}`
}

function option() {
  const dark = state.dark
  const samples = props.samples || []
  const wide = samples.length > 2 && (samples[samples.length - 1].ts - samples[0].ts) > 86400000
  const axisColor = dark ? '#e5e0d866' : '#00000066'
  const splitColor = dark ? '#e5e0d81a' : '#00000014'
  const tipBg = dark ? '#2a2c2c' : '#ffffff'
  const tipBorder = dark ? '#e5e0d82e' : '#d9d9d9'
  const tipText = dark ? '#e5e0d8d9' : '#000000d9'
  const colors = ['#1677ff', '#52c41a', '#faad14']
  const legend = props.legend.length ? props.legend : ['数值']

  return {
    animation: false,
    color: colors,
    grid: { left: 42, right: 12, top: 26, bottom: 22 },
    legend: {
      right: 4, top: 0, itemWidth: 11, itemHeight: 3, itemGap: 12,
      textStyle: { color: axisColor, fontSize: 12 }
    },
    tooltip: {
      trigger: 'axis',
      backgroundColor: tipBg,
      borderColor: tipBorder,
      borderWidth: 1,
      textStyle: { color: tipText, fontSize: 12 },
      axisPointer: { type: 'line', lineStyle: { color: axisColor, type: 'dashed' } },
      formatter: (params) => {
        if (!params.length) return ''
        const head = `<div style="margin-bottom:3px;color:${axisColor}">${formatTime(params[0].axisValue, wide)}</div>`
        return head + params.map((p) =>
          `${p.marker} ${p.seriesName}：<b>${Number(p.value).toFixed(2)}${props.unit}</b>`
        ).join('<br/>')
      }
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: samples.map((s) => formatTime(s.ts, wide)),
      axisLine: { lineStyle: { color: splitColor } },
      axisTick: { show: false },
      axisLabel: { color: axisColor, fontSize: 12, hideOverlap: true }
    },
    yAxis: {
      type: 'value',
      min: 0,
      splitLine: { lineStyle: { color: splitColor, type: 'dashed' } },
      axisLabel: { color: axisColor, fontSize: 12, formatter: (v) => `${v}${props.unit}` }
    },
    series: legend.map((name, idx) => ({
      name,
      type: 'line',
      smooth: true,
      showSymbol: false,
      lineStyle: { width: idx === 0 ? 1.8 : 1.4 },
      areaStyle: idx === 0 ? { opacity: 0.08 } : undefined,
      data: samples.map((s) => (s.values?.[idx] ?? 0))
    }))
  }
}

function render() {
  if (chart) chart.setOption(option(), true)
}

onMounted(() => {
  chart = echarts.init(el.value)
  render()
  observer = new ResizeObserver(() => chart && chart.resize())
  observer.observe(el.value)
})

watch(() => [props.samples, props.legend, props.unit, state.dark], render, { deep: true })

onBeforeUnmount(() => {
  if (observer) observer.disconnect()
  if (chart) chart.dispose()
  chart = null
})
</script>

<template>
  <div ref="el" class="trend-chart" :style="{ height: `${height}px` }" />
</template>

<style scoped>
.trend-chart { width: 100%; }
</style>
