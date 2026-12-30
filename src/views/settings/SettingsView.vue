<script setup>
import { onMounted, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  AlertOutlined, BgColorsOutlined, CheckCircleOutlined, CloseCircleOutlined,
  DatabaseOutlined, DeleteOutlined, DownloadOutlined, ExclamationCircleOutlined,
  HddOutlined, InfoCircleOutlined, KeyOutlined, LockOutlined, ReloadOutlined,
  SaveOutlined, SettingOutlined, UploadOutlined, UserOutlined
} from '@ant-design/icons-vue'
import { useAppStore } from '../../store/app'
import { panelEntryPrefix } from '../../api/client'
import {
  backupDownloadUrl, changeAdminPassword, clearOtherSessions, createBackup,
  deleteBackup, fetchBackups, fetchSettings, restartPanel, restoreBackup, updateSettings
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
  lastBackupAt: 0, adminUser: 'admin', authEnabled: true, credentialMode: 'PBKDF2-SHA256',
  sessionTTLHours: 24, onlineSessions: 1, httpPort: '80', backendAddr: '127.0.0.1:8777',
  serviceStatus: 'active', nginxStatus: 'active', dataDir: '/opt/panel-go/data',
  backupDir: '/opt/panel-go/backups', backupCount: 0, version: '', goVersion: '',
  hostname: '', uptimeSeconds: 0
})
const form = reactive({ panelName: '熙弧面板', theme: 'dark', autoBackup: 'off', backupKeep: 7 })
const backups = ref([])
const pwd = reactive({ oldPassword: '', newPassword: '', confirmPassword: '' })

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

onMounted(loadAll)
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
                <a-form-item label="Web 服务 / 后端监听">
                  <div class="kv-row"><code>Nginx :{{ info.httpPort }}</code><code>{{ info.backendAddr }}</code></div>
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
              <p class="about-desc">面板后端以 systemd 服务 <code>panel-go.service</code> 运行，监听 <code>{{ info.backendAddr }}</code>，由 Nginx 反向代理并提供静态资源；安全入口为 <code>{{ entryPrefix || '/' }}</code>。</p>
              <p class="about-desc">若更新配置或异常后需要重新加载内存状态，可重启面板服务；重启需要重新登录。</p>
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
@media (max-width: 960px) {
  .set-stats { grid-template-columns: repeat(2, 1fr); }
  .set-grid { grid-template-columns: 1fr; gap: 20px; }
}
</style>
