<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { PlusOutlined, SearchOutlined, CopyOutlined } from '@ant-design/icons-vue'
import {
  backupRedis, deleteRedisKeys, fetchRedisBackups, fetchRedisKeys,
  fetchRedisStatus, flushRedisDB, saveRedisKey
} from '../../api/databases'

const status = reactive({ installed: false, running: false, version: '' })
const dbIndex = ref('0')
const keyword = ref('')
const queryKeyword = ref('')
const loading = ref(false)
const items = ref([])
const selectedKeys = ref([])

const dbOptions = Array.from({ length: 16 }, (_, i) => ({ value: String(i), label: `数据库 ${i}` }))
const columns = [
  { title: '键', dataIndex: 'key', key: 'key', width: 260, ellipsis: true },
  { title: '值', dataIndex: 'value', key: 'value', ellipsis: true },
  { title: '数据类型', dataIndex: 'type', key: 'type', width: 110 },
  { title: '数据长度', dataIndex: 'length', key: 'length', width: 100 },
  { title: '有效期', key: 'ttl', width: 110 },
  { title: '操作', key: 'action', width: 160, fixed: 'right' }
]

const keyDialog = reactive({ open: false, editing: false, key: '', value: '', ttl: 0, db: '0' })
const flushDialog = reactive({ open: false, db: '0' })
const remoteDialog = reactive({ open: false, items: [] })
const backupDialog = reactive({ open: false, items: [], loading: false })

const filtered = computed(() => {
  const q = queryKeyword.value.trim().toLowerCase()
  if (!q) return items.value
  return items.value.filter((i) => String(i.key).toLowerCase().includes(q))
})

async function loadStatus() {
  try {
    Object.assign(status, await fetchRedisStatus())
  } catch (e) {
    status.installed = false
  }
  if (status.installed && status.running) await loadKeys()
}

async function loadKeys() {
  loading.value = true
  try {
    const data = await fetchRedisKeys(dbIndex.value)
    items.value = data.items || []
    selectedKeys.value = []
  } catch (e) {
    message.error(e.message || '无法读取 Redis 键')
  } finally {
    loading.value = false
  }
}

function onSearch() {
  queryKeyword.value = keyword.value.trim()
}

function openAdd() {
  Object.assign(keyDialog, { open: true, editing: false, key: '', value: '', ttl: 0, db: dbIndex.value })
}

function openEdit(row) {
  Object.assign(keyDialog, { open: true, editing: true, key: row.key, value: row.value || '', ttl: 0, db: dbIndex.value })
}

async function saveKey() {
  if (!keyDialog.key.trim()) return message.warning('请填写键')
  try {
    await saveRedisKey({ db: keyDialog.db, key: keyDialog.key.trim(), value: keyDialog.value, ttl: Number(keyDialog.ttl) || 0 })
    message.success(keyDialog.editing ? '已保存' : '已添加')
    keyDialog.open = false
    loadKeys()
  } catch (e) {
    message.error(e.message || '保存键失败')
  }
}

function copyKey(key) {
  navigator.clipboard?.writeText(key).then(() => message.success('已复制')).catch(() => message.error('复制失败'))
}

function delKeys(keys) {
  if (!keys.length) return message.warning('请选择要删除的键')
  Modal.confirm({
    title: keys.length === 1 ? `删除键 ${keys[0]}？` : `删除已选 ${keys.length} 个键？`,
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => {
      await deleteRedisKeys({ db: dbIndex.value, keys })
      message.success('已删除')
      loadKeys()
    }
  })
}

function confirmFlush() {
  Modal.confirm({
    title: `清空 [数据库 ${flushDialog.db}] 数据库`,
    content: '清空后这些库里的键都会删除。',
    okText: '确定', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => {
      await flushRedisDB(flushDialog.db)
      message.success('已清空')
      await loadKeys()
    }
  })
}

async function openBackups() {
  backupDialog.open = true
  backupDialog.loading = true
  try {
    const data = await fetchRedisBackups()
    backupDialog.items = data.items || []
  } catch (e) {
    message.error('无法读取备份')
  } finally {
    backupDialog.loading = false
  }
}

