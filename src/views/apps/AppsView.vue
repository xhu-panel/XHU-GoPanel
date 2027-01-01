<script setup>
import { computed, h, onMounted, onUnmounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  CloudServerOutlined, HddOutlined, DatabaseOutlined, LineChartOutlined,
  BarChartOutlined, FileTextOutlined, FileOutlined, CoffeeOutlined,
  RiseOutlined, PlayCircleOutlined, ContainerOutlined, UploadOutlined,
  SwapOutlined, InfoCircleOutlined, SearchOutlined, ReloadOutlined,
  AppstoreOutlined, UnorderedListOutlined, SafetyCertificateOutlined
} from '@ant-design/icons-vue'
import {
  fetchAppCategories, fetchApps, refreshApps, fetchAppTasks, fetchAppTaskLog,
  installApp, uninstallApp, operateAppService
} from '../../api/apps'

const iconMap = {
  Cpu: CloudServerOutlined,
  Guide: HddOutlined,
  Coin: DatabaseOutlined,
  DataLine: LineChartOutlined,
  DataAnalysis: BarChartOutlined,
  Document: FileTextOutlined,
  Files: FileOutlined,
  Coffee: CoffeeOutlined,
  TrendCharts: RiseOutlined,
  VideoPlay: PlayCircleOutlined,
  Box: ContainerOutlined,
  Upload: UploadOutlined,
  Switch: SwapOutlined,
  SafetyCertificate: SafetyCertificateOutlined
}

const categories = ref([])
const apps = ref([])
const activeTab = ref('all')
const keyword = ref('')
const loading = ref(false)
const viewMode = ref(localStorage.getItem('apps_view_mode') === 'table' ? 'table' : 'card')
const versionDialog = reactive({ open: false, app: null, version: '' })
const runningKeys = ref([])
let pollTimer = null

function isRunning(key) {
  return runningKeys.value.includes(key)
}

async function syncTasks() {
  try {
    const list = await fetchAppTasks()
    runningKeys.value = (list || []).filter((t) => t.status === 'running').map((t) => t.key)
    return list || []
  } catch (_) {
    return []
  }
}

function showErrorDialog(title, detail, appKey) {
  Modal.error({
    title,
    width: 680,
    okText: '知道了',
    content: h('div', { class: 'task-error-box' }, [
      h('pre', { class: 'task-error-text' }, detail || '未知错误，请查看任务日志'),
      appKey ? h('a-button', {
        type: 'link',
        size: 'small',
        style: 'padding-left:0;margin-top:8px',
        onClick: () => showLogDialog(appKey)
      }, () => '查看完整安装日志') : null
    ])
  })
}

async function showLogDialog(appKey) {
  try {
    const res = await fetchAppTaskLog(appKey)
    Modal.info({
      title: '安装日志',
      width: 760,
      okText: '关闭',
      content: h('pre', { class: 'task-error-text task-log-full' }, res?.log || '暂无日志')
    })
  } catch (e) {
    message.error('加载日志失败：' + (e.message || ''))
  }
}

function watchTask(key, label) {
  clearInterval(pollTimer)
  let tries = 0
  let done = false
  const tick = async () => {
    tries += 1
    const list = await syncTasks()
    const latest = (list || []).find((t) => t.key === key)
    if (!isRunning(key) || tries >= 150) {
      clearInterval(pollTimer)
      if (done) return
      done = true
      if (latest?.status === 'success') message.success(`${label}：${latest.message}`)
      else if (latest?.status === 'failed') showErrorDialog(`${label}失败`, latest.message, key)
      else if (tries >= 150) message.warning(`${label}仍在执行，请稍后点击刷新查看结果`)
      await loadAll(true)
    }
  }
  tick()
  pollTimer = setInterval(tick, 2000)
}

onUnmounted(() => clearInterval(pollTimer))

const tableColumns = [
  { title: '应用', key: 'name', width: 280 },
  { title: '分类', key: 'category', width: 140 },
  { title: '版本', key: 'version', width: 210, ellipsis: true },
  { title: '安装状态', key: 'status', width: 120 },
  { title: '运行状态', key: 'running', width: 120 },
  { title: '说明', key: 'remarks', ellipsis: true },
  { title: '操作', key: 'action', width: 290, fixed: 'right' }
]

function setViewMode(mode) {
  viewMode.value = mode
  localStorage.setItem('apps_view_mode', mode)
}

const installedCount = computed(() => apps.value.filter((a) => a.status === 'installed').length)
const tabs = computed(() => [
  { key: 'all', label: '全部' },
  ...categories.value.map((c) => ({ key: c.key, label: c.label })),
  { key: 'installed', label: '已安装', count: installedCount.value }
])

