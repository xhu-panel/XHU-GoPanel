<script setup>
import { onMounted, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  AlertOutlined, BgColorsOutlined, CheckCircleOutlined, CloseCircleOutlined,
  CopyOutlined, DatabaseOutlined, DeleteOutlined,
  DownloadOutlined, ExclamationCircleOutlined, HddOutlined, InfoCircleOutlined,
  KeyOutlined, LockOutlined, ReloadOutlined, RocketOutlined, SaveOutlined,
  SettingOutlined, UploadOutlined, UserOutlined
} from '@ant-design/icons-vue'
import { useAppStore } from '../../store/app'
import { panelEntryPrefix } from '../../api/client'
import {
  backupDownloadUrl, changeAdminPassword, checkPanelUpdate, clearOtherSessions,
  createBackup, deleteBackup, fetchBackups, fetchSettings, fetchUpdateStatus,
  restartPanel, restoreBackup, rollbackPanelUpdate, startPanelUpdate, updateSettings
} from '../../api/settings'

const { state, setDark } = useAppStore()
const loading = ref(false)
const saving = ref(false)
const backupSaving = ref(false)
const pwdSaving = ref(false)
const activeTab = ref('base')
const entryPrefix = panelEntryPrefix()
const panelUrl = location.origin + entryPrefix + '/'
const info = reactive({
  panelName: '熙弧面板', theme: 'dark', autoBackup: 'off', backupKeep: 7,
  lastBackupAt: 0, adminUser: '', authEnabled: true, credentialMode: 'PBKDF2-SHA256',
  sessionTTLHours: 24, onlineSessions: 1, httpPort: '', panelEntry: '', backendAddr: '127.0.0.1:8777',
  serviceStatus: 'active', nginxStatus: 'active', dataDir: '/opt/panel-go/data',
  backupDir: '/opt/panel-go/backups', backupCount: 0, version: '', goVersion: '',
  updateEngineReady: false, hostname: '', uptimeSeconds: 0
})
const form = reactive({ panelName: '熙弧面板', theme: 'dark', autoBackup: 'off', backupKeep: 7 })
const backups = ref([])
const pwd = reactive({ oldPassword: '', newPassword: '', confirmPassword: '' })
const checking = ref(false)
const updateInfo = reactive({ currentVersion: '', latestVersion: '', hasUpdate: false, releaseNotes: '', releaseUrl: '', publishedAt: '', assetsReady: false, engineReady: false, error: '' })
const updateStatus = reactive({ running: false, step: '', progress: 0, fromVersion: '', toVersion: '', success: false, error: '', backup: '', logs: [], engineReady: false, backups: [] })
const targetVersion = ref('')
const rollbackTarget = ref('')
let pollTimer = null
let wasRunning = false
const bootstrapCmd = 'wget -qO- https://raw.githubusercontent.com/xhu-panel/XHU-GoPanel/main/scripts/update.sh | sudo bash'

const themeCards = [
  { key: 'dark', label: '深色模式', desc: '深蓝灰侧栏 · 暗色内容区' },
  { key: 'light', label: '浅色模式', desc: '纯白侧栏 · 浅灰内容区' }
]
const backupOptions = [
  { value: 'off', label: '关闭自动备份' },
  { value: 'daily', label: '每天自动备份' },
  { value: 'weekly', label: '每周自动备份' }
]
const autoBackupText = { off: '手动备份', daily: '每天', weekly: '每周' }

watch(() => state.dark, (v) => { form.theme = v ? 'dark' : 'light' })

function fmtTime(ms) {
  if (!ms) return '-'
  return new Date(ms).toLocaleString('zh-CN', { hour12: false })
}
function fmtSize(bytes) {
  if (!bytes) return '0 B'
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / 1024 / 1024).toFixed(2) + ' MB'
}
function fmtUptime(sec) {
  if (!sec) return '-'
  const d = Math.floor(sec / 86400)
  const h = Math.floor((sec % 86400) / 3600)
  const m = Math.floor((sec % 3600) / 60)
  return (d ? d + ' 天 ' : '') + h + ' 小时 ' + m + ' 分'
}

