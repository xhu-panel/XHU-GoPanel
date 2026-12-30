<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  CheckCircleOutlined, DeleteOutlined, EditOutlined, ExclamationCircleOutlined,
  LockOutlined, PlusOutlined, ReloadOutlined, RollbackOutlined, SafetyCertificateOutlined,
  ThunderboltOutlined
} from '@ant-design/icons-vue'
import {
  applyFirewall, blockFirewallIP, createFirewallRule, deleteFirewallRule,
  fetchFirewallPreview, fetchFirewallRules, fetchFirewallSnapshots, fetchFirewallStatus,
  rollbackFirewall, updateFirewallRule
} from '../../api/firewall'

const loading = ref(false)
const status = reactive({
  available: false, tableActive: false, policy: 'accept', ruleCount: 0,
  sshPort: '22', listening: [], appliedAt: 0, snapshots: []
})
const rules = ref([])
const snapshots = ref([])

const modalOpen = ref(false)
const saving = ref(false)
const form = reactive(emptyForm())
const applyOpen = ref(false)
const applyPolicy = ref('accept')
const previewText = ref('')
const previewLoading = ref(false)
const rollbackOpen = ref(false)
const selectedSnapshot = ref(undefined)
const blockOpen = ref(false)
const blockForm = reactive({ ip: '', action: 'drop', remark: '' })

function emptyForm() {
  return { id: '', port: '', protocol: 'tcp', src: '0.0.0.0/0', action: 'accept', enabled: true, remark: '' }
}
const protocolOptions = [
  { value: 'tcp', label: 'TCP' }, { value: 'udp', label: 'UDP' },
  { value: 'icmp', label: 'ICMP' }, { value: 'all', label: '全部协议' }
]

const policyLabel = computed(() => (status.policy === 'drop' ? '默认拒绝 (drop)' : '默认放行 (accept)'))
const riskyPorts = computed(() => (status.listening || []).filter(
  (p) => !p.blocked && p.port !== String(status.sshPort) && p.port !== '80' && p.port !== '443'
))

function fmtTime(ms) {
  if (!ms) return '-'
  return new Date(ms).toLocaleString('zh-CN', { hour12: false })
}
function actionColor(a) { return a === 'drop' ? 'red' : 'green' }
function actionText(a) { return a === 'drop' ? '拒绝' : '允许' }

async function loadAll() {
  loading.value = true
  try {
    const [s, r, snaps] = await Promise.all([
      fetchFirewallStatus(), fetchFirewallRules(), fetchFirewallSnapshots()
    ])
    Object.assign(status, s)
    rules.value = r.items || []
    status.policy = r.policy || s.policy
    snapshots.value = snaps.items || []
  } catch (e) {
    message.error(e.message || '加载防火墙状态失败')
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, emptyForm())
  modalOpen.value = true
}
function openEdit(rule) {
  Object.assign(form, {
    id: rule.id, port: rule.port, protocol: rule.protocol, src: rule.src,
    action: rule.action, enabled: rule.enabled, remark: rule.remark
  })
  modalOpen.value = true
}

async function submitRule() {
  if (form.id) {
    try {
      await updateFirewallRule(form.id, { ...form })
      message.success('规则已保存，点击「应用规则」后生效')
      modalOpen.value = false
      await loadAll()
    } catch (e) { message.error(e.message || '保存失败') }
    return
  }
  saving.value = true
  try {
    await createFirewallRule({ ...form })
    message.success('规则已添加，点击「应用规则」后生效')
    modalOpen.value = false
    await loadAll()
  } catch (e) { message.error(e.message || '添加失败') }
  finally { saving.value = false }
}