function categoryLabel(key) {
  return categories.value.find((c) => c.key === key)?.label || key
}

const filteredApps = computed(() => {
  let list = apps.value
  if (activeTab.value === 'installed') list = list.filter((a) => a.status === 'installed')
  else if (activeTab.value !== 'all') list = list.filter((a) => a.category === activeTab.value)
  const kw = keyword.value.trim().toLowerCase()
  if (kw) {
    list = list.filter((a) =>
      a.name.toLowerCase().includes(kw) ||
      (a.description || '').toLowerCase().includes(kw) ||
      categoryLabel(a.category).toLowerCase().includes(kw)
    )
  }
  return list
})

async function loadAll(refresh = false) {
  loading.value = true
  try {
    const [cats, list] = await Promise.all([
      categories.value.length ? Promise.resolve(categories.value) : fetchAppCategories(),
      refresh ? refreshApps() : fetchApps(),
      syncTasks()
    ])
    categories.value = cats
    apps.value = list || []
  } catch (e) {
    message.error(e.message || '加载应用列表失败')
  } finally {
    loading.value = false
  }
}

function onInstall(app, version) {
  if (!app.installer_supported) {
    showErrorDialog(`${app.name} 暂不支持一键安装`, '该应用需要第三方软件源或手动编译安装，请通过 SSH / Web 终端使用系统包管理器安装。')
    return
  }
  if (app.select_version && app.versions?.length && !version) {
    versionDialog.app = app
    versionDialog.version = app.version_default || app.versions[0]
    versionDialog.open = true
    return
  }
  Modal.confirm({
    title: `安装 ${app.name}${version ? ` ${version}` : ''}`,
    content: app.remarks || '确认开始安装该应用？',
    okText: '确认安装',
    cancelText: '取消',
    onOk: async () => {
      try {
        await installApp(app.key, version)
        message.info(`${app.name} 安装已开始，可在顶栏「当前任务」查看进度与日志…`)
        await loadAll(true)
        watchTask(app.key, `安装 ${app.name}`)
      } catch (e) {
        showErrorDialog(`提交安装 ${app.name} 失败`, e.message || '未知错误', app.key)
      }
    }
  })
}

function confirmVersion() {
  const app = versionDialog.app
  const version = versionDialog.version
  versionDialog.open = false
  onInstall(app, version)
}

function onService(app, action) {
  if (!app.installer_supported) {
    showErrorDialog(`${app.name} 暂不支持一键管理`, '该应用的服务请在 Web 终端中手动管理。')
    return
  }
  const labels = { stop: '停止', restart: '重启', start: '启动' }
  operateAppService(app.key, action)
    .then(async () => {
      message.info(`${app.name} ${labels[action] || action}中…`)
      await loadAll(true)
      watchTask(app.key, `${labels[action] || action} ${app.name}`)
    })
    .catch((e) => showErrorDialog(`${labels[action] || action} ${app.name} 失败`, e.message || '未知错误', app.key))
}

function onUninstall(app) {
  if (!app.installer_supported) {
    showErrorDialog(`${app.name} 暂不支持一键卸载`, '该应用请通过系统包管理器手动卸载。')
    return
  }
  Modal.confirm({
    title: `卸载 ${app.name}`,
    content: '卸载会移除相关软件包，确认继续？',
    okText: '确认卸载',
    okButtonProps: { danger: true },
    cancelText: '取消',
    onOk: async () => {
      try {
        await uninstallApp(app.key)
        message.info(`${app.name} 卸载已开始，正在后台执行…`)
        await loadAll(true)
        watchTask(app.key, `卸载 ${app.name}`)
      } catch (e) {
        showErrorDialog(`提交卸载 ${app.name} 失败`, e.message || '未知错误', app.key)
      }
    }
  })
}

onMounted(() => loadAll())
</script>

