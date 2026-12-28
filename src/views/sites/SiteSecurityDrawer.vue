<script setup>
import { reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'

const props = defineProps({
  open: { type: Boolean, default: false },
  site: { type: Object, default: null }
})
const emit = defineEmits(['close'])

const tabs = [
  { key: 'access', label: '访问控制' },
  { key: 'cc', label: 'CC 防护' },
  { key: 'block', label: '拦截规则' },
  { key: 'headers', label: 'HTTP 安全头' },
  { key: 'attack', label: '攻击日志' },
  { key: 'captcha', label: '验证码' }
]
const activeTab = ref('access')
const enabled = ref(false)
const mode = ref('block')
const ipWhitelistMode = ref(false)
const uaWhitelistMode = ref(false)
const refererCheck = ref('off')
const ipRules = ref([])
const uaRules = ref([])
const refererRules = ref([])
const newRule = reactive({ ip: '', action: 'block', duration: 'forever', remark: '' })

watch(() => props.open, (v) => {
  if (!v) return
  activeTab.value = 'access'
})

function addIpRule() {
  if (!newRule.ip.trim()) {
    message.warning('请输入 IP 或网段')
    return
  }
  ipRules.value.unshift({ ...newRule, ip: newRule.ip.trim() })
  Object.assign(newRule, { ip: '', action: 'block', duration: 'forever', remark: '' })
}
function save() {
  message.info('站点安全防护配置将在下一阶段接入后端')
}
</script>

<template>
  <a-drawer
    :open="open"
    :title="`站点安全防护 — ${site?.name || ''}`"
    :width="780"
    placement="right"
    @close="emit('close')"
  >
    <div class="sec-wrap">
      <div class="sec-top">
        <div class="sec-switch">
          <span>启用安全防护</span>
          <a-switch v-model:checked="enabled" />
        </div>
        <a-button type="primary" size="small" @click="save">保存配置</a-button>
      </div>

      <div class="sec-tabs">
        <button
          v-for="t in tabs"
          :key="t.key"
          class="sec-tab"
          :class="{ active: activeTab === t.key }"
          @click="activeTab = t.key"
        >{{ t.label }}</button>
      </div>

      <div v-if="activeTab === 'access'" class="sec-pane">
        <div class="form-row">
          <label>防护模式</label>
          <a-radio-group v-model:value="mode">
            <a-radio value="block">拦截</a-radio>
            <a-radio value="observe">观察</a-radio>
            <a-radio value="global">沿用全局规则</a-radio>
          </a-radio-group>
        </div>
        <div class="switch-row">
          <label>IP 白名单模式</label><a-switch v-model:checked="ipWhitelistMode" />
        </div>
        <div class="switch-row">
          <label>UA 白名单模式</label><a-switch v-model:checked="uaWhitelistMode" />
        </div>
        <div class="form-row">
          <label>Referer 校验</label>
          <a-select v-model:value="refererCheck" style="width: 160px">
            <a-select-option value="off">关闭</a-select-option>
            <a-select-option value="overseas">禁海外</a-select-option>
          </a-select>
        </div>

        <div class="block-head">IP 规则</div>
        <div class="hint">IP 规则支持单 IP、CIDR 网段、IP 段</div>
        <div class="rule-add">
          <a-input v-model:value="newRule.ip" size="small" placeholder="单 IP / CIDR / IP 段" />
          <a-select v-model:value="newRule.action" size="small" style="width: 80px">
            <a-select-option value="block">拉黑</a-select-option>
            <a-select-option value="allow">放行</a-select-option>
          </a-select>
          <a-select v-model:value="newRule.duration" size="small" style="width: 90px">
            <a-select-option value="forever">永久</a-select-option>
            <a-select-option value="hour">1 小时</a-select-option>
            <a-select-option value="day">1 天</a-select-option>
          </a-select>
          <a-button size="small" type="primary" @click="addIpRule">添加</a-button>
        </div>
        <table class="mini-table">
          <thead><tr><th>内容</th><th>类型</th><th>动作</th><th>到期</th><th>备注</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="(r, i) in ipRules" :key="i">
              <td>{{ r.ip }}</td><td>单 IP</td><td>{{ r.action === 'block' ? '拉黑' : '放行' }}</td>
              <td>{{ r.duration === 'forever' ? '永久' : r.duration }}</td><td>{{ r.remark }}</td>
              <td><button class="inline-btn danger" @click="ipRules.splice(i, 1)">删除</button></td>
            </tr>
          </tbody>
        </table>
        <div v-if="!ipRules.length" class="empty-box">暂无数据</div>

        <div class="block-head">UA 规则</div>
        <table class="mini-table">
          <thead><tr><th>内容</th><th>动作</th><th>备注</th><th>操作</th></tr></thead>
          <tbody><tr v-for="(r, i) in uaRules" :key="i"><td>{{ r.content }}</td><td>{{ r.action }}</td><td>{{ r.remark }}</td><td><button class="inline-btn danger" @click="uaRules.splice(i, 1)">删除</button></td></tr></tbody>
        </table>
        <div v-if="!uaRules.length" class="empty-box">暂无数据</div>

        <div class="block-head">Referer 规则</div>
        <table class="mini-table">
          <thead><tr><th>内容</th><th>动作</th><th>备注</th><th>操作</th></tr></thead>
          <tbody><tr v-for="(r, i) in refererRules" :key="i"><td>{{ r.content }}</td><td>{{ r.action }}</td><td>{{ r.remark }}</td><td><button class="inline-btn danger" @click="refererRules.splice(i, 1)">删除</button></td></tr></tbody>
        </table>
        <div v-if="!refererRules.length" class="empty-box">暂无数据</div>
      </div>

      <div v-else class="placeholder-pane">{{ activeTab === 'attack' ? '暂无攻击日志' : '该配置项将在下一阶段接入后端' }}</div>
    </div>
  </a-drawer>
</template>

<style scoped>
.sec-wrap { display: flex; flex-direction: column; gap: 14px; }
.sec-top { display: flex; align-items: center; justify-content: space-between; }
.sec-switch { display: flex; align-items: center; gap: 10px; font-size: 14px; }
.sec-tabs { display: flex; flex-wrap: wrap; gap: 4px; border-bottom: 1px solid var(--p-border); }
.sec-tab {
  position: relative; height: 36px; padding: 0 12px;
  background: none; border: 0; cursor: pointer;
  color: var(--p-text-secondary); font-size: 13px;
}
.sec-tab.active { color: var(--p-primary); font-weight: 500; }
.sec-tab.active::after {
  content: ''; position: absolute; left: 8px; right: 8px; bottom: 0;
  height: 2px; border-radius: 2px; background: var(--p-primary);
}
.sec-pane { display: flex; flex-direction: column; gap: 12px; }
.form-row { display: flex; flex-direction: column; gap: 6px; }
.form-row > label, .switch-row > label { font-size: 13px; color: var(--p-text); }
.switch-row { display: flex; align-items: center; gap: 12px; }
.hint { font-size: 12px; color: var(--p-text-muted); }
.block-head { font-size: 13px; color: var(--p-text); font-weight: 500; margin-top: 6px; }
.rule-add { display: flex; align-items: center; gap: 8px; }
.mini-table { width: 100%; border-collapse: collapse; font-size: 12px; }
.mini-table th, .mini-table td { padding: 8px 10px; border-bottom: 1px solid var(--p-border); text-align: left; }
.mini-table th { color: var(--p-text-secondary); font-weight: 500; }
.inline-btn { background: none; border: 0; padding: 0; cursor: pointer; color: var(--p-danger); font-size: 12px; }
.empty-box, .placeholder-pane {
  padding: 20px; text-align: center; font-size: 13px;
  color: var(--p-text-muted); border: 1px dashed var(--p-border-strong); border-radius: 6px;
}
</style>
