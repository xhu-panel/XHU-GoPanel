<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { PlusOutlined, DownOutlined, SearchOutlined, CopyOutlined } from '@ant-design/icons-vue'
import SiteFormModal from './SiteFormModal.vue'
import SiteAdvancedModal from './SiteAdvancedModal.vue'
import DefaultPageModal from './DefaultPageModal.vue'
import SiteConfModal from './SiteConfModal.vue'
import SiteLogsDrawer from './SiteLogsDrawer.vue'
import SiteStatsDrawer from './SiteStatsDrawer.vue'
import SiteSecurityDrawer from './SiteSecurityDrawer.vue'
import {
  batchSites, createSiteBackup, deleteSite, fetchSiteBackups,
  fetchSites, fetchWebServer, restartSite, restoreSiteBackup, toggleSite
} from '../../api/sites'

// 昆仑网站页顶部二级项目分类
const topTabs = [
  { key: 'php', label: 'PHP项目' },
  { key: 'node', label: 'Node.js项目' },
  { key: 'proxy', label: '反向代理' },
  { key: 'go', label: 'Go项目' },
  { key: 'python', label: 'Python项目' },
  { key: 'java', label: 'Java项目' }
]
const categoryOptions = [
  { value: '', label: '所有类别' },
  { value: 'php', label: 'PHP项目' },
  { value: 'node', label: 'Node.js项目' },
  { value: 'proxy', label: '反向代理' },
  { value: 'go', label: 'Go项目' },
  { value: 'python', label: 'Python项目' },
  { value: 'java', label: 'Java项目' },
  { value: 'static', label: '纯静态' }
]
const batchOptions = [
  { value: 'start', label: '批量启动' },
  { value: 'stop', label: '批量停止' },
  { value: 'delete', label: '批量删除' }
]

const columns = [
  { title: '站点名称', dataIndex: 'name', key: 'name', width: 210 },
  { title: '状态', key: 'status', width: 125 },
  { title: '备份/恢复', key: 'backup', width: 120 },
  { title: '快捷操作', key: 'quick', width: 190 },
  { title: '到期时间', key: 'expire', width: 120 },
  { title: 'SSL', key: 'ssl', width: 95 },
  { title: '请求数', key: 'requests', width: 95 },
  { title: 'WAF防火墙', key: 'waf', width: 115 },
  { title: '操作', key: 'action', width: 240, fixed: 'right' }
]

const activeTab = ref('')
const keyword = ref('')
const queryKeyword = ref('')
const loading = ref(false)
const sites = ref([])
const webServer = reactive({ installed: false, name: '', version: '', active: false })
const pagination = reactive({
  current: 1, pageSize: 10, total: 0,
  showSizeChanger: true,
  showTotal: (total) => `共 ${total} 条`
})
const selectedIds = ref([])
const batchAction = ref('start')
const batching = ref(false)

const formOpen = ref(false)
const editingSite = ref(null)
const defaultPageOpen = ref(false)
const advancedOpen = ref(false)
const advancedTab = ref('env')
const activeDrawer = reactive({ type: '', site: null, tab: '' })
const restoreModal = reactive({ open: false, site: null, backups: [], file: '', loading: false })

const canManage = computed(() => webServer.installed)

function onTopTab(key) {
  activeTab.value = activeTab.value === key ? '' : key
  pagination.current = 1
  load()
}
function onCategoryChange(val) {
  activeTab.value = val
  pagination.current = 1
  load()
}
function onSearch() {
  queryKeyword.value = keyword.value.trim()
  pagination.current = 1
  load()
}

async function load() {
  loading.value = true
  try {
    const params = { q: queryKeyword.value, runtime: activeTab.value || 'all' }
    const list = await fetchSites(params)
    sites.value = list.items || []
    pagination.total = sites.value.length
  } catch (e) {
    message.error(e.message || '加载站点失败')
  } finally {
    loading.value = false
  }
}
async function loadWebServer() {
  try {
    const info = await fetchWebServer()
    Object.assign(webServer, info)
  } catch {
    webServer.installed = false
  }
}