<template>
  <div class="apps-page">
    <div class="apps-toolbar">
      <div class="apps-tabs">
        <button
          v-for="tab in tabs"
          :key="tab.key"
          class="apps-tab"
          :class="{ active: activeTab === tab.key }"
          @click="activeTab = tab.key"
        >
          <span>{{ tab.label }}</span>
          <span v-if="tab.count !== undefined" class="tab-count">{{ tab.count }}</span>
        </button>
      </div>
      <div class="apps-tools">
        <a-input v-model:value="keyword" class="apps-search" allow-clear placeholder="搜索当前分类下的应用">
          <template #prefix><SearchOutlined class="search-icon" /></template>
        </a-input>
        <a-button class="apps-refresh" :loading="loading" @click="loadAll(true)">
          <template #icon><ReloadOutlined /></template>
        </a-button>
        <div class="view-switch" role="group" aria-label="视图切换">
          <button
            class="view-btn"
            :class="{ active: viewMode === 'card' }"
            title="卡片视图"
            @click="setViewMode('card')"
          ><AppstoreOutlined /><span>卡片</span></button>
          <button
            class="view-btn"
            :class="{ active: viewMode === 'table' }"
            title="列表视图"
            @click="setViewMode('table')"
          ><UnorderedListOutlined /><span>列表</span></button>
        </div>
      </div>
    </div>

    <div v-if="loading && !apps.length" class="apps-loading">正在加载应用列表…</div>
    <div v-else-if="!filteredApps.length" class="apps-empty">没有找到匹配的应用</div>

    <div v-else-if="viewMode === 'card'" class="apps-grid">
      <div v-for="app in filteredApps" :key="app.key" class="app-card p-box">
        <div class="app-head">
          <div class="app-icon" :style="{ background: app.color || '#409EFF' }">
            <component :is="iconMap[app.icon] || CloudServerOutlined" />
          </div>
          <div class="app-title">
            <span class="app-name">{{ app.name }}</span>
            <span class="app-status" :class="app.status === 'installed' ? 'st-ok' : 'st-idle'">
              {{ app.status === 'installed' ? '已安装' : '未安装' }}
            </span>
          </div>
        </div>

        <div class="app-desc" :title="app.description">{{ app.description }}</div>

        <div class="app-meta">
          <span class="cat-tag">{{ categoryLabel(app.category) }}</span>
        </div>

        <div class="app-actions">
          <span v-if="isRunning(app.key)" class="run-state run-busy">执行中…</span>
          <template v-else-if="app.status === 'installed'">
            <span class="run-state" :class="app.running ? 'run-on' : 'run-off'">
              {{ app.running ? '运行中' : '已停止' }}
            </span>
            <button class="app-btn" @click="onService(app, app.running ? 'stop' : 'start')">
              {{ app.running ? '停止' : '启动' }}
            </button>
            <button class="app-btn" @click="onService(app, 'restart')">重启</button>
            <button class="app-btn btn-danger" @click="onUninstall(app)">卸载</button>
          </template>
          <button
            v-else
            class="app-btn"
            :class="app.installer_supported ? 'btn-install' : 'btn-unsupported'"
            :title="app.installer_supported ? '' : '需第三方源或手动安装，点击查看说明'"
            @click="onInstall(app)"
          >{{ app.installer_supported ? '一键安装' : '暂不支持' }}</button>
        </div>

        <div class="app-remarks" :title="app.remarks">
          <InfoCircleOutlined />
          <span>{{ app.remarks }}</span>
        </div>
      </div>
    </div>

    <div v-else class="p-box apps-table-box">
      <a-table
        class="apps-table"
        :columns="tableColumns"
        :data-source="filteredApps"
        :loading="loading"
        :pagination="{
          pageSize: 15,
          showSizeChanger: true,
          pageSizeOptions: ['15', '30', '50'],
          showTotal: (total) => `共 ${total} 个应用`
        }"
        :scroll="{ x: 1120 }"
        row-key="key"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <div class="table-app">
              <span class="table-app-icon" :style="{ background: record.color || '#409EFF' }">
                <component :is="iconMap[record.icon] || CloudServerOutlined" />
              </span>
              <span class="table-app-name">{{ record.name }}</span>
            </div>
          </template>
          <template v-else-if="column.key === 'category'">
            <span class="cat-tag">{{ categoryLabel(record.category) }}</span>
          </template>
          <template v-else-if="column.key === 'version'">
            <span class="p-muted table-version" :title="record.version || ''">{{ record.version || '—' }}</span>
          </template>
          <template v-else-if="column.key === 'status'">
            <span class="app-status" :class="record.status === 'installed' ? 'st-ok' : 'st-idle'">
              {{ record.status === 'installed' ? '已安装' : '未安装' }}
            </span>
          </template>
          <template v-else-if="column.key === 'running'">
            <span v-if="record.status === 'installed'" class="run-state" :class="record.running ? 'run-on' : 'run-off'">
              {{ record.running ? '运行中' : '已停止' }}
            </span>
            <span v-else class="p-muted">—</span>
          </template>
          <template v-else-if="column.key === 'remarks'">
            <span class="p-muted table-remarks" :title="record.remarks">{{ record.remarks }}</span>
          </template>
          <template v-else-if="column.key === 'action'">
            <div class="app-actions">
              <span v-if="isRunning(record.key)" class="run-state run-busy">执行中…</span>
              <template v-else-if="record.status === 'installed'">
                <button class="app-btn" @click="onService(record, record.running ? 'stop' : 'start')">
                  {{ record.running ? '停止' : '启动' }}
                </button>
                <button class="app-btn" @click="onService(record, 'restart')">重启</button>
                <button class="app-btn btn-danger" @click="onUninstall(record)">卸载</button>
              </template>
              <button
                v-else
                class="app-btn"
                :class="record.installer_supported ? 'btn-install' : 'btn-unsupported'"
                :title="record.installer_supported ? '' : '需第三方源或手动安装，点击查看说明'"
                @click="onInstall(record)"
              >{{ record.installer_supported ? '一键安装' : '暂不支持' }}</button>
            </div>
          </template>
        </template>
        <template #emptyText>
          <a-empty description="没有找到匹配的应用" />
        </template>
      </a-table>
    </div>

    <a-modal
      v-model:open="versionDialog.open"
      :title="`选择 ${versionDialog.app?.name || ''} 版本`"
      ok-text="下一步"
      cancel-text="取消"
      @ok="confirmVersion"
    >
      <a-radio-group v-model:value="versionDialog.version" class="version-list">
        <a-radio v-for="v in versionDialog.app?.versions || []" :key="v" :value="v">版本 {{ v }}</a-radio>
      </a-radio-group>
    </a-modal>
  </div>
