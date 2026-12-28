<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { fetchSiteConfig, fetchSiteNginx, saveSiteConfig, saveSiteNginx, updateSite } from '../../api/sites'

const props = defineProps({
  open: { type: Boolean, default: false },
  site: { type: Object, default: null },
  initialTab: { type: String, default: '' }
})
const emit = defineEmits(['close', 'saved'])

const tabs = [
  { key: 'domains', label: '域名' },
  { key: 'basic', label: '基础设置' },
  { key: 'nginx', label: '配置文件' },
  { key: 'redirect', label: '重定向' },
  { key: 'rewrite', label: '伪静态' },
  { key: 'hotlink', label: '防盗链' }
]
const activeTab = ref('domains')
const saving = ref(false)

const basic = reactive({
  name: '', root: '', runDir: '', index: [], limit: 0
})
const newIndex = ref('')
const batchDomains = ref('')
const nginxContent = ref('')
const nginxExists = ref(false)
const rewriteRules = ref('')
const commonRewrite = ref(undefined)
const redirectRules = ref([])
const hotlink = reactive({ enabled: false, allow: '' })

const rewritePresets = [
  { label: '默认（无伪静态）', value: 'try_files $uri $uri/ =404;' },
  { label: 'ThinkPHP', value: 'if (!-e $request_filename) { rewrite ^(.*)$ /index.php?s=$1 last; break; }' },
  { label: 'Laravel', value: 'try_files $uri $uri/ /index.php?$query_string;' },
  { label: 'WordPress', value: 'try_files $uri $uri/ /index.php?$args;' },
  { label: 'Discuz X', value: 'rewrite ^([^\\.]*)/topic-(.+)\\.html$ $1/portal.php?mod=topic&topic=$2 last;' }
]

const nginxLines = computed(() => nginxContent.value.split('\n').length)

watch(() => props.open, (v) => {
  if (!v || !props.site) return
  activeTab.value = props.initialTab || 'domains'
  basic.name = props.site.name || ''
  basic.root = props.site.root || ''
  basic.runDir = ''
  basic.index = ['index.html', 'index.htm', 'default.html', 'default.htm']
  basic.limit = 0
  newIndex.value = ''
  batchDomains.value = ''
  redirectRules.value = []
  hotlink.enabled = false
  hotlink.allow = ''
  fetchSiteConfig(props.site.id).then((cfg) => {
    if (cfg?.index?.length) basic.index = cfg.index
    rewriteRules.value = cfg?.rewrite || ''
    hotlink.enabled = !!cfg?.antiHotlink
    basic.limit = cfg?.maxBodySize === '0' ? 0 : 0
  }).catch(() => {})
})

async function loadNginx() {
  if (!props.site) return
  try {
    const res = await fetchSiteNginx(props.site.id)
    nginxContent.value = res.content || ''
    nginxExists.value = !!res.exists
  } catch (e) {
    message.error(e.message || '读取配置文件失败')
  }
}

async function saveNginx() {
  if (!props.site) return
  saving.value = true
  try {
    await saveSiteNginx(props.site.id, nginxContent.value)
    message.success('配置文件已保存并重载 Nginx')
    emit('saved')
  } catch (e) {
    message.error(e.message || '保存配置失败')
  } finally {
    saving.value = false
  }
}

function addIndex() {
  const v = newIndex.value.trim()
  if (!v) return
  if (!basic.index.includes(v)) basic.index.push(v)
  newIndex.value = ''
}
function removeIndex(i) {
  basic.index.splice(i, 1)
}

