<script setup>
import { computed, ref } from 'vue'

const emit = defineEmits(['enter', 'leave'])
const ringEl = ref(null)

const props = defineProps({
  label: { type: String, required: true },
  value: { type: String, required: true },
  percent: { type: Number, default: 0 },
  sub: { type: String, default: '' },
  unit: { type: String, default: '' }
})

const R = 44
const C = 2 * Math.PI * R
const pct = computed(() => Math.min(100, Math.max(0, props.percent || 0)))
const dash = computed(() => `${((pct.value / 100) * C).toFixed(2)} ${C.toFixed(2)}`)
const tone = computed(() => {
  if (pct.value >= 90) return 'danger'
  if (pct.value >= 80) return 'warning'
  return 'primary'
})
</script>

<template>
  <div
    class="metric-ring"
    :class="`tone-${tone}`"
    @mouseenter="ringEl && emit('enter', ringEl)"
    @mouseleave="emit('leave')"
  >
    <div class="ring-label">{{ label }}</div>
    <div ref="ringEl" class="ring-visual">
      <svg viewBox="0 0 112 112" aria-hidden="true">
        <circle class="ring-track" cx="56" cy="56" :r="R" />
        <circle class="ring-bar" cx="56" cy="56" :r="R" :stroke-dasharray="dash" />
      </svg>
      <div class="ring-center">
        <span class="ring-value">{{ value }}</span>
        <span v-if="unit" class="ring-unit">{{ unit }}</span>
      </div>
    </div>
    <div class="ring-sub p-muted">{{ sub }}</div>
  </div>
</template>

<style scoped>
.metric-ring {
  display: flex; flex-direction: column; align-items: center;
  padding: 6px 4px 10px; text-align: center;
}
.ring-label { font-size: 16px; color: var(--p-text-secondary); }
.ring-visual { position: relative; width: 104px; height: 104px; margin: 6px 0 6px; cursor: pointer; }
.ring-visual svg { width: 100%; height: 100%; transform: rotate(-90deg); }
.ring-track { fill: none; stroke: var(--p-border-strong); stroke-width: 7; }
.ring-bar {
  fill: none; stroke: var(--p-primary); stroke-width: 7;
  stroke-linecap: round; transition: stroke-dasharray .5s ease, stroke .3s;
}
.tone-warning .ring-bar { stroke: var(--p-warning); }
.tone-danger .ring-bar { stroke: var(--p-danger); }
.ring-center {
  position: absolute; inset: 0; display: flex; align-items: center;
  justify-content: center; gap: 1px; pointer-events: none;
}
.ring-value { font-size: 28px; font-weight: 600; color: var(--p-text); }
.ring-unit { font-size: 15px; color: var(--p-text-secondary); margin-top: 6px; }
.tone-warning .ring-value { color: var(--p-warning); }
.tone-danger .ring-value { color: var(--p-danger); }
.ring-sub { font-size: 13px; text-align: center; white-space: nowrap; }
</style>
