<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  CheckCircleOutlined, CloseCircleOutlined, EditOutlined, ExclamationCircleOutlined,
  LockOutlined, PlusOutlined, ReloadOutlined, SafetyCertificateOutlined, SettingOutlined,
  StopOutlined, ThunderboltOutlined, WarningOutlined
} from '@ant-design/icons-vue'
import {
  addSSHPubkey, blockSecurityIP, deleteSSHPubkey, fetchFail2ban,
  fetchLoginRecords, fetchSSHPubkeys, fetchSSHConfig,
  fetchSecurityOverview, hardenSSH, rollbackSSH, updateSSHConfig
} from '../../api/security'

const loading = ref(false)
const overview = reactive({
  score: 0, items: [], sshPort: '22', pubkeyReady: false,
  loginStats: { success: 0, failed: 0, invalid: 0, topIPs: [] },
  fail2ban: { installed: false, active: false, jails: [] }, sshBackups: []
})
const sshItems = ref([])
const pubkeys = ref([])
const pubkeyText = ref('')
const pubkeySaving = ref(false)
const records = ref([])
const stats = reactive({ success: 0, failed: 0, invalid: 0, topIPs: [] })
const fail2ban = reactive({ installed: false, active: false, jails: [] })
const recordFilter = reactive({ result: 'all', ip: '' })
const activeTab = ref('check')

const editOpen = ref(false)
const editSaving = ref(false)
const editForm = reactive({})
const rollbackOpen = ref(false)
const chosenBackup = ref(undefined)
const blockOpen = ref(false)
const blockForm = reactive({ ip: '', remark: '' })

function goStore() {
  location.hash = '#/server/store'
}

const levelColor = { high: 'red', medium: 'orange', low: 'blue', ok: 'green' }
const levelText = { high: '高风险', medium: '中风险', low: '低风险', ok: '正常' }
const statusColor = { pass: 'green', warn: 'orange', risk: 'red' }
const statusText = { pass: '已达标', warn: '需关注', risk: '存在风险' }
const resultColor = { success: 'green', failed: 'red', invalid: 'orange' }
const resultText = { success: '成功', failed: '失败', invalid: '非法用户' }

const scoreColor = computed(() => (overview.score >= 80 ? '#52c41a' : overview.score >= 55 ? '#faad14' : '#ff4d4f'))
const riskCount = computed(() => overview.items.filter((i) => i.status === 'risk').length)
const highRiskCount = computed(() => overview.items.filter((i) => i.status === 'risk' && i.level === 'high').length)

const hardenMap = {
  PermitRootLogin: 'disable_root_password',
  PasswordAuthentication: 'disable_password',
  PubkeyAuthentication: 'enable_pubkey',
  PermitEmptyPasswords: 'permit_empty_passwords',
  MaxAuthTries: 'max_auth_tries'
}

function fmtTime(ms) {
  if (!ms) return '-'
  return new Date(ms).toLocaleString('zh-CN', { hour12: false })
}

async function loadAll() {
  loading.value = true
  try {
    const [ov, ssh, keys, rec, f2b] = await Promise.all([
      fetchSecurityOverview(), fetchSSHConfig(), fetchSSHPubkeys(),
      fetchLoginRecords({ limit: 300, ...recordFilter }), fetchFail2ban()
    ])
    Object.assign(overview, ov)
    sshItems.value = ssh.items || []
    pubkeys.value = keys.items || []
    records.value = rec.items || []
    Object.assign(stats, rec.stats || {})
    Object.assign(fail2ban, f2b)
  } catch (e) {
    message.error(e.message || '加载安全状态失败')
  } finally {
    loading.value = false
  }
}

async function loadRecords() {
  try {
    const res = await fetchLoginRecords({ limit: 300, ...recordFilter })
    records.value = res.items || []
    Object.assign(stats, res.stats || {})
  } catch (e) { message.error(e.message || '加载登录记录失败') }
}

