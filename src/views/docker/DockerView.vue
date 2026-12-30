<script setup>
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  BlockOutlined, CodeOutlined, ContainerOutlined, DatabaseOutlined, DeleteOutlined,
  DownloadOutlined, FileTextOutlined, PlusOutlined, ReloadOutlined,
  SearchOutlined, StopOutlined, PlayCircleOutlined, ThunderboltOutlined
} from '@ant-design/icons-vue'
import ContainerTerminal from '../../components/ContainerTerminal.vue'
import {
  createDockerContainer, createDockerNetwork, createDockerVolume,
  deleteDockerImage, deleteDockerNetwork, deleteDockerVolume,
  fetchDockerContainerLogs, fetchDockerContainers, fetchDockerImages,
  fetchDockerNetworks, fetchDockerOverview, fetchDockerStatus,
  fetchDockerVolumes, installDocker, operateDockerContainer, pullDockerImage
} from '../../api/docker'
import { fetchAppTasks } from '../../api/apps'

const loading = ref(false)
const installing = ref(false)
const status = reactive({ installed: false, active: false, version: '' })
const activeTab = ref('overview')
const keyword = ref('')

const overview = reactive({
  containers: { total: 0, running: 0, stopped: 0 },
  images: { total: 0, size: '0B' },
  networks: 0, volumes: 0, compose: 0, registries: 0,
  stats: []
})
const containers = ref([])
const images = ref([])
const networks = ref([])
const volumes = ref([])

const createOpen = ref(false)
const creating = ref(false)
const showAdvanced = ref(false)
const form = reactive(emptyForm())

const logOpen = ref(false)
const logName = ref('')
const termOpen = ref(false)
const termName = ref('')
const logText = ref('')
const logLoading = ref(false)

const pullOpen = ref(false)
const pullImage = ref('')
const pullSaving = ref(false)
const nameOpen = ref(false)
const nameKind = ref('network')
const nameValue = ref('')
const nameSaving = ref(false)

let installTimer = null
const restartOptions = [
  { value: 'no', label: '不重启' },
  { value: 'on-failure:5', label: '失败后重启（最多 5 次）' },
  { value: 'unless-stopped', label: '停止后马上重启（推荐）' },
  { value: 'always', label: '总是重启' }
]

function emptyForm() {
  return {
    name: '', image: '',
    ports: [{ hostPort: '', containerPort: '', protocol: 'tcp' }],
    restart: 'unless-stopped', network: '',
    mounts: [], env: [],
    command: '', memory: '', privileged: false, autoRemove: false,
    openPorts: true
  }
}

const filteredContainers = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return containers.value
  return containers.value.filter((c) =>
    (c.name || '').toLowerCase().includes(kw) ||
    (c.image || '').toLowerCase().includes(kw) ||
    (c.id || '').toLowerCase().includes(kw)
  )
})

const statCards = computed(() => [
  { label: '容器数量', value: overview.containers.total, sub: `${overview.containers.running} 个运行中`, icon: ContainerOutlined },
  { label: '镜像数量', value: overview.images.total, sub: `占用 ${overview.images.size || '0B'}`, icon: BlockOutlined },
  { label: '网络数量', value: overview.networks, sub: '已创建的网络', icon: ThunderboltOutlined },
  { label: '存储卷数量', value: overview.volumes, sub: '持久化数据卷', icon: DatabaseOutlined },
  { label: '编排数量', value: overview.compose, sub: 'Compose 项目（二期）', icon: FileTextOutlined },
  { label: '镜像仓库数量', value: overview.registries, sub: '暂未配置', icon: DownloadOutlined }
])

async function loadAll() {
  loading.value = true
  try {
    const st = await fetchDockerStatus()
    Object.assign(status, st)
    if (!st.active) return
    const [ov, cs, imgs, nets, vols] = await Promise.all([
      fetchDockerOverview(), fetchDockerContainers(), fetchDockerImages(),
      fetchDockerNetworks(), fetchDockerVolumes()
    ])
    Object.assign(overview, ov)
    containers.value = cs || []
    images.value = imgs || []
    networks.value = nets || []
    volumes.value = vols || []
  } catch (e) {
    message.error(e.message || '加载 Docker 信息失败')
  } finally {
    loading.value = false
  }
}

