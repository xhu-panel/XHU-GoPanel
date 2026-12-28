<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import { message, Modal } from 'ant-design-vue'
import {
  ArrowLeftOutlined, ReloadOutlined, SearchOutlined, UploadOutlined, PlusOutlined,
  DeleteOutlined, CopyOutlined, DownloadOutlined, EditOutlined, LockOutlined,
  InboxOutlined, FolderOutlined, FileTextOutlined, ScissorOutlined, FileZipOutlined, DownOutlined
} from '@ant-design/icons-vue'
import {
  clearFileTrashAll, clearFileTrashItem, compressFiles, createFileEntry, downloadFile,
  downloadFilesArchive, extractFile, fetchDirectory, fetchFileContent, fetchFileTrash,
  renameFile, restoreFileTrash, saveFileContent, savePermissions, searchFiles,
  transferFiles, trashFiles, uploadFile, getFileScope, setFileScope
} from '../../api/files'

const currentPath = ref('')
const rootPath = ref('')
const fileScope = ref(getFileScope())
const pathInput = ref('')
const keyword = ref('')
const viewMode = ref('list')
const loading = ref(false)
const searching = ref(false)
const entries = ref([])
const selectedPaths = ref([])
const clipboard = reactive({ paths: [], move: false })

const uploadDialog = reactive({ open: false, busy: false })
const createDialog = reactive({ open: false, kind: 'dir', name: '' })
const renameDialog = reactive({ open: false, path: '', name: '' })
const trashDialog = reactive({ open: false, items: [], loading: false })
const permDialog = reactive({ open: false, entry: null, mode: '755', owner: '', group: '', recursive: false })
const editorDialog = reactive({ open: false, path: '', content: '', revision: '', saving: false })

const columns = [
  { title: '文件名', dataIndex: 'name', key: 'name' },
  { title: '权限/所有者', key: 'perm', width: 160 },
  { title: '大小', dataIndex: 'size', key: 'size', width: 100 },
  { title: '修改时间', dataIndex: 'mtime', key: 'mtime', width: 165 },
  { title: '备注', key: 'ps', width: 120 },
  { title: '操作', key: 'op', width: 250, fixed: 'right' }
]

