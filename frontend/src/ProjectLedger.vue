<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { api } from './api'
import type { ProjectSummary } from './types'
import LedgerTimeFilters from './LedgerTimeFilters.vue'
import LedgerMultiSelect from './LedgerMultiSelect.vue'
import { dateConditionError, ledgerFields, ledgerValues, matchingProjects, normalizeDateCondition } from './ledger'
import type { LedgerDateCondition, LedgerKey, LedgerMultiSelectKey, LedgerSelectedFilters } from './ledger'

const props = defineProps<{ projects: ProjectSummary[]; loading: boolean; error: string; projectStatuses: string[] }>()
const emit = defineEmits<{ open: [project: ProjectSummary]; create: []; retry: [] }>()
const LEDGER_NODE_COUNT = 11
const storageKey = 'ledger-view-v3'
function restore(): Record<string, any> {
  try { return JSON.parse(sessionStorage.getItem(storageKey) || '{}') || {} } catch { return {} }
}
const saved = restore()
const multiSelectKeys: LedgerMultiSelectKey[] = ['projectClassification', 'type', 'supervisingUnit', 'projectSource', 'status']
const dateConditions = ref<LedgerDateCondition[]>(Array.isArray(saved.dateConditions) ? saved.dateConditions.filter((condition: any) => condition && typeof condition.from === 'string' && typeof condition.to === 'string' && !dateConditionError(condition)).map(normalizeDateCondition) : [])
const keywords = reactive<Partial<Record<LedgerKey, string>>>(Object.fromEntries(ledgerFields.map(({ key }) => [key, multiSelectKeys.includes(key as LedgerMultiSelectKey) ? '' : typeof saved.keywords?.[key] === 'string' ? saved.keywords[key] : ''])))
const appliedKeywords = ref({ ...keywords })
const selectedFilters = ref<LedgerSelectedFilters>(Object.fromEntries(multiSelectKeys.map(key => {
  const stored = saved.selectedFilters?.[key]
  const legacy = saved.keywords?.[key]
  return [key, Array.isArray(stored) ? [...new Set(stored.filter((value: unknown): value is string => typeof value === 'string'))] : typeof legacy === 'string' && legacy ? [legacy] : []]
})) as LedgerSelectedFilters)
const currentNodeFilter = ref(typeof saved.currentNodeFilter === 'string' ? saved.currentNodeFilter : '')
const issueFilter = ref(typeof saved.issueFilter === 'string' ? saved.issueFilter : '')
const selectedProjects = ref<ProjectSummary[]>([])
const sortKey = ref<any>('name')
const sortOrder = ref<'asc' | 'desc'>(saved.sortOrder === 'desc' ? 'desc' : 'asc')
const columns = computed(() => [{ key: 'name', label: '项目名称' }, { key: 'progress', label: '进度' }, { key: 'currentNode', label: '当前节点' }, { key: 'issues', label: '问题' }] as const)
const rows = computed(() => {
  const filtered = matchingProjects(props.projects, appliedKeywords.value, dateConditions.value, selectedFilters.value).filter(project => {
    if (currentNodeFilter.value && nodeLabel(project) !== currentNodeFilter.value) return false
    if (issueFilter.value === 'has' && !(project.issueCount || 0)) return false
    if (issueFilter.value === 'none' && (project.issueCount || 0)) return false
    return true
  })
  return [...filtered].sort((a, b) => {
    if (sortKey.value === 'progress') return ((a.progressIndex || 0) - (b.progressIndex || 0)) * (sortOrder.value === 'asc' ? 1 : -1)
    if (sortKey.value === 'issues') return ((a.issueCount || 0) - (b.issueCount || 0)) * (sortOrder.value === 'asc' ? 1 : -1)
    if (sortKey.value === 'currentNode') return (a.currentNode || '').localeCompare(b.currentNode || '', 'zh-CN') * (sortOrder.value === 'asc' ? 1 : -1)
    return (a.projectName || '').localeCompare(b.projectName || '', 'zh-CN', { numeric: true }) * (sortOrder.value === 'asc' ? 1 : -1)
  })
})
const selectedRows = computed(() => rows.value.filter(project => selectedProjects.value.includes(project)))
const allSelected = computed(() => rows.value.length > 0 && selectedRows.value.length === rows.value.length)
function selectAll(event: Event) { selectedProjects.value = (event.target as HTMLInputElement).checked ? [...rows.value] : [] }
watch(rows, () => { selectedProjects.value = selectedRows.value })
const scrollArea = ref<HTMLElement | null>(null)
const filtersExpanded = ref(false)
const primaryFilterKeys: LedgerKey[] = ['projectClassification', 'type', 'supervisingUnit', 'projectSource', 'status']
const primaryFilters = computed(() => primaryFilterKeys.map(key => ledgerFields.find(field => field.key === key)!))
const additionalFilters = computed(() => ledgerFields.filter(field => field.key !== 'name' && !primaryFilterKeys.includes(field.key)))
const activeFilterCount = computed(() => Object.values(appliedKeywords.value).filter(value => value?.trim()).length + multiSelectKeys.filter(key => selectedFilters.value[key]?.length).length + dateConditions.value.length + (currentNodeFilter.value ? 1 : 0) + (issueFilter.value ? 1 : 0))
function progressNodesFor(project: ProjectSummary) {
  const source = project.progressNodes || []
  return Array.from({ length: LEDGER_NODE_COUNT }, (_, index) => source[index] || '未开始')
}
function nodeLabel(project: ProjectSummary) {
  const states = progressNodesFor(project)
  if (!(project.progressNodes || []).some(Boolean)) return '未初始化'
  if (project.currentNode) return project.currentNode
  if (states.every(status => status === '未开始')) return '未初始化'
  if (states.every(status => ['已完成', '已跳过', '已取消'].includes(status))) return '—'
  return '—'
}
function nodeState(project: ProjectSummary, index: number) { return progressNodesFor(project)[index] }
function issueLabel(project: ProjectSummary) { return project.issueCount ? `${project.issueCount} 个问题` : '无问题' }
function filterOptions(key: LedgerKey) { const values = key === 'status' ? props.projectStatuses : props.projects.flatMap(project => ledgerValues(project, key)); return [...new Set(values.filter(Boolean))].sort((a, b) => a.localeCompare(b, 'zh-CN')) }
function setSelectedFilter(key: LedgerMultiSelectKey, values: string[]) { selectedFilters.value[key] = values }
const composing = new Set<string>()
let timer: ReturnType<typeof setTimeout> | undefined
function persist() {
  try { sessionStorage.setItem(storageKey, JSON.stringify({ keywords: appliedKeywords.value, selectedFilters: selectedFilters.value, dateConditions: dateConditions.value, currentNodeFilter: currentNodeFilter.value, issueFilter: issueFilter.value, sortKey: sortKey.value, sortOrder: sortOrder.value, top: scrollArea.value?.scrollTop || 0, left: scrollArea.value?.scrollLeft || 0 })) } catch { /* Storage is optional. */ }
}
function applyKeywords() {
  clearTimeout(timer)
  if (composing.size) return
  appliedKeywords.value = { ...keywords }
  if (scrollArea.value) scrollArea.value.scrollTop = 0
  persist()
}
function scheduleKeywords() { clearTimeout(timer); if (!composing.size) timer = setTimeout(applyKeywords, 250) }
function startComposition(key: string) { composing.add(key); clearTimeout(timer) }
function endComposition(key: string) { composing.delete(key); scheduleKeywords() }
function clearFilters() { for (const field of ledgerFields) keywords[field.key] = ''; for (const key of multiSelectKeys) selectedFilters.value[key] = []; dateConditions.value = []; currentNodeFilter.value = ''; issueFilter.value = ''; applyKeywords(); persist() }
function sort(key: any) { sortOrder.value = sortKey.value === key && sortOrder.value === 'asc' ? 'desc' : 'asc'; sortKey.value = key }
watch(dateConditions, () => { if (scrollArea.value) scrollArea.value.scrollTop = 0; persist() })
watch(selectedFilters, () => { if (scrollArea.value) scrollArea.value.scrollTop = 0; persist() }, { deep: true })
const exportError = ref('')
const exportBusy = ref(false)
async function exportLedger() {
  if (exportBusy.value) return
  exportError.value = ''
  const ids = selectedRows.value.map(project => project.id)
  if (!ids.length) { exportError.value = '请先勾选需要导出的项目'; return }
  if (ids.some(id => !id)) { exportError.value = '项目信息不完整，请刷新后重试'; return }
  exportBusy.value = true
  try {
    const { blob, filename } = await api.exportLedger(ids as string[])
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url; link.download = filename; document.body.appendChild(link); link.click(); link.remove()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  } catch (error) { exportError.value = error instanceof Error ? error.message : '台账导出失败，请重试' }
  finally { exportBusy.value = false }
}
watch([sortKey, sortOrder], persist)
async function restoreScroll() { await nextTick(); if (scrollArea.value) { scrollArea.value.scrollTop = Number(saved.top) || 0; scrollArea.value.scrollLeft = Number(saved.left) || 0 } }
onMounted(restoreScroll)
watch(() => props.loading, loading => { if (!loading) restoreScroll() })
onUnmounted(() => { clearTimeout(timer) })
</script>