async function loadAll() {
  loading.value = true
  try {
    const [s, b] = await Promise.all([fetchSettings(), fetchBackups()])
    Object.assign(info, s)
    Object.assign(form, {
      panelName: s.panelName, theme: state.dark ? 'dark' : 'light',
      autoBackup: s.autoBackup, backupKeep: s.backupKeep
    })
    backups.value = b.items || []
    document.title = s.panelName || '熙弧面板'
  } catch (e) {
    message.error(e.message || '加载面板设置失败')
  } finally {
    loading.value = false
  }
}

function pickTheme(key) {
  form.theme = key
  setDark(key === 'dark')
}

async function saveBase() {
  const name = form.panelName.trim()
  if (!name || name.length > 24) return message.warning('面板名称需为 1-24 个字符')
  saving.value = true
  try {
    const s = await updateSettings({ panelName: name, theme: form.theme })
    Object.assign(info, s)
    document.title = s.panelName
    message.success('面板设置已保存')
  } catch (e) { message.error(e.message || '保存失败') }
  finally { saving.value = false }
}

async function saveBackupPolicy() {
  backupSaving.value = true
  try {
    const s = await updateSettings({ autoBackup: form.autoBackup, backupKeep: Number(form.backupKeep) })
    Object.assign(info, s)
    message.success('备份策略已保存')
  } catch (e) { message.error(e.message || '保存备份策略失败') }
  finally { backupSaving.value = false }
}

async function onQuickBackup() {
  try {
    const res = await createBackup()
    backups.value = res.items || []
    info.backupCount = backups.value.length
    message.success('已创建备份：' + res.name)
  } catch (e) { message.error(e.message || '创建备份失败') }
}

function onRestore(item) {
  Modal.confirm({
    title: `恢复备份 ${item.name}？`,
    content: '恢复前会自动为当前状态创建一份安全备份；恢复范围仅包括 /opt/panel-go/data 业务数据，不会覆盖当前管理员密码（panel.env），完成后面板服务将自动重启并需要重新登录。',
    okText: '确认恢复', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await restoreBackup(item.name)
        message.success('恢复完成，面板服务正在重启，请稍后刷新并重新登录', 6)
        setTimeout(() => location.reload(), 3500)
      } catch (e) { message.error(e.message || '恢复失败') }
    }
  })
}

function onDeleteBackup(item) {
  Modal.confirm({
    title: `删除备份 ${item.name}？`,
    content: '删除后该备份文件无法找回，当前面板数据不受影响。',
    okText: '确认删除', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        const res = await deleteBackup(item.name)
        backups.value = res.items || []
        info.backupCount = backups.value.length
        message.success('备份已删除')
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

async function submitPassword() {
  if (!pwd.oldPassword) return message.warning('请输入当前密码')
  if (pwd.newPassword.length < 8 || pwd.newPassword.length > 72) return message.warning('新密码需为 8-72 位')
  if (!/[a-zA-Z]/.test(pwd.newPassword) || !/[0-9]/.test(pwd.newPassword)) return message.warning('新密码需同时包含字母和数字')
  if (pwd.newPassword !== pwd.confirmPassword) return message.warning('两次输入的新密码不一致')
  pwdSaving.value = true
  try {
    const res = await changeAdminPassword({ oldPassword: pwd.oldPassword, newPassword: pwd.newPassword })
    pwd.oldPassword = pwd.newPassword = pwd.confirmPassword = ''
    await loadAll()
    message.success('管理员密码已更新，已退出 ' + (res.sessionsCleared || 0) + ' 个其他设备的会话', 5)
  } catch (e) { message.error(e.message || '修改密码失败') }
  finally { pwdSaving.value = false }
}

async function onClearSessions() {
  Modal.confirm({
    title: '退出其他设备登录？',
    content: '将立即失效除当前浏览器外的全部面板会话，需要重新输入密码登录。',
    okText: '确认退出', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        const res = await clearOtherSessions()
        await loadAll()
        message.success('已退出 ' + (res.sessionsCleared || 0) + ' 个其他会话')
      } catch (e) { message.error(e.message || '操作失败') }
    }
  })
}

function onRestart() {
  Modal.confirm({
    title: '重启面板服务？',
    content: '重启期间接口会短暂中断，内存中的登录会话将失效，完成后需重新登录。',
    okText: '确认重启', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await restartPanel()
        message.success('面板服务正在重启，请稍后刷新页面', 5)
        setTimeout(() => location.reload(), 3500)
      } catch (e) { message.error(e.message || '重启失败') }
    }
  })
}

