<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import MetricRing from '../../components/MetricRing.vue'
import PanelBox from '../../components/PanelBox.vue'
import LoadChart from './LoadChart.vue'
import MetricChartCard from './MetricChartCard.vue'
import GaugeDetailPopover from './GaugeDetailPopover.vue'
import { buildGaugeDetails } from './gaugeDetail'
import { fetchSiteStatus, fetchSites } from '../../api/sites'
import {
  fetchCronCount, fetchDevices, fetchHistory, fetchMetrics,
  fetchOverviewDetail, fetchSeries, formatMetricLive, subscribeLive
} from '../../api/overview'

const metrics = reactive({
  cores: 4,
  load: { one: 0, five: 0, fifteen: 0 },
  cpu: 0,
  memory: { used: 0, total: 0, percent: 0 },
  disk: { used: 0, total: 0, percent: 0 },
  diskRead: 0, diskWrite: 0, netRecv: 0, netSent: 0,
  diskName: 'vda', netName: 'ens17'
})

const cardDefs = [
  { key: 'cpu', title: 'CPU', legend: ['使用率'], unit: '%' },
  { key: 'mem', title: '内存', legend: ['使用率'], unit: '%' },
  { key: 'disk', title: '磁盘 IO', legend: ['读取', '写入'], unit: ' MB/s' },
  { key: 'net', title: '网络 IO', legend: ['下行', '上行'], unit: ' KB/s' }
]
const cards = reactive({
  cpu: { step: 5, range: 'recent', device: '', devices: [], samples: [], liveText: '0.0%' },
  mem: { step: 5, range: 'recent', device: '', devices: [], samples: [], liveText: '0.0%' },
  disk: { step: 5, range: 'recent', device: 'vda', devices: [], samples: [], liveText: '' },
  net: { step: 5, range: 'recent', device: 'ens17', devices: [], samples: [], liveText: '' }
})
const counts = reactive({ sites: 0, running: 0, ssl: 0, cron: 0 })
const samples = ref([])
const range = ref('10m')
const loading = ref(false)
let unsubscribe = null

// 圆环悬停详情
const activeGauge = ref('')
const gaugeDetails = ref({})
const gaugePos = reactive({ top: 0, left: 0, width: 420, arrow: 210, above: false, maxHeight: 480 })
const gaugeInfo = computed(() => gaugeDetails.value[activeGauge.value] || null)
let anchorEl = null
let hideTimer = null

function updateGaugePos() {
  if (!anchorEl) return
  const rect = anchorEl.getBoundingClientRect()
  const width = Math.min(420, window.innerWidth - 24)
  const center = rect.left + rect.width / 2
  const left = Math.max(12, Math.min(Math.round(center - width / 2), window.innerWidth - width - 12))
  const below = window.innerHeight - rect.bottom
  const above = rect.top
  const placeAbove = below < 220 && above > below
  const maxHeight = Math.max(160, (placeAbove ? above : below) - 24)
  const top = placeAbove
    ? Math.max(12, Math.round(rect.top - Math.min(360, maxHeight)))
    : Math.round(rect.bottom + 12)
  Object.assign(gaugePos, {
    top, left, width,
    arrow: Math.round(center - left),
    above: placeAbove,
    maxHeight: Math.round(maxHeight)
  })
}
function showGauge(name, el) {
  window.clearTimeout(hideTimer)
  anchorEl = el
  activeGauge.value = name
  updateGaugePos()
  fetchOverviewDetail()
    .then((d) => { gaugeDetails.value = buildGaugeDetails(d) })
    .catch(() => {})
}
function keepGauge() {
  window.clearTimeout(hideTimer)
}
function hideGauge() {
  window.clearTimeout(hideTimer)
  hideTimer = window.setTimeout(() => { activeGauge.value = '' }, 140)
}

const ranges = [
  { label: '最近 10 分钟', value: '10m' },
  { label: '最近 1 小时', value: '1h' },
  { label: '昨天', value: '1d' },
  { label: '近 7 天', value: '7d' }
]

async function loadCard(key) {
  const c = cards[key]
  try {
    c.samples = await fetchSeries(key, { range: c.range, step: c.step, device: c.device })
    c.liveText = formatMetricLive(key, metrics)
  } catch (e) {
    message.error(e.message || '加载趋势失败')
  }
}
function onCardChange(key, patch) {
  Object.assign(cards[key], patch)
  loadCard(key)
}

async function loadAll() {
  loading.value = true
  try {
    const [m, h, siteStat, siteList, cron, dev] = await Promise.all([
      fetchMetrics(), fetchHistory(range.value),
      fetchSiteStatus(), fetchSites(), fetchCronCount(), fetchDevices()
    ])
    Object.assign(metrics, m)
    samples.value = h
    counts.sites = siteStat.total
    counts.running = siteStat.running
    counts.ssl = siteList.items.filter((s) => s.ssl).length
    counts.cron = cron
    cards.disk.devices = dev.disks
    cards.net.devices = dev.nets
    cards.disk.device = dev.disks[0] || ''
    cards.net.device = dev.nets[0] || ''
    await Promise.all(cardDefs.map((d) => loadCard(d.key)))
  } catch (e) {
    message.error(e.message || '加载概览失败')
  } finally {
    loading.value = false
  }
}

async function onRangeChange(e) {
  range.value = typeof e === 'string' ? e : e.target.value
  try {
    samples.value = await fetchHistory(range.value)
  } catch (e) {
    message.error(e.message || '加载历史失败')
  }
}

