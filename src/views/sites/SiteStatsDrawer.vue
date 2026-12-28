<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { fetchSiteLogs } from '../../api/sites'

const props = defineProps({
  open: { type: Boolean, default: false },
  site: { type: Object, default: null }
})
const emit = defineEmits(['close'])

const ranges = [
  { key: 'today', label: '今日' },
  { key: 'yesterday', label: '昨天' },
  { key: 'd3', label: '前天' },
  { key: '7d', label: '最近 7 天' },
  { key: '30d', label: '最近 30 天' },
  { key: 'custom', label: '自定义' }
]
const activeRange = ref('today')
const lines = ref([])

const stats = computed(() => {
  const rows = lines.value.map((line) => {
    const m = line.match(/^(\S+) \S+ \S+ \[([^\]]+)\] "(\S+) (\S+)[^"]*" (\d+) (\d+|-)/)
    if (!m) return null
    return { ip: m[1], status: Number(m[5]), size: m[6] === '-' ? 0 : Number(m[6]), path: m[4] }
  }).filter(Boolean)
  const byIp = new Map()
  const byPath = new Map()
  const codes = { '2xx': 0, '3xx': 0, '4xx': 0, '5xx': 0 }
  let traffic = 0
  for (const r of rows) {
    traffic += r.size
    byIp.set(r.ip, (byIp.get(r.ip) || 0) + 1)
    byPath.set(r.path, (byPath.get(r.path) || 0) + 1)
    const k = `${Math.floor(r.status / 100)}xx`
    if (codes[k] !== undefined) codes[k]++
  }
  const topIps = [...byIp.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8).map(([ip, count]) => ({ ip, count }))
  const topPaths = [...byPath.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8).map(([path, count]) => ({ path, count }))
  return { total: rows.length, traffic, uniqueIp: byIp.size, codes, topIps, topPaths }
})

function formatBytes(n) {
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

async function load() {
  if (!props.site) return
  try {
    const res = await fetchSiteLogs(props.site.id, 'access')
    lines.value = res.lines || []
  } catch {
    lines.value = []
  }
}

watch(() => props.open, (v) => { if (v) load() })
onMounted(() => { if (props.open) load() })
</script>

<template>
  <a-drawer
    :open="open"
    :title="`站点访问统计 — ${site?.name || ''}`"
    :width="780"
    placement="right"
    @close="emit('close')"
  >
    <div class="stats-wrap">
      <div class="range-tabs">
        <button
          v-for="r in ranges"
          :key="r.key"
          class="range-tab"
          :class="{ active: activeRange === r.key }"
          @click="activeRange = r.key"
        >{{ r.label }}</button>
      </div>
      <div class="hint">统计区间：{{ activeRange === 'today' ? '今日' : ranges.find((r) => r.key === activeRange)?.label }} · 数据来自当前 Nginx 访问日志（最近 200 行）</div>

      <div class="metric-row">
        <div class="metric"><label>流量</label><strong>{{ formatBytes(stats.traffic) }}</strong></div>
        <div class="metric"><label>请求数</label><strong>{{ stats.total }}</strong></div>
        <div class="metric"><label>独立 IP</label><strong>{{ stats.uniqueIp }}</strong></div>
        <div class="metric"><label>UV</label><strong>{{ stats.uniqueIp }}</strong></div>
        <div class="metric"><label>PV</label><strong>{{ stats.total }}</strong></div>
      </div>

      <div class="code-row">
        <span v-for="(v, k) in stats.codes" :key="k" class="code-chip">{{ k }} {{ v }}</span>
      </div>

      <div class="hint">访客归属地</div>
      <div class="empty-box">未启用 IP 归属 / 无数据</div>

      <div class="two-col">
        <div>
          <div class="hint">访问路径排行</div>
          <a-table :columns="[{ title: '路径', dataIndex: 'path' }, { title: '请求数', dataIndex: 'count', width: 70 }]" :data-source="stats.topPaths" :pagination="false" size="small" row-key="path">
            <template #emptyText><div class="empty-small">暂无数据</div></template>
          </a-table>
        </div>
        <div>
          <div class="hint">来访 IP 排行</div>
          <a-table :columns="[{ title: 'IP', dataIndex: 'ip' }, { title: '请求数', dataIndex: 'count', width: 70 }]" :data-source="stats.topIps" :pagination="false" size="small" row-key="ip">
            <template #emptyText><div class="empty-small">暂无数据</div></template>
          </a-table>
        </div>
      </div>
    </div>
  </a-drawer>
</template>

<style scoped>
.stats-wrap { display: flex; flex-direction: column; gap: 14px; }
.range-tabs { display: flex; flex-wrap: wrap; gap: 4px; border-bottom: 1px solid var(--p-border); }
.range-tab {
  position: relative; height: 36px; padding: 0 12px;
  background: none; border: 0; cursor: pointer;
  color: var(--p-text-secondary); font-size: 13px;
}
.range-tab.active { color: var(--p-primary); font-weight: 500; }
.range-tab.active::after {
  content: ''; position: absolute; left: 8px; right: 8px; bottom: 0;
  height: 2px; border-radius: 2px; background: var(--p-primary);
}
.hint { font-size: 12px; color: var(--p-text-muted); }
.metric-row { display: grid; grid-template-columns: repeat(5, 1fr); gap: 10px; }
.metric {
  padding: 12px; border: 1px solid var(--p-border); border-radius: 6px;
  display: flex; flex-direction: column; gap: 4px; background: var(--p-surface);
}
.metric label { font-size: 12px; color: var(--p-text-secondary); }
.metric strong { font-size: 18px; font-weight: 500; color: var(--p-text); }
.code-row { display: flex; gap: 8px; flex-wrap: wrap; }
.code-chip { padding: 3px 8px; border-radius: 4px; font-size: 12px; background: var(--p-surface-hover); color: var(--p-text-secondary); }
.empty-box { padding: 20px; text-align: center; font-size: 12px; color: var(--p-text-muted); border: 1px dashed var(--p-border-strong); border-radius: 6px; }
.empty-small { padding: 14px 0; text-align: center; font-size: 12px; color: var(--p-text-muted); }
.two-col { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.two-col :deep(.ant-table-thead > tr > th) { font-size: 12px; padding: 7px 10px; }
.two-col :deep(.ant-table-tbody > tr > td) { font-size: 12px; padding: 7px 10px; }
</style>
