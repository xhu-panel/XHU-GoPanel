import { apiUrl, delay, request, USE_MOCK } from './client'
import { createEmptySiteConfig } from './contracts'

const DAY = 86400000
const now = Date.now()

let mockSites = [
  {
    id: 1,
    name: '主站门户',
    domains: ['www.example.com', 'example.com'],
    root: '/www/wwwroot/example.com',
    runtime: 'php',
    runtimeVersion: '8.2',
    proxyTarget: '',
    ssl: true,
    sslExpireAt: now + 82 * DAY,
    status: 'running',
    enabled: true,
    expireAt: now + 180 * DAY,
    createdAt: now - 120 * DAY,
    remark: '主业务站点'
  },
  {
    id: 2,
    name: '管理后台',
    domains: ['admin.example.com'],
    root: '/www/wwwroot/admin.example.com',
    runtime: 'node',
    runtimeVersion: '20',
    proxyTarget: '',
    ssl: true,
    sslExpireAt: now + 45 * DAY,
    status: 'running',
    enabled: true,
    expireAt: now + 180 * DAY,
    createdAt: now - 90 * DAY,
    remark: 'Node API 服务'
  },
  {
    id: 3,
    name: '客户案例站',
    domains: ['case.example.com'],
    root: '/www/wwwroot/case.example.com',
    runtime: 'static',
    runtimeVersion: '',
    proxyTarget: '',
    ssl: false,
    sslExpireAt: null,
    status: 'running',
    enabled: true,
    expireAt: now + 60 * DAY,
    createdAt: now - 45 * DAY,
    remark: ''
  },
  {
    id: 4,
    name: '文档中心',
    domains: ['docs.example.com'],
    root: '/www/wwwroot/docs.example.com',
    runtime: 'proxy',
    runtimeVersion: '',
    proxyTarget: 'http://127.0.0.1:8088',
    ssl: true,
    sslExpireAt: now + 20 * DAY,
    status: 'running',
    enabled: true,
    expireAt: now + 30 * DAY,
    createdAt: now - 30 * DAY,
    remark: '反向代理到内部服务'
  },
  {
    id: 5,
    name: '旧版商城',
    domains: ['shop-old.example.com'],
    root: '/www/wwwroot/shop-old.example.com',
    runtime: 'php',
    runtimeVersion: '7.4',
    proxyTarget: '',
    ssl: false,
    sslExpireAt: null,
    status: 'stopped',
    enabled: false,
    expireAt: now + 12 * DAY,
    createdAt: now - 200 * DAY,
    remark: '等待迁移'
  },
  {
    id: 6,
    name: '活动落地页',
    domains: ['promo.example.com'],
    root: '/www/wwwroot/promo.example.com',
    runtime: 'static',
    runtimeVersion: '',
    proxyTarget: '',
    ssl: false,
    sslExpireAt: null,
    status: 'expired',
    enabled: false,
    expireAt: now - 3 * DAY,
    createdAt: now - 100 * DAY,
    remark: '站点已到期，等待续费或备份'
  }
]

const mockConfigs = new Map()

function clone(v) {
  return JSON.parse(JSON.stringify(v))
}

/** 列表：GET /api/sites?q=&status=&runtime= */
export async function fetchSites(params = {}) {
  if (!USE_MOCK) return request('GET', '/sites', params)
  await delay()
  let items = clone(mockSites)
  const q = (params.q || '').trim().toLowerCase()
  if (q) {
    items = items.filter((s) =>
      s.name.toLowerCase().includes(q) ||
      s.domains.some((d) => d.toLowerCase().includes(q))
    )
  }
  if (params.status && params.status !== 'all') {
    items = items.filter((s) => s.status === params.status)
  }
  if (params.runtime && params.runtime !== 'all') {
    items = items.filter((s) => s.runtime === params.runtime)
  }
  return { items, total: items.length }
}

/** 统计：GET /api/sites/status */
export async function fetchSiteStatus() {
  if (!USE_MOCK) return request('GET', '/sites/status')
  await delay(80)
  return {
    total: mockSites.length,
    running: mockSites.filter((s) => s.status === 'running').length,
    stopped: mockSites.filter((s) => s.status === 'stopped').length,
    expired: mockSites.filter((s) => s.status === 'expired').length
  }
}

