<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { PlusOutlined } from '@ant-design/icons-vue'
import dayjs from 'dayjs'
import {
  batchCreateSites, createSite, fetchContainers, fetchSiteGlobals,
  fetchSiteRuntimes, saveSiteGlobals, updateSite
} from '../../api/sites'
import { fetchApps } from '../../api/apps'

const props = defineProps({
  open: { type: Boolean, default: false },
  site: { type: Object, default: null },
  runtime: { type: String, default: 'php' }
})
const emit = defineEmits(['update:open', 'saved'])

const formRef = ref()
const submitting = ref(false)
const tab = ref('create')
const runtimes = ref([])
const rewriteOptions = ref([])
const categories = ref(['默认分类'])
const containers = ref([])
const installedApps = reactive({ php: [], node: [], python: [], go: [], java: [], db: [] })
const newCategory = ref('')
const addingCategory = ref(false)

const form = reactive({
  projectType: 'php',
  domains: '',
  remark: '',
  category: '默认分类',
  expireAt: null,
  root: '',
  rootTouched: false,
  phpMode: 'fpm',
  phpVersion: '',
  rewrite: 'none',
  ftp: false,
  ftpUser: '',
  ftpPassword: '',
  pkg: 'npm',
  pythonMode: 'command',
  deployMode: 'runtime',
  runtime: '',
  runFile: '',
  command: '',
  port: 80,
  appPort: 3000,
  runUser: 'www-data',
  target: '',
  database: false,
  databaseMode: '',
  dbUser: '',
  dbPassword: '',
  dbName: '',
  dbPort: 3306,
  charset: 'utf8mb4',
  batch: ''
})

const typeTitles = {
  php: '添加站点 - 支持批量建站',
  node: '添加 Node 项目',
  proxy: '添加反向代理',
  go: '添加 Go 项目',
  python: '添加 Python 项目',
  java: '添加 Java 项目'
}
const title = computed(() => props.site ? '编辑站点' : (typeTitles[form.projectType] || '添加站点'))
const isEdit = computed(() => !!props.site)
const isBatch = computed(() => tab.value === 'batch' && !isEdit.value && form.projectType === 'php')
const isProxy = computed(() => form.projectType === 'proxy')
const isProgram = computed(() => ['node', 'python', 'go', 'java'].includes(form.projectType))
const hasDB = computed(() => isProgram.value || (form.projectType === 'php' && form.phpMode !== 'static'))
const isBinary = computed(() => (form.projectType === 'go' || form.projectType === 'java') && form.deployMode === 'binary')
const needRuntime = computed(() => hasDB.value && form.projectType !== 'php' && !isBinary.value)

const runtimeInfo = computed(() => runtimes.value.find((r) => r.kind === form.projectType))
const runtimeOptions = computed(() => {
  const list = []
  const appVersions = installedApps[form.projectType] || []
  if (form.projectType === 'python') {
    const venvs = (currentGlobals.venvironments || []).filter((v) => v.runtime === 'python')
    for (const v of venvs) list.push({ label: `虚拟环境：${v.name}`, value: 'venv:' + v.name })
  }
  for (const v of appVersions) {
    if (!list.some((x) => x.value === v)) list.push({ label: v, value: v })
  }
  if (runtimeInfo.value?.installed && runtimeInfo.value.version && !list.some((x) => x.value === runtimeInfo.value.version)) {
    list.push({ label: runtimeInfo.value.version, value: runtimeInfo.value.version })
  }
  if (!runtimeInfo.value?.installed && !list.length) {
    list.push({ label: '尚未安装，站点会保持停止', value: '' })
  }
  return list
})
const phpOptions = computed(() => {
  const list = installedApps.php.slice()
  if (runtimeInfo.value?.kind === 'php' && runtimeInfo.value.installed && runtimeInfo.value.version && !list.includes(runtimeInfo.value.version)) {
    list.unshift(runtimeInfo.value.version)
  }
  return list.map((v) => ({ label: 'PHP ' + v, value: v }))
})
const dbOptions = computed(() => installedApps.db.map((v) => ({ label: 'MySQL ' + v, value: v })))
const currentGlobals = reactive({ defaultHtml: '', defaultIndex: [], categories: [], runtimes: [], venvironments: [] })

