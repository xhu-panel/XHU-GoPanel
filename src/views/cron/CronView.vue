<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import dayjs from 'dayjs'
import {
  CheckCircleOutlined, ClockCircleOutlined, CloseCircleOutlined, DeleteOutlined,
  EditOutlined, FileTextOutlined, PlayCircleOutlined, PlusOutlined,
  QuestionCircleOutlined, ReloadOutlined, ScheduleOutlined, SearchOutlined,
  ThunderboltOutlined
} from '@ant-design/icons-vue'
import { fetchSites } from '../../api/sites'
import { fetchDatabases } from '../../api/databases'
import {
  clearCronLogs, createCronJob, deleteCronJob, fetchCronJobs,
  fetchCronLogs, fetchCronSummary, fetchCronTemplates, runCronJob,
  toggleCronJob, updateCronJob
} from '../../api/cron'

const jobs = ref([])
const summary = reactive({ total: 0, enabled: 0, today: 0, failed: 0, running: 0 })
const templates = ref([])
const sites = ref([])
const databases = ref([])
const loading = ref(false)
const keyword = ref('')
const typeFilter = ref('all')
const modalOpen = ref(false)
const saving = ref(false)
const logOpen = ref(false)
const logsLoading = ref(false)
const runs = ref([])
const activeRun = ref(null)
const helpOpen = ref(false)

const emptyForm = () => ({
  id: 0, name: '', type: 'shell', cron: '0 3 * * *', enabled: true,
  timeout: 30, script: '', target: '', extra: 'mysql', keep_days: 7
})
const form = reactive(emptyForm())

const typeOptions = [
  { value: 'shell', label: 'Shell 脚本' },
  { value: 'site_backup', label: '备份网站' },
  { value: 'db_backup', label: '备份数据库' },
  { value: 'dir_backup', label: '备份目录' },
  { value: 'clean_files', label: '清理旧文件' }
]
const engineOptions = [
  { value: 'mysql', label: 'MySQL / MariaDB' },
  { value: 'postgresql', label: 'PostgreSQL' },
  { value: 'redis', label: 'Redis' }
]
const schedulePresets = [
  { label: '每分钟', value: '* * * * *' },
  { label: '每 5 分钟', value: '*/5 * * * *' },
  { label: '每 10 分钟', value: '*/10 * * * *' },
  { label: '每 30 分钟', value: '*/30 * * * *' },
  { label: '每小时', value: '0 * * * *' },
  { label: '每 2 小时', value: '0 */2 * * *' },
  { label: '每天 03:00', value: '0 3 * * *' },
  { label: '每天 03:30', value: '30 3 * * *' },
  { label: '每周一 03:00', value: '0 3 * * 1' },
  { label: '每月 1 日 03:00', value: '0 3 1 * *' }
]

const typeLabel = (t) => typeOptions.find((x) => x.value === t)?.label || t || '-'
const typeColor = (t) => ({ shell: 'blue', site_backup: 'green', db_backup: 'cyan', dir_backup: 'geekblue', clean_files: 'orange' }[t] || 'default')

function cronText(expr) {
  const p = String(expr || '').trim().split(/\s+/)
  if (p.length !== 5) return '表达式需 5 段'
  if (p.join(' ') === '* * * * *') return '每分钟'
  if (/^\*\/\d+$/.test(p[0]) && p.slice(1).join(' ') === '* * * *') return `每隔 ${p[0].slice(2)} 分钟`
  if (p[0] === '*' && p[1] === '*' && p.slice(2).join(' ') === '* * *') return '每小时'
  if (p.slice(2).join(' ') === '* * *' && /^\*\/\d+$/.test(p[1])) return `每隔 ${p[1].slice(2)} 小时`
  if (p.slice(2).join(' ') === '* * *' && /^\d+$/.test(p[0]) && /^\d+$/.test(p[1])) return `每天 ${p[1].padStart(2, '0')}:${p[0].padStart(2, '0')}`
  return `分 ${p[0]} · 时 ${p[1]} · 日 ${p[2]} · 月 ${p[3]} · 周 ${p[4]}`
}
const presetValue = computed(() => schedulePresets.some((x) => x.value === form.cron) ? form.cron : '__custom__')

const filteredJobs = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  return jobs.value.filter((j) => {
    if (typeFilter.value !== 'all' && j.type !== typeFilter.value) return false
    if (!q) return true
    return [j.name, j.cron, cronText(j.cron), j.target, typeLabel(j.type)]
      .some((v) => String(v || '').toLowerCase().includes(q))
  })
})

