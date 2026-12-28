/** 将 /api/overview/detail 组装为四个圆环的悬停详情区块 */
function num(v, d = 2) {
  return typeof v === 'number' && Number.isFinite(v) ? v.toFixed(d) : '-'
}
function fmtBytes(b) {
  if (typeof b !== 'number' || !Number.isFinite(b)) return '-'
  if (b >= 1024 ** 3) return `${num(b / 1024 ** 3)} GB`
  if (b >= 1024 ** 2) return `${num(b / 1024 ** 2)} MB`
  if (b >= 1024) return `${num(b / 1024, 1)} KB`
  return `${Math.round(b)} B`
}
function fmtPercent(v) {
  return typeof v === 'number' && Number.isFinite(v) ? `${num(v)}%` : '-'
}
function pairCores(cores) {
  const out = []
  for (let i = 0; i < cores.length; i += 2) {
    const a = cores[i]
    const b = cores[i + 1]
    if (b === undefined) {
      out.push({ label: `核心 ${i + 1}`, value: fmtPercent(a) })
    } else {
      out.push({ label: `核心 ${i + 1} / 核心 ${i + 2}`, value: `${fmtPercent(a)} / ${fmtPercent(b)}`, wide: true })
    }
  }
  return out
}
function procSection(title, processes) {
  return processes?.length ? [{ title, cells: [], processes }] : []
}

export function buildGaugeDetails(d) {
  if (!d) return {}
  const cpus = d.cpus || 1
  const load = d.load || { one: 0, five: 0, fifteen: 0 }
  const loadPct = Math.round((load.one / cpus) * 100)
  const cpuPct = Math.round(d.cpuPercent ?? 0)
  const memPct = Math.round(d.memory?.percent ?? 0)
  const diskPct = d.disk?.percent ?? 0
  const m = d.memory || {}
  const k = d.disk || {}
  const inodes = d.inodes || {}
  const buffCache = (m.buffers || 0) + (m.cached || 0)

  const loadSections = [
    {
      title: '基础信息',
      cells: [
        { label: '最近 1 / 5 / 15 分钟平均负载', value: [load.one, load.five, load.fifteen].map((v) => num(v)).join(' / '), wide: true },
        { label: d.procsRunning != null ? '活动进程数 / 总进程数' : '总进程数', value: d.procsRunning != null ? `${d.procsRunning} / ${d.processCount ?? '-'}` : `${d.processCount ?? '-'}`, wide: true },
        { label: '逻辑核心', value: String(cpus) }
      ]
    }
  ]
  if (d.cpuStates?.length) loadSections.push({ title: '更多负载信息', cells: d.cpuStates })
  loadSections.push(...procSection('CPU占用率 top5 的进程信息', d.cpuTop))

  const cpuSections = [
    {
      title: '处理器',
      cells: [
        { label: '型号', value: d.cpuSockets > 0 ? `${d.cpuModel || '-'} * ${d.cpuSockets}` : (d.cpuModel || '-'), wide: true },
        { label: '规格', value: `${d.cpuSockets || '-'} 个物理 CPU，${d.physicalCores ?? '-'} 个物理核心，${cpus} 个逻辑核心`, wide: true },
        { label: '使用率', value: fmtPercent(d.cpuPercent) }
      ]
    }
  ]
  if (d.cpuCores?.length) cpuSections.push({ title: '核心使用率', cells: pairCores(d.cpuCores) })
  cpuSections.push(...procSection('CPU占用率 top5 的进程信息', d.cpuTop))

  const memSections = [
    {
      title: '内存',
      cells: [
        { label: '空闲', value: fmtBytes(m.free) },
        { label: '已用', value: fmtBytes(m.used) },
        { label: '总量', value: fmtBytes(m.total) },
        { label: '共享', value: fmtBytes(m.shared) },
        { label: '可分配', value: fmtBytes(m.available) },
        { label: 'buff/cache', value: fmtBytes(buffCache) }
      ]
    },
    ...procSection('内存使用率 top5 的进程信息', d.memoryTop)
  ]

  const diskSections = [
    {
      title: '当前磁盘',
      cells: [
        { label: '挂载点', value: k.mount || '-', wide: true },
        { label: '设备', value: k.device || '-', wide: true },
        { label: '文件系统', value: k.filesystem || '-' },
        { label: '使用率', value: fmtPercent(diskPct) },
        { label: '共', value: fmtBytes(k.total) },
        { label: '可用', value: fmtBytes(k.free) },
        { label: '已用', value: fmtBytes(k.used) }
      ]
    }
  ]
  if (inodes.total) {
    diskSections.push({
      title: 'Inode',
      cells: [
        { label: '总数', value: Number(inodes.total).toLocaleString() },
        { label: '已用', value: Number(inodes.used ?? 0).toLocaleString() },
        { label: '可用', value: Number(inodes.free ?? 0).toLocaleString() },
        { label: '使用率', value: fmtPercent(((inodes.used ?? 0) / inodes.total) * 100) }
      ]
    })
  }
  if (d.partitions?.length) {
    diskSections.push({
      title: '其他分区',
      cells: d.partitions.map((p) => ({
        label: p.mount,
        value: `${p.filesystem || '-'} · ${fmtBytes(p.used)} / ${fmtBytes(p.total)}`,
        wide: true
      }))
    })
  }

  return {
    '负载状态': { detect: '检测到当前负载', badge: `运行达到${loadPct}%`, sections: loadSections },
    'CPU 使用率': { detect: '检测到当前CPU使用率', badge: `占用${cpuPct}%`, sections: cpuSections },
    '内存使用率': { detect: '检测到当前内存', badge: `占用${memPct}%`, sections: memSections },
    '磁盘使用率': { detect: '检测到当前磁盘', badge: `容量占用${num(diskPct)}%`, sections: diskSections }
  }
}
