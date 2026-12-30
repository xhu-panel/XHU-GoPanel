<template>
  <div class="term-layout" :class="{ 'term-fs': fullscreen }">
    <aside
      class="term-side"
      :class="{ 'is-collapsed': !expanded }"
      @mouseenter="onSideEnter"
      @mouseleave="onSideLeave"
    >
      <div class="term-side-head">
        <span v-if="expanded" class="term-side-title">服务器列表</span>
        <span class="term-side-tools">
          <a-dropdown trigger="click" placement="bottomLeft" :get-popup-container="getPopupContainer">
            <a class="panel-link" aria-label="添加"><PlusOutlined /></a>
            <template #overlay>
              <a-menu>
                <a-menu-item key="local" @click="addLocalSession"><DesktopOutlined /> 本机</a-menu-item>
                <a-menu-item key="ssh" @click="openHostModal()"><ApiOutlined /> SSH</a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
          <a-tooltip :title="sideVisible ? '收起' : '展开'">
            <a class="panel-link" aria-label="展开/收起" @click="toggleSide">
              <LeftOutlined v-if="sideVisible" />
              <RightOutlined v-else />
            </a>
          </a-tooltip>
        </span>
      </div>
      <div v-if="expanded" class="term-side-body">
        <div
          class="term-host-item"
          :class="{ on: isLocalActive }"
          title="本机终端"
          @click="activateLocal"
        >
          <DesktopOutlined />
          <span>本机终端</span>
        </div>
        <div
          v-for="h in hosts"
          :key="h.id"
          class="term-host-item"
          :class="{ on: current?.hostId === h.id }"
          :title="`${h.name} ${h.username}@${h.host}:${h.port}`"
          @click="openSavedHost(h)"
        >
          <ApiOutlined />
          <div class="term-host-meta">
            <div class="term-host-title">
              <b>{{ h.name }}</b>
              <div class="term-host-actions">
                <a-tooltip title="打开">
                  <a class="panel-link" @click.stop="openSavedHost(h)"><ExportOutlined /></a>
                </a-tooltip>
                <a-tooltip title="编辑">
                  <a class="panel-link" @click.stop="openHostModal(h)"><EditOutlined /></a>
                </a-tooltip>
                <a-tooltip title="删除">
                  <a class="panel-link danger" @click.stop="removeHost(h)"><DeleteOutlined /></a>
                </a-tooltip>
              </div>
            </div>
            <span class="term-host-addr">{{ h.username }}@{{ h.host }}:{{ h.port }}</span>
          </div>
        </div>
        <div v-if="!hosts.length" class="term-side-empty">还没有保存的 SSH 连接</div>
      </div>
    </aside>

    <div class="term-main">
      <div class="panel-toolbar term-tabs-bar">
        <a-tabs
          v-model:activeKey="activeKey"
          size="small"
          type="editable-card"
          hide-add
          @edit="onTabEdit"
        >
          <a-tab-pane v-for="s in sessions" :key="s.id">
            <template #tab>
              <a-dropdown trigger="contextmenu" :get-popup-container="getPopupContainer">
                <span class="term-tab-label" @contextmenu.prevent>{{ s.name }}</span>
                <template #overlay>
                  <a-menu>
                    <a-menu-item key="duplicate" @click="duplicateSession(s)">复制会话</a-menu-item>
                  </a-menu>
                </template>
              </a-dropdown>
            </template>
          </a-tab-pane>
        </a-tabs>
      </div>

      <div class="term-host" :style="termStyle">
        <div class="term-float">
          <a-tooltip title="快捷键与命令说明">
            <a-button size="small" aria-label="快捷键与命令说明" @click="openHelp('keys')">
              <QuestionCircleOutlined />
            </a-button>
          </a-tooltip>
          <a-tooltip title="常用命令">
            <a-button size="small" aria-label="常用命令" @click="commandsOpen = true">
              <CodeOutlined />
            </a-button>
          </a-tooltip>
          <a-tooltip title="记录">
            <a-button size="small" aria-label="记录" @click="loadRecordings">
              <FileTextOutlined />
            </a-button>
          </a-tooltip>
          <a-popover trigger="click" placement="bottomRight" :z-index="1100" :get-popup-container="getPopupContainer">
            <template #content>
              <div class="term-look">
                <div class="term-look-label">主题</div>
                <div class="term-look-themes">
                  <button
                    v-for="t in themes"
                    :key="t.id"
                    type="button"
                    class="term-look-swatch"
                    :class="{ on: look.theme === t.id }"
                    :style="swatchStyle(t)"
                    @click="chooseTheme(t.id)"
                  >{{ t.name }}</button>
                </div>
                <label class="term-look-row">
                  背景颜色
                  <input type="color" :value="hexBg" aria-label="背景颜色" @input="setCustomColor('background', $event)" />
                </label>
                <label class="term-look-row">
                  文字颜色
                  <input type="color" :value="hexFg" aria-label="文字颜色" @input="setCustomColor('foreground', $event)" />
                </label>
                <label class="term-look-row">
                  文字大小
                  <a-input-number v-model:value="look.fontSize" size="small" :min="12" :max="24" aria-label="文字大小" @change="saveLook" />
                </label>
              </div>
            </template>
            <a-tooltip title="外观">
              <a-button size="small" aria-label="外观"><BgColorsOutlined /></a-button>
            </a-tooltip>
          </a-popover>
          <a-tooltip :title="fullscreen ? '退出全屏' : '全屏'">
            <a-button size="small" :aria-label="fullscreen ? '退出全屏' : '全屏'" @click="fullscreen = !fullscreen">
              <FullscreenExitOutlined v-if="fullscreen" />
              <FullscreenOutlined v-else />
            </a-button>
          </a-tooltip>
        </div>
        <div ref="hostEl" class="term-screen" tabindex="0"></div>
        <div v-if="suggestions.length" class="term-suggest">
          <button
            v-for="cmd in suggestions"
            :key="cmd"
            type="button"
            class="term-suggest-item"
            @mousedown.prevent="completeCommand(cmd)"
          >{{ cmd }}</button>
          <div class="term-suggest-hint">Ctrl+Space 补全第一条，点击某一条也可补全。Tab 仍交给系统补全。</div>
        </div>
      </div>
    </div>

    <a-modal
      v-model:open="hostModalOpen"
      title="SSH 连接"
      width="560px"
      wrap-class-name="panel-modal term-modal"
      :confirm-loading="hostSaving"
      ok-text="连接"
      @ok="submitHost"
    >
      <a-form class="panel-form" :colon="false" :label-col="{ style: { width: '110px' } }">
        <a-form-item label="显示名称">
          <a-input v-model:value="hostForm.name" placeholder="root@example.com" />
        </a-form-item>
        <a-form-item label="主机地址">
          <a-input v-model:value="hostForm.host" placeholder="IP 或域名" @blur="readFingerprint" />
        </a-form-item>
        <a-form-item label="端口">
          <a-input-number v-model:value="hostForm.port" :min="1" :max="65535" />
        </a-form-item>
        <a-form-item label="用户名">
          <a-input v-model:value="hostForm.username" />
        </a-form-item>
        <a-form-item label="认证方式">
          <a-radio-group v-model:value="hostForm.auth">
            <a-radio value="password">密码</a-radio>
            <a-radio value="key">私钥</a-radio>
          </a-radio-group>
        </a-form-item>
        <a-form-item :label="hostForm.auth === 'key' ? '私钥' : '密码'">
          <a-textarea
            v-if="hostForm.auth === 'key'"
            v-model:value="hostForm.secret"
            :rows="5"
            placeholder="保存后再次编辑可留空以保留原私钥"
          />
          <a-input-password
            v-else
            v-model:value="hostForm.secret"
            placeholder="保存后再次编辑可留空以保留原密码"
          />
        </a-form-item>
        <a-form-item v-if="hostForm.auth === 'key'" label="密钥口令">
          <a-input-password v-model:value="hostForm.passphrase" placeholder="加密私钥时填写" />
        </a-form-item>
        <a-form-item label="主机指纹">
          <div class="term-form-inline">
            <a-input v-model:value="hostForm.fingerprint" placeholder="SHA256:..." />
            <a-button :loading="probing" @click="readFingerprint">读取指纹</a-button>
          </div>
        </a-form-item>
        <a-form-item label="备注">
          <a-input v-model:value="hostForm.remark" />
        </a-form-item>
        <a-form-item label="保存连接">
          <a-switch v-model:checked="hostForm.save" />
        </a-form-item>
        <a-form-item label="记录输出">
          <a-switch v-model:checked="hostForm.record" />
          <div class="panel-help">默认保存这次会话的屏幕输出，可在上方「记录」里回看。关闭后这次会话不保存。</div>
        </a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="commandsOpen" title="常用命令" width="520" wrap-class-name="panel-modal term-modal" :footer="null">
      <div class="term-command-page">
        <div class="toolbar">
          <a-input v-model:value="newCommand" size="small" placeholder="输入要保存的命令" @press-enter="addCommand" />
          <a-button size="small" type="primary" @click="addCommand"><PlusOutlined /> 添加</a-button>
          <a-button size="small" @click="importCommands"><UploadOutlined /> 导入</a-button>
          <a-button size="small" :disabled="!commands.length" @click="exportCommands"><DownloadOutlined /> 导出</a-button>
          <a-button size="small" @click="openHelp('commands')"><QuestionCircleOutlined /> 说明</a-button>
        </div>
        <div class="panel-help">点击一条命令会发送到当前终端并执行。在终端里输入时，匹配的常用命令会浮出来，按 Ctrl+Space 补全，Tab 仍由 Linux 自己补全。</div>
        <div v-if="commands.length" class="term-command-list">
          <div v-for="cmd in commands" :key="cmd" class="term-command-row" @click="runCommand(cmd)">
            <span>{{ cmd }}</span>
            <a-tooltip title="删除">
              <a class="panel-link danger" @click.stop="removeCommand(cmd)"><DeleteOutlined /></a>
            </a-tooltip>
          </div>
        </div>
        <a-empty v-else description="还没有常用命令" />
      </div>
    </a-modal>

    <a-modal v-model:open="recordsOpen" title="终端记录" width="520" wrap-class-name="panel-modal term-modal" :footer="null">
      <div v-if="records.length" class="term-records">
        <div v-for="r in records" :key="r.id" class="term-record">
          <b>{{ r.name }}</b>
          <span>{{ r.at ? new Date(r.at).toLocaleString() : '' }}</span>
          <pre>{{ decodeRecord(r) }}</pre>
        </div>
      </div>
      <a-empty v-else description="暂无记录" />
    </a-modal>

    <a-modal v-model:open="helpOpen" title="终端快捷键与常用命令说明" width="780px" wrap-class-name="panel-modal term-modal" :footer="null">
      <a-tabs v-model:activeKey="helpTab" size="small">
        <a-tab-pane key="keys" tab="快捷键">
          <div v-for="g in shortcutGroups" :key="g.title" class="term-help-group">
            <div class="term-help-title">{{ g.title }}</div>
            <div class="term-help-note">{{ g.note }}</div>
            <div class="term-help-table">
              <div class="term-help-head"><span>按键</span><span>功能</span><span>说明</span></div>
              <div v-for="row in g.rows" :key="row[0]" class="term-help-row">
                <span><kbd>{{ row[0] }}</kbd></span>
                <span>{{ row[1] }}</span>
                <span>{{ row[2] }}</span>
              </div>
            </div>
          </div>
        </a-tab-pane>
        <a-tab-pane key="commands" tab="常用命令">
          <div class="term-help-group">
            <div class="term-help-title">怎么用「常用命令」</div>
            <ul class="term-help-list">
              <li>点右上角 <code>&lt;/&gt;</code> 打开列表，<b>点击任意一条</b>即发送到当前终端执行。</li>
              <li>在终端输入命令前缀时，匹配的常用命令会浮出候选（最多 8 条）；按 <kbd>Ctrl+Space</kbd> 补全第一条，或点击某一条补全。</li>
              <li><kbd>Tab</kbd> 仍交给 Linux 系统做文件名 / 命令补全，不用来补全常用命令。</li>
              <li>可自行添加 / 删除命令；导入支持 JSON 数组、<code>{"commands": [...]}</code> 或每行一条（<code>#</code> 开头为注释），导出为 <code>常用命令.json</code>。</li>
              <li>命令列表保存在当前浏览器本地存储中，换浏览器或设备需重新导入。</li>
            </ul>
          </div>
          <div v-for="g in commandGroups" :key="g.title" class="term-help-group">
            <div class="term-help-title">{{ g.title }}</div>
            <div class="term-help-table cols-2">
              <div class="term-help-head"><span>命令</span><span>作用与典型用途</span></div>
              <div v-for="row in g.rows" :key="row[0]" class="term-help-row">
                <span><code>{{ row[0] }}</code></span>
                <span>{{ row[1] }}</span>
              </div>
            </div>
          </div>
        </a-tab-pane>
      </a-tabs>
    </a-modal>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  ApiOutlined, BgColorsOutlined, CodeOutlined, DeleteOutlined, DesktopOutlined,
  DownloadOutlined, EditOutlined, ExportOutlined, FileTextOutlined, FullscreenExitOutlined,
  FullscreenOutlined, LeftOutlined, PlusOutlined, QuestionCircleOutlined,
  RightOutlined, UploadOutlined
} from '@ant-design/icons-vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { apiUrl, getToken } from '../../api/client'
import {
  deleteTerminalHost, fetchTerminalHosts, fetchTerminalRecordings,
  probeSSHHost, saveTerminalHost
} from '../../api/terminal'