async function saveBasic() {
  if (!props.site) return
  saving.value = true
  try {
    await updateSite(props.site.id, {
      name: basic.name.trim() || props.site.name,
      domains: props.site.domains,
      root: basic.root.trim() || `/www/wwwroot/${props.site.name}`,
      runtime: props.site.runtime,
      runtimeVersion: props.site.runtimeVersion || '',
      proxyTarget: props.site.proxyTarget || '',
      ssl: props.site.ssl,
      remark: props.site.remark || ''
    })
    const cfg = await fetchSiteConfig(props.site.id).catch(() => ({}))
    await saveSiteConfig(props.site.id, {
      ...cfg,
      index: basic.index,
      rewrite: rewriteRules.value,
      antiHotlink: hotlink.enabled
    })
    message.success('基础设置已保存')
    emit('saved')
  } catch (e) {
    message.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function addBatchDomains() {
  const lines = batchDomains.value.split('\n').map((s) => s.trim()).filter(Boolean)
  if (!lines.length) {
    message.warning('请先输入要添加的域名')
    return
  }
  const domains = lines.map((line) => line.split('/')[0].trim()).filter(Boolean)
  const merged = [...new Set([...(props.site.domains || []), ...domains])]
  try {
    await updateSite(props.site.id, {
      ...props.site,
      domains: merged
    })
    message.success(`已加入 ${domains.length} 个域名`)
    batchDomains.value = ''
    emit('saved')
  } catch (e) {
    message.error(e.message || '添加域名失败')
  }
}

async function removeDomain(domain) {
  const domains = (props.site.domains || []).filter((d) => d !== domain)
  if (!domains.length) {
    message.warning('至少保留一个域名')
    return
  }
  try {
    await updateSite(props.site.id, { ...props.site, domains })
    message.success('域名已移除')
    emit('saved')
  } catch (e) {
    message.error(e.message || '删除域名失败')
  }
}

async function saveRewrite() {
  if (!props.site) return
  saving.value = true
  try {
    const cfg = await fetchSiteConfig(props.site.id).catch(() => ({}))
    await saveSiteConfig(props.site.id, { ...cfg, rewrite: rewriteRules.value })
    message.success('伪静态已保存')
  } catch (e) {
    message.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}

function addRedirectRule() {
  redirectRules.value.push({ scope: 'domain', from: '', to: '', code: 301 })
}
function saveRedirect() {
  message.info('重定向规则将在下一阶段接入后端')
}
function saveHotlink() {
  message.info('防盗链配置将在下一阶段接入后端')
}
function onTab(key) {
  activeTab.value = key
  if (key === 'nginx') loadNginx()
}
</script>

<template>
  <a-drawer
    :open="open"
    :title="`网站设置 - ${site?.name || ''}`"
    :width="780"
    placement="right"
    @close="emit('close')"
  >
    <div class="settings-wrap">
      <div class="settings-tabs">
        <button
          v-for="t in tabs"
          :key="t.key"
          class="settings-tab"
          :class="{ active: activeTab === t.key }"
          @click="onTab(t.key)"
        >{{ t.label }}</button>
      </div>

      <!-- 域名 -->
      <div v-if="activeTab === 'domains'" class="settings-pane">
        <table class="mini-table">
          <thead><tr><th>域名</th><th style="width:80px">端口</th><th style="width:110px">操作</th></tr></thead>
          <tbody>
            <tr v-for="d in site?.domains || []" :key="d">
              <td class="domain-cell">{{ d }}</td>
              <td>80</td>
              <td>
                <button class="inline-btn" @click="message.info('域名编辑将在下一阶段接入')">编辑</button>
                <button class="inline-btn danger" @click="removeDomain(d)">删除</button>
              </td>
            </tr>
          </tbody>
        </table>
        <div class="block-title">批量添加</div>
        <a-textarea v-model:value="batchDomains" :rows="4" placeholder="每行一个，例：&#10;www.example.com&#10;api.example.com&#10;127.0.0.1:8999" />
        <a-button type="primary" class="batch-btn" @click="addBatchDomains">
          全部加入（{{ batchDomains.split('\n').map((s) => s.trim()).filter(Boolean).length }} 条）
        </a-button>
      </div>

      <!-- 基础设置 -->
      <div v-else-if="activeTab === 'basic'" class="settings-pane form-pane">
        <div class="form-row">
          <label>网站名称</label>
          <a-input v-model:value="basic.name" />
        </div>
        <div class="form-row">
          <label>网站目录</label>
          <a-input v-model:value="basic.root" placeholder="留空使用 /www/wwwroot/站点名" />
        </div>
        <div class="form-row">
          <label>运行目录</label>
          <a-input v-model:value="basic.runDir" placeholder="选择或输入运行目录" />
          <div class="hint">部分程序需要指定二级目录作为运行目录，如 ThinkPHP、Laravel</div>
        </div>
        <div class="form-row">
          <label>默认文档</label>
          <div class="index-tags">
            <a-tag v-for="(doc, i) in basic.index" :key="doc" closable @close.prevent="removeIndex(i)">{{ doc }}</a-tag>
            <a-input
              v-model:value="newIndex"
              size="small"
              class="index-input"
              placeholder="+ 添加默认文档"
              @press-enter="addIndex"
            />
          </div>
          <div class="hint">按回车添加文档</div>
        </div>
        <div class="form-row">
          <label>流量限制</label>
          <a-input-number v-model:value="basic.limit" :min="0" />
          <span class="unit">KB/s，0 表示不限速</span>
        </div>
        <a-button type="primary" :loading="saving" @click="saveBasic">保存设置</a-button>
      </div>

      <!-- 配置文件 -->
      <div v-else-if="activeTab === 'nginx'" class="settings-pane">
        <div class="hint">配置文件为完整 Nginx 配置，保存后将进入自定义模式；此后修改其他设置会重置为自动生成配置。</div>
        <div v-if="!nginxExists && !nginxContent" class="config-empty">
          站点当前未启用或尚未生成配置文件，启用站点后可在此查看与编辑。
        </div>
        <div class="code-box">
          <div class="code-lines">{{ Array.from({ length: nginxLines }, (_, i) => i + 1).join('\n') }}</div>
          <textarea v-model="nginxContent" class="code-input" spellcheck="false" />
        </div>
        <div class="code-footer">
          <span class="hint">Nginx 语法高亮 · 当前 {{ nginxLines }} 行</span>
          <div class="code-actions">
            <a-button size="small" @click="loadNginx">刷新</a-button>
            <a-button type="primary" size="small" :loading="saving" @click="saveNginx">保存配置</a-button>
          </div>
        </div>
      </div>

      <!-- 重定向 -->
      <div v-else-if="activeTab === 'redirect'" class="settings-pane">
        <div class="hint">一个站点可配置多条重定向规则；按域名匹配整站域名，按目录匹配指定路径。</div>
        <div v-if="!redirectRules.length" class="empty-box">暂无重定向规则，点击下方「添加规则」按钮创建。</div>
        <div v-else class="redirect-list">
          <div v-for="(r, i) in redirectRules" :key="i" class="redirect-row">
            <a-select v-model:value="r.scope" size="small" style="width:90px">
              <a-select-option value="domain">域名</a-select-option>
              <a-select-option value="path">目录</a-select-option>
            </a-select>
            <a-input v-model:value="r.from" size="small" placeholder="来源" />
            <a-input v-model:value="r.to" size="small" placeholder="目标地址" />
            <a-select v-model:value="r.code" size="small" style="width:85px">
              <a-select-option :value="301">301</a-select-option>
              <a-select-option :value="302">302</a-select-option>
            </a-select>
            <button class="inline-btn danger" @click="redirectRules.splice(i, 1)">删除</button>
          </div>
        </div>
        <div class="code-actions">
          <a-button @click="addRedirectRule">+ 添加规则</a-button>
          <a-button type="primary" @click="saveRedirect">保存重定向</a-button>
        </div>
      </div>

      <!-- 伪静态 -->
      <div v-else-if="activeTab === 'rewrite'" class="settings-pane">
        <div class="hint">伪静态规则将插入 location / 内，示例：if (!-e $request_filename) { rewrite ^(.*)$ /index.php?s=$1 last; }</div>
        <div class="form-row">
          <label>常用规则</label>
          <a-select
            v-model:value="commonRewrite"
            placeholder="选择常用 PHP 框架规则"
            :options="rewritePresets.map((p) => ({ value: p.value, label: p.label }))"
            @change="(v) => { rewriteRules = v }"
          />
        </div>
        <div class="code-box">
          <div class="code-lines">{{ Array.from({ length: Math.max(1, rewriteRules.split('\n').length) }, (_, i) => i + 1).join('\n') }}</div>
          <textarea v-model="rewriteRules" class="code-input" spellcheck="false" />
        </div>
        <a-button type="primary" class="batch-btn" :loading="saving" @click="saveRewrite">保存伪静态</a-button>
      </div>

      <!-- 防盗链 -->
      <div v-else class="settings-pane form-pane">
        <div class="form-row">
          <label>启用防盗链</label>
          <a-switch v-model:checked="hotlink.enabled" />
          <div class="hint">开启后仅允许指定来源访问站点静态资源</div>
        </div>
        <div class="form-row">
          <label>允许来源</label>
          <a-textarea v-model:value="hotlink.allow" :rows="4" placeholder="每行一个域名，留空则仅允许本站" />
        </div>
        <a-button type="primary" @click="saveHotlink">保存防盗链</a-button>
      </div>
    </div>
  </a-drawer>
</template>

<style scoped>
.settings-wrap { display: flex; flex-direction: column; min-height: 100%; }
.settings-tabs { display: flex; flex-wrap: wrap; gap: 4px; border-bottom: 1px solid var(--p-border); margin: -12px -24px 16px; padding: 0 24px; }
.settings-tab {
  position: relative; height: 40px; padding: 0 12px;
  background: transparent; border: 0; cursor: pointer;
  color: var(--p-text-secondary); font-size: 13px;
}
.settings-tab.active { color: var(--p-primary); font-weight: 500; }
.settings-tab.active::after {
  content: ''; position: absolute; left: 8px; right: 8px; bottom: 0;
  height: 2px; border-radius: 2px; background: var(--p-primary);
}
.settings-pane { display: flex; flex-direction: column; gap: 14px; }
.form-pane { gap: 16px; }
.form-row { display: flex; flex-direction: column; gap: 6px; }
.form-row > label { font-size: 13px; color: var(--p-text); }
.form-row :deep(.ant-input), .settings-pane :deep(.ant-select-selector) { font-size: 13px; }
.hint { font-size: 12px; color: var(--p-text-muted); line-height: 1.5; }
.unit { font-size: 12px; color: var(--p-text-muted); margin-left: 10px; }
.mini-table { width: 100%; border-collapse: collapse; font-size: 13px; }
.mini-table th, .mini-table td { padding: 9px 10px; border-bottom: 1px solid var(--p-border); text-align: left; }
.mini-table th { color: var(--p-text-secondary); font-weight: 500; }
.domain-cell { color: var(--p-primary); }
.inline-btn { background: none; border: 0; padding: 0 6px 0 0; cursor: pointer; color: var(--p-primary); font-size: 12px; }
.inline-btn.danger { color: var(--p-danger); }
.block-title { font-size: 13px; color: var(--p-text); }
.batch-btn { align-self: flex-start; }
.index-tags { display: flex; align-items: center; flex-wrap: wrap; gap: 6px; }
.index-input { width: 150px; }
.code-box {
  display: flex; border: 1px solid var(--p-border-strong); border-radius: 6px;
  background: var(--p-surface); overflow: hidden; min-height: 260px;
}
.code-lines {
  padding: 10px 8px; text-align: right; font-size: 12px; line-height: 20px;
  color: var(--p-text-muted); background: var(--p-surface-hover);
  user-select: none; white-space: pre; border-right: 1px solid var(--p-border);
}
.code-input {
  flex: 1; min-width: 0; border: 0; outline: 0; resize: vertical;
  padding: 10px 12px; font-size: 12px; line-height: 20px;
  font-family: ui-monospace, SFMono-Regular, Consolas, monospace;
  background: transparent; color: var(--p-text);
}
.code-footer, .code-actions { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
.code-actions { justify-content: flex-end; }
.config-empty, .empty-box {
  padding: 24px; text-align: center; font-size: 13px;
  color: var(--p-text-muted); border: 1px dashed var(--p-border-strong); border-radius: 6px;
}
.redirect-list { display: flex; flex-direction: column; gap: 8px; }
.redirect-row { display: flex; align-items: center; gap: 8px; }
.redirect-row :deep(.ant-input) { flex: 1; font-size: 12px; }
</style>
