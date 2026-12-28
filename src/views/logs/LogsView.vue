<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import dayjs from 'dayjs'
import {
  ReloadOutlined, SearchOutlined, DownloadOutlined, DeleteOutlined,
  SafetyCertificateOutlined, ClockCircleOutlined
} from '@ant-design/icons-vue'
import {
  fetchLogsOverview, fetchOpLogs, fetchLogPolicy, saveLogPolicy, clearLogs,
  exportLogsCsv, fetchSystemLogs, clearSystemLogs, fetchInstallList, fetchAppLog
} from '../../api/logs'

const PAGE_SIZE = 20
const activeTab = ref('operation')
const keyword = ref('')
const loading = ref(false)
const policy = reactive({ keepDays: 0 })
const policySaving = ref(false)
const deleteScope = ref('all')
const beforeDate = ref(null)

const opList = ref([])
const opTotal = ref(0)
const opPage = ref(1)
const opLoading = ref(false)

const apiList = ref([])
const apiTotal = ref(0)
const apiPage = ref(1)
const apiLoading = ref(false)

const mcpList = ref([])
const mcpTotal = ref(0)
const mcpPage = ref(1)
const mcpLoading = ref(false)

const sysLines = ref([])
const sysCount = ref(0)
const sysLimit = ref(200)
const sysKeyword = ref('')
const sysLoading = ref(false)

const appNames = ref([])
const appKey = ref('')
const appLinesLimit = ref(200)
const appKeyword = ref('')
const appContent = ref('')
const appLoading = ref(false)

const keepOptions = [
  { value: 0, label: '一直保留，不自动删' },
  { value: 7, label: '只留最近 7 天' },
  { value: 30, label: '只留最近 30 天' },
  { value: 90, label: '只留最近 90 天' },
  { value: 180, label: '只留最近 180 天' },
  { value: 365, label: '只留最近 1 年' }
]
const deleteScopeOptions = [
  { value: 'operation', label: '面板操作记录' },
  { value: 'api', label: '接口调用记录（含 MCP）' },
  { value: 'all', label: '面板操作和接口调用' }
]

const actionModules = {
  auth: '认证', file: '文件', app: '应用', site: '网站', cron: '计划任务',
  database: '数据库', ftp: 'FTP', docker: '容器', settings: '设置',
  waf: 'WAF', firewall: '防火墙', monitor: '监控', backup: '备份',
  security: '安全', system: '系统', oplog: '日志', panel: '面板'
}
const actionVerbs = {
  'auth.login': '登录面板',
  'site.create': '创建网站', 'site.batch_create': '批量建站', 'site.batch': '批量操作网站',
  'site.settings': '修改网站设置', 'site.delete': '删除网站', 'site.action': '启停网站',
  'site.config': '修改站点配置', 'site.ssl': '修改 HTTPS 设置', 'site.nginx': '查看/修改 Nginx 配置',
  'site.restart': '重启站点', 'site.backup': '备份/恢复网站', 'site.op': '网站操作',
  'file.create': '创建文件/目录', 'file.delete': '删除文件', 'file.rename': '重命名',
  'file.mv': '移动/复制', 'file.write': '写入文件/修改权限', 'file.zip': '压缩/解压',
  'file.upload': '上传文件', 'database.op': '数据库操作', 'app.install': '应用安装/服务操作',
  'oplog.clear': '清空日志', 'oplog.policy': '修改日志保留策略',
  'cron.create': '创建计划任务', 'cron.update': '修改计划任务', 'cron.delete': '删除计划任务',
  'cron.toggle': '启停计划任务', 'cron.run': '手动执行计划任务', 'cron.clear_logs': '清空任务日志'
}

function moduleName(action) {
  const mod = (action || '').split('.')[0]
  return actionModules[mod] || mod || '-'
}
function actionText(row) {
  return actionVerbs[row.action] || row.detail || row.action || '-'
}
function fmtTime(ts) {
  if (!ts) return '-'
  return dayjs(Number(ts)).format('YYYY-MM-DD HH:mm:ss')
}
function levelTag(level) {
  return { ERROR: 'error', WARN: 'warning', DEBUG: 'default' }[level] || 'success'
}
function msgClass(level) {
  return { ERROR: 'log-msg-error', WARN: 'log-msg-warn' }[level] || ''
}