<template>
  <section class="project-ledger page-shell">
    <header class="page-heading"><h1>项目台账</h1><div class="ledger-tools"><slot name="import"/><button :disabled="loading || !!error || !selectedRows.length || exportBusy" title="勾选项目后，导出基本信息、时间信息和资金信息，每行一个项目" :aria-busy="exportBusy" @click="exportLedger">{{ exportBusy ? '导出中…' : '导出所选台账' }}</button><button class="primary command compact-command" @click="emit('create')">新建项目</button></div></header>
    <section class="filter-panel"><div class="filter-grid ledger-filter-grid" :class="{ expanded: filtersExpanded }">
      <label class="search"><span>项目名称 / 编号 / WBS号</span><input v-model="keywords.name" aria-label="项目名称关键词" placeholder="搜索台账" @input="scheduleKeywords" @keyup.enter="applyKeywords" @compositionstart="startComposition('name')" @compositionend="endComposition('name')"></label>
      <LedgerMultiSelect v-for="(field, index) in primaryFilters" :key="field.key" :class="'filter-priority-' + index" :label="field.label" :options="filterOptions(field.key)" :model-value="selectedFilters[field.key as LedgerMultiSelectKey] || []" @update:model-value="setSelectedFilter(field.key as LedgerMultiSelectKey, $event)" />
      <template v-if="filtersExpanded"><label v-for="field in additionalFilters" :key="field.key"><span>{{ field.label }}</span><input v-model="keywords[field.key]" :aria-label="field.label + '关键词'" placeholder="包含关键词" @input="scheduleKeywords" @keyup.enter="applyKeywords" @compositionstart="startComposition(field.key)" @compositionend="endComposition(field.key)"></label><label><span>当前节点</span><select v-model="currentNodeFilter" aria-label="当前节点筛选" @change="persist"><option value="">全部</option><option v-for="node in [...new Set(props.projects.map(nodeLabel))].sort((a,b)=>a.localeCompare(b,'zh-CN'))" :key="node" :value="node">{{ node }}</option></select></label><label><span>问题情况</span><select v-model="issueFilter" aria-label="问题情况筛选" @change="persist"><option value="">全部</option><option value="has">有未解决问题</option><option value="none">无未解决问题</option></select></label></template>
      <div class="filter-actions"><select v-model="sortKey" aria-label="排序方式"><option v-for="field in columns" :key="field.key" :value="field.key">{{ field.label }}</option></select><button class="primary" @click="applyKeywords">查询</button><button @click="clearFilters">清除筛选</button><button :aria-expanded="filtersExpanded" @click="filtersExpanded = !filtersExpanded">{{ filtersExpanded ? '收起' : '更多筛选' }} <b v-if="activeFilterCount">{{ activeFilterCount }}</b></button></div>
    </div><LedgerTimeFilters v-model="dateConditions" /></section>
    <div class="export-toolbar"><span class="ledger-count" aria-live="polite">全部 {{ projects.length }} 个项目 · 当前匹配 {{ rows.length }} 个<span v-if="selectedRows.length"> · 已选 {{ selectedRows.length }} 个</span><span v-else> · 勾选项目后可导出台账</span></span></div>
    <div v-if="!filtersExpanded && additionalFilters.some(field => appliedKeywords[field.key]?.trim())" class="ledger-tools applied-filters"><span v-for="field in additionalFilters.filter(field => appliedKeywords[field.key]?.trim())" :key="field.key" class="filter-chip">{{ field.label }}：{{ appliedKeywords[field.key] }}<button :aria-label="'清除' + field.label + '筛选'" @click="keywords[field.key] = ''; applyKeywords()">×</button></span></div>
    <p v-if="error || exportError" role="alert" class="ledger-error">{{ error || exportError }} <button v-if="error" @click="emit('retry')">重新加载</button></p>
    <div v-if="loading" class="ledger-state" role="status">正在加载全部项目…</div>
    <template v-else-if="!error">
      <div ref="scrollArea" class="ledger-grid" @scroll.passive="persist">
        <table>
          <colgroup><col class="selection-col"><col class="name-col"><col class="progress-col"><col class="node-col"><col class="issue-col"></colgroup>
          <thead><tr><th class="selection-cell"><input type="checkbox" aria-label="全选当前匹配项目" :checked="allSelected" :indeterminate="selectedRows.length > 0 && !allSelected" :disabled="!rows.length" @change="selectAll"></th><th v-for="field in columns" :key="field.key" :aria-sort="sortKey === field.key ? (sortOrder === 'asc' ? 'ascending' : 'descending') : 'none'"><button class="sort-button" @click="sort(field.key)">{{ field.label }}{{ sortKey === field.key ? (sortOrder === 'asc' ? ' ↑' : ' ↓') : '' }}</button></th></tr></thead>
          <tbody>
            <tr v-for="project in rows" :key="project.id || project.projectName" class="project-row" :class="{ 'is-selected': selectedProjects.includes(project) }" tabindex="0" :aria-label="'查看' + project.projectName + '详情'" @click="emit('open', project)" @keydown.enter.self="emit('open', project)" @keydown.space.self.prevent="emit('open', project)">
              <td class="selection-cell" @click.stop @keydown.stop><input v-model="selectedProjects" type="checkbox" :value="project" :aria-label="'选择' + project.projectName"></td>
              <td class="name-cell" :title="project.projectName"><strong class="cell-text project-name">{{ project.projectName }}</strong></td>
              <td class="progress-cell"><div class="node-progress" :aria-label="`项目进度 ${project.progressIndex || 0}/${LEDGER_NODE_COUNT}`"><span v-for="(_, index) in progressNodesFor(project)" :key="index" class="node-track"><i :class="{ done: ['已完成','已跳过','已取消'].includes(nodeState(project, index)), current: index === (project.progressIndex || 0) && !!project.currentNode, blocked: nodeState(project, index) === '已阻塞' }"></i></span></div></td>
              <td><span class="cell-text current-node">{{ nodeLabel(project) }}</span></td>
              <td><span class="issue-badge" :class="{ clear: !project.issueCount }">{{ project.issueCount ? '⚠ ' : '' }}{{ issueLabel(project) }}</span></td>
            </tr>
            <tr v-if="!rows.length"><td :colspan="columns.length + 1" class="ledger-state">{{ projects.length ? '没有符合条件的项目' : '暂无项目，可新建项目或导入表格' }}</td></tr>
          </tbody>
        </table>
      </div>
      <div class="mobile-ledger"><label v-if="rows.length" class="mobile-select-all"><input type="checkbox" aria-label="全选当前匹配项目" :checked="allSelected" :indeterminate="selectedRows.length > 0 && !allSelected" @change="selectAll">全选当前匹配项目</label><article v-for="project in rows" :key="project.id || project.projectName" :class="{ 'is-selected': selectedProjects.includes(project) }" tabindex="0" :aria-label="'查看' + project.projectName + '详情'" @click="emit('open', project)" @keydown.enter.self="emit('open', project)" @keydown.space.self.prevent="emit('open', project)"><div class="mobile-title"><input v-model="selectedProjects" type="checkbox" :value="project" :aria-label="'选择' + project.projectName" @click.stop @keydown.stop><strong class="two-lines">{{ project.projectName }}</strong></div><div class="mobile-progress"><div class="node-progress"><span v-for="(_, index) in progressNodesFor(project)" :key="index" class="node-track"><i :class="{ done: ['已完成','已跳过','已取消'].includes(nodeState(project, index)), current: index === (project.progressIndex || 0) && !!project.currentNode, blocked: nodeState(project, index) === '已阻塞' }"></i></span></div></div><p>当前节点：{{ nodeLabel(project) }}</p><p>问题：<span class="issue-badge" :class="{ clear: !project.issueCount }">{{ project.issueCount ? '⚠ ' : '' }}{{ issueLabel(project) }}</span></p></article><p v-if="!rows.length" class="ledger-state">没有符合条件的项目</p></div>
    </template>
  </section>
