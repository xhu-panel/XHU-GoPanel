/**
 * 概览仪表盘数据契约（Go 后端照此实现，前端无需改动）
 *
 *   GET  /api/overview/metrics                 当前资源快照
 *        -> { cores, load:{one,five,fifteen}, cpu, memory:{used,total,percent},
 *             disk:{used,total,percent}, diskRead, diskWrite, netRecv, netSent,
 *             diskName:'vda', netName:'ens17' }
 *   GET  /api/overview/detail                  圆环悬停详情（容量字段统一为字节）
 *        -> { cpus, cpuPercent, physicalCores, cpuSockets, cpuModel,
 *             load:{one,five,fifteen}, procsRunning, processCount, cpuStates:[{label,value}],
 *             cpuCores:[percent], cpuTop:[{pid,name,cpu,memoryBytes}],
 *             memory:{total,used,free,shared,available,buffers,cached,percent},
 *             memoryTop:[{pid,name,cpu,memoryBytes}],
 *             disk:{mount,device,filesystem,total,used,free,percent},
 *             inodes:{total,used,free}, partitions:[{mount,filesystem,used,total}] }
 *   GET  /api/overview/history?range=10m|1h|1d|7d
 *        -> [{ ts, one, five, fifteen }]
 *   GET  /api/overview/devices                 -> { disks:['vda'], nets:['ens17'] }
 *   GET  /api/overview/series?metric=cpu|mem|disk|net&range=&step=&device=
 *        -> [{ ts, values:[...] }]
 *   GET  /api/overview/monitor                 监控设置 -> { enabled, keepDays, interval }
 *   PUT  /api/overview/monitor                 保存监控设置
 *   POST /api/overview/monitor/clear           清空历史
 *   WS   /api/system/live                      每秒推送一次 metrics 快照
 *
 * 业务计数复用已有接口：
 *   GET  /api/sites/status                     站点总数 / 运行中 / 已停止 / 已到期
 *   GET  /api/sites                            由 ssl 字段统计证书数
 * 计划任务数待「计划任务」模块实现后接入 /api/cron/status。
 */
import { apiUrl, delay, request, USE_MOCK } from './client'

const GB = 1024 * 1024 * 1024

function clamp(v, min, max) {
  return Math.min(max, Math.max(min, v))
}
function round(v, d = 2) {
  return Number(v.toFixed(d))
}

const cores = 4
const memoryTotal = round(6.7, 1)
const diskTotal = 96

const devices = { disks: ['vda', 'vdb'], nets: ['ens17', 'eth0'] }

let current = {
  cores,
  load: { one: 0.42, five: 0.35, fifteen: 0.28 },
  cpu: 18.6,
  memory: { used: round(memoryTotal * 0.32), total: memoryTotal, percent: 32 },
  disk: { used: 21.4, total: diskTotal, percent: round((21.4 / diskTotal) * 100) },
  diskRead: 0.04,
  diskWrite: 0.12,
  netRecv: 0.41,
  netSent: 1.06,
  diskName: 'vda',
  netName: 'ens17'
}
let monitor = { enabled: true, keepDays: 30, interval: 5 }
let history = []
let currentRange = '10m'
const listeners = new Set()
let timer = null

function buildHistory(range) {
  const cfg = {
    '10m': { points: 120, stepMs: 5000, base: 0.42 },
    '1h': { points: 120, stepMs: 30000, base: 0.38 },
    '1d': { points: 96, stepMs: 900000, base: 0.34 },
    '7d': { points: 84, stepMs: 7200000, base: 0.29 }
  }[range] || { points: 120, stepMs: 5000, base: 0.42 }

  const now = Date.now()
  const out = []
  let one = cfg.base
  let five = cfg.base * 0.88
  let fifteen = cfg.base * 0.76
  for (let i = 0; i < cfg.points; i++) {
    const wave = Math.sin(i / 11) * 0.16 + Math.sin(i / 3.7) * 0.06
    one = clamp(cfg.base + wave + (Math.random() - 0.5) * 0.18, 0.05, cores * 0.85)
    five = clamp(five * 0.86 + one * 0.14, 0.05, cores * 0.8)
    fifteen = clamp(fifteen * 0.92 + five * 0.08, 0.05, cores * 0.75)
    out.push({
      ts: now - (cfg.points - 1 - i) * cfg.stepMs,
      one: round(one),
      five: round(five),
      fifteen: round(fifteen)
    })
  }
  return out
}

