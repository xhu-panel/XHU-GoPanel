import { apiUrl, getToken, request } from './client'

export const fetchDBStatus = () => request('GET', '/databases/status')
export const fetchDatabases = () => request('GET', '/databases')
export const createDatabase = (payload) => request('POST', '/databases', payload)
export const updateDatabase = (name, payload) => request('PUT', `/databases/${encodeURIComponent(name)}`, payload)
export const deleteDatabase = (name) => request('DELETE', `/databases/${encodeURIComponent(name)}`)
export const saveDBAccess = (name, payload) => request('POST', `/databases/${encodeURIComponent(name)}/access`, payload)
export const fetchDBTables = (name) => request('GET', `/databases/${encodeURIComponent(name)}/tables`)
export const runDBTools = (name, payload) => request('POST', `/databases/${encodeURIComponent(name)}/tools`, payload)
export const changeDBPassword = (name, payload) => request('POST', `/databases/${encodeURIComponent(name)}/password`, payload)
export const fetchRootPassword = (reveal = false) => request('GET', '/databases/root-password', reveal ? { reveal: 1 } : undefined)
export const changeRootPassword = (payload) => request('POST', '/databases/root-password', payload)

export const fetchDBBackups = (name) => request('GET', `/databases/${encodeURIComponent(name)}/backups`)
export const fetchAllDBBackups = () => request('GET', '/databases/backups')
export const backupDatabase = (name, incremental = false) =>
  request('POST', `/databases/${encodeURIComponent(name)}/backups`, { incremental })
export const backupAllDatabases = (incremental = false) =>
  request('POST', '/databases/backups', { incremental })
export const restoreDBBackup = (name, file) =>
  request('POST', `/databases/${encodeURIComponent(name)}/backups/${encodeURIComponent(file)}/restore`)
export const deleteDBBackup = (name, file) =>
  request('DELETE', `/databases/${encodeURIComponent(name)}/backups/${encodeURIComponent(file)}`)

export const fetchDBTrash = () => request('GET', '/databases/trash')
export const restoreDBTrash = (file) => request('POST', `/databases/trash/${encodeURIComponent(file)}/restore`)
export const clearDBTrash = (file) => request('DELETE', `/databases/trash/${encodeURIComponent(file)}`)

export const fetchRemoteDBs = () => request('GET', '/databases/remote')
export const addRemoteDB = (payload) => request('POST', '/databases/remote', payload)
export const deleteRemoteDB = (id) => request('DELETE', `/databases/remote/${encodeURIComponent(id)}`)

export const fetchDBTuning = () => request('GET', '/databases/tuning')
export const applyDBTuning = (params) => request('POST', '/databases/tuning', { params })

/** 导出数据库为 SQL / SQL.GZ 下载 */
export async function exportDatabase(name, format = 'sql', all = false) {
  const res = await fetch(apiUrl('/databases/export'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: getToken() },
    body: JSON.stringify({ name: name || 'all', format, all })
  })
  if (res.headers.get('Content-Type')?.includes('application/json')) {
    const json = await res.json()
    if (json.code !== 0) throw new Error(json.msg || '导出失败')
    return
  }
  const blob = await res.blob()
  const cd = res.headers.get('Content-Disposition') || ''
  const match = cd.match(/filename=([^;]+)/)
  const fileName = match ? match[1].replace(/"/g, '') : `${all ? 'all' : name}.${format === 'gz' ? 'sql.gz' : 'sql'}`
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = fileName
  a.click()
  URL.revokeObjectURL(a.href)
}

/** 导入 SQL 文件 */
export async function importDatabase(file, name = '') {
  const fd = new FormData()
  fd.append('file', file)
  if (name && name !== 'all') fd.append('name', name)
  const res = await fetch(apiUrl('/databases/import'), {
    method: 'POST',
    headers: { Authorization: getToken() },
    body: fd
  })
  const json = await res.json()
  if (json.code !== 0) throw new Error(json.msg || '导入失败')
  return json.data
}

