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

/**
 * 认证契约（backend/auth.go）：
 *   POST /api/login {username,password} -> {token,username,expiresAt} + Set-Cookie panel_session(HttpOnly,SameSite=Lax,24h)
 *   POST /api/logout -> true；GET /api/auth/status -> {requireAuth,authenticated,username}
 *   PANEL_REQUIRE_AUTH=1 时除 health/login/logout/auth/status 外均要求 Cookie 或 Authorization，401 前端跳转 #/login
 *
 * 防火墙契约（backend/firewall.go，nftables 独立表 inet panel_fw）：
 *   GET /api/firewall/status  -> {available,tableActive,policy,ruleCount,sshPort,listening,appliedAt,snapshots}
 *   GET /api/firewall/rules   -> {items,policy,appliedAt}
 *   POST/PUT/DELETE /api/firewall/rules[/*] -> firewallRule 对象
 *   GET /api/firewall/preview?policy= -> {policy,ruleset}
 *   POST /api/firewall/apply {policy} / rollback {snapshot} / block-ip {ip,action,remark}
 *   firewallRule: {id,port,protocol(tcp|udp|icmp|all),src(CIDR/IP),action(accept|drop),enabled,remark,builtin,createdAt}
 *
 * 安全契约（backend/security.go）：
 *   GET /api/security/overview -> {score,items,sshPort,pubkeyReady,loginStats,fail2ban,sshBackups}
 *   GET/PUT /api/security/ssh-config -> {items,backups,pubkeyReady} / PUT {changes,confirm} -> {backup,warning}
 *   POST /api/security/ssh-harden {item,confirm} / ssh-rollback {backup} / block-ip {ip,action,remark}
 *   GET /api/security/login-records?limit=&result=&ip= -> {items,stats,total}
 *   GET /api/security/fail2ban -> {installed,active,jails:[{name,banned,total}]}
 *   GET /api/security/ssh-pubkeys -> {items:[{index,type,fingerprint,comment}],count,ready}
 *   POST /api/security/ssh-pubkey {pubkey} -> {added,fingerprint,count,items}（格式校验+去重追加，600 权限原子写）
 *   DELETE /api/security/ssh-pubkey {fingerprint} -> {removed,count,items}（密码认证关闭时禁止删最后一把）
 *
 * 软件商店执行器契约（backend/app_installer.go）：
 *   目录项带 installer="apt-fail2ban" 时走真实异步执行；其余应用仍仅登记任务
 *   POST /api/apps/install|uninstall {key} / service {key,action:start|stop|restart}
 *   GET /api/apps/tasks -> [{id,key,name,action,status(pending|running|success|failed),message,createdAt}]
 *   GET /api/apps/task-log?key= -> {key,log}；顶栏 taskCount = running/pending 任务数，浮层分「正在处理 / 已完成」并可展开日志
 *   fail2ban 安装自动启用 [sshd] backend=systemd，ignoreip 含当前登录 IP，失败自动回滚 jail.local
 *
 * Docker 契约（backend/docker.go，第一期）：
 *   GET /api/docker/status|overview|containers|images|networks|volumes
 *   POST /api/docker/install（异步复用顶栏任务中心，日志 app_logs/docker.log）
 *   POST /api/docker/containers（exec 参数数组构造，openPorts=true 时联动 fw.ensureAllowPort）
 *   POST /api/docker/containers/{name}/{start|stop|restart|pause|unpause|delete}
 *   GET /api/docker/containers/{name}/logs；POST /api/docker/images/pull
 *   DELETE /api/docker/images/{id}|networks/{name}|volumes/{name}
 *   GET /api/docker/terminal?name=<container>（WebSocket：首帧 {type:'auth',token,cols,rows}，
 *     0x82 输出、0x1/0x2 输入、JSON resize、0x81 错误/关闭；复用 startPTY 执行 docker exec -it）
 *
 * 设置契约（backend/settings.go，配置存 /opt/panel-go/data/settings.json 0600）：
 *   GET /api/settings -> {panelName,theme,autoBackup,backupKeep,lastBackupAt,adminUser,authEnabled,
 *     credentialMode,sessionTTLHours,onlineSessions,httpPort,backendAddr,serviceStatus,nginxStatus,
 *     dataDir,backupDir,backupCount,version,goVersion,hostname,uptimeSeconds}
 *   PUT /api/settings {panelName?,theme?,autoBackup?,backupKeep?}（增量更新）
 *   POST /api/settings/password {oldPassword,newPassword} -> {updated,sessionsCleared}
 *   POST /api/settings/sessions -> {sessionsCleared,remaining}
 *   GET /api/settings/backups -> {items,autoBackup,backupKeep}
 *   POST /api/settings/backup -> {name,items}；POST /api/settings/backup/restore {name}（恢复前自动安全备份，排除 panel.env）
 *   GET /api/settings/backup/download?name= -> tar.gz 下载；DELETE /api/settings/backup/{name}
 *   POST /api/settings/restart -> {restarting}（异步重启 panel-go）
 */