</template>

<style scoped>
.apps-page { display: flex; flex-direction: column; gap: 14px; }
.apps-toolbar {
  display: flex; align-items: center; justify-content: space-between;
  flex-wrap: wrap; gap: 10px 16px;
}
.apps-tabs { display: flex; align-items: center; flex-wrap: wrap; gap: 4px; }
.apps-tab {
  display: inline-flex; align-items: center; gap: 5px;
  background: transparent; border: 0; cursor: pointer;
  height: 34px; padding: 0 12px; border-radius: var(--p-radius);
  color: var(--p-text-secondary); font-size: 14px;
  transition: color .15s, background .15s;
}
.apps-tab:hover { color: var(--p-primary); background: var(--p-surface-hover); }
.apps-tab.active { color: var(--p-primary); font-weight: 500; background: var(--p-surface-hover); }
.tab-count {
  display: inline-flex; align-items: center; justify-content: center;
  min-width: 18px; height: 18px; padding: 0 5px; border-radius: 9px;
  font-size: 11px; background: var(--p-success); color: #fff;
}
.apps-tools { display: flex; align-items: center; gap: 8px; }
.apps-search { width: 240px; }
.apps-search :deep(.ant-input-affix-wrapper) { height: 32px; border-radius: 8px; }
.search-icon { color: var(--p-text-muted); margin-right: 6px; }
.apps-refresh { height: 32px; width: 32px; padding: 0; }
.view-switch {
  display: inline-flex; align-items: center; height: 32px; padding: 2px;
  border-radius: 8px; border: 1px solid var(--p-border-strong);
  background: var(--p-surface);
}
.view-btn {
  display: inline-flex; align-items: center; gap: 5px;
  height: 26px; padding: 0 10px; border: 0; border-radius: 6px;
  background: transparent; color: var(--p-text-secondary);
  font-size: 12px; cursor: pointer; transition: color .15s, background .15s;
}
.view-btn:hover { color: var(--p-primary); }
.view-btn.active { color: #fff; background: var(--p-nav-active); }

.apps-table-box { overflow: hidden; }
.apps-table :deep(.ant-table-wrapper .ant-table .ant-table-thead > tr > th) {
  font-size: 13px; font-weight: 500; color: var(--p-text-secondary);
  background: transparent; border-bottom: 1px solid var(--p-border);
  padding: 13px 16px;
}
.apps-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr > td) {
  font-size: 14px; padding: 15px 16px; border-bottom: 1px solid var(--p-border);
}
.apps-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr:hover > td) {
  background: var(--p-surface-hover);
}
.apps-table :deep(.ant-table-wrapper),
.apps-table :deep(.ant-spin-nested-loading),
.apps-table :deep(.ant-spin-container) { background: transparent; }
.apps-table :deep(.ant-pagination) { margin: 20px 16px; }
.table-app { display: flex; align-items: center; gap: 12px; }
.table-app-icon {
  width: 34px; height: 34px; flex: 0 0 34px; border-radius: 8px;
  display: inline-flex; align-items: center; justify-content: center;
  color: #fff; font-size: 18px;
}
.table-app-name { font-weight: 500; color: var(--p-text); }
.table-version, .table-remarks {
  display: block; max-width: 100%; font-size: 13px;
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
.apps-table .app-status, .apps-table .run-state,
.apps-table .cat-tag { height: 22px; padding: 0 9px; font-size: 12px; }
.apps-table .app-btn { height: 30px; padding: 0 12px; font-size: 12px; }
.apps-table .app-actions { gap: 10px; min-height: 30px; }

.apps-grid {
  display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 14px;
}
.app-card {
  padding: 14px; border-radius: 10px;
  display: flex; flex-direction: column; gap: 8px;
  transition: box-shadow .15s, border-color .15s;
}
.app-card:hover { border-color: var(--p-border-strong); box-shadow: 0 4px 14px #00000012; }
.app-head { display: flex; align-items: center; gap: 10px; min-height: 40px; }
.app-icon {
  width: 40px; height: 40px; flex: 0 0 40px; border-radius: 10px;
  display: flex; align-items: center; justify-content: center;
  color: #fff; font-size: 22px;
}
.app-title { display: flex; flex-direction: column; gap: 2px; min-width: 0; }
.app-name {
  font-size: 14px; font-weight: 600; color: var(--p-text);
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
.app-status, .run-state {
  display: inline-flex; align-items: center; align-self: flex-start;
  height: 18px; padding: 0 6px; border-radius: 4px; font-size: 11px; line-height: 1;
}
.st-ok { color: var(--p-success); background: color-mix(in srgb, var(--p-success) 12%, transparent); border: 1px solid color-mix(in srgb, var(--p-success) 32%, transparent); }
.st-idle { color: var(--p-text-secondary); background: var(--p-surface-hover); border: 1px solid var(--p-border); }
.app-desc {
  font-size: 12px; color: var(--p-text-secondary); line-height: 1.5;
  white-space: nowrap; overflow: hidden; text-overflow: ellipsis;
}
.app-meta { display: flex; align-items: center; gap: 6px; min-height: 17px; }
.cat-tag {
  display: inline-flex; align-items: center; height: 17px; padding: 0 6px;
  border-radius: 4px; font-size: 11px;
  color: var(--p-primary); background: color-mix(in srgb, var(--p-primary) 10%, transparent);
}
.app-actions { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; min-height: 26px; }
.run-on { color: var(--p-success); background: color-mix(in srgb, var(--p-success) 12%, transparent); border: 1px solid color-mix(in srgb, var(--p-success) 32%, transparent); }
.run-off { color: var(--p-text-secondary); background: var(--p-surface-hover); border: 1px solid var(--p-border); }
.run-busy { color: var(--p-primary); background: color-mix(in srgb, var(--p-primary) 12%, transparent); border: 1px solid color-mix(in srgb, var(--p-primary) 32%, transparent); }
.app-btn {
  height: 24px; padding: 0 9px; border-radius: 4px; cursor: pointer;
  border: 1px solid var(--p-border-strong); background: var(--p-surface);
  color: var(--p-text-secondary); font-size: 12px; line-height: 1;
  transition: color .15s, border-color .15s, background .15s;
}
.app-btn:hover { color: var(--p-primary); border-color: var(--p-primary); }
.btn-install { background: var(--p-success); border-color: var(--p-success); color: #fff; }
.btn-install:hover { background: var(--p-success); border-color: var(--p-success); opacity: .88; color: #fff; }
.btn-danger:hover { color: var(--p-danger); border-color: var(--p-danger); }
.btn-unsupported { color: var(--p-text-muted); border-style: dashed; }
.btn-unsupported:hover { color: var(--p-text-secondary); border-color: var(--p-border-strong); }
.task-error-box { max-width: 100%; }
.task-error-text {
  max-height: 260px; overflow: auto; margin: 0; padding: 12px;
  border-radius: 6px; font-size: 12px; line-height: 1.6;
  white-space: pre-wrap; word-break: break-word;
  color: var(--p-text); background: var(--p-surface-hover);
  border: 1px solid var(--p-border);
}
.task-log-full { max-height: 420px; }
.app-remarks {
  display: flex; align-items: center; gap: 4px;
  font-size: 11px; color: var(--p-text-muted);
  white-space: nowrap; overflow: hidden;
}
.app-remarks span { overflow: hidden; text-overflow: ellipsis; }
.apps-loading, .apps-empty {
  padding: 60px 0; text-align: center; color: var(--p-text-secondary); font-size: 14px;
}
.version-list { display: flex; flex-direction: column; gap: 10px; padding: 6px 0; }

@media (width <= 1400px) { .apps-grid { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
@media (width <= 1050px) { .apps-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (width <= 700px) { .apps-grid { grid-template-columns: 1fr; } }
</style>
