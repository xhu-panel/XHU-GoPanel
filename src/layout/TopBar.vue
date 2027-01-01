<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  BellOutlined, BgColorsOutlined, UserOutlined, ReloadOutlined,
  MenuOutlined, CloseOutlined, DownOutlined, UpOutlined
} from '@ant-design/icons-vue'
import { useAppStore } from '../store/app'
import { fetchAppTasks, fetchAppTaskLog } from '../api/apps'
import { updateSettings } from '../api/settings'

const { state, setTaskCount } = useAppStore()
const open = ref(false)
const tasks = ref([])
const activeTab = ref('running')
const expandedKey = ref('')
const logText = ref('')
const logLoading = ref(false)
let pollTimer = null

const runningTasks = computed(() =>
  tasks.value.filter((t) => t.status === 'running' || t.status === 'pending')
)
const doneTasks = computed(() =>
  tasks.value.filter((t) => t.status === 'success' || t.status === 'failed')
)
const shownTasks = computed(() => activeTab.value === 'running' ? runningTasks.value : doneTasks.value)

function toggleCollapsed() {
  state.collapsed = !state.collapsed
}

function toggleDark() {
  state.dark = !state.dark
  updateSettings({ theme: state.dark ? 'dark' : 'light' }).catch(() => {})
}

function onDocClick(e) {
  if (open.value && !e.target.closest?.('.task-entry')) open.value = false
}
function onKeydown(e) {
  if (e.key === 'Escape') open.value = false
}

async function loadTasks() {
  try {
    tasks.value = (await fetchAppTasks()) || []
    setTaskCount(runningTasks.value.length)
  } catch (_) {
    // 顶栏轮询静默失败，避免打扰操作
  }
}

function togglePanel() {
  open.value = !open.value
  if (open.value) {
    loadTasks().then(() => {
      if (!runningTasks.value.length && doneTasks.value.length) activeTab.value = 'done'
    })
  }
}

function switchTab(tab) {
  activeTab.value = tab
  expandedKey.value = ''
}

async function toggleLog(key) {
  if (expandedKey.value === key) {
    expandedKey.value = ''
    return
  }
  expandedKey.value = key
  logLoading.value = true
  logText.value = ''
  try {
    const res = await fetchAppTaskLog(key)
    logText.value = res?.log || '暂无安装日志'
  } catch (e) {
    logText.value = '加载日志失败：' + (e.message || '')
  } finally {
    logLoading.value = false
  }
}

function actionLabel(action) {
  return { install: '安装', uninstall: '卸载', service: '服务操作' }[action] || action
}
function statusLabel(status) {
  return { pending: '等待', running: '进行中', success: '已完成', failed: '失败' }[status] || status
}
function fmtTime(ms) {
  if (!ms) return ''
  return new Date(ms).toLocaleString('zh-CN', { hour12: false })
}

onMounted(() => {
  loadTasks()
  pollTimer = setInterval(loadTasks, 3000)
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKeydown)
})
onUnmounted(() => {
  clearInterval(pollTimer)
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKeydown)
})
</script>

<template>
  <header class="topbar">
    <button class="topbar-btn icon-only" title="折叠导航" @click="toggleCollapsed">
      <MenuOutlined />
    </button>

    <div class="topbar-actions">
      <span class="topbar-meta">公网 · 127.0.0.1</span>
      <div class="task-entry">
        <button
          class="topbar-btn task-trigger"
          :class="{ 'has-running': runningTasks.length > 0 }"
          title="任务中心"
          @click.stop="togglePanel"
        >
          <BellOutlined />
          <span>当前任务 ({{ state.taskCount }})</span>
        </button>

        <div v-if="open" class="task-popover">
          <div class="task-pop-head">
            <span class="task-pop-title">任务列表</span>
            <button class="task-pop-close" title="关闭" @click="open = false"><CloseOutlined /></button>
          </div>
          <div class="task-pop-tabs">
            <button :class="{ active: activeTab === 'running' }" @click="switchTab('running')">
              正在处理 ({{ runningTasks.length }})
            </button>
            <button :class="{ active: activeTab === 'done' }" @click="switchTab('done')">
              已完成 ({{ doneTasks.length }})
            </button>
          </div>
          <div class="task-pop-body">
            <div v-if="!shownTasks.length" class="task-pop-empty">
              {{ activeTab === 'running' ? '暂无进行中的任务' : '暂无已完成任务' }}
            </div>
            <div v-for="(t, idx) in shownTasks" :key="t.id" class="task-item">
              <div class="task-item-top">
                <span class="task-index">{{ idx + 1 }}</span>
                <span class="task-name">{{ actionLabel(t.action) }} [{{ t.name }}]</span>
                <span class="task-status" :class="'st-' + t.status">{{ statusLabel(t.status) }}</span>
              </div>
              <div class="task-msg" :class="{ 'msg-failed': t.status === 'failed' }">{{ t.message }}</div>
              <div class="task-item-foot">
                <span class="task-time">{{ fmtTime(t.createdAt) }}</span>
                <button class="task-log-btn" @click="toggleLog(t.key)">
                  <UpOutlined v-if="expandedKey === t.key" />
                  <DownOutlined v-else />
                  <span>{{ expandedKey === t.key ? '收起日志' : '查看日志' }}</span>
                </button>
              </div>
              <pre v-if="expandedKey === t.key" class="task-log">{{ logLoading ? '加载中…' : logText }}</pre>
            </div>
          </div>
          <div class="task-pop-foot">关闭浮层不影响后台任务执行</div>
        </div>
      </div>
      <button class="topbar-btn icon-only" :title="state.dark ? '切换浅色' : '切换深色'" @click="toggleDark">
        <BgColorsOutlined />
      </button>
      <button class="topbar-btn icon-only" title="刷新" @click="loadTasks">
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
  position: relative;
  z-index: 30;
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