function onHarden(item) {
  const action = hardenMap[item.key]
  if (!action) return
  const highRisk = action === 'disable_password' || action === 'disable_root_password'
  Modal.confirm({
    title: `执行加固：${item.title}？`,
    content: highRisk
      ? '该操作修改 /etc/ssh/sshd_config 并重载 SSH，可能导致当前登录方式失效。系统将自动备份、执行 sshd -t 校验，失败时自动回滚。禁用密码认证前必须已配置 root 公钥。请保持当前连接不要关闭。'
      : `将配置项调整为推荐值（${item.recommended}），自动备份并校验 sshd_config。`,
    okText: '确认加固', okButtonProps: { danger: highRisk }, cancelText: '取消',
    async onOk() {
      try {
        const res = await hardenSSH({ item: action, confirm: highRisk })
        message.success('加固完成，配置已备份：' + res.backup + (res.warning ? '；' + res.warning : ''))
        await loadAll()
      } catch (e) { message.error(e.message || '加固失败') }
    }
  })
}

async function submitPubkey() {
  const text = pubkeyText.value.trim()
  if (!text) { message.warning('请先粘贴公钥内容'); return }
  pubkeySaving.value = true
  try {
    const res = await addSSHPubkey(text)
    pubkeyText.value = ''
    message.success('公钥已添加（' + res.fingerprint + '）。请先保持密码登录开启，用私钥新连接验证成功后再执行禁密码加固。', 6)
    await loadAll()
  } catch (e) { message.error(e.message || '添加公钥失败') }
  finally { pubkeySaving.value = false }
}

function removePubkey(item) {
  Modal.confirm({
    title: `删除公钥 #${item.index}？`,
    content: '删除后该公钥对应的私钥将无法登录服务器（指纹 ' + item.fingerprint + '）。若 SSH 密码认证已关闭且这是最后一把公钥，系统将拒绝删除以防失联。',
    okText: '确认删除', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await deleteSSHPubkey(item.fingerprint)
        message.success('公钥已删除')
        await loadAll()
      } catch (e) { message.error(e.message || '删除公钥失败') }
    }
  })
}

function openEdit() {
  const obj = {}
  ;(sshItems.value || []).forEach((it) => { obj[it.key] = it.value || '' })
  Object.assign(editForm, obj)
  editOpen.value = true
}

async function submitEdit() {
  const changes = {}
  sshItems.value.forEach((it) => {
    const val = String(editForm[it.key] || '').trim()
    if (val && val !== String(it.value || '')) changes[it.key] = val
  })
  if (!Object.keys(changes).length) return message.warning('没有修改任何配置项')
  const highRisk = changes.PasswordAuthentication === 'no' || changes.PermitRootLogin === 'no' || !!changes.Port
  const doSubmit = async (confirm) => {
    editSaving.value = true
    try {
      const res = await updateSSHConfig({ changes, confirm })
      message.success('SSH 配置已保存并重载，备份：' + res.backup + (res.warning ? '；' + res.warning : ''))
      editOpen.value = false
      await loadAll()
    } catch (e) {
      message.error(e.message || '保存失败')
    } finally { editSaving.value = false }
  }
  if (highRisk) {
    Modal.confirm({
      title: '确认修改高风险 SSH 配置项？',
      content: '修改端口或禁用密码/root 登录后，若新配置不可达可能导致 SSH 失联。改动前会备份配置并执行 sshd -t 校验，失败自动回滚。请谨慎确认。',
      okText: '确认修改', okButtonProps: { danger: true }, cancelText: '取消',
      onOk: () => doSubmit(true)
    })
  } else {
    await doSubmit(false)
  }
}

