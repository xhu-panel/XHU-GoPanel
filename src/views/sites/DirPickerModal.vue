<script setup>
import { computed, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import {
  FolderOpenOutlined, ArrowUpOutlined, HomeOutlined, ReloadOutlined, SwapOutlined
} from '@ant-design/icons-vue'
import { fetchDirBrowser } from '../../api/sites'

const props = defineProps({
  open: { type: Boolean, default: false },
  title: { type: String, default: '选择目录' },
  initialPath: { type: String, default: '' },
  siteId: { type: [Number, String], default: '' }
})
const emit = defineEmits(['close', 'select'])

const loading = ref(false)
const scope = ref('site')
const current = ref('')
const root = ref('')
const parent = ref('')
const dirs = ref([])
const selected = ref('')
const pathInput = ref('')

const crumbs = computed(() => {
  if (!root.value || !current.value) return []
  const rel = current.value.startsWith(root.value)
    ? current.value.slice(root.value.length).replace(/^\/+/, '') : ''
  const list = [{ name: root.value === '/' ? '系统根目录' : '网站目录', path: root.value }]
  if (!rel) return list
  let acc = root.value
  for (const part of rel.split('/').filter(Boolean)) {
    acc = acc === '/' ? '/' + part : acc + '/' + part
    list.push({ name: part, path: acc })
  }
  return list
})

async function load(path = '', nextScope = scope.value) {
  loading.value = true
  try {
    const data = await fetchDirBrowser({ path, siteId: props.siteId, scope: nextScope })
    current.value = data.path
    root.value = data.root
    scope.value = data.scope || nextScope
    parent.value = data.parent || ''
    dirs.value = data.dirs || []
    selected.value = ''
    pathInput.value = data.path
  } catch (e) {
    message.error(e.message || '读取目录失败')
  } finally {
    loading.value = false
  }
}
function switchScope(next) {
  scope.value = next
  load(next === 'system' ? '/' : '/www/wwwroot', next)
}

watch(() => props.open, (v) => {
  if (v) load(props.initialPath || '')
})

function go(path) {
  load(path)
}
function goParent() {
  if (parent.value) load(parent.value)
}
function chooseDir(d) {
  selected.value = d.path
}
function enterDir(d) {
  load(d.path)
}
function confirm() {
  const target = selected.value || current.value
  emit('select', target)
  emit('close')
}
function submitPath() {
  const p = pathInput.value.trim()
  if (!p) return
  load(p)
}
</script>

<template>
  <a-modal
    :open="open"
    :width="560"
    :confirm-loading="loading"
    ok-text="确定选择"
    cancel-text="取消"
    wrap-class-name="panel-modal panel-dir-picker"
    :mask-closable="false"
    @ok="confirm"
    @cancel="emit('close')"
  >
    <template #title>
      <div class="dir-title">
        <span class="dir-badge"><FolderOpenOutlined /></span>
        <span>{{ title }}</span>
      </div>
    </template>
    <div class="dir-body">
      <div v-if="!siteId" class="dir-scope">
        <span class="dir-scope-label">浏览范围</span>
        <a-button size="small" :type="scope === 'site' ? 'primary' : 'default'" @click="switchScope('site')">网站目录</a-button>
        <a-button size="small" :type="scope === 'system' ? 'primary' : 'default'" @click="switchScope('system')">
          <template #icon><SwapOutlined /></template>系统根目录
        </a-button>
      </div>
      <div class="dir-bar">
        <a-input
          v-model:value="pathInput"
          allow-clear
          placeholder="输入绝对路径后回车"
          @press-enter="submitPath"
        />
        <a-button :loading="loading" @click="submitPath"><template #icon><ReloadOutlined /></template></a-button>
        <a-button :disabled="!parent" @click="goParent"><template #icon><ArrowUpOutlined /></template>上级</a-button>
      </div>
      <div class="dir-crumbs">
        <template v-for="(c, i) in crumbs" :key="c.path">
          <span v-if="i" class="dir-sep">/</span>
          <a class="dir-crumb" @click="go(c.path)">
            <HomeOutlined v-if="i === 0" />
            <span>{{ c.name }}</span>
          </a>
        </template>
      </div>
      <div class="dir-list">
        <div v-if="loading" class="dir-empty">加载中...</div>
        <div v-else-if="!dirs.length" class="dir-empty">当前目录下没有子目录</div>
        <div
          v-for="d in dirs"
          v-else
          :key="d.path"
          class="dir-item"
          :class="{ selected: selected === d.path }"
          @click="chooseDir(d)"
          @dblclick="enterDir(d)"
        >
          <FolderOpenOutlined class="dir-item-icon" />
          <span class="dir-item-name" :title="d.path">{{ d.name }}</span>
          <button class="dir-enter" @click.stop="enterDir(d)">进入</button>
        </div>
      </div>
      <div class="dir-tip">单击选中目录后点「确定选择」，或点「进入」继续向下浏览</div>
    </div>
  </a-modal>
</template>

<style scoped>
.dir-title { display: flex; align-items: center; gap: 10px; }
.dir-badge {
  width: 28px; height: 28px; border-radius: 9px; display: inline-flex;
  align-items: center; justify-content: center; color: #fff;
  background: linear-gradient(135deg, var(--p-brand-from, #5B95FF), var(--p-brand-to, #7A75FF));
}
.dir-body { display: flex; flex-direction: column; gap: 10px; }
.dir-scope { display: flex; align-items: center; gap: 8px; }
.dir-scope-label { font-size: 12px; color: var(--p-text-secondary); }
.dir-bar { display: flex; gap: 8px; }
.dir-crumbs {
  display: flex; align-items: center; gap: 4px; flex-wrap: wrap;
  font-size: 12px; color: var(--p-text-secondary);
  padding: 6px 10px; border-radius: 8px; background: var(--p-surface-hover);
}
.dir-crumb { display: inline-flex; align-items: center; gap: 4px; cursor: pointer; color: var(--p-primary); }
.dir-crumb:hover { text-decoration: underline; }
.dir-sep { color: var(--p-text-muted); }
.dir-list {
  height: 280px; overflow-y: auto; border: 1px solid var(--p-border);
  border-radius: 10px; background: var(--p-content);
}
.dir-item {
  display: flex; align-items: center; gap: 10px; padding: 8px 12px;
  font-size: 13px; cursor: pointer; border-bottom: 1px solid var(--p-border);
}
.dir-item:last-child { border-bottom: 0; }
.dir-item:hover { background: var(--p-surface-hover); }
.dir-item.selected { background: color-mix(in srgb, var(--p-primary) 12%, transparent); }
.dir-item-icon { color: var(--p-primary); font-size: 15px; }
.dir-item-name { flex: 1; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dir-enter {
  background: none; border: 0; color: var(--p-primary); font-size: 12px; cursor: pointer;
  padding: 2px 6px; border-radius: 6px;
}
.dir-enter:hover { background: color-mix(in srgb, var(--p-primary) 10%, transparent); }
.dir-empty { padding: 36px 12px; text-align: center; color: var(--p-text-muted); font-size: 13px; }
.dir-tip { font-size: 12px; color: var(--p-text-muted); }
</style>