</template>

<style scoped>
.project-ledger { height:calc(100dvh - 56px); min-height:0; min-width:0; display:flex; flex-direction:column; overflow:hidden; padding-top:12px; padding-bottom:8px; }
.page-heading { flex:none; margin-bottom:10px; }
.ledger-tools { display:flex; align-items:center; gap:10px; flex-wrap:wrap; }
.ledger-tools>button { border:1px solid #ccd8da; border-radius:4px; padding:8px 12px; background:#fff; }
.filter-panel { flex:none; margin-bottom:6px; }
.export-toolbar { flex:none; padding:12px 0; }
.ledger-count { font-size:13px; color:#344b4f; }
.ledger-grid { flex:1; min-height:0; overflow:auto; background:#fff; border:1px solid #dce5e6; scrollbar-width:thin; }
table { width:100%; min-width:820px; border-collapse:separate; border-spacing:0; table-layout:fixed; font-size:13px; }
.selection-col { width:48px; }.name-col { width:31%; }.progress-col { width:43%; }.node-col { width:16%; }.issue-col { width:120px; }
th,td { box-sizing:border-box; height:72px; padding:7px 12px; border-bottom:1px solid #e8eeee; text-align:left; overflow:hidden; overflow-wrap:anywhere; white-space:normal; }
tbody tr { height:72px; }
th { position:sticky; top:0; height:40px; background:#f8fafa; z-index:3; padding:0 10px; color:#718085; }
.sort-button { border:0; background:transparent; padding:0; font-weight:600; font-size:11px; color:inherit; }
.selection-cell { text-align:center; padding:0; }
th:first-child,td:first-child { position:sticky; left:0; background:#fff; z-index:2; }
th:nth-child(2),td:nth-child(2) { position:sticky; left:48px; background:#fff; z-index:2; }
th:first-child,th:nth-child(2) { z-index:5; background:#f8fafa; }
.project-row,.mobile-ledger article { cursor:pointer; }
tbody tr:hover td,tbody tr.is-selected td,.mobile-ledger article.is-selected { background:#f0f8f6; }
.project-row:focus-visible,.mobile-ledger article:focus-visible { outline:2px solid #157b70; outline-offset:-2px; }
.cell-text { display:block; line-height:1.5; }
.project-name { display:-webkit-box; -webkit-box-orient:vertical; -webkit-line-clamp:2; white-space:normal; overflow:hidden; overflow-wrap:anywhere; font-size:14px; }
.progress-cell { width:100%; }
.node-progress { display:flex; align-items:center; width:100%; padding:0; }
.node-track { display:flex; align-items:center; flex:1; min-width:14px; }
.node-track::after { content:''; height:3px; flex:1; background:#d9e4e2; }
.node-track:last-child::after { display:none; }
.node-track i { display:block; width:11px; height:11px; border:2px solid #b8c9c7; border-radius:50%; background:#fff; flex:none; }
.node-track i.done { border-color:#21877b; background:#21877b; }
.node-track i.current { width:15px; height:15px; border-color:#157b70; box-shadow:0 0 0 3px #d8efeb; }
.node-track i.blocked { border-color:#c65b45; background:#c65b45; }
.current-node { white-space:normal; overflow-wrap:anywhere; }
.issue-badge { display:inline-block; padding:4px 8px; border-radius:4px; color:#9c3e32; background:#fff0ed; font-size:12px; white-space:nowrap; }
.issue-badge.clear { color:#8a999a; background:transparent; }
input[type="checkbox"] { width:16px; height:16px; min-height:0; padding:0; margin:0; cursor:pointer; accent-color:#157b70; vertical-align:middle; }
.mobile-title,.mobile-select-all { display:flex; flex-direction:row; align-items:center; gap:10px; }
.mobile-title input,.mobile-select-all input { flex:none; }
.two-lines { display:-webkit-box; -webkit-line-clamp:2; -webkit-box-orient:vertical; overflow:hidden; line-height:1.5; }
.ledger-state { text-align:center; padding:32px; color:#79888c; }
.ledger-error { color:#a33434; }
.applied-filters { flex:none; margin-bottom:8px; }
.filter-chip { font-size:12px; color:#526267; background:#edf3f2; padding:3px 7px; border-radius:3px; }
.filter-chip button { padding:0 5px; margin-left:4px; }
.mobile-ledger { display:none; }
@media(max-width:800px) { .project-ledger { height:auto; min-height:calc(100dvh - 110px); overflow:visible; padding-top:17px; padding-bottom:18px; } .page-heading { align-items:flex-start; flex-wrap:wrap; gap:12px; } .page-heading h1 { font-size:26px; } .ledger-grid { display:none; } .mobile-ledger { display:block; } .mobile-ledger article { background:#fff; border:1px solid #dce5e6; padding:14px; margin:10px 0; } .mobile-ledger p { font-size:13px; margin:8px 0; } .mobile-progress { margin:14px 0 12px; overflow:auto; } .export-toolbar { gap:8px; } .ledger-filter-grid .filter-actions { flex-wrap:wrap; } }
</style>
