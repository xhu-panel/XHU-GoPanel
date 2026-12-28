function readTranslate(el) {
  const m = /translate\(\s*([-\d.]+)px\s*,\s*([-\d.]+)px\s*\)/.exec(el.style.transform || '')
  return m ? { x: parseFloat(m[1]), y: parseFloat(m[2]) } : { x: 0, y: 0 }
}

function clamp(v, min, max) {
  return Math.max(min, Math.min(max, v))
}

function applyTransform(el, x, y) {
  el.style.transform = x || y ? `translate(${x}px, ${y}px)` : ''
}

let drag = null

function onMouseMove(e) {
  if (!drag) return
  const dx = drag.base.x + clamp(e.clientX - drag.startX, drag.minX, drag.maxX)
  const dy = drag.base.y + clamp(e.clientY - drag.startY, drag.minY, drag.maxY)
  applyTransform(drag.modal, dx, dy)
}

function onMouseUp() {
  if (!drag) return
  drag = null
  document.body.style.userSelect = ''
  document.removeEventListener('mousemove', onMouseMove)
  document.removeEventListener('mouseup', onMouseUp)
}

function onHeaderMouseDown(e) {
  if (e.button !== 0 || e.target.closest('.ant-modal-close, button, a, input, select, textarea')) return
  const modal = e.currentTarget.closest('.ant-modal')
  if (!modal) return
  const rect = modal.getBoundingClientRect()
  drag = {
    modal,
    startX: e.clientX,
    startY: e.clientY,
    base: readTranslate(modal),
    minX: 120 - rect.right,
    maxX: Math.max(120 - rect.right, window.innerWidth - 120 - rect.left),
    // 垂直方向只保证标题栏可见可抓，允许弹窗下部超出视口（内容区可滚动）
    minY: -rect.top,
    maxY: Math.max(-rect.top, window.innerHeight - 48 - rect.top)
  }
  modal.style.transition = 'none'
  document.body.style.userSelect = 'none'
  document.addEventListener('mousemove', onMouseMove)
  document.addEventListener('mouseup', onMouseUp)
  e.preventDefault()
}

/** 全局安装：自动为所有 Ant Design Vue Modal 的标题栏启用拖动 */
export function installGlobalModalDrag() {
  if (typeof document === 'undefined') return
  const bound = new WeakSet()
  function bindAll() {
    document.querySelectorAll('.ant-modal-header').forEach((header) => {
      if (bound.has(header)) return
      bound.add(header)
      header.addEventListener('mousedown', onHeaderMouseDown)
    })
  }
  new MutationObserver(bindAll).observe(document.body, { childList: true, subtree: true })
  window.addEventListener('resize', () => {
    document.querySelectorAll('.ant-modal').forEach((modal) => {
      if (!modal.style.transform) return
      const rect = modal.getBoundingClientRect()
      const base = readTranslate(modal)
      const shiftX = clamp(0, 120 - rect.right, Math.max(120 - rect.right, window.innerWidth - 120 - rect.left))
      const shiftY = clamp(0, -rect.top, Math.max(-rect.top, window.innerHeight - 48 - rect.top))
      applyTransform(modal, base.x + shiftX, base.y + shiftY)
    })
  })
  bindAll()
}