function openCreate() {
  if (!canManage.value) {
    message.warning('请先安装 Nginx 或同类 Web 服务器')
    return
  }
  editingSite.value = null
  formOpen.value = true
}
function openAdvanced(tab) {
  advancedTab.value = tab
  advancedOpen.value = true
}
function openEdit(site) {
  editingSite.value = site
  formOpen.value = true
}
function openDrawer(type, site, tab = '') {
  activeDrawer.type = type
  activeDrawer.site = site
  activeDrawer.tab = tab
}
function closeDrawer() {
  activeDrawer.type = ''
  activeDrawer.site = null
  activeDrawer.tab = ''
}
function openSite(site) {
  const domain = (site.domains || [])[0]
  if (!domain) return
  window.open(`http://${domain.split(':')[0]}`, '_blank', 'noopener')
}
function formatExpire(site) {
  if (!site.expireAt) return '永久'
  const d = new Date(site.expireAt)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}
async function copyDomain(text) {
  try {
    await navigator.clipboard.writeText(text)
    message.success('域名已复制')
  } catch {
    message.info(text)
  }
}
async function onToggle(site, enabled) {
  try {
    await toggleSite(site.id, enabled)
    message.success(enabled ? '站点已启动' : '站点已停止')
    load()
  } catch (e) {
    message.error(e.message || '操作失败')
  }
}
async function onRestart(site) {
  try {
    await restartSite(site.id)
    message.success('站点已重启')
    load()
  } catch (e) {
    message.error(e.message || '重启失败')
  }
}
async function onBackup(site) {
  try {
    const res = await createSiteBackup(site.id)
    message.success(`备份完成：${res.file}`)
    load()
  } catch (e) {
    message.error(e.message || '备份失败')
  }
}
async function openRestore(site) {
  restoreModal.site = site
  restoreModal.file = ''
  restoreModal.open = true
  restoreModal.loading = true
  try {
    const res = await fetchSiteBackups(site.id)
    restoreModal.backups = res.items || []
    restoreModal.file = restoreModal.backups[0]?.file || ''
  } catch (e) {
    message.error(e.message || '读取备份失败')
  } finally {
    restoreModal.loading = false
  }
}
async function onRestore() {
  if (!restoreModal.file) {
    message.warning('请选择备份文件')
    return
  }
  try {
    await restoreSiteBackup(restoreModal.site.id, restoreModal.file)
    message.success('站点已恢复')
    restoreModal.open = false
    load()
  } catch (e) {
    message.error(e.message || '恢复失败')
  }
}
async function onBatch() {
  if (!selectedIds.value.length) {
    message.warning('请先勾选站点')
    return
  }
  if (batchAction.value === 'delete') {
    Modal.confirm({
      title: '批量删除站点',
      content: `确认删除选中的 ${selectedIds.value.length} 个站点及其 Web 服务器配置？站点目录将保留。`,
      okText: '确认删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      onOk: () => runBatch()
    })
    return
  }
  await runBatch()
}
async function runBatch() {
  batching.value = true
  try {
    const res = await batchSites(batchAction.value, selectedIds.value)
    message.success(`批量操作完成：成功 ${res.done}，失败 ${res.failed}`)
    selectedIds.value = []
    load()
  } catch (e) {
    message.error(e.message || '批量操作失败')
  } finally {
    batching.value = false
  }
}
function onDelete(site) {
  Modal.confirm({
    title: '删除网站',
    content: `即将删除网站「${site.name}」及其 Web 服务器配置，站点目录 ${site.root} 将保留。确认继续？`,
    okText: '确认删除',
    okButtonProps: { danger: true },
    cancelText: '取消',
    width: 460,
    onOk: async () => {
      try {
        await deleteSite(site.id)
        message.success('站点已删除')
        load()
      } catch (e) {
        message.error(e.message || '删除失败')
      }
    }
  })
}

onMounted(() => {
  loadWebServer()
  load()
})
</script>

