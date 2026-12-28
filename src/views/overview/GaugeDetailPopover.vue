<script setup>
defineProps({
  info: { type: Object, required: true },
  pos: { type: Object, required: true }
})
defineEmits(['enter', 'leave'])

function fmtBytes(b) {
  if (typeof b !== 'number' || !Number.isFinite(b)) return '-'
  if (b >= 1024 ** 3) return `${(b / 1024 ** 3).toFixed(2)} GB`
  if (b >= 1024 ** 2) return `${(b / 1024 ** 2).toFixed(2)} MB`
  if (b >= 1024) return `${(b / 1024).toFixed(1)} KB`
  return `${Math.round(b)} B`
}
</script>

<template>
  <Teleport to="body">
    <div
      class="gauge-float"
      :class="{ above: pos.above }"
      :style="{ top: `${pos.top}px`, left: `${pos.left}px`, width: `${pos.width}px` }"
      @mouseenter="$emit('enter')"
      @mouseleave="$emit('leave')"
    >
      <i class="gauge-arrow" :style="{ left: `${pos.arrow}px` }" />
      <div class="gauge-card" :style="{ maxHeight: `${pos.maxHeight}px` }">
        <div class="gauge-head">
          <span>{{ info.detect }}</span>
          <em>{{ info.badge }}</em>
        </div>
        <template v-for="sec in info.sections" :key="sec.title">
          <div class="gauge-section">{{ sec.title }}</div>
          <div v-if="sec.processes?.length" class="gauge-procs">
            <div class="head"><span>进程</span><b>CPU</b><b>内存</b></div>
            <div v-for="p in sec.processes" :key="`${sec.title}-${p.pid}`">
              <span :title="`${p.name} PID ${p.pid}`">{{ p.name }}</span>
              <b>{{ Number(p.cpu || 0).toFixed(1) }}%</b>
              <b>{{ fmtBytes(p.memoryBytes) }}</b>
            </div>
          </div>
          <div v-else class="gauge-grid">
            <div v-for="cell in sec.cells" :key="cell.label" :class="{ wide: cell.wide }">
              <span>{{ cell.label }}</span>
              <b>{{ cell.value }}</b>
            </div>
          </div>
        </template>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.gauge-float {
  position: fixed;
  z-index: 2000;
  filter: drop-shadow(0 6px 16px #00000033);
}
.gauge-card {
  background: var(--p-surface);
  border: 1px solid var(--p-border);
  border-radius: 8px;
  padding: 12px 14px;
  overflow: auto;
  color: var(--p-text);
  text-align: left;
  font-size: 12px;
  letter-spacing: 0;
}
.gauge-arrow {
  z-index: 1;
  background: var(--p-surface);
  border-left: 1px solid var(--p-border);
  border-top: 1px solid var(--p-border);
  width: 10px;
  height: 10px;
  margin-left: -5px;
  position: absolute;
  top: -5px;
  transform: rotate(45deg);
}
.gauge-float.above .gauge-arrow { top: auto; bottom: -5px; }
.gauge-head {
  display: flex; align-items: center; flex-wrap: nowrap; gap: 8px;
  color: var(--p-text-secondary); margin: 0 0 10px; line-height: 22px;
}
.gauge-head span { flex: none; }
.gauge-head em {
  color: var(--p-badge-text);
  background: var(--p-badge-bg);
  border: 1px solid var(--p-badge-border);
  border-radius: 2px;
  padding: 0 8px;
  font-size: 12px;
  font-style: normal;
  line-height: 20px;
  white-space: nowrap;
}
.gauge-section {
  background: var(--p-content);
  color: var(--p-text-secondary);
  border-radius: 4px;
  margin: 8px 0 4px;
  padding: 4px 8px;
  line-height: 20px;
}
.gauge-grid {
  display: grid; grid-template-columns: 1fr 1fr; gap: 2px 16px; padding: 0 4px 4px;
}
.gauge-grid > div {
  display: flex; justify-content: space-between; gap: 8px; line-height: 22px;
}
.gauge-grid > div.wide { grid-column: 1 / -1; }
.gauge-grid span { color: var(--p-text-secondary); flex: none; }
.gauge-grid b { text-align: right; word-break: break-all; font-weight: 500; color: var(--p-text); }
.gauge-procs > div {
  display: grid; grid-template-columns: minmax(0, 1fr) 64px 72px;
  align-items: center; gap: 8px; padding: 0 4px; line-height: 22px;
}
.gauge-procs > div.head { color: var(--p-text-secondary); }
.gauge-procs span { text-overflow: ellipsis; white-space: nowrap; min-width: 0; overflow: hidden; color: var(--p-text-secondary); }
.gauge-procs b { text-align: right; font-weight: 500; color: var(--p-text); }
</style>