async function loadUpdateCheck() {
  checking.value = true
  try {
    const d = await checkPanelUpdate()
    Object.assign(updateInfo, d)
  } catch (e) {
    updateInfo.error = e.message || '检查更新失败'
  } finally {
    checking.value = false
  }
}

async function loadUpdateStatus() {
  try {
    const d = await fetchUpdateStatus()
    Object.assign(updateStatus, d)
    if (!rollbackTarget.value && d.backups && d.backups.length) rollbackTarget.value = d.backups[0]
    if (d.running) wasRunning = true
    if (!d.running && wasRunning) {
      wasRunning = false
      stopPolling()
      await loadAll()
      await loadUpdateCheck()
      if (d.success) message.success('面板更新完成，端口、安全入口与账号密码均保持不变', 6)
      else message.error('面板更新失败：' + (d.error || '请查看更新日志'), 6)
    }
  } catch (e) { /* 服务重启期间短暂不可用，等待下一轮轮询 */ }
}

function stopPolling() {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
}
function startPolling() {
  stopPolling()
  pollTimer = setInterval(loadUpdateStatus, 1200)
}

function onStartUpdate() {
  const ver = targetVersion.value.trim()
  Modal.confirm({
    title: `更新面板至 ${ver || updateInfo.latestVersion || '最新版'}？`,
    content: '更新前会自动备份当前面板程序、UI 与凭据；全程保留随机端口、8 位安全入口、管理员账号密码及全部业务数据，失败自动回滚。更新完成后需重新登录。',
    okText: '开始更新', cancelText: '取消',
    async onOk() {
      try {
        await startPanelUpdate(ver)
        wasRunning = true
        updateStatus.running = true
        startPolling()
        message.info('面板更新已启动，可在下方查看实时进度与日志', 4)
      } catch (e) { message.error(e.message || '启动更新失败') }
    }
  })
}

function onRollback() {
  Modal.confirm({
    title: `回滚到 ${rollbackTarget.value || '最近一次更新前'}？`,
    content: '仅恢复更新前的面板程序与 UI，保留当前随机端口、安全入口、账号密码及全部业务数据；回滚完成后需重新登录。',
    okText: '确认回滚', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await rollbackPanelUpdate(rollbackTarget.value || '')
        wasRunning = true
        updateStatus.running = true
        startPolling()
        message.info('回滚已启动', 4)
      } catch (e) { message.error(e.message || '启动回滚失败') }
    }
  })
}

async function copyBootstrap() {
  try {
    await navigator.clipboard.writeText(bootstrapCmd)
    message.success('引导命令已复制')
  } catch (e) { message.warning('复制失败，请手动选择命令') }
}

onMounted(async () => {
  await loadAll()
  await Promise.all([loadUpdateCheck(), loadUpdateStatus()])
  if (updateStatus.running) { wasRunning = true; startPolling() }
})
onBeforeUnmount(stopPolling)
</script>