function fmtTime(ts) {
  return ts ? dayjs(Number(ts)).format('YYYY-MM-DD HH:mm:ss') : '-'
}
function fmtDuration(ms) {
  if (ms == null || ms < 0) return '-'
  if (ms < 1000) return `${ms} ms`
  return `${(ms / 1000).toFixed(1)} s`
}
function statusTag(s) {
  return { success: 'success', failed: 'error', running: 'processing' }[s] || 'default'
}
function statusText(s) {
  return { success: '成功', failed: '失败', running: '执行中' }[s] || s || '-'
}

let pollTimer = null
let activeLogJobId = 0
function stopPolling() {
  if (pollTimer) { clearInterval(pollTimer); pollTimer = null }
}
function startPolling(jobId) {
  stopPolling()
  let left = 20
  pollTimer = setInterval(async () => {
    await Promise.all([
      loadJobs(), loadSummary(),
      logOpen.value && activeLogJobId === jobId ? loadRuns(jobId, true) : Promise.resolve()
    ])
    left--
    const running = runs.value.some((r) => r.status === 'running')
    if (left <= 0 || (!running && left < 18)) stopPolling()
  }, 1500)
}


async function loadJobs() {
  loading.value = true
  try {
    const list = await fetchCronJobs()
    jobs.value = Array.isArray(list) ? list : (list?.items || [])
  } catch (e) { message.error(e.message || '加载任务失败') }
  finally { loading.value = false }
}
async function loadSummary() {
  try { Object.assign(summary, await fetchCronSummary()) } catch { /* ignore */ }
}
async function loadMeta() {
  try { templates.value = await fetchCronTemplates() } catch { templates.value = [] }
  try {
    const [s, d] = await Promise.all([fetchSites(), fetchDatabases()])
    sites.value = Array.isArray(s) ? s : (s?.items || [])
    databases.value = Array.isArray(d) ? d : (d?.items || d?.list || [])
  } catch { sites.value = []; databases.value = [] }
}

function openCreate() {
  Object.assign(form, emptyForm())
  modalOpen.value = true
}
function openEdit(job) {
  Object.assign(form, emptyForm(), {
    id: job.id, name: job.name, type: job.type, cron: job.cron,
    enabled: !!job.enabled, timeout: job.timeout || 30,
    script: job.script || '', target: job.target || '', extra: job.extra || 'mysql',
    keep_days: job.keep_days ?? 7
  })
  modalOpen.value = true
}
function choosePreset(value) {
  if (value && value !== '__custom__') form.cron = value
}
function applyTemplate(name) {
  const t = templates.value.find((x) => x.name === name)
  if (!t) return
  form.name = form.name || t.name
  form.script = form.script ? `${form.script.trim()}\n${t.script}` : t.script
}
async function submitForm() {
  if (!form.name.trim()) return message.warning('请填写任务名称')
  if (!/^\S+\s+\S+\s+\S+\s+\S+\s+\S+$/.test(form.cron.trim())) return message.warning('请填写 5 段 Cron 表达式')
  saving.value = true
  try {
    const payload = {
      name: form.name.trim(), type: form.type, cron: form.cron.trim(),
      enabled: form.enabled, timeout: Number(form.timeout) || 30,
      keep_days: Number(form.keep_days) || 7,
      script: form.type === 'shell' ? form.script : '',
      target: form.type === 'shell' ? '' : String(form.target || '').trim(),
      extra: form.type === 'db_backup' ? form.extra : ''
    }
    if (form.id) await updateCronJob(form.id, payload)
    else await createCronJob(payload)
    message.success(form.id ? '已保存任务' : '已创建任务')
    modalOpen.value = false
    await Promise.all([loadJobs(), loadSummary()])
  } catch (e) { message.error(e.message || '保存失败') }
  finally { saving.value = false }
}

