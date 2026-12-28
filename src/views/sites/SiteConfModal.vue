<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  GlobalOutlined, FolderOutlined, FileTextOutlined, CodeOutlined, LockOutlined,
  SafetyCertificateOutlined, DashboardOutlined, SwapOutlined, SwapRightOutlined,
  StopOutlined, FileSearchOutlined, ProjectOutlined, ApartmentOutlined,
  CloudDownloadOutlined, DeploymentUnitOutlined, BarChartOutlined, HddOutlined,
  FileDoneOutlined, ApiOutlined, PlusOutlined, DeleteOutlined, EditOutlined,
  CheckCircleOutlined, ReloadOutlined, PlayCircleOutlined, PauseCircleOutlined,
  DownloadOutlined, InfoCircleOutlined, LinkOutlined, ForkOutlined,
  MenuOutlined, ThunderboltOutlined, FolderOpenOutlined
} from '@ant-design/icons-vue'
import DirPickerModal from './DirPickerModal.vue'
import {
  applyCommercialSSL, applyFreeSSL, deploySSLCert, deleteSSLCert, fetchSiteConfig,
  fetchSSLCerts,
  fetchSites, fetchSiteLogs, fetchSiteNginx, fetchSiteSettings, installSiteProjectDeps, renewSiteSSL,
  runSiteComposer, saveSiteCert, saveSiteConfig, saveSiteNginx, saveSitePHPVersion,
  siteProjectAction, sslCertDownloadUrl, sslSelfCheck, updateSite, verifySSLDNS
} from '../../api/sites'

const props = defineProps({
  open: { type: Boolean, default: false },
  site: { type: Object, default: null },
  initialTab: { type: String, default: '' }
})
const emit = defineEmits(['close', 'saved'])

const ICONS = {
  domain: GlobalOutlined, subdir: ForkOutlined, dir: FolderOutlined,
  limit: SafetyCertificateOutlined, traffic: DashboardOutlined,
  rewrite: FileTextOutlined, index: FileDoneOutlined, conf: CodeOutlined,
  ssl: LockOutlined, php: HddOutlined, composer: CloudDownloadOutlined,
  redirect: SwapOutlined, proxy: SwapRightOutlined, hotlink: StopOutlined,
  logs: FileSearchOutlined, project: ProjectOutlined, map: LinkOutlined,
  load: BarChartOutlined, service: DeploymentUnitOutlined,
  module: ApartmentOutlined, plog: MenuOutlined, iplist: ThunderboltOutlined
}

const PHP_TABS = [
  { key: 'domain', title: '域名管理' },
  { key: 'subdir', title: '子目录绑定' },
  { key: 'dir', title: '网站目录' },
  { key: 'limit', title: '访问限制' },
  { key: 'traffic', title: '流量限制' },
  { key: 'rewrite', title: '伪静态' },
  { key: 'index', title: '默认文档' },
  { key: 'conf', title: '配置文件' },
  { key: 'ssl', title: 'SSL' },
  { key: 'php', title: 'PHP版本' },
  { key: 'composer', title: 'Composer' },
  { key: 'redirect', title: '重定向' },
  { key: 'proxy', title: '反向代理' },
  { key: 'hotlink', title: '防盗链' },
  { key: 'logs', title: '响应日志' }
]
const PROJECT_TABS = [
  { key: 'project', title: '项目配置' },
  { key: 'domain', title: '域名管理' },
  { key: 'map', title: '映射' },
  { key: 'limit', title: '访问限制' },
  { key: 'traffic', title: '流量限制' },
  { key: 'hotlink', title: '防盗链' },
  { key: 'rewrite', title: '伪静态' },
  { key: 'conf', title: '配置文件' },
  { key: 'ssl', title: 'SSL' },
  { key: 'load', title: '负载状态' },
  { key: 'service', title: '服务状态' },
  { key: 'module', title: '模块' },
  { key: 'plog', title: '项目日志' },
  { key: 'logs', title: '网站日志' }
]
const PROXY_TABS = [
  { key: 'project', title: '项目配置' },
  { key: 'domain', title: '域名管理' },
  { key: 'conf', title: '配置文件' },
  { key: 'ssl', title: 'SSL' },
  { key: 'iplist', title: 'IP 黑白名单' },
  { key: 'logs', title: '网站日志' }
]
const TRAFFIC_PLANS = [
  { label: '论坛/博客', value: 1, perserver: 300, perip: 25, limitRate: 512 },
  { label: '图片站', value: 2, perserver: 200, perip: 10, limitRate: 1024 },
  { label: '下载站', value: 3, perserver: 50, perip: 3, limitRate: 2048 },
  { label: '商城', value: 4, perserver: 500, perip: 10, limitRate: 2048 },
  { label: '门户', value: 5, perserver: 400, perip: 15, limitRate: 1024 },
  { label: '企业', value: 6, perserver: 60, perip: 10, limitRate: 512 },
  { label: '视频', value: 7, perserver: 150, perip: 4, limitRate: 1024 }
]

function defaultCfg() {
  return {
    index: ['index.html', 'index.htm', 'index.php', 'default.html', 'default.htm'],
    rewrite: '', rewritePreset: '', directoryListing: false, antiHotlink: false,
    gzip: true, accessLog: true, errorLog: true, maxBodySize: '50m',
    runPath: '', openBasedir: true, phpSession: false, customFpm: '',
    auths: [], denies: [],
    traffic: { on: false, plan: 4, perServer: 500, perIp: 10, limitRate: 2048 },
    subdirs: [], redirects: [], proxies: [],
    hotlink: { enabled: false, suffix: 'jpg,jpeg,gif,png,js,css', domains: '', response: '404', emptyReferer: true },
    forceHttps: false, hsts: false, ipList: { mode: 'black', ips: [] }, mapped: true
  }
}

const activeTab = ref('domain')
const loading = ref(false)
const saving = ref(false)
const cur = ref(null)
const cfg = reactive(defaultCfg())
const meta = reactive({
  rewriteOptions: [], phpVersions: [], runtimes: [], project: {}, modules: [], projectLogs: []
})

const domainText = ref('')
const subdirForm = reactive({ domain: '', path: '/public', rewrite: 'none' })
const ruleModal = reactive({ open: false, kind: 'auth', index: -1 })
const ruleForm = reactive({ name: '', path: '/admin', user: '', pass: '', dir: '/', suffix: 'php|php5|inc' })
const redirectForm = reactive({ type: '301', mode: 'domain', from: '', to: '', holdUri: false })
const proxyForm = reactive({ name: '', dir: '/', target: '', host: '$http_host', cache: false })
const phpForm = reactive({ version: '8.2', customFpm: '', phpSession: false })
const composerForm = reactive({ version: '', args: 'install', cmd: '', repo: 'packagist', dir: '' })
const composerOutput = ref('')
const sslForm = reactive({ keyPem: '', certPem: '', forceHttps: false, hsts: false, tlsPort: 443 })
const sslSubTab = ref('current')
const sslMeta = reactive({ brands: [], certs: [] })
const applyForm = reactive({
  brand: 'letsencrypt', method: 'file', email: '', eabKid: '', eabKey: '',
  domains: [], extraDomain: ''
})
const sslPending = ref(null)
const sslError = ref('')
const sslNotice = ref('')
const selfCheck = reactive({ items: [], allOk: false, running: false })
const commercialForm = reactive({ type: 'OV', org: '', email: '', remark: '' })
const commercialResult = ref(null)
const holderDeploy = reactive({ open: false, certId: '', siteId: 0 })
const holderSites = ref([])
const nginxContent = ref('')
const indexText = ref('')
const ipMode = ref('black')
const ipText = ref('')
const logType = ref('access')
const logLines = ref([])
const busy = ref(false)

const tabs = computed(() => {
  const s = cur.value || {}
  if (s.runtime === 'proxy') return PROXY_TABS.map((t) => ({ ...t, icon: ICONS[t.key] }))
  if (s.runtime === 'php' && s.phpMode === 'cli') {
    return [{ key: 'project', title: '项目配置' }, ...PHP_TABS].map((t) => ({ ...t, icon: ICONS[t.key] }))
  }
  if (s.runtime === 'php' && s.phpMode !== 'static') {
    return PHP_TABS.map((t) => ({ ...t, icon: ICONS[t.key] }))
  }
  return PROJECT_TABS.map((t) => ({ ...t, icon: ICONS[t.key] }))
})
const title = computed(() => {
  const s = cur.value || props.site || {}
  const at = s.createdAt ? fmtTime(s.createdAt) : ''
  return `站点修改 [${s.name || ''}]  --  添加时间 [${at}]`
})
const nginxLines = computed(() => nginxContent.value.split('\n').length)
const rewriteText = computed(() => {
  const key = cfg.rewritePreset || cur.value?.rewrite || ''
  const item = meta.rewriteOptions.find((o) => o.value === key)
  return item ? item.label : (key || '不使用')
})
const rewriteContent = computed(() => {
  const key = cfg.rewritePreset || cur.value?.rewrite || ''
  const item = meta.rewriteOptions.find((o) => o.value === key)
  const body = item?.content || ''
  return body.replace(/<项目端口>/g, String(cur.value?.projectPort || 3000))
})

function fmtTime(ms) {
  const d = new Date(ms)
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}
function clone(v, def) {
  return JSON.parse(JSON.stringify(v ?? def))
}
function normalizeCfg() {
  return {
    ...cfg,
    index: (cfg.index || []).filter(Boolean),
    auths: cfg.auths || [],
    denies: cfg.denies || [],
    subdirs: cfg.subdirs || [],
    redirects: cfg.redirects || [],
    proxies: cfg.proxies || [],
    hotlink: { ...cfg.hotlink, emptyReferer: cfg.hotlink.emptyReferer !== false },
    traffic: { ...cfg.traffic },
    ipList: { ...cfg.ipList, ips: cfg.ipList?.ips || [] }
  }
}

