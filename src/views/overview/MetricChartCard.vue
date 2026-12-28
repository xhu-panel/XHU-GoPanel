<script setup>
import { computed, ref } from 'vue'
import { DownOutlined, ReloadOutlined, MinusOutlined, PlusOutlined } from '@ant-design/icons-vue'
import TrendChart from './TrendChart.vue'

const props = defineProps({
  title: { type: String, required: true },
  liveText: { type: String, default: '' },
  legend: { type: Array, default: () => [] },
  unit: { type: String, default: '' },
  samples: { type: Array, default: () => [] },
  device: { type: String, default: '' },
  devices: { type: Array, default: () => [] },
  step: { type: Number, default: 5 },
  range: { type: String, default: 'recent' },
  height: { type: Number, default: 240 }
})
const emit = defineEmits(['change'])

const collapsed = ref(false)
const customOpen = ref(false)
const customDates = ref([])

const stepOptions = [
  { label: '5 秒', value: 5 },
  { label: '10 秒', value: 10 },
  { label: '30 秒', value: 30 },
  { label: '1 分钟', value: 60 }
]
const pills = [
  { label: '昨天', value: 'yesterday' },
  { label: '今天', value: 'today' },
  { label: '近7天', value: '7d' }
]
const recentLabel = computed(() => `最近 ${Math.round((props.step === 60 ? 60 : 120) * props.step / 60)} 分钟`)

function emitChange(patch = {}) {
  emit('change', {
    range: props.range,
    step: props.step,
    device: props.device,
    ...patch
  })
}
function onPreset(value) {
  customOpen.value = false
  emitChange({ range: value })
}
function onCustomChange(dates) {
  if (!dates || dates.length !== 2) return
  customOpen.value = false
  emitChange({ range: 'custom' })
}
</script>

<template>
  <section class="p-box metric-chart-card">
    <header class="chart-head">
      <h3 class="chart-title">
        <span>{{ title }}</span>
        <a-dropdown v-if="devices.length" trigger="click">
          <button class="device-pick">{{ device || devices[0] }} <DownOutlined /></button>
          <template #overlay>
            <a-menu :selected-keys="[device]" @click="({ key }) => emitChange({ device: key })">
              <a-menu-item v-for="d in devices" :key="d">{{ d }}</a-menu-item>
            </a-menu>
          </template>
        </a-dropdown>
        <span class="chart-live">{{ liveText }}</span>
        <component
          :is="collapsed ? PlusOutlined : MinusOutlined"
          class="head-icon"
          :title="collapsed ? '展开' : '收起'"
          @click="collapsed = !collapsed"
        />
      </h3>
      <div class="chart-tools">
        <a-select
          :value="step"
          size="small"
          class="step-select"
          :options="stepOptions"
          @change="(v) => emitChange({ step: v, range: 'recent' })"
        />
        <span v-if="range === 'recent'" class="recent-label">{{ recentLabel }}</span>
        <span
          v-for="p in pills"
          :key="p.value"
          class="pill"
          :class="{ on: range === p.value }"
          @click="onPreset(p.value)"
        >{{ p.label }}</span>
        <a-popover v-model:open="customOpen" trigger="click" placement="bottomRight">
          <span class="pill" :class="{ on: range === 'custom' }">自定义</span>
          <template #content>
            <a-range-picker v-model:value="customDates" size="small" @change="onCustomChange" />
          </template>
        </a-popover>
        <ReloadOutlined class="tool-icon" title="刷新" @click="emitChange()" />
      </div>
    </header>
    <div v-show="!collapsed" class="chart-body">
      <TrendChart :samples="samples" :legend="legend" :unit="unit" :height="height" />
    </div>
  </section>
</template>

<style scoped>
.metric-chart-card { overflow: hidden; }
.chart-head {
  display: flex; align-items: center; justify-content: space-between;
  flex-wrap: wrap; gap: 6px; min-height: 40px; padding: 0 10px;
  border-bottom: 1px solid var(--p-border);
}
.chart-title {
  display: flex; align-items: center; flex-wrap: wrap; gap: 7px;
  margin: 0; font-size: 15px; font-weight: 500; color: var(--p-text);
}
.device-pick {
  border: 0; background: transparent; padding: 0; cursor: pointer;
  color: var(--p-text-muted); font-size: 12px; font-weight: 400;
  display: inline-flex; align-items: center; gap: 4px;
}
.device-pick:hover { color: var(--p-primary); }
.chart-live { color: var(--p-primary); font-size: 13px; font-weight: 500; white-space: nowrap; }
.head-icon { color: var(--p-text-muted); font-size: 12px; cursor: pointer; }
.head-icon:hover { color: var(--p-primary); }
.chart-tools {
  display: flex; align-items: center; flex-wrap: wrap; justify-content: flex-end;
  gap: 3px; color: var(--p-text-secondary); font-size: 12px;
}
.step-select { width: 78px; margin-right: 2px; }
.recent-label { color: var(--p-text-muted); margin: 0 4px 0 2px; }
.pill {
  cursor: pointer; border-radius: 5px; height: 26px; padding: 0 7px;
  display: inline-flex; align-items: center; white-space: nowrap;
}
.pill:hover { color: var(--p-primary); }
.pill.on { color: #fff; background: var(--p-primary); }
.tool-icon { color: var(--p-text-muted); cursor: pointer; margin-left: 3px; font-size: 12px; }
.tool-icon:hover { color: var(--p-primary); }
.chart-body { padding: 6px 6px 4px; }
</style>