function confirmDelete(rule) {
  Modal.confirm({
    title: '删除该防火墙规则？',
    content: `${rule.protocol.toUpperCase()} ${rule.port || '全端口'} · ${rule.src} · ${actionText(rule.action)}。删除后需点击「应用规则」生效。`,
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await deleteFirewallRule(rule.id)
        message.success('已删除')
        await loadAll()
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

async function openApply() {
  applyPolicy.value = status.policy || 'accept'
  applyOpen.value = true
  await loadPreview()
}
async function loadPreview() {
  previewLoading.value = true
  try {
    const res = await fetchFirewallPreview(applyPolicy.value)
    previewText.value = res.ruleset || ''
  } catch (e) { message.error(e.message || '预览失败') }
  finally { previewLoading.value = false }
}
async function onApply() {
  if (applyPolicy.value === 'drop') {
    const okConfirm = await new Promise((resolve) => {
      Modal.confirm({
        title: '确认启用「默认拒绝」策略？',
        content: `所有未明确放行的入站连接将被丢弃。当前 SSH 端口 ${status.sshPort} 已自动加入放行保护；应用前会保存完整规则快照，异常可一键回滚。请确认当前登录 IP 已放行。`,
        okText: '确认应用', okButtonProps: { danger: true }, cancelText: '取消',
        onOk: () => resolve(true), onCancel: () => resolve(false)
      })
    })
    if (!okConfirm) return
  }
  try {
    const res = await applyFirewall(applyPolicy.value)
    message.success(`规则已应用，快照 ${res.snapshot} 已保存`)
    applyOpen.value = false
    await loadAll()
  } catch (e) { message.error(e.message || '应用失败') }
}

function openRollback() {
  selectedSnapshot.value = snapshots.value[0]
  rollbackOpen.value = true
}
async function onRollback() {
  if (!selectedSnapshot.value) return message.warning('请选择快照')
  try {
    await rollbackFirewall(selectedSnapshot.value)
    message.success('已恢复到所选快照')
    rollbackOpen.value = false
    await loadAll()
  } catch (e) { message.error(e.message || '回滚失败') }
}

function openBlock() {
  Object.assign(blockForm, { ip: '', action: 'drop', remark: '' })
  blockOpen.value = true
}
async function onBlock() {
  if (!blockForm.ip.trim()) return message.warning('请填写 IP 或 CIDR')
  try {
    await blockFirewallIP({ ...blockForm, ip: blockForm.ip.trim() })
    message.success('已添加 IP 规则，点击「应用规则」后生效')
    blockOpen.value = false
    await loadAll()
  } catch (e) { message.error(e.message || '操作失败') }
}

function quickBlockPort(port) {
  Modal.confirm({
    title: `封禁公网端口 ${port}/tcp？`,
    content: '将添加一条拒绝该端口的入站规则，需点击「应用规则」后生效。',
    okText: '添加规则', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await createFirewallRule({
          port: String(port), protocol: 'tcp', src: '0.0.0.0/0',
          action: 'drop', enabled: true, remark: `快捷封禁暴露端口 ${port}`
        })
        message.success('已添加封禁规则，点击「应用规则」后生效')
        await loadAll()
      } catch (e) { message.error(e.message || '添加失败') }
    }
  })
}

onMounted(loadAll)
</script>

<template>
  <div class="fw-page">
    <div class="fw-stats">
      <section class="p-box fw-stat">
        <span class="stat-icon"><SafetyCertificateOutlined /></span>
        <div><div class="stat-num">{{ status.available ? (status.tableActive ? '已启用' : '待应用') : '不可用' }}</div><div class="stat-label">nftables 状态</div></div>
      </section>
      <section class="p-box fw-stat">
        <span class="stat-icon info"><LockOutlined /></span>
        <div><div class="stat-num stat-text">{{ policyLabel }}</div><div class="stat-label">默认策略</div></div>
      </section>
      <section class="p-box fw-stat">
        <span class="stat-icon ok"><ThunderboltOutlined /></span>
        <div><div class="stat-num">{{ status.ruleCount }}</div><div class="stat-label">规则总数</div></div>
      </section>
      <section class="p-box fw-stat">
        <span class="stat-icon danger"><CheckCircleOutlined /></span>
        <div><div class="stat-num">{{ status.sshPort }}</div><div class="stat-label">SSH 保护端口</div></div>
      </section>
    </div>

    <div v-if="riskyPorts.length" class="p-box fw-risk">
      <ExclamationCircleOutlined class="risk-icon" />
      <div class="risk-body">
        <div class="risk-title">检测到公网监听的非面板端口</div>
        <div class="risk-ports">
          <span v-for="p in riskyPorts" :key="p.bind + p.port" class="risk-port">
            <code>{{ p.bind }}:{{ p.port }}</code>
            <span v-if="p.process" class="risk-proc">{{ p.process }}</span>
            <a-button size="small" type="link" danger @click="quickBlockPort(p.port)">封禁</a-button>
          </span>
        </div>
      </div>
    </div>

    <div class="p-box fw-shell">
      <div class="fw-toolbar">
        <a-button type="primary" @click="openCreate"><template #icon><PlusOutlined /></template>新建规则</a-button>
        <a-button type="primary" danger @click="openApply"><template #icon><ThunderboltOutlined /></template>应用规则</a-button>
        <a-button @click="openBlock"><template #icon><LockOutlined /></template>封禁 IP</a-button>
        <a-button @click="openRollback" :disabled="!snapshots.length"><template #icon><RollbackOutlined /></template>快照回滚</a-button>
        <a-button :loading="loading" @click="loadAll"><template #icon><ReloadOutlined /></template>刷新</a-button>
        <span class="fw-hint">规则保存后需点击「应用规则」才会写入 nftables；每次应用自动保存快照</span>
      </div>

      <a-table
        class="p-panel-table" :data-source="rules" :loading="loading" row-key="id"
        :locale="{ emptyText: '暂无规则，可点击「新建规则」添加' }"
        :pagination="rules.length > 12 ? { pageSize: 12, showTotal: (t) => `共 ${t} 条` } : false"
      >
        <a-table-column title="来源 IP / CIDR" :width="190">
          <template #default="{ record }"><code>{{ record.src }}</code></template>
        </a-table-column>
        <a-table-column title="协议" :width="100" align="center">
          <template #default="{ record }">{{ record.protocol.toUpperCase() }}</template>
        </a-table-column>
        <a-table-column title="端口" :width="140" align="center">
          <template #default="{ record }"><code>{{ record.port || '全端口' }}</code></template>
        </a-table-column>
        <a-table-column title="动作" :width="100" align="center">
          <template #default="{ record }"><a-tag :color="actionColor(record.action)">{{ actionText(record.action) }}</a-tag></template>
        </a-table-column>
        <a-table-column title="备注">
          <template #default="{ record }">
            <span>{{ record.remark || '-' }}</span>
            <a-tag v-if="record.builtin" color="purple" class="builtin-tag">内置保护</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="操作" :width="140" align="center">
          <template #default="{ record }">
            <a-space size="small">
              <a-button size="small" type="link" @click="openEdit(record)"><EditOutlined /></a-button>
              <a-button v-if="!record.builtin" size="small" type="link" danger @click="confirmDelete(record)"><DeleteOutlined /></a-button>
            </a-space>
          </template>
        </a-table-column>
      </a-table>
      <div class="fw-foot">上次应用：{{ fmtTime(status.appliedAt) }} · 快照数：{{ snapshots.length }}</div>
    </div>

    <a-modal v-model:open="modalOpen" :title="form.id ? '编辑规则' : '新建规则'" @ok="submitRule" :confirm-loading="saving" ok-text="保存" cancel-text="取消">
      <a-form layout="vertical">
        <a-form-item label="来源 IP / CIDR">
          <a-input v-model:value="form.src" placeholder="0.0.0.0/0 或单个 IP" :disabled="!!form.id" />
        </a-form-item>
        <a-form-item label="协议">
          <a-select v-model:value="form.protocol" :options="protocolOptions" :disabled="!!form.id" />
        </a-form-item>
        <a-form-item v-if="form.protocol !== 'icmp' && form.protocol !== 'all'" label="端口 / 范围">
          <a-input v-model:value="form.port" placeholder="如 80 或 8000:8100" :disabled="!!form.id" />
        </a-form-item>
        <a-form-item label="动作">
          <a-radio-group v-model:value="form.action" :disabled="!!form.id">
            <a-radio value="accept">允许</a-radio>
            <a-radio value="drop">拒绝</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="备注"><a-input v-model:value="form.remark" placeholder="规则用途说明" /></a-form-item>
      </a-form>
      <div class="modal-tip">内置 SSH 保护规则仅允许修改备注，不可删除或禁用。</div>
    </a-modal>

    <a-modal v-model:open="applyOpen" title="应用防火墙规则" @ok="onApply" ok-text="确认应用" cancel-text="取消" :width="640">
      <a-form layout="vertical">
        <a-form-item label="INPUT 链默认策略">
          <a-radio-group v-model:value="applyPolicy" @change="loadPreview">
            <a-radio value="accept">默认放行（仅执行显式拒绝规则，推荐先用此模式）</a-radio>
            <a-radio value="drop">默认拒绝（仅放行显式允许规则，需确认 SSH 已保护）</a-radio>
          </a-radio-group>
        </a-form-item>
      </a-form>
      <div class="preview-title">将生成的 nftables 规则（应用前校验并保存快照）：</div>
      <pre class="preview-code">{{ previewLoading ? '加载中...' : previewText }}</pre>
    </a-modal>

    <a-modal v-model:open="rollbackOpen" title="回滚防火墙快照" @ok="onRollback" ok-text="恢复快照" cancel-text="取消">
      <p class="modal-tip">回滚将用所选快照覆盖整个 nftables 规则集，并重置默认策略为 accept。</p>
      <a-select v-model:value="selectedSnapshot" :options="snapshots.map((s) => ({ value: s, label: s }))" style="width: 100%" />
    </a-modal>

    <a-modal v-model:open="blockOpen" title="快捷封禁 / 放行 IP" @ok="onBlock" ok-text="添加规则" cancel-text="取消">
      <a-form layout="vertical">
        <a-form-item label="IP 或 CIDR"><a-input v-model:value="blockForm.ip" placeholder="如 1.2.3.4 或 1.2.3.0/24" /></a-form-item>
        <a-form-item label="动作">
          <a-radio-group v-model:value="blockForm.action">
            <a-radio value="drop">拒绝访问</a-radio>
            <a-radio value="accept">允许访问</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="备注"><a-input v-model:value="blockForm.remark" placeholder="可选" /></a-form-item>
      </a-form>
      <div class="modal-tip">出于安全考虑，禁止封禁当前登录来源 IP。添加后仍需点击「应用规则」。</div>
    </a-modal>
  </div>
</template>

<style scoped>
.fw-page { display: flex; flex-direction: column; gap: var(--p-gap, 14px); }
.fw-stats { display: grid; grid-template-columns: repeat(4, 1fr); gap: var(--p-gap, 14px); }
.fw-stat { display: flex; align-items: center; justify-content: center; gap: 14px; min-height: 86px; }
.stat-icon { font-size: 26px; color: #6f69e5; }
.stat-icon.ok { color: #52c41a; }
.stat-icon.info { color: #1677ff; }
.stat-icon.danger { color: #fa8c16; }
.stat-num { font-size: 22px; font-weight: 600; line-height: 1.3; color: var(--p-text); }
.stat-num.stat-text { font-size: 16px; }
.stat-label { font-size: 13px; color: var(--p-text-secondary); }
.fw-risk { display: flex; gap: 12px; align-items: flex-start; padding: 12px 16px; }
.risk-icon { font-size: 20px; color: #fa8c16; margin-top: 2px; }
.risk-title { font-size: 15px; font-weight: 500; margin-bottom: 6px; }
.risk-ports { display: flex; flex-wrap: wrap; gap: 10px; }
.risk-port { display: inline-flex; align-items: center; gap: 4px; font-size: 13px; }
.risk-proc { color: var(--p-text-secondary); }
.fw-toolbar { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; margin-bottom: 14px; }
.fw-hint { font-size: 12px; color: var(--p-text-secondary); margin-left: auto; }
.fw-foot { font-size: 12px; color: var(--p-text-secondary); padding: 10px 4px 0; }
.builtin-tag { margin-left: 8px; }
.preview-title { font-size: 13px; margin-bottom: 6px; color: var(--p-text-secondary); }
.preview-code {
  max-height: 280px; overflow: auto; padding: 10px 12px; border-radius: 6px;
  font-size: 12px; line-height: 1.5; background: var(--p-content); border: 1px solid var(--p-border);
}
.modal-tip { font-size: 12px; color: var(--p-text-secondary); margin-top: 8px; }
@media (max-width: 960px) { .fw-stats { grid-template-columns: repeat(2, 1fr); } }
</style>