const STORAGE_COMMANDS = 'panel-terminal-commands'
const STORAGE_SIDE = 'panel-terminal-side'
const STORAGE_LOOK = 'panel-terminal-look'

const defaultCommands = [
  'df -h', 'free -h', 'uptime', 'uname -a', 'cat /etc/os-release', 'ip a',
  'ss -lntup', 'ps aux --sort=-%mem | head -n 20',
  'du -xh --max-depth=1 / | sort -h', 'last -n 20',
  'journalctl -n 80 --no-pager', 'systemctl --failed --no-pager', 'docker ps -a'
]

const shortcutGroups = [
  {
    title: '面板快捷键',
    note: '在终端区域内按以下按键生效，不占用 Shell 原生快捷键。',
    rows: [
      ['Alt + N', '新建本机终端', '打开一个新的本机 bash 标签页（也可用左侧「+ → 本机」）'],
      ['Alt + W', '关闭当前标签', '关闭当前会话标签（也可用标签右侧 ×）'],
      ['Alt + 1 ~ 9', '切换标签', '切换到第 N 个会话标签；Alt + 0 切换到最后一个'],
      ['Alt + F', '全屏切换', '进入 / 退出终端全屏模式'],
      ['Alt + H / F1', '打开说明', '打开当前这份快捷键与常用命令说明'],
      ['Ctrl + Space', '常用命令补全', '候选浮出时补全第一条；无候选时不拦截'],
      ['Ctrl + Shift + C / V', '复制 / 粘贴', 'xterm 剪贴板快捷键；Shift + Insert 也可粘贴'],
      ['右键点击标签', '复制会话', '复制当前标签的会话配置并打开新标签']
    ]
  },
  {
    title: '终端 / Shell 常用按键',
    note: '由 xterm 与 Linux Shell（bash）提供，SSH 远程会话同样适用。',
    rows: [
      ['Tab', '系统补全', '补全命令与文件路径'],
      ['Ctrl + C', '中断当前命令', '发送 SIGINT，不会关闭终端'],
      ['Ctrl + D', '退出 / EOF', '在空行时退出当前 Shell 或 SSH 连接'],
      ['Ctrl + L', '清屏', '清空屏幕，保留当前已输入内容'],
      ['Ctrl + A / E', '行首 / 行尾', '把光标移到当前输入行开头或结尾'],
      ['Ctrl + U / K', '删到行首 / 行尾', '快速清空光标一侧的输入'],
      ['Ctrl + W', '删除前一个单词', '按空格分词向前删除'],
      ['Ctrl + R', '搜索历史命令', '反向增量搜索历史，回车执行'],
      ['Ctrl + Z', '挂起任务', '暂停当前进程，可用 fg / bg 恢复']
    ]
  }
]