async function load() {
  if (!props.site?.id) return
  loading.value = true
  try {
    const data = await fetchSiteSettings(props.site.id)
    cur.value = data.site || props.site
    Object.assign(cfg, defaultCfg(), clone(data.config, {}))
    cfg.auths = clone(data.config?.auths, [])
    cfg.denies = clone(data.config?.denies, [])
    cfg.subdirs = clone(data.config?.subdirs, [])
    cfg.redirects = clone(data.config?.redirects, [])
    cfg.proxies = clone(data.config?.proxies, [])
    cfg.traffic = { ...defaultCfg().traffic, ...clone(data.config?.traffic, {}) }
    if (!TRAFFIC_PLANS.some((p) => p.value === cfg.traffic.plan)) {
      cfg.traffic.plan = 4
      if (!cfg.traffic.perServer) cfg.traffic.perServer = 500
      if (!cfg.traffic.perIp) cfg.traffic.perIp = 10
      if (!cfg.traffic.limitRate) cfg.traffic.limitRate = 2048
    }
    cfg.hotlink = { ...defaultCfg().hotlink, ...clone(data.config?.hotlink, {}) }
    if (!cfg.hotlink.response) cfg.hotlink.response = '404'
    if (!cfg.hotlink.suffix) cfg.hotlink.suffix = 'jpg,jpeg,gif,png,js,css'
    cfg.ipList = { ...defaultCfg().ipList, ...clone(data.config?.ipList, {}) }
    if (!cfg.ipList.mode) cfg.ipList.mode = 'black'
    meta.rewriteOptions = data.rewriteOptions || []
    meta.phpVersions = data.phpVersions || []
    meta.runtimes = data.runtimes || []
    meta.project = data.project || {}
    meta.modules = data.modules || []
    meta.projectLogs = data.projectLogs || []
    phpForm.version = cur.value.runtimeVersion || meta.phpVersions[0]?.value || '8.2'
    phpForm.customFpm = cfg.customFpm || ''
    phpForm.phpSession = !!cfg.phpSession
    composerForm.version = cur.value.runtimeVersion || ''
    composerForm.dir = cur.value.root || ''
    indexText.value = (cfg.index || []).join('\n')
    sslForm.forceHttps = !!cfg.forceHttps
    sslForm.hsts = !!cfg.hsts
    sslForm.certPem = cur.value.certPem || ''
    sslForm.keyPem = cur.value.keyPem || ''
    sslMeta.brands = data.sslBrands || []
    sslMeta.certs = data.certs || []
    applyForm.domains = [...(cur.value.domains || [])]
    applyForm.extraDomain = ''
    sslPending.value = null
    sslError.value = ''
    sslNotice.value = ''
    selfCheck.items = []
    commercialResult.value = null
    ipMode.value = cfg.ipList.mode || 'black'
    ipText.value = (cfg.ipList.ips || []).join('\n')
    const list = tabs.value
    activeTab.value = list.some((t) => t.key === props.initialTab) ? props.initialTab : list[0]?.key || 'domain'
    if (activeTab.value === 'conf') loadNginx()
    if (activeTab.value === 'logs') loadLogs()
  } catch (e) {
    message.error(e.message || '读取站点设置失败')
  } finally {
    loading.value = false
  }
}
watch(() => props.open, (v) => { if (v) load() }, { immediate: true })

