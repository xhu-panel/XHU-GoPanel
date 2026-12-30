<script setup>
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { theme } from 'ant-design-vue'
import AppLayout from './layout/AppLayout.vue'
import LoginView from './views/auth/LoginView.vue'
import { useAppStore } from './store/app'

const route = useRoute()
const { state } = useAppStore()

const themeConfig = computed(() => {
  const dark = state.dark
  return {
    algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
    token: {
      colorPrimary: '#1677ff',
      colorSuccess: '#52c41a',
      colorWarning: '#faad14',
      colorError: '#ff4d4f',
      fontSize: 16,
      fontSizeSM: 14,
      fontSizeLG: 18,
      borderRadius: 6,
      controlHeight: 32,
      controlHeightSM: 24,
      controlHeightLG: 36,
      colorBgLayout: dark ? '#242525' : '#f0f2f5',
      colorBgContainer: dark ? '#2a2c2c' : '#ffffff',
      colorBgElevated: dark ? '#2a2c2c' : '#ffffff',
      colorFillSecondary: dark ? '#2a2c37' : '#f5f7fa',
      colorBorder: dark ? '#e5e0d82e' : '#d9d9d9',
      colorBorderSecondary: dark ? '#e5e0d81f' : '#e8e8e8',
      colorText: dark ? '#e5e0d8d9' : '#000000d9',
      colorTextSecondary: dark ? '#e5e0d8a6' : '#000000a6',
      colorTextTertiary: dark ? '#e5e0d873' : '#00000073'
    },
    components: {
      Table: {
        headerBg: dark ? '#2a2c2c' : '#ffffff',
        rowHoverBg: dark ? '#2a2c37' : '#fafafa'
      }
    }
  }
})
</script>

<template>
  <a-config-provider :theme="themeConfig">
    <LoginView v-if="route.path === '/login'" />
    <AppLayout v-else />
  </a-config-provider>
</template>