/** 新建：POST /api/sites */
export async function createSite(payload) {
  if (!USE_MOCK) return request('POST', '/sites', payload)
  await delay()
  const site = {
    id: Math.max(0, ...mockSites.map((s) => s.id)) + 1,
    ...clone(payload),
    domains: payload.domains.filter(Boolean),
    ssl: !!payload.ssl,
    sslExpireAt: payload.ssl ? Date.now() + 90 * DAY : null,
    status: 'stopped',
    enabled: false,
    expireAt: null,
    createdAt: Date.now(),
    remark: payload.remark || ''
  }
  mockSites.unshift(site)
  return site
}

/** 修改：PUT /api/sites/:id */
export async function updateSite(id, payload) {
  if (!USE_MOCK) return request('PUT', `/sites/${id}`, payload)
  await delay()
  const idx = mockSites.findIndex((s) => s.id === id)
  if (idx < 0) throw new Error('站点不存在')
  mockSites[idx] = {
    ...mockSites[idx],
    ...clone(payload),
    domains: payload.domains.filter(Boolean)
  }
  return clone(mockSites[idx])
}

/** 删除：DELETE /api/sites/:id */
export async function deleteSite(id) {
  if (!USE_MOCK) return request('DELETE', `/sites/${id}`)
  await delay()
  mockSites = mockSites.filter((s) => s.id !== id)
  mockConfigs.delete(id)
  return true
}

/** 启停：POST /api/sites/:id/toggle */
export async function toggleSite(id, enabled) {
  if (!USE_MOCK) return request('POST', `/sites/${id}/toggle`, { enabled })
  await delay()
  const site = mockSites.find((s) => s.id === id)
  if (!site) throw new Error('站点不存在')
  if (site.status === 'expired') throw new Error('站点已到期，无法启动')
  site.enabled = enabled
  site.status = enabled ? 'running' : 'stopped'
  return clone(site)
}

/** 站点配置：GET /api/sites/:id/config */
export async function fetchSiteConfig(id) {
  if (!USE_MOCK) return request('GET', `/sites/${id}/config`)
  await delay(120)
  if (!mockConfigs.has(id)) mockConfigs.set(id, createEmptySiteConfig())
  return clone(mockConfigs.get(id))
}

/** 保存配置：PUT /api/sites/:id/config */
export async function saveSiteConfig(id, payload) {
  if (!USE_MOCK) return request('PUT', `/sites/${id}/config`, payload)
  await delay(150)
  mockConfigs.set(id, clone(payload))
  return clone(payload)
}

/** 读取完整 Nginx 配置：GET /api/sites/:id/nginx */
export function fetchSiteNginx(id) {
  return request('GET', `/sites/${id}/nginx`)
}

/** 保存完整 Nginx 配置：PUT /api/sites/:id/nginx */
export function saveSiteNginx(id, content) {
  return request('PUT', `/sites/${id}/nginx`, { content })
}

/** 重启站点服务：POST /api/sites/:id/restart */
export function restartSite(id) {
  return request('POST', `/sites/${id}/restart`)
}

/** 读取站点日志：GET /api/sites/:id/logs?type=access|error */
export function fetchSiteLogs(id, type = 'access') {
  return request('GET', `/sites/${id}/logs`, { type })
}

/** Web 服务器检测：GET /api/sites/webserver */
export function fetchWebServer() {
  return request('GET', '/sites/webserver')
}

/** 批量操作：POST /api/sites/batch */
export function batchSites(action, ids) {
  return request('POST', '/sites/batch', { action, ids })
}

/** 备份列表：GET /api/sites/:id/backups */
export function fetchSiteBackups(id) {
  return request('GET', `/sites/${id}/backups`)
}

/** 创建备份：POST /api/sites/:id/backups */
export function createSiteBackup(id) {
  return request('POST', `/sites/${id}/backups`, {})
}