.task-entry { position: relative; }
.task-trigger.has-running { color: var(--p-primary); }
.task-popover {
  position: absolute; top: calc(100% + 10px); right: 0;
  width: 420px; max-width: calc(100vw - 24px);
  background: var(--p-surface); color: var(--p-text);
  border: 1px solid var(--p-border-strong); border-radius: 10px;
  box-shadow: 0 16px 42px rgba(0, 0, 0, .28);
  z-index: 60; overflow: hidden; font-size: 13px;
}
.task-pop-head {
  display: flex; align-items: center; justify-content: space-between;
  padding: 10px 14px; border-bottom: 1px solid var(--p-border);
}
.task-pop-title { font-size: 14px; font-weight: 600; }
.task-pop-close {
  border: 0; background: transparent; color: var(--p-text-muted);
  cursor: pointer; padding: 2px 4px; border-radius: 4px;
}
.task-pop-close:hover { color: var(--p-text); background: var(--p-surface-hover); }
.task-pop-tabs { display: flex; gap: 4px; padding: 8px 12px 0; border-bottom: 1px solid var(--p-border); }
.task-pop-tabs button {
  border: 0; background: transparent; cursor: pointer;
  padding: 6px 12px 8px; color: var(--p-text-secondary);
  font-size: 13px; border-bottom: 2px solid transparent;
}
.task-pop-tabs button.active { color: var(--p-primary); border-bottom-color: var(--p-primary); font-weight: 500; }
.task-pop-body { max-height: 380px; overflow-y: auto; padding: 8px 12px; }
.task-pop-empty { padding: 30px 0; text-align: center; color: var(--p-text-muted); }
.task-item { padding: 9px 4px; border-bottom: 1px solid var(--p-border); }
.task-item:last-child { border-bottom: 0; }
.task-item-top { display: flex; align-items: center; gap: 8px; }
.task-index {
  display: inline-flex; align-items: center; justify-content: center;
  min-width: 18px; height: 18px; padding: 0 5px; border-radius: 4px;
  background: var(--p-surface-hover); color: var(--p-text-muted); font-size: 11px;
}
.task-name { flex: 1; font-weight: 500; color: var(--p-text); }
.task-status {
  display: inline-flex; align-items: center; height: 19px; padding: 0 7px;
  border-radius: 4px; font-size: 11px; white-space: nowrap;
}
.st-running, .st-pending {
  color: var(--p-primary); background: color-mix(in srgb, var(--p-primary) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--p-primary) 32%, transparent);
}
.st-success {
  color: var(--p-success); background: color-mix(in srgb, var(--p-success) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--p-success) 32%, transparent);
}
.st-failed {
  color: var(--p-danger); background: color-mix(in srgb, var(--p-danger) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--p-danger) 32%, transparent);
}
.task-msg {
  margin: 5px 0 4px 26px; color: var(--p-text-secondary);
  line-height: 1.5; word-break: break-word;
}
.task-msg.msg-failed { color: var(--p-danger); }
.task-item-foot {
  display: flex; align-items: center; justify-content: space-between;
  margin-left: 26px; color: var(--p-text-muted); font-size: 11px;
}
.task-log-btn {
  display: inline-flex; align-items: center; gap: 4px;
  border: 0; background: transparent; color: var(--p-primary);
  font-size: 11px; cursor: pointer; padding: 2px 4px;
}
.task-log {
  margin: 6px 0 0 26px; padding: 8px 10px; max-height: 180px; overflow: auto;
  border-radius: 6px; background: var(--p-surface-hover); color: var(--p-text-secondary);
  border: 1px solid var(--p-border); font-size: 11px; line-height: 1.55;
  white-space: pre-wrap; word-break: break-all;
}
.task-pop-foot {
  padding: 7px 14px; border-top: 1px solid var(--p-border);
  color: var(--p-text-muted); font-size: 11px; text-align: center;
}
@media (width <= 900px) { .topbar-meta { display: none; } }
</style>
