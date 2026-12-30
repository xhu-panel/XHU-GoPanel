import { apiUrl, getToken, request } from './client'

export const fetchLogsOverview = () => request('GET', '/logs/overview')
export const fetchOpLogs = (params = {}) => request('GET', '/logs/oplog', params)
export const fetchLogPolicy = () => request('GET', '/logs/policy')
export const saveLogPolicy = (keepDays) => request('POST', '/logs/policy', { keepDays })
export const clearLogs = (payload) => request('POST', '/logs/clear', payload)
export const fetchExportToken = () => request('POST', '/logs/export-token')
export const fetchSystemLogs = (lines = 200) => request('GET', '/logs/system', { lines })
export const clearSystemLogs = () => request('POST', '/logs/system/clear')
export const fetchInstallList = () => request('GET', '/logs/install-list')
export const fetchAppLog = (key, lines = 200) => request('GET', '/logs/app', { key, lines })

export async function exportLogsCsv(scope = 'all') {
  const d = await fetchExportToken()
  const url = apiUrl(`/logs/export?token=${encodeURIComponent(d.token)}&source=${encodeURIComponent(scope)}`)
  const res = await fetch(url, { headers: { Authorization: getToken() } })
  if (res.headers.get('Content-Type')?.includes('application/json')) {
    const json = await res.json()
    if (json.code !== 0) throw new Error(json.msg || '导出失败')
    return
  }
  const blob = await res.blob()
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = 'panel-logs.csv'
  a.click()
  URL.revokeObjectURL(a.href)
}
