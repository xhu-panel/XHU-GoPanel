<script setup>
import { reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { fetchSiteGlobals, fetchSites, saveSiteGlobals } from '../../api/sites'

const props = defineProps({
  open: { type: Boolean, default: false }
})
const emit = defineEmits(['update:open'])

const tabs = [
  { key: 'index', label: '默认首页' },
  { key: '404', label: '404 页面' },
  { key: 'disabled', label: '停用页面' },
  { key: 'missing', label: '不存在页面' }
]

const activeTab = ref('index')
const defaultSite = ref(undefined)
const sites = ref([])
const saving = ref(false)
const globalsRef = ref({})
const html = reactive({
  index: '<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><title>{{name}}</title></head><body style="font-family:system-ui;text-align:center;padding:80px"><h1>{{name}}</h1><p>{{domain}} · 由面板创建</p></body></html>',
  '404': '<h1>404 Not Found</h1><p>您访问的页面不存在。</p>',
  disabled: '<h1>站点已停用</h1><p>该站点暂时无法访问，请稍后再试。</p>',
  missing: '<h1>不存在页面</h1><p>该域名未绑定到本服务器。</p>'
})

watch(() => props.open, (v) => {
  if (!v) return
  Promise.all([fetchSites(), fetchSiteGlobals()]).then(([list, g]) => {
    sites.value = list.items || []
    globalsRef.value = g.globals || {}
    if (globalsRef.value.defaultHtml) html.index = globalsRef.value.defaultHtml
    const ds = globalsRef.value.defaultSite
    defaultSite.value = sites.value.find((s) => s.name === ds || (s.domains || []).includes(ds))?.id || undefined
  }).catch(() => {})
})

function preview() {
  const w = window.open('', '_blank')
  if (!w) {
    message.warning('浏览器拦截了预览窗口')
    return
  }
  w.document.write(`<!DOCTYPE html><html lang="zh-CN"><head><meta charset="utf-8"><title>默认页面预览</title></head><body style="font-family:sans-serif;padding:40px">${html[activeTab.value]}</body></html>`)
  w.document.close()
}

function close() {
  emit('update:open', false)
}

async function saveAll() {
  saving.value = true
  try {
    const selected = sites.value.find((s) => s.id === defaultSite.value)
    await saveSiteGlobals({
      ...globalsRef.value,
      defaultHtml: html.index,
      defaultSite: selected ? (selected.domains?.[0] || selected.name) : ''
    })
    message.success('默认页面已保存')
    close()
  } catch (e) {
    message.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <a-modal
    :open="open"
    title="默认页面"
    :width="760"
    ok-text="保存全部"
    cancel-text="关闭"
    @ok="saveAll"
    @cancel="close"
  >
    <div class="default-page-body">
      <div class="field-block">
        <div class="field-label">默认站点</div>
        <a-select
          v-model:value="defaultSite"
          placeholder="未设置：访问未绑定域名时显示「不存在页」"
          allow-clear
          style="width: 100%"
          :options="sites.map((s) => ({ value: s.id, label: s.name }))"
        />
        <div class="field-hint">设为默认站点后，访问未绑定到服务器的域名将直接打开该站点；未设置时显示「不存在页面」。</div>
      </div>

      <div class="field-block">
        <div class="field-label">默认页面模板</div>
        <div class="tpl-tabs">
          <button
            v-for="t in tabs"
            :key="t.key"
            class="tpl-tab"
            :class="{ active: activeTab === t.key }"
            @click="activeTab = t.key"
          >{{ t.label }}</button>
        </div>
        <a-textarea v-model:value="html[activeTab]" :rows="7" class="tpl-editor" placeholder="在此粘贴 HTML 内容..." />
        <div class="tpl-footer">
          <span class="field-hint">
            {{ activeTab === 'index' ? '未绑定域名（且未设置默认站点）访问时的兜底首页；新建网站时会自动复制到站点根目录作为初始首页。' : '当站点处于对应状态时展示的页面内容。' }}
            修改仅影响之后新建的网站
          </span>
          <a-button size="small" @click="preview">预览</a-button>
        </div>
      </div>
    </div>
  </a-modal>
</template>

<style scoped>
.default-page-body { display: flex; flex-direction: column; gap: 18px; padding-top: 4px; }
.field-label { font-size: 14px; color: var(--p-text); margin-bottom: 6px; }
.field-hint { font-size: 12px; color: var(--p-text-muted); line-height: 1.5; margin-top: 5px; }
.tpl-tabs { display: flex; gap: 4px; margin-bottom: 8px; border-bottom: 1px solid var(--p-border); }
.tpl-tab {
  position: relative; height: 34px; padding: 0 12px;
  background: transparent; border: 0; cursor: pointer;
  color: var(--p-text-secondary); font-size: 13px;
}
.tpl-tab.active { color: var(--p-primary); font-weight: 500; }
.tpl-tab.active::after {
  content: ''; position: absolute; left: 8px; right: 8px; bottom: 0;
  height: 2px; border-radius: 2px; background: var(--p-primary);
}
.tpl-editor { font-family: ui-monospace, SFMono-Regular, Consolas, monospace; font-size: 13px; }
.tpl-footer { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-top: 8px; }
.tpl-footer .field-hint { margin-top: 0; }
</style>
