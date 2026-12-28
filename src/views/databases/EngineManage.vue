<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { PlusOutlined, SearchOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import {
  backupAllEngineDatabases, backupEngineDatabase, clearEngineTrash, createEngineDatabase,
  deleteEngineBackup, deleteEngineDatabase, exportEngineDatabase, fetchEngineAllBackups,
  fetchEngineBackups, fetchEngineCredential, fetchEngineDatabases, fetchEngineTables,
  fetchEngineTrash, fetchEnginesStatus, importEngineDatabase, restoreEngineBackup,
  restoreEngineTrash, saveEngineCredential, updateEngineDatabase
} from '../../api/databases'

const props = defineProps({ engine: { type: String, required: true } })

const engineMeta = {
  sqlserver: {
    label: 'SQLServer', userTitle: '登录名', charsetTitle: '排序规则',
    installHint: '安装 Microsoft SQL Server for Linux 与 mssql-tools（sqlcmd），设置 SA 密码后即可管理实例与数据库。',
    needAuth: true, fileOnly: false
  },
  mongodb: {
    label: 'MongoDB', userTitle: '账号', charsetTitle: '存储',
    installHint: '安装 MongoDB 社区版（mongod / mongosh），默认监听 27017，安装后即可管理数据库与集合。',
    needAuth: true, fileOnly: false
  },
  pgsql: {
    label: 'PgSQL', userTitle: '角色', charsetTitle: '编码',
    installHint: '安装 PostgreSQL（psql / pg_dump），面板通过本机 postgres 系统用户执行管理命令。',
    needAuth: true, fileOnly: false
  },
  sqlite: {
    label: 'SQLite', userTitle: '类型', charsetTitle: '编码',
    installHint: '安装 sqlite3 命令行工具后即可管理本地文件数据库，文件保存在 /opt/panel-go/data/sqlite。',
    needAuth: false, fileOnly: true
  }
}
const meta = computed(() => engineMeta[props.engine] || { label: props.engine, installHint: '', needAuth: true, fileOnly: false })

const status = reactive({ installed: false, running: false, version: '', note: '' })
const loading = ref(false)
const items = ref([])
const keyword = ref('')
const queryKeyword = ref('')
const selectedNames = ref([])
const batchAction = ref('backup')
const batching = ref(false)
const pagination = reactive({ current: 1, pageSize: 10, total: 0, showSizeChanger: true })

const columns = computed(() => [
  { title: '数据库', dataIndex: 'name', key: 'name', width: 200 },
  { title: meta.value.userTitle || '用户', dataIndex: 'user', key: 'user', width: 150 },
  { title: meta.value.charsetTitle || '字符集', dataIndex: 'charset', key: 'charset', width: 140 },
  { title: '大小', key: 'size', width: 110 },
  { title: '备注', dataIndex: 'remark', key: 'remark', ellipsis: true },
  { title: '备份', key: 'backups', width: 100 },
  { title: '操作', key: 'action', width: 280, fixed: 'right' }
])
const batchOptions = [
  { value: 'backup', label: '备份所选' },
  { value: 'backup-all', label: '备份所有库' },
  { value: 'delete', label: '删除数据库' }
]

const createDialog = reactive({ open: false, name: '', user: '', password: '', remark: '' })
const editDialog = reactive({ open: false, name: '', remark: '' })
const backupDialog = reactive({ open: false, name: '', items: [], loading: false })
const allBackupDialog = reactive({ open: false, items: [], loading: false })
const trashDialog = reactive({ open: false, items: [], loading: false })
const tablesDialog = reactive({ open: false, name: '', items: [], loading: false })
const credDialog = reactive({ open: false, password: '', confirm: '', hasPassword: false })
const importTarget = ref('')
const fileInput = ref(null)

const canManage = computed(() => status.installed && status.running)
const filtered = computed(() => {
  const q = queryKeyword.value.trim().toLowerCase()
  if (!q) return items.value
  return items.value.filter((i) => [i.name, i.user, i.remark].some((v) => String(v || '').toLowerCase().includes(q)))
})
const paged = computed(() => filtered.value.slice((pagination.current - 1) * pagination.pageSize, pagination.current * pagination.pageSize))
const objectTitle = computed(() => (props.engine === 'mongodb' ? '集合' : '数据表'))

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

async function loadStatus() {
  try {
    const all = await fetchEnginesStatus()
    Object.assign(status, all[props.engine] || {})
  } catch (e) {
    status.installed = false
    status.running = false
  }
}
async function load() {
  if (!canManage.value) {
    items.value = []
    pagination.total = 0
    return
  }
  loading.value = true
  try {
    const data = await fetchEngineDatabases(props.engine)
    items.value = data.items || []
    pagination.total = items.value.length
    selectedNames.value = selectedNames.value.filter((n) => items.value.some((i) => i.name === n))
  } catch (e) {
    message.error(e.message || `无法读取 ${meta.value.label} 数据库`)
  } finally {
    loading.value = false
  }
}
async function reload() {
  await loadStatus()
  await load()
}
function onSearch() {
  queryKeyword.value = keyword.value.trim()
  pagination.current = 1
}

function openCreate() {
  Object.assign(createDialog, {
    open: true, name: '', user: '', password: randomPassword(), remark: ''
  })
}
async function submitCreate() {
  const name = createDialog.name.trim()
  const user = meta.value.fileOnly ? 'local' : (createDialog.user.trim() || name)
  const password = meta.value.fileOnly ? randomPassword() : createDialog.password
  if (!/^[A-Za-z][A-Za-z0-9_]{0,63}$/.test(name) || !/^[A-Za-z][A-Za-z0-9_]{0,63}$/.test(user)) {
    return message.warning('数据库名和用户名需为字母开头，只能包含字母、数字和下划线')
  }
  if (!meta.value.fileOnly && (password.length < 8 || password.length > 128)) {
    return message.warning('密码需为 8 到 128 位，且不能换行')
  }
  try {
    await createEngineDatabase(props.engine, { name, user, password, access: 'localhost', remark: createDialog.remark })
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
    await updateEngineDatabase(props.engine, editDialog.name, { remark: editDialog.remark })
    message.success('备注已保存')
    editDialog.open = false
    load()
  } catch (e) { message.error(e.message || '保存失败') }
}

async function openBackups(name) {
  Object.assign(backupDialog, { open: true, name, items: [], loading: true })
  try {
    const d = await fetchEngineBackups(props.engine, name)
    backupDialog.items = d.items || []
  } catch (e) { message.error('无法读取备份') }
  finally { backupDialog.loading = false }
}
async function doBackup(name, reloadList = true) {
  try {
    const r = await backupEngineDatabase(props.engine, name)
    message.success(r.message || '备份已完成')
    if (reloadList) openBackups(name)
    load()
  } catch (e) { message.error(e.message || '备份失败') }
}
function confirmRestore(name, file) {
  Modal.confirm({
    title: `恢复备份 ${file}？`,
    content: `会用这份备份覆盖 ${name} 中的现有数据。`,
    okText: '恢复', cancelText: '取消',
    onOk: async () => {
      try {
        await restoreEngineBackup(props.engine, name, file)
        message.success('已恢复')
        load()
      } catch (e) { message.error(e.message || '恢复失败') }
    }
  })
}
function removeBackup(name, file) {
  Modal.confirm({
    title: `删除备份 ${file}？`, okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => { await deleteEngineBackup(props.engine, name, file); message.success('已删除'); openBackups(name); load() }
  })
}

async function openAllBackups() {
  Object.assign(allBackupDialog, { open: true, items: [], loading: true })
  try {
    const d = await fetchEngineAllBackups(props.engine)
    allBackupDialog.items = d.items || []
  } catch (e) { message.error('无法读取备份') }
  finally { allBackupDialog.loading = false }
}

async function openTrash() {
  Object.assign(trashDialog, { open: true, items: [], loading: true })
  try {
    const d = await fetchEngineTrash(props.engine)
    trashDialog.items = d.items || []
  } catch (e) { message.error('无法读取回收站') }
  finally { trashDialog.loading = false }
}
function confirmTrashRestore(file) {
  Modal.confirm({
    title: `恢复 ${file}？`, okText: '恢复', cancelText: '取消',
    onOk: async () => {
      try {
        await restoreEngineTrash(props.engine, file)
        message.success('数据库已从回收站恢复')
        openTrash(); load()
      } catch (e) { message.error(e.message || '恢复失败') }
    }
  })
}
function confirmTrashClear(file) {
  Modal.confirm({
    title: `清除 ${file}？`, okText: '清除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => { await clearEngineTrash(props.engine, file); message.success('已从回收站清除'); openTrash() }
  })
}

async function openTables(name) {
  if (!name) return message.warning('请先勾选数据库')
  Object.assign(tablesDialog, { open: true, name, items: [], loading: true })
  try {
    const d = await fetchEngineTables(props.engine, name)
    tablesDialog.items = d.items || []
  } catch (e) { message.error('无法读取' + objectTitle.value) }
  finally { tablesDialog.loading = false }
}

async function openCredential() {
  try {
    const d = await fetchEngineCredential(props.engine)
    credDialog.hasPassword = !!d.hasPassword
  } catch (e) { credDialog.hasPassword = false }
  Object.assign(credDialog, { open: true, password: '', confirm: '' })
}
async function submitCredential() {
  if (!credDialog.password) return message.warning('请填写 SA 密码')
  if (credDialog.password !== credDialog.confirm) return message.warning('两次输入的密码不一致')
  try {
    await saveEngineCredential(props.engine, credDialog.password)
    message.success('SA 密码已验证并保存')
    credDialog.open = false
    load()
  } catch (e) { message.error(e.message || '保存 SA 密码失败') }
}

async function doExport(name) {
  try {
    await exportEngineDatabase(props.engine, name)
    message.success('已开始下载')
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
  if (['mongodb', 'sqlserver'].includes(props.engine) && !importTarget.value) {
    return message.warning('请先勾选要导入的目标数据库')
  }
  try {
    await importEngineDatabase(props.engine, file, importTarget.value)
    message.success('导入完成')
    load()
  } catch (err) {
    message.error(err.message || '导入失败')
  }
}

function confirmDelete(row) {
  Modal.confirm({
    title: `删除数据库 ${row.name}？`,
    content: '删除前会自动备份到回收站，可随时恢复。',
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => {
      try {
        await deleteEngineDatabase(props.engine, row.name)
        message.success('已删除')
        load()
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

async function onBatch() {
  if (['backup', 'delete'].includes(batchAction.value) && !selectedNames.value.length) {
    return message.warning('请先勾选数据库')
  }
  batching.value = true
  try {
    if (batchAction.value === 'backup-all') {
      const r = await backupAllEngineDatabases(props.engine)
      message.success(r.message || '备份已完成')
    } else if (batchAction.value === 'delete') {
      Modal.confirm({
        title: `删除已选 ${selectedNames.value.length} 个数据库？`,
        okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
        onOk: async () => {
          for (const n of selectedNames.value) await deleteEngineDatabase(props.engine, n)
          message.success('已删除')
          selectedNames.value = []
          load()
        }
      })
    } else {
      for (const n of selectedNames.value) await backupEngineDatabase(props.engine, n)
      message.success('全量备份已完成')
    }
  } catch (e) { message.error(e.message || '批量操作失败') }
  finally { batching.value = false }
}

function goStore() { location.hash = '#/server/store' }

watch(() => props.engine, () => {
  keyword.value = ''; queryKeyword.value = ''
  selectedNames.value = []
  pagination.current = 1
  reload()
})
onMounted(reload)
</script>

<template>
  <div class="db-page">
    <div v-if="!status.installed" class="p-box db-empty-box">
      <div class="empty-icon">!</div>
      <div class="empty-title">未安装 {{ meta.label }}</div>
      <div class="empty-desc">{{ meta.installHint }}</div>
      <a-button type="primary" class="empty-btn" @click="goStore">去软件商店安装</a-button>
    </div>

    <div v-else-if="!status.running" class="p-box db-empty-box">
      <div class="empty-icon">!</div>
      <div class="empty-title">{{ meta.label }} 服务未启动</div>
      <div class="empty-desc">请在「软件商店」启动 {{ meta.label }} 服务，或检查系统服务状态后刷新本页。</div>
      <a-button type="primary" class="empty-btn" @click="reload">重新检测</a-button>
    </div>

    <div v-else class="p-box db-shell">
      <div class="engine-status-bar">
        <span class="status-dot" />
        <span class="status-name">{{ meta.label }}</span>
        <span class="status-version">{{ status.version || '已就绪' }}</span>
        <span class="status-note">{{ status.note }}</span>
      </div>

      <div class="db-toolbar">
        <div class="toolbar-left">
          <a-button type="primary" class="op-btn" @click="openCreate">
            <template #icon><PlusOutlined /></template>添加数据库
          </a-button>
          <a-button v-if="engine === 'sqlserver'" class="op-btn" @click="openCredential">SA密码</a-button>
          <a-button class="op-btn" @click="openAllBackups">全部备份</a-button>
          <a-button class="op-btn" @click="openTrash">回收站</a-button>
          <a-button class="op-btn" @click="openTables(selectedNames[0])">{{ objectTitle }}</a-button>
          <a-button class="op-btn" @click="openEdit(selectedNames[0])">修改</a-button>
          <a-button class="op-btn" @click="triggerImport(selectedNames[0] || '')">导入</a-button>
          <a-button class="op-btn" @click="reload"><template #icon><ReloadOutlined /></template>刷新</a-button>
        </div>
        <div class="toolbar-right">
          <a-input v-model:value="keyword" placeholder="搜索数据库" class="search-input" allow-clear @press-enter="onSearch" />
          <a-button type="primary" class="op-btn" @click="onSearch"><template #icon><SearchOutlined /></template>搜索</a-button>
        </div>
      </div>

      <div class="db-table">
        <a-table
          :columns="columns" :data-source="paged" :loading="loading"
          :pagination="pagination" :scroll="{ x: 1080 }" row-key="name"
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
                <button class="row-btn" @click="openTables(record.name)">{{ objectTitle }}</button>
                <button class="row-btn" @click="doExport(record.name)">导出</button>
                <button class="row-btn" @click="triggerImport(record.name)">导入</button>
                <button class="row-btn" @click="openEdit(record)">备注</button>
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
    <a-modal v-model:open="createDialog.open" :title="`添加 ${meta.label} 数据库`" ok-text="提交" cancel-text="取消" width="520" @ok="submitCreate">
      <a-form layout="vertical">
        <a-form-item label="数据库名" required><a-input v-model:value="createDialog.name" placeholder="字母开头，仅字母数字下划线" /></a-form-item>
        <template v-if="!meta.fileOnly">
          <a-form-item label="用户名">
            <a-input v-model:value="createDialog.user" placeholder="默认与库名相同" />
            <div class="form-hint">默认与库名相同，同时创建访问账号</div>
          </a-form-item>
          <a-form-item label="密码" required>
            <a-input-password v-model:value="createDialog.password" />
            <a-button type="link" size="small" class="link-btn" @click="createDialog.password = randomPassword()">重新生成</a-button>
          </a-form-item>
        </template>
        <a-form-item label="备注"><a-input v-model:value="createDialog.remark" /></a-form-item>
      </a-form>
    </a-modal>

    <!-- 修改备注 -->
    <a-modal v-model:open="editDialog.open" :title="`修改 [${editDialog.name}]`" ok-text="保存" cancel-text="取消" @ok="submitEdit">
      <a-form layout="vertical"><a-form-item label="备注"><a-input v-model:value="editDialog.remark" /></a-form-item></a-form>
    </a-modal>

    <!-- SA 密码 -->
    <a-modal v-model:open="credDialog.open" title="设置 SQLServer SA 密码" ok-text="验证并保存" cancel-text="取消" @ok="submitCredential">
      <a-form layout="vertical">
        <a-form-item label="SA 密码"><a-input-password v-model:value="credDialog.password" /></a-form-item>
        <a-form-item label="重复密码"><a-input-password v-model:value="credDialog.confirm" /></a-form-item>
      </a-form>
      <div class="dialog-tip">{{ credDialog.hasPassword ? '已保存 SA 密码，重新输入可更新并立即验证连接。' : '首次使用需填写安装时设置的 SA 密码，面板会验证连接后安全保存。' }}</div>
    </a-modal>

    <!-- 单库备份 -->
    <a-modal v-model:open="backupDialog.open" :title="`数据库备份 [${backupDialog.name}]`" :footer="null" width="800">
      <div class="backup-bar">
        <a-button type="primary" class="op-btn" @click="doBackup(backupDialog.name)">全量备份</a-button>
        <a-button class="op-btn" @click="doExport(backupDialog.name)">下载备份文件</a-button>
      </div>
      <div class="dialog-tip">全量备份通过 {{ meta.label }} 原生工具导出，恢复会用备份内容覆盖当前数据库。</div>
      <a-table
        :columns="[
          { title: '文件名', dataIndex: 'name', key: 'name', ellipsis: true },
          { title: '大小', key: 'size', width: 110 },
          { title: '备份时间', key: 'time', width: 160 },
          { title: '操作', key: 'action', width: 130 }
        ]"
        :data-source="backupDialog.items" :loading="backupDialog.loading" :pagination="false" row-key="name" size="small"
      >
        <template #emptyText>还没有备份</template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'size'">{{ fmtSize(record.size) }}</template>
          <template v-if="column.key === 'time'">{{ fmtTime(record.time) }}</template>
          <template v-if="column.key === 'action'">
            <div class="row-actions">
              <button class="row-btn" @click="confirmRestore(backupDialog.name, record.name)">恢复</button>
              <button class="row-btn btn-danger" @click="removeBackup(backupDialog.name, record.name)">删除</button>
            </div>
          </template>
        </template>
      </a-table>
    </a-modal>

    <!-- 全部备份 -->
    <a-modal v-model:open="allBackupDialog.open" title="全部数据库备份" :footer="null" width="800">
      <a-table
        :columns="[
          { title: '数据库', dataIndex: 'database', key: 'database', width: 150 },
          { title: '文件名', dataIndex: 'name', key: 'name', ellipsis: true },
          { title: '大小', key: 'size', width: 110 },
          { title: '备份时间', key: 'time', width: 160 }
        ]"
        :data-source="allBackupDialog.items" :loading="allBackupDialog.loading" :pagination="false" row-key="name" size="small"
      >
        <template #emptyText>还没有备份</template>
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'size'">{{ fmtSize(record.size) }}</template>
          <template v-if="column.key === 'time'">{{ fmtTime(record.time) }}</template>
        </template>
      </a-table>
    </a-modal>

    <!-- 回收站 -->
    <a-modal v-model:open="trashDialog.open" title="数据库回收站" :footer="null" width="700">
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

    <!-- 数据表 / 集合 -->
    <a-modal v-model:open="tablesDialog.open" :title="`${objectTitle} [${tablesDialog.name}]`" :footer="null" width="640">
      <a-table
        :columns="[
          { title: '名称', dataIndex: 'name', key: 'name' },
          { title: '类型', dataIndex: 'kind', key: 'kind', width: 140 }
        ]"
        :data-source="tablesDialog.items" :loading="tablesDialog.loading" :pagination="false" row-key="name" size="small"
      >
        <template #emptyText>暂无{{ objectTitle }}</template>
      </a-table>
    </a-modal>

    <input ref="fileInput" type="file" accept=".sql,.gz,.archive,.bak,.db" style="display: none" @change="onFileChange" />
  </div>
</template>

<style scoped>
.db-page { display: flex; flex-direction: column; gap: 12px; }
.db-empty-box {
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  padding: 72px 24px; text-align: center;
}
.empty-icon {
  width: 52px; height: 52px; border-radius: 50%; display: flex; align-items: center; justify-content: center;
  background: var(--p-primary); color: #fff; font-size: 26px; font-weight: 700; margin-bottom: 16px;
}
.empty-title { font-size: 18px; font-weight: 600; color: var(--p-text); margin-bottom: 8px; }
.empty-desc { font-size: 13px; color: var(--p-text-secondary); margin-bottom: 20px; max-width: 520px; line-height: 1.6; }
.empty-btn { height: 34px; }

.db-shell { overflow: hidden; }
.engine-status-bar {
  display: flex; align-items: center; gap: 8px; padding: 10px 16px;
  border-bottom: 1px solid var(--p-border); font-size: 13px; color: var(--p-text-secondary);
}
.status-dot { width: 7px; height: 7px; border-radius: 50%; background: #52c41a; }
.status-name { font-weight: 600; color: var(--p-text); }
.status-version { color: var(--p-text-secondary); }
.status-note { margin-left: auto; color: var(--p-text-muted); }
.db-toolbar, .db-footer {
  display: flex; align-items: center; justify-content: space-between;
  flex-wrap: wrap; gap: 10px 14px; padding: 12px 16px;
}
.toolbar-left, .toolbar-right { display: flex; align-items: center; gap: 6px; flex-wrap: nowrap; }
.op-btn { height: 32px; padding: 0 10px; }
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
</style>