async function doBackup() {
  try {
    const r = await backupRedis()
    message.success(r.message || '备份已完成')
    openBackups()
  } catch (e) {
    message.error('备份失败')
  }
}

function goStore() {
  location.hash = '#/server/store'
}

function formatTime(ts) {
  if (!ts) return '-'
  return new Date(ts * 1000).toLocaleString('zh-CN', { hour12: false })
}

onMounted(loadStatus)
</script>

<template>
  <div class="redis-page">
    <div v-if="!status.installed" class="p-box redis-empty-box">
      <div class="empty-icon">!</div>
      <div class="empty-title">未安装 Redis</div>
      <div class="empty-desc">软件商店安装 Redis 后，可以在这里按库管理键、清空、备份和远程 Redis。</div>
      <a-button type="primary" class="empty-btn" @click="goStore">去软件商店安装</a-button>
    </div>

    <template v-else>
      <div class="p-box redis-shell">
        <div class="redis-toolbar">
          <div class="toolbar-left">
            <a-button type="primary" class="op-btn" @click="openAdd"><template #icon><PlusOutlined /></template>添加键</a-button>
            <a-button class="op-btn" @click="remoteDialog.open = true">远程数据库</a-button>
            <a-button class="op-btn" @click="openBackups">备份列表</a-button>
            <a-button class="op-btn" @click="flushDialog.open = true">清空数据库</a-button>
          </div>
          <div class="toolbar-right">
            <span class="db-hint">当前操作都关联到</span>
            <a-select v-model:value="dbIndex" :options="dbOptions" class="db-select" @change="loadKeys" />
            <a-input v-model:value="keyword" placeholder="搜索键" class="search-input" allow-clear @press-enter="onSearch" />
            <a-button class="op-btn" @click="onSearch"><template #icon><SearchOutlined /></template>搜索</a-button>
          </div>
        </div>
        <div class="redis-table">
          <a-table
            :columns="columns" :data-source="filtered" :loading="loading"
            :pagination="false" :scroll="{ x: 900 }" row-key="key"
            :row-selection="{ selectedRowKeys: selectedKeys, onChange: (k) => selectedKeys = k }"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'ttl'">
                <span class="cell-muted">{{ record.ttl === '-1' || record.ttl === -1 ? '永久' : record.ttl + ' 秒' }}</span>
              </template>
              <template v-if="column.key === 'action'">
                <div class="row-actions">
                  <button class="row-btn" @click="copyKey(record.key)">复制</button>
                  <button class="row-btn" @click="openEdit(record)">编辑</button>
                  <button class="row-btn btn-danger" @click="delKeys([record.key])">删除</button>
                </div>
              </template>
            </template>
          </a-table>
        </div>
        <div class="redis-footer">
          <a-button class="op-btn" @click="delKeys(selectedKeys)">删除所选</a-button>
          <span class="footer-total">共 {{ filtered.length }} 条</span>
        </div>
      </div>
    </template>

    <a-modal v-model:open="keyDialog.open" :title="keyDialog.editing ? `编辑键 [${keyDialog.key}]` : `添加键到 [数据库 ${keyDialog.db}]`" ok-text="保存" cancel-text="取消" @ok="saveKey">
      <a-form layout="vertical">
        <a-form-item label="数据库"><a-select v-model:value="keyDialog.db" :options="dbOptions" :disabled="keyDialog.editing" /></a-form-item>
        <a-form-item label="请输入键名"><a-input v-model:value="keyDialog.key" :disabled="keyDialog.editing" /></a-form-item>
        <a-form-item label="请输入值"><a-textarea v-model:value="keyDialog.value" :rows="4" /></a-form-item>
        <a-form-item label="有效期（秒）"><a-input-number v-model:value="keyDialog.ttl" :min="0" style="width: 100%" /></a-form-item>
      </a-form>
      <div class="dialog-tip">0 表示永久。这里写入的是字符串；哈希、列表、集合和有序集合只在列表中查看和删除。</div>
    </a-modal>

    <a-modal v-model:open="flushDialog.open" :title="`清空 [数据库 ${flushDialog.db}] 数据库`" ok-text="确定" cancel-text="取消" :ok-button-props="{ danger: true }" @ok="confirmFlush">
      <a-form layout="vertical"><a-form-item label="数据库"><a-select v-model:value="flushDialog.db" :options="dbOptions" /></a-form-item></a-form>
    </a-modal>

    <a-modal v-model:open="backupDialog.open" title="Redis 备份列表" :footer="null" width="640">
      <div class="backup-bar"><a-button type="primary" class="op-btn" @click="doBackup"><template #icon><PlusOutlined /></template>备份</a-button></div>
      <a-table :columns="[
        { title: '备份名称', dataIndex: 'name', key: 'name' },
        { title: '大小', key: 'size', width: 110 },
        { title: '备份时间', key: 'time', width: 170 }
      ]" :data-source="backupDialog.items" :loading="backupDialog.loading" :pagination="false" row-key="name" size="small">
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'size'">{{ (record.size / 1024).toFixed(1) }} KB</template>
          <template v-if="column.key === 'time'">{{ formatTime(record.time) }}</template>
        </template>
      </a-table>
    </a-modal>

    <a-modal v-model:open="remoteDialog.open" title="远程 Redis" :footer="null" width="620">
      <div class="dialog-tip">远程 Redis 暂不支持在这里备份。</div>
      <a-empty v-if="!remoteDialog.items.length" description="暂无远程 Redis" />
    </a-modal>
  </div>