const filteredOp = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return opList.value
  return opList.value.filter((e) => [actionText(e), e.action, e.ip, e.detail, e.module]
    .some((v) => String(v || '').toLowerCase().includes(q)))
})
const filteredApi = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return apiList.value
  return apiList.value.filter((e) => [actionText(e), e.action, e.path, e.method, e.ip, e.clientId]
    .some((v) => String(v || '').toLowerCase().includes(q)))
})
const filteredMcp = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!q) return mcpList.value
  return mcpList.value.filter((e) => [actionText(e), e.action, e.ip, e.detail]
    .some((v) => String(v || '').toLowerCase().includes(q)))
})
const filteredSys = computed(() => {
  const q = sysKeyword.value.trim().toLowerCase()
  if (!q) return sysLines.value
  return sysLines.value.filter((e) => [e.message, e.ip, e.level]
    .some((v) => String(v || '').toLowerCase().includes(q)))
})
const filteredApp = computed(() => {
  const q = appKeyword.value.trim().toLowerCase()
  if (!q) return appContent.value
  return appContent.value.split('\n').filter((line) => line.toLowerCase().includes(q)).join('\n')
})

async function loadOp(page = opPage.value) {
  opLoading.value = true
  try {
    const d = await fetchOpLogs({ source: 'operation', page, page_size: PAGE_SIZE })
    opList.value = d.list || []
    opTotal.value = d.total || 0
    opPage.value = page
  } catch (e) { message.error(e.message || '读取操作日志失败') }
  finally { opLoading.value = false }
}
async function loadApi(page = apiPage.value) {
  apiLoading.value = true
  try {
    const d = await fetchOpLogs({ source: 'api', page, page_size: PAGE_SIZE })
    apiList.value = d.list || []
    apiTotal.value = d.total || 0
    apiPage.value = page
  } catch (e) { message.error(e.message || '读取接口日志失败') }
  finally { apiLoading.value = false }
}
async function loadMcp(page = mcpPage.value) {
  mcpLoading.value = true
  try {
    const d = await fetchOpLogs({ source: 'mcp', page, page_size: PAGE_SIZE })
    mcpList.value = d.list || []
    mcpTotal.value = d.total || 0
    mcpPage.value = page
  } catch (e) { message.error(e.message || '读取 MCP 日志失败') }
  finally { mcpLoading.value = false }
}
async function loadSys() {
  sysLoading.value = true
  try {
    const d = await fetchSystemLogs(sysLimit.value)
    sysLines.value = d.lines || []
    sysCount.value = d.count || sysLines.value.length
  } catch (e) { message.error(e.message || '读取面板日志失败') }
  finally { sysLoading.value = false }
}
async function loadAppNames() {
  try {
    appNames.value = await fetchInstallList() || []
    if (!appKey.value && appNames.value.length) {
      appKey.value = appNames.value[0]
      await loadApp()
    }
  } catch (e) { /* 忽略 */ }
}
async function loadApp() {
  if (!appKey.value) { appContent.value = ''; return }
  appLoading.value = true
  try {
    const d = await fetchAppLog(appKey.value, appLinesLimit.value)
    appContent.value = d.log || ''
  } catch (e) { message.error(e.message || '读取应用日志失败') }
  finally { appLoading.value = false }
}
async function reloadActive() {
  if (activeTab.value === 'api') await loadApi(apiPage.value)
  else if (activeTab.value === 'mcp') await loadMcp(mcpPage.value)
  else if (activeTab.value === 'system') await loadSys()
  else if (activeTab.value === 'app') await loadAppNames().then(loadApp)
  else await loadOp(opPage.value)
}

async function loadPolicy() {
  try {
    const d = await fetchLogPolicy()
    policy.keepDays = d?.keepDays ?? 0
  } catch (e) { /* 忽略 */ }
}
async function submitPolicy() {
  policySaving.value = true
  try {
    await saveLogPolicy(policy.keepDays)
    message.success(policy.keepDays ? `已保存，超过 ${policy.keepDays} 天的旧记录会自动删除` : '已保存，日志将一直保留')
  } catch (e) { message.error(e.message || '保存失败') }
  finally { policySaving.value = false }
}

