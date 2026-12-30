import { apiUrl, request } from './client'

export const fetchSettings = () => request('GET', '/settings')
export const updateSettings = (payload) => request('PUT', '/settings', payload)
export const changeAdminPassword = (payload) => request('POST', '/settings/password', payload)
export const clearOtherSessions = () => request('POST', '/settings/sessions')
export const fetchBackups = () => request('GET', '/settings/backups')
export const createBackup = () => request('POST', '/settings/backup')
export const restoreBackup = (name) => request('POST', '/settings/backup/restore', { name })
export const deleteBackup = (name) => request('DELETE', '/settings/backup/' + encodeURIComponent(name))
export const restartPanel = () => request('POST', '/settings/restart')
export const backupDownloadUrl = (name) => apiUrl('/settings/backup/download?name=') + encodeURIComponent(name)
