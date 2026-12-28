<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { PlusOutlined, SearchOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import RedisManage from './RedisManage.vue'
import EngineManage from './EngineManage.vue'
import {
  addRemoteDB, applyDBTuning, backupAllDatabases, backupDatabase, changeDBPassword,
  changeRootPassword, clearDBTrash, createDatabase, deleteDatabase, deleteDBBackup,
  deleteRemoteDB, exportDatabase, fetchAllDBBackups, fetchDBBackups, fetchDBStatus,
  fetchDBTables, fetchDBTrash, fetchDBTuning, fetchDatabases, fetchRemoteDBs,
  importDatabase, restoreDBBackup, restoreDBTrash, runDBTools, saveDBAccess,
  updateDatabase
} from '../../api/databases'

const activeTab = ref('mysql')
const status = reactive({ mysql: { installed: false, running: false, version: '' }, redis: { installed: false, running: false, version: '' } })
const loading = ref(false)
const items = ref([])
const keyword = ref('')
const queryKeyword = ref('')
const selectedNames = ref([])
const batchAction = ref('backup')
const batching = ref(false)
const pagination = reactive({ current: 1, pageSize: 10, total: 0, showSizeChanger: true })

const columns = [
  { title: '数据库', dataIndex: 'name', key: 'name', width: 200 },
  { title: '用户', dataIndex: 'user', key: 'user', width: 150 },
  { title: '字符集', dataIndex: 'charset', key: 'charset', width: 130 },
  { title: '大小', key: 'size', width: 110 },
  { title: '备注', dataIndex: 'remark', key: 'remark', ellipsis: true },
  { title: '备份', key: 'backups', width: 100 },
  { title: '操作', key: 'action', width: 300, fixed: 'right' }
]
const batchOptions = [
  { value: 'backup', label: '备份所选' },
  { value: 'inc-backup', label: '增量备份所选' },
  { value: 'backup-all', label: '备份所有库' },
  { value: 'inc-backup-all', label: '增量备份所有库' },
  { value: 'delete', label: '删除数据库' }
]
const formatOptions = [
  { value: 'sql', label: 'sql' },
  { value: 'gz', label: 'sql.gz' },
  { value: 'zip', label: 'zip' },
  { value: 'tar', label: 'tar' },
  { value: '7z', label: '7z' }
]

// 弹窗状态
const createDialog = reactive({ open: false, name: '', user: '', password: '', access: 'localhost', charset: 'utf8mb4', remark: '' })
const editDialog = reactive({ open: false, name: '', remark: '' })
const accessDialog = reactive({ open: false, name: '', user: '', access: 'all' })
const passwordDialog = reactive({ open: false, name: '', user: '', password: '', confirm: '' })
const rootDialog = reactive({ open: false, password: '', confirm: '' })
const exportDialog = reactive({ open: false, name: '', all: false, format: 'sql' })
const backupDialog = reactive({ open: false, name: '', items: [], loading: false })
const allBackupDialog = reactive({ open: false, items: [], loading: false })
const trashDialog = reactive({ open: false, items: [], loading: false })
const remoteDialog = reactive({ open: false, items: [], host: '', port: 3306, user: '', password: '', remark: '' })
const tuningDialog = reactive({ open: false, items: [], loading: false })
const toolsDialog = reactive({ open: false, name: '', tables: [], busy: '', socket: '' })
const importTarget = ref('')
const fileInput = ref(null)

const canManage = computed(() => status.mysql.installed && status.mysql.running)
const filtered = computed(() => {
  const q = queryKeyword.value.trim().toLowerCase()
  if (!q) return items.value
  return items.value.filter((i) => [i.name, i.user, i.remark].some((v) => String(v || '').toLowerCase().includes(q)))
})
const paged = computed(() => filtered.value.slice((pagination.current - 1) * pagination.pageSize, pagination.current * pagination.pageSize))

function fmtTime(ts) {
  if (!ts) return '-'
  return new Date(ts * 1000).toLocaleString('zh-CN', { hour12: false })
}
function fmtSize(n) {
  if (!n) return '0 B'
  if (n > 1024 * 1024) return (n / 1024 / 1024).toFixed(2) + ' MB'
  return (n / 1024).toFixed(1) + ' KB'
}
function randomPassword(len = 14) {
  const chars = 'abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
  let s = ''
  const arr = new Uint8Array(len)
  crypto.getRandomValues(arr)
  for (let i = 0; i < len; i++) s += chars[arr[i] % chars.length]
  return s
}

async function load() {
  loading.value = true
  try {
    Object.assign(status, await fetchDBStatus())
    if (status.mysql.installed) {
      const data = await fetchDatabases()
      items.value = data.items || []
      pagination.total = items.value.length
      selectedNames.value = selectedNames.value.filter((n) => items.value.some((i) => i.name === n))
    }
  } catch (e) {
    message.error(e.message || '无法读取数据库服务')
  } finally {
    loading.value = false
  }
}

function onSearch() {
  queryKeyword.value = keyword.value.trim()
  pagination.current = 1
}

function openCreate() {
  Object.assign(createDialog, {
    open: true, name: '', user: '', password: randomPassword(), access: 'localhost', charset: 'utf8mb4', remark: ''
  })
}

async function submitCreate() {
  const name = createDialog.name.trim()
  const user = createDialog.user.trim() || name
  if (!/^[A-Za-z][A-Za-z0-9_]{0,63}$/.test(name) || !/^[A-Za-z][A-Za-z0-9_]{0,63}$/.test(user)) {
    return message.warning('数据库名和用户名需为字母开头，只能包含字母、数字和下划线')
  }
  if (createDialog.password.length < 8 || createDialog.password.length > 128) {
    return message.warning('密码需为 8 到 128 位，且不能换行')
  }
  try {
    await createDatabase({ name, user, password: createDialog.password, access: createDialog.access, charset: createDialog.charset, remark: createDialog.remark })
    message.success('数据库已创建')
    createDialog.open = false
    load()
  } catch (e) {
    message.error(e.message || '创建数据库失败')
  }
}

function openEdit(row) {
  if (!row) return message.warning('请先勾选数据库')
  Object.assign(editDialog, { open: true, name: row.name, remark: row.remark || '' })
}
async function submitEdit() {
  try {
    await updateDatabase(editDialog.name, { remark: editDialog.remark })
    message.success('备注已保存')
    editDialog.open = false
    load()
  } catch (e) { message.error(e.message || '保存失败') }
}

function openAccess(row) {
  Object.assign(accessDialog, { open: true, name: row.name, user: row.user || row.name, access: 'all' })
}
async function submitAccess() {
  try {
    await saveDBAccess(accessDialog.name, { user: accessDialog.user, access: accessDialog.access })
    message.success('数据库账号权限已保存')
    accessDialog.open = false
    load()
  } catch (e) { message.error(e.message || '保存权限失败') }
}

function openPassword(row) {
  Object.assign(passwordDialog, { open: true, name: row.name, user: row.user || row.name, password: '', confirm: '' })
}
async function submitPassword() {
  if (passwordDialog.password !== passwordDialog.confirm) return message.warning('两次输入的密码不一致')
  try {
    await changeDBPassword(passwordDialog.name, { user: passwordDialog.user, password: passwordDialog.password })
    message.success('密码已修改')
    passwordDialog.open = false
  } catch (e) { message.error(e.message || '修改失败') }
}

async function submitRootPassword() {
  if (rootDialog.password !== rootDialog.confirm) return message.warning('两次输入的密码不一致')
  try {
    await changeRootPassword({ password: rootDialog.password, confirm: rootDialog.confirm })
    message.success('root 密码已更新')
    rootDialog.open = false
  } catch (e) { message.error(e.message || '修改 root 密码失败') }
}

function openExport(name = '', all = false) {
  Object.assign(exportDialog, { open: true, name, all, format: 'sql' })
}
async function submitExport() {
  try {
    await exportDatabase(exportDialog.name, exportDialog.format, exportDialog.all)
    message.success('已开始下载')
    exportDialog.open = false
  } catch (e) { message.error(e.message || '导出失败') }
}

function triggerImport(name = '') {
  importTarget.value = name
  fileInput.value?.click()
}
async function onFileChange(e) {
  const file = e.target.files?.[0]
  e.target.value = ''
  if (!file) return
  try {
    await importDatabase(file, importTarget.value)
    message.success(importTarget.value ? `已导入到 ${importTarget.value}` : '已导入全部语句')
    load()
  } catch (err) {
    message.error(err.message || '导入失败')
  }
}

async function openBackups(name) {
  Object.assign(backupDialog, { open: true, name, items: [], loading: true })
  try {
    const d = await fetchDBBackups(name)
    backupDialog.items = d.items || []
  } catch (e) { message.error('无法读取备份') }
  finally { backupDialog.loading = false }
}
async function doBackup(name, incremental = false, reloadList = true) {
  try {
    const r = await backupDatabase(name, incremental)
    message.success(r.message || '备份已完成')
    if (reloadList) openBackups(name)
    load()
  } catch (e) { message.error(e.message || '备份失败') }
}
function confirmRestore(name, file, isInc) {
  Modal.confirm({
    title: `恢复${isInc ? '增量' : '全量'}备份 ${file}？`,
    content: isInc
      ? `会先恢复它对应的全量备份，再按时间依次应用到 ${name}。`
      : `会用这份全量备份覆盖 ${name}。`,
    okText: '恢复', cancelText: '取消',
    onOk: async () => {
      await restoreDBBackup(name, file)
      message.success('已恢复')
      load()
    }
  })
}
function removeBackup(name, file) {
  Modal.confirm({
    title: `删除备份 ${file}？`, okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => { await deleteDBBackup(name, file); message.success('已删除'); openBackups(name); load() }
  })
}

async function openAllBackups() {
  Object.assign(allBackupDialog, { open: true, items: [], loading: true })
  try {
    const d = await fetchAllDBBackups()
    allBackupDialog.items = d.items || []
  } catch (e) { message.error('无法读取备份') }
  finally { allBackupDialog.loading = false }
}

async function openTrash() {
  Object.assign(trashDialog, { open: true, items: [], loading: true })
  try {
    const d = await fetchDBTrash()
    trashDialog.items = d.items || []
  } catch (e) { message.error('无法读取回收站') }
  finally { trashDialog.loading = false }
}
function confirmTrashRestore(file) {
  Modal.confirm({
    title: `恢复 ${file}？`, okText: '恢复', cancelText: '取消',
    onOk: async () => {
      await restoreDBTrash(file)
      message.success('数据库已从回收站恢复')
      openTrash(); load()
    }
  })
}
function confirmTrashClear(file) {
  Modal.confirm({
    title: `清除 ${file}？`, okText: '清除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => { await clearDBTrash(file); message.success('已从回收站清除'); openTrash() }
  })
}

async function openRemote() {
  remoteDialog.open = true
  try {
    const d = await fetchRemoteDBs()
    remoteDialog.items = d.items || []
  } catch (e) { message.error('无法读取远程数据库') }
}
async function submitRemote() {
  if (!remoteDialog.host.trim() || !remoteDialog.user.trim()) return message.warning('请填写主机和用户名')
  try {
    await addRemoteDB({ host: remoteDialog.host.trim(), port: Number(remoteDialog.port) || 3306, user: remoteDialog.user.trim(), password: remoteDialog.password, remark: remoteDialog.remark })
    message.success('远程数据库已添加')
    remoteDialog.host = ''; remoteDialog.password = ''; remoteDialog.remark = ''
    openRemote()
  } catch (e) { message.error(e.message || '添加失败') }
}
async function removeRemote(id) {
  Modal.confirm({
    title: '删除这个远程数据库？', okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => { await deleteRemoteDB(id); message.success('已删除'); openRemote() }
  })
}

async function openTuning() {
  Object.assign(tuningDialog, { open: true, items: [], loading: true })
  try {
    const d = await fetchDBTuning()
    tuningDialog.items = d || []
  } catch (e) { message.error('无法读取性能参数') }
  finally { tuningDialog.loading = false }
}
async function applyTuning() {
  try {
    const params = {}
    tuningDialog.items.forEach((p) => { params[p.name] = p.suggested })
    const r = await applyDBTuning(params)
    message.success(r.message || '已应用建议参数（当前会话全局变量）')
    openTuning()
  } catch (e) { message.error(e.message || '应用失败') }
}

async function openTools(name) {
  Object.assign(toolsDialog, { open: true, name, tables: [], busy: '', socket: '' })
  try {
    const d = await fetchDBTables(name)
    toolsDialog.tables = d.items || []
  } catch (e) { message.error('无法读取数据表') }
}
async function runTool(action) {
  toolsDialog.busy = action
  try {
    const d = await runDBTools(toolsDialog.name, { action })
    toolsDialog.socket = (d.items || []).map((r) => `${r.table}: ${r.result}`).join('\n')
    message.success('已执行')
  } catch (e) { message.error(e.message || '执行失败') }
  finally { toolsDialog.busy = '' }
}

function confirmDelete(row) {
  Modal.confirm({
    title: `删除数据库 ${row.name}？`,
    content: '删除前会自动备份到回收站，可随时恢复。',
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => {
      try {
        await deleteDatabase(row.name)
        message.success('已删除')
        load()
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

async function onBatch() {
  if (['backup', 'inc-backup', 'delete'].includes(batchAction.value) && !selectedNames.value.length) {
    return message.warning('请先勾选数据库')
  }
  batching.value = true
  try {
    const inc = batchAction.value.startsWith('inc-')
    if (batchAction.value === 'backup-all' || batchAction.value === 'inc-backup-all') {
      const r = await backupAllDatabases(inc)
      message.success(r.message || '备份已完成')
    } else if (batchAction.value === 'delete') {
      Modal.confirm({
        title: `删除已选 ${selectedNames.value.length} 个数据库？`,
        okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
        onOk: async () => {
          for (const n of selectedNames.value) await deleteDatabase(n)
          message.success('已删除')
          selectedNames.value = []
          load()
        }
      })
    } else {
      for (const n of selectedNames.value) await backupDatabase(n, inc)
      message.success(inc ? '增量备份已完成' : '全量备份已完成')
    }
  } catch (e) { message.error(e.message || '批量操作失败') }
  finally { batching.value = false }
}

function goStore() { location.hash = '#/server/store' }

onMounted(load)
</script>

<template>
  <div class="db-page">
    <div class="db-top-tabs">
      <button class="top-tab" :class="{ active: activeTab === 'mysql' }" @click="activeTab = 'mysql'">MySQL</button>
      <button class="top-tab" :class="{ active: activeTab === 'sqlserver' }" @click="activeTab = 'sqlserver'">SQLServer</button>
      <button class="top-tab" :class="{ active: activeTab === 'mongodb' }" @click="activeTab = 'mongodb'">MongoDB</button>
      <button class="top-tab" :class="{ active: activeTab === 'redis' }" @click="activeTab = 'redis'">Redis</button>
      <button class="top-tab" :class="{ active: activeTab === 'pgsql' }" @click="activeTab = 'pgsql'">PgSQL</button>
      <button class="top-tab" :class="{ active: activeTab === 'sqlite' }" @click="activeTab = 'sqlite'">SQLite</button>
    </div>

    <RedisManage v-if="activeTab === 'redis'" />
    <EngineManage v-else-if="activeTab !== 'mysql'" :engine="activeTab" />

    <div v-else-if="!status.mysql.installed" class="p-box db-empty-box">
      <div class="empty-icon">!</div>
      <div class="empty-title">未安装 MySQL 或 MariaDB</div>
      <div class="empty-desc">安装后即可在当前页管理实例、账号和备份。</div>
      <a-button type="primary" class="empty-btn" @click="goStore">去软件商店安装</a-button>
    </div>

    <div v-else class="p-box db-shell">
      <div class="db-toolbar">
        <div class="toolbar-left">
          <a-button type="primary" class="op-btn" :disabled="!canManage" @click="openCreate">
            <template #icon><PlusOutlined /></template>添加数据库
          </a-button>
          <a-button class="op-btn" @click="openRemote">远程数据库</a-button>
          <a-button class="op-btn" @click="openTrash">回收站</a-button>
          <a-button class="op-btn" @click="openTools(selectedNames[0])">查看</a-button>
          <a-button class="op-btn" @click="openEdit(selectedNames[0])">修改</a-button>
          <a-button class="op-btn" @click="rootDialog.open = true">root密码</a-button>
          <a-button class="op-btn" @click="openTuning">性能调优</a-button>
          <a-button class="op-btn" @click="openAllBackups">全部备份</a-button>
          <a-button class="op-btn" @click="openExport('', true)">导出全部</a-button>
          <a-button class="op-btn" @click="triggerImport('')">导入</a-button>
        </div>
        <div class="toolbar-right">
          <a-input v-model:value="keyword" placeholder="搜索数据库" class="search-input" allow-clear @press-enter="onSearch" />
          <a-button type="primary" class="op-btn" @click="onSearch"><template #icon><SearchOutlined /></template>搜索</a-button>
          <a-button class="op-btn icon-only" @click="load"><template #icon><ReloadOutlined /></template></a-button>
        </div>
      </div>

      <div class="db-table">
        <a-table
          :columns="columns" :data-source="paged" :loading="loading"
          :pagination="pagination" :scroll="{ x: 1120 }" row-key="name"
          :row-selection="{ selectedRowKeys: selectedNames, onChange: (k) => selectedNames = k }"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'size'">
              <span class="cell-muted">{{ record.size.toFixed(2) }} MB</span>
            </template>
            <template v-if="column.key === 'backups'">
              <button class="row-btn" @click="openBackups(record.name)">{{ record.backups }} 份</button>
            </template>
            <template v-if="column.key === 'action'">
              <div class="row-actions">
                <button class="row-btn" @click="openBackups(record.name)">管理</button>
                <button class="row-btn" @click="openAccess(record)">权限</button>
                <button class="row-btn" @click="openTools(record.name)">工具</button>
                <button class="row-btn" @click="openExport(record.name, false)">导出</button>
                <button class="row-btn" @click="triggerImport(record.name)">导入</button>
                <button class="row-btn" @click="openPassword(record)">密码</button>
                <button class="row-btn btn-danger" @click="confirmDelete(record)">删除</button>
              </div>
            </template>
          </template>
        </a-table>
      </div>

      <div class="db-footer">
        <div class="batch-bar">
          <a-select v-model:value="batchAction" :options="batchOptions" class="batch-select" />
          <a-button class="op-btn" :loading="batching" @click="onBatch">批量操作</a-button>
        </div>
        <div class="footer-total">共 {{ filtered.length }} 条</div>
      </div>
    </div>

    <!-- 添加数据库 -->
    <a-modal v-model:open="createDialog.open" title="添加数据库" ok-text="提交" cancel-text="取消" width="520" @ok="submitCreate">
      <a-form layout="vertical">
        <a-form-item label="数据库名" required><a-input v-model:value="createDialog.name" placeholder="字母开头，仅字母数字下划线" /></a-form-item>
        <a-form-item label="用户名">
          <a-input v-model:value="createDialog.user" placeholder="默认与库名相同" />
          <div class="form-hint">默认与库名相同</div>
        </a-form-item>
        <a-form-item label="密码" required>
          <a-input-password v-model:value="createDialog.password" />
          <a-button type="link" size="small" class="link-btn" @click="createDialog.password = randomPassword()">重新生成</a-button>
        </a-form-item>
        <a-form-item label="访问权限">
          <a-radio-group v-model:value="createDialog.access">
            <a-radio value="localhost">本地服务器</a-radio>
            <a-radio value="%">所有人</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="备注"><a-input v-model:value="createDialog.remark" /></a-form-item>
      </a-form>
    </a-modal>

    <!-- 修改备注 -->
    <a-modal v-model:open="editDialog.open" :title="`修改 [${editDialog.name}]`" ok-text="保存" cancel-text="取消" @ok="submitEdit">
      <a-form layout="vertical"><a-form-item label="备注"><a-input v-model:value="editDialog.remark" /></a-form-item></a-form>
    </a-modal>

    <!-- 权限 -->
    <a-modal v-model:open="accessDialog.open" :title="`数据库权限 [${accessDialog.name}]`" ok-text="保存" cancel-text="取消" @ok="submitAccess">
      <a-form layout="vertical">
        <a-form-item label="用户名"><a-input v-model:value="accessDialog.user" /></a-form-item>
        <a-form-item label="库权限">
          <a-radio-group v-model:value="accessDialog.access">
            <a-radio value="all">全部权限</a-radio>
            <a-radio value="readonly">只读</a-radio>
          </a-radio-group>
        </a-form-item>
      </a-form>
    </a-modal>

    <!-- 数据库密码 -->
    <a-modal v-model:open="passwordDialog.open" :title="`${passwordDialog.name} 的密码`" ok-text="保存" cancel-text="取消" @ok="submitPassword">
      <a-form layout="vertical">
        <a-form-item label="新密码"><a-input-password v-model:value="passwordDialog.password" /></a-form-item>
        <a-form-item label="重复密码"><a-input-password v-model:value="passwordDialog.confirm" /></a-form-item>
      </a-form>
      <div class="dialog-tip">留空则不修改</div>
    </a-modal>

    <!-- root 密码 -->
    <a-modal v-model:open="rootDialog.open" title="修改 root 密码" ok-text="保存" cancel-text="取消" @ok="submitRootPassword">
      <a-form layout="vertical">
        <a-form-item label="新密码"><a-input-password v-model:value="rootDialog.password" /></a-form-item>
        <a-form-item label="重复密码"><a-input-password v-model:value="rootDialog.confirm" /></a-form-item>
      </a-form>
      <div class="dialog-tip">当前为空密码（仅本机可连）。修改后面板会自动保存新凭据用于连接。</div>
    </a-modal>

    <!-- 导出 -->
    <a-modal v-model:open="exportDialog.open" :title="exportDialog.all ? '导出全部数据库' : `导出数据库 ${exportDialog.name}`" ok-text="导出" cancel-text="取消" @ok="submitExport">
      <a-form layout="vertical">
        <a-form-item label="格式">
          <a-select v-model:value="exportDialog.format" :options="formatOptions" />
        </a-form-item>
      </a-form>
      <div class="dialog-tip">CREATE 语句会先收成一行，再按所选格式打包。sql 为未压缩文本，gz、zip、tar、7z 为压缩包（当前版本 sql/gz 真实导出，其余按 sql 文本导出）。</div>
    </a-modal>

    <!-- 单库备份 -->
    <a-modal v-model:open="backupDialog.open" :title="`数据库备份 [${backupDialog.name}]`" :footer="null" width="820">
      <div class="backup-bar">
        <a-button type="primary" class="op-btn" @click="doBackup(backupDialog.name, false)">全量备份</a-button>
        <a-button class="op-btn" @click="doBackup(backupDialog.name, true)">增量备份</a-button>
      </div>
      <div class="dialog-tip">全量备份导出整个数据库。增量备份只导出上次备份之后有变化的表，并记下被删除的表。数据没有变化时不会生成新文件。做增量备份前，需要已有一份全量备份。</div>
      <a-table
        :columns="[
          { title: '文件名', dataIndex: 'name', key: 'name', ellipsis: true },
          { title: '类型', dataIndex: 'type', key: 'type', width: 80 },
          { title: '说明', dataIndex: 'note', key: 'note', ellipsis: true },
          { title: '备份时间', key: 'time', width: 160 },
          { title: '操作', key: 'action', width: 130 }
        ]"
        :data-source="backupDialog.items" :loading="backupDialog.loading" :pagination="false" row-key="name" size="small"
      >
        <template #emptyText>还没有备份</template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'time'">{{ fmtTime(record.time) }}</template>
          <template v-if="column.key === 'action'">
            <div class="row-actions">
              <button class="row-btn" @click="confirmRestore(backupDialog.name, record.name, record.type === '增量')">恢复</button>
              <button class="row-btn btn-danger" @click="removeBackup(backupDialog.name, record.name)">删除</button>
            </div>
          </template>
        </template>
      </a-table>
    </a-modal>

    <!-- 全部备份 -->
    <a-modal v-model:open="allBackupDialog.open" title="全部数据库备份" :footer="null" width="820">
      <a-table
        :columns="[
          { title: '数据库', dataIndex: 'database', key: 'database', width: 150 },
          { title: '文件名', dataIndex: 'name', key: 'name', ellipsis: true },
          { title: '类型', dataIndex: 'type', key: 'type', width: 80 },
          { title: '备份时间', key: 'time', width: 160 }
        ]"
        :data-source="allBackupDialog.items" :loading="allBackupDialog.loading" :pagination="false" row-key="name" size="small"
      >
        <template #emptyText>还没有备份</template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'time'">{{ fmtTime(record.time) }}</template>
        </template>
      </a-table>
    </a-modal>

    <!-- 回收站 -->
    <a-modal v-model:open="trashDialog.open" title="数据库回收站" :footer="null" width="720">
      <a-table
        :columns="[
          { title: '文件名', dataIndex: 'name', key: 'name', ellipsis: true },
          { title: '大小', key: 'size', width: 110 },
          { title: '删除时间', key: 'time', width: 160 },
          { title: '操作', key: 'action', width: 130 }
        ]"
        :data-source="trashDialog.items" :loading="trashDialog.loading" :pagination="false" row-key="name" size="small"
      >
        <template #emptyText>回收站为空</template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'size'">{{ fmtSize(record.size) }}</template>
          <template v-if="column.key === 'time'">{{ fmtTime(record.time) }}</template>
          <template v-if="column.key === 'action'">
            <div class="row-actions">
              <button class="row-btn" @click="confirmTrashRestore(record.name)">恢复</button>
              <button class="row-btn btn-danger" @click="confirmTrashClear(record.name)">清除</button>
            </div>
          </template>
        </template>
      </a-table>
    </a-modal>

    <!-- 远程数据库 -->
    <a-modal v-model:open="remoteDialog.open" title="远程数据库" :footer="null" width="720">
      <div class="dialog-tip">远程数据库只保存另一台 MySQL 的地址、账号和密码，方便在面板里查看和用 phpMyAdmin 连接。它不会在本机创建库，也不接管那台服务器上的数据。</div>
      <div class="remote-form">
        <a-input v-model:value="remoteDialog.host" placeholder="主机" style="width: 180px" />
        <a-input-number v-model:value="remoteDialog.port" :min="1" :max="65535" style="width: 100px" />
        <a-input v-model:value="remoteDialog.user" placeholder="用户" style="width: 130px" />
        <a-input-password v-model:value="remoteDialog.password" placeholder="密码" style="width: 140px" />
        <a-input v-model:value="remoteDialog.remark" placeholder="备注" style="width: 120px" />
        <a-button type="primary" class="op-btn" @click="submitRemote">添加</a-button>
      </div>
      <a-table
        :columns="[
          { title: '主机', dataIndex: 'host', key: 'host' },
          { title: '端口', dataIndex: 'port', key: 'port', width: 90 },
          { title: '用户', dataIndex: 'user', key: 'user', width: 120 },
          { title: '备注', dataIndex: 'remark', key: 'remark' },
          { title: '操作', key: 'action', width: 80 }
        ]"
        :data-source="remoteDialog.items" :pagination="false" row-key="id" size="small"
      >
        <template #emptyText>暂无远程数据库</template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'action'">
            <button class="row-btn btn-danger" @click="removeRemote(record.id)">删除</button>
          </template>
        </template>
      </a-table>
    </a-modal>

    <!-- 性能调优 -->
    <a-modal v-model:open="tuningDialog.open" title="性能调优" :footer="null" width="720">
      <div class="backup-bar"><a-button type="primary" class="op-btn" @click="applyTuning">应用建议值</a-button></div>
      <div class="dialog-tip">根据本机内存给出建议值，应用后立即 SET GLOBAL，重启数据库后需重新设置或写入配置文件。</div>
      <a-table
        :columns="[
          { title: '参数', dataIndex: 'name', key: 'name' },
          { title: '当前值', dataIndex: 'current', key: 'current', width: 180 },
          { title: '建议值', dataIndex: 'suggested', key: 'suggested', width: 180 }
        ]"
        :data-source="tuningDialog.items" :loading="tuningDialog.loading" :pagination="false" row-key="name" size="small"
      />
    </a-modal>

    <!-- 数据库工具 -->
    <a-modal v-model:open="toolsDialog.open" :title="`数据库工具 [${toolsDialog.name}]`" :footer="null" width="860">
      <div class="backup-bar">
        <a-button class="op-btn" :loading="toolsDialog.busy === 'check'" @click="runTool('check')">检查</a-button>
        <a-button class="op-btn" :loading="toolsDialog.busy === 'repair'" @click="runTool('repair')">修复</a-button>
        <a-button class="op-btn" :loading="toolsDialog.busy === 'optimize'" @click="runTool('optimize')">优化</a-button>
      </div>
      <a-table
        :columns="[
          { title: '表', dataIndex: 'name', key: 'name' },
          { title: '引擎', dataIndex: 'engine', key: 'engine', width: 110 },
          { title: '行数', dataIndex: 'rows', key: 'rows', width: 100 },
          { title: '数据', dataIndex: 'data', key: 'data', width: 110 },
          { title: '索引', dataIndex: 'index', key: 'index', width: 110 },
          { title: '合计', dataIndex: 'total', key: 'total', width: 110 },
          { title: '碎片', dataIndex: 'fragment', key: 'fragment', width: 110 }
        ]"
        :data-source="toolsDialog.tables" :pagination="false" row-key="name" size="small"
      />
      <div class="tool-tips">
        <div>检查：CHECK TABLE，用于发现表损坏</div>
        <div>修复：REPAIR TABLE，仅 MyISAM 等引擎有效</div>
        <div>优化：OPTIMIZE TABLE，回收碎片</div>
      </div>
      <pre v-if="toolsDialog.socket" class="tool-result">结果：{{ toolsDialog.socket }}</pre>
    </a-modal>

    <input ref="fileInput" type="file" accept=".sql,.gz" style="display: none" @change="onFileChange" />
  </div>