const filtered = computed(() => {
  const q = keyword.value.trim().toLowerCase()
  if (!searching.value || !q) return entries.value
  return entries.value
})
const breadcrumbs = computed(() => {
  const base = rootPath.value || (fileScope.value === 'system' ? '/' : '/www/wwwroot')
  const label = base === '/' ? '系统根目录' : '网站目录'
  if (!currentPath.value || currentPath.value === base) return [{ name: label, path: base }]
  const rel = currentPath.value.startsWith(base === '/' ? '/' : base + '/')
    ? currentPath.value.slice(base === '/' ? 1 : base.length + 1)
    : currentPath.value.replace(/^\//, '')
  const parts = rel.split('/').filter(Boolean)
  const out = [{ name: label, path: base }]
  parts.forEach((name, i) => out.push({ name, path: (base === '/' ? '' : base) + '/' + parts.slice(0, i + 1).join('/') }))
  return out
})

function fmtSize(bytes) {
  if (bytes === null || bytes === undefined) return '-'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const idx = bytes ? Math.min(units.length - 1, Math.floor(Math.log(bytes) / Math.log(1024))) : 0
  return `${Number((bytes / 1024 ** idx).toFixed(idx ? 2 : 0))} ${units[idx]}`
}
function fmtTime(ts) {
  if (!ts) return '-'
  const d = new Date(ts * 1000)
  const p = (n) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}
function joinPath(base, name) {
  return base === '/' ? `/${name}` : `${base.replace(/\/$/, '')}/${name}`
}

async function load() {
  loading.value = true
  try {
    const data = await fetchDirectory(currentPath.value)
    rootPath.value = data.root || (data.scope === 'system' ? '/' : '/www/wwwroot')
    fileScope.value = data.scope || (rootPath.value === '/' ? 'system' : 'site')
    setFileScope(fileScope.value)
    currentPath.value = data.absolutePath || rootPath.value
    pathInput.value = currentPath.value
    entries.value = (data.entries || []).map((e) => ({ ...e, sizeText: e.kind === 'dir' ? '-' : fmtSize(e.size) }))
    selectedPaths.value = selectedPaths.value.filter((p) => entries.value.some((e) => e.path === p))
    searching.value = false
  } catch (e) {
    message.error(e.message || '无法读取目录')
  } finally {
    loading.value = false
  }
}
function goPath(path) {
  currentPath.value = path || rootPath.value || ''
  keyword.value = ''
  load()
}
function goUp() {
  if (!currentPath.value || currentPath.value === rootPath.value || currentPath.value === '/') {
    goPath(rootPath.value)
    return
  }
  const parts = currentPath.value.replace(/\/+$/, '').split('/')
  parts.pop()
  goPath(parts.join('/') || '/')
}
function goHome() {
  goPath(rootPath.value || (fileScope.value === 'system' ? '/' : '/www/wwwroot'))
}
function switchScope(scope) {
  setFileScope(scope)
  fileScope.value = scope
  goPath(scope === 'system' ? '/' : '/www/wwwroot')
}
async function onSearch() {
  const q = keyword.value.trim()
  if (!q) return message.info('请输入要搜索的内容')
  loading.value = true
  try {
    const data = await searchFiles({ path: currentPath.value, keyword: q, recursive: true, content: true })
    entries.value = (data.entries || []).map((e) => ({ ...e, sizeText: e.kind === 'dir' ? '-' : fmtSize(e.size) }))
    selectedPaths.value = []
    searching.value = true
    if (data.limited) message.warning('搜索结果已截断，仅显示前 500 条')
  } catch (e) {
    message.error(e.message || '搜索失败')
  } finally {
    loading.value = false
  }
}

async function openEntry(row) {
  if (row.kind === 'dir') {
    goPath(row.path)
    return
  }
  try {
    const data = await fetchFileContent(row.path)
    Object.assign(editorDialog, { open: true, path: row.path, content: data.content || '', revision: data.revision || '', saving: false })
  } catch (e) {
    message.error(e.message || '无法打开文件')
  }
}
async function saveContent() {
  editorDialog.saving = true
  try {
    await saveFileContent({ path: editorDialog.path, revision: editorDialog.revision, content: editorDialog.content })
    message.success('文件已保存')
    editorDialog.open = false
    load()
  } catch (e) {
    message.error(e.message || '保存失败')
  } finally {
    editorDialog.saving = false
  }
}

function onNewMenu({ key }) {
  Object.assign(createDialog, { open: true, kind: key, name: '' })
}
async function submitCreate() {
  const name = createDialog.name.trim()
  if (!name) return message.warning('请填写名称')
  if (/[\\/]/.test(name) || name === '.' || name === '..') return message.warning('名称不能包含路径')
  try {
    await createFileEntry(joinPath(currentPath.value, name), createDialog.kind)
    message.success(`${createDialog.kind === 'dir' ? '目录' : '文件'} ${name} 已创建`)
    createDialog.open = false
    load()
  } catch (e) {
    message.error(e.message || '创建失败')
  }
}

function openRename(row) {
  if (!row) return message.warning('请先勾选文件')
  Object.assign(renameDialog, { open: true, path: row.path, name: row.name })
}
async function submitRename() {
  const name = renameDialog.name.trim()
  if (!name) return message.warning('请填写名称')
  if (/[\\/]/.test(name) || name === '.' || name === '..') return message.warning('名称不能包含路径')
  try {
    await renameFile(renameDialog.path, name)
    message.success('已重命名')
    renameDialog.open = false
    load()
  } catch (e) { message.error(e.message || '重命名失败') }
}

function setClipboard(move, paths = selectedPaths.value) {
  if (!paths.length) return message.warning('请先勾选文件')
  Object.assign(clipboard, { paths: [...paths], move })
  message.success(move ? '已剪切' : '已复制')
}
async function pasteClipboard() {
  if (!clipboard.paths.length) return message.warning('剪切板为空')
  try {
    const r = await transferFiles(clipboard.paths, currentPath.value, clipboard.move)
    message.success('已粘贴')
    if (clipboard.move) clipboard.paths = []
    load()
  } catch (e) { message.error(e.message || '粘贴失败') }
}

async function doCompress() {
  if (!selectedPaths.value.length) return message.warning('请先勾选文件')
  try {
    await compressFiles({ path: currentPath.value, name: 'files.zip', paths: selectedPaths.value })
    message.success('已压缩')
    selectedPaths.value = []
    load()
  } catch (e) { message.error(e.message || '压缩失败') }
}
async function doExtract() {
  const target = entries.value.find((e) => selectedPaths.value.includes(e.path) && /\.(zip|tar\.gz|tgz)$/i.test(e.name))
  if (!target) return message.warning('请先勾选 zip 或 tar.gz 压缩包')
  try {
    await extractFile({ path: target.path, name: target.name })
    message.success('已解压')
    load()
  } catch (e) { message.error(e.message || '解压失败') }
}

function confirmDelete(paths) {
  if (!paths.length) return message.warning('请先勾选文件')
  Modal.confirm({
    title: `删除选中的 ${paths.length} 项？`,
    content: '将移入回收站。',
    okText: '删除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => {
      try {
        await trashFiles(paths)
        message.success('已移入回收站')
        selectedPaths.value = []
        load()
      } catch (e) { message.error(e.message || '删除失败') }
    }
  })
}

