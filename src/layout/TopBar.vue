<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import {
  BellOutlined, BgColorsOutlined, UserOutlined, ReloadOutlined,
  MenuOutlined, CloseOutlined, CopyOutlined, CheckOutlined
} from '@ant-design/icons-vue'
import { useAppStore } from '../store/app'
import { fetchAppTasks, fetchAppTaskLog } from '../api/apps'
import { updateSettings } from '../api/settings'

const { state, setTaskCount } = useAppStore()
const open = ref(false)
const tasks = ref([])
const selectedKey = ref('')
const logText = ref('')
const logLoading = ref(false)
const copied = ref(false)
let pollTimer = null
let copyTimer = null

const runningTasks = computed(() =>
  tasks.value.filter((t) => t.status === 'running' || t.status === 'pending')
)
const count = computed(() => {
  const all = tasks.value
  return {
    total: all.length,
    done: all.filter((t) => t.status === 'success' || t.status === 'failed').length,
    success: all.filter((t) => t.status === 'success').length,
    failed: all.filter((t) => t.status === 'failed').length,
    interrupted: all.filter((t) => t.status === 'interrupted').length,
    cancelled: all.filter((t) => t.status === 'cancelled').length,
    pending: all.filter((t) => t.status === 'pending').length,
    running: all.filter((t) => t.status === 'running').length
  }
})
// 与列表顺序一致：最老任务为 #1，最新任务为 #N
const taskRows = computed(() =>
  tasks.value.map((t, idx) => ({ ...t, no: tasks.value.length - idx }))
)
const selectedTask = computed(() => taskRows.value.find((t) => t.key === selectedKey.value) || null)

const allPercent = computed(() =>
  count.value.total ? Math.round((count.value.done / count.value.total) * 100) : 0
)
const currentPercent = computed(() => {
  const t = selectedTask.value
  if (!t) return 0
  if (t.status === 'success' || t.status === 'failed') return 100
  return 0
})
const currentPercentText = computed(() => {
  const t = selectedTask.value
  if (!t) return '暂无任务'
  return `${taskTitle(t)} · ${statusLabel(t.status)} ${currentPercent.value}%`
})

function toggleCollapsed() {
  state.collapsed = !state.collapsed
}

function toggleDark() {
  state.dark = !state.dark
  updateSettings({ theme: state.dark ? 'dark' : 'light' }).catch(() => {})
}

function onKeydown(e) {
  if (e.key === 'Escape' && open.value) open.value = false
}

async function loadTasks() {
  try {
    tasks.value = (await fetchAppTasks()) || []
    setTaskCount(runningTasks.value.length)
    if (!selectedKey.value || !tasks.value.some((t) => t.key === selectedKey.value)) {
      const first = runningTasks.value[0] || tasks.value[0]
      if (first) selectTask(first.key)
    } else if (open.value && selectedTask.value?.status === 'running') {
      loadLog(selectedKey.value, true)
    }
  } catch (_) {
    // 顶栏轮询静默失败，避免打扰操作
  }
}

function togglePanel() {
  open.value = !open.value
  if (open.value) loadTasks()
}

function selectTask(key) {
  if (selectedKey.value === key && logText.value) return
  selectedKey.value = key
  loadLog(key)
}

async function loadLog(key, silent = false) {
  if (!key) return
  if (!silent) {
    logLoading.value = true
    logText.value = ''
  }
  try {
    const res = await fetchAppTaskLog(key)
    logText.value = res?.log || '暂无执行日志'
  } catch (e) {
    logText.value = '加载日志失败：' + (e.message || '')
  } finally {
    logLoading.value = false
  }
}

async function copyLog() {
  const text = logText.value || ''
  try {
    await navigator.clipboard.writeText(text)
  } catch (_) {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    document.execCommand('copy')
    document.body.removeChild(ta)
  }
  copied.value = true
  clearTimeout(copyTimer)
  copyTimer = setTimeout(() => { copied.value = false }, 1600)
}

