<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import * as XLSX from 'xlsx'
import type { ProjectSummary } from './types'
import LedgerTimeFilters from './LedgerTimeFilters.vue'
import { dateConditionError, dateConditionLabel, ledgerDateFields, ledgerFields, ledgerValues, matchingProjects, normalizeDateCondition, sortedProjects } from './ledger'
import type { LedgerColumnKey, LedgerDateCondition, LedgerKey } from './ledger'

const props = defineProps<{ projects: ProjectSummary[]; loading: boolean; error: string }>()
const emit = defineEmits<{ open: [project: ProjectSummary]; create: []; retry: [] }>()
const storageKey = 'ledger-view-v3'
function restore(): Record<string, any> {
  try { return JSON.parse(sessionStorage.getItem(storageKey) || '{}') || {} } catch { return {} }
}
const saved = restore()
const dateConditions = ref<LedgerDateCondition[]>(Array.isArray(saved.dateConditions) ? saved.dateConditions.filter((condition: any) => condition && typeof condition.from === 'string' && typeof condition.to === 'string' && !dateConditionError(condition)).map(normalizeDateCondition) : [])
const keywords = reactive<Partial<Record<LedgerKey, string>>>(Object.fromEntries(ledgerFields.map(({ key }) => [key, typeof saved.keywords?.[key] === 'string' ? saved.keywords[key] : ''])))
const appliedKeywords = ref({ ...keywords })
const selectedProjects = ref<ProjectSummary[]>([])
const sortKey = ref<LedgerColumnKey>([...ledgerFields, ...ledgerDateFields].some(field => field.key === saved.sortKey) ? saved.sortKey : 'name')
const sortOrder = ref<'asc' | 'desc'>(saved.sortOrder === 'desc' ? 'desc' : 'asc')
const columns = computed(() => [...ledgerFields, ...ledgerDateFields.filter(field => dateConditions.value.some(condition => condition.field === field.key))])
const columnWidth = 200
const rows = computed(() => sortedProjects(matchingProjects(props.projects, appliedKeywords.value, dateConditions.value), sortKey.value, sortOrder.value))
const selectedRows = computed(() => rows.value.filter(project => selectedProjects.value.includes(project)))
const allSelected = computed(() => rows.value.length > 0 && selectedRows.value.length === rows.value.length)
function selectAll(event: Event) { selectedProjects.value = (event.target as HTMLInputElement).checked ? [...rows.value] : [] }
watch(rows, () => { selectedProjects.value = selectedRows.value })
const scrollArea = ref<HTMLElement | null>(null)
const filtersExpanded = ref(false)
const primaryFilterKeys: LedgerKey[] = ['projectClassification', 'type', 'supervisingUnit', 'projectSource', 'status']
const primaryFilters = computed(() => primaryFilterKeys.map(key => ledgerFields.find(field => field.key === key)!))
const additionalFilters = computed(() => ledgerFields.filter(field => field.key !== 'name' && !primaryFilterKeys.includes(field.key)))
const activeFilterCount = computed(() => Object.values(appliedKeywords.value).filter(value => value?.trim()).length + dateConditions.value.length)
function filterOptions(key: LedgerKey) { return [...new Set(props.projects.flatMap(project => ledgerValues(project, key)).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'zh-CN')) }
const composing = new Set<string>()
let timer: ReturnType<typeof setTimeout> | undefined
function persist() {
  try { sessionStorage.setItem(storageKey, JSON.stringify({ keywords: appliedKeywords.value, dateConditions: dateConditions.value, sortKey: sortKey.value, sortOrder: sortOrder.value, top: scrollArea.value?.scrollTop || 0, left: scrollArea.value?.scrollLeft || 0 })) } catch { /* Storage is optional. */ }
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
function clearFilters() { for (const field of ledgerFields) keywords[field.key] = ''; dateConditions.value = []; applyKeywords() }
function sort(key: LedgerColumnKey) { sortOrder.value = sortKey.value === key && sortOrder.value === 'asc' ? 'desc' : 'asc'; sortKey.value = key }
watch(dateConditions, () => { if (!columns.value.some(field => field.key === sortKey.value)) sortKey.value = 'name'; if (scrollArea.value) scrollArea.value.scrollTop = 0; persist() })
const exportError = ref('')
function exportLedger() {
  exportError.value = ''
  try {
    const exportRows = selectedRows.value.length ? selectedRows.value : rows.value
    const data = [columns.value.map(field => field.label), ...exportRows.map(project => columns.value.map(field => ledgerValues(project, field.key).filter(Boolean).join(' / ') + (field.key === 'progress' && project.lastStatusAt ? '\n' + project.lastStatusAt.slice(0, 10) : '')))]
    const book = XLSX.utils.book_new()
    XLSX.utils.book_append_sheet(book, XLSX.utils.aoa_to_sheet(data), '当前台账')
    XLSX.utils.book_append_sheet(book, XLSX.utils.aoa_to_sheet([
      ['生成时间', new Date().toISOString()], ['全部项目数量', props.projects.length], ['匹配项目数量', rows.value.length],
      ['排序', columns.value.find(field => field.key === sortKey.value)?.label || sortKey.value, sortOrder.value === 'asc' ? '升序' : '降序'],
      ['导出项目数量', exportRows.length],
      ['口径', selectedRows.value.length ? '当前选中项目' : '当前全部匹配项目'],
      ...ledgerFields.filter(field => appliedKeywords.value[field.key]?.trim()).map(field => ['包含关键词', field.label, appliedKeywords.value[field.key]!.trim()]),
      ...dateConditions.value.map(condition => ['时间筛选', dateConditionLabel(condition)]),
    ]), '筛选与口径')
    const bytes = XLSX.write(book, { bookType: 'xlsx', type: 'array' })
    const url = URL.createObjectURL(new Blob([bytes], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }))
    const link = document.createElement('a')
    link.href = url; link.download = '项目台账.xlsx'; document.body.appendChild(link); link.click(); link.remove()
    window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  } catch { exportError.value = '台账导出失败，请重试' }
}
watch([sortKey, sortOrder], persist)
async function restoreScroll() { await nextTick(); if (scrollArea.value) { scrollArea.value.scrollTop = Number(saved.top) || 0; scrollArea.value.scrollLeft = Number(saved.left) || 0 } }
onMounted(restoreScroll)
watch(() => props.loading, loading => { if (!loading) restoreScroll() })
onUnmounted(() => { clearTimeout(timer) })
</script>

