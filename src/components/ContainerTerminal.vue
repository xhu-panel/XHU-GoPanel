<template>
  <div class="cterm-wrap">
    <div class="cterm-bar">
      <span class="cterm-status" :class="connected ? 'on' : 'off'">
        <span class="cterm-dot" />{{ connected ? '已连接' : '已断开' }}
      </span>
      <span class="cterm-hint">容器 {{ name }} · 输入 exit 退出 Shell</span>
      <a-button size="small" @click="connect"><template #icon><ReloadOutlined /></template>重连</a-button>
    </div>
    <div ref="hostEl" class="cterm-host" />
  </div>
</template>

<script setup>
import { onMounted, onUnmounted, ref } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { apiUrl, getToken } from '../api/client'

const props = defineProps({
  name: { type: String, required: true }
})

const hostEl = ref(null)
const connected = ref(false)
let term = null
let fitAddon = null
let socket = null
let observer = null
let disposed = false

function closeSocket() {
  connected.value = false
  if (socket) {
    try {
      socket.onopen = null
      socket.onmessage = null
      socket.onerror = null
      socket.onclose = null
      if (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING) socket.close()
    } catch (_) { /* ignore */ }
    socket = null
  }
}

function connect() {
  closeSocket()
  if (disposed || !hostEl.value) return
  if (!term) {
    fitAddon = new FitAddon()
    term = new Terminal({
      fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
      fontSize: 13,
      cursorBlink: true,
      theme: {
        background: '#161E2E',
        foreground: '#E6EDF7',
        cursor: '#4D8DFF',
        cursorAccent: '#161E2E',
        selectionBackground: 'rgba(77, 141, 255, 0.3)'
      }
    })
    term.loadAddon(fitAddon)
    term.open(hostEl.value)
    term.onData((data) => {
      if (socket?.readyState === WebSocket.OPEN) socket.send(new TextEncoder().encode(data))
    })
    term.onResize(({ cols, rows }) => {
      if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: 'resize', cols, rows }))
    })
    observer = new ResizeObserver(() => {
      try { fitAddon?.fit() } catch (_) { /* ignore */ }
    })
    observer.observe(hostEl.value.parentElement || hostEl.value)
  }
  try { fitAddon?.fit() } catch (_) { /* ignore */ }
  term.clear()
  term.writeln(`正在连接容器 ${props.name}…`)

  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  socket = new WebSocket(`${proto}//${window.location.host}${apiUrl('/docker/terminal?name=' + encodeURIComponent(props.name))}`)
  socket.binaryType = 'arraybuffer'
  socket.onopen = () => {
    if (disposed) return
    connected.value = true
    socket.send(JSON.stringify({
      type: 'auth',
      token: getToken(),
      cols: term?.cols ?? 80,
      rows: term?.rows ?? 24
    }))
    nextFit()
  }
  socket.onmessage = (event) => {
    if (disposed) return
    if (typeof event.data === 'string') term?.writeln(event.data)
    else term?.write(new Uint8Array(event.data))
  }
  socket.onerror = () => {
    if (!disposed) term?.writeln('终端连接失败，请确认已登录且 Docker 正常运行。')
  }
  socket.onclose = () => {
    if (!disposed) connected.value = false
  }
  term.focus()
}

function nextFit() {
  requestAnimationFrame(() => {
    try { fitAddon?.fit(); term?.focus() } catch (_) { /* ignore */ }
  })
}

onMounted(connect)
onUnmounted(() => {
  disposed = true
  closeSocket()
  if (observer) observer.disconnect()
  if (term) term.dispose()
  term = null
})
</script>

<style scoped>
.cterm-wrap { border-radius: 8px; overflow: hidden; border: 1px solid var(--p-border); }
.cterm-bar {
  display: flex; align-items: center; gap: 12px; padding: 8px 12px;
  background: var(--p-surface-hover); border-bottom: 1px solid var(--p-border);
  font-size: 12px;
}
.cterm-status { display: inline-flex; align-items: center; gap: 6px; font-weight: 600; }
.cterm-dot { width: 7px; height: 7px; border-radius: 50%; background: currentColor; }
.cterm-status.on { color: var(--p-success); }
.cterm-status.off { color: var(--p-text-secondary); }
.cterm-hint { flex: 1; color: var(--p-text-secondary); }
.cterm-host { height: 420px; padding: 8px; background: #161E2E; }
</style>