function watchInstall() {
  clearTimeout(installTimer)
  const tick = async () => {
    try {
      const st = await fetchDockerStatus()
      if (st.active) {
        installing.value = false
        message.success(`Docker ${st.version || ''} 安装完成`)
        await loadAll()
        return
      }
      const tasks = await fetchAppTasks()
      const t = (tasks || []).find((x) => x.key === 'docker')
      if (t?.status === 'failed') {
        installing.value = false
        message.error('Docker 安装失败：' + t.message)
        return
      }
    } catch (_) {
      // 轮询期间静默重试
    }
    installTimer = setTimeout(tick, 2500)
  }
  tick()
}

function onInstall() {
  Modal.confirm({
    title: '一键安装 Docker',
    content: '将执行 apt 安装 docker.io 并启用 docker.service，首次安装约需数分钟；进度与日志可在顶栏「当前任务」查看。安装不改动面板与现有 nftables 规则。',
    okText: '确认安装',
    cancelText: '取消',
    onOk: async () => {
      try {
        await installDocker()
        installing.value = true
        message.info('Docker 安装已开始，可在顶栏「当前任务」查看进度')
        watchInstall()
      } catch (e) {
        message.error(e.message || '提交安装任务失败')
      }
    }
  })
}

function openCreate(image = '') {
  Object.assign(form, emptyForm())
  form.image = image
  showAdvanced.value = false
  createOpen.value = true
}

function addPort() { form.ports.push({ hostPort: '', containerPort: '', protocol: 'tcp' }) }
function removePort(i) { form.ports.splice(i, 1) }
function addMount() { form.mounts.push({ type: 'volume', source: '', target: '', readOnly: false }) }
function removeMount(i) { form.mounts.splice(i, 1) }
function addEnv() { form.env.push('') }
function removeEnv(i) { form.env.splice(i, 1) }

async function submitCreate() {
  creating.value = true
  try {
    const payload = {
      name: form.name.trim(),
      image: form.image.trim(),
      ports: form.ports.filter((p) => p.containerPort.trim()).map((p) => ({
        hostPort: p.hostPort.trim(), containerPort: p.containerPort.trim(), protocol: p.protocol
      })),
      restart: form.restart,
      network: form.network,
      mounts: form.mounts.filter((m) => m.source.trim() && m.target.trim()),
      env: form.env.filter((e) => e.trim()),
      command: form.command.trim(),
      memory: form.memory.trim(),
      privileged: form.privileged,
      autoRemove: form.autoRemove,
      openPorts: form.openPorts
    }
    const res = await createDockerContainer(payload)
    const opened = res?.openedPorts || []
    message.success('容器创建成功' + (opened.length ? `，已同步放行端口 ${opened.join(', ')}` : ''))
    createOpen.value = false
    await loadAll()
  } catch (e) {
    message.error(e.message || '创建容器失败')
  } finally {
    creating.value = false
  }
}

function onOperate(c, action) {
  const labels = { start: '启动', stop: '停止', restart: '重启', pause: '暂停', unpause: '恢复' }
  if (action === 'delete') {
    Modal.confirm({
      title: `删除容器 ${c.name}`,
      content: '删除后容器及其可写层将不可恢复（已挂载的卷和主机目录不会删除）。运行中的容器将强制删除，请确认已备份重要数据。',
      okText: '确认删除',
      okButtonProps: { danger: true },
      cancelText: '取消',
      onOk: async () => {
        try {
          await operateDockerContainer(c.name, 'delete', c.state === 'running')
          message.success('容器已删除')
          await loadAll()
        } catch (e) { message.error(e.message || '删除失败') }
      }
    })
    return
  }
  operateDockerContainer(c.name, action)
    .then(() => { message.success(`${labels[action] || action}成功`); loadAll() })
    .catch((e) => message.error(e.message || '操作失败'))
}