function stepLive() {
  current.cpu = clamp(current.cpu + (Math.random() - 0.48) * 4.2, 4, 94)
  current.memory.percent = clamp(current.memory.percent + (Math.random() - 0.5) * 0.7, 18, 88)
  current.memory.used = round((memoryTotal * current.memory.percent) / 100)
  current.disk.percent = clamp(current.disk.percent + (Math.random() - 0.5) * 0.06, 15, 90)
  current.disk.used = round((diskTotal * current.disk.percent) / 100)

  const target = 0.18 + (current.cpu / 100) * 1.6
  current.load.one = clamp(current.load.one * 0.55 + target * 0.45 + (Math.random() - 0.5) * 0.22, 0.03, cores * 1.5)
  current.load.five = clamp(current.load.five * 0.88 + current.load.one * 0.12, 0.03, cores * 1.3)
  current.load.fifteen = clamp(current.load.fifteen * 0.95 + current.load.five * 0.05, 0.03, cores * 1.2)

  current.diskRead = clamp(current.diskRead + (Math.random() - 0.5) * 0.16, 0, 6)
  current.diskWrite = clamp(current.diskWrite + (Math.random() - 0.5) * 0.2, 0, 8)
  if (Math.random() < 0.05) current.diskRead = clamp(current.diskRead + Math.random() * 1.4, 0, 8)
  current.netRecv = clamp(current.netRecv + (Math.random() - 0.48) * 0.5, 0.02, 40)
  current.netSent = clamp(current.netSent + (Math.random() - 0.48) * 0.7, 0.02, 50)

  const sample = {
    ts: Date.now(),
    one: round(current.load.one),
    five: round(current.load.five),
    fifteen: round(current.load.fifteen)
  }
  history.push(sample)
  if (history.length > 240) history.shift()
  listeners.forEach((cb) => {
    try { cb(JSON.parse(JSON.stringify(current)), sample) } catch (_) { /* ignore */ }
  })
}

function ensureTimer() {
  if (timer || !monitor.enabled) return
  timer = setInterval(stepLive, 2000)
}
function stopTimer() {
  if (timer) { clearInterval(timer); timer = null }
}

/** 当前资源快照：GET /api/overview/metrics（实时通道 WS /api/system/live） */
export async function fetchMetrics() {
  if (!USE_MOCK) return request('GET', '/overview/metrics')
  if (!history.length) history = buildHistory('10m')
  await delay(80)
  return JSON.parse(JSON.stringify(current))
}