function confirmClear(scopeLabel, before) {
  const scopeText = deleteScopeOptions.find((o) => o.value === deleteScope.value)?.label || '日志'
  Modal.confirm({
    title: before ? `删除 ${before} 之前的${scopeText}？` : `删除全部${scopeText}？`,
    content: '删除后不能恢复，请确认。',
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await clearLogs({ scope: deleteScope.value, before })
        message.success('已删除')
        await Promise.all([loadOp(1), loadApi(1), loadMcp(1)])
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}
function clearBeforeDate() {
  if (!beforeDate.value) return message.warning('请先选择日期')
  const ts = dayjs(beforeDate.value).startOf('day').valueOf()
  confirmClear(deleteScope.value, ts)
}
function confirmClearTab(source) {
  const label = { operation: '面板操作', api: '接口调用', mcp: 'MCP' }[source] || '日志'
  Modal.confirm({
    title: `确定清空所有【${label}】吗？`,
    content: '删除后不能恢复。',
    okText: '清空', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await clearLogs({ scope: source, before: 0 })
        message.success('已清空')
        if (source === 'operation') await loadOp(1)
        else if (source === 'api') await loadApi(1)
        else await loadMcp(1)
      } catch (e) { message.error(e.message || '清空失败') }
    }
  })
}
async function doExport() {
  try {
    await exportLogsCsv(activeTab.value === 'api' ? 'api' : activeTab.value === 'mcp' ? 'mcp' : 'operation')
    message.success('已导出 CSV')
  } catch (e) { message.error(e.message || '导出失败') }
}
function confirmClearSystem() {
  Modal.confirm({
    title: '确定清空面板日志文件吗？',
    content: '此操作不可恢复。',
    okText: '清空', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await clearSystemLogs()
        message.success('已清空')
        await loadSys()
      } catch (e) { message.error(e.message || '清空失败') }
    }
  })
}

onMounted(async () => {
  await Promise.all([loadPolicy(), loadOp(1), loadApi(1), loadMcp(1), loadSys(), loadAppNames()])
})
</script>