async function onToggle(job, checked) {
  try {
    await toggleCronJob(job.id, checked)
    message.success(checked ? '已启用' : '已停用')
    await Promise.all([loadJobs(), loadSummary()])
  } catch (e) {
    message.error(e.message || '操作失败')
    await loadJobs()
  }
}
async function onRun(job) {
  try {
    await runCronJob(job.id)
    message.success('已开始执行，可在执行日志中查看结果')
    startPolling(job.id)
    await Promise.all([loadJobs(), loadSummary()])
  } catch (e) { message.error(e.message || '执行失败') }
}
function confirmDelete(job) {
  Modal.confirm({
    title: `删除任务「${job.name}」？`,
    content: '该任务的执行日志也会一并删除，且不可恢复。',
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await deleteCronJob(job.id)
        message.success('已删除')
        await Promise.all([loadJobs(), loadSummary()])
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

async function loadRuns(jobId, silent = false) {
  if (!silent) logsLoading.value = true
  try {
    runs.value = await fetchCronLogs(jobId)
    if (!silent && !runs.value.some((r) => r.status === 'running')) {
      activeRun.value = runs.value[0] || null
    }
  } catch (e) { if (!silent) message.error(e.message || '加载日志失败') }
  finally { if (!silent) logsLoading.value = false }
}
async function openLogs(job) {
  activeLogJobId = job.id
  activeRun.value = null
  runs.value = []
  logOpen.value = true
  await loadRuns(job.id)
  if (runs.value.some((r) => r.status === 'running')) startPolling(job.id)
}
function clearLogs() {
  if (!activeLogJobId) return
  Modal.confirm({
    title: '清空该任务的执行日志？',
    content: '删除后不能恢复。',
    okText: '清空', okButtonProps: { danger: true }, cancelText: '取消',
    async onOk() {
      try {
        await clearCronLogs(activeLogJobId)
        runs.value = []
        activeRun.value = null
        message.success('已清空')
      } catch (e) { message.error(e.message || '清空失败') }
    }
  })
}

onMounted(async () => {
  await Promise.all([loadJobs(), loadSummary(), loadMeta()])
})
onBeforeUnmount(stopPolling)
</script>

<template>
  <div class="cron-page">
    <div class="cron-stats">
      <section class="p-box cron-stat">
        <span class="stat-icon"><ScheduleOutlined /></span>
        <div><div class="stat-num">{{ summary.total }}</div><div class="stat-label">任务总数</div></div>
      </section>
      <section class="p-box cron-stat">
        <span class="stat-icon ok"><CheckCircleOutlined /></span>
        <div><div class="stat-num">{{ summary.enabled }}</div><div class="stat-label">启用中</div></div>
      </section>
      <section class="p-box cron-stat">
        <span class="stat-icon info"><ThunderboltOutlined /></span>
        <div><div class="stat-num">{{ summary.today }}</div><div class="stat-label">今日执行</div></div>
      </section>
      <section class="p-box cron-stat">
        <span class="stat-icon danger"><CloseCircleOutlined /></span>
        <div><div class="stat-num">{{ summary.failed }}</div><div class="stat-label">累计失败</div></div>
      </section>
    </div>

    <div class="p-box cron-shell">
      <div class="cron-toolbar">
        <a-button type="primary" @click="openCreate"><template #icon><PlusOutlined /></template>新建任务</a-button>
        <a-button :loading="loading" @click="Promise.all([loadJobs(), loadSummary()])">
          <template #icon><ReloadOutlined /></template>刷新
        </a-button>
        <a-select v-model:value="typeFilter" class="type-select" :options="[{ value: 'all', label: '全部类型' }, ...typeOptions]" />
        <a-input v-model:value="keyword" allow-clear placeholder="搜索任务名称 / 周期 / 目标" class="cron-filter">
          <template #prefix><SearchOutlined /></template>
        </a-input>
        <a-button @click="helpOpen = true"><template #icon><QuestionCircleOutlined /></template>说明</a-button>
        <span class="cron-hint">共 {{ filteredJobs.length }} 个任务</span>
      </div>

      <a-table
        class="p-panel-table" :data-source="filteredJobs" :loading="loading"
        :locale="{ emptyText: '还没有计划任务，点「新建任务」开始' }"
        row-key="id" :pagination="filteredJobs.length > 12 ? { pageSize: 12, showTotal: (t) => `共 ${t} 个` } : false"
      >
        <a-table-column title="任务名称" :width="220">
          <template #default="{ record }">
            <div class="job-name">{{ record.name }}</div>
            <a-tag :color="typeColor(record.type)" class="job-type">{{ typeLabel(record.type) }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="执行周期" :width="240">
          <template #default="{ record }">
            <div class="job-cron">{{ cronText(record.cron) }}</div>
            <div class="job-sub"><code>{{ record.cron }}</code></div>
            <div class="job-sub">下次：{{ fmtTime(record.next_run_at) }}</div>
          </template>
        </a-table-column>
        <a-table-column title="上次执行" :width="190">
          <template #default="{ record }">
            <div>{{ fmtTime(record.last_run_at) }}</div>
            <a-tag v-if="record.last_status" :color="statusTag(record.last_status)" class="job-status">
              {{ statusText(record.last_status) }}
            </a-tag>
          </template>
        </a-table-column>
        <a-table-column title="状态" :width="90" align="center">
          <template #default="{ record }">
            <a-switch :checked="!!record.enabled" size="small" @change="(v) => onToggle(record, v)" />
          </template>
        </a-table-column>
        <a-table-column title="操作" :width="220">
          <template #default="{ record }">
            <a-space size="small">
              <a-button size="small" type="link" @click="onRun(record)"><PlayCircleOutlined />执行</a-button>
              <a-button size="small" type="link" @click="openLogs(record)"><FileTextOutlined />日志</a-button>
              <a-button size="small" type="link" @click="openEdit(record)"><EditOutlined /></a-button>
              <a-button size="small" type="link" danger @click="confirmDelete(record)"><DeleteOutlined /></a-button>
            </a-space>
          </template>
        </a-table-column>
      </a-table>
    </div>

    <a-modal
      v-model:open="modalOpen" :title="form.id ? '编辑计划任务' : '新建计划任务'"
      width="640px" wrap-class-name="panel-modal" :confirm-loading="saving" ok-text="保存" @ok="submitForm"
    >
      <a-form class="panel-form" :colon="false" :label-col="{ style: { width: '110px' } }">
        <a-form-item label="任务名称">
          <a-input v-model:value="form.name" placeholder="例如：每天凌晨备份网站" />
        </a-form-item>
        <a-form-item label="任务类型">
          <a-select v-model:value="form.type" :options="typeOptions" />
        </a-form-item>
        <a-form-item label="执行周期">
          <div class="cron-field">
            <a-select :value="presetValue" :options="[...schedulePresets, { label: '自定义表达式', value: '__custom__' }]" class="preset-select" @change="choosePreset" />
            <a-input v-model:value="form.cron" placeholder="分 时 日 月 周，例如 0 3 * * *" class="cron-input" />
          </div>
          <div class="panel-help">{{ cronText(form.cron) }} · 5 段格式：分(0-59) 时(0-23) 日(1-31) 月(1-12) 周(0-7)</div>
        </a-form-item>

        <template v-if="form.type === 'shell'">
          <a-form-item label="脚本模板">
            <a-select placeholder="选择模板快速填入" :options="templates.map((t) => ({ value: t.name, label: t.name }))" @change="applyTemplate" />
          </a-form-item>
          <a-form-item label="脚本内容">
            <a-textarea v-model:value="form.script" :rows="7" placeholder="输入要执行的 shell 命令，例如 nginx -t && systemctl reload nginx" class="mono-input" />
          </a-form-item>
        </template>

        <template v-else-if="form.type === 'site_backup'">
          <a-form-item label="选择站点">
            <a-select v-model:value="form.target" placeholder="选择要备份的站点" :options="sites.map((s) => ({ value: String(s.id), label: `${s.name} (${(s.domains || [])[0] || s.root || ''})` }))" />
          </a-form-item>
          <a-form-item label="保留天数">
            <a-input-number v-model:value="form.keep_days" :min="1" :max="3650" addon-after="天" />
            <div class="panel-help">备份保存在 /opt/panel-go/data/cron/backups，超过保留天数自动删除。</div>
          </a-form-item>
        </template>

        <template v-else-if="form.type === 'db_backup'">
          <a-form-item label="数据库类型">
            <a-select v-model:value="form.extra" :options="engineOptions" />
          </a-form-item>
          <a-form-item label="数据库名">
            <a-input v-model:value="form.target" placeholder="输入数据库名，MySQL 可留空由下拉选择" />
            <a-select
              v-if="form.extra === 'mysql' && databases.length"
              placeholder="或从现有数据库选择"
              :options="databases.map((d) => ({ value: d.name, label: d.name }))"
              class="mt-6"
              @change="(v) => { form.target = v }"
            />
          </a-form-item>
          <a-form-item label="保留天数">
            <a-input-number v-model:value="form.keep_days" :min="1" :max="3650" addon-after="天" />
          </a-form-item>
        </template>

        <template v-else-if="form.type === 'dir_backup'">
          <a-form-item label="备份目录">
            <a-input v-model:value="form.target" placeholder="绝对路径，例如 /www/wwwroot/example.com" />
          </a-form-item>
          <a-form-item label="保留天数">
            <a-input-number v-model:value="form.keep_days" :min="1" :max="3650" addon-after="天" />
          </a-form-item>
        </template>

        <template v-else-if="form.type === 'clean_files'">
          <a-form-item label="清理目录">
            <a-input v-model:value="form.target" placeholder="绝对路径，例如 /www/wwwroot/example.com/logs" />
            <div class="panel-help">仅删除目录中超过指定天数的文件，不允许直接清理系统关键目录。</div>
          </a-form-item>
          <a-form-item label="清理阈值">
            <a-input-number v-model:value="form.keep_days" :min="1" :max="3650" addon-after="天前的旧文件" />
          </a-form-item>
        </template>

        <a-form-item label="超时时间">
          <a-input-number v-model:value="form.timeout" :min="1" :max="1440" addon-after="分钟" />
          <div class="panel-help">执行超过设定时长会自动终止，默认 30 分钟。</div>
        </a-form-item>
        <a-form-item label="启用任务">
          <a-switch v-model:checked="form.enabled" />
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="logOpen" title="执行日志" width="760px" wrap-class-name="panel-modal" :footer="null">
      <div class="log-modal-head">
        <span>查看任务每次执行的时间、状态与输出。</span>
        <a-space>
          <a-button size="small" :loading="logsLoading" @click="loadRuns(activeLogJobId)"><ReloadOutlined />刷新</a-button>
          <a-button size="small" danger :disabled="!runs.length" @click="clearLogs">清空日志</a-button>
        </a-space>
      </div>
      <div class="log-split">
        <div class="log-list">
          <div
            v-for="r in runs" :key="r.id"
            class="log-item" :class="{ on: activeRun?.id === r.id }"
            @click="activeRun = r"
          >
            <div class="log-item-top">
              <b>{{ fmtTime(r.started_at) }}</b>
              <a-tag :color="statusTag(r.status)" class="no-margin">{{ statusText(r.status) }}</a-tag>
            </div>
            <div class="log-item-sub">
              <span>{{ r.trigger === 'manual' ? '手动执行' : '定时执行' }}</span>
              <span>耗时 {{ fmtDuration(r.duration_ms) }}</span>
              <span>退出码 {{ r.exit_code }}</span>
            </div>
          </div>
          <a-empty v-if="!runs.length && !logsLoading" description="暂无执行记录" />
        </div>
        <div class="log-output">
          <div class="log-output-title">输出内容</div>
          <pre v-if="activeRun?.output">{{ activeRun.output }}</pre>
          <div v-else class="log-output-empty">选择左侧一条记录查看输出</div>
        </div>
      </div>
    </a-modal>

    <a-modal v-model:open="helpOpen" title="计划任务说明" width="720px" wrap-class-name="panel-modal" :footer="null">
      <div class="cron-help">
        <h4>Cron 表达式（5 段）</h4>
        <p>格式为 <code>分 时 日 月 周</code>，例如 <code>*/5 * * * *</code> 每 5 分钟、<code>0 3 * * *</code> 每天 03:00、<code>0 3 * * 1</code> 每周一 03:00。</p>
        <p>支持 <code>*</code>（任意）、<code>*/n</code>（每隔 n）、<code>a-b</code>（区间）、<code>a,b,c</code>（列举）、<code>a-b/n</code>（区间内每隔 n）；周字段 0 和 7 都表示周日。日和周同时限定为满足其一即执行。</p>
        <h4>任务类型</h4>
        <ul>
          <li><b>Shell 脚本</b>：以 <code>/bin/bash -c</code> 执行自定义命令，工作目录为 <code>/www/wwwroot</code>。</li>
          <li><b>备份网站 / 目录</b>：打包为 tar.gz 存到 <code>/opt/panel-go/data/cron/backups</code>，自动清理超过保留天数的旧备份。</li>
          <li><b>备份数据库</b>：支持 MySQL / MariaDB（mysqldump）、PostgreSQL（pg_dump）、Redis（--rdb）。</li>
          <li><b>清理旧文件</b>：仅删除指定目录下超过阈值的普通文件，不允许直接清理系统关键目录。</li>
        </ul>
        <h4>执行与日志</h4>
        <p>调度器按分钟对齐触发，同一任务不会并发重叠执行；每条记录保存开始时间、耗时、退出码与输出（最多 200KB），可手动点「执行」立即运行并在日志里查看结果。任务与日志持久化在 <code>/opt/panel-go/data/cron_jobs.json</code> 与 <code>cron_runs.json</code>。</p>
      </div>
    </a-modal>
  </div>
</template>

<style scoped>
.cron-page { display: flex; flex-direction: column; gap: var(--p-gap); }
.cron-stats { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: var(--p-gap); }
.cron-stat { padding: 14px 16px; display: flex; align-items: center; gap: 12px; }
.stat-icon {
  width: 40px; height: 40px; flex: 0 0 40px; border-radius: 10px; display: inline-flex;
  align-items: center; justify-content: center; font-size: 19px;
  background: color-mix(in srgb, var(--p-primary) 14%, transparent); color: var(--p-primary);
}
.stat-icon.ok { background: color-mix(in srgb, #52c41a 14%, transparent); color: #52c41a; }
.stat-icon.info { background: color-mix(in srgb, #1677ff 14%, transparent); color: #1677ff; }
.stat-icon.danger { background: color-mix(in srgb, var(--p-danger) 14%, transparent); color: var(--p-danger); }
.stat-num { font-size: 22px; font-weight: 600; line-height: 1.2; color: var(--p-text); }
.stat-label { font-size: 12px; color: var(--p-text-muted); margin-top: 2px; }
.cron-shell { padding: 0 16px 16px; }
.cron-toolbar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; padding: 12px 0 14px; }
.type-select { width: 140px; }
.cron-filter { width: 260px; }
.cron-hint { margin-left: auto; font-size: 13px; color: var(--p-text-muted); }
.job-name { font-weight: 500; color: var(--p-text); }
.job-type { margin-top: 4px; }
.job-cron { color: var(--p-text); font-size: 13px; }
.job-sub { font-size: 12px; color: var(--p-text-muted); margin-top: 2px; }
.job-sub code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
.job-status { margin-top: 4px; }
.cron-field { display: flex; gap: 8px; width: 100%; }
.preset-select { width: 160px; flex: none; }
.cron-input { flex: 1; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
.mono-input { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; }
.mt-6 { margin-top: 6px; }
.log-modal-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 12px; font-size: 13px; color: var(--p-text-secondary); }
.log-split { display: grid; grid-template-columns: 300px 1fr; gap: 12px; min-height: 320px; }
.log-list { max-height: 420px; overflow-y: auto; border: 1px solid var(--p-border); border-radius: 6px; padding: 6px; }
.log-item { padding: 8px 10px; border-radius: 5px; cursor: pointer; }
.log-item:hover { background: var(--p-surface-hover); }
.log-item.on { background: color-mix(in srgb, var(--p-primary) 12%, transparent); }
.log-item-top { display: flex; align-items: center; justify-content: space-between; gap: 6px; font-size: 13px; }
.log-item-sub { display: flex; gap: 10px; margin-top: 4px; font-size: 11px; color: var(--p-text-muted); }
.no-margin { margin: 0; }
.log-output { border: 1px solid var(--p-border); border-radius: 6px; display: flex; flex-direction: column; min-width: 0; }
.log-output-title { padding: 8px 12px; border-bottom: 1px solid var(--p-border); font-size: 13px; font-weight: 600; }
.log-output pre {
  margin: 0; padding: 12px; max-height: 376px; overflow: auto; flex: 1;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 12px; line-height: 1.6; white-space: pre-wrap; word-break: break-all;
  color: var(--p-text); background: var(--p-content);
}
.log-output-empty { padding: 48px 12px; text-align: center; font-size: 13px; color: var(--p-text-muted); }
.cron-help h4 { margin: 14px 0 6px; font-size: 14px; }
.cron-help h4:first-child { margin-top: 0; }
.cron-help p, .cron-help li { font-size: 13px; line-height: 1.8; color: var(--p-text-secondary); }
.cron-help ul { margin: 0; padding-left: 20px; }
.cron-help code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; padding: 1px 5px; border-radius: 4px; background: var(--p-surface-hover); color: var(--p-text); }
@media (max-width: 1100px) {
  .cron-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .log-split { grid-template-columns: 1fr; }
}
</style>
