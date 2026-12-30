import { apiUrl, getToken, request } from './client'

// 文件管理默认固定在网站目录 /www/wwwroot；用户可主动切换到系统根目录 /
let fileScope = 'site'
export function setFileScope(scope) {
  fileScope = scope === 'system' ? 'system' : 'site'
}
export function getFileScope() {
  return fileScope
}
const scopeHeaders = () => ({ 'X-File-Scope': fileScope })
const req = (method, path, data) => request(method, path, data, scopeHeaders())

export const fetchDirectory = (path = '') => req('GET', '/files/directory', { path })
export const createFileEntry = (path, kind) => req('POST', '/files', { path, kind })
export const trashFiles = (paths) => req('DELETE', '/files', { paths })
export const transferFiles = (paths, directory, move) => req('POST', '/files/transfer', { paths, directory, move })
export const renameFile = (path, name) => req('POST', '/files/rename', { path, name })
export const savePermissions = (payload) => req('PUT', '/files/permissions', payload)
export const fetchFileContent = (path) => req('GET', '/files/content', { path })
export const saveFileContent = (payload) => req('PUT', '/files/content', payload)
export const searchFiles = (payload) => req('GET', '/files/search', payload)
export const compressFiles = (payload) => req('POST', '/files/compress', payload)
export const extractFile = (payload) => req('POST', '/files/extract', payload)

export const fetchFileTrash = () => req('GET', '/files/trash')
export const restoreFileTrash = (id) => req('POST', '/files/trash/restore', { id })
export const clearFileTrashItem = (id) => req('DELETE', '/files/trash', { id })
export const clearFileTrashAll = () => req('POST', '/files/trash/clear')

export async function uploadFile(file, path) {
  const fd = new FormData()
  fd.append('file', file)
  fd.append('path', path)
  const res = await fetch(apiUrl(`/files/upload?path=${encodeURIComponent(path)}`), {
    method: 'POST',
    headers: { Authorization: getToken(), ...scopeHeaders() },
    body: fd
  })
  const json = await res.json()
  if (json.code !== 0) throw new Error(json.msg || '上传失败')
  return json.data
}

async function triggerBlobDownload(res, fallbackName) {
  const cd = res.headers.get('Content-Disposition') || ''
  let name = fallbackName
  const utf8 = cd.match(/filename\*=UTF-8''([^;]+)/)
  const plain = cd.match(/filename=([^;]+)/)
  if (utf8) name = decodeURIComponent(utf8[1])
  else if (plain) name = plain[1].replace(/"/g, '')
  const blob = await res.blob()
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = name
  a.click()
  URL.revokeObjectURL(a.href)
}

export async function downloadFile(path) {
  const res = await fetch(apiUrl(`/files/download?path=${encodeURIComponent(path)}`), {
    headers: { Authorization: getToken(), ...scopeHeaders() }
  })
  if (res.headers.get('Content-Type')?.includes('application/json')) {
    const json = await res.json()
    if (json.code !== 0) throw new Error(json.msg || '下载失败')
    return
  }
  await triggerBlobDownload(res, path.split('/').pop() || 'download')
}

export async function downloadFilesArchive(paths) {
  const res = await fetch(apiUrl('/files/download-archive'), {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: getToken(), ...scopeHeaders() },
    body: JSON.stringify({ paths })
  })
  if (res.headers.get('Content-Type')?.includes('application/json')) {
    const json = await res.json()
    if (json.code !== 0) throw new Error(json.msg || '下载失败')
    return
  }
  await triggerBlobDownload(res, 'files.zip')
}