async function onUpload(file) {
  uploadDialog.busy = true
  try {
    await uploadFile(file, currentPath.value)
    message.success(`已上传 ${file.name}`)
    load()
  } catch (e) {
    message.error(e.message || `上传 ${file.name} 失败`)
  } finally {
    uploadDialog.busy = false
  }
  return false
}

async function openTrash() {
  Object.assign(trashDialog, { open: true, items: [], loading: true })
  try {
    const d = await fetchFileTrash()
    trashDialog.items = d.items || []
  } catch (e) { message.error('无法读取回收站') }
  finally { trashDialog.loading = false }
}
async function restoreTrash(id) {
  try {
    await restoreFileTrash(id)
    message.success('已还原')
    openTrash()
    load()
  } catch (e) { message.error(e.message || '还原失败') }
}
function clearTrash(id) {
  Modal.confirm({
    title: '清除这条回收站记录？', okText: '清除', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => { await clearFileTrashItem(id); message.success('已清除'); openTrash() }
  })
}
function clearAllTrash() {
  Modal.confirm({
    title: '清空回收站？', content: '回收站中的文件将被永久删除。',
    okText: '清空', okButtonProps: { danger: true }, cancelText: '取消',
    onOk: async () => { await clearFileTrashAll(); message.success('回收站已清空'); openTrash() }
  })
}

function openPerm(row) {
  Object.assign(permDialog, {
    open: true, entry: row, mode: row.mode || '755',
    owner: row.owner || '', group: row.group || '', recursive: false
  })
}
async function submitPerm() {
  try {
    await savePermissions({
      path: permDialog.entry.path, mode: permDialog.mode,
      owner: permDialog.owner, group: permDialog.group, recursive: permDialog.recursive
    })
    message.success('权限已保存')
    permDialog.open = false
    load()
  } catch (e) { message.error(e.message || '保存权限失败') }
}

async function onDownload(row) {
  try {
    if (row) await downloadFile(row.path)
    else await downloadFilesArchive(selectedPaths.value)
    message.success('已开始下载')
  } catch (e) { message.error(e.message || '下载失败') }
}

onMounted(load)
</script>

