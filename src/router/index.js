import { createRouter, createWebHashHistory } from 'vue-router'
import OverviewView from '../views/overview/OverviewView.vue'
import SiteListView from '../views/sites/SiteListView.vue'
import AppsView from '../views/apps/AppsView.vue'
import DatabaseView from '../views/databases/DatabaseView.vue'
import FilesView from '../views/files/FilesView.vue'
import LogsView from '../views/logs/LogsView.vue'
import TerminalView from '../views/terminal/TerminalView.vue'
import CronView from '../views/cron/CronView.vue'
import LoginView from '../views/auth/LoginView.vue'
import FirewallView from '../views/firewall/FirewallView.vue'
import SecurityView from '../views/security/SecurityView.vue'
import DockerView from '../views/docker/DockerView.vue'
import SettingsView from '../views/settings/SettingsView.vue'
import PlaceholderView from '../views/PlaceholderView.vue'
import { authStatus } from '../api/auth'

/** 与面板菜单顺序保持一致；已实现模块按同一骨架扩展，其余为占位页 */
export const menuItems = [
  { path: '/server/overview', title: '概览', icon: 'DashboardOutlined', ready: true },
  { path: '/server/sites', title: '网站', icon: 'GlobalOutlined', ready: true },
  { path: '/server/databases', title: '数据库', icon: 'DatabaseOutlined', ready: true },
  { path: '/server/docker', title: 'Docker', icon: 'BlockOutlined', ready: true },
  { path: '/server/firewall', title: '安全', icon: 'SafetyCertificateOutlined', ready: true },
  { path: '/server/waf', title: '防火墙', icon: 'SecurityScanOutlined', ready: true },
  { path: '/server/files', title: '文件', icon: 'FolderOpenOutlined', ready: true },
  { path: '/server/logs', title: '日志', icon: 'FileTextOutlined', ready: true },
  { path: '/server/terminal', title: '终端', icon: 'CodeOutlined', ready: true },
  { path: '/server/cron', title: '计划任务', icon: 'ScheduleOutlined', ready: true },
  { path: '/server/store', title: '软件商店', icon: 'AppstoreOutlined', ready: true },
  { path: '/server/settings', title: '设置', icon: 'SettingOutlined', ready: true }
]

const views = {
  '/server/overview': OverviewView,
  '/server/sites': SiteListView,
  '/server/databases': DatabaseView,
  '/server/files': FilesView,
  '/server/logs': LogsView,
  '/server/terminal': TerminalView,
  '/server/cron': CronView,
  '/server/waf': FirewallView,
  '/server/firewall': SecurityView,
  '/server/docker': DockerView,
  '/server/store': AppsView,
  '/server/settings': SettingsView
}

const routes = [
  { path: '/', redirect: '/server/overview' },
  { path: '/login', name: '登录', component: LoginView, meta: { title: '登录' } },
  ...menuItems.map((item) => ({
    path: item.path,
    name: item.title,
    component: views[item.path] || PlaceholderView,
    meta: { title: item.title, ready: item.ready }
  })),
  { path: '/:pathMatch(.*)*', redirect: '/server/overview' }
]

const router = createRouter({
  history: createWebHashHistory(),
  routes
})

let authChecked = false
let requireAuth = false
let authenticated = false

export function markAuthChanged() {
  authChecked = false
}

async function refreshAuth() {
  try {
    const status = await authStatus()
    requireAuth = !!status.requireAuth
    authenticated = !!status.authenticated
  } catch (e) {
    requireAuth = false
    authenticated = false
  }
  authChecked = true
}

router.beforeEach(async (to) => {
  if (!authChecked) await refreshAuth()
  if (to.path === '/login') {
    if (requireAuth && authenticated) return '/server/overview'
    return true
  }
  if (requireAuth && !authenticated) {
    return { path: '/login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
