<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  createVenv, fetchSiteGlobals, fetchSiteRuntimes, fetchSites,
  removeVenv, saveSiteGlobals, setDefaultRuntime
} from '../../api/sites'

const props = defineProps({
  open: { type: Boolean, default: false },
  tab: { type: String, default: 'env' }
})
const emit = defineEmits(['update:open', 'saved'])

const activeTab = ref('env')
const globals = reactive({
  defaultHtml: '', defaultIndex: [], defaultSite: '',
  categories: [], runtimes: [], venvironments: []
})
const runtimes = ref([])
const sites = ref([])
const saving = ref(false)
const newDoc = ref('')
const newCategory = ref('')
const venvForm = reactive({ name: '', packages: '' })

const defaultVersionMap = computed(() => {
  const m = {}
  for (const r of globals.runtimes || []) m[r.kind] = r.version
  return m
})

async function load() {
  try {
    const [g, rt, list] = await Promise.all([fetchSiteGlobals(), fetchSiteRuntimes(), fetchSites()])
    Object.assign(globals, g.globals || {})
    runtimes.value = rt.items || []
    sites.value = list.items || []
  } catch (e) {
    message.error(e.message || '读取高级设置失败')
  }
}

async function saveGlobals() {
  saving.value = true
  try {
    await saveSiteGlobals({ ...globals })
    message.success('高级设置已保存')
    emit('saved')
  } catch (e) {
    message.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}

async function onSetDefault(kind, version) {
  try {
    await setDefaultRuntime(kind, version)
    const idx = globals.runtimes.findIndex((r) => r.kind === kind)
    if (idx >= 0) globals.runtimes[idx].version = version
    else globals.runtimes.push({ kind, version })
    message.success('默认版本已保存')
  } catch (e) {
    message.error(e.message || '保存失败')
  }
}

async function onCreateVenv() {
  const name = venvForm.name.trim()
  if (!name) return message.warning('请输入虚拟环境名称')
  try {
    const items = await createVenv(name, venvForm.packages.trim())
    globals.venvironments = items || []
    venvForm.name = ''
    venvForm.packages = ''
    message.success('虚拟环境已创建')
  } catch (e) {
    message.error(e.message || '创建失败')
  }
}

function onRemoveVenv(name) {
  Modal.confirm({
    title: '删除虚拟环境',
    content: `确认删除虚拟环境「${name}」？`,
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => {
      try {
        globals.venvironments = await removeVenv(name) || []
        message.success('虚拟环境已删除')
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

function addDoc() {
  const v = newDoc.value.trim()
  if (!v) return
  if (!globals.defaultIndex.includes(v)) globals.defaultIndex.push(v)
  newDoc.value = ''
}
function removeDoc(i) { globals.defaultIndex.splice(i, 1) }
function moveDoc(i, delta) {
  const j = i + delta
  if (j < 0 || j >= globals.defaultIndex.length) return
  const t = globals.defaultIndex[i]
  globals.defaultIndex[i] = globals.defaultIndex[j]
  globals.defaultIndex[j] = t
}
function addCategory() {
  const v = newCategory.value.trim()
  if (!v) return
  if (v.length > 20) return message.warning('分类名称最多 20 个字')
  if (!globals.categories.includes(v)) globals.categories.push(v)
  newCategory.value = ''
}
function removeCategory(i) {
  if (globals.categories.length <= 1) return message.warning('至少保留一个分类')
  globals.categories.splice(i, 1)
}

watch(() => props.open, (v) => {
  if (v) { activeTab.value = props.tab || 'env'; load() }
})
</script>

<template>
  <a-modal
    :open="open"
    title="高级设置"
    :width="700"
    :footer="null"
    @cancel="emit('update:open', false)"
  >
    <a-tabs v-model:active-key="activeTab" size="small">
      <a-tab-pane key="env" tab="环境管理" />
      <a-tab-pane key="default" tab="默认站点" />
      <a-tab-pane key="doc" tab="默认文档" />
      <a-tab-pane key="category" tab="站点分类" />
    </a-tabs>

    <div class="adv-body">
      <!-- 环境管理 -->
      <div v-if="activeTab === 'env'">
        <div class="adv-title">已安装运行环境</div>
        <a-table :data-source="runtimes" :pagination="false" size="small" row-key="kind">
          <a-table-column title="环境" data-index="label" />
          <a-table-column title="版本">
            <template #default="{ record }">
              <span v-if="record.installed">{{ record.version || '已安装' }}</span>
              <span v-else class="adv-off">尚未安装</span>
            </template>
          </a-table-column>
          <a-table-column title="默认版本">
            <template #default="{ record }">
              <a-select
                v-if="record.installed"
                :value="defaultVersionMap[record.kind] || record.version"
                :options="[{ label: record.version, value: record.version }]"
                style="width:120px"
                @change="(v) => onSetDefault(record.kind, v)"
              />
              <span v-else class="adv-off">—</span>
            </template>
          </a-table-column>
          <a-table-column title="状态">
            <template #default="{ record }">
              <a-tag :color="record.installed ? 'green' : 'default'">{{ record.installed ? '正常' : '未安装' }}</a-tag>
            </template>
          </a-table-column>
        </a-table>
        <div class="adv-hint">系统自带环境不能卸载；如需其他版本或扩展，请到软件商店安装。</div>

        <div class="adv-title" style="margin-top:18px">Python 虚拟环境</div>
        <div class="adv-inline">
          <a-input v-model:value="venvForm.name" placeholder="虚拟环境名称" style="width:180px" />
          <a-input v-model:value="venvForm.packages" placeholder="依赖包（可选，空格分隔）" style="flex:1" />
          <a-button type="primary" @click="onCreateVenv">创建</a-button>
        </div>
        <a-table :data-source="globals.venvironments || []" :pagination="false" size="small" row-key="name" style="margin-top:10px">
          <a-table-column title="名称" data-index="name" />
          <a-table-column title="依赖" data-index="packages" />
          <a-table-column title="操作">
            <template #default="{ record }">
              <a-button type="link" danger size="small" @click="onRemoveVenv(record.name)">删除</a-button>
            </template>
          </a-table-column>
        </a-table>
      </div>

      <!-- 默认站点 -->
      <div v-else-if="activeTab === 'default'">
        <div class="adv-title">默认站点</div>
        <a-select
          v-model:value="globals.defaultSite"
          allow-clear
          placeholder="未设置"
          style="width:100%"
          :options="sites.map((s) => ({ value: s.domains?.[0] || s.name, label: s.name }))"
        />
        <div class="adv-hint">设置访问未绑定域名时的兜底站点。面板自身占用 80 端口默认入口，默认站点仅作配置记录。</div>
        <a-button type="primary" style="margin-top:12px" :loading="saving" @click="saveGlobals">保存</a-button>
      </div>

      <!-- 默认文档 -->
      <div v-else-if="activeTab === 'doc'">
        <div class="adv-title">默认文档（按优先级排序）</div>
        <div v-for="(item, i) in globals.defaultIndex || []" :key="item" class="adv-row">
          <span>{{ item }}</span>
          <div class="adv-ops">
            <a-button size="small" @click="moveDoc(i, -1)">上移</a-button>
            <a-button size="small" @click="moveDoc(i, 1)">下移</a-button>
            <a-button size="small" danger @click="removeDoc(i)">删除</a-button>
          </div>
        </div>
        <div class="adv-inline" style="margin-top:10px">
          <a-input v-model:value="newDoc" placeholder="如 index.html" style="flex:1" @press-enter="addDoc" />
          <a-button @click="addDoc">添加</a-button>
        </div>
        <a-button type="primary" style="margin-top:14px" :loading="saving" @click="saveGlobals">保存</a-button>
      </div>

      <!-- 站点分类 -->
      <div v-else>
        <div class="adv-title">站点分类</div>
        <div v-for="(item, i) in globals.categories || []" :key="item" class="adv-row">
          <span>{{ item }}</span>
          <a-button size="small" danger @click="removeCategory(i)">删除</a-button>
        </div>
        <div class="adv-inline" style="margin-top:10px">
          <a-input v-model:value="newCategory" placeholder="输入分类名称" style="flex:1" @press-enter="addCategory" />
          <a-button @click="addCategory">添加</a-button>
        </div>
        <a-button type="primary" style="margin-top:14px" :loading="saving" @click="saveGlobals">保存</a-button>
      </div>
    </div>
  </a-modal>
</template>

<style scoped>
.adv-body { min-height: 300px; padding-top: 6px; }
.adv-title { font-size: 14px; font-weight: 500; color: var(--p-text); margin-bottom: 10px; }
.adv-hint { margin-top: 8px; font-size: 12px; color: var(--p-text-muted); line-height: 1.6; }
.adv-off { color: var(--p-text-muted); }
.adv-inline { display: flex; gap: 8px; align-items: center; }
.adv-row {
  display: flex; align-items: center; justify-content: space-between;
  height: 38px; padding: 0 10px; border-bottom: 1px solid var(--p-border);
  font-size: 13px; color: var(--p-text);
}
.adv-ops { display: flex; gap: 6px; }
</style>
