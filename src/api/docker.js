/**
 * Docker 模块接口契约（backend/docker.go）
 *   GET  /api/docker/status                                   -> {installed,active,version}
 *   POST /api/docker/install                                  -> AppTask（复用顶栏任务中心）
 *   GET  /api/docker/overview                                 -> {containers,images,networks,volumes,compose,registries,stats}
 *   GET/POST /api/docker/containers                           -> 容器列表 / 创建容器
 *   GET  /api/docker/containers/{name}/logs                   -> {logs}
 *   POST /api/docker/containers/{name}/{start|stop|restart|pause|unpause|delete}
 *   GET  /api/docker/images                                   -> 本地镜像列表
 *   POST /api/docker/images/pull                              -> 拉取镜像
 *   DELETE /api/docker/images/{id}                            -> 删除镜像
 *   GET/POST /api/docker/networks ; DELETE /api/docker/networks/{name}
 *   GET/POST /api/docker/volumes  ; DELETE /api/docker/volumes/{name}
 */
import { request } from './client'

const enc = encodeURIComponent

export const fetchDockerStatus = () => request('GET', '/docker/status')
export const installDocker = () => request('POST', '/docker/install')
export const fetchDockerOverview = () => request('GET', '/docker/overview')

export const fetchDockerContainers = () => request('GET', '/docker/containers')
export const createDockerContainer = (data) => request('POST', '/docker/containers', data)
export const operateDockerContainer = (name, action, force = false) =>
  request('POST', `/docker/containers/${enc(name)}/${action}`, force ? { force: true } : {})
export const fetchDockerContainerLogs = (name) =>
  request('GET', `/docker/containers/${enc(name)}/logs`)

export const fetchDockerImages = () => request('GET', '/docker/images')
export const pullDockerImage = (image) => request('POST', '/docker/images/pull', { image })
export const deleteDockerImage = (id) => request('DELETE', `/docker/images/${enc(id)}`)

export const fetchDockerNetworks = () => request('GET', '/docker/networks')
export const createDockerNetwork = (name, driver = 'bridge') =>
  request('POST', '/docker/networks', { name, driver })
export const deleteDockerNetwork = (name) => request('DELETE', `/docker/networks/${enc(name)}`)

export const fetchDockerVolumes = () => request('GET', '/docker/volumes')
export const createDockerVolume = (name) => request('POST', '/docker/volumes', { name })
export const deleteDockerVolume = (name) => request('DELETE', `/docker/volumes/${enc(name)}`)