<template>
  <section class="project-ledger page-shell">
    <header class="page-heading"><h1>项目台账</h1><div class="ledger-tools"><slot name="import"/><button :disabled="loading || !!error || !rows.length" @click="exportLedger">{{ selectedRows.length ? '导出所选台账' : '导出台账' }}</button><button class="primary command compact-command" @click="emit('create')">新建项目</button></div></header>
    <section class="filter-panel"><div class="filter-grid ledger-filter-grid" :class="{ expanded: filtersExpanded }">
      <label class="search"><span>项目名称 / 编号 / WBS号</span><input v-model="keywords.name" aria-label="项目名称关键词" placeholder="搜索台账" @input="scheduleKeywords" @keyup.enter="applyKeywords" @compositionstart="startComposition('name')" @compositionend="endComposition('name')"></label>
      <label v-for="(field, index) in primaryFilters" :key="field.key" class="ledger-filter-field" :class="'filter-priority-' + index"><span>{{ field.label }}</span><select v-model="keywords[field.key]" :aria-label="field.label + '筛选'" @change="applyKeywords"><option value="">全部</option><option v-if="keywords[field.key] && !filterOptions(field.key).includes(keywords[field.key]!)" :value="keywords[field.key]">{{ keywords[field.key] }}</option><option v-for="value in filterOptions(field.key)" :key="value" :value="value">{{ value }}</option></select></label>
      <template v-if="filtersExpanded"><label v-for="field in additionalFilters" :key="field.key"><span>{{ field.label }}</span><input v-model="keywords[field.key]" :aria-label="field.label + '关键词'" placeholder="包含关键词" @input="scheduleKeywords" @keyup.enter="applyKeywords" @compositionstart="startComposition(field.key)" @compositionend="endComposition(field.key)"></label></template>
      <div class="filter-actions"><select v-model="sortKey" aria-label="排序方式"><option v-for="field in columns" :key="field.key" :value="field.key">{{ field.label }}</option></select><button class="primary" @click="applyKeywords">查询</button><button @click="clearFilters">清除筛选</button><button :aria-expanded="filtersExpanded" @click="filtersExpanded = !filtersExpanded">{{ filtersExpanded ? '收起' : '更多筛选' }} <b v-if="activeFilterCount">{{ activeFilterCount }}</b></button></div>
    </div><LedgerTimeFilters v-model="dateConditions" /></section>
    <div class="export-toolbar"><span class="ledger-count" aria-live="polite">全部 {{ projects.length }} 个项目 · 当前匹配 {{ rows.length }} 个<span v-if="selectedRows.length"> · 已选 {{ selectedRows.length }} 个</span></span></div>
    <div v-if="!filtersExpanded && additionalFilters.some(field => appliedKeywords[field.key]?.trim())" class="ledger-tools applied-filters"><span v-for="field in additionalFilters.filter(field => appliedKeywords[field.key]?.trim())" :key="field.key" class="filter-chip">{{ field.label }}：{{ appliedKeywords[field.key] }}<button :aria-label="'清除' + field.label + '筛选'" @click="keywords[field.key] = ''; applyKeywords()">×</button></span></div>
    <p v-if="error || exportError" role="alert" class="ledger-error">{{ error || exportError }} <button v-if="error" @click="emit('retry')">重新加载</button></p>
    <div v-if="loading" class="ledger-state" role="status">正在加载全部项目…</div>
    <template v-else-if="!error">
      <div ref="scrollArea" class="ledger-grid" @scroll.passive="persist">
        <table :style="{ width: columns.length * columnWidth + 48 + 'px' }">
          <colgroup><col style="width:48px"><col v-for="field in columns" :key="field.key" :style="{ width: columnWidth + 'px' }"></colgroup>
          <thead><tr><th class="selection-cell"><input type="checkbox" aria-label="全选当前匹配项目" :checked="allSelected" :indeterminate="selectedRows.length > 0 && !allSelected" :disabled="!rows.length" @change="selectAll"></th><th v-for="field in columns" :key="field.key" :aria-sort="sortKey === field.key ? (sortOrder === 'asc' ? 'ascending' : 'descending') : 'none'"><button class="sort-button" @click="sort(field.key)">{{ field.label }}{{ sortKey === field.key ? (sortOrder === 'asc' ? ' ↑' : ' ↓') : '' }}</button></th></tr></thead>
          <tbody>
            <tr v-for="project in rows" :key="project.id || project.projectName" class="project-row" :class="{ 'is-selected': selectedProjects.includes(project) }" tabindex="0" :aria-label="'查看' + project.projectName + '详情'" @click="emit('open', project)" @keydown.enter.self="emit('open', project)" @keydown.space.self.prevent="emit('open', project)">
              <td class="selection-cell" @click.stop @keydown.stop><input v-model="selectedProjects" type="checkbox" :value="project" :aria-label="'选择' + project.projectName"></td>
              <td v-for="field in columns" :key="field.key" :title="field.key === 'name' ? project.projectName : ledgerValues(project, field.key).filter(Boolean).join(' / ')"><strong v-if="field.key === 'name'" class="cell-text">{{ project.projectName }}</strong><span v-else class="cell-text">{{ ledgerValues(project, field.key).filter(Boolean).join(' / ') || (field.key === 'progress' ? '暂无跟进' : '—') }}</span></td>
            </tr>
            <tr v-if="!rows.length"><td :colspan="columns.length + 1" class="ledger-state">{{ projects.length ? '没有符合条件的项目' : '暂无项目，可新建项目或导入表格' }}</td></tr>
          </tbody>
        </table>
      </div>
      <div class="mobile-ledger"><label v-if="rows.length" class="mobile-select-all"><input type="checkbox" aria-label="全选当前匹配项目" :checked="allSelected" :indeterminate="selectedRows.length > 0 && !allSelected" @change="selectAll">全选当前匹配项目</label><article v-for="project in rows" :key="project.id || project.projectName" :class="{ 'is-selected': selectedProjects.includes(project) }" tabindex="0" :aria-label="'查看' + project.projectName + '详情'" @click="emit('open', project)" @keydown.enter.self="emit('open', project)" @keydown.space.self.prevent="emit('open', project)"><div class="mobile-title"><input v-model="selectedProjects" type="checkbox" :value="project" :aria-label="'选择' + project.projectName" @click.stop @keydown.stop><strong class="two-lines">{{ project.projectName }}</strong></div><p v-for="field in columns.filter(field => field.key !== 'name')" :key="field.key" class="two-lines">{{ field.label }}：{{ ledgerValues(project, field.key).filter(Boolean).join(' / ') || (field.key === 'progress' ? '暂无跟进' : '—') }}</p></article><p v-if="!rows.length" class="ledger-state">没有符合条件的项目</p></div>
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
table { border-collapse:separate; border-spacing:0; table-layout:fixed; font-size:13px; min-width:0; }
th,td { padding:7px 10px; height:60px; border-bottom:1px solid #e8eeee; text-align:left; overflow-wrap:anywhere; white-space:normal; }
th { position:sticky; top:0; height:40px; background:#f8fafa; z-index:3; padding:0 10px; color:#718085; }
.sort-button { border:0; background:transparent; padding:0; font-weight:600; font-size:11px; color:inherit; }
.selection-cell { text-align:center; padding:0; }
th:first-child,td:first-child { position:sticky; left:0; background:#fff; z-index:2; }
th:nth-child(2),td:nth-child(2) { position:sticky; left:48px; background:#fff; z-index:2; }
th:first-child,th:nth-child(2) { z-index:5; background:#f8fafa; }
.project-row,.mobile-ledger article { cursor:pointer; }
tbody tr:hover td,tbody tr.is-selected td,.mobile-ledger article.is-selected { background:#f0f8f6; }
.project-row:focus-visible,.mobile-ledger article:focus-visible { outline:2px solid #157b70; outline-offset:-2px; }
.cell-text { display:block; white-space:nowrap; overflow:hidden; text-overflow:ellipsis; line-height:1.5; }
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
@media(max-width:800px) { .project-ledger { height:auto; min-height:calc(100dvh - 110px); overflow:visible; padding-top:17px; padding-bottom:18px; } .page-heading { align-items:flex-start; flex-wrap:wrap; gap:12px; } .page-heading h1 { font-size:26px; } .ledger-grid { display:none; } .mobile-ledger { display:block; } .mobile-ledger article { background:#fff; border:1px solid #dce5e6; padding:14px; margin:10px 0; } .mobile-ledger p { font-size:13px; margin:8px 0; } .export-toolbar { gap:8px; } .ledger-filter-grid .filter-actions { flex-wrap:wrap; } }
</style>