<template>
  <div class="sites-page">
    <div class="sites-top-tabs">
      <button
        v-for="t in topTabs"
        :key="t.key"
        class="top-tab"
        :class="{ active: activeTab === t.key }"
        @click="onTopTab(t.key)"
      >{{ t.label }}</button>
    </div>

    <div class="p-box sites-shell">
      <div class="sites-toolbar">
        <div class="toolbar-left">
          <a-button type="primary" class="op-btn" :disabled="!canManage" @click="openCreate">
            <template #icon><PlusOutlined /></template>
            添加站点
          </a-button>
          <a-dropdown>
            <a-button class="op-btn">
              高级设置 <DownOutlined class="mini-arrow" />
            </a-button>
            <template #overlay>
              <a-menu>
                <a-menu-item @click="openAdvanced('env')">环境管理</a-menu-item>
                <a-menu-item @click="openAdvanced('default')">默认站点</a-menu-item>
                <a-menu-item @click="openAdvanced('doc')">默认文档</a-menu-item>
                <a-menu-item @click="openAdvanced('category')">站点分类</a-menu-item>
                <a-menu-item @click="defaultPageOpen = true">默认页面</a-menu-item>
                <a-menu-item @click="loadWebServer(); load()">刷新 Web 服务器状态</a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
          <span class="webserver-state" :class="webServer.installed ? 'ws-ok' : 'ws-no'">
            <CheckCircleFilled v-if="webServer.installed" />
            <ExclamationCircleFilled v-else />
            {{ webServer.installed
              ? `已检测到 ${webServer.name}${webServer.version ? ' ' + webServer.version : ''}`
              : '未检测到 Web 服务器' }}
          </span>
        </div>
        <div class="toolbar-right">
          <a-select
            :value="activeTab"
            :options="categoryOptions"
            class="cat-select"
            @change="onCategoryChange"
          />
          <a-input
            v-model:value="keyword"
            class="search-input"
            placeholder="搜索站点名 / 域名 / 备注"
            allow-clear
            @press-enter="onSearch"
          />
          <a-button type="primary" class="op-btn" @click="onSearch">
            <template #icon><SearchOutlined /></template>
          </a-button>
        </div>
      </div>

      <div v-if="!canManage" class="sites-warning">
        <ExclamationCircleFilled />
        <span>请先安装 Nginx 或同类 Web 服务器，之后才能打开、设置、编辑和保存网站</span>
      </div>

      <a-table
        class="sites-table"
        :columns="columns"
        :data-source="sites"
        :loading="loading"
        :pagination="pagination"
        :row-selection="{ selectedRowKeys: selectedIds, onChange: (keys) => selectedIds = keys }"
        :scroll="{ x: 1330 }"
        row-key="id"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <div class="site-name-cell">
              <button class="site-name-link" @click="openEdit(record)">{{ record.name }}</button>
              <div class="site-domain-sub">
                <span>{{ (record.domains || []).join('、') }}</span>
                <button class="copy-btn" title="复制域名" @click="copyDomain((record.domains || []).join('、'))">
                  <CopyOutlined />
                </button>
              </div>
            </div>
          </template>
          <template v-else-if="column.key === 'status'">
            <a-dropdown trigger="click">
              <button class="status-pill" :class="record.enabled ? 'st-run' : 'st-stop'">
                <span class="status-dot" />
                {{ record.status === 'expired' ? '已到期' : (record.enabled ? '运行中' : '已停止') }}
                <DownOutlined class="status-arrow" />
              </button>
              <template #overlay>
                <a-menu>
                  <a-menu-item v-if="!record.enabled" @click="onToggle(record, true)">启动</a-menu-item>
                  <a-menu-item v-else @click="onToggle(record, false)">停止</a-menu-item>
                  <a-menu-item @click="onRestart(record)">重启</a-menu-item>
                </a-menu>
              </template>
            </a-dropdown>
          </template>
          <template v-else-if="column.key === 'backup'">
            <div class="cell-links">
              <button class="row-btn" @click="onBackup(record)">备份</button>
              <button class="row-btn" @click="openRestore(record)">恢复</button>
            </div>
          </template>
          <template v-else-if="column.key === 'quick'">
            <div class="cell-links">
              <button class="row-btn" @click="openSite(record)">打开</button>
              <button class="row-btn" @click="openDrawer('settings', record, 'rewrite')">伪静态</button>
              <button class="row-btn" @click="openDrawer('logs', record)">日志</button>
              <button class="row-btn" @click="openDrawer('stats', record)">统计</button>
            </div>
          </template>
          <template v-else-if="column.key === 'expire'">
            <span class="cell-muted">{{ formatExpire(record) }}</span>
          </template>
          <template v-else-if="column.key === 'ssl'">
            <span class="ssl-tag" :class="record.ssl ? 'ssl-ok' : 'ssl-no'">
              {{ record.ssl ? '已部署' : '未部署' }}
            </span>
          </template>
          <template v-else-if="column.key === 'requests'">
            <span class="cell-muted">{{ record.requestCount ?? 0 }}</span>
          </template>
          <template v-else-if="column.key === 'waf'">
            <button class="waf-tag" @click="openDrawer('security', record)">
              {{ record.wafEnabled ? '已开启' : '未开启' }}
            </button>
          </template>
          <template v-else-if="column.key === 'action'">
            <div class="row-actions">
              <button class="row-btn row-setting" @click="openDrawer('settings', record)">设置</button>
              <button class="row-btn" @click="openDrawer('logs', record)">日志</button>
              <button class="row-btn" @click="openDrawer('stats', record)">统计</button>
              <button class="row-btn" @click="openDrawer('security', record)">安全</button>
              <button class="row-btn btn-danger" @click="onDelete(record)">删除</button>
            </div>
          </template>
        </template>
        <template #emptyText>
          <div class="sites-empty">
            <span>暂无站点，点击左上角「添加站点」创建</span>
          </div>
        </template>
      </a-table>

      <div class="sites-footer">
        <div class="batch-bar">
          <a-select v-model:value="batchAction" :options="batchOptions" class="batch-select" />
          <a-button :loading="batching" class="op-btn" @click="onBatch">批量操作</a-button>
        </div>
      </div>
    </div>

    <SiteFormModal v-model:open="formOpen" :site="editingSite" :runtime="activeTab || 'php'" @saved="load" />
    <DefaultPageModal v-model:open="defaultPageOpen" />
    <SiteAdvancedModal v-model:open="advancedOpen" :tab="advancedTab" @saved="load" />

    <SiteConfModal
      v-if="activeDrawer.type === 'settings'"
      :open="true"
      :site="activeDrawer.site"
      :initial-tab="activeDrawer.tab"
      @close="closeDrawer"
      @saved="load"
    />
    <SiteLogsDrawer
      v-if="activeDrawer.type === 'logs'"
      :open="true"
      :site="activeDrawer.site"
      @close="closeDrawer"
    />
    <SiteStatsDrawer
      v-if="activeDrawer.type === 'stats'"
      :open="true"
      :site="activeDrawer.site"
      @close="closeDrawer"
    />
    <SiteSecurityDrawer
      v-if="activeDrawer.type === 'security'"
      :open="true"
      :site="activeDrawer.site"
      @close="closeDrawer"
    />

    <a-modal
      :open="restoreModal.open"
      title="恢复站点备份"
      :width="520"
      ok-text="确认恢复"
      cancel-text="取消"
      :confirm-loading="restoreModal.loading"
      @ok="onRestore"
      @cancel="restoreModal.open = false"
    >
      <div v-if="!restoreModal.backups.length" class="restore-empty">暂无备份，请先点击「备份」</div>
      <a-radio-group v-else v-model:value="restoreModal.file" class="restore-list">
        <a-radio v-for="b in restoreModal.backups" :key="b.file" :value="b.file" class="restore-item">
          {{ b.file }}
          <span class="restore-size">{{ (b.size / 1024).toFixed(1) }} KB</span>
        </a-radio>
      </a-radio-group>
    </a-modal>
  </div>