function openRollback() {
  chosenBackup.value = overview.sshBackups[0]
  rollbackOpen.value = true
}
async function onRollback() {
  if (!chosenBackup.value) return message.warning('请选择备份')
  try {
    await rollbackSSH(chosenBackup.value)
    message.success('已恢复 SSH 配置并重载服务')
    rollbackOpen.value = false
    await loadAll()
  } catch (e) { message.error(e.message || '回滚失败') }
}

function openBlock(ip) {
  blockForm.ip = ip || ''
  blockForm.remark = ''
  blockOpen.value = true
}
async function onBlock() {
  if (!blockForm.ip.trim()) return message.warning('请填写 IP')
  try {
    await blockSecurityIP({ ip: blockForm.ip.trim(), action: 'drop', remark: blockForm.remark || '安全模块封禁 ' + blockForm.ip.trim() })
    message.success('已加入防火墙封禁规则，请到「防火墙」点击「应用规则」生效')
    blockOpen.value = false
  } catch (e) { message.error(e.message || '封禁失败') }
}

onMounted(loadAll)
</script>

<template>
  <div class="sec-page">
    <div class="sec-stats">
      <section class="p-box sec-stat">
        <span class="stat-icon" :style="{ color: scoreColor }"><SafetyCertificateOutlined /></span>
        <div><div class="stat-num" :style="{ color: scoreColor }">{{ overview.score }}</div><div class="stat-label">安全评分</div></div>
      </section>
      <section class="p-box sec-stat">
        <span class="stat-icon danger"><CloseCircleOutlined /></span>
        <div><div class="stat-num">{{ highRiskCount }}</div><div class="stat-label">高风险项</div></div>
      </section>
      <section class="p-box sec-stat">
        <span class="stat-icon info"><StopOutlined /></span>
        <div><div class="stat-num">{{ stats.failed + stats.invalid }}</div><div class="stat-label">登录失败 / 非法</div></div>
      </section>
      <section class="p-box sec-stat">
        <span class="stat-icon ok"><CheckCircleOutlined /></span>
        <div><div class="stat-num stat-text">{{ overview.pubkeyReady ? '已配置' : '未配置' }}</div><div class="stat-label">root 公钥</div></div>
      </section>
    </div>

    <div class="p-box sec-shell">
      <div class="sec-toolbar">
        <a-button type="primary" @click="openEdit"><template #icon><EditOutlined /></template>编辑 SSH 配置</a-button>
        <a-button @click="openRollback" :disabled="!overview.sshBackups.length"><template #icon><ReloadOutlined /></template>回滚 SSH 配置</a-button>
        <a-button @click="openBlock()"><template #icon><LockOutlined /></template>封禁 IP</a-button>
        <a-button :loading="loading" @click="loadAll"><template #icon><ReloadOutlined /></template>刷新</a-button>
        <span class="sec-hint">所有 SSH 配置变更自动备份并执行 sshd -t 校验，失败自动回滚</span>
      </div>

      <a-tabs v-model:activeKey="activeTab">
        <a-tab-pane key="check" tab="安全体检">
          <a-alert
            v-if="riskCount > 0" type="warning" show-icon class="sec-alert"
            :message="`当前有 ${riskCount} 项待处理风险（其中 ${highRiskCount} 项高风险）。高危 SSH 加固前请务必确认公钥已就绪。`"
          />
          <a-table
            class="p-panel-table" :data-source="overview.items" row-key="key" :loading="loading"
            :pagination="false"
          >
            <a-table-column title="检查项" :width="220">
              <template #default="{ record }">
                <div class="item-title">{{ record.title }}</div>
                <a-tag :color="levelColor[record.level]">{{ levelText[record.level] }}</a-tag>
              </template>
            </a-table-column>
            <a-table-column title="状态" :width="110" align="center">
              <template #default="{ record }"><a-tag :color="statusColor[record.status]">{{ statusText[record.status] }}</a-tag></template>
            </a-table-column>
            <a-table-column title="当前值" :width="180">
              <template #default="{ record }"><code>{{ record.current }}</code></template>
            </a-table-column>
            <a-table-column title="建议" :width="180">
              <template #default="{ record }">{{ record.recommended }}</template>
            </a-table-column>
            <a-table-column title="说明">
              <template #default="{ record }">{{ record.desc }}</template>
            </a-table-column>
            <a-table-column title="操作" :width="120" align="center">
              <template #default="{ record }">
                <a-button v-if="hardenMap[record.key] && record.status !== 'pass'" size="small" type="link" @click="onHarden(record)">
                  <ThunderboltOutlined />加固
                </a-button>
                <span v-else class="muted">-</span>
              </template>
            </a-table-column>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="ssh" tab="SSH 配置">
          <a-table class="p-panel-table" :data-source="sshItems" row-key="key" :pagination="false">
            <a-table-column title="配置项" :width="220">
              <template #default="{ record }"><span>{{ record.label }}</span><div class="item-sub"><code>{{ record.key }}</code></div></template>
            </a-table-column>
            <a-table-column title="当前值" :width="200"><template #default="{ record }"><code>{{ record.value || '未设置' }}</code></template></a-table-column>
            <a-table-column title="建议值"><template #default="{ record }">{{ record.recommended }}</template></a-table-column>
          </a-table>
          <div class="pk-section">
            <div class="pk-head">
              <div>
                <div class="pk-title">root 公钥管理</div>
                <div class="item-sub">已录入 {{ pubkeys.length }} 把公钥 · 保存于 /root/.ssh/authorized_keys（权限 600）</div>
              </div>
              <a-tag :color="pubkeys.length ? 'green' : 'red'">
                {{ pubkeys.length ? '可用于公钥登录' : '尚未配置公钥' }}
              </a-tag>
            </div>
            <a-table v-if="pubkeys.length" class="p-panel-table" :data-source="pubkeys" row-key="fingerprint" :pagination="false" size="small">
              <a-table-column title="#" :width="50">
                <template #default="{ record }">{{ record.index }}</template>
              </a-table-column>
              <a-table-column title="算法" :width="180">
                <template #default="{ record }"><code>{{ record.type }}</code></template>
              </a-table-column>
              <a-table-column title="SHA256 指纹" ellipsis>
                <template #default="{ record }"><code>{{ record.fingerprint }}</code></template>
              </a-table-column>
              <a-table-column title="备注" :width="160" ellipsis>
                <template #default="{ record }">{{ record.comment || '—' }}</template>
              </a-table-column>
              <a-table-column title="操作" :width="80">
                <template #default="{ record }"><a class="pk-danger" @click="removePubkey(record)">删除</a></template>
              </a-table-column>
            </a-table>
            <a-empty v-else description="暂无 root 公钥，请在下方粘贴添加" :image="null" />
            <div class="pk-form">
              <a-textarea v-model:value="pubkeyText" :rows="3"
                placeholder="粘贴完整公钥，例如：ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI... your-name@host" />
              <div class="pk-actions">
                <span class="item-sub">添加后请保持密码登录开启，用私钥新连接验证成功，再执行「禁用密码认证」。</span>
                <a-button type="primary" :loading="pubkeySaving" @click="submitPubkey">
                  <template #icon><PlusOutlined /></template>添加公钥
                </a-button>
              </div>
            </div>
          </div>
          <div class="sec-foot">SSH 端口：{{ overview.sshPort }} · 历史备份：{{ overview.sshBackups.length }} 份</div>
        </a-tab-pane>

        <a-tab-pane key="records" tab="登录记录">
          <div class="rec-toolbar">
            <a-select v-model:value="recordFilter.result" class="rec-select" :options="[
              { value: 'all', label: '全部结果' },
              { value: 'success', label: '登录成功' },
              { value: 'failed', label: '密码失败' },
              { value: 'invalid', label: '非法用户' }
            ]" @change="loadRecords" />
            <a-input v-model:value="recordFilter.ip" allow-clear placeholder="按来源 IP 筛选" class="rec-input" @press-enter="loadRecords" />
            <a-button @click="loadRecords"><template #icon><ReloadOutlined /></template>查询</a-button>
            <span class="rec-summary">成功 {{ stats.success }} · 失败 {{ stats.failed }} · 非法用户 {{ stats.invalid }}</span>
          </div>
          <div v-if="stats.topIPs && stats.topIPs.length" class="top-ips">
            <span class="top-label">失败来源 Top：</span>
            <span v-for="t in stats.topIPs" :key="t.ip" class="top-ip">
              <code>{{ t.ip }}</code> ({{ t.count }})
              <a-button size="small" type="link" danger @click="openBlock(t.ip)">封禁</a-button>
            </span>
          </div>
          <a-table
            class="p-panel-table" :data-source="records" row-key="time" :pagination="records.length > 15 ? { pageSize: 15 } : false"
            :locale="{ emptyText: '暂无 SSH 登录记录' }"
          >
            <a-table-column title="时间" :width="190"><template #default="{ record }">{{ fmtTime(record.time) }}</template></a-table-column>
            <a-table-column title="结果" :width="110" align="center">
              <template #default="{ record }"><a-tag :color="resultColor[record.result]">{{ resultText[record.result] }}</a-tag></template>
            </a-table-column>
            <a-table-column title="用户" :width="130"><template #default="{ record }">{{ record.user || '-' }}</template></a-table-column>
            <a-table-column title="来源 IP" :width="180"><template #default="{ record }"><code>{{ record.ip || '-' }}</code></template></a-table-column>
            <a-table-column title="方式" :width="100"><template #default="{ record }">{{ record.method || '-' }}</template></a-table-column>
            <a-table-column title="操作" :width="100" align="center">
              <template #default="{ record }">
                <a-button v-if="record.ip" size="small" type="link" danger @click="openBlock(record.ip)">封禁</a-button>
              </template>
            </a-table-column>
          </a-table>
        </a-tab-pane>

        <a-tab-pane key="fail2ban" tab="fail2ban">
          <a-alert v-if="!fail2ban.installed" type="info" show-icon class="sec-alert"
            message="系统未安装 fail2ban"
            description="可在「软件商店」找到 fail2ban，点「一键安装」自动启用 sshd jail（读取 systemd 日志），并将当前登录 IP 加入白名单；安装后本页会自动展示 jail 与封禁清单。">
            <template #action>
              <a-button size="small" type="primary" @click="goStore">前往安装</a-button>
            </template>
          </a-alert>
          <a-alert v-else-if="!fail2ban.active" type="warning" show-icon class="sec-alert"
            message="fail2ban 已安装但未运行" description="可执行 systemctl enable --now fail2ban 启动防护。" />
          <template v-else>
            <div class="sec-foot">fail2ban 运行中 · 共 {{ fail2ban.jails.length }} 个 jail</div>
            <a-table class="p-panel-table" :data-source="fail2ban.jails" row-key="name" :pagination="false">
              <a-table-column title="Jail" :width="180"><template #default="{ record }"><code>{{ record.name }}</code></template></a-table-column>
              <a-table-column title="封禁数" :width="100" align="center"><template #default="{ record }">{{ record.total }}</template></a-table-column>
              <a-table-column title="封禁 IP"><template #default="{ record }"><code>{{ (record.banned || []).join(', ') || '无' }}</code></template></a-table-column>
            </a-table>
          </template>
        </a-tab-pane>
      </a-tabs>
    </div>

    <a-modal v-model:open="editOpen" title="编辑 SSH 配置" @ok="submitEdit" :confirm-loading="editSaving" ok-text="保存并重载" cancel-text="取消" :width="560">
      <a-form layout="vertical">
        <a-form-item v-for="it in sshItems" :key="it.key" :label="`${it.label}（${it.key}）`">
          <a-input v-model:value="editForm[it.key]" :placeholder="`建议：${it.recommended}`" />
        </a-form-item>
      </a-form>
      <div class="modal-tip"><WarningOutlined /> 修改后自动备份并通过 sshd -t 校验；错误配置会自动回滚，不会覆盖生效。</div>
    </a-modal>

    <a-modal v-model:open="rollbackOpen" title="回滚 SSH 配置" @ok="onRollback" ok-text="恢复配置" cancel-text="取消">
      <p class="modal-tip">从历史备份恢复 /etc/ssh/sshd_config 并重载 SSH 服务。</p>
      <a-select v-model:value="chosenBackup" :options="overview.sshBackups.map((b) => ({ value: b, label: b }))" style="width: 100%" />
    </a-modal>

    <a-modal v-model:open="blockOpen" title="封禁来源 IP" @ok="onBlock" ok-text="加入封禁规则" cancel-text="取消">
      <a-form layout="vertical">
        <a-form-item label="IP 或 CIDR"><a-input v-model:value="blockForm.ip" placeholder="如 1.2.3.4 或 1.2.3.0/24" /></a-form-item>
        <a-form-item label="备注"><a-input v-model:value="blockForm.remark" placeholder="可选" /></a-form-item>
      </a-form>
      <div class="modal-tip"><ExclamationCircleOutlined /> 规则加入后需到「防火墙」页面点击「应用规则」才会生效；当前登录 IP 禁止封禁。</div>
    </a-modal>
  </div>