function actionLabel(action) {
  return { install: '安装', uninstall: '卸载', service: '服务操作' }[action] || action
}
function statusLabel(status) {
  return {
    pending: '排队', running: '进行中', success: '成功',
    failed: '失败', interrupted: '已中断', cancelled: '已取消'
  }[status] || status
}
function taskTitle(t) {
  if (!t) return ''
  const ver = t.version ? ' ' + t.version : ''
  return `${actionLabel(t.action)} ${t.name}${ver}`
}
function fmtTime(ms) {
  if (!ms) return '—'
  return new Date(ms).toLocaleString('zh-CN', { hour12: false })
}
function fmtShortTime(ms) {
  if (!ms) return '—'
  const d = new Date(ms)
  const p = (n) => String(n).padStart(2, '0')
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}
function fmtDuration(ms) {
  if (!ms || ms < 0) return '—'
  const sec = Math.floor(ms / 1000)
  if (sec < 60) return `${sec} 秒`
  const min = Math.floor(sec / 60)
  const rest = sec % 60
  if (min < 60) return `${min} 分 ${rest} 秒`
  return `${Math.floor(min / 60)} 小时 ${min % 60} 分 ${rest} 秒`
}
function taskDuration(t) {
  if (!t) return '—'
  const start = t.started_at || t.startedAt || t.created_at || t.createdAt
  const end = t.finished_at || t.finishedAt || (t.status === 'running' ? Date.now() : 0)
  return start && end ? fmtDuration(end - start) : '—'
}