<template>
  <div class="set-page">
    <div class="set-stats">
      <section class="p-box set-stat">
        <span class="stat-icon" :class="info.serviceStatus === 'active' ? 'ok' : 'danger'">
          <CheckCircleOutlined v-if="info.serviceStatus === 'active'" />
          <CloseCircleOutlined v-else />
        </span>
        <div>
          <div class="stat-num stat-text">{{ info.serviceStatus === 'active' ? '运行中' : '异常' }}</div>
          <div class="stat-label">面板服务</div>
        </div>
      </section>
      <section class="p-box set-stat">
        <span class="stat-icon info"><LockOutlined /></span>
        <div>
          <div class="stat-num stat-text">{{ info.authEnabled ? '已启用' : '未启用' }}</div>
          <div class="stat-label">登录鉴权 · {{ info.credentialMode }}</div>
        </div>
      </section>
      <section class="p-box set-stat">
        <span class="stat-icon"><BgColorsOutlined /></span>
        <div>
          <div class="stat-num stat-text">{{ form.theme === 'dark' ? '深色' : '浅色' }}</div>
          <div class="stat-label">当前主题 · {{ info.onlineSessions }} 个在线会话</div>
        </div>
      </section>
      <section class="p-box set-stat">
        <span class="stat-icon ok"><DatabaseOutlined /></span>
        <div>
          <div class="stat-num">{{ info.backupCount }}</div>
          <div class="stat-label">数据备份 · {{ autoBackupText[info.autoBackup] || '手动备份' }}</div>
        </div>
      </section>
    </div>

    <div class="p-box set-shell">
      <a-tabs v-model:activeKey="activeTab">
        <a-tab-pane key="base" tab="面板设置">
          <div class="set-grid">
            <div class="set-col">
              <div class="field-title"><SettingOutlined /> 基础信息</div>
              <a-form layout="vertical" class="set-form">
                <a-form-item label="面板名称" :extra="`用于浏览器标签页标题，1-24 个字符`">
                  <a-input v-model:value="form.panelName" maxlength="24" placeholder="如 熙弧面板" />
                </a-form-item>
                <a-form-item label="访问地址">
                  <a-input :value="panelUrl" readonly />
                </a-form-item>
                <a-form-item label="面板入口 / 后端监听">
                  <div class="kv-row"><code>http://…:{{ info.httpPort }}/{{ info.panelEntry }}/</code><code>{{ info.backendAddr }}</code></div>
                </a-form-item>
                <a-form-item label="面板数据目录">
                  <code>{{ info.dataDir }}</code>
                </a-form-item>
                <a-form-item>
                  <a-button type="primary" :loading="saving" @click="saveBase">
                    <template #icon><SaveOutlined /></template>保存设置
                  </a-button>
                </a-form-item>
              </a-form>
            </div>
            <div class="set-col">
              <div class="field-title"><BgColorsOutlined /> 外观主题</div>
              <div class="theme-cards">
                <button
                  v-for="c in themeCards" :key="c.key" type="button"
                  class="theme-card" :class="[c.key, { active: form.theme === c.key }]"
                  @click="pickTheme(c.key)"
                >
                  <span class="theme-preview"><i /><i /><i /></span>
                  <span class="theme-meta"><b>{{ c.label }}</b><small>{{ c.desc }}</small></span>
                  <CheckCircleOutlined v-if="form.theme === c.key" class="theme-check" />
                </button>
              </div>
              <div class="set-tip"><InfoCircleOutlined /> 切换主题立即生效并同步顶栏；如需保存到服务端，请点击左侧「保存设置」。</div>
            </div>
          </div>
        </a-tab-pane>

        <a-tab-pane key="account" tab="管理员账号">
          <div class="set-grid">
            <div class="set-col">
              <div class="field-title"><UserOutlined /> 账号信息</div>
              <div class="info-list">
                <div><span>登录账号</span><code>{{ info.adminUser }}</code></div>
                <div><span>凭据存储</span><code>{{ info.credentialMode }}</code></div>
                <div><span>会话有效期</span><code>{{ info.sessionTTLHours }} 小时</code></div>
                <div><span>在线会话数</span><code>{{ info.onlineSessions }}</code></div>
                <div><span>登录保护</span><code>HttpOnly Cookie · 同 IP 频率限制</code></div>
              </div>
              <a-button class="session-btn" @click="onClearSessions">
                <template #icon><AlertOutlined /></template>退出其他设备会话
              </a-button>
              <div class="set-tip"><InfoCircleOutlined /> 建议定期更换密码；修改密码后其他设备的登录会话会自动失效。</div>
            </div>
            <div class="set-col">
              <div class="field-title"><KeyOutlined /> 修改登录密码</div>
              <a-form layout="vertical" class="set-form">
                <a-form-item label="当前密码">
                  <a-input-password v-model:value="pwd.oldPassword" placeholder="请输入当前密码" autocomplete="current-password" />
                </a-form-item>
                <a-form-item label="新密码" extra="8-72 位，须同时包含字母和数字">
                  <a-input-password v-model:value="pwd.newPassword" placeholder="请输入新密码" autocomplete="new-password" />
                </a-form-item>
                <a-form-item label="确认新密码">
                  <a-input-password v-model:value="pwd.confirmPassword" placeholder="请再次输入新密码" autocomplete="new-password" />
                </a-form-item>
                <a-form-item>
                  <a-button type="primary" :loading="pwdSaving" @click="submitPassword">
                    <template #icon><LockOutlined /></template>更新密码
                  </a-button>
                </a-form-item>
              </a-form>
            </div>
          </div>
        </a-tab-pane>

        <a-tab-pane key="backup" tab="数据备份">
          <div class="set-bar">
            <a-button type="primary" @click="onQuickBackup"><template #icon><UploadOutlined /></template>立即备份</a-button>
            <span class="bar-label">自动备份</span>
            <a-select v-model:value="form.autoBackup" :options="backupOptions" class="bar-select" />
            <span class="bar-label">保留份数</span>
            <a-input-number v-model:value="form.backupKeep" :min="1" :max="30" class="bar-num" />
            <a-button :loading="backupSaving" @click="saveBackupPolicy"><template #icon><SaveOutlined /></template>保存策略</a-button>
            <span class="bar-hint">备份目录 {{ info.backupDir }} · 最近备份 {{ fmtTime(info.lastBackupAt) }}</span>
          </div>
          <a-alert type="info" show-icon class="set-alert" message="备份包含站点、数据库、计划任务、防火墙与安全等面板数据，不包含应用日志；恢复时不会覆盖当前管理员密码，并会先自动留存一份安全备份。" />
          <a-table class="p-panel-table set-backup-table" :data-source="backups" row-key="name" :loading="loading" :pagination="{ pageSize: 10, hideOnSinglePage: true }">
            <a-table-column title="备份文件" ellipsis>
              <template #default="{ record }"><code>{{ record.name }}</code></template>
            </a-table-column>
            <a-table-column title="大小" :width="120" align="center">
              <template #default="{ record }">{{ fmtSize(record.size) }}</template>
            </a-table-column>
            <a-table-column title="创建时间" :width="200">
              <template #default="{ record }">{{ fmtTime(record.createdAt) }}</template>
            </a-table-column>
            <a-table-column title="操作" :width="255" align="center">
              <template #default="{ record }">
                <a-button size="small" type="link" :href="backupDownloadUrl(record.name)" download>
                  <DownloadOutlined />下载
                </a-button>
                <a-button size="small" type="link" @click="onRestore(record)">
                  <ReloadOutlined />恢复
                </a-button>
                <a-button size="small" type="link" danger @click="onDeleteBackup(record)">
                  <DeleteOutlined />删除
                </a-button>
              </template>
            </a-table-column>
          </a-table>
          <div v-if="!backups.length" class="set-empty">暂无备份，点击「立即备份」生成第一份面板数据快照。</div>
        </a-tab-pane>

        <a-tab-pane key="update" tab="面板更新">
          <div class="update-head">
            <div class="update-ver">
              <span class="update-label">当前版本</span>
              <code>{{ info.version }}</code>
            </div>
            <div class="update-ver">
              <span class="update-label">最新版本</span>
              <code>{{ updateInfo.latestVersion || '未获取' }}</code>
              <a-tag v-if="updateInfo.hasUpdate" color="orange">可更新</a-tag>
              <a-tag v-else-if="updateInfo.latestVersion" color="green">已是最新</a-tag>
            </div>
            <a-button :loading="checking" @click="loadUpdateCheck">
              <template #icon><ReloadOutlined /></template>检查更新
            </a-button>
            <a-input v-model:value="targetVersion" class="update-ver-input" placeholder="指定版本，如 v1.4.0（可选）" allow-clear />
            <a-button type="primary" :disabled="updateStatus.running" @click="onStartUpdate">
              <template #icon><RocketOutlined /></template>一键更新
            </a-button>
          </div>

          <a-alert v-if="updateInfo.error" type="warning" show-icon class="set-alert"
            :message="'无法连接 GitHub 检查更新：' + updateInfo.error + '。可直接用命令行指定版本更新。'" />
          <a-alert v-if="!updateInfo.engineReady && !updateStatus.engineReady && !info.updateEngineReady" type="warning" show-icon class="set-alert"
            message="当前面板尚未安装更新执行器，需先运行一次引导更新；之后即可在面板内一键更新，无需重装系统。">
            <template #description>
              <div class="bootstrap-row">
                <code>{{ bootstrapCmd }}</code>
                <a-button size="small" @click="copyBootstrap"><template #icon><CopyOutlined /></template>复制</a-button>
              </div>
            </template>
          </a-alert>
          <a-alert v-if="updateInfo.hasUpdate" type="info" show-icon class="set-alert"
            :message="`发现新版本 ${updateInfo.latestVersion}，更新过程自动备份、保留随机端口/安全入口/账号密码/业务数据，失败自动回滚。`" />

          <div class="update-progress-box">
            <div class="update-progress-head">
              <span>{{ updateStatus.step || '就绪：等待执行更新' }}</span>
              <span v-if="updateStatus.fromVersion || updateStatus.toVersion">
                {{ updateStatus.fromVersion || info.version }} → {{ updateStatus.toVersion || '-' }}
              </span>
            </div>
            <a-progress :percent="updateStatus.progress || 0" :status="updateStatus.error ? 'exception' : (updateStatus.success && !updateStatus.running ? 'success' : 'active')" />
            <div v-if="updateStatus.error" class="update-error">{{ updateStatus.error }}</div>
            <div class="update-log-title">更新日志 <small>/var/log/xhu-panel-update.log</small></div>
            <pre class="update-log">{{ (updateStatus.logs && updateStatus.logs.length) ? updateStatus.logs.join('\n') : '暂无更新日志。点击「一键更新」或在服务器执行 xhu gopanel update 即可开始。' }}</pre>
          </div>

          <div class="update-rollback">
            <div class="field-title"><ReloadOutlined /> 版本回滚</div>
            <div class="update-rollback-row">
              <a-select v-model:value="rollbackTarget" class="update-rollback-select"
                :options="(updateStatus.backups || []).map(n => ({ value: n, label: n }))"
                placeholder="选择更新前备份" />
              <a-button danger :disabled="updateStatus.running || !rollbackTarget" @click="onRollback">
                <template #icon><ReloadOutlined /></template>回滚面板程序
              </a-button>
              <span class="update-hint">仅恢复面板程序与 UI，不改动端口、入口、账号密码与业务数据；命令行等价：<code>xhu gopanel rollback</code></span>
            </div>
          </div>
        </a-tab-pane>

        <a-tab-pane key="about" tab="系统信息">
          <div class="set-grid">
            <div class="set-col">
              <div class="field-title"><HddOutlined /> 运行环境</div>
              <div class="info-list">
                <div><span>面板版本</span><code>{{ info.version }}</code></div>
                <div><span>后端运行时</span><code>{{ info.goVersion }}</code></div>
                <div><span>主机名</span><code>{{ info.hostname }}</code></div>
                <div><span>系统运行时间</span><code>{{ fmtUptime(info.uptimeSeconds) }}</code></div>
                <div><span>Nginx 状态</span><code>{{ info.nginxStatus }}</code></div>
              </div>
            </div>
            <div class="set-col">
              <div class="field-title"><ExclamationCircleOutlined /> 服务维护</div>
              <p class="about-desc">面板后端以 systemd 服务 <code>panel-go.service</code> 运行，监听 <code>{{ info.backendAddr }}</code>，并直接对外提供随机端口 <code>{{ info.httpPort }}</code> 与 8 位安全入口 <code>{{ entryPrefix || '/' }}</code>，无需依赖 Nginx。</p>
              <p class="about-desc">若更新配置或异常后需要重新加载内存状态，可重启面板服务；重启需要重新登录。升级面板请前往「面板更新」页，或使用 <code>xhu gopanel update</code>。</p>
              <a-button danger @click="onRestart"><template #icon><ReloadOutlined /></template>重启面板服务</a-button>
            </div>
          </div>
        </a-tab-pane>
      </a-tabs>
    </div>
  </div>
