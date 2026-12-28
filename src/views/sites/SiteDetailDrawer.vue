<script setup>
import { reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import StatusTag from '../../components/StatusTag.vue'
import { fetchSiteConfig, saveSiteConfig } from '../../api/sites'

const props = defineProps({
  open: { type: Boolean, default: false },
  site: { type: Object, default: null }
})
const emit = defineEmits(['update:open', 'edit'])

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('basic')
const config = reactive({})

function formatDate(ts) {
  if (!ts) return '—'
  return new Date(ts).toLocaleDateString('zh-CN')
}

watch(() => props.open, async (v) => {
  if (!v || !props.site) return
  activeTab.value = 'basic'
  loading.value = true
  try {
    Object.assign(config, await fetchSiteConfig(props.site.id))
  } catch (e) {
    message.error(e.message || '加载配置失败')
  } finally {
    loading.value = false
  }
})

function close() {
  emit('update:open', false)
}

async function save() {
  if (!props.site) return
  saving.value = true
  try {
    await saveSiteConfig(props.site.id, { ...config })
    message.success('站点配置已保存')
  } catch (e) {
    message.error(e.message || '保存失败')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <a-drawer
    :open="open"
    :width="760"
    :title="site ? `${site.name} · 站点管理` : '站点管理'"
    :footer-style="{ textAlign: 'right' }"
    @close="close"
  >
    <template #extra>
      <a-space v-if="site">
        <StatusTag :status="site.status" />
        <a-button size="small" @click="emit('edit', site)">编辑基础信息</a-button>
      </a-space>
    </template>

    <a-spin :spinning="loading">
      <a-tabs v-if="site" v-model:activeKey="activeTab" size="small">
        <a-tab-pane key="basic" tab="基本设置">
          <a-descriptions :column="2" bordered size="small" class="meta-desc">
            <a-descriptions-item label="站点名称">{{ site.name }}</a-descriptions-item>
            <a-descriptions-item label="运行状态"><StatusTag :status="site.status" /></a-descriptions-item>
            <a-descriptions-item label="绑定域名" :span="2">{{ site.domains.join('、') }}</a-descriptions-item>
            <a-descriptions-item label="网站根目录" :span="2">{{ site.root }}</a-descriptions-item>
            <a-descriptions-item label="运行环境">
              {{ site.runtime }} {{ site.runtimeVersion }}
              <span v-if="site.proxyTarget" class="p-muted"> → {{ site.proxyTarget }}</span>
            </a-descriptions-item>
            <a-descriptions-item label="HTTPS">{{ site.ssl ? '已启用' : '未启用' }}</a-descriptions-item>
            <a-descriptions-item label="创建时间">{{ formatDate(site.createdAt) }}</a-descriptions-item>
            <a-descriptions-item label="站点到期">{{ formatDate(site.expireAt) }}</a-descriptions-item>
            <a-descriptions-item label="备注" :span="2">{{ site.remark || '—' }}</a-descriptions-item>
          </a-descriptions>
        </a-tab-pane>

        <a-tab-pane key="runtime" tab="运行配置">
          <a-form layout="vertical" class="config-form">
            <a-form-item label="默认首页（逗号分隔）">
              <a-input v-model:value="config.index" />
            </a-form-item>
            <a-form-item label="伪静态规则">
              <a-textarea v-model:value="config.rewrite" :rows="5" placeholder="Nginx rewrite 规则" />
            </a-form-item>
            <a-row :gutter="12">
              <a-col :span="12"><a-form-item label="目录列表"><a-switch v-model:checked="config.directoryListing" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="防盗链"><a-switch v-model:checked="config.antiHotlink" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="GZIP 压缩"><a-switch v-model:checked="config.gzip" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="最大上传体积"><a-input v-model:value="config.maxBodySize" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="访问日志"><a-switch v-model:checked="config.accessLog" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="错误日志"><a-switch v-model:checked="config.errorLog" /></a-form-item></a-col>
            </a-row>
          </a-form>
        </a-tab-pane>

        <a-tab-pane key="ssl" tab="SSL">
          <a-descriptions :column="2" bordered size="small">
            <a-descriptions-item label="证书状态">{{ site.ssl ? '已部署' : '未部署' }}</a-descriptions-item>
            <a-descriptions-item label="证书到期">{{ formatDate(site.sslExpireAt) }}</a-descriptions-item>
          </a-descriptions>
          <div class="p-muted tab-hint">证书申请与部署接口（POST /api/sites/:id/ssl）在 SSL 模块开发时接入。</div>
        </a-tab-pane>

        <a-tab-pane key="logs" tab="日志">
          <div class="p-muted tab-hint">访问日志 / 错误日志面板将在日志模块开发时接入（GET /api/sites/:id/logs）。</div>
        </a-tab-pane>

        <a-tab-pane key="backup" tab="备份">
          <div class="p-muted tab-hint">站点文件与数据库备份将在备份能力开发时接入。</div>
        </a-tab-pane>
      </a-tabs>
    </a-spin>

    <template #footer>
      <a-space>
        <a-button @click="close">关闭</a-button>
        <a-button type="primary" :loading="saving" @click="save">保存配置</a-button>
      </a-space>
    </template>
  </a-drawer>
</template>

<style scoped>
.meta-desc { margin-top: 4px; }
.config-form { padding-top: 10px; }
.tab-hint { margin-top: 12px; font-size: 15px; }
</style>
