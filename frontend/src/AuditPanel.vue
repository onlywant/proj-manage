<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { api } from './api'
import type { AuditEntry } from './types'

const props = defineProps<{ projectId: string; datesOnly?: boolean }>()
const entries = ref<AuditEntry[]>([]), loading = ref(false), error = ref(''), more = ref(true)
const filters = reactive({ objectType: '', action: '', operator: '', from: '', to: '' })
let appliedFilters: Record<string, string> = {}
function applyFilters() { appliedFilters = { ...filters }; load(true) }
function clearFilters() { Object.assign(filters, { objectType: '', action: '', operator: '', from: '', to: '' }); applyFilters() }
const visibleEntries = computed(() => props.datesOnly ? entries.value.map(entry => ({ ...entry, changes: entry.changes.filter(change => /日期|时间|周期/.test(change.field)) })).filter(entry => entry.changes.length) : entries.value)
const objects: Record<string, string> = { project: '项目信息', topic: '课题', funding: '资金', outcome: '成果', progress: '进展', issue: '问题', tags: '项目标签', plan_node: '流程节点', plan_action: '节点计划', project_plan: '项目流程', workflow_followup: '周期跟进', workflow_status: '流程状态' }
const actions: Record<string, string> = { create: '新增', update: '修改', save: '保存', delete: '删除', import: '导入', insert_event: '新增事件', cancel: '取消', configure_followups: '调整跟进安排', initialize_standard: '初始化流程', reinitialize_standard: '重新初始化流程', restore_initialization_dates: '恢复初始化前的项目日期', auto_initialize_accepted: '自动初始化验收流程', confirm: '确认状态', stop: '终止流程', sync_standard_node: '同步项目日期与状态', sync_plan_date: '同步节点日期' }
let requestVersion = 0
async function load(reset = false) {
  const version = ++requestVersion
  if (reset) { entries.value = []; more.value = true }
  loading.value = true; error.value = ''
  try {
    const next = await api.projectAudits(props.projectId, reset ? undefined : entries.value[entries.value.length - 1]?.id, appliedFilters)
    if (version !== requestVersion) return
    entries.value.push(...next); more.value = next.length === 50
  } catch (e) { if (version === requestVersion) error.value = e instanceof Error ? e.message : '操作记录加载失败' }
  finally { if (version === requestVersion) loading.value = false }
}
watch(() => props.projectId, clearFilters, { immediate: true })
function timestamp(value: string) { return new Date(value).toLocaleString('zh-CN', { hour12: false }) }
</script>

<template>
  <div class="section-heading"><h2>{{ datesOnly ? '时间修改记录' : '变更记录' }}</h2><button :disabled="loading" @click="load(true)">刷新</button></div>
  <form class="audit-filters" @submit.prevent="applyFilters">
    <label>对象类型<select v-model="filters.objectType"><option value="">全部对象</option><option v-for="(label, value) in objects" :key="value" :value="value">{{ label }}</option></select></label>
    <label>操作类型<select v-model="filters.action"><option value="">全部操作</option><option v-for="(label, value) in actions" :key="value" :value="value">{{ label }}</option></select></label>
    <label>操作人<input v-model="filters.operator" placeholder="姓名或账号" /></label>
    <label>开始日期<input v-model="filters.from" type="date" :max="filters.to || undefined" /></label><label>结束日期<input v-model="filters.to" type="date" :min="filters.from || undefined" /></label>
    <button :disabled="loading">筛选</button><button type="button" :disabled="loading" @click="clearFilters">重置</button>
  </form>
  <p v-if="error" role="alert">{{ error }}</p>
  <section v-for="entry in visibleEntries" :key="entry.id" class="audit-entry">
    <header><strong>{{ objects[entry.objectType] || entry.objectType }} · {{ actions[entry.action] || entry.action }}</strong><span>{{ entry.operatorName }}（{{ entry.operator }}）</span><time>{{ timestamp(entry.operatedAt) }}</time><small>对象编号：{{ entry.recordKey }}</small></header>
    <details v-if="entry.changes.length"><summary>{{ entry.changes.length }} 项字段变更 · 查看详情</summary><div class="table-scroll"><table><thead><tr><th>字段</th><th>更改前</th><th>更改后</th></tr></thead><tbody><tr v-for="change in entry.changes" :key="change.field"><td>{{ change.field }}</td><td>{{ change.before }}</td><td>{{ change.after }}</td></tr></tbody></table></div></details>
    <p v-else>操作已记录，未发现可展示的字段差异。</p>
  </section>
  <div v-if="!visibleEntries.length && !loading && !error" class="state-panel compact">{{ datesOnly ? '已加载记录中暂无时间修改，可继续加载' : '暂无符合条件的变更记录' }}</div>
  <p v-if="loading" role="status">正在加载变更记录…</p>
  <button v-if="error" :disabled="loading" @click="load()">重试</button>
  <button v-if="more" :disabled="loading" @click="load()">{{ loading ? '加载中…' : '加载更多' }}</button>
</template>

<style scoped>
.audit-filters { display:flex; flex-wrap:wrap; gap:12px; align-items:end; margin:16px 0; }
.audit-filters label { display:grid; gap:6px; font-size:12px; }
.audit-filters input,.audit-filters select { max-width:180px; min-height:36px; }
summary { cursor:pointer; color:#446b99; margin-bottom:10px; }
.audit-entry { border-bottom: 1px solid #dce1e0; padding: 16px 0; }
.audit-entry header { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 10px; font-size: 13px; }
.audit-entry time { color: #606865; }
table { width: 100%; table-layout: fixed; min-width: 500px; font-size: 13px; }
th:first-child { width: 22%; }
td { white-space: pre-wrap; overflow-wrap: anywhere; vertical-align: top; }
</style>
