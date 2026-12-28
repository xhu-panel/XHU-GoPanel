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
  range: { type: String, default: '10m' }
})

const el = ref(null)
let chart = null
let observer = null
const { state } = useAppStore()

function pad(n) { return String(n).padStart(2, '0') }
function formatTime(ts) {
  const d = new Date(ts)
  const hm = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  if (props.range === '7d') return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${hm}`
  if (props.range === '1d') return hm
  return `${hm}:${pad(d.getSeconds())}`
}

function option() {
  const dark = state.dark
  const axisColor = dark ? '#e5e0d866' : '#00000066'
  const splitColor = dark ? '#e5e0d81a' : '#00000014'
  const tipBg = dark ? '#2a2c2c' : '#ffffff'
  const tipBorder = dark ? '#e5e0d82e' : '#d9d9d9'
  const tipText = dark ? '#e5e0d8d9' : '#000000d9'
  const samples = props.samples || []

  return {
    animation: false,
    color: ['#1677ff', '#52c41a', '#faad14'],
    grid: { left: 40, right: 16, top: 34, bottom: 26 },
    legend: {
      right: 4, top: 0, itemWidth: 12, itemHeight: 3, itemGap: 14,
      textStyle: { color: axisColor, fontSize: 14 }
    },
    tooltip: {
      trigger: 'axis',
      backgroundColor: tipBg,
      borderColor: tipBorder,
      borderWidth: 1,
      textStyle: { color: tipText, fontSize: 14 },
      axisPointer: { type: 'line', lineStyle: { color: axisColor, type: 'dashed' } },
      formatter: (params) => {
        if (!params.length) return ''
        const head = `<div style="margin-bottom:3px;color:${axisColor}">${formatTime(params[0].axisValue)}</div>`
        return head + params.map((p) =>
          `${p.marker} ${p.seriesName}：<b>${Number(p.value).toFixed(2)}</b>`
        ).join('<br/>')
      }
    },
    xAxis: {
      type: 'category',
      boundaryGap: false,
      data: samples.map((s) => formatTime(s.ts)),
      axisLine: { lineStyle: { color: splitColor } },
      axisTick: { show: false },
      axisLabel: { color: axisColor, fontSize: 14, hideOverlap: true }
    },
    yAxis: {
      type: 'value',
      min: 0,
      minInterval: 1,
      splitLine: { lineStyle: { color: splitColor } },
      axisLabel: { color: axisColor, fontSize: 14 }
    },
    series: [
      {
        name: '1 分钟负载', type: 'line', smooth: true, showSymbol: false,
        lineStyle: { width: 1.8 },
        areaStyle: { opacity: 0.08 },
        data: samples.map((s) => s.one)
      },
      {
        name: '5 分钟负载', type: 'line', smooth: true, showSymbol: false,
        lineStyle: { width: 1.4 },
        data: samples.map((s) => s.five)
      },
      {
        name: '15 分钟负载', type: 'line', smooth: true, showSymbol: false,
        lineStyle: { width: 1.4, type: 'dashed' },
        data: samples.map((s) => s.fifteen)
      }
    ]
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

watch(() => [props.samples, props.range, state.dark], render, { deep: true })

onBeforeUnmount(() => {
  if (observer) observer.disconnect()
  if (chart) chart.dispose()
  chart = null
})
</script>

<template>
  <div ref="el" class="load-chart" />
</template>

<style scoped>
.load-chart { width: 100%; height: 240px; }
</style>