</template>

<style scoped>
.db-page { display: flex; flex-direction: column; gap: 12px; }
.db-top-tabs { display: flex; align-items: center; gap: 4px; border-bottom: 1px solid var(--p-border); }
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

.db-empty-box {
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  padding: 72px 24px; text-align: center;
}
.empty-icon {
  width: 52px; height: 52px; border-radius: 50%; display: flex; align-items: center; justify-content: center;
  background: var(--p-primary); color: #fff; font-size: 26px; font-weight: 700; margin-bottom: 16px;
}
.empty-title { font-size: 18px; font-weight: 600; color: var(--p-text); margin-bottom: 8px; }
.empty-desc { font-size: 13px; color: var(--p-text-secondary); margin-bottom: 20px; }
.empty-btn { height: 34px; }

.db-shell { overflow: hidden; }
.db-toolbar, .db-footer {
  display: flex; align-items: center; justify-content: space-between;
  flex-wrap: wrap; gap: 10px 14px; padding: 12px 16px;
}
.toolbar-left, .toolbar-right { display: flex; align-items: center; gap: 6px; flex-wrap: nowrap; }
.op-btn { height: 32px; padding: 0 10px; }
.op-btn.icon-only { width: 32px; padding: 0; }
.search-input { width: 180px; }
.db-table :deep(.ant-table-wrapper .ant-table .ant-table-thead > tr > th) {
  font-size: 13px; font-weight: 500; color: var(--p-text-secondary);
  background: transparent; border-bottom: 1px solid var(--p-border); padding: 13px 14px;
}
.db-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr > td) {
  font-size: 14px; padding: 13px 14px; border-bottom: 1px solid var(--p-border);
}
.db-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr:hover > td) { background: var(--p-surface-hover); }
.db-table :deep(.ant-table-wrapper),
.db-table :deep(.ant-spin-nested-loading),
.db-table :deep(.ant-spin-container) { background: transparent; }
.db-table :deep(.ant-pagination) { margin: 16px; }
.db-footer { border-top: 1px solid var(--p-border); }
.batch-bar { display: flex; align-items: center; gap: 8px; }
.batch-select { width: 160px; }
.footer-total { font-size: 13px; color: var(--p-text-secondary); }
.cell-muted { color: var(--p-text-secondary); font-size: 13px; }
.row-actions { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.row-btn {
  background: none; border: 0; padding: 0; cursor: pointer;
  color: var(--p-primary); font-size: 13px; white-space: nowrap;
}
.row-btn:hover { opacity: .8; }
.row-btn.btn-danger { color: var(--p-danger); }
.form-hint, .dialog-tip { font-size: 12px; color: var(--p-text-muted); line-height: 1.6; }
.dialog-tip { margin-bottom: 12px; }
.link-btn { padding: 0; height: auto; }
.backup-bar { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; }
.remote-form { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 14px; }
.tool-tips { margin-top: 12px; font-size: 12px; color: var(--p-text-muted); line-height: 1.8; }
.tool-result {
  margin-top: 10px; padding: 10px 12px; border-radius: 6px;
  background: var(--p-surface-hover); color: var(--p-text); font-size: 12px; white-space: pre-wrap;
}
</style>