/** 恢复备份：POST /api/sites/:id/restore */
export function restoreSiteBackup(id, file) {
  return request('POST', `/sites/${id}/restore`, { file })
}

/** 后端批量建站：POST /api/sites/batch-create */
export function batchCreateSites(text, rewrite = '') {
  return request('POST', '/sites/batch-create', { text, rewrite })
}

/** 高级设置：GET /api/sites/globals */
export function fetchSiteGlobals() {
  return request('GET', '/sites/globals')
}

/** 保存高级设置：PUT /api/sites/globals */
export function saveSiteGlobals(payload) {
  return request('PUT', '/sites/globals', payload)
}

/** 运行环境列表：GET /api/sites/runtimes */
export function fetchSiteRuntimes() {
  return request('GET', '/sites/runtimes')
}

/** 设置默认运行环境版本 */
export function setDefaultRuntime(kind, version) {
  return request('POST', '/sites/runtimes/default', { kind, version })
}

/** 创建 Python 虚拟环境 */
export function createVenv(name, packages = '') {
  return request('POST', '/sites/runtimes/venv', { name, packages })
}

/** 删除 Python 虚拟环境 */
export function removeVenv(name) {
  return request('DELETE', '/sites/runtimes/venv?name=' + encodeURIComponent(name))
}

/** 读取容器已发布端口 */
export function fetchContainers() {
  return request('GET', '/sites/containers')
}

/** 部署 SSL 证书 */
export function saveSiteCert(id, payload) {
  return request('POST', `/sites/${id}/cert`, payload)
}

/** 站点设置聚合数据（昆仑 SiteConfModal） */
export function fetchSiteSettings(id) {
  return request('GET', `/sites/${id}/settings`)
}

/** 切换 PHP 版本 / 纯静态 / 自定义 FPM */
export function saveSitePHPVersion(id, payload) {
  return request('POST', `/sites/${id}/php-version`, payload)
}

/** 执行 Composer 命令 */
export function runSiteComposer(id, payload) {
  return request('POST', `/sites/${id}/composer`, payload)
}

/** 项目服务启停重启 / 映射 */
export function siteProjectAction(id, action) {
  return request('POST', `/sites/${id}/project-action`, { action })
}

/** 安装项目依赖 */
export function installSiteProjectDeps(id) {
  return request('POST', `/sites/${id}/project-deps`, {})
}

/** SSL 证书品牌列表 */
export function fetchSSLBrands() {
  return request('GET', '/ssl/brands')
}

/** SSL 证书夹 */
export function fetchSSLCerts() {
  return request('GET', '/ssl/certs')
}

/** 域名自检（DNS 解析 / 80 端口） */
export function sslSelfCheck(domain) {
  return request('GET', '/ssl/check', { domain })
}

/** 申请免费证书（HTTP-01 同步签发 / DNS-01 返回 TXT 记录） */
export function applyFreeSSL(id, payload) {
  return request('POST', `/sites/${id}/ssl/apply`, payload)
}

/** 完成手动 DNS TXT 验证并签发 */
export function verifySSLDNS(id) {
  return request('POST', `/sites/${id}/ssl/dns-verify`, {})
}

/** 续订站点证书 */
export function renewSiteSSL(id) {
  return request('POST', `/sites/${id}/ssl/renew`, {})
}

/** 申请商用证书（生成 CSR 与待签发工单） */
export function applyCommercialSSL(payload) {
  return request('POST', '/ssl/commercial', payload)
}

/** 从证书夹部署到站点 */
export function deploySSLCert(certId, siteId) {
  return request('POST', `/ssl/certs/${certId}/deploy`, { siteId })
}

/** 删除证书夹记录 */
export function deleteSSLCert(certId) {
  return request('DELETE', '/ssl/certs', { id: certId })
}

/** 证书文件下载地址 */
export function sslCertDownloadUrl(certId, type = 'cert') {
  return apiUrl(`/ssl/certs/${certId}/download?type=${type}`)
}

/** 服务器目录浏览（网站目录 / 运行目录选择） */
export function fetchDirBrowser(params = {}) {
  return request('GET', '/sites/dir-browser', params)
}