<template>
  <div class="logs-page">
    <div class="logs-policy-row">
      <section class="p-box log-policy-card">
        <div class="card-head">
          <span class="card-icon"><ClockCircleOutlined /></span>
          <div>
            <h3>自动清理</h3>
            <p>超过所选天数的旧记录会自己删掉。选「一直保留」则不会自动删除。</p>
          </div>
        </div>
        <div class="card-row">
          <span class="row-label">保留多久</span>
          <a-select v-model:value="policy.keepDays" :options="keepOptions" class="policy-select" />
          <a-button type="primary" :loading="policySaving" @click="submitPolicy">保存</a-button>
        </div>
      </section>
      <section class="p-box log-policy-card">
        <div class="card-head">
          <span class="card-icon danger"><SafetyCertificateOutlined /></span>
          <div>
            <h3>马上删除</h3>
            <p>只删除你选中的那一类，删掉后不能恢复。</p>
          </div>
        </div>
        <div class="card-row">
          <span class="row-label">删除哪一类</span>
          <a-select v-model:value="deleteScope" :options="deleteScopeOptions" class="policy-select" />
          <a-button danger @click="confirmClear()">删除这类的全部记录</a-button>
        </div>
        <div class="card-row">
          <span class="row-label">或只删某一天之前</span>
          <a-date-picker v-model:value="beforeDate" value-format="YYYY-MM-DD" placeholder="先选日期" class="date-picker" />
          <a-button @click="clearBeforeDate">删除这一天之前的记录</a-button>
        </div>
      </section>
    </div>

    <div class="p-box logs-shell">
      <a-tabs v-model:active-key="activeTab" class="logs-tabs">
        <a-tab-pane key="operation" tab="面板操作">
          <div class="log-toolbar">
            <a-input v-model:value="keyword" allow-clear placeholder="搜索做了什么、模块或 IP" class="log-filter">
              <template #prefix><SearchOutlined /></template>
            </a-input>
            <a-button :loading="opLoading" @click="loadOp(opPage)"><template #icon><ReloadOutlined /></template>刷新</a-button>
            <a-button @click="doExport"><template #icon><DownloadOutlined /></template>导出 CSV</a-button>
            <a-button danger :disabled="!opTotal" @click="confirmClearTab('operation')">
              <template #icon><DeleteOutlined /></template>清空
            </a-button>
            <span class="log-hint">面板里的操作记录</span>
          </div>
          <a-table
            class="p-panel-table" :data-source="filteredOp" :loading="opLoading"
            row-key="id" :pagination="{ current: opPage, pageSize: PAGE_SIZE, total: opTotal, showTotal: (t) => `共 ${t} 条`, onChange: loadOp }"
          >
            <a-table-column title="时间" data-index="createdAt" :width="180">
              <template #default="{ record }"><span class="time-col">{{ fmtTime(record.createdAt) }}</span></template>
            </a-table-column>
            <a-table-column title="模块" :width="120">
              <template #default="{ record }"><a-tag>{{ moduleName(record.action) }}</a-tag></template>
            </a-table-column>
            <a-table-column title="操作内容">
              <template #default="{ record }">
                <div class="op-line"><a-tag color="blue">{{ actionText(record) }}</a-tag></div>
              </template>
            </a-table-column>
            <a-table-column title="IP" data-index="ip" :width="150" />
            <a-table-column title="结果" :width="90" align="center">
              <template #default="{ record }">
                <a-tag :color="record.success ? 'success' : 'error'">{{ record.success ? '成功' : '失败' }}</a-tag>
              </template>
            </a-table-column>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="api" tab="接口调用">
          <div class="log-toolbar">
            <a-input v-model:value="keyword" allow-clear placeholder="搜索接口、路径、调用方或 IP" class="log-filter">
              <template #prefix><SearchOutlined /></template>
            </a-input>
            <a-button :loading="apiLoading" @click="loadApi(apiPage)"><template #icon><ReloadOutlined /></template>刷新</a-button>
            <a-button danger :disabled="!apiTotal" @click="confirmClearTab('api')">
              <template #icon><DeleteOutlined /></template>清空
            </a-button>
            <span class="log-hint">通过 API 令牌（开放 API）调用的全部操作</span>
          </div>
          <a-table
            class="p-panel-table" :data-source="filteredApi" :loading="apiLoading"
            row-key="id" :pagination="{ current: apiPage, pageSize: PAGE_SIZE, total: apiTotal, showTotal: (t) => `共 ${t} 条`, onChange: loadApi }"
          >
            <a-table-column title="时间" :width="180">
              <template #default="{ record }"><span class="time-col">{{ fmtTime(record.createdAt) }}</span></template>
            </a-table-column>
            <a-table-column title="方法" data-index="method" :width="90" />
            <a-table-column title="路径" data-index="path" />
            <a-table-column title="操作说明" :width="180">
              <template #default="{ record }">{{ actionText(record) }}</template>
            </a-table-column>
            <a-table-column title="IP" data-index="ip" :width="150" />
            <a-table-column title="结果" :width="90" align="center">
              <template #default="{ record }">
                <a-tag :color="record.success ? 'success' : 'error'">{{ record.success ? '成功' : '失败' }}</a-tag>
              </template>
            </a-table-column>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="mcp" tab="MCP 日志">
          <div class="log-toolbar">
            <a-input v-model:value="keyword" allow-clear placeholder="搜索工具、操作或来源 IP" class="log-filter">
              <template #prefix><SearchOutlined /></template>
            </a-input>
            <a-button :loading="mcpLoading" @click="loadMcp(mcpPage)"><template #icon><ReloadOutlined /></template>刷新</a-button>
            <a-button danger :disabled="!mcpTotal" @click="confirmClearTab('mcp')">
              <template #icon><DeleteOutlined /></template>清空
            </a-button>
            <span class="log-hint">通过 MCP 令牌（AI 工具调用面板）触发的全部操作</span>
          </div>
          <a-table
            class="p-panel-table" :data-source="filteredMcp" :loading="mcpLoading"
            row-key="id" :pagination="{ current: mcpPage, pageSize: PAGE_SIZE, total: mcpTotal, showTotal: (t) => `共 ${t} 条`, onChange: loadMcp }"
          >
            <a-table-column title="时间" :width="180">
              <template #default="{ record }"><span class="time-col">{{ fmtTime(record.createdAt) }}</span></template>
            </a-table-column>
            <a-table-column title="工具/模块" :width="140">
              <template #default="{ record }"><a-tag color="green">{{ moduleName(record.action) }}</a-tag></template>
            </a-table-column>
            <a-table-column title="操作内容">
              <template #default="{ record }">{{ actionText(record) }}</template>
            </a-table-column>
            <a-table-column title="来源 IP" data-index="ip" :width="150" />
            <a-table-column title="结果" :width="90" align="center">
              <template #default="{ record }">
                <a-tag :color="record.success ? 'success' : 'error'">{{ record.success ? '成功' : '失败' }}</a-tag>
              </template>
            </a-table-column>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="system" tab="面板日志">
          <div class="log-toolbar">
            <a-button :loading="sysLoading" @click="loadSys"><template #icon><ReloadOutlined /></template>刷新</a-button>
            <a-select v-model:value="sysLimit" @change="loadSys" class="lines-select">
              <a-select-option :value="100">最近 100 行</a-select-option>
              <a-select-option :value="200">最近 200 行</a-select-option>
              <a-select-option :value="500">最近 500 行</a-select-option>
              <a-select-option :value="1000">最近 1000 行</a-select-option>
            </a-select>
            <a-input v-model:value="sysKeyword" allow-clear placeholder="按消息 / IP / 级别过滤" class="log-filter">
              <template #prefix><SearchOutlined /></template>
            </a-input>
            <a-button danger :disabled="!sysCount" @click="confirmClearSystem">清空日志文件</a-button>
            <span class="log-hint">共 {{ sysCount }} 条，{{ filteredSys.length }} 条匹配</span>
          </div>
          <a-table
            class="p-panel-table" :data-source="filteredSys" :loading="sysLoading"
            :pagination="false" :scroll="{ y: 520 }" :row-key="(record, index) => index"
          >
            <a-table-column title="时间" data-index="time" :width="180" />
            <a-table-column title="级别" :width="90" align="center">
              <template #default="{ record }"><a-tag :color="levelTag(record.level)">{{ record.level }}</a-tag></template>
            </a-table-column>
            <a-table-column title="IP" data-index="ip" :width="150" />
            <a-table-column title="消息" data-index="message">
              <template #default="{ record }"><span :class="['log-msg', msgClass(record.level)]">{{ record.message }}</span></template>
            </a-table-column>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="app" tab="应用安装日志">
          <div class="log-toolbar">
            <a-button :loading="appLoading" @click="loadAppNames().then(loadApp)">
              <template #icon><ReloadOutlined /></template>刷新
            </a-button>
            <a-select v-model:value="appKey" placeholder="选择应用" @change="loadApp" class="app-select">
              <a-select-option v-for="name in appNames" :key="name" :value="name">{{ name }}</a-select-option>
            </a-select>
            <a-input v-model:value="appKeyword" allow-clear placeholder="关键字过滤（按日志内容）" class="log-filter">
              <template #prefix><SearchOutlined /></template>
            </a-input>
            <a-radio-group v-model:value="appLinesLimit" size="small" button-style="solid" @change="loadApp">
              <a-radio-button :value="100">100</a-radio-button>
              <a-radio-button :value="200">200</a-radio-button>
              <a-radio-button :value="500">500</a-radio-button>
              <a-radio-button :value="1000">1000</a-radio-button>
            </a-radio-group>
            <span class="log-hint">{{ appContent ? `${appContent.split('\n').length} 行，${filteredApp.split('\n').filter(Boolean).length} 行匹配` : '暂无应用日志' }}</span>
          </div>
          <pre v-if="filteredApp" class="app-log-box">{{ filteredApp }}</pre>
          <div v-else class="app-log-empty">{{ appKey ? '暂无匹配日志' : '请选择应用' }}</div>
        </a-tab-pane>
      </a-tabs>
    </div>
  </div>