onMounted(() => {
  loadAll()
  window.addEventListener('resize', updateGaugePos)
  window.addEventListener('scroll', updateGaugePos, true)
  unsubscribe = subscribeLive((m, sample) => {
    Object.assign(metrics, m)
    const last = samples.value[samples.value.length - 1]
    if (!last || sample.ts > last.ts) {
      samples.value = [...samples.value, sample].slice(-240)
    }
    const liveValues = {
      cpu: [m.cpu],
      mem: [m.memory.percent],
      disk: [m.diskRead, m.diskWrite],
      net: [m.netRecv, m.netSent]
    }
    cardDefs.forEach((d) => {
      const c = cards[d.key]
      c.liveText = formatMetricLive(d.key, m)
      if (c.range !== 'recent') return
      const prev = c.samples[c.samples.length - 1]
      if (!prev || sample.ts > prev.ts) {
        c.samples = [...c.samples, { ts: sample.ts, values: liveValues[d.key] }].slice(-240)
      }
    })
  })
})

onBeforeUnmount(() => {
  window.clearTimeout(hideTimer)
  window.removeEventListener('resize', updateGaugePos)
  window.removeEventListener('scroll', updateGaugePos, true)
  if (unsubscribe) unsubscribe()
})
</script>

<template>
  <div class="overview-page">
    <!-- 第一层：状态大框架（四个圆环） -->
    <section class="p-box group-box">
      <div class="gauge-row">
        <MetricRing
          label="负载状态"
          :value="metrics.load.one.toFixed(2)"
          :percent="(metrics.load.one / metrics.cores) * 100"
          :sub="`1 / 5 / 15 分钟 · ${metrics.load.one.toFixed(2)} / ${metrics.load.five.toFixed(2)} / ${metrics.load.fifteen.toFixed(2)}`"
          @enter="(el) => showGauge('负载状态', el)"
          @leave="hideGauge"
        />
        <MetricRing
          label="CPU 使用率"
          :value="metrics.cpu.toFixed(1)"
          unit="%"
          :percent="metrics.cpu"
          :sub="`${metrics.cores} 核处理器`"
          @enter="(el) => showGauge('CPU 使用率', el)"
          @leave="hideGauge"
        />
        <MetricRing
          label="内存使用率"
          :value="metrics.memory.percent.toFixed(1)"
          unit="%"
          :percent="metrics.memory.percent"
          :sub="`${metrics.memory.used} / ${metrics.memory.total} GB`"
          @enter="(el) => showGauge('内存使用率', el)"
          @leave="hideGauge"
        />
        <MetricRing
          label="磁盘使用率"
          :value="metrics.disk.percent.toFixed(1)"
          unit="%"
          :percent="metrics.disk.percent"
          :sub="`${metrics.disk.used} / ${metrics.disk.total} GB`"
          @enter="(el) => showGauge('磁盘使用率', el)"
          @leave="hideGauge"
        />
      </div>
    </section>

    <!-- 第二层：概览大框架（四个业务数字） -->
    <section class="p-box group-box">
      <div class="count-row">
        <RouterLink class="count-item" to="/server/sites">
          <span class="count-label">网站总数</span>
          <span class="count-value">{{ counts.sites }}</span>
        </RouterLink>
        <RouterLink class="count-item" to="/server/sites">
          <span class="count-label">运行中站点</span>
          <span class="count-value tone-success">{{ counts.running }}</span>
        </RouterLink>
        <RouterLink class="count-item" to="/server/sites">
          <span class="count-label">SSL 证书</span>
          <span class="count-value tone-primary">{{ counts.ssl }}</span>
        </RouterLink>
        <RouterLink class="count-item" to="/server/cron">
          <span class="count-label">计划任务</span>
          <span class="count-value">{{ counts.cron }}</span>
        </RouterLink>
      </div>
    </section>

    <!-- 第三层：平均负载折线图 -->
    <PanelBox>
      <template #extra>
        <a-radio-group
          :value="range"
          type="button"
          size="small"
          @change="onRangeChange"
        >
          <a-radio-button v-for="r in ranges" :key="r.value" :value="r.value">
            {{ r.label }}
          </a-radio-button>
        </a-radio-group>
      </template>
      <LoadChart :samples="samples" :range="range" />
    </PanelBox>

    <!-- 第四层：CPU / 内存 / 磁盘 IO / 网络 IO 四个趋势大卡片 -->
    <div class="card-grid">
      <MetricChartCard
        v-for="def in cardDefs"
        :key="def.key"
        :title="def.title"
        :legend="def.legend"
        :unit="def.unit"
        :live-text="cards[def.key].liveText"
        :samples="cards[def.key].samples"
        :device="cards[def.key].device"
        :devices="cards[def.key].devices"
        :step="cards[def.key].step"
        :range="cards[def.key].range"
        @change="(patch) => onCardChange(def.key, patch)"
      />
    </div>

    <GaugeDetailPopover
      v-if="gaugeInfo"
      :info="gaugeInfo"
      :pos="gaugePos"
      @enter="keepGauge"
      @leave="hideGauge"
    />
  </div>
</template>

<style scoped>
.overview-page { display: flex; flex-direction: column; gap: var(--p-gap); }
.group-box { padding: 15px; }
.gauge-row { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 8px; }
.count-row { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 16px; }
.count-item {
  display: flex; flex-direction: column; align-items: center; gap: 4px;
  padding: 4px 6px; border-radius: 4px; text-align: center;
  text-decoration: none; color: var(--p-text);
  transition: background .15s;
}
.count-item:hover { background: var(--p-surface-hover); }
.count-label { color: var(--p-text-secondary); font-size: 15px; }
.count-value { font-size: 26px; font-weight: 600; line-height: 1.25; }
.tone-success { color: var(--p-success); }
.tone-primary { color: var(--p-primary); }
.card-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--p-gap); }
@media (width <= 1100px) {
  .gauge-row, .count-row { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@media (width <= 900px) {
  .card-grid { grid-template-columns: 1fr; }
}
</style>