<template>
  <div class="file-page">
    <div class="p-box file-shell">
      <div class="file-path-bar">
        <a-dropdown>
          <a-button size="small" class="scope-btn">
            {{ fileScope === 'system' ? '系统根目录' : '网站目录' }}
            <DownOutlined />
          </a-button>
          <template #overlay>
            <a-menu @click="({ key }) => switchScope(key)">
              <a-menu-item key="site">网站目录（/www/wwwroot）</a-menu-item>
              <a-menu-item key="system">系统根目录（/）</a-menu-item>
            </a-menu>
          </template>
        </a-dropdown>
        <a-button size="small" class="path-btn icon-only" title="返回上级" @click="goUp">
          <template #icon><ArrowLeftOutlined /></template>
        </a-button>
        <a-input v-model:value="pathInput" class="path-input" allow-clear @press-enter="goPath(pathInput)" />
        <a-button size="small" class="path-btn icon-only" title="刷新" @click="load">
          <template #icon><ReloadOutlined /></template>
        </a-button>
        <div class="file-search">
          <a-input v-model:value="keyword" placeholder="搜索文件内容" allow-clear @press-enter="onSearch" />
          <button class="file-search-go" title="搜索" @click="onSearch"><SearchOutlined /></button>
        </div>
      </div>

      <div class="file-toolbar">
        <div class="toolbar-left">
          <a-button type="primary" class="op-btn" @click="uploadDialog.open = true">
            <template #icon><UploadOutlined /></template>上传
          </a-button>
          <a-dropdown>
            <a-button class="op-btn"><template #icon><PlusOutlined /></template>新建</a-button>
            <template #overlay>
              <a-menu @click="onNewMenu">
                <a-menu-item key="dir">新建目录</a-menu-item>
                <a-menu-item key="file">新建空白文件</a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
          <a-button class="op-btn" @click="onSearch">搜索内容</a-button>
          <a-button class="op-btn" @click="goHome">收藏夹</a-button>
          <a-button class="op-btn" @click="openTrash">
            <template #icon><DeleteOutlined /></template>回收站
          </a-button>
        </div>
        <a-radio-group v-model:value="viewMode" size="small" button-style="solid">
          <a-radio-button value="list">列表</a-radio-button>
          <a-radio-button value="icon">图标</a-radio-button>
        </a-radio-group>
      </div>

      <div class="file-breadcrumb">
        <a-breadcrumb v-if="!searching">
          <a-breadcrumb-item v-for="(crumb, idx) in breadcrumbs" :key="crumb.path">
            <a @click="goPath(crumb.path)">{{ crumb.name }}</a>
          </a-breadcrumb-item>
        </a-breadcrumb>
        <span v-else class="search-tip">搜索结果，点击「收藏夹」或目录返回浏览</span>
      </div>

      <div v-if="viewMode === 'list'" class="file-table">
        <a-table
          :columns="columns" :data-source="filtered" :loading="loading"
          :pagination="false" row-key="path" :scroll="{ x: 1000 }"
          :row-selection="{ selectedRowKeys: selectedPaths, onChange: (k) => selectedPaths = k }"
          :custom-row="(record) => ({ onDblclick: () => openEntry(record) })"
        >
          <template #bodyCell="{ column, record }">
            <template v-if="column.key === 'name'">
              <a class="file-name" @click="openEntry(record)">
                <FolderOutlined v-if="record.kind === 'dir'" class="entry-icon dir" />
                <FileTextOutlined v-else class="entry-icon" />
                <span>{{ record.name }}</span>
              </a>
            </template>
            <template v-if="column.key === 'perm'">
              <span class="cell-muted">{{ record.mode }} / {{ record.owner }}</span>
            </template>
            <template v-if="column.key === 'size'">
              <span class="cell-muted">{{ record.sizeText }}</span>
            </template>
            <template v-if="column.key === 'mtime'">
              <span class="cell-muted">{{ fmtTime(record.mtime) }}</span>
            </template>
            <template v-if="column.key === 'ps'"><span class="cell-muted">-</span></template>
            <template v-if="column.key === 'op'">
              <div class="row-actions">
                <button class="row-btn" @click="setClipboard(false, [record.path])">复制</button>
                <button class="row-btn" @click="setClipboard(true, [record.path])">剪切</button>
                <button class="row-btn" @click="openPerm(record)">权限</button>
                <button class="row-btn" @click="openRename(record)">重命名</button>
                <button class="row-btn" @click="onDownload(record)">下载</button>
                <button class="row-btn btn-danger" @click="confirmDelete([record.path])">删除</button>
              </div>
            </template>
          </template>
        </a-table>
      </div>

      <div v-else class="file-icons">
        <div v-for="item in filtered" :key="item.path" class="file-icon-card" :class="{ selected: selectedPaths.includes(item.path) }" @dblclick="openEntry(item)">
          <div class="icon-glyph">
            <FolderOutlined v-if="item.kind === 'dir'" class="dir" />
            <FileTextOutlined v-else />
          </div>
          <div class="icon-name" :title="item.name">{{ item.name }}</div>
          <div class="icon-meta">{{ item.sizeText }} · {{ fmtTime(item.mtime) }}</div>
        </div>
        <div v-if="!filtered.length" class="icon-empty">当前目录为空</div>
      </div>

      <div class="file-batch-bar">
        <div class="batch-actions">
          <a-button size="small" @click="setClipboard(false)"><template #icon><CopyOutlined /></template>复制</a-button>
          <a-button size="small" @click="setClipboard(true)"><template #icon><ScissorOutlined /></template>剪切</a-button>
          <a-button v-if="clipboard.paths.length" size="small" @click="pasteClipboard">粘贴</a-button>
          <a-button size="small" @click="doCompress"><template #icon><FileZipOutlined /></template>压缩</a-button>
          <a-button size="small" @click="doExtract">解压</a-button>
          <a-button size="small" @click="onDownload(null)"><template #icon><DownloadOutlined /></template>下载</a-button>
          <a-button size="small" danger @click="confirmDelete(selectedPaths)"><template #icon><DeleteOutlined /></template>删除</a-button>
        </div>
        <span class="batch-total">共 {{ filtered.length }} 项</span>
      </div>
    </div>

    <!-- 上传文件 -->
    <a-modal v-model:open="uploadDialog.open" title="上传文件" :footer="null" width="480" wrap-class-name="panel-modal">
      <a-upload-dragger :show-upload-list="false" :before-upload="onUpload" :disabled="uploadDialog.busy">
        <p class="upload-hint"><InboxOutlined style="font-size: 32px; color: var(--p-primary)" /></p>
        <p>把文件拖到这里，或点击选择</p>
        <p class="dialog-tip">当前目录：{{ currentPath }}</p>
      </a-upload-dragger>
    </a-modal>

    <!-- 新建目录 / 文件 -->
    <a-modal
      v-model:open="createDialog.open" :title="createDialog.kind === 'dir' ? '新建目录' : '新建文件'"
      ok-text="创建" cancel-text="取消" width="480" @ok="submitCreate"
    >
      <a-form layout="vertical">
        <a-form-item label="名称"><a-input v-model:value="createDialog.name" /></a-form-item>
      </a-form>
    </a-modal>

    <!-- 重命名 -->
    <a-modal v-model:open="renameDialog.open" title="重命名" ok-text="保存" cancel-text="取消" width="480" @ok="submitRename">
      <a-form layout="vertical">
        <a-form-item label="名称"><a-input v-model:value="renameDialog.name" /></a-form-item>
      </a-form>
    </a-modal>

    <!-- 回收站 -->
    <a-modal v-model:open="trashDialog.open" title="回收站" :footer="null" width="760" wrap-class-name="panel-modal">
      <div class="modal-toolbar">
        <a-button danger @click="clearAllTrash">清空回收站</a-button>
      </div>
      <a-table
        :columns="[
          { title: '名称', key: 'name', ellipsis: true },
          { title: '原路径', dataIndex: 'path', key: 'path', ellipsis: true },
          { title: '大小', key: 'size', width: 90 },
          { title: '删除时间', key: 'time', width: 160 },
          { title: '操作', key: 'op', width: 120, align: 'right' }
        ]"
        :data-source="trashDialog.items" :loading="trashDialog.loading" :pagination="false" row-key="id" size="small"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">{{ record.name }}</template>
          <template v-if="column.key === 'size'">{{ record.directory ? '-' : fmtSize(record.size) }}</template>
          <template v-if="column.key === 'time'">{{ fmtTime(record.deletedAt) }}</template>
          <template v-if="column.key === 'op'">
            <div class="row-actions right">
              <button class="row-btn" @click="restoreTrash(record.id)">还原</button>
              <button class="row-btn btn-danger" @click="clearTrash(record.id)">清除</button>
            </div>
          </template>
        </template>
      </a-table>
    </a-modal>

    <!-- 设置权限 -->
    <a-modal
      v-model:open="permDialog.open" :title="`设置权限 [${permDialog.entry?.name || ''}]`"
      ok-text="保存" cancel-text="取消" width="480" @ok="submitPerm"
    >
      <a-form layout="vertical">
        <a-form-item label="权限">
          <a-input v-model:value="permDialog.mode" style="width: 140px" />
        </a-form-item>
        <a-form-item label="所有者">
          <a-input v-model:value="permDialog.owner" style="width: 140px" disabled />
        </a-form-item>
        <a-form-item label="用户组">
          <a-input v-model:value="permDialog.group" style="width: 140px" disabled />
        </a-form-item>
        <a-form-item>
          <a-checkbox v-model:checked="permDialog.recursive">应用到子目录和文件</a-checkbox>
        </a-form-item>
      </a-form>
    </a-modal>

    <!-- 文件内容编辑 -->
    <a-modal
      v-model:open="editorDialog.open" :title="editorDialog.path" ok-text="保存" cancel-text="取消"
      width="860" :confirm-loading="editorDialog.saving" wrap-class-name="panel-modal" @ok="saveContent"
    >
      <p class="editor-tip">提示：Ctrl+F 搜索，Ctrl+S 保存</p>
      <textarea
        v-model="editorDialog.content" class="file-editor"
        spellcheck="false" @keydown.ctrl.s.prevent="saveContent"
      />
    </a-modal>
  </div>