/** 通用数据库引擎（SQLServer / MongoDB / PgSQL / SQLite） */
export const fetchEnginesStatus = () => request('GET', '/dbengines/status')
const engPath = (engine) => `/dbengines/${engine}`
export const fetchEngineDatabases = (engine) => request('GET', `${engPath(engine)}/databases`)
export const createEngineDatabase = (engine, payload) => request('POST', `${engPath(engine)}/databases`, payload)
export const updateEngineDatabase = (engine, name, payload) => request('PUT', `${engPath(engine)}/databases/${encodeURIComponent(name)}`, payload)
export const deleteEngineDatabase = (engine, name) => request('DELETE', `${engPath(engine)}/databases/${encodeURIComponent(name)}`)
export const fetchEngineTables = (engine, name) => request('GET', `${engPath(engine)}/databases/${encodeURIComponent(name)}/tables`)
export const fetchEngineBackups = (engine, name) => request('GET', `${engPath(engine)}/databases/${encodeURIComponent(name)}/backups`)
export const fetchEngineAllBackups = (engine) => request('GET', `${engPath(engine)}/backups`)
export const backupEngineDatabase = (engine, name) => request('POST', `${engPath(engine)}/databases/${encodeURIComponent(name)}/backups`)
export const backupAllEngineDatabases = (engine) => request('POST', `${engPath(engine)}/backups`)
export const deleteEngineBackup = (engine, name, file) =>
  request('DELETE', `${engPath(engine)}/databases/${encodeURIComponent(name)}/backups/${encodeURIComponent(file)}`)
export const restoreEngineBackup = (engine, name, file) =>
  request('POST', `${engPath(engine)}/databases/${encodeURIComponent(name)}/backups/${encodeURIComponent(file)}/restore`)
export const fetchEngineTrash = (engine) => request('GET', `${engPath(engine)}/trash`)
export const restoreEngineTrash = (engine, file) => request('POST', `${engPath(engine)}/trash/${encodeURIComponent(file)}/restore`)
export const clearEngineTrash = (engine, file) => request('DELETE', `${engPath(engine)}/trash/${encodeURIComponent(file)}`)
export const fetchEngineCredential = (engine) => request('GET', `${engPath(engine)}/credential`)
export const saveEngineCredential = (engine, password) => request('POST', `${engPath(engine)}/credential`, { password })

export async function exportEngineDatabase(engine, name) {
  const url = apiUrl(`/dbengines/${engine}/databases/${encodeURIComponent(name)}/export`)
  const res = await fetch(url, { headers: { Authorization: getToken() } })
  if (res.headers.get('Content-Type')?.includes('application/json')) {
    const json = await res.json()
    if (json.code !== 0) throw new Error(json.msg || '导出失败')
    return
  }
  const blob = await res.blob()
  const cd = res.headers.get('Content-Disposition') || ''
  const match = cd.match(/filename=([^;]+)/)
  const fileName = match ? match[1].replace(/"/g, '') : `${engine}-${name}.sql`
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = fileName
  a.click()
  URL.revokeObjectURL(a.href)
}

export async function importEngineDatabase(engine, file, name = '') {
  const fd = new FormData()
  fd.append('file', file)
  if (name) fd.append('name', name)
  const res = await fetch(apiUrl(`/dbengines/${engine}/import`), {
    method: 'POST',
    headers: { Authorization: getToken() },
    body: fd
  })
  const json = await res.json()
  if (json.code !== 0) throw new Error(json.msg || '导入失败')
  return json.data
}

/** Redis */
export const fetchRedisStatus = () => request('GET', '/databases/redis/status')
export const fetchRedisKeys = (db = '0', q = '') => request('GET', '/databases/redis/keys', { db, q })
export const saveRedisKey = (payload) => request('POST', '/databases/redis/keys', payload)
export const deleteRedisKeys = (payload) => request('DELETE', '/databases/redis/keys', payload)
export const flushRedisDB = (db) => request('POST', '/databases/redis/flush', { db })
export const fetchRedisBackups = () => request('GET', '/databases/redis/backups')
export const backupRedis = () => request('POST', '/databases/redis/backups')