function randomPassword(n = 16) {
  const chars = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789'
  let s = ''
  for (let i = 0; i < n; i++) s += chars[Math.floor(Math.random() * chars.length)]
  return s
}
function firstDomain() {
  return String(form.domains || '').split(/\r?\n/).map((s) => s.trim()).filter(Boolean)[0] || ''
}
function dbIdent(s) {
  let t = String(s || '').replace(/\./g, '_').replace(/\W/g, '_')
  if (!/^[A-Za-z]/.test(t)) t = 'db_' + t
  return t.slice(0, 32)
}
function defaultCommand() {
  const p = form.appPort || 3000
  const f = form.runFile || ''
  switch (form.projectType) {
    case 'node':
      if (form.pkg === 'yarn') return 'yarn start'
      if (form.pkg === 'pnpm') return 'pnpm start'
      return 'npm start || node ' + (f || 'app.js')
    case 'python':
      if (form.pythonMode === 'gunicorn') return `gunicorn -b 0.0.0.0:${p} app:app`
      if (form.pythonMode === 'uwsgi') return `uwsgi --http 0.0.0.0:${p} --wsgi-file ${f || 'app.py'}`
      return 'python3 ' + (f || 'app.py')
    case 'go':
      return isBinary.value ? './' + (f || 'main').replace(/^\.\//, '') : 'go run .'
    case 'java':
      if (isBinary.value) return './' + (f || 'app').replace(/^\.\//, '')
      return 'java -jar ' + (f || 'app.jar')
    case 'php':
      return form.phpMode === 'cli' ? `php -S 0.0.0.0:${p} ${f || 'index.php'}` : ''
    default:
      return ''
  }
}
function onTypeChange() {
  const type = form.projectType
  form.phpMode = type === 'php' ? 'fpm' : ''
  form.pkg = 'npm'
  form.pythonMode = 'command'
  form.deployMode = 'runtime'
  form.rewrite = type === 'php' ? 'none' : ''
  form.database = isProgram.value || (type === 'php' && form.phpMode !== 'static')
  form.databaseMode = ''
  form.ftp = false
  form.port = 80
  form.appPort = type === 'python' ? 8000 : type === 'go' ? 8080 : type === 'java' ? 8090 : 3000
  form.runFile = type === 'node' ? 'app.js' : type === 'python' ? 'app.py' : type === 'go' ? 'main.go' : type === 'java' ? 'app.jar' : ''
  form.command = defaultCommand()
  form.runUser = 'www-data'
  form.target = ''
  form.runtime = runtimeOptions.value[0]?.value || ''
  form.phpVersion = phpOptions.value[0]?.value || runtimeInfo.value?.version || ''
  form.rootTouched = false
  if (!isProxy.value && !form.rootTouched) form.root = `/www/wwwroot/${firstDomain() || 'www.domain.com'}`
}
function onDomainsInput() {
  const d = firstDomain()
  if (!form.rootTouched && !isEdit.value) form.root = d ? `/www/wwwroot/${d}` : ''
  if (!form.remark) form.remark = d
  if (!form.dbName) form.dbName = dbIdent(d)
  if (form.databaseMode === 'create' && !form.dbUser) form.dbUser = form.dbName.slice(0, 32)
  if (!form.ftpUser) form.ftpUser = 'ftp_' + d.replace(/[.-]/g, '_').slice(0, 24)
  if (!form.ftpPassword) form.ftpPassword = randomPassword(12)
}
function onPhpModeChange() {
  form.database = form.phpMode !== 'static'
  if (form.phpMode === 'static') {
    form.rewrite = 'none'
    form.databaseMode = ''
    form.ftp = false
  } else {
    form.phpVersion = form.phpVersion || phpOptions.value[0]?.value || runtimeInfo.value?.version || ''
  }
  form.command = defaultCommand()
}
function onDatabaseModeChange() {
  form.database = !!form.databaseMode
  if (form.databaseMode === 'create') {
    form.dbName = form.dbName || dbIdent(firstDomain())
    form.dbUser = form.dbName.slice(0, 32)
    form.dbPassword = randomPassword(16)
  } else if (form.databaseMode === 'connect') {
    form.dbUser = ''
    form.dbPassword = ''
  }
}
function onDeployModeChange() {
  form.runFile = form.projectType === 'go'
    ? (isBinary.value ? 'main' : 'main.go')
    : (isBinary.value ? 'app' : 'app.jar')
  form.command = defaultCommand()
  form.runtime = isBinary.value ? '' : (runtimeOptions.value[0]?.value || '')
  if (isBinary.value) form.appPort = form.projectType === 'go' ? 8080 : 8090
}
function onStartModeChange() {
  form.command = defaultCommand()
}
function addCategory() {
  const name = newCategory.value.trim()
  if (!name) return message.warning('请输入分类名称')
  if (name.length > 20) return message.warning('分类名称最多 20 个字')
  if (!categories.value.includes(name)) {
    categories.value.push(name)
    currentGlobals.categories = categories.value.slice()
    saveSiteGlobals(currentGlobals).catch(() => {})
  }
  form.category = name
  newCategory.value = ''
  addingCategory.value = false
}

function resetForm() {
  tab.value = 'create'
  const src = props.site
  const type = src ? (src.runtime === 'static' ? 'php' : (src.runtime || 'php')) : (props.runtime || 'php')
  Object.assign(form, {
    projectType: type,
    domains: src ? (src.domains || []).join('\n') : '',
    remark: src?.remark || '',
    category: src?.category || categories.value[0] || '默认分类',
    expireAt: src?.expireAt ? dayjs(src.expireAt) : null,
    root: src?.root || '',
    rootTouched: !!src?.root,
    phpMode: src ? (src.phpMode || (src.runtime === 'static' ? 'static' : 'fpm')) : 'fpm',
    phpVersion: src?.runtimeVersion || '',
    rewrite: src?.rewrite || 'none',
    ftp: !!src?.ftpUser,
    ftpUser: src?.ftpUser || '',
    ftpPassword: '',
    pkg: src?.pkg || 'npm',
    pythonMode: src?.pythonMode || 'command',
    deployMode: src?.deployMode || 'runtime',
    runtime: src?.runtimeVersion || '',
    runFile: src?.startFile || '',
    command: src?.startCommand || '',
    port: src?.port || 80,
    appPort: src?.projectPort || (type === 'python' ? 8000 : type === 'go' ? 8080 : type === 'java' ? 8090 : 3000),
    runUser: src?.runUser || 'www-data',
    target: src?.proxyTarget || '',
    database: !!src?.dbMode && src.dbMode !== 'none',
    databaseMode: src?.dbMode === 'existing' ? 'connect' : (src?.dbMode === 'create' ? 'create' : ''),
    dbUser: src?.dbUser || '',
    dbPassword: '',
    dbName: src?.dbName || '',
    dbPort: src?.dbPort || 3306,
    charset: 'utf8mb4',
    batch: ''
  })
  if (!form.command && isProgram.value) form.command = defaultCommand()
  formRef.value?.clearValidate()
}

function payloadFromForm() {
  const domains = String(form.domains || '').split(/\r?\n/).map((s) => s.trim()).filter(Boolean)
  const isProgramSite = isProgram.value || (form.projectType === 'php' && form.phpMode === 'cli')
  return {
    name: domains[0] || '未命名站点',
    domains,
    root: form.root.trim() || `/www/wwwroot/${domains[0] || 'site'}`,
    port: Number(form.port) || 80,
    category: form.category,
    remark: form.remark,
    expireAt: form.expireAt ? dayjs(form.expireAt).valueOf() : null,
    runtime: form.projectType === 'php' && form.phpMode === 'static' ? 'static' : form.projectType,
    runtimeVersion: form.projectType === 'php' ? form.phpVersion : form.runtime,
    phpMode: form.projectType === 'php' ? form.phpMode : '',
    pkg: form.projectType === 'node' ? form.pkg : '',
    pythonMode: form.projectType === 'python' ? form.pythonMode : '',
    deployMode: (form.projectType === 'go' || form.projectType === 'java') ? form.deployMode : '',
    startFile: isProgramSite ? form.runFile : '',
    startCommand: isProgramSite ? form.command : '',
    projectPort: isProgramSite ? (Number(form.appPort) || 0) : 0,
    runUser: isProgramSite ? form.runUser : '',
    rewrite: form.rewrite || '',
    proxyTarget: isProxy.value ? form.target.trim() : '',
    dbMode: form.databaseMode === 'create' ? 'create' : (form.databaseMode === 'connect' ? 'existing' : 'none'),
    dbVersion: installedApps.db[0] || '',
    dbPort: Number(form.dbPort) || 3306,
    dbName: form.dbName.slice(0, 32),
    dbUser: form.dbUser.slice(0, 32),
    dbPassword: form.dbPassword,
    ftpUser: form.ftp && form.ftpUser ? form.ftpUser : '',
    ftpPassword: form.ftp ? form.ftpPassword : ''
  }
}

async function submit() {
  if (isBatch.value) {
    if (!form.batch.trim()) return message.warning('请填写批量建站内容')
    submitting.value = true
    try {
      const res = await batchCreateSites(form.batch, form.rewrite)
      if (res.created) message.success(`批量创建完成，成功 ${res.created} 个站点（不会同时创建 FTP / 数据库）`)
      if (res.failed) message.warning(`失败 ${res.failed} 个：${(res.errors || []).slice(0, 3).join('；')}`)
      if (res.created) { emit('saved'); close() }
    } catch (e) {
      message.error(e.message || '批量创建失败')
    } finally {
      submitting.value = false
    }
    return
  }
  try {
    await formRef.value?.validate()
  } catch { return }
  const domains = String(form.domains || '').split(/\r?\n/).map((s) => s.trim()).filter(Boolean)
  if (!domains.length) return message.error('请填写域名或 IP 地址')
  if (domains.length > 51) return message.error('一个站点最多 51 个域名')
  if (isProxy.value && !form.target.trim()) return message.error('请填写反向代理地址')
  const payload = payloadFromForm()
  if (isProgram.value && form.projectType !== 'php') {
    if (form.appPort && Number(form.appPort) === Number(form.port)) {
      return message.error('项目端口不能和本站网站端口相同')
    }
  }
  submitting.value = true
  try {
    const res = props.site ? await updateSite(props.site.id, payload) : await createSite(payload)
    message.success(res?.warning || (props.site ? '站点已更新' : '站点已创建'))
    emit('saved')
    close()
  } catch (e) {
    message.error(e.message || '操作失败')
  } finally {
    submitting.value = false
  }
}

function close() { emit('update:open', false) }

async function loadMeta() {
  try {
    const [g, rt, apps] = await Promise.all([fetchSiteGlobals(), fetchSiteRuntimes(), fetchApps()])
    Object.assign(currentGlobals, g.globals || {})
    if (Array.isArray(g.categories)) categories.value = g.categories
    if (Array.isArray(g.rewriteOptions)) rewriteOptions.value = g.rewriteOptions
    runtimes.value = rt.items || []
    const items = apps.items || []
    const pick = (re, parts) => items.filter((a) => (a.installed || a.status === 'installed') && re.test(a.key || ''))
      .map((a) => {
        const m = String(a.version || '').match(/\d+(?:\.\d+)+/)
        return m ? m[0].split('.').slice(0, parts).join('.') : String(a.version || '').slice(0, 12)
      }).filter(Boolean)
    installedApps.php = pick(/^php/i, 2)
    installedApps.node = pick(/^node/i, 2)
    installedApps.python = pick(/^python/i, 2)
    installedApps.go = pick(/^go$/i, 2)
    installedApps.java = pick(/(java|jdk)/i, 1)
    installedApps.db = pick(/(mysql|mariadb)/i, 2)
    if (!form.phpVersion && phpOptions.value.length) form.phpVersion = phpOptions.value[0].value
    if (!form.runtime && runtimeOptions.value.length) form.runtime = runtimeOptions.value[0].value
    if (!form.dbVersion && installedApps.db.length) form.dbVersion = installedApps.db[0]
  } catch { /* 探测失败仍允许建站 */ }
  try {
    const c = await fetchContainers()
    containers.value = c.items || []
  } catch { containers.value = [] }
}

watch(() => props.open, (v) => { if (v) { loadMeta(); resetForm() } })
onMounted(() => { loadMeta() })

const rules = {
  domains: [{ required: true, message: '请填写域名或 IP 地址', trigger: 'blur' }],
  target: [{ required: true, message: '请填写反向代理地址', trigger: 'blur' }]
}
</script>

<template>
  <a-modal
    :open="open"
    :width="660"
    :confirm-loading="submitting"
    ok-text="提交"
    cancel-text="取消"
    wrap-class-name="panel-modal panel-site-modal"
    :mask-closable="false"
    @ok="submit"
    @cancel="close"
  >
    <template #title>
      <div class="site-modal-head">
        <span class="site-modal-icon"><PlusOutlined /></span>
        <span class="site-modal-text">
          <span class="site-modal-title">{{ title }}</span>
          <span class="site-modal-sub">{{ isEdit ? '修改站点配置与部署参数' : '填写站点信息，提交后自动创建目录并部署' }}</span>
        </span>
      </div>
    </template>
    <div class="kl-form">
      <a-tabs v-if="!isEdit && form.projectType === 'php'" v-model:active-key="tab" size="small" class="panel-modal-tabs" :animated="false">
        <a-tab-pane key="create" tab="创建站点" />
        <a-tab-pane key="batch" tab="批量创建" />
      </a-tabs>

      <a-form v-if="isBatch" :colon="false" :label-col="{ style: { width: '0' } }">
        <a-form-item>
          <a-textarea v-model:value="form.batch" :rows="8" placeholder="domain.com&#10;www.domain.com|kunlun/wwwroot/www.domain.com|php-8.3|备注" />
        </a-form-item>
        <ul class="kl-help">
          <li>每行一个站点，格式：域名|根目录|PHP版本|备注</li>
          <li>根目录、PHP、备注可省略，例如 example.com</li>
          <li>PHP 填已安装版本的标识，例如 php@8.3</li>
          <li>绑定 www 时请另起一行 www.example.com</li>
          <li>批量创建不会同时创建 FTP / 数据库</li>
        </ul>
        <a-form-item label="伪静态" :label-col="{ style: { width: '90px' } }" style="margin-top:12px">
          <a-select v-model:value="form.rewrite" :options="rewriteOptions" style="width:100%" />
        </a-form-item>
      </a-form>

      <a-form v-else ref="formRef" :model="form" :rules="rules" :colon="false" :label-col="{ style: { width: '110px' } }" class="panel-form">
        <a-form-item label="域名" name="domains">
          <a-textarea v-model:value="form.domains" :rows="3" placeholder="每行一个域名或 IP，第一行是主域名" @input="onDomainsInput" />
          <div class="kl-help">每一行都会校验格式。第一行作为站点主域名，其余域名绑到同一个站点。</div>
        </a-form-item>
        <a-form-item label="备注">
          <a-input v-model:value="form.remark" placeholder="网站备注" />
        </a-form-item>
        <a-form-item label="分类">
          <div class="inline-field">
            <a-select v-model:value="form.category" :options="categories.map(c => ({ value: c, label: c }))" style="flex:1" />
            <a-input v-if="addingCategory" v-model:value="newCategory" placeholder="新分类" style="width:130px" @press-enter="addCategory" />
            <a-button @click="addingCategory ? addCategory() : addingCategory = true">{{ addingCategory ? '添加' : '新分类' }}</a-button>
          </div>
        </a-form-item>
        <a-form-item label="到期时间">
          <a-date-picker v-model:value="form.expireAt" value-format="YYYY-MM-DD" placeholder="不选则长期有效" style="width:100%" />
        </a-form-item>
        <a-form-item v-if="!isProxy" label="根目录" required>
          <a-input v-model:value="form.root" placeholder="wwwroot" @input="form.rootTouched = true" />
        </a-form-item>

        <!-- 反向代理 -->
        <template v-if="isProxy">
          <a-form-item label="容器">
            <a-select v-model:value="form.target" :options="containers" allow-clear placeholder="选择已发布端口的容器" />
            <div class="kl-help">选中后会填入容器发布到本机的地址。没有合适端口时，在下面直接填写。</div>
          </a-form-item>
          <a-form-item label="目标 URL" name="target" required>
            <a-input v-model:value="form.target" placeholder="http://127.0.0.1:8080" />
          </a-form-item>
        </template>

        <!-- 数据库 -->
        <template v-if="hasDB">
          <a-form-item label="数据库">
            <div class="inline-field">
              <a-select v-model:value="form.databaseMode" style="width:170px" :options="[
                { label: '不创建', value: '' }, { label: '创建数据库', value: 'create' }, { label: '连接已有数据库', value: 'connect' }
              ]" @change="onDatabaseModeChange" />
              <template v-if="form.databaseMode">
                <a-select v-model:value="form.dbVersion" :options="dbOptions" placeholder="数据库版本" style="width:130px" />
                <a-input-number v-model:value="form.dbPort" :min="1" :max="65535" style="width:100px" aria-label="数据库端口" />
              </template>
            </div>
            <div v-if="form.databaseMode && !dbOptions.length" class="kl-help">当前没有已安装的 MySQL 或 MariaDB，请先在软件商店安装。</div>
          </a-form-item>
          <template v-if="form.databaseMode">
            <a-form-item label="数据库设置">
              <div class="inline-field">
                <a-input v-model:value="form.dbUser" :disabled="form.databaseMode === 'create'" placeholder="数据库用户" style="width:170px" />
                <a-input-password v-model:value="form.dbPassword" :placeholder="form.databaseMode === 'connect' ? '已有账号的密码' : '数据库密码'" style="width:170px" />
                <a-button v-if="form.databaseMode === 'create'" @click="form.dbPassword = randomPassword(16)">重新生成</a-button>
              </div>
            </a-form-item>
            <a-form-item label="数据库名称">
              <a-input v-model:value="form.dbName" :maxlength="32" :placeholder="form.databaseMode === 'connect' ? '已有数据库名' : '默认用域名，点号换成下划线'" style="width:250px" />
              <div v-if="form.databaseMode === 'create'" class="kl-help">新建时数据库名和用户名相同，最长 32 位。</div>
            </a-form-item>
          </template>
        </template>

        <!-- PHP 运行方式 -->
        <template v-if="form.projectType === 'php'">
          <a-form-item label="运行方式">
            <a-select v-model:value="form.phpMode" style="width:170px" @change="onPhpModeChange">
              <a-select-option value="static">纯静态</a-select-option>
              <a-select-option value="fpm" :disabled="!phpOptions.length">PHP-FPM</a-select-option>
              <a-select-option value="cli" :disabled="!phpOptions.length">PHP CLI</a-select-option>
            </a-select>
            <div v-if="!phpOptions.length" class="kl-help">还没有安装 PHP，PHP-FPM 和 PHP CLI 不能选。可以先建纯静态网站。</div>
          </a-form-item>
          <a-form-item v-if="form.phpMode === 'fpm'" label="PHP 版本">
            <a-select v-model:value="form.phpVersion" :options="phpOptions" placeholder="请选择已安装的 PHP" style="width:230px" />
            <div class="kl-help">扩展随这个 PHP 版本安装，创建网站时不再单独选择。</div>
          </a-form-item>
          <a-form-item v-if="form.phpMode === 'fpm'" label="伪静态">
            <a-select v-model:value="form.rewrite" :options="rewriteOptions" style="width:230px" />
            <div class="kl-help">按网站程序选择。ThinkPHP、Laravel、WordPress、Discuz、Typecho 等已内置。</div>
          </a-form-item>
          <a-form-item v-if="form.phpMode === 'static'" label="">
            <span class="kl-help">纯静态站点不加载 PHP，也不会带上扩展。</span>
          </a-form-item>
          <a-form-item v-if="form.ftp" label="FTP 设置">
            <div class="inline-field">
              <a-input v-model:value="form.ftpUser" placeholder="FTP 用户名" style="width:170px" />
              <a-input-password v-model:value="form.ftpPassword" placeholder="FTP 密码" style="width:170px" />
            </div>
          </a-form-item>
          <a-form-item v-if="form.phpMode !== 'cli'" label="FTP">
            <a-checkbox v-model:checked="form.ftp">创建 FTP 账号</a-checkbox>
          </a-form-item>
        </template>

        <!-- Go / Java 部署方式 -->
        <template v-if="form.projectType === 'go' || form.projectType === 'java'">
          <a-form-item label="部署方式">
            <a-radio-group v-model:value="form.deployMode" @change="onDeployModeChange">
              <a-radio value="runtime">运行环境</a-radio>
              <a-radio value="binary">二进制</a-radio>
            </a-radio-group>
            <div v-if="isBinary" class="kl-help">直接运行网站目录里的可执行文件，不要求安装 Go 或 Java。Java 的 jar 请改用运行环境。</div>
            <div v-else-if="form.projectType === 'go'" class="kl-help">使用所选 Go 版本执行 go run .，编译并运行当前目录的源码。已经编译好的文件请选二进制。</div>
            <div v-else class="kl-help">使用所选 Java 版本执行 java -jar。</div>
          </a-form-item>
        </template>

        <!-- 运行环境 -->
        <a-form-item v-if="needRuntime" label="运行环境">
          <a-select v-model:value="form.runtime" :options="runtimeOptions" placeholder="请选择运行环境" style="width:230px" />
        </a-form-item>

        <!-- Python 启动方式 -->
        <a-form-item v-if="form.projectType === 'python'" label="启动方式">
          <a-radio-group v-model:value="form.pythonMode" @change="onStartModeChange">
            <a-radio value="command">命令</a-radio>
            <a-radio value="gunicorn">gunicorn</a-radio>
            <a-radio value="uwsgi">uwsgi</a-radio>
          </a-radio-group>
        </a-form-item>

        <!-- Node 包管理器 -->
        <a-form-item v-if="form.projectType === 'node'" label="包管理器">
          <a-select v-model:value="form.pkg" style="width:135px" @change="onStartModeChange">
            <a-select-option value="npm">npm</a-select-option>
            <a-select-option value="yarn">yarn</a-select-option>
            <a-select-option value="pnpm">pnpm</a-select-option>
          </a-select>
        </a-form-item>

        <template v-if="isProgram || (form.projectType === 'php' && form.phpMode === 'cli')">
          <a-form-item label="启动文件">
            <a-input v-model:value="form.runFile" />
          </a-form-item>
          <a-form-item label="启动命令">
            <a-input v-model:value="form.command" placeholder="请填写启动命令" />
          </a-form-item>
          <a-form-item label="网站端口">
            <a-input-number v-model:value="form.port" :min="1" :max="65535" style="width:135px" />
          </a-form-item>
          <a-form-item label="项目端口">
            <a-input-number v-model:value="form.appPort" :min="1" :max="65535" style="width:135px" />
          </a-form-item>
          <a-form-item label="运行用户">
            <a-input v-model:value="form.runUser" style="width:135px" />
          </a-form-item>
          <a-form-item label="">
            <ul class="kl-help">
              <li>网站端口是 Nginx 对外端口，多个站点可以共用。</li>
              <li>项目端口是程序自己监听的端口，每个站点必须不同，并且不能和本站网站端口相同。</li>
              <li v-if="runtimeInfo?.installed || isBinary">所需运行环境已就绪，提交后会自动部署并启动。</li>
              <li v-else>所选环境还没安装好时，站点会保存为停止状态，装好之前不能启动。</li>
            </ul>
          </a-form-item>
        </template>
        <a-form-item v-else-if="isProxy" label="网站端口">
          <a-input-number v-model:value="form.port" :min="1" :max="65535" style="width:135px" />
        </a-form-item>
      </a-form>
    </div>
  </a-modal>
</template>

<style scoped>
.site-modal-head { display: flex; align-items: center; gap: 12px; padding-right: 34px; }
.site-modal-icon {
  width: 38px; height: 38px; flex: 0 0 38px;
  display: flex; align-items: center; justify-content: center;
  border-radius: 12px; font-size: 17px; color: #fff;
  background: linear-gradient(135deg, var(--p-brand-from), var(--p-brand-to));
  box-shadow: 0 4px 12px color-mix(in srgb, var(--p-brand-to) 32%, transparent);
}
.site-modal-text { display: flex; flex-direction: column; gap: 2px; }
.site-modal-title { font-size: 16px; font-weight: 600; line-height: 1.3; color: var(--p-text); }
.site-modal-sub { font-size: 12px; font-weight: 400; line-height: 1.4; color: var(--p-text-muted); }

.kl-form { max-height: 66vh; overflow-y: auto; overflow-x: hidden; padding-right: 6px; }
.kl-form::-webkit-scrollbar { width: 6px; }
.kl-form::-webkit-scrollbar-thumb { background: var(--p-border-strong); border-radius: 3px; }
.kl-form::-webkit-scrollbar-track { background: transparent; }
.panel-modal-tabs { margin-bottom: 14px; }
.inline-field { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.kl-help { margin: 5px 0 0; font-size: 12px; color: var(--p-text-muted); line-height: 1.65; padding-left: 16px; }
.kl-help li { margin-bottom: 2px; }
:deep(.ant-form-item) { margin-bottom: 14px; }
:deep(.ant-form-item-label > label) { font-size: 14px; color: var(--p-text-secondary); }
:deep(.ant-form-item-control-input) { min-height: 34px; }
:deep(.ant-tabs-nav) { margin-bottom: 14px !important; }
:deep(.ant-tabs-tab) { padding: 8px 18px !important; border-radius: 9px 9px 0 0; }
:deep(.ant-radio-wrapper), :deep(.ant-checkbox-wrapper) { font-size: 14px; }
</style>
