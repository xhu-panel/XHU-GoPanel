<script setup>
defineProps({
  title: { type: String, default: '' },
  flush: { type: Boolean, default: false }
})
</script>

<template>
  <section class="p-box panel-box">
    <header v-if="title || $slots.extra" class="panel-box-header">
      <div v-if="title" class="panel-box-title">{{ title }}</div>
      <div class="panel-box-extra"><slot name="extra" /></div>
    </header>
    <div class="panel-box-body" :class="{ flush }">
      <slot />
    </div>
  </section>
</template>

<style scoped>
.panel-box { overflow: hidden; }
.panel-box-header {
  display: flex; align-items: center; justify-content: space-between;
  padding: 8px 15px; border-bottom: 1px solid var(--p-border);
  min-height: 42px;
}
.panel-box-title { font-size: 17px; font-weight: 500; color: var(--p-text); }
.panel-box-body { padding: 15px; }
.panel-box-body.flush { padding: 0; }
</style>