async function showLogs(name) {
  logOpen.value = true
  logName.value = name
  logText.value = ''
  logLoading.value = true
  try {
    const res = await fetchDockerContainerLogs(name)
    logText.value = res?.logs || '（暂无日志）'
  } catch (e) {
    logText.value = e.message || '读取日志失败'
  } finally {
    logLoading.value = false
  }
}

function showTerminal(name) {
  termName.value = name
  termOpen.value = true
}

function openPull() { pullImage.value = ''; pullOpen.value = true }
async function submitPull() {
  const img = pullImage.value.trim()
  if (!img) return message.warning('请输入镜像名称')
  pullSaving.value = true
  try {
    await pullDockerImage(img)
    message.success(`镜像 ${img} 拉取完成`)
    pullOpen.value = false
    await loadAll()
  } catch (e) { message.error(e.message || '拉取失败') }
  finally { pullSaving.value = false }
}

function onDeleteImage(img) {
  const refName = img.repository === '<none>' ? img.id : `${img.repository}:${img.tag}`
  Modal.confirm({
    title: `删除镜像 ${refName}`,
    content: '若镜像正被容器使用，删除会被 Docker 拒绝，请先删除相关容器。',
    okText: '确认删除',
    okButtonProps: { danger: true },
    cancelText: '取消',
    onOk: async () => {
      try { await deleteDockerImage(img.id); message.success('镜像已删除'); await loadAll() }
      catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

function openNameDialog(kind) {
  nameKind.value = kind
  nameValue.value = ''
  nameOpen.value = true
}
async function submitName() {
  const name = nameValue.value.trim()
  if (!name) return message.warning('请输入名称')
  nameSaving.value = true
  try {
    if (nameKind.value === 'network') await createDockerNetwork(name)
    else await createDockerVolume(name)
    message.success(`${nameKind.value === 'network' ? '网络' : '存储卷'}创建成功`)
    nameOpen.value = false
    await loadAll()
  } catch (e) { message.error(e.message || '创建失败') }
  finally { nameSaving.value = false }
}

function onDeleteResource(kind, name) {
  const isNet = kind === 'network'
  Modal.confirm({
    title: `删除${isNet ? '网络' : '存储卷'} ${name}`,
    content: isNet ? '正在被容器使用的网络无法删除。' : '存储卷内的数据会一并删除，请确认已备份。',
    okText: '确认删除',
    okButtonProps: { danger: true },
    cancelText: '取消',
    onOk: async () => {
      try {
        if (isNet) await deleteDockerNetwork(name)
        else await deleteDockerVolume(name)
        message.success('已删除')
        await loadAll()
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

onMounted(() => loadAll())
onUnmounted(() => clearTimeout(installTimer))
</script>

<template>
  <div class="dk-page">
    <!-- 未安装：宝塔式一键安装引导 -->
    <div v-if="!status.active" class="dk-install-wrap">
      <div class="dk-install-card p-box">
        <div class="dk-install-icon"><BlockOutlined /></div>
        <h2 class="dk-install-title">Docker 尚未安装</h2>
        <p class="dk-install-desc">
          安装 Docker 后可在此统一管理容器、本地镜像、网络与存储卷，支持创建容器、端口映射、目录挂载与日志排查。
        </p>
        <div class="dk-install-notes">
          <div>· 通过系统源安装 <code>docker.io</code> 并启用 <code>docker.service</code></div>
          <div>· 安装进度与日志可在顶栏「当前任务」实时查看</div>
          <div>· 不改动面板配置、SSH 与现有 nftables 防火墙规则</div>
          <div>· 建议保留至少 1GB 可用磁盘空间</div>
        </div>
        <a-button type="primary" size="large" :loading="installing" @click="onInstall">
          {{ installing ? '安装进行中…' : '一键安装 Docker' }}
        </a-button>
        <div v-if="installing" class="dk-install-tip">正在后台安装，完成后本页面会自动切换到 Docker 总览。</div>
      </div>
    </div>

    <template v-else>
      <div class="dk-toolbar">
        <a-tabs v-model:activeKey="activeTab" class="dk-tabs">
          <a-tab-pane key="overview" tab="总览" />
          <a-tab-pane key="containers" tab="容器" />
          <a-tab-pane key="images" tab="本地镜像" />
          <a-tab-pane key="networks" tab="网络" />
          <a-tab-pane key="volumes" tab="存储卷" />
        </a-tabs>
        <div class="dk-tools">
          <span class="dk-version">Docker {{ status.version }}</span>
          <a-button size="small" @click="loadAll"><template #icon><ReloadOutlined /></template></a-button>
        </div>
      </div>

      <!-- 总览 -->
      <template v-if="activeTab === 'overview'">
        <div class="dk-stats">
          <div v-for="card in statCards" :key="card.label" class="dk-stat p-box">
            <component :is="card.icon" class="dk-stat-icon" />
            <div>
              <div class="dk-stat-num">{{ card.value }}</div>
              <div class="dk-stat-label">{{ card.label }}</div>
              <div class="dk-stat-sub">{{ card.sub }}</div>
            </div>
          </div>
        </div>
        <div class="p-box dk-box">
          <div class="dk-box-head">
            <span class="dk-box-title">运行中容器负载</span>
            <span class="p-muted dk-box-hint">实时 CPU 与内存占用</span>
          </div>
          <div v-if="!overview.stats.length" class="dk-empty">当前没有运行中的容器</div>
          <div v-else class="dk-container-grid">
            <div v-for="s in overview.stats" :key="s.name" class="dk-load-card">
              <div class="dk-load-name">{{ s.name }}</div>
              <div class="dk-load-row"><span>CPU 使用率</span><strong>{{ s.cpu }}</strong></div>
              <div class="dk-load-row"><span>内存使用</span><strong>{{ s.memUsage }} ({{ s.memPerc }})</strong></div>
              <div class="dk-load-row"><span>网络 I/O</span><strong>{{ s.netIO }}</strong></div>
            </div>
          </div>
        </div>
      </template>

      <!-- 容器 -->
      <template v-else-if="activeTab === 'containers'">
        <div class="dk-toolbar-row">
          <a-button type="primary" size="small" @click="openCreate()">
            <template #icon><PlusOutlined /></template>创建容器
          </a-button>
          <a-input v-model:value="keyword" size="small" class="dk-search" allow-clear placeholder="搜索容器名称 / 镜像 / ID">
            <template #prefix><SearchOutlined /></template>
          </a-input>
          <span class="p-muted dk-hint">共 {{ containers.length }} 个容器，{{ overview.containers.running }} 个运行中</span>
        </div>
        <div class="p-box dk-box">
          <a-table
            class="p-panel-table" :data-source="filteredContainers" row-key="id"
            :pagination="false" :loading="loading" :scroll="{ x: 980 }"
          >
            <a-table-column title="容器名称" data-index="name" :width="170">
              <template #default="{ record }"><strong>{{ record.name }}</strong></template>
            </a-table-column>
            <a-table-column title="ID" data-index="id" :width="100">
              <template #default="{ record }"><code>{{ record.id }}</code></template>
            </a-table-column>
            <a-table-column title="状态" data-index="state" :width="100">
              <template #default="{ record }">
                <span class="dk-state" :class="record.state === 'running' ? 'st-on' : 'st-off'">
                  {{ record.state === 'running' ? '运行中' : record.state }}
                </span>
              </template>
            </a-table-column>
            <a-table-column title="镜像" data-index="image" :width="180" ellipsis />
            <a-table-column title="端口映射" data-index="ports" :width="210" ellipsis>
              <template #default="{ record }">
                <span class="p-muted" :title="record.ports">{{ record.ports || '—' }}</span>
              </template>
            </a-table-column>
            <a-table-column title="操作" :width="220">
              <template #default="{ record }">
                <div class="dk-actions">
                  <a v-if="record.state !== 'running'" @click="onOperate(record, 'start')">启动</a>
                  <a v-else @click="onOperate(record, 'stop')">停止</a>
                  <a @click="onOperate(record, 'restart')">重启</a>
                  <a @click="showLogs(record.name)">日志</a>
                  <a v-if="record.state === 'running'" @click="showTerminal(record.name)"><CodeOutlined /> 终端</a>
                  <a class="dk-danger" @click="onOperate(record, 'delete')">删除</a>
                </div>
              </template>
            </a-table-column>
            <template #emptyText><a-empty description="暂无容器" /></template>
          </a-table>
        </div>
      </template>

      <!-- 本地镜像 -->
      <template v-else-if="activeTab === 'images'">
        <div class="dk-toolbar-row">
          <a-button type="primary" size="small" @click="openPull">
            <template #icon><DownloadOutlined /></template>拉取镜像
          </a-button>
          <a-button size="small" @click="openCreate()"><template #icon><PlusOutlined /></template>从镜像创建容器</a-button>
          <span class="p-muted dk-hint">共 {{ images.length }} 个本地镜像</span>
        </div>
        <div class="p-box dk-box">
          <a-table class="p-panel-table" :data-source="images" row-key="id" :pagination="false" :loading="loading">
            <a-table-column title="镜像名" :width="220">
              <template #default="{ record }">
                <span v-if="record.repository !== '<none>'">{{ record.repository }}:{{ record.tag }}</span>
                <span v-else class="p-muted">&lt;none&gt;:{{ record.tag }}</span>
              </template>
            </a-table-column>
            <a-table-column title="ID" data-index="id" :width="110">
              <template #default="{ record }"><code>{{ record.id }}</code></template>
            </a-table-column>
            <a-table-column title="大小" data-index="size" :width="110" />
            <a-table-column title="创建时间" data-index="createdSince" :width="140" />
            <a-table-column title="操作" :width="180">
              <template #default="{ record }">
                <div class="dk-actions">
                  <a @click="openCreate(record.repository !== '<none>' ? `${record.repository}:${record.tag}` : record.id)">创建容器</a>
                  <a class="dk-danger" @click="onDeleteImage(record)">删除</a>
                </div>
              </template>
            </a-table-column>
            <template #emptyText><a-empty description="暂无本地镜像" /></template>
          </a-table>
        </div>
      </template>

      <!-- 网络 -->
      <template v-else-if="activeTab === 'networks'">
        <div class="dk-toolbar-row">
          <a-button type="primary" size="small" @click="openNameDialog('network')">
            <template #icon><PlusOutlined /></template>创建网络
          </a-button>
          <span class="p-muted dk-hint">共 {{ networks.length }} 个网络</span>
        </div>
        <div class="p-box dk-box">
          <a-table class="p-panel-table" :data-source="networks" row-key="name" :pagination="false" :loading="loading">
            <a-table-column title="网络名" data-index="name" :width="220" />
            <a-table-column title="驱动" data-index="driver" :width="120" />
            <a-table-column title="作用域" data-index="scope" :width="120" />
            <a-table-column title="ID" data-index="id" :width="120">
              <template #default="{ record }"><code>{{ record.id }}</code></template>
            </a-table-column>
            <a-table-column title="操作" :width="120">
              <template #default="{ record }">
                <a v-if="!['bridge', 'host', 'none'].includes(record.name)" class="dk-danger" @click="onDeleteResource('network', record.name)">删除</a>
                <span v-else class="p-muted">系统默认</span>
              </template>
            </a-table-column>
            <template #emptyText><a-empty description="暂无网络" /></template>
          </a-table>
        </div>
      </template>

      <!-- 存储卷 -->
      <template v-else-if="activeTab === 'volumes'">
        <div class="dk-toolbar-row">
          <a-button type="primary" size="small" @click="openNameDialog('volume')">
            <template #icon><PlusOutlined /></template>创建存储卷
          </a-button>
          <span class="p-muted dk-hint">共 {{ volumes.length }} 个存储卷</span>
        </div>
        <div class="p-box dk-box">
          <a-table class="p-panel-table" :data-source="volumes" row-key="name" :pagination="false" :loading="loading">
            <a-table-column title="卷名" data-index="name" :width="240" />
            <a-table-column title="驱动" data-index="driver" :width="120" />
            <a-table-column title="大小" data-index="size" :width="120" />
            <a-table-column title="操作" :width="120">
              <template #default="{ record }">
                <a class="dk-danger" @click="onDeleteResource('volume', record.name)">删除</a>
              </template>
            </a-table-column>
            <template #emptyText><a-empty description="暂无存储卷" /></template>
          </a-table>
        </div>
      </template>
    </template>

    <!-- 创建容器弹窗 -->
    <a-modal v-model:open="createOpen" title="创建容器" :width="640" :confirm-loading="creating"
      ok-text="创建" cancel-text="取消" @ok="submitCreate">
      <div class="dk-form">
        <a-form layout="vertical" size="small">
          <div class="dk-form-row">
            <a-form-item label="容器名称" required>
              <a-input v-model:value="form.name" placeholder="如 demo-nginx" />
            </a-form-item>
            <a-form-item label="镜像" required>
              <a-input v-model:value="form.image" placeholder="如 nginx:alpine，本地缺失时自动拉取" />
            </a-form-item>
          </div>

          <a-form-item label="端口映射">
            <div v-for="(p, i) in form.ports" :key="i" class="dk-port-row">
              <a-input v-model:value="p.hostPort" placeholder="主机端口（留空随机）" style="width: 170px" />
              <span class="dk-arrow">→</span>
              <a-input v-model:value="p.containerPort" placeholder="容器端口" style="width: 140px" />
              <a-select v-model:value="p.protocol" style="width: 84px">
                <a-select-option value="tcp">TCP</a-select-option>
                <a-select-option value="udp">UDP</a-select-option>
              </a-select>
              <a class="dk-danger" @click="removePort(i)">删除</a>
            </div>
            <a-button size="small" type="dashed" @click="addPort"><template #icon><PlusOutlined /></template>添加端口</a-button>
            <div class="dk-tip">
              <a-checkbox v-model:checked="form.openPorts">同步在防火墙放行主机端口</a-checkbox>
              <span class="p-muted">（当前防火墙默认拒绝，建议勾选，否则映射端口无法从外部访问）</span>
            </div>
          </a-form-item>

          <a-form-item label="重启策略">
            <a-select v-model:value="form.restart" :options="restartOptions" style="width: 260px" />
          </a-form-item>

          <a-button type="link" size="small" class="dk-adv-btn" @click="showAdvanced = !showAdvanced">
            {{ showAdvanced ? '收起更多设置' : '更多设置：网络 / 挂载 / 环境变量 / 限额' }}
          </a-button>

          <template v-if="showAdvanced">
            <a-form-item label="网络">
              <a-input v-model:value="form.network" placeholder="留空使用默认网络（如 bridge）" />
            </a-form-item>

            <a-form-item label="挂载（存储卷或本机目录）">
              <div v-for="(m, i) in form.mounts" :key="i" class="dk-port-row">
                <a-select v-model:value="m.type" style="width: 92px">
                  <a-select-option value="volume">存储卷</a-select-option>
                  <a-select-option value="bind">本机目录</a-select-option>
                </a-select>
                <a-input v-model:value="m.source" placeholder="卷名或绝对路径" style="width: 170px" />
                <span class="dk-arrow">→</span>
                <a-input v-model:value="m.target" placeholder="容器内绝对路径" style="width: 140px" />
                <a-checkbox v-model:checked="m.readOnly">只读</a-checkbox>
                <a class="dk-danger" @click="removeMount(i)">删除</a>
              </div>
              <a-button size="small" type="dashed" @click="addMount"><template #icon><PlusOutlined /></template>添加挂载</a-button>
            </a-form-item>

            <a-form-item label="环境变量（KEY=VALUE）">
              <div v-for="(_, i) in form.env" :key="i" class="dk-port-row">
                <a-input v-model:value="form.env[i]" placeholder="如 TZ=Asia/Shanghai" style="width: 320px" />
                <a class="dk-danger" @click="removeEnv(i)">删除</a>
              </div>
              <a-button size="small" type="dashed" @click="addEnv"><template #icon><PlusOutlined /></template>添加变量</a-button>
            </a-form-item>

            <div class="dk-form-row">
              <a-form-item label="内存限额（如 512m / 1g）">
                <a-input v-model:value="form.memory" placeholder="留空不限制" />
              </a-form-item>
              <a-form-item label="启动命令（可选）">
                <a-input v-model:value="form.command" placeholder="如 nginx -g daemon off;" />
              </a-form-item>
            </div>
            <div class="dk-form-checks">
              <a-checkbox v-model:checked="form.privileged">特权模式（不建议使用）</a-checkbox>
              <a-checkbox v-model:checked="form.autoRemove">退出后自动删除容器</a-checkbox>
            </div>
          </template>
        </a-form>
      </div>
    </a-modal>

    <!-- 容器日志弹窗 -->
    <a-modal v-model:open="logOpen" :title="`容器日志 · ${logName}`" :width="760" :footer="null">
      <pre class="dk-log-box">{{ logLoading ? '加载中…' : logText }}</pre>
    </a-modal>

    <!-- 容器 Web 终端弹窗 -->
    <a-modal v-model:open="termOpen" :title="`容器终端 · ${termName}`" :width="860"
      :footer="null" :destroy-on-close="true">
      <ContainerTerminal v-if="termOpen && termName" :name="termName" />
    </a-modal>

    <!-- 拉取镜像弹窗 -->
    <a-modal v-model:open="pullOpen" title="拉取镜像" :confirm-loading="pullSaving"
      ok-text="拉取" cancel-text="取消" @ok="submitPull">
      <a-input v-model:value="pullImage" placeholder="如 nginx:alpine / redis:7" />
      <div class="dk-tip p-muted">镜像较大时拉取可能需要几分钟，请耐心等待。</div>
    </a-modal>

    <!-- 创建网络/卷弹窗 -->
    <a-modal v-model:open="nameOpen" :title="`创建${nameKind === 'network' ? '网络' : '存储卷'}`"
      :confirm-loading="nameSaving" ok-text="创建" cancel-text="取消" @ok="submitName">
      <a-input v-model:value="nameValue" :placeholder="nameKind === 'network' ? '如 app-net' : '如 app-data'" />
    </a-modal>
  </div>
</template>

<style scoped>
.dk-page { display: flex; flex-direction: column; gap: var(--p-gap, 14px); }
.dk-install-wrap { display: flex; align-items: center; justify-content: center; min-height: 60vh; }
.dk-install-card {
  width: min(560px, 100%); padding: 36px 32px; border-radius: 14px;
  display: flex; flex-direction: column; align-items: center; text-align: center; gap: 14px;
}
.dk-install-icon {
  width: 64px; height: 64px; border-radius: 16px; display: flex; align-items: center; justify-content: center;
  font-size: 32px; color: #fff; background: linear-gradient(135deg, var(--p-brand-from), var(--p-brand-to));
}
.dk-install-title { margin: 4px 0 0; font-size: 20px; font-weight: 600; color: var(--p-text); }
.dk-install-desc { margin: 0; font-size: 14px; color: var(--p-text-secondary); line-height: 1.7; }
.dk-install-notes {
  width: 100%; text-align: left; padding: 12px 16px; border-radius: 8px;
  background: var(--p-surface-hover); border: 1px solid var(--p-border);
  font-size: 13px; color: var(--p-text-secondary); line-height: 1.9;
}
.dk-install-notes code { color: var(--p-primary); }
.dk-install-tip { font-size: 12px; color: var(--p-text-muted); }

.dk-toolbar { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 10px; }
.dk-tabs :deep(.ant-tabs-nav) { margin-bottom: 0; }
.dk-tabs :deep(.ant-tabs-tab) { font-size: 14px; padding: 8px 4px; }
.dk-tools { display: flex; align-items: center; gap: 10px; }
.dk-version { font-size: 12px; color: var(--p-text-muted); }
.dk-toolbar-row { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; }
.dk-search { width: 280px; }
.dk-hint { font-size: 12px; margin-left: auto; }

.dk-stats { display: grid; grid-template-columns: repeat(6, minmax(0, 1fr)); gap: var(--p-gap, 14px); }
.dk-stat {
  padding: 14px 16px; border-radius: 10px; display: flex; align-items: center; gap: 12px;
}
.dk-stat-icon { font-size: 26px; color: var(--p-nav-active); flex: 0 0 auto; }
.dk-stat-num { font-size: 22px; font-weight: 600; line-height: 1.25; color: var(--p-text); }
.dk-stat-label { font-size: 13px; color: var(--p-text-secondary); }
.dk-stat-sub { font-size: 11px; color: var(--p-text-muted); }

.dk-box { padding: 14px 16px; }
.dk-box-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px; }
.dk-box-title { font-size: 15px; font-weight: 600; color: var(--p-text); }
.dk-box-hint { font-size: 12px; }
.dk-empty { padding: 36px 0; text-align: center; color: var(--p-text-muted); font-size: 13px; }
.dk-container-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(240px, 1fr)); gap: 12px; }
.dk-load-card {
  padding: 12px 14px; border-radius: 8px; background: var(--p-surface-hover);
  border: 1px solid var(--p-border); display: flex; flex-direction: column; gap: 6px;
}
.dk-load-name { font-size: 14px; font-weight: 600; color: var(--p-text); margin-bottom: 2px; }
.dk-load-row { display: flex; justify-content: space-between; font-size: 12px; color: var(--p-text-secondary); }
.dk-load-row strong { color: var(--p-text); font-weight: 500; }

.dk-state {
  display: inline-flex; align-items: center; height: 20px; padding: 0 8px;
  border-radius: 4px; font-size: 11px;
}
.st-on { color: var(--p-success); background: color-mix(in srgb, var(--p-success) 12%, transparent); }
.st-off { color: var(--p-text-secondary); background: var(--p-surface-hover); border: 1px solid var(--p-border); }
.dk-actions { display: flex; flex-wrap: wrap; gap: 12px; font-size: 13px; }
.dk-actions a { cursor: pointer; color: var(--p-primary); }
.dk-danger { color: var(--p-danger) !important; }

.dk-form :deep(.ant-form-item) { margin-bottom: 12px; }
.dk-form-row { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.dk-port-row { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; margin-bottom: 8px; font-size: 13px; }
.dk-arrow { color: var(--p-text-muted); }
.dk-tip { margin-top: 8px; font-size: 12px; }
.dk-adv-btn { padding-left: 0; }
.dk-form-checks { display: flex; gap: 20px; font-size: 13px; }
.dk-log-box {
  max-height: 460px; overflow: auto; margin: 0; padding: 12px; border-radius: 8px;
  background: var(--p-content); border: 1px solid var(--p-border);
  color: var(--p-text-secondary); font-size: 12px; line-height: 1.6;
  white-space: pre-wrap; word-break: break-all;
}
@media (max-width: 1400px) { .dk-stats { grid-template-columns: repeat(3, minmax(0, 1fr)); } }
@media (max-width: 800px) { .dk-stats { grid-template-columns: repeat(2, minmax(0, 1fr)); } .dk-form-row { grid-template-columns: 1fr; } }
</style>
