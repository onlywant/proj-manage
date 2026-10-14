<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api } from './api'
import type { AuditEntry } from './types'

const props = defineProps<{ projectId: string; datesOnly?: boolean }>()
const entries = ref<AuditEntry[]>([]), loading = ref(false), error = ref(''), more = ref(true)
const visibleEntries = computed(() => props.datesOnly ? entries.value.map(entry => ({ ...entry, changes: entry.changes.filter(change => /日期|时间|周期/.test(change.field)) })).filter(entry => entry.changes.length) : entries.value)
const objects: Record<string, string> = { project: '项目信息', milestone: '节点', requirement: '目标', actual: '完成记录', status: '进展与风险', issue: '问题' }
const actions: Record<string, string> = { create: '新增', update: '修改', delete: '删除', import: '导入', sync_plan: '同步计划', replace_delete: '替换删除', progress_update: '更新进展' }
let requestVersion = 0
async function load(reset = false) {
  const version = ++requestVersion
  if (reset) { entries.value = []; more.value = true }
  loading.value = true; error.value = ''
  try {
    const next = await api.projectAudits(props.projectId, reset ? undefined : entries.value[entries.value.length - 1]?.id)
    if (version !== requestVersion) return
    entries.value.push(...next); more.value = next.length === 50
  } catch (e) { if (version === requestVersion) error.value = e instanceof Error ? e.message : '操作记录加载失败' }
  finally { if (version === requestVersion) loading.value = false }
}
watch(() => props.projectId, () => load(true), { immediate: true })
function timestamp(value: string) { return new Date(value).toLocaleString('zh-CN', { hour12: false }) }
</script>

<template>
  <div class="section-heading"><h2>{{ datesOnly ? '时间修改记录' : '操作记录' }}</h2><button :disabled="loading" @click="load(true)">刷新</button></div>
  <p v-if="error" role="alert">{{ error }}</p>
  <section v-for="entry in visibleEntries" :key="entry.id" class="audit-entry">
    <header><strong>{{ objects[entry.objectType] || entry.objectType }} · {{ actions[entry.action] || entry.action }}</strong><span>{{ entry.operatorName }}（{{ entry.operator }}）</span><time>{{ timestamp(entry.operatedAt) }}</time></header>
    <div class="table-scroll"><table><thead><tr><th>字段</th><th>更改前</th><th>更改后</th></tr></thead><tbody><tr v-for="change in entry.changes" :key="change.field"><td>{{ change.field }}</td><td>{{ change.before }}</td><td>{{ change.after }}</td></tr></tbody></table></div>
  </section>
  <div v-if="!visibleEntries.length && !loading && !error" class="state-panel compact">{{ datesOnly ? '已加载记录中暂无时间修改' : '暂无操作记录' }}</div>
  <button v-if="more" :disabled="loading" @click="load()">{{ loading ? '加载中…' : '加载更多' }}</button>
</template>

<style scoped>
.audit-entry { border-bottom: 1px solid #dce1e0; padding: 16px 0; }
.audit-entry header { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 10px; font-size: 13px; }
.audit-entry time { color: #606865; }
table { width: 100%; table-layout: fixed; min-width: 500px; font-size: 13px; }
th:first-child { width: 22%; }
td { white-space: pre-wrap; overflow-wrap: anywhere; vertical-align: top; }
</style>