/** 圆环悬停详情：GET /api/overview/detail */
export async function fetchOverviewDetail() {
  if (!USE_MOCK) return request('GET', '/overview/detail')
  await delay(80)
  const GB = 1024 * 1024 * 1024
  const MB = 1024 * 1024
  const memTotal = memoryTotal * GB
  const memUsed = current.memory.used * GB
  const memFree = Math.max(0, memTotal - memUsed)
  const memCached = Math.round(memTotal * 0.14)
  const memBuffers = Math.round(memTotal * 0.03)
  const memShared = Math.round(memTotal * 0.02)
  const memAvailable = Math.max(0, memFree + memCached + memBuffers)
  const diskTotalBytes = diskTotal * GB
  const diskUsedBytes = current.disk.used * GB
  const diskFreeBytes = Math.max(0, diskTotalBytes - diskUsedBytes)
  const cpuLoad = current.cpu / 100
  const coreUsages = Array.from({ length: cores }, (_, i) =>
    round(clamp(current.cpu + Math.sin(i * 2.1 + current.load.one) * 9 + (i % 2 ? 2.4 : -1.8), 1, 99), 1)
  )
  const cpuSum = coreUsages.reduce((a, b) => a + b, 0)
  const idle = round(Math.max(0, 100 - cpuSum / cores), 1)
  const user = round(cpuLoad * 62, 1)
  const sys = round(cpuLoad * 24, 1)
  const iowait = round(Math.max(0.1, 100 - idle - user - sys - 0.6), 1)
  const procs = [
    { pid: 1428, name: 'paneld', cpu: 0.9 + cpuLoad * 2.2, memoryBytes: Math.round(86 * MB) },
    { pid: 1104, name: 'nginx: worker', cpu: 0.4 + cpuLoad * 1.6, memoryBytes: Math.round(42 * MB) },
    { pid: 936, name: 'mysqld', cpu: 0.6 + cpuLoad * 3.4, memoryBytes: Math.round(612 * MB) },
    { pid: 1720, name: 'php-fpm: pool www', cpu: 0.3 + cpuLoad * 2.1, memoryBytes: Math.round(118 * MB) },
    { pid: 2051, name: 'node server.js', cpu: 0.2 + cpuLoad * 1.3, memoryBytes: Math.round(74 * MB) }
  ]
  const top = procs.map((p) => ({ ...p, cpu: round(p.cpu, 1) }))
  const memoryTop = [...top].sort((a, b) => b.memoryBytes - a.memoryBytes)

  return {
    cpus: cores,
    cpuPercent: current.cpu,
    physicalCores: 2,
    cpuSockets: 1,
    cpuModel: 'Intel(R) Xeon(R) Platinum 8488C',
    load: { ...current.load },
    procsRunning: 1 + Math.round(cpuLoad * 2),
    processCount: 128,
    cpuStates: [
      { label: '用户态', value: `${user}%` },
      { label: '系统态', value: `${sys}%` },
      { label: 'IO 等待', value: `${iowait}%` },
      { label: '空闲', value: `${idle}%` },
      { label: '硬中断', value: '0.2%' },
      { label: '软中断', value: '0.4%' }
    ],
    cpuCores: coreUsages,
    cpuTop: top,
    memory: {
      total: memTotal, used: memUsed, free: memFree, shared: memShared,
      available: memAvailable, buffers: memBuffers, cached: memCached,
      percent: current.memory.percent
    },
    memoryTop,
    disk: {
      mount: '/', device: current.diskName, filesystem: 'ext4',
      total: diskTotalBytes, used: diskUsedBytes, free: diskFreeBytes,
      percent: current.disk.percent
    },
    inodes: { total: 6291456, used: 142083, free: 6149373 },
    partitions: [
      { mount: '/boot/efi', filesystem: 'vfat', used: Math.round(82 * MB), total: Math.round(512 * MB) }
    ]
  }
}

/** 历史曲线：GET /api/overview/history?range= */
export async function fetchHistory(range = '10m') {
  if (!USE_MOCK) return request('GET', '/overview/history', { range })
  await delay(120)
  if (!history.length || currentRange !== range) {
    currentRange = range
    history = buildHistory(range)
    const last = history[history.length - 1]
    last.one = round(current.load.one)
    last.five = round(current.load.five)
    last.fifteen = round(current.load.fifteen)
  }
  return JSON.parse(JSON.stringify(history))
}

/** 监控设置：GET /api/overview/monitor */
export async function fetchMonitor() {
  if (!USE_MOCK) return request('GET', '/overview/monitor')
  await delay(60)
  return { ...monitor }
}

/** 保存监控设置：PUT /api/overview/monitor */
export async function saveMonitor(payload) {
  if (!USE_MOCK) return request('PUT', '/overview/monitor', payload)
  await delay(120)
  monitor = { ...monitor, ...payload }
  if (monitor.enabled) ensureTimer()
  else stopTimer()
  return { ...monitor }
}

/** 清空历史：POST /api/overview/monitor/clear */
export async function clearHistory() {
  if (!USE_MOCK) return request('POST', '/overview/monitor/clear')
  await delay(120)
  history = [{ ts: Date.now(), one: 0, five: 0, fifteen: 0 }]
  return true
}

export function getHistoryRange() {
  return currentRange
}

