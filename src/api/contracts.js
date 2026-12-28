/**
 * 网站模块数据契约（前端骨架与 Go 后端共用的字段约定）
 *
 * 统一响应包：{ code: 0, data: ..., msg: "ok" }
 * 错误响应：  { code: 非0, msg: "错误说明" }
 *
 * Site 对象：
 * {
 *   id: number,
 *   name: string,            // 站点名称
 *   domains: string[],       // 绑定域名
 *   root: string,            // 网站根目录
 *   runtime: string,         // 'php' | 'node' | 'go' | 'python' | 'static' | 'proxy'
 *   runtimeVersion: string,  // 如 '8.2' / '20' / ''，反向代理时为空
 *   proxyTarget: string,     // 仅 runtime === 'proxy'，如 'http://127.0.0.1:3000'
 *   ssl: boolean,            // 是否启用 HTTPS
 *   sslExpireAt: number|null,// 证书到期时间戳(ms)
 *   status: 'running' | 'stopped' | 'expired',
 *   enabled: boolean,        // 是否开机/手动启用
 *   expireAt: number|null,   // 站点到期时间戳(ms)，用于 SaaS 场景
 *   createdAt: number,       // 创建时间戳(ms)
 *   remark: string
 * }
 *
 * 接口清单（Go 后端按此实现，前端只需把 VITE_USE_MOCK 置为 false）：
 *   GET    /api/sites                 列表，支持 q / status / runtime 筛选，返回 { items, total }
 *   POST   /api/sites                 新建站点
 *   GET    /api/sites/:id             站点详情
 *   PUT    /api/sites/:id             修改站点基础信息
 *   DELETE /api/sites/:id             删除站点
 *   POST   /api/sites/:id/toggle      启动 / 停止 { enabled: boolean }
 *   GET    /api/sites/:id/config      站点配置（伪静态 / 目录保护 / 防盗链 / 日志）
 *   PUT    /api/sites/:id/config      保存站点配置
 *   GET    /api/sites/status          统计 { total, running, stopped, expired }
 *
 * 后续扩展（本骨架仅预留，不实现）：
 *   POST /api/sites/:id/ssl           部署证书
 *   GET  /api/sites/:id/logs          访问日志 / 错误日志
 *   GET  /api/sites/runtimes          运行环境列表与版本
 */

export const SITE_RUNTIMES = [
  { value: 'php', label: 'PHP', versions: ['7.4', '8.0', '8.1', '8.2', '8.3'] },
  { value: 'node', label: 'Node.js', versions: ['18', '20', '22'] },
  { value: 'go', label: 'Go', versions: ['1.22', '1.23'] },
  { value: 'python', label: 'Python', versions: ['3.11', '3.12', '3.13'] },
  { value: 'java', label: 'Java', versions: ['17', '21'] },
  { value: 'static', label: '纯静态', versions: [] },
  { value: 'proxy', label: '反向代理', versions: [] }
]

export const SITE_STATUS = {
  running: { label: '运行中', color: 'success' },
  stopped: { label: '已停止', color: 'default' },
  expired: { label: '已到期', color: 'error' }
}

/** 生成默认站点配置结构，供新增弹窗与配置抽屉共用 */
export function createEmptySiteForm() {
  return {
    name: '',
    runtime: 'php',
    runtimeVersion: '8.2',
    domains: [''],
    root: '',
    proxyTarget: '',
    ssl: false,
    remark: ''
  }
}

export function createEmptySiteConfig() {
  return {
    index: ['index.html', 'index.php'],
    rewrite: 'try_files $uri $uri/ /index.php?$query_string;',
    directoryListing: false,
    antiHotlink: false,
    gzip: true,
    accessLog: true,
    errorLog: true,
    maxBodySize: '50m'
  }
}