</template>

<style scoped>
.set-page { display: flex; flex-direction: column; gap: var(--p-gap, 14px); }
.set-stats { display: grid; grid-template-columns: repeat(4, 1fr); gap: var(--p-gap, 14px); }
.set-stat { display: flex; align-items: center; justify-content: center; gap: 14px; min-height: 86px; }
.stat-icon { font-size: 26px; color: #6f69e5; }
.stat-icon.ok { color: #52c41a; }
.stat-icon.info { color: #1677ff; }
.stat-icon.danger { color: #ff4d4f; }
.stat-num { font-size: 22px; font-weight: 600; line-height: 1.3; color: var(--p-text); }
.stat-num.stat-text { font-size: 17px; }
.stat-label { font-size: 13px; color: var(--p-text-secondary); }
.set-shell { padding: 0 18px 18px; }
.set-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 28px; padding-top: 14px; }
.set-col { min-width: 0; }
.field-title { display: flex; align-items: center; gap: 8px; font-size: 15px; font-weight: 600; color: var(--p-text); margin-bottom: 14px; }
.set-form { max-width: 440px; }
.set-form :deep(.ant-form-item-extra) { font-size: 12px; }
.set-form :deep(.ant-form-item-label > label) { font-size: 14px; }
.kv-row { display: flex; gap: 16px; flex-wrap: wrap; }
.set-tip { margin-top: 14px; font-size: 12px; color: var(--p-text-secondary); line-height: 1.7; }
.theme-cards { display: flex; flex-direction: column; gap: 12px; max-width: 440px; }
.theme-card {
  position: relative; display: flex; align-items: center; gap: 14px; text-align: left;
  padding: 12px 14px; border-radius: 10px; cursor: pointer;
  border: 1px solid var(--p-border-strong); background: var(--p-surface);
  color: var(--p-text); transition: border-color .2s, box-shadow .2s;
}
.theme-card:hover { border-color: var(--p-primary); }
.theme-card.active { border-color: var(--p-primary); box-shadow: 0 0 0 2px color-mix(in srgb, var(--p-primary) 18%, transparent); }
.theme-preview { width: 62px; height: 42px; flex: 0 0 62px; border-radius: 6px; overflow: hidden; display: flex; border: 1px solid var(--p-border-strong); }
.theme-preview i:first-child { width: 18px; height: 100%; display: block; }
.theme-preview i:nth-child(2) { flex: 1; display: block; }
.theme-preview i:nth-child(3) { position: absolute; display: none; }
.theme-card.dark .theme-preview i:first-child { background: #161e2e; }
.theme-card.dark .theme-preview i:nth-child(2) { background: #2a2c2c; }
.theme-card.light .theme-preview i:first-child { background: #ffffff; }
.theme-card.light .theme-preview i:nth-child(2) { background: #f0f2f5; }
.theme-meta { display: flex; flex-direction: column; }
.theme-meta b { font-size: 14px; font-weight: 600; }
.theme-meta small { font-size: 12px; color: var(--p-text-secondary); }
.theme-check { margin-left: auto; color: var(--p-primary); font-size: 16px; }
.info-list { display: flex; flex-direction: column; border: 1px solid var(--p-border); border-radius: 8px; overflow: hidden; }
.info-list > div { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 10px 14px; border-bottom: 1px solid var(--p-border); font-size: 14px; }
.info-list > div:last-child { border-bottom: 0; }
.info-list span { color: var(--p-text-secondary); }
.info-list code { font-size: 13px; color: var(--p-text); }
.session-btn { margin-top: 16px; }
.set-bar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; padding: 14px 0 12px; }
.bar-label { font-size: 14px; color: var(--p-text-secondary); }
.bar-select { width: 160px; }
.bar-num { width: 96px; }
.bar-hint { margin-left: auto; font-size: 12px; color: var(--p-text-secondary); }
.set-alert { margin-bottom: 12px; font-size: 13px; }
.set-backup-table :deep(.ant-btn-link) { padding-inline: 6px; white-space: nowrap; }
.set-empty { padding: 18px 0; text-align: center; font-size: 13px; color: var(--p-text-muted); }
.about-desc { font-size: 14px; color: var(--p-text-secondary); line-height: 1.8; }
.update-head { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; padding: 14px 0 16px; }
.update-ver { display: flex; align-items: center; gap: 8px; padding: 7px 12px; border: 1px solid var(--p-border); border-radius: 8px; background: var(--p-surface); }
.update-label { font-size: 12px; color: var(--p-text-secondary); }
.update-ver code { font-size: 14px; font-weight: 600; color: var(--p-text); }
.update-ver-input { width: 220px; }
.update-progress-box { border: 1px solid var(--p-border); border-radius: 10px; padding: 14px 16px; margin-top: 14px; background: var(--p-surface); }
.update-progress-head { display: flex; justify-content: space-between; gap: 12px; font-size: 13px; color: var(--p-text-secondary); margin-bottom: 8px; }
.update-error { font-size: 12px; color: #ff4d4f; margin-top: 6px; }
.update-log-title { font-size: 13px; font-weight: 600; color: var(--p-text); margin: 10px 0 6px; }
.update-log-title small { font-weight: 400; color: var(--p-text-muted); font-size: 11px; margin-left: 6px; }
.update-log { margin: 0; padding: 10px 12px; max-height: 240px; overflow: auto; border-radius: 8px;
  background: var(--p-bg, #111827); color: var(--p-text-secondary); font-size: 12px; line-height: 1.65; white-space: pre-wrap; word-break: break-all; }
.update-rollback { margin-top: 18px; }
.update-rollback-row { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
.update-rollback-select { width: 320px; }
.update-hint { font-size: 12px; color: var(--p-text-secondary); }
.bootstrap-row { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; margin-top: 6px; }
.bootstrap-row code { font-size: 12px; word-break: break-all; }
@media (max-width: 960px) {
  .set-stats { grid-template-columns: repeat(2, 1fr); }
  .set-grid { grid-template-columns: 1fr; gap: 20px; }
}
</style>