/** 订阅实时采样；返回取消订阅函数 */
export function subscribeLive(cb) {
  if (!USE_MOCK) {
    let ws = null
    let timer = null
    let closed = false
    const connect = () => {
      if (closed) return
      const proto = location.protocol === 'https:' ? 'wss:' : 'ws:'
      try {
        ws = new WebSocket(`${proto}//${location.host}${apiUrl('/system/live')}`)
      } catch (_) {
        timer = setTimeout(connect, 3000)
        return
      }
      ws.onmessage = (ev) => {
        try {
          const msg = JSON.parse(ev.data)
          if (msg.metrics) cb(msg.metrics, msg.sample)
        } catch (_) { /* ignore */ }
      }
      ws.onclose = () => { if (!closed) timer = setTimeout(connect, 3000) }
      ws.onerror = () => { try { ws.close() } catch (_) { /* ignore */ } }
    }
    connect()
    return () => {
      closed = true
      clearTimeout(timer)
      if (ws) { try { ws.close() } catch (_) { /* ignore */ } }
    }
  }
  listeners.add(cb)
  ensureTimer()
  return () => {
    listeners.delete(cb)
    if (!listeners.size) stopTimer()
  }
}

/** 计划任务数占位：待计划任务模块接入 /api/cron/status */
export async function fetchCronCount() {
  if (!USE_MOCK) return request('GET', '/cron/status')
  return 3
}

/** 磁盘与网卡列表：GET /api/overview/devices */
export async function fetchDevices() {
  if (!USE_MOCK) return request('GET', '/overview/devices')
  await delay(60)
  return JSON.parse(JSON.stringify(devices))
}

/** 四项趋势曲线：GET /api/overview/series?metric=&range=&step=&device= */
export async function fetchSeries(metric, params = {}) {
  if (!USE_MOCK) return request('GET', '/overview/series', { metric, ...params })
  await delay(120)
  const step = Number(params.step) || 5
  const range = params.range || 'recent'
  const device = params.device || ''
  const cfg = {
    recent: { points: step === 5 ? 120 : step === 10 ? 120 : 60, stepMs: step * 1000 },
    today: { points: 96, stepMs: 900000 },
    yesterday: { points: 96, stepMs: 900000 },
    '7d': { points: 84, stepMs: 7200000 },
    custom: { points: 72, stepMs: 1800000 }
  }[range] || { points: 120, stepMs: 5000 }

  const base = {
    cpu: [current.cpu],
    mem: [current.memory.percent],
    disk: [current.diskRead, current.diskWrite],
    net: [current.netRecv, current.netSent]
  }[metric] || [0]
  const scale = { cpu: 14, mem: 3, disk: 0.45, net: 1.2 }[metric] || 1
  const offset = device === 'vdb' || device === 'eth0' ? 0.37 : 1
  const now = Date.now()
  const out = []
  for (let i = 0; i < cfg.points; i++) {
    const wave = Math.sin(i / 9 + offset) * 0.45 + Math.sin(i / 3.1 + offset * 2) * 0.2
    const values = base.map((b, idx) => {
      const spike = Math.random() < 0.04 ? Math.random() * scale * 0.8 : 0
      return round(clamp(b * offset + wave * scale * (idx ? 0.7 : 1) + (Math.random() - 0.5) * scale * 0.4 + spike, 0, metric === 'cpu' || metric === 'mem' ? 100 : 999), 2)
    })
    out.push({ ts: now - (cfg.points - 1 - i) * cfg.stepMs, values })
  }
  return out
}

/** 当前四项实时文本：由 metrics 快照格式化 */
export function formatMetricLive(metric, m) {
  if (metric === 'cpu') return `${(m.cpu ?? 0).toFixed(1)}%`
  if (metric === 'mem') return `${(m.memory?.percent ?? 0).toFixed(1)}%`
  if (metric === 'disk') return `读 ${(m.diskRead ?? 0).toFixed(2)} MB/s · 写 ${(m.diskWrite ?? 0).toFixed(2)} MB/s`
  if (metric === 'net') return `下行 ${(m.netRecv ?? 0).toFixed(2)} KB/s · 上行 ${(m.netSent ?? 0).toFixed(2)} KB/s`
  return ''
}