onMounted(() => {
  loadTasks()
  pollTimer = setInterval(loadTasks, 3000)
  document.addEventListener('keydown', onKeydown)
})
onUnmounted(() => {
  clearInterval(pollTimer)
  clearTimeout(copyTimer)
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
      <button
        class="topbar-btn task-trigger"
        :class="{ 'has-running': runningTasks.length > 0 }"
        title="任务中心"
        @click="togglePanel"
      >
        <BellOutlined />
        <span>当前任务 ({{ state.taskCount }})</span>
      </button>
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

    <!-- 任务中心窗口：顶部统计 + 双进度条 + 左侧任务列表 + 右侧详情与日志 -->
    <div v-if="open" class="task-modal-mask" @click.self="open = false">
      <div class="task-modal">
        <div class="task-modal-head">
          <span class="task-modal-title">任务</span>
          <button class="task-modal-close" title="关闭" @click="open = false"><CloseOutlined /></button>
        </div>

        <div class="task-modal-body">
          <!-- 统计与双进度条 -->
          <div class="task-overview">
            <div class="task-summary">
              <span>共 <b>{{ count.total }}</b> 个任务</span>
              <span>已完成 <b>{{ count.done }}</b></span>
              <span>成功 <b>{{ count.success }}</b></span>
              <span>失败 <b class="num-danger">{{ count.failed }}</b></span>
              <span>已中断 <b>{{ count.interrupted }}</b></span>
              <span>已取消 <b>{{ count.cancelled }}</b></span>
              <span>排队 <b>{{ count.pending }}</b></span>
              <span>进行中 <b class="num-primary">{{ count.running }}</b></span>
            </div>
            <div class="task-progress-grid">
              <div class="task-progress-cell">
                <div class="task-progress-head">
                  <span>全部任务</span>
                  <span class="task-progress-pct">{{ allPercent }}%</span>
                </div>
                <div class="task-track">
                  <div class="task-fill" :style="{ width: allPercent + '%' }"></div>
                </div>
              </div>
              <div class="task-progress-cell">
                <div class="task-progress-head">
                  <span>当前任务</span>
                  <span class="task-progress-pct">{{ currentPercentText }}</span>
                </div>
                <div class="task-track">
                  <div
                    class="task-fill"
                    :class="{ 'fill-failed': selectedTask?.status === 'failed', 'fill-running': selectedTask?.status === 'running' || selectedTask?.status === 'pending' }"
                    :style="{ width: currentPercent + '%' }"
                  ></div>
                </div>
              </div>
            </div>
          </div>

          <!-- 左右分栏 -->
          <div class="task-split">
            <aside class="task-list">
              <div v-if="!taskRows.length" class="task-list-empty">暂无任务</div>
              <button
                v-for="t in taskRows"
                :key="t.key"
                class="task-list-item"
                :class="{ selected: selectedKey === t.key }"
                @click="selectTask(t.key)"
              >
                <div class="task-list-line">
                  <span class="task-source">软件商店</span>
                  <span class="task-list-name">{{ taskTitle(t) }}</span>
                  <span class="task-status" :class="'st-' + t.status">{{ statusLabel(t.status) }}</span>
                </div>
                <div class="task-list-sub">#{{ t.no }} · {{ fmtShortTime(t.created_at || t.createdAt) }}</div>
              </button>
            </aside>

            <section class="task-detail">
              <template v-if="selectedTask">
                <div class="task-detail-head">
                  <span class="task-detail-title">{{ taskTitle(selectedTask) }}</span>
                  <span class="task-status" :class="'st-' + selectedTask.status">{{ statusLabel(selectedTask.status) }}</span>
                </div>

                <div class="task-info-grid">
                  <div class="task-info-item"><span class="task-info-label">来源</span><span class="task-info-value">软件商店</span></div>
                  <div class="task-info-item"><span class="task-info-label">编号</span><span class="task-info-value">#{{ selectedTask.no }}</span></div>
                  <div class="task-info-item"><span class="task-info-label">进度</span><span class="task-info-value">{{ currentPercent }}%</span></div>
                  <div class="task-info-item"><span class="task-info-label">开始</span><span class="task-info-value">{{ fmtTime(selectedTask.started_at || selectedTask.startedAt || selectedTask.created_at || selectedTask.createdAt) }}</span></div>
                  <div class="task-info-item"><span class="task-info-label">结束</span><span class="task-info-value">{{ fmtTime(selectedTask.finished_at || selectedTask.finishedAt) }}</span></div>
                  <div class="task-info-item"><span class="task-info-label">耗时</span><span class="task-info-value">{{ taskDuration(selectedTask) }}</span></div>
                  <div class="task-info-item"><span class="task-info-label">操作</span><span class="task-info-value">{{ actionLabel(selectedTask.action) }}</span></div>
                </div>

                <div class="task-log-head">
                  <span>执行日志</span>
                  <button class="task-copy-btn" @click="copyLog">
                    <CheckOutlined v-if="copied" />
                    <CopyOutlined v-else />
                    <span>{{ copied ? '已复制' : '一键复制' }}</span>
                  </button>
                </div>
                <pre class="task-log-box">{{ logLoading ? '加载中…' : logText }}</pre>
              </template>
              <div v-else class="task-detail-empty">暂无任务详情</div>
            </section>
          </div>
        </div>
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
.task-trigger.has-running { color: var(--p-primary); }

/* 任务中心窗口框架 */
.task-modal-mask {
  position: fixed; inset: 0; z-index: 1000;
  background: rgba(15, 23, 42, .45);
  display: flex; align-items: center; justify-content: center;
  padding: 24px;
}
.task-modal {
  width: 980px; max-width: 100%;
  height: 640px; max-height: calc(100vh - 48px);
  background: var(--p-surface); color: var(--p-text);
  border: 1px solid var(--p-border);
  border-radius: 14px;
  box-shadow: 0 24px 64px rgba(15, 23, 42, .28);
  display: flex; flex-direction: column;
  overflow: hidden; font-size: 14px;
}
.task-modal-head {
  flex: 0 0 auto;
  display: flex; align-items: center; justify-content: space-between;
  padding: 12px 20px; border-bottom: 1px solid var(--p-border);
}
.task-modal-title { font-size: 16px; font-weight: 600; }
.task-modal-close {
  border: 0; background: transparent; color: var(--p-text-muted);
  cursor: pointer; padding: 4px 6px; border-radius: 6px; font-size: 16px;
}
.task-modal-close:hover { color: var(--p-text); background: var(--p-surface-hover); }
.task-modal-body {
  flex: 1; min-height: 0;
  display: flex; flex-direction: column;
  padding: 14px 18px 18px; gap: 12px;
}
.task-overview {
  flex: 0 0 auto;
  background: var(--p-surface-hover);
  border: 1px solid var(--p-border);
  border-radius: 8px;
}
.task-summary {
  display: flex; flex-wrap: wrap; align-items: center; gap: 18px;
  padding: 12px 16px;
  border-bottom: 1px solid var(--p-border);
  color: var(--p-text-secondary); font-size: 13px;
}
.task-summary b { color: var(--p-text); font-weight: 600; margin-left: 3px; }
.task-summary b.num-danger { color: var(--p-danger); }
.task-summary b.num-primary { color: var(--p-primary); }
.task-progress-grid {
  display: grid; grid-template-columns: 1fr 1fr; gap: 18px;
  padding: 12px 16px 14px;
}
.task-progress-head {
  display: flex; align-items: center; justify-content: space-between; gap: 12px;
  margin-bottom: 8px; color: var(--p-text); font-size: 13px;
}
.task-progress-pct { color: var(--p-text-secondary); font-size: 12px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.task-track {
  height: 8px; border-radius: 6px; overflow: hidden;
  background: color-mix(in srgb, var(--p-border-strong) 55%, transparent);
}
.task-fill {
  height: 100%; border-radius: 6px;
  background: var(--p-success);
  transition: width .25s ease;
}
.task-fill.fill-failed { background: var(--p-danger); }
.task-fill.fill-running {
  background: repeating-linear-gradient(45deg, var(--p-primary), var(--p-primary) 10px, var(--p-primary-hover) 10px, var(--p-primary-hover) 20px);
  background-size: 28px 28px;
  animation: task-stripe 1s linear infinite;
  min-width: 12%;
}
@keyframes task-stripe { to { background-position: 28px 0; } }

.task-split {
  flex: 1; min-height: 0;
  display: grid; grid-template-columns: 300px 1fr;
  border: 1px solid var(--p-border);
  border-radius: 8px; overflow: hidden;
}
.task-list {
  overflow-y: auto;
  border-right: 1px solid var(--p-border);
  background: var(--p-surface);
}
.task-list-empty { padding: 32px 12px; text-align: center; color: var(--p-text-muted); }
.task-list-item {
  width: 100%; text-align: left;
  border: 0; border-bottom: 1px solid var(--p-border);
  background: transparent; color: var(--p-text);
  padding: 11px 13px; cursor: pointer;
}
.task-list-item:hover { background: var(--p-surface-hover); }
.task-list-item.selected {
  background: color-mix(in srgb, var(--p-primary) 10%, var(--p-surface));
}
.task-list-line { display: flex; align-items: center; gap: 6px; }
.task-source {
  flex: 0 0 auto;
  font-size: 11px; padding: 1px 6px; border-radius: 4px;
  color: var(--p-primary);
  background: color-mix(in srgb, var(--p-primary) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--p-primary) 26%, transparent);
}
.task-list-name {
  flex: 1; min-width: 0; font-weight: 500; font-size: 13px;
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
.task-status {
  flex: 0 0 auto; font-size: 12px; white-space: nowrap;
  color: var(--p-text-muted);
}
.st-success { color: var(--p-success); }
.st-failed { color: var(--p-danger); }
.st-running, .st-pending { color: var(--p-primary); }
.task-list-sub { margin-top: 5px; padding-left: 2px; font-size: 11px; color: var(--p-text-muted); }

.task-detail {
  min-width: 0; display: flex; flex-direction: column;
  padding: 14px 16px; background: var(--p-surface);
}
.task-detail-empty { margin: auto; color: var(--p-text-muted); }
.task-detail-head {
  display: flex; align-items: center; justify-content: space-between; gap: 12px;
  padding-bottom: 10px; border-bottom: 1px solid var(--p-border);
}
.task-detail-title { font-size: 15px; font-weight: 600; }
.task-info-grid {
  display: grid; grid-template-columns: 1fr 1fr; gap: 8px 20px;
  padding: 12px 0 10px;
}
.task-info-item { display: flex; align-items: baseline; gap: 10px; font-size: 12px; }
.task-info-label { flex: 0 0 40px; color: var(--p-text-muted); }
.task-info-value { color: var(--p-text-secondary); word-break: break-all; }
.task-log-head {
  display: flex; align-items: center; justify-content: space-between;
  padding: 8px 0 6px;
  color: var(--p-text); font-size: 13px; font-weight: 500;
}
.task-copy-btn {
  display: inline-flex; align-items: center; gap: 5px;
  border: 0; background: transparent; color: var(--p-primary);
  font-size: 12px; cursor: pointer; padding: 2px 4px;
}
.task-copy-btn:hover { color: var(--p-primary-hover); }
.task-log-box {
  flex: 1; min-height: 120px; margin: 0; padding: 12px 14px;
  overflow: auto;
  background: var(--p-surface-hover);
  border: 1px solid var(--p-border);
  border-radius: 8px;
  color: var(--p-text-secondary);
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
  font-size: 13px; line-height: 1.85;
  white-space: pre-wrap; word-break: break-word;
}
@media (width <= 900px) {
  .topbar-meta { display: none; }
  .task-modal { height: calc(100vh - 32px); }
  .task-progress-grid { grid-template-columns: 1fr; }
  .task-split { grid-template-columns: 1fr; grid-template-rows: 200px 1fr; }
  .task-list { border-right: 0; border-bottom: 1px solid var(--p-border); }
}
</style>