</template>

<style scoped>
.sec-page { display: flex; flex-direction: column; gap: var(--p-gap, 14px); }
.sec-stats { display: grid; grid-template-columns: repeat(4, 1fr); gap: var(--p-gap, 14px); }
.sec-stat { display: flex; align-items: center; justify-content: center; gap: 14px; min-height: 86px; }
.stat-icon { font-size: 26px; color: #6f69e5; }
.stat-icon.ok { color: #52c41a; }
.stat-icon.info { color: #1677ff; }
.stat-icon.danger { color: #ff4d4f; }
.stat-num { font-size: 22px; font-weight: 600; line-height: 1.3; color: var(--p-text); }
.stat-num.stat-text { font-size: 17px; }
.stat-label { font-size: 13px; color: var(--p-text-secondary); }
.sec-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-bottom: 14px; }
.sec-hint { font-size: 12px; color: var(--p-text-secondary); margin-left: auto; }
.sec-alert { margin-bottom: 14px; }
.item-title { font-size: 14px; margin-bottom: 2px; }
.item-sub, .muted, .sec-foot { font-size: 12px; color: var(--p-text-secondary); }
.sec-foot { padding: 10px 2px 0; }
.pk-section { margin-top: 18px; padding: 14px; border-radius: 8px; background: var(--p-surface-hover); border: 1px solid var(--p-border); }
.pk-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.pk-title { font-size: 14px; font-weight: 600; color: var(--p-text); margin-bottom: 2px; }
.pk-form { margin-top: 12px; }
.pk-actions { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin-top: 10px; }
.pk-actions .item-sub { flex: 1; }
.pk-danger { color: var(--p-danger) !important; cursor: pointer; }
.rec-toolbar { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; margin-bottom: 10px; }
.rec-select { width: 140px; }
.rec-input { width: 220px; }
.rec-summary { margin-left: auto; font-size: 13px; color: var(--p-text-secondary); }
.top-ips { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; margin-bottom: 12px; font-size: 13px; }
.top-label { color: var(--p-text-secondary); }
.top-ip { display: inline-flex; align-items: center; }
.modal-tip { font-size: 12px; color: var(--p-text-secondary); margin-top: 8px; line-height: 1.6; }
@media (max-width: 960px) { .sec-stats { grid-template-columns: repeat(2, 1fr); } }
</style>