const commandGroups = [
  {
    title: '系统信息（预置）',
    rows: [
      ['df -h', '查看各磁盘分区容量、已用 / 可用空间与挂载点（-h 人类可读单位）'],
      ['free -h', '查看物理内存与 swap 的总量、已用和缓存情况'],
      ['uptime', '查看系统运行时长、登录用户数与 1 / 5 / 15 分钟平均负载'],
      ['uname -a', '查看内核版本、主机名、系统架构等完整信息'],
      ['cat /etc/os-release', '查看发行版名称与版本号（Debian / Ubuntu / AnduinOS 等）']
    ]
  },
  {
    title: '网络与服务（预置）',
    rows: [
      ['ip a', '查看所有网卡、MAC 与 IPv4 / IPv6 地址'],
      ['ss -lntup', '列出所有监听中的 TCP / UDP 端口及对应进程（替代 netstat）'],
      ['systemctl --failed --no-pager', '列出启动失败的系统服务，便于排查异常（不分页）']
    ]
  },
  {
    title: '进程与性能（预置）',
    rows: [
      ['ps aux --sort=-%mem | head -n 20', '按内存占用从高到低列出前 20 个进程，定位吃内存的程序']
    ]
  },
  {
    title: '日志与登录（预置）',
    rows: [
      ['last -n 20', '查看最近 20 次登录记录（用户、来源 IP、登录时间）'],
      ['journalctl -n 80 --no-pager', '查看 systemd 最近 80 条日志，排查系统/服务问题']
    ]
  },
  {
    title: '磁盘占用与容器（预置）',
    rows: [
      ['du -xh --max-depth=1 / | sort -h', '统计根目录下各一级子目录占用并从小到大排序（-x 不跨文件系统）'],
      ['docker ps -a', '列出所有 Docker 容器（包含已停止的），查看状态与端口映射']
    ]
  },
  {
    title: '可按需添加的常用命令',
    rows: [
      ['top', '实时查看 CPU / 内存占用与进程动态（q 退出）'],
      ['tail -n 100 -f /var/log/syslog', '实时跟踪系统日志末尾 100 行（Ctrl+C 停止）'],
      ['nginx -t', '检查 Nginx 配置文件语法是否正确'],
      ['systemctl status <服务名>', '查看某个服务的运行状态与最近日志'],
      ['docker logs -f <容器名>', '实时查看指定容器的输出日志'],
      ['curl -I https://example.com', '只请求 HTTP 响应头，快速检查站点可达性']
    ]
  }
]