</template>

<style scoped>
.file-page { display: flex; flex-direction: column; gap: 12px; }
.file-shell { overflow: hidden; }
.file-path-bar {
  display: flex; align-items: center; gap: 8px;
  padding: 12px 16px; border-bottom: 1px solid var(--p-border);
}
.path-btn.icon-only { width: 32px; padding: 0; }
.scope-btn { flex: 0 0 auto; }
.path-input { flex: 1; max-width: 520px; }
.file-search { display: flex; align-items: center; margin-left: auto; width: 280px; }
.file-search .ant-input-affix-wrapper { border-radius: 6px 0 0 6px; }
.file-search-go {
  height: 32px; width: 36px; flex: 0 0 36px;
  border: 1px solid var(--p-border); border-left: 0; border-radius: 0 6px 6px 0;
  background: var(--p-primary); color: #fff; cursor: pointer;
}
.file-toolbar {
  display: flex; align-items: center; justify-content: space-between;
  flex-wrap: wrap; gap: 10px; padding: 12px 16px;
}
.toolbar-left { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.op-btn { height: 32px; padding: 0 10px; }
.file-breadcrumb { padding: 2px 16px 10px; font-size: 13px; }
.search-tip { color: var(--p-text-secondary); font-size: 13px; }
.file-table :deep(.ant-table-wrapper .ant-table .ant-table-thead > tr > th) {
  font-size: 13px; font-weight: 500; color: var(--p-text-secondary);
  background: transparent; border-bottom: 1px solid var(--p-border); padding: 13px 14px;
}
.file-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr > td) {
  font-size: 14px; padding: 13px 14px; border-bottom: 1px solid var(--p-border);
}
.file-table :deep(.ant-table-wrapper .ant-table .ant-table-tbody > tr:hover > td) { background: var(--p-surface-hover); }
.file-table :deep(.ant-table-wrapper),
.file-table :deep(.ant-spin-nested-loading),
.file-table :deep(.ant-spin-container) { background: transparent; }
.file-name { display: inline-flex; align-items: center; gap: 8px; color: var(--p-text); cursor: pointer; }
.file-name:hover { color: var(--p-primary); }
.entry-icon { color: var(--p-primary); font-size: 15px; }
.entry-icon.dir { color: #f5a623; }
.cell-muted { color: var(--p-text-secondary); font-size: 13px; }
.row-actions { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.row-actions.right { justify-content: flex-end; }
.row-btn {
  background: none; border: 0; padding: 0; cursor: pointer;
  color: var(--p-primary); font-size: 13px; white-space: nowrap;
}
.row-btn:hover { opacity: .8; }
.row-btn.btn-danger { color: var(--p-danger); }

.file-icons {
  display: grid; grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
  gap: 12px; padding: 4px 16px 16px; min-height: 220px;
}
.file-icon-card {
  border: 1px solid var(--p-border); border-radius: 8px; padding: 18px 10px 12px;
  text-align: center; cursor: pointer; background: var(--p-surface);
  transition: border-color .15s, background .15s;
}
.file-icon-card:hover, .file-icon-card.selected { border-color: var(--p-primary); background: var(--p-surface-hover); }
.icon-glyph { font-size: 30px; color: var(--p-primary); line-height: 1.4; }
.icon-glyph .dir { color: #f5a623; }
.icon-name { margin-top: 8px; font-size: 13px; color: var(--p-text); word-break: break-all; }
.icon-meta { margin-top: 4px; font-size: 11px; color: var(--p-text-muted); }
.icon-empty { grid-column: 1 / -1; text-align: center; padding: 60px 0; color: var(--p-text-muted); }

.file-batch-bar {
  display: flex; align-items: center; justify-content: space-between;
  flex-wrap: wrap; gap: 10px; padding: 12px 16px; border-top: 1px solid var(--p-border);
}
.batch-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.batch-total { font-size: 13px; color: var(--p-text-secondary); }
.upload-hint { margin: 8px 0; }
.dialog-tip, .editor-tip { font-size: 12px; color: var(--p-text-muted); line-height: 1.6; }
.dialog-tip { margin: 6px 0 0; }
.editor-tip { margin: 0 0 8px; }
.modal-toolbar { display: flex; align-items: center; gap: 8px; margin-bottom: 10px; }
.file-editor {
  width: 100%; height: 420px; resize: vertical; padding: 12px;
  border: 1px solid var(--p-border); border-radius: 6px;
  background: var(--p-surface); color: var(--p-text);
  font: 13px/1.6 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  outline: none;
}
.file-editor:focus { border-color: var(--p-primary); }
</style>