</template>

<style scoped>
.sites-page { display: flex; flex-direction: column; gap: 12px; }
.sites-top-tabs {
  display: flex; align-items: center; gap: 4px;
  border-bottom: 1px solid var(--p-border);
}
.top-tab {
  position: relative; height: 40px; padding: 0 16px;
  background: transparent; border: 0; cursor: pointer;
  color: var(--p-text-secondary); font-size: 14px;
}
.top-tab:hover { color: var(--p-primary); }
.top-tab.active { color: var(--p-primary); font-weight: 500; }
.top-tab.active::after {
  content: ''; position: absolute; left: 12px; right: 12px; bottom: -1px;
  height: 2px; background: var(--p-primary); border-radius: 2px;
}
.sites-shell { overflow: hidden; }
.sites-toolbar {
  display: flex; align-items: center; justify-content: space-between;
  flex-wrap: wrap; gap: 10px 16px;
  padding: 12px 16px;
}
.toolbar-left, .toolbar-right { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.op-btn { height: 32px; }
.mini-arrow { font-size: 10px; margin-left: 4px; }
.webserver-state {
  display: inline-flex; align-items: center; gap: 6px;
  margin-left: 8px; font-size: 13px;
}
.ws-ok { color: var(--p-success); }
.ws-no { color: var(--p-warning); }
.cat-select { width: 140px; }
.search-input { width: 220px; }

.sites-warning {
  display: flex; align-items: center; gap: 8px;
  margin: 0 16px 12px; padding: 9px 14px;
  border-radius: var(--p-radius); font-size: 13px;
  color: var(--p-warning);
  background: color-mix(in srgb, var(--p-warning) 12%, transparent);
  border: 1px solid color-mix(in srgb, var(--p-warning) 35%, transparent);
}

.sites-table :deep(.ant-table-wrapper .ant-table .ant-table-thead > tr > th) {
  font-size: 13px; font-weight: 500; color: var(--p-text-secondary);
  background: transparent; border-bottom: 1px solid var(--p-border);
  padding: 13px 14px;
}
.sites-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr > td) {
  font-size: 14px; padding: 14px 14px; border-bottom: 1px solid var(--p-border);
}
.sites-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr:hover > td) {
  background: var(--p-surface-hover);
}
.sites-table :deep(.ant-table-wrapper),
.sites-table :deep(.ant-spin-nested-loading),
.sites-table :deep(.ant-spin-container) { background: transparent; }
.sites-table :deep(.ant-pagination) { margin: 16px; }

