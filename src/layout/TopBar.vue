<script setup>
import { BellOutlined, BgColorsOutlined, UserOutlined, ReloadOutlined, MenuOutlined } from '@ant-design/icons-vue'
import { useAppStore } from '../store/app'

const { state, toggleDark } = useAppStore()
function toggleCollapsed() {
  state.collapsed = !state.collapsed
}
</script>

<template>
  <header class="topbar">
    <button class="topbar-btn icon-only" title="折叠导航" @click="toggleCollapsed">
      <MenuOutlined />
    </button>

    <div class="topbar-actions">
      <span class="topbar-meta">公网 · 127.0.0.1</span>
      <button class="topbar-btn" title="任务中心">
        <BellOutlined />
        <span>当前任务 ({{ state.taskCount }})</span>
      </button>
      <button class="topbar-btn icon-only" :title="state.dark ? '切换浅色' : '切换深色'" @click="toggleDark">
        <BgColorsOutlined />
      </button>
      <button class="topbar-btn icon-only" title="刷新">
        <ReloadOutlined />
      </button>
      <div class="topbar-user">
        <UserOutlined />
        <span>{{ state.user.nickname }}</span>
      </div>
    </div>
  </header>
</template>

<style scoped>
.topbar {
  height: var(--p-topbar-h);
  flex: 0 0 var(--p-topbar-h);
  background: var(--p-topbar);
  color: var(--p-topbar-text);
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0 15px;
  border-bottom: 1px solid var(--p-border);
}
.topbar-actions { display: flex; align-items: center; gap: 12px; margin-left: auto; }
.topbar-meta { font-size: 14px; color: var(--p-topbar-muted); }
.topbar-btn {
  display: inline-flex; align-items: center; gap: 6px;
  background: transparent; border: 0; color: var(--p-topbar-text);
  font-size: 14px; cursor: pointer; padding: 4px 6px; border-radius: 4px;
}
.topbar-btn:hover { background: var(--p-surface-hover); color: var(--p-primary); }
.topbar-btn.icon-only { padding: 5px 8px; }
.topbar-user {
  display: inline-flex; align-items: center; gap: 6px;
  padding-left: 12px; border-left: 1px solid var(--p-border-strong); font-size: 14px;
}
@media (width <= 900px) { .topbar-meta { display: none; } }
</style>