const themes = [
  { id: 'classic', name: '原先', background: '#152033', foreground: '#e7eef7' },
  { id: 'panel', name: '跟随页面' },
  { id: 'dark', name: '深色', background: '#1e1e1e', foreground: '#d4d4d4' },
  { id: 'light', name: '浅色', background: '#f5f5f5', foreground: '#1f1f1f' },
  { id: 'solarized', name: 'Solarized', background: '#002b36', foreground: '#839496' },
  { id: 'monokai', name: 'Monokai', background: '#272822', foreground: '#f8f8f2' },
  { id: 'dracula', name: 'Dracula', background: '#282a36', foreground: '#f8f8f2' },
  { id: 'green', name: '绿屏', background: '#0c0c0c', foreground: '#33ff66' }
]

const getPopupContainer = () => document.body
const hostEl = ref(null)
const hosts = ref([])
const sessions = ref([])
const activeKey = ref('')
const sideVisible = ref(localStorage.getItem(STORAGE_SIDE) !== '0')
const sideHover = ref(false)
const fullscreen = ref(false)
const commandsOpen = ref(false)
const recordsOpen = ref(false)
const helpOpen = ref(false)
const helpTab = ref('keys')
const hostModalOpen = ref(false)
const hostSaving = ref(false)
const probing = ref(false)
const commands = ref([...defaultCommands])
const newCommand = ref('')
const records = ref([])
const suggestions = ref([])
const recentLine = ref('')
const look = reactive({ theme: 'panel', background: '#152033', foreground: '#e7eef7', fontSize: 14 })
const pageColors = reactive({ background: '#f0f2f5', foreground: '#1f1f1f' })

const emptyHostForm = () => ({
  id: 0, name: '', host: '', port: 22, username: 'root', auth: 'password',
  secret: '', passphrase: '', fingerprint: '', remark: '', save: true, record: true
})
const hostForm = reactive(emptyHostForm())

let term = null
let fitAddon = null
let socket = null
let generation = 0
let keyHandler = null
let resizeObserver = null
let themeObserver = null

const current = computed(() => sessions.value.find((s) => s.id === activeKey.value) || null)
const isLocalActive = computed(() => current.value?.kind === 'local' && !current.value?.hostId)
const expanded = computed(() => sideVisible.value || sideHover.value)

const termColors = computed(() => {
  if (look.theme === 'panel') {
    return { background: toHex(pageColors.background), foreground: toHex(pageColors.foreground), fontSize: look.fontSize }
  }
  return { background: look.background, foreground: look.foreground, fontSize: look.fontSize }
})
const termStyle = computed(() => ({
  background: termColors.value.background,
  color: termColors.value.foreground
}))
const hexBg = computed(() => toHex(termColors.value.background))
const hexFg = computed(() => toHex(termColors.value.foreground))