</template>

<style scoped>
.redis-page { display: flex; flex-direction: column; gap: 12px; }
.redis-empty-box {
  display: flex; flex-direction: column; align-items: center; justify-content: center;
  padding: 72px 24px; text-align: center;
}
.empty-icon {
  width: 52px; height: 52px; border-radius: 50%; display: flex; align-items: center; justify-content: center;
  background: var(--p-primary); color: #fff; font-size: 26px; font-weight: 700; margin-bottom: 16px;
}
.empty-title { font-size: 18px; font-weight: 600; color: var(--p-text); margin-bottom: 8px; }
.empty-desc { font-size: 13px; color: var(--p-text-secondary); margin-bottom: 20px; }
.empty-btn { height: 34px; }
.redis-shell { overflow: hidden; }
.redis-toolbar, .redis-footer {
  display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap;
  gap: 10px 16px; padding: 12px 16px;
}
.toolbar-left, .toolbar-right { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.op-btn { height: 32px; }
.db-hint, .footer-total { font-size: 13px; color: var(--p-text-secondary); }
.db-select { width: 130px; }
.search-input { width: 200px; }
.redis-table :deep(.ant-table-wrapper .ant-table .ant-table-thead > tr > th) {
  font-size: 13px; font-weight: 500; color: var(--p-text-secondary);
  background: transparent; border-bottom: 1px solid var(--p-border); padding: 13px 14px;
}
.redis-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr > td) {
  font-size: 14px; padding: 13px 14px; border-bottom: 1px solid var(--p-border);
}
.redis-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr:hover > td) { background: var(--p-surface-hover); }
.redis-table :deep(.ant-table-wrapper),
.redis-table :deep(.ant-spin-nested-loading),
.redis-table :deep(.ant-spin-container) { background: transparent; }
.redis-footer { border-top: 1px solid var(--p-border); }
.row-actions { display: flex; align-items: center; gap: 12px; }
.row-btn { background: none; border: 0; padding: 0; cursor: pointer; color: var(--p-primary); font-size: 13px; }
.row-btn.btn-danger { color: var(--p-danger); }
.cell-muted { color: var(--p-text-secondary); font-size: 13px; }
.dialog-tip { font-size: 12px; color: var(--p-text-muted); line-height: 1.6; margin-top: 8px; }
.backup-bar { margin-bottom: 12px; }
</style>
