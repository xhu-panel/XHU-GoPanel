/**
 * 软件商店接口契约（与参考面板对齐）
 *   GET  /api/apps/categories           分类列表
 *   GET  /api/apps/list                 应用列表（含真实安装/服务状态）
 *   POST /api/apps/refresh              刷新探测
 *   GET  /api/apps/tasks                任务记录
 *   GET  /api/apps/task-log?key=        单个应用安装日志尾部
 *   GET  /api/apps/service/status?key=  单个服务状态
 *   POST /api/apps/install              安装 { key, version }
 *   POST /api/apps/uninstall            卸载 { key }
 *   POST /api/apps/service              服务操作 { key, action }
 */
import { request } from './client'

export const fetchAppCategories = () => request('GET', '/apps/categories')
export const fetchApps = () => request('GET', '/apps/list')
export const refreshApps = () => request('POST', '/apps/refresh')
export const fetchAppTasks = () => request('GET', '/apps/tasks')
export const fetchAppTaskLog = (key) => request('GET', '/apps/task-log', { key })
export const fetchAppServiceStatus = (key) => request('GET', '/apps/service/status', { key })
export const installApp = (key, version) => request('POST', '/apps/install', { key, version })
export const uninstallApp = (key) => request('POST', '/apps/uninstall', { key })
export const operateAppService = (key, action) => request('POST', '/apps/service', { key, action })
