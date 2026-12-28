<script setup>
import { computed } from 'vue'
import { SITE_STATUS } from '../api/contracts'

const props = defineProps({
  status: { type: String, required: true }
})

const meta = computed(() => SITE_STATUS[props.status] || { label: props.status, color: 'default' })
</script>

<template>
  <a-tag :color="meta.color" class="status-tag">{{ meta.label }}</a-tag>
</template>

<style scoped>
.status-tag { margin: 0; font-size: 14px; line-height: 20px; padding: 0 8px; border-radius: 4px; }
</style>