function toHex(value) {
  const m = String(value || '').match(/rgba?\(\s*(\d+)[,\s]+(\d+)[,\s]+(\d+)/i)
  if (m) return '#' + [m[1], m[2], m[3]].map((v) => Number(v).toString(16).padStart(2, '0')).join('')
  const str = String(value || '').trim()
  if (/^#[0-9a-f]{8}$/i.test(str)) return str.slice(0, 7)
  return /^#[0-9a-f]{6}$/i.test(str) ? str : '#000000'
}

function swatchStyle(t) {
  return t.background && t.foreground
    ? { background: t.background, color: t.foreground }
    : { background: pageColors.background, color: pageColors.foreground }
}

function readPageColors() {
  const root = getComputedStyle(document.documentElement)
  pageColors.background = root.getPropertyValue('--p-content').trim() || '#f0f2f5'
  pageColors.foreground = root.getPropertyValue('--p-text').trim() || '#1f1f1f'
}

function restoreLook() {
  try {
    const saved = JSON.parse(localStorage.getItem(STORAGE_LOOK) || 'null')
    if (saved && typeof saved === 'object') {
      if (typeof saved.theme === 'string' && (saved.theme === 'custom' || themes.some((t) => t.id === saved.theme))) look.theme = saved.theme
      if (typeof saved.background === 'string' && /^#[0-9a-f]{6}$/i.test(saved.background)) look.background = saved.background
      if (typeof saved.foreground === 'string' && /^#[0-9a-f]{6}$/i.test(saved.foreground)) look.foreground = saved.foreground
      if (typeof saved.fontSize === 'number' && saved.fontSize >= 12 && saved.fontSize <= 24) look.fontSize = Math.round(saved.fontSize)
    }
  } catch { /* ignore */ }
}

function saveLook() {
  localStorage.setItem(STORAGE_LOOK, JSON.stringify({ ...look }))
  applyLook()
}

function chooseTheme(id) {
  look.theme = id
  const t = themes.find((x) => x.id === id)
  if (t?.background && t?.foreground) {
    look.background = t.background
    look.foreground = t.foreground
  }
  saveLook()
}

function setCustomColor(field, event) {
  const value = event.target.value
  if (!/^#[0-9a-f]{6}$/i.test(value)) return
  look.theme = 'custom'
  look[field] = value
  saveLook()
}

function applyLook() {
  if (!term) return
  const c = termColors.value
  term.options.fontSize = c.fontSize
  term.options.theme = {
    background: c.background,
    foreground: c.foreground,
    cursor: '#1677ff',
    cursorAccent: c.background,
    selectionBackground: 'rgba(22, 119, 255, 0.28)'
  }
  nextTick(() => fitAddon?.fit())
}

function onSideEnter() { sideHover.value = true }
function onSideLeave() { sideHover.value = false }
function toggleSide() {
  sideVisible.value = !sideVisible.value
  localStorage.setItem(STORAGE_SIDE, sideVisible.value ? '1' : '0')
}
function openHelp(tab = 'keys') {
  helpTab.value = tab
  helpOpen.value = true
}

function makeSession(opts) {
  return { id: String(Date.now()) + Math.random().toString(36).slice(2, 6), ...opts }
}

function addLocalSession() {
  const s = makeSession({ name: '本机', kind: 'local', record: true })
  sessions.value.push(s)
  activeKey.value = s.id
}

function activateLocal() {
  const local = sessions.value.find((s) => s.kind === 'local')
  if (local) { activeKey.value = local.id; return }
  addLocalSession()
}

function openSavedHost(h) {
  const found = sessions.value.find((s) => s.kind === 'ssh' && s.hostId === h.id)
  if (found) { activeKey.value = found.id; return }
  const s = makeSession({ name: h.name, kind: 'ssh', hostId: h.id, record: true })
  sessions.value.push(s)
  activeKey.value = s.id
}

function duplicateSession(s) {
  const copy = makeSession({ ...s, name: `${s.name} 副本`, ssh: s.ssh ? { ...s.ssh } : undefined })
  sessions.value.push(copy)
  activeKey.value = copy.id
}

function onTabEdit(target, action) {
  if (action !== 'remove') return
  const idx = sessions.value.findIndex((s) => s.id === target)
  if (idx < 0) return
  sessions.value.splice(idx, 1)
  if (activeKey.value === target) {
    activeKey.value = sessions.value[Math.max(0, idx - 1)]?.id || ''
  }
}

function closeWebSocket() {
  generation++
  if (keyHandler && hostEl.value) {
    hostEl.value.removeEventListener('keydown', keyHandler, true)
    keyHandler = null
  }
  if (socket) {
    socket.onclose = null
    socket.onerror = null
    socket.onmessage = null
    if (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING) socket.close()
    socket = null
  }
  term?.dispose()
  term = null
  fitAddon = null
}

function connectTerm() {
  closeWebSocket()
  const el = hostEl.value
  const sess = current.value
  if (!el || !sess) return
  const gen = generation
  const c = termColors.value
  fitAddon = new FitAddon()
  term = new Terminal({
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    fontSize: c.fontSize,
    cursorBlink: true,
    theme: {
      background: c.background,
      foreground: c.foreground,
      cursor: '#1677ff',
      cursorAccent: c.background,
      selectionBackground: 'rgba(22, 119, 255, 0.28)'
    }
  })
  term.loadAddon(fitAddon)
  term.open(el)
  fitAddon.fit()
  recentLine.value = ''
  suggestions.value = []

  keyHandler = (e) => {
    if (e.key === 'Tab') {
      e.preventDefault()
      e.stopPropagation()
      return
    }
    if (e.key === 'F1') {
      e.preventDefault()
      e.stopPropagation()
      openHelp('keys')
      return
    }
    if (e.altKey && !e.ctrlKey && !e.metaKey) {
      const k = e.key.toLowerCase()
      let handled = true
      if (k === 'n') addLocalSession()
      else if (k === 'w') onTabEdit(activeKey.value, 'remove')
      else if (k === 'f') fullscreen.value = !fullscreen.value
      else if (k === 'h') openHelp('keys')
      else if (/^\d$/.test(e.key)) {
        const idx = e.key === '0' ? sessions.value.length - 1 : Number(e.key) - 1
        if (idx >= 0 && idx < sessions.value.length) activeKey.value = sessions.value[idx].id
      } else handled = false
      if (handled) {
        e.preventDefault()
        e.stopPropagation()
      }
    }
  }
  el.addEventListener('keydown', keyHandler, true)
  term.attachCustomKeyEventHandler((e) => {
    if (e.type === 'keydown' && e.ctrlKey && !e.altKey && !e.metaKey && !e.shiftKey && e.code === 'Space' && suggestions.value.length) {
      completeCommand()
      return false
    }
    return true
  })

  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  socket = new WebSocket(`${proto}//${window.location.host}${apiUrl('/terminal')}`)
  socket.binaryType = 'arraybuffer'
  socket.onopen = () => {
    if (gen !== generation) return
    const payload = {
      type: 'auth', token: getToken(),
      cols: term?.cols ?? 80, rows: term?.rows ?? 24,
      record: !!sess.record
    }
    if (sess.kind === 'ssh') {
      payload.ssh = sess.hostId ? { host_id: sess.hostId } : (sess.ssh || {})
    }
    socket?.send(JSON.stringify(payload))
    nextTick(() => { fitAddon?.fit(); term?.focus() })
  }
  socket.onmessage = (event) => {
    if (gen !== generation) return
    if (typeof event.data === 'string') {
      if (event.data === 'recording_saved' || event.data === 'recording_failed') return
      term?.writeln(event.data)
    } else {
      term?.write(new Uint8Array(event.data))
    }
  }
  socket.onerror = () => {
    if (gen === generation) term?.writeln('终端连接失败，请确认已登录。')
  }
  socket.onclose = () => {
    if (gen === generation) term?.writeln('连接已关闭')
  }
  term.onData((data) => {
    updateRecentLine(data)
    if (socket?.readyState === WebSocket.OPEN) socket.send(new TextEncoder().encode(data))
  })
  term.onResize(({ cols, rows }) => {
    if (socket?.readyState === WebSocket.OPEN) socket.send(JSON.stringify({ type: 'resize', cols, rows }))
  })
  nextTick(() => term?.focus())
}

function currentLastWord() {
  return recentLine.value.match(/\S*$/)?.[0] || ''
}

function updateRecentLine(data) {
  for (const ch of data) {
    const code = ch.charCodeAt(0)
    if (ch === '\r' || ch === '\n' || code === 3 || code === 21) recentLine.value = ''
    else if (code === 127 || code === 8) recentLine.value = recentLine.value.slice(0, -1)
    else if (code === 23) recentLine.value = recentLine.value.replace(/\S*\s*$/, '')
    else if (code >= 32) recentLine.value += ch
  }
  const last = currentLastWord().toLowerCase()
  if (!last) { suggestions.value = []; return }
  suggestions.value = commands.value.filter((c) => c.toLowerCase().startsWith(last) && c !== last).slice(0, 8)
}

function completeCommand(cmd) {
  if (!cmd || socket?.readyState !== WebSocket.OPEN) return false
  const last = currentLastWord()
  const send = last && cmd.startsWith(last) ? cmd.slice(last.length) : '\x7f'.repeat(last.length) + cmd
  if (!send) return false
  socket.send(new TextEncoder().encode(send))
  recentLine.value = recentLine.value.slice(0, recentLine.value.length - last.length) + cmd
  suggestions.value = []
  return true
}

function runCommand(cmd) {
  const text = String(cmd || '').trim()
  if (!text) return
  if (socket?.readyState !== WebSocket.OPEN) { message.warning('终端未连接'); return }
  socket.send(new TextEncoder().encode(`${text}\r`))
  recentLine.value = ''
  suggestions.value = []
  nextTick(() => { fitAddon?.fit(); term?.focus() })
}

function restoreCommands() {
  try {
    const raw = localStorage.getItem(STORAGE_COMMANDS)
    const parsed = raw ? JSON.parse(raw) : null
    let list = null
    if (Array.isArray(parsed)) list = parsed
    else if (parsed && Array.isArray(parsed.commands)) list = parsed.commands
    if (list) {
      const clean = list.filter((x) => typeof x === 'string' && x.trim() !== '').map((x) => x.trim())
      if (clean.length) commands.value = clean
    }
  } catch { /* ignore */ }
}

function persistCommands() {
  localStorage.setItem(STORAGE_COMMANDS, JSON.stringify(commands.value))
}

function addCommand() {
  const cmd = newCommand.value.trim()
  if (!cmd) return
  if (!commands.value.includes(cmd)) {
    commands.value.push(cmd)
    persistCommands()
    newCommand.value = ''
  } else {
    message.info('这条命令已经在列表里')
  }
}

function removeCommand(cmd) {
  commands.value = commands.value.filter((x) => x !== cmd)
  persistCommands()
}

function parseCommandText(text) {
  const trimmed = text.trim()
  if (trimmed.startsWith('[') || trimmed.startsWith('{')) {
    const parsed = JSON.parse(trimmed)
    const list = Array.isArray(parsed) ? parsed : (parsed && typeof parsed === 'object' && 'commands' in parsed ? parsed.commands : null)
    if (!Array.isArray(list)) throw new Error('format')
    return list.filter((x) => typeof x === 'string' && x.trim() !== '').map((x) => x.trim())
  }
  return trimmed.split(/\r?\n/).map((x) => x.trim()).filter((x) => x && !x.startsWith('#'))
}

function importCommands() {
  const input = document.createElement('input')
  input.type = 'file'
  input.accept = '.json,.txt,application/json,text/plain'
  input.onchange = async () => {
    const file = input.files?.[0]
    if (!file) return
    try {
      const list = parseCommandText(await file.text())
      if (!list.length) { message.error('文件里没有命令'); return }
      let added = 0
      for (const cmd of list) {
        if (!commands.value.includes(cmd)) { commands.value.push(cmd); added++ }
      }
      persistCommands()
      message.success(added ? `已导入 ${added} 条` : '这些命令都已经在列表里')
    } catch {
      message.error('无法读取这个文件，请使用 JSON 数组或每行一条命令')
    }
  }
  input.click()
}

function exportCommands() {
  const blob = new Blob([JSON.stringify(commands.value, null, 2) + '\n'], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = '常用命令.json'
  a.click()
  URL.revokeObjectURL(url)
}

function decodeRecord(r) {
  let text = ''
  if (typeof r.output === 'string') {
    try {
      const bin = atob(r.output)
      text = new TextDecoder().decode(Uint8Array.from(bin, (c) => c.charCodeAt(0)))
    } catch { text = r.output }
  } else if (Array.isArray(r.output)) {
    text = new TextDecoder().decode(Uint8Array.from(r.output))
  }
  let clean = ''
  for (let i = 0; i < text.length; i++) {
    const code = text.charCodeAt(i)
    if (code === 27 && text[i + 1] === '[') {
      i += 2
      while (i < text.length && text.charCodeAt(i) < 64) i++
      continue
    }
    if (code === 27 && text[i + 1] === ']') {
      i += 2
      while (i < text.length && text.charCodeAt(i) !== 7) i++
      continue
    }
    if (code === 7 || (code < 32 && code !== 10 && code !== 13 && code !== 9)) continue
    clean += text[i]
  }
  return clean
}

async function refreshRecordings() {
  try { records.value = await fetchTerminalRecordings() } catch { records.value = [] }
}

async function loadRecordings() {
  if (socket?.readyState === WebSocket.OPEN) {
    await new Promise((resolve) => {
      const timer = setTimeout(resolve, 1500)
      const prev = socket.onmessage
      socket.onmessage = (event) => {
        if (typeof event.data === 'string' && (event.data === 'recording_saved' || event.data === 'recording_failed')) {
          clearTimeout(timer)
          socket.onmessage = prev
          resolve()
          return
        }
        prev?.(event)
      }
      socket.send(JSON.stringify({ type: 'flush' }))
    })
  }
  await refreshRecordings()
  recordsOpen.value = true
}

async function loadHosts() {
  try { hosts.value = await fetchTerminalHosts() } catch { hosts.value = [] }
}

function openHostModal(h) {
  Object.assign(hostForm, emptyHostForm())
  if (h) {
    Object.assign(hostForm, {
      id: h.id, name: h.name, host: h.host, port: h.port, username: h.username,
      auth: h.auth || 'password', secret: '', passphrase: '',
      fingerprint: h.fingerprint || '', remark: h.remark || '', save: true, record: true
    })
  }
  hostModalOpen.value = true
}

async function readFingerprint() {
  const host = hostForm.host.trim()
  if (!host) return
  probing.value = true
  try {
    const data = await probeSSHHost(host, hostForm.port || 22)
    hostForm.fingerprint = data?.fingerprint || ''
    message.success('已读取主机指纹')
  } catch (e) {
    message.error(e.message || '读取指纹失败')
  } finally {
    probing.value = false
  }
}

async function submitHost() {
  if (!hostForm.host.trim() || !hostForm.username.trim()) {
    message.error('请填写主机地址和用户名')
    return
  }
  if (!hostForm.id && !hostForm.secret.trim()) {
    message.error(hostForm.auth === 'key' ? '请填写私钥' : '请填写密码')
    return
  }
  hostSaving.value = true
  try {
    if (!hostForm.fingerprint) await readFingerprint()
    let hostId = hostForm.id || undefined
    if (hostForm.save) {
      const saved = await saveTerminalHost({
        id: hostForm.id || undefined,
        name: hostForm.name.trim() || `${hostForm.username}@${hostForm.host}`,
        host: hostForm.host.trim(), port: hostForm.port || 22,
        username: hostForm.username.trim(), auth: hostForm.auth,
        secret: hostForm.secret, passphrase: hostForm.passphrase,
        fingerprint: hostForm.fingerprint, remark: hostForm.remark
      })
      hostId = saved.id
      await loadHosts()
    }
    const name = hostForm.name.trim() || `${hostForm.username}@${hostForm.host}`
    const s = makeSession({
      name, kind: 'ssh', hostId, record: hostForm.record,
      ssh: hostId ? undefined : {
        host: hostForm.host.trim(), port: hostForm.port || 22, user: hostForm.username.trim(),
        password: hostForm.auth === 'password' ? hostForm.secret : undefined,
        private_key: hostForm.auth === 'key' ? hostForm.secret : undefined,
        passphrase: hostForm.passphrase || undefined,
        fingerprint: hostForm.fingerprint
      }
    })
    sessions.value.push(s)
    activeKey.value = s.id
    hostModalOpen.value = false
    message.success('已创建 SSH 终端')
  } catch (e) {
    message.error(e.message || '连接失败')
  } finally {
    hostSaving.value = false
  }
}

function removeHost(h) {
  Modal.confirm({
    title: `删除 ${h.name}？`,
    content: '仅删除保存的连接信息，不影响已打开的会话。',
    async onOk() {
      try {
        await deleteTerminalHost(h.id)
        await loadHosts()
      } catch (e) {
        message.error(e.message || '删除失败')
      }
    }
  })
}

function handleResize() {
  fitAddon?.fit()
}

watch(activeKey, async () => {
  await nextTick()
  connectTerm()
})

watch(() => expanded.value, async () => {
  await nextTick()
  fitAddon?.fit()
})

watch(() => look.theme, () => {
  if (look.theme === 'panel') { readPageColors(); applyLook() }
})

onMounted(async () => {
  restoreCommands()
  restoreLook()
  readPageColors()
  await loadHosts()
  addLocalSession()
  resizeObserver = new ResizeObserver(handleResize)
  if (hostEl.value?.parentElement) resizeObserver.observe(hostEl.value.parentElement)
  themeObserver = new MutationObserver(() => {
    if (look.theme === 'panel') { readPageColors(); applyLook() }
  })
  themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
  window.addEventListener('resize', handleResize)
})

onBeforeUnmount(() => {
  closeWebSocket()
  if (resizeObserver) resizeObserver.disconnect()
  if (themeObserver) themeObserver.disconnect()
  window.removeEventListener('resize', handleResize)
})
</script>

<style>
.term-layout { display: flex; height: 100%; min-height: 0; background: var(--p-content); overflow: hidden; }
.term-layout.term-fs { position: fixed; inset: 0; z-index: 1050; }
.term-side {
  width: 212px; flex: none; display: flex; flex-direction: column;
  background: var(--p-surface); border-right: 1px solid var(--p-border);
  transition: width .18s ease; overflow: hidden;
}
.term-side.is-collapsed { width: 40px; }
.term-side-head { display: flex; align-items: center; justify-content: space-between; height: 38px; padding: 0 10px; border-bottom: 1px solid var(--p-border); font-size: 14px; font-weight: 600; }
.term-side.is-collapsed .term-side-head { flex-direction: column; height: auto; padding: 8px 0; gap: 8px; }
.term-side-tools { display: flex; align-items: center; gap: 10px; }
.term-side.is-collapsed .term-side-tools { flex-direction: column; gap: 8px; }
.term-side-body { flex: 1; overflow-y: auto; padding: 6px; }
.term-host-item { display: flex; align-items: center; gap: 8px; padding: 7px 9px; border-radius: 6px; cursor: pointer; color: var(--p-text); font-size: 14px; }
.term-host-item:hover { background: var(--p-surface-hover); }
.term-host-item.on { background: color-mix(in srgb, var(--p-primary) 12%, transparent); color: var(--p-primary); }
.term-host-meta { min-width: 0; flex: 1; }
.term-host-title { display: flex; align-items: center; justify-content: space-between; gap: 4px; }
.term-host-title b { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-weight: 500; }
.term-host-actions { display: none; gap: 6px; }
.term-host-item:hover .term-host-actions { display: flex; }
.term-host-addr { display: block; font-size: 12px; color: var(--p-text-muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.term-side-empty { padding: 18px 10px; text-align: center; color: var(--p-text-muted); font-size: 13px; }
.term-main { flex: 1; min-width: 0; display: flex; flex-direction: column; padding: 10px 12px 12px; gap: 10px; }
.term-tabs-bar { padding: 0; }
.term-tabs-bar .ant-tabs-nav { margin: 0; }
.term-tabs-bar .ant-tabs-nav::before { border-bottom: 1px solid var(--p-border); }
.term-tab-label { display: inline-flex; align-items: center; gap: 6px; }
.term-host { position: relative; flex: 1; min-height: 0; border-radius: 6px; overflow: hidden; border: 1px solid var(--p-border); }
.term-screen { position: absolute; inset: 6px 8px; padding: 0; overflow: hidden; outline: none; }
.term-screen .xterm { height: 100%; }
.term-screen .xterm-viewport { scrollbar-width: none; -ms-overflow-style: none; }
.term-screen .xterm-viewport::-webkit-scrollbar { display: none; }
.term-float { position: absolute; top: 8px; right: 12px; z-index: 5; display: flex; gap: 6px; opacity: .9; }
.term-float:hover { opacity: 1; }
.term-float .ant-btn.ant-btn { background: rgba(128, 128, 128, .24); border-color: transparent; color: inherit; }
.term-float .ant-btn.ant-btn:hover { background: rgba(128, 128, 128, .38); color: inherit; }
.term-float .ant-btn .anticon { font-size: 15px; }
.term-suggest { position: absolute; left: 14px; bottom: 14px; z-index: 6; display: flex; flex-direction: column; gap: 4px; max-width: 560px; padding: 8px; border-radius: 6px; background: #1b1f2a; border: 1px solid #3a4156; box-shadow: 0 6px 20px #0006; }
.term-suggest-item { text-align: left; padding: 5px 10px; border: 0; border-radius: 4px; background: transparent; color: #e7eef7; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; cursor: pointer; }
.term-suggest-item:hover { background: #2a3246; }
.term-suggest-hint { font-size: 11px; color: #93a0bc; padding: 2px 10px; }
.term-look { width: 270px; }
.term-look-label { font-size: 13px; color: var(--p-text-secondary); margin-bottom: 8px; }
.term-look-themes { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 12px; }
.term-look-swatch { border: 1px solid var(--p-border); border-radius: 5px; padding: 4px 8px; font-size: 12px; cursor: pointer; }
.term-look-swatch.on { outline: 2px solid var(--p-primary); outline-offset: 1px; }
.term-look-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; font-size: 13px; margin-top: 8px; }
.term-form-inline { display: flex; gap: 8px; }
.term-command-page .toolbar { display: flex; gap: 8px; margin-bottom: 10px; }
.term-command-page .toolbar .ant-input { flex: 1; }
.term-command-list { margin-top: 12px; max-height: 340px; overflow-y: auto; display: flex; flex-direction: column; gap: 4px; }
.term-command-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 6px 10px; border-radius: 5px; background: var(--p-surface-hover); font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; cursor: pointer; }
.term-command-row:hover { background: color-mix(in srgb, var(--p-primary) 10%, var(--p-surface-hover)); }
.term-records { max-height: 440px; overflow-y: auto; display: flex; flex-direction: column; gap: 12px; }
.term-record { display: flex; flex-direction: column; gap: 4px; padding: 10px; border: 1px solid var(--p-border); border-radius: 6px; }
.term-record span { font-size: 12px; color: var(--p-text-muted); }
.term-record pre { margin: 0; max-height: 200px; overflow: auto; white-space: pre-wrap; word-break: break-all; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; }
.panel-link.danger { color: var(--p-danger); }
.panel-help { font-size: 12px; color: var(--p-text-muted); margin-top: 4px; }
.term-help-group { margin-bottom: 18px; }
.term-help-group:last-child { margin-bottom: 0; }
.term-help-title { font-size: 14px; font-weight: 600; color: var(--p-text); margin-bottom: 6px; }
.term-help-note { font-size: 12px; color: var(--p-text-muted); margin-bottom: 8px; }
.term-help-list { margin: 0; padding-left: 20px; font-size: 13px; line-height: 1.9; color: var(--p-text-secondary); }
.term-help-list code, .term-help-row code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; padding: 1px 5px; border-radius: 4px; background: var(--p-surface-hover); color: var(--p-text); }
.term-help-table { border: 1px solid var(--p-border); border-radius: 6px; overflow: hidden; font-size: 13px; }
.term-help-head, .term-help-row { display: grid; grid-template-columns: 190px 150px 1fr; gap: 10px; padding: 7px 12px; align-items: baseline; }
.term-help-table.cols-2 .term-help-head, .term-help-table.cols-2 .term-help-row { grid-template-columns: 300px 1fr; }
.term-help-head { background: var(--p-surface-hover); color: var(--p-text-muted); font-size: 12px; font-weight: 600; }
.term-help-row { border-top: 1px solid var(--p-border); color: var(--p-text-secondary); }
.term-help-row code { display: inline-block; max-width: 100%; overflow-wrap: anywhere; }
.term-help-row kbd, .term-help-list kbd { display: inline-block; font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 11px; padding: 1px 6px; border-radius: 4px; border: 1px solid var(--p-border); background: var(--p-surface-hover); color: var(--p-text); white-space: nowrap; }
</style>