async function persistConfig(tip = '设置已保存') {
  saving.value = true
  try {
    await saveSiteConfig(props.site.id, normalizeCfg())
    message.success(tip)
    emit('saved')
  } catch (e) {
    message.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}
async function patchSite(patch, tip = '设置已保存') {
  saving.value = true
  try {
    const res = await updateSite(props.site.id, { ...cur.value, ...patch })
    cur.value = res || { ...cur.value, ...patch }
    message.success(tip)
    emit('saved')
  } catch (e) {
    message.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}

// 域名管理
function parseDomain(line) {
  let d = line.trim().toLowerCase()
  d = d.replace(/^https?:\/\//, '').split('/')[0].split(':')[0]
  return d
}
async function addDomains() {
  const lines = domainText.value.split(/\r?\n/).map(parseDomain).filter(Boolean)
  if (!lines.length) return message.warning('请填写域名，每行一个，默认端口 80')
  const merged = [...new Set([...(cur.value.domains || []), ...lines])]
  await patchSite({ domains: merged }, '域名已添加')
  domainText.value = ''
}
function removeDomain(domain) {
  if ((cur.value.domains || []).length <= 1) return message.error('最后一个域名不能删除')
  Modal.confirm({
    title: `删除域名 ${domain}？`,
    content: '删除后该域名将无法访问当前站点。',
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: () => patchSite({ domains: cur.value.domains.filter((d) => d !== domain) }, '域名已删除')
  })
}

// 子目录绑定
async function addSubdir() {
  if (!subdirForm.domain.trim()) return message.error('请填写域名')
  cfg.subdirs = [...(cfg.subdirs || []), {
    id: Date.now(), domain: parseDomain(subdirForm.domain),
    port: 80, path: subdirForm.path || '/', rewrite: subdirForm.rewrite
  }]
  subdirForm.domain = ''
  await persistConfig('子目录绑定已添加')
}
function removeSubdir(i) {
  cfg.subdirs.splice(i, 1)
  persistConfig('子目录绑定已删除')
}

// 网站目录
const dirPicker = reactive({ open: false, target: 'root', title: '', initialPath: '', siteId: '' })
function openDirPicker(target) {
  dirPicker.target = target
  dirPicker.title = target === 'root' ? '选择网站根目录' : '选择运行目录'
  dirPicker.siteId = target === 'runPath' ? (cur.value?.id || '') : ''
  dirPicker.initialPath = target === 'root'
    ? '/www/wwwroot'
    : (cur.value?.root || '/')
  dirPicker.open = true
}
function onDirPicked(path) {
  if (dirPicker.target === 'root') {
    cur.value.root = path
  } else {
    const base = (cur.value?.root || '').replace(/\/+$/, '')
    const rel = path.startsWith(base) ? path.slice(base.length).replace(/^\/+/, '') : path.replace(/^\/+/, '')
    cfg.runPath = rel ? '/' + rel : '/'
  }
}
async function saveRoot() {
  if (!cur.value.root || cur.value.root.includes('..')) return message.error('网站目录必须为安全的绝对路径')
  await patchSite({ root: cur.value.root.trim() }, '网站目录已保存')
}
async function saveRunPath() {
  await persistConfig('运行目录已保存')
}

// 访问限制弹窗
function openRule(kind, index = -1) {
  ruleModal.kind = kind
  ruleModal.index = index
  if (kind === 'auth') {
    const r = index >= 0 ? cfg.auths[index] : null
    Object.assign(ruleForm, { name: r?.name || '', path: r?.path || '/admin', user: r?.user || '', pass: '' })
  } else {
    const r = index >= 0 ? cfg.denies[index] : null
    Object.assign(ruleForm, { name: r?.name || '', dir: r?.dir || '/', suffix: r?.suffix || 'php|php5|inc' })
  }
  ruleModal.open = true
}
async function submitRule() {
  if (!ruleForm.name.trim()) return message.error('请填写名称')
  if (ruleModal.kind === 'auth') {
    if (!ruleForm.user.trim() || !ruleForm.pass.trim()) return message.error('请填写账号和密码')
    const list = [...(cfg.auths || [])]
    const item = { id: ruleModal.index >= 0 ? list[ruleModal.index].id : Date.now(), name: ruleForm.name.trim(), path: ruleForm.path.trim() || '/', user: ruleForm.user.trim(), pass: ruleForm.pass.trim() }
    if (ruleModal.index >= 0) list[ruleModal.index] = item
    else list.push(item)
    cfg.auths = list
  } else {
    const list = [...(cfg.denies || [])]
    const item = { id: ruleModal.index >= 0 ? list[ruleModal.index].id : Date.now(), name: ruleForm.name.trim(), dir: ruleForm.dir.trim() || '/', suffix: ruleForm.suffix.trim() || 'php|php5|inc' }
    if (ruleModal.index >= 0) list[ruleModal.index] = item
    else list.push(item)
    cfg.denies = list
  }
  ruleModal.open = false
  await persistConfig(ruleModal.kind === 'auth' ? '访问限制已添加' : '禁止访问规则已添加')
}
function removeRule(kind, i) {
  cfg[kind === 'auth' ? 'auths' : 'denies'].splice(i, 1)
  persistConfig('规则已删除')
}

// 流量限制
function onTrafficPlan(v) {
  const p = TRAFFIC_PLANS.find((x) => x.value === v)
  if (!p) return
  cfg.traffic.plan = p.value
  cfg.traffic.perServer = p.perserver
  cfg.traffic.perIp = p.perip
  cfg.traffic.limitRate = p.limitRate
}

// 伪静态 / 默认文档 / 配置文件
async function saveRewrite() {
  cfg.rewrite = ''
  await persistConfig('伪静态已保存')
}
async function saveIndex() {
  cfg.index = indexText.value.split(/\r?\n/).map((s) => s.trim()).filter(Boolean)
  await persistConfig('默认文档已保存')
}
async function loadNginx() {
  try {
    const res = await fetchSiteNginx(props.site.id)
    nginxContent.value = res.content || ''
  } catch (e) {
    message.error(e.message || '读取配置文件失败')
  }
}
async function saveNginx() {
  saving.value = true
  try {
    await saveSiteNginx(props.site.id, nginxContent.value)
    message.success('配置文件已保存')
    emit('saved')
  } catch (e) {
    message.error(e.message || '保存配置失败')
  } finally {
    saving.value = false
  }
}
function onNginxKeydown(e) {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
    e.preventDefault()
    saveNginx()
  }
}

// SSL：当前证书 / 免费申请 / 商用证书 / 证书夹
async function refreshCerts() {
  try {
    sslMeta.certs = (await fetchSSLCerts()).items || []
  } catch (e) {
    message.error(e.message || '读取证书夹失败')
  }
}
async function saveSSL(enable) {
  if (enable && (!sslForm.certPem.trim() || !sslForm.keyPem.trim())) {
    return message.warning('请粘贴证书和私钥')
  }
  saving.value = true
  try {
    await saveSiteCert(props.site.id, {
      certPem: sslForm.certPem.trim(),
      keyPem: sslForm.keyPem.trim(),
      ssl: enable
    })
    cfg.forceHttps = sslForm.forceHttps
    cfg.hsts = sslForm.hsts
    await saveSiteConfig(props.site.id, normalizeCfg())
    message.success(enable ? '证书已部署' : '已关闭 SSL')
    emit('saved')
    await load()
  } catch (e) {
    message.error(e.message || '保存 SSL 失败')
  } finally {
    saving.value = false
  }
}
function applyDomains() {
  const extra = (applyForm.extraDomain || '').split(/[\s,，\n]+/).map((s) => s.trim().toLowerCase()).filter(Boolean)
  return [...new Set([...(applyForm.domains || []), ...extra])]
}
async function doSelfCheck() {
  const list = applyDomains()
  if (!list.length) return message.warning('请先选择或填写域名')
  selfCheck.running = true
  selfCheck.items = []
  try {
    const res = await sslSelfCheck(list[0])
    selfCheck.items = res.items || []
    selfCheck.allOk = !!res.allOk
  } catch (e) {
    message.error(e.message || '自检失败')
  } finally {
    selfCheck.running = false
  }
}
function onApplySuccess(res) {
  sslPending.value = null
  sslError.value = ''
  if (res.pending) {
    sslNotice.value = res.message || '请按记录添加 TXT 解析后点击完成验证'
    message.info(sslNotice.value)
    return
  }
  sslNotice.value = `已申请 ${res.brand || '免费证书'} 并部署到 ${res.domain || ''}`
  message.success(sslNotice.value)
  sslSubTab.value = 'current'
  refreshCerts()
  emit('saved')
  load()
}
async function onApplySSL() {
  const domains = applyDomains()
  if (!domains.length) return message.warning('请选择或填写要申请证书的域名')
  if (applyForm.brand === 'zerossl' && (!applyForm.eabKid.trim() || !applyForm.eabKey.trim())) {
    return message.error('ZeroSSL 需要填写 EAB KID 和 HMAC Key')
  }
  busy.value = true
  sslError.value = ''
  sslNotice.value = ''
  try {
    const res = await applyFreeSSL(props.site.id, {
      domains, brand: applyForm.brand, method: applyForm.method,
      email: applyForm.email.trim(), eabKid: applyForm.eabKid.trim(), eabKey: applyForm.eabKey.trim()
    })
    onApplySuccess(res)
  } catch (e) {
    sslError.value = e.message || '申请证书失败'
    message.error(sslError.value)
  } finally {
    busy.value = false
  }
}
async function onDNSVerify() {
  busy.value = true
  sslError.value = ''
  try {
    const res = await verifySSLDNS(props.site.id)
    onApplySuccess(res)
  } catch (e) {
    sslError.value = e.message || '验证失败'
    message.error(sslError.value)
  } finally {
    busy.value = false
  }
}
async function onRenewSSL() {
  busy.value = true
  sslError.value = ''
  sslNotice.value = ''
  try {
    const res = await renewSiteSSL(props.site.id)
    onApplySuccess(res)
  } catch (e) {
    sslError.value = e.message || '续订失败'
    message.error(sslError.value)
  } finally {
    busy.value = false
  }
}
async function onCommercialApply() {
  if (!commercialForm.org.trim()) return message.error('请填写申请单位名称')
  busy.value = true
  try {
    const res = await applyCommercialSSL({
      siteId: props.site.id, domains: applyDomains(), type: commercialForm.type,
      org: commercialForm.org.trim(), email: commercialForm.email.trim(), remark: commercialForm.remark.trim()
    })
    commercialResult.value = res
    message.success('商用证书申请已提交，已生成 CSR')
    refreshCerts()
  } catch (e) {
    message.error(e.message || '提交申请失败')
  } finally {
    busy.value = false
  }
}
async function openHolderDeploy(cert) {
  holderDeploy.certId = cert.id
  holderDeploy.siteId = props.site.id
  holderDeploy.open = true
  try {
    const res = await fetchSites()
    holderSites.value = res.items || []
  } catch (e) {
    holderSites.value = []
  }
}
async function onHolderDeploy() {
  busy.value = true
  try {
    const res = await deploySSLCert(holderDeploy.certId, holderDeploy.siteId)
    holderDeploy.open = false
    message.success(`已部署到 ${res.domain || '站点'}`)
    refreshCerts()
    emit('saved')
    load()
  } catch (e) {
    message.error(e.message || '部署失败')
  } finally {
    busy.value = false
  }
}
function onDeleteCert(cert) {
  Modal.confirm({
    title: `删除证书 ${cert.domain}？`,
    content: '将从证书夹移除该记录与本地文件，不影响已部署的站点。',
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => {
      await deleteSSLCert(cert.id)
      message.success('证书已移除')
      refreshCerts()
    }
  })
}

// PHP 版本
async function switchPHP() {
  saving.value = true
  try {
    const res = await saveSitePHPVersion(props.site.id, {
      version: phpForm.version,
      customFpm: phpForm.customFpm,
      phpSession: phpForm.phpSession
    })
    cfg.customFpm = res.config?.customFpm || ''
    cfg.phpSession = !!res.config?.phpSession
    message.success('PHP 版本已切换')
    emit('saved')
    await load()
  } catch (e) {
    message.error(e.message || '切换失败')
  } finally {
    saving.value = false
  }
}

// Composer
async function runComposer() {
  busy.value = true
  try {
    const res = await runSiteComposer(props.site.id, { ...composerForm })
    composerOutput.value = res.output || '执行完成'
    message.success('Composer 已执行')
  } catch (e) {
    composerOutput.value = e.message || '执行失败'
    message.error(e.message || 'Composer 执行失败')
  } finally {
    busy.value = false
  }
}

// 重定向 / 反向代理
async function addRedirect() {
  if (!redirectForm.from.trim() || !redirectForm.to.trim()) {
    return message.error('请填写重定向来源和目标 URL')
  }
  cfg.redirects = [...(cfg.redirects || []), {
    id: Date.now(), type: redirectForm.type, mode: redirectForm.mode,
    from: redirectForm.from.trim(), to: redirectForm.to.trim(),
    holdUri: redirectForm.holdUri, enabled: true
  }]
  Object.assign(redirectForm, { from: '', to: '', holdUri: false })
  await persistConfig('重定向已添加')
}
function removeRedirect(i) {
  cfg.redirects.splice(i, 1)
  persistConfig('重定向已删除')
}
async function addProxy() {
  if (!proxyForm.name.trim() || !proxyForm.target.trim()) {
    return message.error('请填写名称和目标 URL')
  }
  cfg.proxies = [...(cfg.proxies || []), {
    id: Date.now(), name: proxyForm.name.trim(), dir: proxyForm.dir || '/',
    target: proxyForm.target.trim(), host: proxyForm.host || '$http_host',
    cache: proxyForm.cache, enabled: true
  }]
  Object.assign(proxyForm, { name: '', dir: '/', target: '', host: '$http_host', cache: false })
  await persistConfig('反向代理已添加')
}
function removeProxy(i) {
  cfg.proxies.splice(i, 1)
  persistConfig('反向代理已删除')
}

// 项目配置 / 映射 / 服务状态 / 模块
async function saveProject() {
  await patchSite({
    deployMode: cur.value.deployMode,
    runtimeVersion: cur.value.runtimeVersion,
    startMode: cur.value.startMode,
    startFile: cur.value.startFile,
    startCommand: cur.value.startCommand,
    projectPort: Number(cur.value.projectPort) || 0,
    runUser: cur.value.runUser || 'www-data',
    pkg: cur.value.pkg || ''
  }, '项目配置已保存')
}
async function onProjectAction(action) {
  busy.value = true
  try {
    const res = await siteProjectAction(props.site.id, action)
    if (res.project) meta.project = res.project
    message.success(action === 'start' ? '已启动' : action === 'stop' ? '已停止' : '已重启')
    emit('saved')
    await load()
  } catch (e) {
    message.error(e.message || '操作失败')
  } finally {
    busy.value = false
  }
}
async function onInstallDeps() {
  busy.value = true
  try {
    const res = await installSiteProjectDeps(props.site.id)
    if (res.modules) meta.modules = res.modules
    message.success('依赖安装完成')
  } catch (e) {
    message.error(e.message || '安装依赖失败')
  } finally {
    busy.value = false
  }
}

// IP 黑白名单 / 日志
async function saveIPList() {
  cfg.ipList = { mode: ipMode.value, ips: ipText.value.split(/\r?\n/).map((s) => s.trim()).filter(Boolean) }
  await persistConfig('IP 名单已保存')
}
async function loadLogs() {
  try {
    const res = await fetchSiteLogs(props.site.id, logType.value)
    logLines.value = res.lines || []
  } catch (e) {
    message.error(e.message || '读取日志失败')
  }
}
watch(logType, () => { if (activeTab.value === 'logs') loadLogs() })
function selectTab(key) {
  activeTab.value = key
  if (key === 'conf') loadNginx()
  if (key === 'logs') loadLogs()
  if (key === 'plog') load()
}
</script>

<template>
  <a-modal
    :open="open"
    :width="860"
    :footer="null"
    :mask-closable="false"
    wrap-class-name="panel-modal panel-conf-modal"
    @cancel="emit('close')"
  >
    <template #title>{{ title }}</template>
    <div v-if="loading" class="conf-loading">加载站点设置中...</div>
    <div v-else class="conf-shell">
      <div class="conf-menu">
        <div
          v-for="t in tabs"
          :key="t.key"
          class="conf-menu-item"
          :class="{ active: activeTab === t.key }"
          @click="selectTab(t.key)"
        >
          <component :is="t.icon" />
          <span>{{ t.title }}</span>
        </div>
      </div>

      <div class="conf-body">
        <!-- 域名管理 -->
        <div v-if="activeTab === 'domain'" class="conf-pane">
          <div class="panel-inline">
            <a-textarea
              v-model:value="domainText"
              class="panel-area"
              placeholder="每行一个域名，默认端口 80&#10;通配符格式：*.domain.com&#10;其它端口：www.domain.com:88"
            />
            <a-button type="primary" @click="addDomains">添加</a-button>
          </div>
          <table class="mini-table">
            <thead><tr><th>域名</th><th style="width:80px">端口</th><th style="width:100px">操作</th></tr></thead>
            <tbody>
              <tr v-for="d in cur?.domains || []" :key="d">
                <td class="accent">{{ d }}</td>
                <td>{{ cur?.port || 80 }}</td>
                <td><button class="inline-btn danger" @click="removeDomain(d)">删除</button></td>
              </tr>
            </tbody>
          </table>
          <ul class="panel-help">
            <li>域名格式：www.example.com，其它端口写成 www.example.com:88</li>
            <li>通配符域名：*.example.com，需配合泛解析</li>
          </ul>
        </div>

        <!-- 子目录绑定 -->
        <div v-else-if="activeTab === 'subdir'" class="conf-pane">
          <div class="hint">将独立域名绑定到站点某个子目录，适合多应用共用一个站点</div>
          <div class="panel-inline">
            <a-input v-model:value="subdirForm.domain" placeholder="域名，如 m.example.com" style="width:220px" />
            <a-input v-model:value="subdirForm.path" placeholder="子目录，如 /public" style="width:150px" />
            <a-select v-model:value="subdirForm.rewrite" :options="[{value:'none',label:'不使用'},...meta.rewriteOptions]" style="width:160px" />
            <a-button type="primary" @click="addSubdir">添加</a-button>
          </div>
          <table class="mini-table">
            <thead><tr><th>域名</th><th style="width:70px">端口</th><th>子目录</th><th>伪静态</th><th style="width:80px">操作</th></tr></thead>
            <tbody>
              <tr v-if="!cfg.subdirs?.length"><td colspan="5" class="empty-cell">暂无子目录绑定</td></tr>
              <tr v-for="(s, i) in cfg.subdirs" :key="s.id || i">
                <td class="accent">{{ s.domain }}</td>
                <td>{{ s.port || 80 }}</td>
                <td>{{ s.path }}</td>
                <td>{{ meta.rewriteOptions.find((o) => o.value === s.rewrite)?.label || '不使用' }}</td>
                <td><button class="inline-btn danger" @click="removeSubdir(i)">删除</button></td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- 网站目录 -->
        <div v-else-if="activeTab === 'dir'" class="conf-pane">
          <div class="form-row">
            <label>网站目录</label>
            <div class="panel-inline">
              <a-input v-model:value="cur.root" style="width:280px" />
              <a-button @click="openDirPicker('root')" title="选择网站根目录"><template #icon><FolderOpenOutlined /></template></a-button>
              <a-button type="primary" :loading="saving" @click="saveRoot">保存</a-button>
            </div>
          </div>
          <div class="form-row">
            <label>运行目录</label>
            <div class="panel-inline">
              <a-input v-model:value="cfg.runPath" placeholder="例如 /public" style="width:280px" />
              <a-button @click="openDirPicker('runPath')">浏览</a-button>
              <a-button type="primary" :loading="saving" @click="saveRunPath">保存</a-button>
            </div>
            <div class="hint">例如 /public，默认 / 表示网站根目录。</div>
          </div>
          <div class="form-row inline">
            <a-switch v-model:checked="cfg.openBasedir" @change="persistConfig(cfg.openBasedir ? '防跨站攻击已开启' : '防跨站攻击已关闭')" />
            <span>防跨站攻击 (open_basedir)</span>
          </div>
          <div class="form-row inline">
            <a-switch v-model:checked="cfg.accessLog" @change="persistConfig(cfg.accessLog ? '访问日志已开启' : '访问日志已关闭')" />
            <span>写访问日志</span>
          </div>
        </div>

        <!-- 访问限制 -->
        <div v-else-if="activeTab === 'limit'" class="conf-pane">
          <div class="section-head">
            <span>密码访问</span>
            <a-button size="small" @click="openRule('auth')"><template #icon><PlusOutlined /></template>添加密码访问</a-button>
          </div>
          <div class="hint">设置后访问对应路径需要输入账号密码；例如限制路径 /test/ ，则访问 http://example.com/test/ 会弹出认证框</div>
          <table class="mini-table">
            <thead><tr><th>名称</th><th>路径</th><th>账号</th><th style="width:120px">操作</th></tr></thead>
            <tbody>
              <tr v-if="!cfg.auths?.length"><td colspan="4" class="empty-cell">暂无密码访问规则</td></tr>
              <tr v-for="(a, i) in cfg.auths" :key="a.id || i">
                <td>{{ a.name }}</td><td>{{ a.path }}</td><td>{{ a.user }}</td>
                <td>
                  <button class="inline-btn" @click="openRule('auth', i)">编辑</button>
                  <button class="inline-btn danger" @click="removeRule('auth', i)">删除</button>
                </td>
              </tr>
            </tbody>
          </table>
          <div class="section-head" style="margin-top:20px">
            <span>禁止访问</span>
            <a-button size="small" @click="openRule('deny')"><template #icon><PlusOutlined /></template>添加禁止访问</a-button>
          </div>
          <div class="hint">后缀：不允许访问的后缀，多个用 | 分隔；路径：规则作用目录，例如 /a/；若要拒绝 http://test.com/a/index.php，路径填 /a/</div>
          <table class="mini-table">
            <thead><tr><th>名称</th><th>路径</th><th>后缀</th><th style="width:120px">操作</th></tr></thead>
            <tbody>
              <tr v-if="!cfg.denies?.length"><td colspan="4" class="empty-cell">暂无禁止访问规则</td></tr>
              <tr v-for="(d, i) in cfg.denies" :key="d.id || i">
                <td>{{ d.name }}</td><td>{{ d.dir }}</td><td>{{ d.suffix }}</td>
                <td>
                  <button class="inline-btn" @click="openRule('deny', i)">编辑</button>
                  <button class="inline-btn danger" @click="removeRule('deny', i)">删除</button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- 流量限制 -->
        <div v-else-if="activeTab === 'traffic'" class="conf-pane form-pane">
          <div class="form-row inline">
            <a-switch v-model:checked="cfg.traffic.on" />
            <span>开启流量控制</span>
          </div>
          <div class="form-row">
            <label>限制方案</label>
            <a-select :value="cfg.traffic.plan" :options="TRAFFIC_PLANS" style="width:220px" @change="onTrafficPlan" />
          </div>
          <div class="form-row">
            <label>并发限制</label>
            <a-input-number v-model:value="cfg.traffic.perServer" :min="0" style="width:180px" />
            <span class="hint">* 限制站点最大并发数</span>
          </div>
          <div class="form-row">
            <label>单 IP 并发</label>
            <a-input-number v-model:value="cfg.traffic.perIp" :min="0" style="width:180px" />
            <span class="hint">* 限制单个 IP 最大并发数</span>
          </div>
          <div class="form-row">
            <label>流量限制</label>
            <a-input-number v-model:value="cfg.traffic.limitRate" :min="0" style="width:180px" />
            <span class="hint">* 限制每个请求的流量（KB）</span>
          </div>
          <a-button type="primary" :loading="saving" class="self-start" @click="persistConfig(cfg.traffic.on ? '流量限制已开启' : '流量限制已关闭')">保存</a-button>
        </div>

        <!-- 伪静态 -->
        <div v-else-if="activeTab === 'rewrite'" class="conf-pane form-pane">
          <a-select
            :value="cfg.rewritePreset || cur?.rewrite || 'none'"
            :options="meta.rewriteOptions"
            class="rewrite-select"
            @change="(v) => cfg.rewritePreset = v"
          />
          <a-textarea :value="rewriteContent" :rows="14" readonly class="mono-area rewrite-area" />
          <a-button type="primary" :loading="saving" class="self-start" @click="saveRewrite">保存</a-button>
          <ul class="panel-help">
            <li>请选择网站程序对应的伪静态，保存后写入所选方案。</li>
            <li>ThinkPHP、CRMEB、PbootCMS 使用 s 参数；Typecho 和 MVC 把路径接在入口文件后面。</li>
            <li>需要手写规则时，到「配置文件」里修改整站配置。</li>
          </ul>
        </div>

        <!-- 默认文档 -->
        <div v-else-if="activeTab === 'index'" class="conf-pane form-pane">
          <div class="hint">默认首页，每行一个，优先级从上到下</div>
          <a-textarea v-model:value="indexText" :rows="8" class="mono-area" />
          <a-button type="primary" :loading="saving" class="self-start" @click="saveIndex">保存</a-button>
        </div>

        <!-- 配置文件 -->
        <div v-else-if="activeTab === 'conf'" class="conf-pane">
          <div class="hint">提示：Ctrl+F 搜索，Ctrl+S 保存，Ctrl+H 查找替换</div>
          <div class="code-box">
            <div class="code-lines">{{ Array.from({ length: nginxLines }, (_, i) => i + 1).join('\n') }}</div>
            <textarea v-model="nginxContent" class="code-input" spellcheck="false" @keydown="onNginxKeydown" />
          </div>
          <div class="panel-toolbar">
            <span class="hint">当前 {{ nginxLines }} 行</span>
            <a-button type="primary" :loading="saving" @click="saveNginx">保存</a-button>
          </div>
          <ul class="panel-help">
            <li>这是站点的主配置文件</li>
            <li>不了解配置规则时请不要随意修改</li>
          </ul>
        </div>

        <!-- SSL（对齐昆仑：当前证书 / 商用证书 / 免费证书 / 证书夹） -->
        <div v-else-if="activeTab === 'ssl'" class="conf-pane ssl-pane">
          <div v-if="!cur?.ssl" class="warn-box">
            <InfoCircleOutlined />
            <span>提示：该网站缺少 SSL 证书，访问可能存在风险。</span>
            <a-button size="small" type="primary" @click="sslSubTab = 'free'">申请 SSL</a-button>
          </div>
          <div class="panel-nav-line">
            <span :class="{ on: sslSubTab === 'current' }" @click="sslSubTab = 'current'">当前证书 - [{{ cur?.ssl ? '已部署' : '未部署' }}]</span>
            <span :class="{ on: sslSubTab === 'commercial' }" @click="sslSubTab = 'commercial'">商用证书</span>
            <span :class="{ on: sslSubTab === 'free' }" @click="sslSubTab = 'free'">免费证书</span>
            <span :class="{ on: sslSubTab === 'holder' }" @click="sslSubTab = 'holder'; refreshCerts()">证书夹</span>
          </div>

          <!-- 当前证书 -->
          <template v-if="sslSubTab === 'current'">
            <div v-if="cur?.ssl" class="cert-meta-grid">
              <div class="cert-meta-row"><span class="k">证书品牌</span><span>{{ cur.sslIssuer || 'Let\'s Encrypt' }}</span></div>
              <div class="cert-meta-row"><span class="k">证书包含域名</span><span>{{ (cur.sslCertDomains?.length ? cur.sslCertDomains : (cur.domains || [])).join(', ') }}</span></div>
              <div class="cert-meta-row"><span class="k">加密方式</span><span>{{ cur.sslAlgo || 'ECDSA P-256' }}</span></div>
              <div class="cert-meta-row"><span class="k">到期时间</span><span>{{ cur.sslExpireAt ? fmtTime(cur.sslExpireAt).slice(0, 10) : '—' }}</span></div>
              <div class="cert-meta-row"><span class="k">强制 HTTPS</span><a-switch v-model:checked="sslForm.forceHttps" size="small" /></div>
              <div class="cert-meta-row">
                <span class="k">
                  HSTS
                  <a-tooltip trigger="hover" placement="topLeft">
                    <template #title>HSTS 会让浏览器记住：这个网站之后只能用 HTTPS 打开。用户即使输入 http，浏览器也会改成 https。面板写入的有效期是一年。它不能代替「强制 HTTPS」。开启之后如果证书失效，浏览器会直接拒绝打开，不能临时改回 http。</template>
                    <InfoCircleOutlined class="help-icon" />
                  </a-tooltip>
                </span>
                <a-switch v-model:checked="sslForm.hsts" size="small" />
              </div>
            </div>
            <div class="form-row"><label>私钥（KEY）</label><a-textarea v-model:value="sslForm.keyPem" :rows="4" placeholder="粘贴 PEM 私钥内容" class="mono-area" /></div>
            <div class="form-row"><label>证书（CRT/PEM）</label><a-textarea v-model:value="sslForm.certPem" :rows="4" placeholder="粘贴 PEM 证书内容" class="mono-area" /></div>
            <div class="form-row"><label>HTTPS 端口</label><a-input-number v-model:value="sslForm.tlsPort" :min="1" :max="65535" style="width:140px" /></div>
            <div class="panel-toolbar">
              <div class="panel-inline">
                <a-button type="primary" :loading="saving" @click="saveSSL(true)">保存并启用 SSL</a-button>
                <a-button v-if="cur?.ssl" :loading="busy" @click="onRenewSSL">续订 SSL</a-button>
                <a-button v-if="cur?.ssl" danger @click="saveSSL(false)">禁用 SSL</a-button>
              </div>
            </div>
            <ul class="help-list">
              <li>粘贴密钥和证书后保存。面板会先校验证书和私钥，域名不一致时需要确认。</li>
              <li>如果浏览器提示证书链不完整，请检查 PEM 证书是否正确拼接。</li>
              <li>PEM 格式证书 = 域名证书 crt + 根证书 (root_bundle).crt。</li>
              <li>当未指定 SSL 默认站点时，没有 SSL 的站点将使用 HTTPS 访问已启用 SSL 的站点。</li>
            </ul>
          </template>

          <!-- 商用证书 -->
          <template v-else-if="sslSubTab === 'commercial'">
            <div class="cert-meta-grid">
              <div class="cert-meta-row"><span class="k">网站</span><span class="accent">{{ cur?.domains?.[0] || '—' }}</span></div>
              <div class="cert-meta-row"><span class="k">可申请域名</span><span>{{ applyDomains().join('、') || '—' }}</span></div>
            </div>
            <div class="form-row">
              <label>证书类型</label>
              <a-select v-model:value="commercialForm.type" :options="[{value:'OV',label:'OV 企业证书'},{value:'EV',label:'EV 增强型证书'},{value:'国密',label:'国密区域证书'}]" style="width:220px" />
            </div>
            <div class="form-row"><label>申请单位</label><a-input v-model:value="commercialForm.org" placeholder="营业执照上的企业全称" /></div>
            <div class="form-row"><label>联系邮箱</label><a-input v-model:value="commercialForm.email" placeholder="用于接收验证与签发通知" /></div>
            <div class="form-row"><label>备注</label><a-textarea v-model:value="commercialForm.remark" :rows="2" placeholder="可选，如需要签发多个域名" /></div>
            <div class="panel-toolbar">
              <span class="hint">提交后生成本机 CSR，证书厂商签发后可把 PEM 部署到当前证书页</span>
              <a-button type="primary" :loading="busy" @click="onCommercialApply">申请商用证书</a-button>
            </div>
            <pre v-if="commercialResult?.csr" class="output-box">{{ commercialResult.csr }}</pre>
            <div v-if="commercialResult?.item" class="panel-toolbar">
              <span class="hint">申请单已登记到证书夹：{{ commercialResult.item.id }}</span>
              <a :href="sslCertDownloadUrl(commercialResult.item.id, 'csr')" class="inline-btn">下载 CSR</a>
            </div>
            <ul class="help-list">
              <li>OV 证书需提交企业资料，审核通过后地址栏可显示组织名称，适合企业官网与对外业务。</li>
              <li>EV 证书审核最严格，适合支付、金融和大型政企站点，浏览器地址栏展示企业名称。</li>
              <li>单域名证书一张只包含一个域名。通配符证书填写一个 *.example.com，覆盖这一级子域名。</li>
              <li>禁止含有诈骗、赌博、色情、木马、病毒等违法违规业务信息的站点申请 SSL 证书。</li>
            </ul>
          </template>

          <!-- 免费证书 / 申请 -->
          <template v-else-if="sslSubTab === 'free'">
            <a-alert v-if="sslError" type="error" show-icon :message="sslError" style="margin-bottom:12px" />
            <a-alert v-if="sslNotice" type="success" show-icon :message="sslNotice" style="margin-bottom:12px" />
            <div class="form-row">
              <label>证书品牌</label>
              <a-select v-model:value="applyForm.brand" :options="sslMeta.brands.map((b) => ({ value: b.value, label: b.name }))" style="width:260px" />
              <span class="hint">{{ sslMeta.brands.find((b) => b.value === applyForm.brand)?.summary || '' }}</span>
            </div>
            <div class="form-row">
              <label>验证方式</label>
              <a-radio-group v-model:value="applyForm.method">
                <a-radio value="file">HTTP 文件验证</a-radio>
                <a-radio value="dns" :disabled="applyDomains().some((d) => /^\d{1,3}(\.\d{1,3}){3}$/.test(d))">手动 DNS TXT</a-radio>
              </a-radio-group>
              <span v-if="applyDomains().some((d) => d.includes('*')) && applyForm.method !== 'dns'" class="hint">通配符证书只能使用 DNS 验证</span>
            </div>
            <template v-if="applyForm.brand === 'zerossl'">
              <div class="form-row"><label>EAB KID</label><a-input v-model:value="applyForm.eabKid" placeholder="从 ZeroSSL 控制台复制" style="width:360px" /></div>
              <div class="form-row"><label>HMAC Key</label><a-input-password v-model:value="applyForm.eabKey" placeholder="Base64 HMAC Key" style="width:360px" /></div>
            </template>
            <div class="form-row">
              <label>域名</label>
              <a-checkbox-group v-model:value="applyForm.domains">
                <div v-for="d in cur?.domains || []" :key="d" class="checkbox-line"><a-checkbox :value="d">{{ d }}</a-checkbox></div>
              </a-checkbox-group>
              <a-input v-model:value="applyForm.extraDomain" placeholder="额外域名，如 *.example.com（可选，多个用逗号分隔）" />
              <span class="hint">当前域名来自网站 {{ cur?.name || '' }} 的域名管理；通配符证书一次填写一个 *.example.com。</span>
            </div>
            <div class="panel-toolbar">
              <a-button :loading="selfCheck.running" @click="doSelfCheck"><template #icon><CheckCircleOutlined /></template>域名自检</a-button>
              <a-button type="primary" :loading="busy" @click="onApplySSL">申请免费证书</a-button>
              <a-button v-if="sslPending" type="primary" :loading="busy" @click="onDNSVerify">{{ sslError ? '重新提交验证' : '完成验证' }}</a-button>
            </div>
            <div v-if="selfCheck.items.length" class="check-list">
              <div v-for="(c, i) in selfCheck.items" :key="i" class="check-item">
                <span :class="c.ok ? 'ok' : 'bad'">{{ c.ok ? '通过' : '未通过' }}</span>
                <strong>{{ c.name }}</strong>
                <span class="hint">{{ c.detail }}</span>
              </div>
            </div>
            <div v-if="sslPending?.records?.length" class="dns-box">
              <div class="section-title">请按以下记录添加 TXT 解析</div>
              <table class="mini-table">
                <thead><tr><th>类型</th><th>记录名称</th><th>记录值</th></tr></thead>
                <tbody>
                  <tr v-for="(r, i) in sslPending.records" :key="i">
                    <td>{{ r.type }}</td><td class="accent">{{ r.name }}</td><td class="mono">{{ r.value }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
            <ul class="help-list">
              <li>免费证书只申请当前网站域名管理中的域名。同一注册域 7 天最多 50 张，完全相同的名称 7 天最多 5 张。</li>
              <li>验证失败时会写明原因。验证还在有效期内时，处理网站或解析后可以重新提交，不必重新申请。</li>
              <li>域名证书按 acme.sh：签发满 29 天自动续，手动可以再早 7 天。新增域名后需要吊销当前证书再重签。</li>
              <li>HTTP 文件验证会在 80 端口提供验证目录，需确保域名解析到本机且 80 端口可从公网访问；通配符与 IP 证书按上方规则选择验证方式。</li>
              <li>通配符和 DNS 验证由你在自己的域名服务商处填写 TXT。面板不连接 Cloudflare、阿里云、DNSPod。</li>
            </ul>
          </template>

          <!-- 证书夹 -->
          <template v-else>
            <div class="panel-toolbar">
              <span class="hint">本机已签发与待签发的证书，可直接部署到站点</span>
              <a-button size="small" @click="refreshCerts"><template #icon><ReloadOutlined /></template>刷新</a-button>
            </div>
            <table class="mini-table">
              <thead><tr><th>域名</th><th>品牌</th><th>有效期</th><th>状态</th><th style="width:180px">操作</th></tr></thead>
              <tbody>
                <tr v-if="!sslMeta.certs.length"><td colspan="5" class="empty-cell">暂无证书</td></tr>
                <tr v-for="c in sslMeta.certs" :key="c.id">
                  <td class="accent">{{ c.domain }}<div v-if="c.domains?.length > 1" class="hint">{{ c.domains.slice(1).join(', ') }}</div></td>
                  <td>{{ c.brand || c.issuer }}</td>
                  <td>{{ c.notBefore || '—' }} 至 {{ c.expire || '—' }}</td>
                  <td>
                    <span :class="c.status === '已过期' ? 'bad-text' : ''">{{ c.status }}</span>
                    <a-tag v-if="c.siteDomain === cur?.domains?.[0]" color="green" style="margin-left:6px">已部署</a-tag>
                  </td>
                  <td>
                    <button v-if="c.hasCert && c.hasKey" class="inline-btn" @click="openHolderDeploy(c)">部署</button>
                    <a v-if="c.hasCert" :href="sslCertDownloadUrl(c.id, 'cert')" class="inline-btn">下载证书</a>
                    <a v-if="c.hasCsr" :href="sslCertDownloadUrl(c.id, 'csr')" class="inline-btn">CSR</a>
                    <button class="inline-btn danger" @click="onDeleteCert(c)">删除</button>
                  </td>
                </tr>
              </tbody>
            </table>
          </template>
        </div>

        <!-- PHP 版本 -->
        <div v-else-if="activeTab === 'php'" class="conf-pane form-pane">
          <div class="form-row">
            <label>PHP 版本</label>
            <a-select
              v-model:value="phpForm.version"
              :options="[
                ...meta.phpVersions.map((p) => ({ value: p.value, label: p.label })),
                { value: 'static', label: '纯静态' },
                { value: 'custom', label: '自定义' }
              ]"
              style="width:240px"
            />
          </div>
          <div v-if="phpForm.version === 'custom'" class="form-row">
            <label>自定义 FPM</label>
            <a-input v-model:value="phpForm.customFpm" placeholder="1.1.1.1:9001 或 unix:php.sock" />
          </div>
          <div class="form-row inline"><a-switch v-model:checked="phpForm.phpSession" /><span>独立 Session</span></div>
          <div class="hint">切换版本会重启这个 PHP CLI 网站，并改用所选 PHP 的命令行程序。</div>
          <div class="hint">PHP-FPM 切换只改这个网站的转发，其他网站继续用原来的版本。</div>
          <div class="hint">请根据程序需求选择版本；非必要不要使用过旧 PHP，会降低安全性。</div>
          <a-button type="primary" :loading="saving" class="self-start" @click="switchPHP">切换</a-button>
        </div>

        <!-- Composer -->
        <div v-else-if="activeTab === 'composer'" class="conf-pane form-pane">
          <div class="form-row">
            <label>版本</label>
            <a-select v-model:value="composerForm.version" :options="meta.phpVersions.map((p) => ({ value: p.value, label: p.label }))" placeholder="自动" allow-clear style="width:200px" />
          </div>
          <div class="form-row">
            <label>参数</label>
            <a-select v-model:value="composerForm.args" :options="[{value:'install',label:'Install 安装依赖'},{value:'update',label:'Update 升级依赖'}]" style="width:200px" />
          </div>
          <div class="form-row">
            <label>附加命令</label>
            <a-input v-model:value="composerForm.cmd" placeholder="包名或完整 Composer 命令" />
          </div>
          <div class="form-row">
            <label>源</label>
            <a-select v-model:value="composerForm.repo" :options="[{value:'packagist',label:'官方 packagist.org'}]" style="width:220px" />
          </div>
          <div class="form-row">
            <label>目录</label>
            <a-input v-model:value="composerForm.dir" />
          </div>
          <div class="hint">目录：默认网站根目录，请确保其中包含 composer.json；以网站用户 www 执行，不能改成 root 或其他服务账号。</div>
          <div class="hint">Composer 使用这个网站当前绑定的 PHP。要换版本，先在「PHP 版本」里切换。</div>
          <a-button type="primary" :loading="busy" class="self-start" @click="runComposer">执行</a-button>
          <pre v-if="composerOutput" class="output-box">{{ composerOutput }}</pre>
        </div>

        <!-- 重定向 -->
        <div v-else-if="activeTab === 'redirect'" class="conf-pane">
          <div class="hint">一个站点可配置多条重定向规则；按域名匹配整站域名，按目录匹配指定路径。</div>
          <div class="panel-inline">
            <a-select v-model:value="redirectForm.type" :options="[{value:'301',label:'301'},{value:'302',label:'302'}]" style="width:80px" />
            <a-select v-model:value="redirectForm.mode" :options="[{value:'domain',label:'域名'},{value:'path',label:'路径'}]" style="width:90px" />
            <a-input v-model:value="redirectForm.from" placeholder="来源" style="width:180px" />
            <a-input v-model:value="redirectForm.to" placeholder="目标 URL" style="flex:1" />
            <a-checkbox v-model:checked="redirectForm.holdUri">保留 URI</a-checkbox>
            <a-button type="primary" @click="addRedirect">添加重定向</a-button>
          </div>
          <table class="mini-table">
            <thead><tr><th>类型</th><th>方式</th><th>来源</th><th>目标 URL</th><th>保留 URI</th><th style="width:80px">操作</th></tr></thead>
            <tbody>
              <tr v-if="!cfg.redirects?.length"><td colspan="6" class="empty-cell">暂无重定向规则</td></tr>
              <tr v-for="(r, i) in cfg.redirects" :key="r.id || i">
                <td>{{ r.type }}</td><td>{{ r.mode === 'domain' ? '域名' : '路径' }}</td>
                <td>{{ r.from }}</td><td class="accent">{{ r.to }}</td>
                <td>{{ r.holdUri ? '是' : '否' }}</td>
                <td><button class="inline-btn danger" @click="removeRedirect(i)">删除</button></td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- 反向代理 -->
        <div v-else-if="activeTab === 'proxy'" class="conf-pane">
          <div class="hint">目标可以是 URL 或 Unix Socket；发送域名默认 $http_host；目标是域名时请改成该域名。</div>
          <div class="panel-inline">
            <a-input v-model:value="proxyForm.name" placeholder="名称" style="width:120px" />
            <a-input v-model:value="proxyForm.dir" placeholder="代理目录" style="width:110px" />
            <a-input v-model:value="proxyForm.target" placeholder="目标 URL" style="flex:1" />
            <a-input v-model:value="proxyForm.host" placeholder="发送域名" style="width:130px" />
            <a-checkbox v-model:checked="proxyForm.cache">缓存</a-checkbox>
            <a-button type="primary" @click="addProxy">添加反向代理</a-button>
          </div>
          <table class="mini-table">
            <thead><tr><th>名称</th><th>代理目录</th><th>目标 URL</th><th>缓存</th><th style="width:80px">操作</th></tr></thead>
            <tbody>
              <tr v-if="!cfg.proxies?.length"><td colspan="5" class="empty-cell">暂无反向代理规则</td></tr>
              <tr v-for="(p, i) in cfg.proxies" :key="p.id || i">
                <td>{{ p.name }}</td><td>{{ p.dir }}</td><td class="accent">{{ p.target }}</td>
                <td>{{ p.cache ? '是' : '否' }}</td>
                <td><button class="inline-btn danger" @click="removeProxy(i)">删除</button></td>
              </tr>
            </tbody>
          </table>
        </div>

        <!-- 防盗链 -->
        <div v-else-if="activeTab === 'hotlink'" class="conf-pane form-pane">
          <div class="form-row">
            <label>URI 后缀</label>
            <a-input v-model:value="cfg.hotlink.suffix" placeholder="jpg,jpeg,gif,png,js,css" />
          </div>
          <div class="form-row">
            <label>许可域名</label>
            <a-textarea v-model:value="cfg.hotlink.domains" :rows="4" placeholder="多个域名请换行" />
          </div>
          <div class="form-row">
            <label>响应</label>
            <a-select v-model:value="cfg.hotlink.response" :options="[{value:'404',label:'404 空内容'},{value:'403',label:'403 禁止'}]" style="width:180px" />
            <span class="hint">触发后默认返回 404</span>
          </div>
          <div class="form-row inline"><a-switch v-model:checked="cfg.hotlink.enabled" /><span>启用防盗链</span></div>
          <div class="form-row inline">
            <a-switch v-model:checked="cfg.hotlink.emptyReferer" />
            <span>允许空 HTTP_REFERER</span>
            <span class="hint">默认允许空来源，可防止直接打开图片失败</span>
          </div>
          <a-button type="primary" :loading="saving" class="self-start" @click="persistConfig(cfg.hotlink.enabled ? '防盗链已开启' : '防盗链已关闭')">保存</a-button>
        </div>

        <!-- 项目配置 -->
        <div v-else-if="activeTab === 'project'" class="conf-pane form-pane">
          <div class="form-row">
            <label>部署方式</label>
            <a-radio-group v-model:value="cur.deployMode">
              <a-radio-button value="runtime">运行环境</a-radio-button>
              <a-radio-button value="binary">二进制</a-radio-button>
            </a-radio-group>
          </div>
          <div v-if="cur.runtime !== 'proxy'" class="form-row">
            <label>运行环境</label>
            <a-select v-model:value="cur.runtimeVersion" placeholder="请选择运行环境" allow-clear style="width:240px">
              <a-select-option v-for="r in meta.runtimes.filter((x) => x.kind === cur.runtime)" :key="r.version" :value="r.version">{{ r.label || r.kind }} {{ r.version }}</a-select-option>
            </a-select>
          </div>
          <div v-if="cur.runtime === 'proxy'" class="form-row">
            <label>目标 URL</label>
            <a-input v-model:value="cur.proxyTarget" placeholder="http://127.0.0.1:8080 或 unix:/run/app.sock" />
          </div>
          <div class="form-row">
            <label>启动方式</label>
            <a-radio-group v-model:value="cur.startMode">
              <a-radio-button value="command">命令</a-radio-button>
              <a-radio-button value="pkg">包管理器</a-radio-button>
              <a-radio-button value="file">启动文件</a-radio-button>
            </a-radio-group>
          </div>
          <div v-if="cur.startMode === 'pkg'" class="form-row">
            <label>包管理器</label>
            <a-select v-model:value="cur.pkg" :options="['npm','yarn','pnpm'].map((v) => ({value:v,label:v}))" style="width:160px" />
          </div>
          <div class="form-row">
            <label>启动文件</label>
            <a-input v-model:value="cur.startFile" placeholder="相对网站目录，可留空" />
          </div>
          <div class="form-row">
            <label>启动命令</label>
            <a-input v-model:value="cur.startCommand" />
          </div>
          <div class="form-row">
            <label>项目端口</label>
            <a-input-number v-model:value="cur.projectPort" :min="0" :max="65535" style="width:160px" />
          </div>
          <div class="form-row">
            <label>运行用户</label>
            <a-input v-model:value="cur.runUser" style="width:160px" />
          </div>
          <div class="form-row">
            <label>项目目录</label>
            <a-input v-model:value="cur.root" />
          </div>
          <div class="hint">项目端口必须和其他网站的项目端口、网站端口错开。Go 默认 8080，Java 默认 8090，Node.js 默认 3000，Python 默认 8000。</div>
          <div class="hint">流量限制、访问限制和防盗链按当前站点生效，不会套到别的语言或别的站点。</div>
          <div class="hint">防跨站 (open_basedir) 只限制 PHP。Go、Node.js、Python、Java 由 Nginx 反代到各自的本机端口，进程以 www 运行。</div>
          <a-button type="primary" :loading="saving" class="self-start" @click="saveProject">保存</a-button>
        </div>

        <!-- 映射 -->
        <div v-else-if="activeTab === 'map'" class="conf-pane form-pane">
          <div class="form-row">
            <label>映射状态</label>
            <span class="status-text">{{ cur?.enabled ? '已映射到 Nginx' : '未映射' }}</span>
          </div>
          <div class="form-row">
            <label>访问地址</label>
            <span class="accent">http://{{ (cur?.domains || [])[0] || '' }}</span>
          </div>
          <div class="panel-toolbar">
            <a-button :loading="busy" @click="onProjectAction('stop')">取消映射</a-button>
            <a-button type="primary" :loading="busy" @click="onProjectAction('start')">映射</a-button>
          </div>
          <div class="hint">映射后可通过绑定域名访问项目，无需写端口</div>
        </div>

        <!-- 负载状态 -->
        <div v-else-if="activeTab === 'load'" class="conf-pane">
          <div class="stat-grid">
            <div class="stat-card"><span>状态</span><strong>{{ meta.project.active ? '运行中' : '已停止' }}</strong></div>
            <div class="stat-card"><span>PID</span><strong>{{ meta.project.pid || '—' }}</strong></div>
            <div class="stat-card"><span>内存</span><strong>{{ meta.project.memory || '—' }}</strong></div>
            <div class="stat-card"><span>运行时间</span><strong>{{ meta.project.uptime || '—' }}</strong></div>
          </div>
        </div>

        <!-- 服务状态 -->
        <div v-else-if="activeTab === 'service'" class="conf-pane">
          <div class="form-row inline">
            <span>状态：</span>
            <span class="status-text">{{ meta.project.active ? '运行中' : '已停止' }}</span>
          </div>
          <div class="panel-toolbar">
            <a-button :loading="busy" @click="onProjectAction('start')"><template #icon><PlayCircleOutlined /></template>启动</a-button>
            <a-button :loading="busy" @click="onProjectAction('stop')"><template #icon><PauseCircleOutlined /></template>停止</a-button>
            <a-button :loading="busy" @click="onProjectAction('restart')"><template #icon><ReloadOutlined /></template>重启</a-button>
          </div>
        </div>

        <!-- 模块 -->
        <div v-else-if="activeTab === 'module'" class="conf-pane">
          <div class="panel-toolbar">
            <span class="hint">将按 package.json / requirements.txt / go.mod 安装依赖</span>
            <a-button type="primary" :loading="busy" @click="onInstallDeps"><template #icon><DownloadOutlined /></template>安装依赖</a-button>
          </div>
          <table class="mini-table">
            <thead><tr><th>模块</th><th>版本</th></tr></thead>
            <tbody>
              <tr v-if="!meta.modules.length"><td colspan="2" class="empty-cell">暂无模块信息</td></tr>
              <tr v-for="m in meta.modules" :key="m.name"><td>{{ m.name }}</td><td>{{ m.version }}</td></tr>
            </tbody>
          </table>
        </div>

        <!-- 项目日志 -->
        <div v-else-if="activeTab === 'plog'" class="conf-pane">
          <div class="panel-toolbar">
            <span class="hint">项目进程输出日志</span>
            <a-button size="small" @click="load"><template #icon><ReloadOutlined /></template>刷新</a-button>
          </div>
          <div v-if="!meta.projectLogs.length" class="empty-cell">暂无项目日志</div>
          <pre v-else class="output-box">{{ meta.projectLogs.join('\n') }}</pre>
        </div>

        <!-- IP 黑白名单 -->
        <div v-else-if="activeTab === 'iplist'" class="conf-pane form-pane">
          <div class="form-row">
            <label>类型</label>
            <a-radio-group v-model:value="ipMode">
              <a-radio-button value="black">黑名单</a-radio-button>
              <a-radio-button value="white">白名单</a-radio-button>
            </a-radio-group>
          </div>
          <div class="form-row">
            <label>IP 列表</label>
            <a-textarea v-model:value="ipText" :rows="6" placeholder="每行一个 IP" />
          </div>
          <a-button type="primary" :loading="saving" class="self-start" @click="saveIPList">添加</a-button>
        </div>

        <!-- 网站日志 -->
        <div v-else-if="activeTab === 'logs'" class="conf-pane">
          <div class="panel-nav-line">
            <span :class="{ on: logType === 'access' }" @click="logType = 'access'">访问日志</span>
            <span :class="{ on: logType === 'error' }" @click="logType = 'error'">错误日志</span>
            <span style="margin-left:auto" @click="loadLogs">刷新</span>
          </div>
          <div v-if="!logLines.length" class="empty-cell">暂无日志</div>
          <pre v-else class="output-box">{{ logLines.join('\n') }}</pre>
        </div>
      </div>
    </div>

    <!-- 访问限制规则弹窗 -->
    <a-modal
      :open="ruleModal.open"
      :title="ruleModal.kind === 'auth' ? '添加密码访问' : '添加禁止访问'"
      :width="480"
      wrap-class-name="panel-modal"
      :footer="null"
      @cancel="ruleModal.open = false"
    >
      <div class="form-pane">
        <div class="form-row"><label>名称</label><a-input v-model:value="ruleForm.name" /></div>
        <template v-if="ruleModal.kind === 'auth'">
          <div class="form-row"><label>保护目录</label><a-input v-model:value="ruleForm.path" placeholder="例如 /admin" /></div>
          <div class="form-row"><label>账号</label><a-input v-model:value="ruleForm.user" /></div>
          <div class="form-row"><label>密码</label><a-input-password v-model:value="ruleForm.pass" /></div>
        </template>
        <template v-else>
          <div class="form-row"><label>路径</label><a-input v-model:value="ruleForm.dir" placeholder="例如 /a/" /></div>
          <div class="form-row"><label>后缀</label><a-input v-model:value="ruleForm.suffix" placeholder="多个用 | 分隔" /></div>
        </template>
        <div class="panel-toolbar">
          <a-button @click="ruleModal.open = false">取消</a-button>
          <a-button type="primary" @click="submitRule">提交</a-button>
        </div>
      </div>
    </a-modal>

    <!-- 证书夹部署弹窗 -->
    <a-modal
      :open="holderDeploy.open"
      title="部署证书到站点"
      :width="440"
      wrap-class-name="panel-modal"
      :footer="null"
      @cancel="holderDeploy.open = false"
    >
      <div class="form-pane">
        <div class="form-row">
          <label>目标站点</label>
          <a-select
            v-model:value="holderDeploy.siteId"
            :options="holderSites.map((s) => ({ value: s.id, label: `${s.name}（${(s.domains || [])[0] || ''}）` }))"
            style="width:100%"
          />
        </div>
        <div class="hint">将证书夹中的证书部署到所选站点，写入 Nginx 并重载。</div>
        <div class="panel-toolbar">
          <a-button @click="holderDeploy.open = false">取消</a-button>
          <a-button type="primary" :loading="busy" @click="onHolderDeploy">部署</a-button>
        </div>
      </div>
    </a-modal>
    <DirPickerModal
      :open="dirPicker.open"
      :title="dirPicker.title"
      :initial-path="dirPicker.initialPath"
      :site-id="dirPicker.siteId"
      @close="dirPicker.open = false"
      @select="onDirPicked"
    />
  </a-modal>
</template>

<style scoped>
.conf-loading { padding: 60px; text-align: center; color: var(--p-text-muted); font-size: 14px; }
.conf-shell { display: flex; flex: 1; min-height: 0; width: 100%; }
.conf-menu {
  width: 168px; flex: 0 0 168px; overflow-y: auto;
  background: var(--p-surface-hover); border-right: 1px solid var(--p-border);
  padding: 8px 0;
}
.conf-menu::-webkit-scrollbar, .conf-body::-webkit-scrollbar { width: 6px; }
.conf-menu::-webkit-scrollbar-thumb, .conf-body::-webkit-scrollbar-thumb {
  background: color-mix(in srgb, var(--p-text-muted) 35%, transparent); border-radius: 6px;
}
.conf-menu::-webkit-scrollbar-track, .conf-body::-webkit-scrollbar-track { background: transparent; }
.conf-menu-item {
  display: flex; align-items: center; gap: 8px;
  height: 40px; padding: 0 14px; cursor: pointer; white-space: nowrap;
  color: var(--p-text-secondary); font-size: 13px;
}
.conf-menu-item .anticon { font-size: 14px; }
.conf-menu-item:hover { color: var(--p-primary); background: color-mix(in srgb, var(--p-primary) 6%, transparent); }
.conf-menu-item.active {
  color: var(--p-primary); font-weight: 500;
  background: color-mix(in srgb, var(--p-primary) 12%, transparent);
}
.conf-body { flex: 1; min-width: 0; padding: 16px 20px; overflow-y: auto; }
.conf-pane { display: flex; flex-direction: column; gap: 12px; }
.form-pane { gap: 14px; }
.form-row { display: flex; flex-direction: column; gap: 6px; }
.form-row.inline { flex-direction: row; align-items: center; gap: 10px; flex-wrap: wrap; }
.form-row > label { font-size: 13px; color: var(--p-text); }
.self-start { align-self: flex-start; }
.hint { font-size: 12px; color: var(--p-text-muted); line-height: 1.6; }
.panel-help { color: var(--p-text-secondary); margin: 12px 0 0; padding-left: 18px; font-size: 12px; line-height: 1.8; }
.section-title, .section-head > span:first-child {
  font-size: 14px; font-weight: 500; color: var(--p-text);
}
.section-head { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.panel-inline { display: flex; align-items: flex-start; gap: 8px; flex-wrap: wrap; }
.panel-area { width: min(440px, 100%); min-height: 96px !important; }
.panel-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 8px; flex-wrap: wrap; }
.mini-table { width: 100%; border-collapse: collapse; font-size: 13px; }
.mini-table th, .mini-table td { padding: 9px 10px; border-bottom: 1px solid var(--p-border); text-align: left; }
.mini-table th { color: var(--p-text-secondary); font-weight: 500; }
.accent { color: var(--p-primary); }
.empty-cell { padding: 22px; text-align: center; color: var(--p-text-muted); font-size: 13px; }
.inline-btn { background: none; border: 0; padding: 0 6px 0 0; cursor: pointer; color: var(--p-primary); font-size: 12px; }
.inline-btn.danger { color: var(--p-danger); }
.warn-box {
  display: flex; align-items: center; gap: 8px; flex-wrap: wrap;
  padding: 10px 14px; border-radius: 8px; font-size: 13px;
  color: var(--p-warning); background: color-mix(in srgb, var(--p-warning) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--p-warning) 32%, transparent);
}
.cert-meta { display: flex; gap: 20px; flex-wrap: wrap; font-size: 12px; color: var(--p-text-secondary); }
.panel-nav-line { display: flex; gap: 4px; border-bottom: 1px solid var(--p-border); font-size: 13px; }
.panel-nav-line span { padding: 6px 14px; cursor: pointer; color: var(--p-text-secondary); }
.panel-nav-line span.on { color: var(--p-primary); border-bottom: 2px solid var(--p-primary); }
.mono-area { font-family: ui-monospace, SFMono-Regular, Consolas, monospace; font-size: 12px; }
.rewrite-select { width: 240px; }
.rewrite-area { width: 100%; min-height: 320px !important; font-size: 13px; line-height: 1.7; resize: vertical; }
.code-box {
  display: flex; border: 1px solid var(--p-border-strong); border-radius: 8px;
  background: var(--p-content); overflow: hidden; min-height: 280px;
}
.code-lines {
  padding: 10px 8px; text-align: right; font-size: 12px; line-height: 20px;
  color: var(--p-text-muted); background: var(--p-surface-hover);
  user-select: none; white-space: pre; border-right: 1px solid var(--p-border);
}
.code-input {
  flex: 1; min-width: 0; border: 0; outline: 0; resize: vertical;
  padding: 10px 12px; font-size: 12px; line-height: 20px;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  background: transparent; color: var(--p-text);
}
.output-box {
  margin: 0; padding: 12px; max-height: 260px; overflow: auto; font-size: 12px; line-height: 1.6;
  border-radius: 8px; background: var(--p-surface-hover); color: var(--p-text);
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace; white-space: pre-wrap;
}
.stat-grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 12px; }
.stat-card {
  padding: 14px 16px; border-radius: 10px; border: 1px solid var(--p-border);
  display: flex; flex-direction: column; gap: 6px;
}
.stat-card span { font-size: 12px; color: var(--p-text-muted); }
.stat-card strong { font-size: 18px; color: var(--p-text); }
.status-text { font-size: 13px; color: var(--p-success); }
.ssl-pane { gap: 14px; }
.cert-meta-grid {
  display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 8px 20px;
  padding: 14px 16px; border-radius: 10px; border: 1px solid var(--p-border);
  background: var(--p-surface-hover);
}
.cert-meta-row { display: flex; align-items: center; gap: 10px; font-size: 13px; color: var(--p-text); min-width: 0; }
.cert-meta-row > span:last-child { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cert-meta-row .k { flex: 0 0 96px; color: var(--p-text-muted); font-size: 12px; display: inline-flex; align-items: center; gap: 4px; }
.help-icon { color: var(--p-text-muted); cursor: help; }
.checkbox-line { line-height: 28px; }
.check-list { display: flex; flex-direction: column; gap: 8px; }
.check-item { display: flex; align-items: center; gap: 10px; font-size: 13px; }
.check-item .ok, .check-item .bad { font-size: 11px; padding: 2px 8px; border-radius: 6px; }
.check-item .ok { color: var(--p-success); background: color-mix(in srgb, var(--p-success) 12%, transparent); }
.check-item .bad { color: var(--p-danger); background: color-mix(in srgb, var(--p-danger) 12%, transparent); }
.dns-box { display: flex; flex-direction: column; gap: 10px; padding: 12px 14px; border-radius: 10px; border: 1px solid var(--p-border); }
.mono { font-family: ui-monospace, SFMono-Regular, Consolas, monospace; font-size: 12px; word-break: break-all; }
.bad-text { color: var(--p-danger); }
.help-list { margin: 2px 0 0; padding-left: 18px; color: var(--p-text-muted); font-size: 12px; line-height: 1.8; }
</style>