</template>

<style scoped>
.logs-page { display: flex; flex-direction: column; gap: var(--p-gap); }
.logs-policy-row { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--p-gap); }
.log-policy-card { padding: 16px; display: flex; flex-direction: column; gap: 12px; }
.card-head { display: flex; align-items: flex-start; gap: 10px; }
.card-head h3 { margin: 0; font-size: 15px; font-weight: 600; }
.card-head p { margin: 2px 0 0; font-size: 13px; color: var(--p-text-secondary); }
.card-icon {
  width: 30px; height: 30px; flex: 0 0 30px; border-radius: 8px; display: inline-flex;
  align-items: center; justify-content: center; background: color-mix(in srgb, var(--p-primary) 15%, transparent);
  color: var(--p-primary);
}
.card-icon.danger { background: color-mix(in srgb, var(--p-danger) 15%, transparent); color: var(--p-danger); }
.card-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.row-label { font-size: 13px; color: var(--p-text-secondary); min-width: 120px; }
.policy-select { width: 210px; }
.date-picker { width: 170px; }
.logs-shell { padding: 0 16px 16px; }
.logs-tabs :deep(.ant-tabs-nav) { margin-bottom: 12px; }
.log-toolbar {
  display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
  padding: 10px 0 14px;
}
.log-filter { width: 280px; }
.lines-select { width: 130px; }
.app-select { width: 220px; }
.log-hint { font-size: 13px; color: var(--p-text-muted); margin-left: auto; }
.op-line { display: flex; align-items: center; gap: 6px; }
.time-col { font-variant-numeric: tabular-nums; white-space: nowrap; }
.log-msg { font-size: 13px; word-break: break-all; }
.log-msg-error { color: var(--p-danger); }
.log-msg-warn { color: var(--p-warning); }
.app-log-box {
  max-height: 560px; overflow: auto; margin: 0; padding: 14px;
  border-radius: 8px; border: 1px solid var(--p-border);
  background: var(--p-content); color: var(--p-text);
  font-size: 13px; line-height: 1.7; white-space: pre-wrap; word-break: break-all;
}
.app-log-empty { padding: 48px 0; text-align: center; color: var(--p-text-muted); font-size: 13px; }
@media (max-width: 1100px) {
  .logs-policy-row { grid-template-columns: 1fr; }
}
</style>
