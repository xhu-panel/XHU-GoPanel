import { createRouter, createWebHashHistory } from 'vue-router'
import OverviewView from '../views/overview/OverviewView.vue'
import SiteListView from '../views/sites/SiteListView.vue'
import AppsView from '../views/apps/AppsView.vue'
import DatabaseView from '../views/databases/DatabaseView.vue'
import FilesView from '../views/files/FilesView.vue'
import LogsView from '../views/logs/LogsView.vue'
import TerminalView from '../views/terminal/TerminalView.vue'
import CronView from '../views/cron/CronView.vue'
import PlaceholderView from '../views/PlaceholderView.vue'

/** 与面板菜单顺序保持一致；已实现模块按同一骨架扩展，其余为占位页 */
export const menuItems = [
  { path: '/server/overview', title: '概览', icon: 'DashboardOutlined', ready: true },
  { path: '/server/sites', title: '网站', icon: 'GlobalOutlined', ready: true },
  { path: '/server/databases', title: '数据库', icon: 'DatabaseOutlined', ready: true },
  { path: '/server/docker', title: 'Docker', icon: 'BlockOutlined', ready: false },
  { path: '/server/firewall', title: '安全', icon: 'SafetyCertificateOutlined', ready: false },
  { path: '/server/waf', title: '防火墙', icon: 'SecurityScanOutlined', ready: false },
  { path: '/server/files', title: '文件', icon: 'FolderOpenOutlined', ready: true },
  { path: '/server/logs', title: '日志', icon: 'FileTextOutlined', ready: true },
  { path: '/server/terminal', title: '终端', icon: 'CodeOutlined', ready: true },
  { path: '/server/cron', title: '计划任务', icon: 'ScheduleOutlined', ready: true },
  { path: '/server/store', title: '软件商店', icon: 'AppstoreOutlined', ready: true },
  { path: '/server/settings', title: '设置', icon: 'SettingOutlined', ready: false }
]

const views = {
  '/server/overview': OverviewView,
  '/server/sites': SiteListView,
  '/server/databases': DatabaseView,
  '/server/files': FilesView,
  '/server/logs': LogsView,
  '/server/terminal': TerminalView,
  '/server/cron': CronView,
  '/server/store': AppsView
}

const routes = [
  { path: '/', redirect: '/server/overview' },
  ...menuItems.map((item) => ({
    path: item.path,
    name: item.title,
    component: views[item.path] || PlaceholderView,
    meta: { title: item.title, ready: item.ready }
  })),
  { path: '/:pathMatch(.*)*', redirect: '/server/overview' }
]

export default createRouter({
  history: createWebHashHistory(),
  routes
})
