<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import { fetchSiteLogs } from '../../api/sites'

const props = defineProps({
  open: { type: Boolean, default: false },
  site: { type: Object, default: null }
})
const emit = defineEmits(['close'])

const mode = ref('table')
const lines = ref([])
const file = ref('')
const loading = ref(false)

const columns = [
  { title: '时间', dataIndex: 'time', key: 'time', width: 180 },
  { title: 'IP', dataIndex: 'ip', key: 'ip', width: 130 },
  { title: '方法', dataIndex: 'method', key: 'method', width: 70 },
  { title: '状态码', dataIndex: 'status', key: 'status', width: 80 },
  { title: '路径', dataIndex: 'path', key: 'path', ellipsis: true },
  { title: '大小', dataIndex: 'size', key: 'size', width: 80 },
  { title: 'UA', dataIndex: 'ua', key: 'ua', ellipsis: true }
]

const parsed = computed(() => lines.value.map((line) => {
  const m = line.match(/^(\S+) \S+ \S+ \[([^\]]+)\] "(\S+) (\S+)[^"]*" (\d+) (\d+|-)[^"]*"[^"]*" "([^"]*)"/)
  if (!m) return { raw: line }
  return {
    ip: m[1], time: m[2].replace(' +0800', ''), method: m[3],
    path: m[4], status: m[5], size: m[6] === '-' ? '0' : m[6], ua: m[7]
  }
}))

async function load() {
  if (!props.site) return
  loading.value = true
  try {
    const res = await fetchSiteLogs(props.site.id, 'access')
    lines.value = res.lines || []
    file.value = res.file || ''
  } catch (e) {
    message.error(e.message || '读取日志失败')
  } finally {
    loading.value = false
  }
}

watch(() => props.open, (v) => { if (v) load() })
onMounted(() => { if (props.open) load() })
</script>

<template>
  <a-drawer
    :open="open"
    :title="`访问日志 - ${site?.domains?.[0] || site?.name || ''}`"
    :width="780"
    placement="right"
    @close="emit('close')"
  >
    <div class="logs-wrap">
      <div class="logs-toolbar">
        <a-button size="small" :loading="loading" @click="load"><ReloadOutlined /> 刷新</a-button>
        <div class="mode-switch">
          <button class="mode-btn" :class="{ active: mode === 'raw' }" @click="mode = 'raw'">原始日志</button>
          <button class="mode-btn" :class="{ active: mode === 'table' }" @click="mode = 'table'">结构化表格查看</button>
        </div>
        <span class="log-count">显示 {{ parsed.length }} / {{ lines.length }} 行</span>
      </div>
      <div v-if="mode === 'raw'" class="raw-box">
        <pre v-if="lines.length">{{ lines.join('\n') }}</pre>
        <div v-else class="empty-box">暂无访问日志</div>
      </div>
      <a-table
        v-else
        class="logs-table"
        :columns="columns"
        :data-source="parsed"
        :pagination="{ pageSize: 15 }"
        :scroll="{ x: 720 }"
        :row-key="(r, i) => r.raw || i"
      >
        <template #emptyText><div class="empty-box">暂无访问日志</div></template>
      </a-table>
    </div>
  </a-drawer>
</template>

<style scoped>
.logs-wrap { display: flex; flex-direction: column; gap: 12px; }
.logs-toolbar { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
.mode-switch { display: inline-flex; gap: 4px; }
.mode-btn {
  height: 28px; padding: 0 10px; border: 0; border-radius: 4px; cursor: pointer;
  background: transparent; color: var(--p-text-secondary); font-size: 12px;
}
.mode-btn.active { color: var(--p-primary); background: var(--p-surface-hover); }
.log-count { margin-left: auto; font-size: 12px; color: var(--p-text-muted); }
.raw-box {
  max-height: 60vh; overflow: auto; padding: 12px;
  border: 1px solid var(--p-border); border-radius: 6px; background: var(--p-surface);
}
.raw-box pre { margin: 0; font-size: 12px; line-height: 1.6; color: var(--p-text); }
.logs-table :deep(.ant-table-thead > tr > th) { font-size: 12px; padding: 9px 10px; }
.logs-table :deep(.ant-table-tbody > tr > td) { font-size: 12px; padding: 8px 10px; }
.empty-box { padding: 30px 0; text-align: center; color: var(--p-text-muted); font-size: 13px; }
</style>