.site-name-cell { display: flex; flex-direction: column; gap: 2px; }
.site-name-link {
  background: none; border: 0; padding: 0; cursor: pointer; text-align: left;
  color: var(--p-text); font-size: 14px; font-weight: 500;
}
.site-name-link:hover { color: var(--p-primary); }
.site-domain-sub {
  display: inline-flex; align-items: center; gap: 4px;
  font-size: 12px; color: var(--p-text-muted);
}
.copy-btn {
  background: none; border: 0; padding: 0 2px; cursor: pointer;
  color: var(--p-text-muted); font-size: 11px;
}
.copy-btn:hover { color: var(--p-primary); }

.status-pill {
  display: inline-flex; align-items: center; gap: 6px; height: 26px; padding: 0 10px;
  border-radius: 4px; border: 0; cursor: pointer; font-size: 13px; white-space: nowrap;
}
.st-run { color: var(--p-success); background: color-mix(in srgb, var(--p-success) 12%, transparent); }
.st-stop { color: var(--p-text-secondary); background: var(--p-surface-hover); }
.status-dot { width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.status-arrow { font-size: 10px; }

.cell-links { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.cell-muted { color: var(--p-text-secondary); font-size: 13px; }
.ssl-tag, .waf-tag {
  display: inline-flex; align-items: center; height: 20px; padding: 0 7px;
  border-radius: 4px; font-size: 12px; border: 0;
}
.ssl-ok { color: var(--p-success); background: color-mix(in srgb, var(--p-success) 12%, transparent); }
.ssl-no { color: var(--p-danger); background: color-mix(in srgb, var(--p-danger) 12%, transparent); }
.waf-tag {
  cursor: pointer; color: var(--p-text-muted);
  background: var(--p-surface-hover);
}
.waf-tag:hover { color: var(--p-primary); }

.row-actions { display: flex; align-items: center; gap: 12px; }
.row-btn {
  background: none; border: 0; padding: 0; cursor: pointer;
  color: var(--p-primary); font-size: 13px; white-space: nowrap;
}
.row-btn:hover { opacity: .8; }
.row-btn.row-setting { color: var(--p-success); }
.row-btn.btn-danger { color: var(--p-danger); }

.sites-footer {
  display: flex; align-items: center; justify-content: space-between;
  padding: 12px 16px; border-top: 1px solid var(--p-border);
}
.batch-bar { display: flex; align-items: center; gap: 8px; }
.batch-select { width: 150px; }
.footer-total { font-size: 13px; color: var(--p-text-secondary); }
.sites-empty { padding: 24px 0; color: var(--p-text-secondary); font-size: 14px; }
.restore-empty { color: var(--p-text-secondary); font-size: 14px; padding: 12px 0; }
.restore-list { display: flex; flex-direction: column; gap: 10px; }
.restore-item { display: flex; align-items: center; justify-content: space-between; }
.restore-size { font-size: 12px; color: var(--p-text-muted); margin-left: 12px; }
</style>
