<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { ApiError, api } from './api'
import AuditPanel from './AuditPanel.vue'
import DetailFundingOutcomes from './DetailFundingOutcomes.vue'
import ProjectOverview from './ProjectOverview.vue'
import ActivityPanel from './ActivityPanel.vue'
import { detailDates, normalizeDetailDate } from './detail'
import type { Actual, DictionaryData, Project, ProjectDetail, Requirement } from './types'

const props = defineProps<{ detail: ProjectDetail; today: string; dictionaries: DictionaryData }>()
const emit = defineEmits<{ changed: [project: Project]; back: []; dirty: [value: boolean]; deleted: [] }>()
type Tab = 'overview' | 'basic' | 'time' | 'funding' | 'outcomes' | 'issues'
type Drawer = 'audit' | 'requirement' | 'actual' | 'funding' | 'requirementView' | 'fundingHistory' | 'timeHistory'
const tabs: { key: Tab; label: string }[] = [{ key: 'overview', label: '项目总览' }, { key: 'basic', label: '基本信息' }, { key: 'time', label: '时间信息' }, { key: 'funding', label: '资金信息' }, { key: 'outcomes', label: '成果信息' }, { key: 'issues', label: '问题信息' }]
const project = computed(() => props.detail.project)
const memoryKey = computed(() => 'project-detail-tab:' + (project.value.id || project.value.projectName))
const remembered = sessionStorage.getItem(memoryKey.value) as Tab
const tab = ref<Tab>(props.detail.workflowInitializationRequired ? 'overview' : tabs.some(t => t.key === remembered) ? remembered : 'overview')
const basicEditing = ref(false), busy = ref(false), error = ref(''), message = ref('')
const tagInput = ref(''), tagBaseline = ref('')
const draft = reactive<Record<string, any>>({}), dates = reactive<Record<string, string>>({}), dateBaseline = reactive<Record<string, string>>({}), dateErrors = reactive<Record<string, string>>({})
const drawer = ref<Drawer | null>(null), drawerDraft = reactive<Record<string, any>>({}), drawerBaseline = ref('')
const drawerElement = ref<HTMLElement | null>(null)
let drawerTrigger: HTMLElement | null = null
const moduleDirty = ref(false)
const moduleBusy = ref(false)
const selectedNodeId = ref<number | null>(null)
function showNode(id: number) { if (!allowLeave()) return; discard(); selectedNodeId.value = id; tab.value = 'overview' }
const groups: { title: string; fields: { key: keyof Project; label: string; wide?: boolean; long?: boolean }[] }[] = [
  { title: '项目属性', fields: [
    { key: 'projectName', label: '项目名称', wide: true }, { key: 'projectType', label: '项目类型' },
    { key: 'supervisingUnit', label: '主管部门' }, { key: 'managementAgency', label: '项目管理专业机构' },
    { key: 'projectSource', label: '所属专项' }, { key: 'wbs', label: 'WBS号' }, { key: 'projectCode', label: '相关编号' },
    { key: 'undertakingRole', label: '本单位在项目中的角色' }, { key: 'projectClassification', label: '项目分类' },
  ] },
  { title: '组织人员', fields: [
    { key: 'leadUnit', label: '牵头单位' }, { key: 'principalInvestigator', label: '项目总负责人' },
    { key: 'leadParticipatingUnits', label: '参与单位', wide: true, long: true },
    { key: 'responsibleDepartment', label: '公司内牵头部门' }, { key: 'projectManager', label: '公司内项目负责人' },
    { key: 'internalSupportDepartment', label: '公司内其他部门', wide: true, long: true },
  ] },
  { title: '项目内容', fields: [
    { key: 'introduction', label: '项目简介', wide: true, long: true }, { key: 'researchContent', label: '智芯研究内容', wide: true, long: true },
    { key: 'notes', label: '备注', wide: true, long: true },
  ] },
]
const requirements = computed(() => props.detail.requirements.filter(r => r.metricCategory === '成果'))
const actuals = computed(() => props.detail.actuals.filter(r => r.metricCategory === '成果').sort((a, b) => b.occurredDate.localeCompare(a.occurredDate) || b.id - a.id))
const sources = [{ key: 'national', label: '国拨', budget: 'companyNationalFunding' }, { key: 'self', label: '纯自筹', budget: 'companySelfFunding' }, { key: 'matching', label: '国网配套', budget: 'companyMatchingFunding' }]
const fundingRows = computed(() => sources.map(source => {
  const snapshots = props.detail.actuals.filter(a => a.metricCategory === '经费' && a.fundingSource === source.key && a.occurredDate <= props.today).sort((a, b) => b.occurredDate.localeCompare(a.occurredDate) || b.id - a.id)
  const budget = (project.value as any)[source.budget] as string | undefined
  const actual = snapshots[0]
  return { ...source, budget, actual, remaining: budget !== '' && budget != null && actual ? (Number(budget) - actual.actualValue).toFixed(6).replace(/\.?0+$/, '') || '0' : undefined,
    rate: Number(budget) > 0 && actual ? (actual.actualValue / Number(budget) * 100).toFixed(2) + '%' : '不适用' }
}))
const selectedRequirement = ref<Requirement | null>(null)
// Existing records have no stable requirement link. Do not infer links from similar names.
function parseTags(value: string) { return [...new Set(value.split(/[,，\n]/).map(v => v.trim()).filter(Boolean))] }
const tagDirty = computed(() => JSON.stringify(parseTags(tagInput.value)) !== tagBaseline.value)
const basicDirty = computed(() => basicEditing.value && (groups.some(group => group.fields.some(field => String(draft[field.key] ?? '') !== String(project.value[field.key] ?? ''))) || tagDirty.value))
const timeDirty = computed(() => detailDates.some(f => !f.unsupported && dates[f.key] !== dateBaseline[f.key]))
const drawerDirty = computed(() => ['requirement', 'actual', 'funding'].includes(drawer.value || '') && JSON.stringify(drawerDraft) !== drawerBaseline.value)
const dirty = computed(() => basicDirty.value || timeDirty.value || drawerDirty.value || moduleDirty.value)
watch(dirty, value => emit('dirty', value), { immediate: true })
watch(tab, value => sessionStorage.setItem(memoryKey.value, value))
function resetDates() { detailDates.forEach(f => { dates[f.key] = f.unsupported ? '' : String(project.value[f.key as keyof Project] || ''); dateBaseline[f.key] = dates[f.key]; delete dateErrors[f.key] }) }
watch(() => props.detail, () => { if (!timeDirty.value) resetDates() }, { immediate: true })
function failure(e: unknown) { error.value = e instanceof ApiError && e.status === 409 ? '数据已被其他用户修改。请保留当前输入，刷新核对后重试。' : e instanceof Error ? e.message : '保存失败，请重试' }
function allowLeave() { return !busy.value && !moduleBusy.value && (!dirty.value || window.confirm('还有未保存的修改，确定放弃并离开吗？')) }
function discard() { moduleDirty.value = false; basicEditing.value = false; resetDates(); drawer.value = null; error.value = '' }
function switchTab(value: Tab) { if (value === tab.value || !allowLeave()) return; discard(); tab.value = value }
function back() { if (allowLeave()) { discard(); emit('back') } }
async function startBasic() {
  Object.assign(draft, project.value)
  tagInput.value = (project.value.tags || []).map((tag: any) => typeof tag === 'string' ? tag : tag.name).filter(Boolean).join('，')
  tagBaseline.value = JSON.stringify(parseTags(tagInput.value))
  basicEditing.value = true; error.value = ''; message.value = ''
}
function cancelBasic() { if (!busy.value && (!basicDirty.value || window.confirm('放弃基本信息的未保存修改？'))) { basicEditing.value = false; error.value = '' } }
async function savedProject(payload: Project) {
  const saved = await api.updateProject(payload, project.value.successDate || '')
  detailDates.forEach(f => { if (!f.unsupported) { dates[f.key] = String(saved[f.key as keyof Project] || ''); dateBaseline[f.key] = dates[f.key] } })
  message.value = '已保存'
  return saved
}
async function saveBasic() {
  if (busy.value) return
  busy.value = true; error.value = ''
  try {
    const payload = { ...project.value }
    groups.forEach(g => g.fields.forEach(f => { (payload as any)[f.key] = String(draft[f.key] || '').trim() }))
    if (!payload.projectName) throw new Error('请填写项目名称')
    const saved = await savedProject(payload)
    if (tagDirty.value) await api.assignProjectTagNames(saved.projectName, saved.version!, parseTags(tagInput.value))
    basicEditing.value = false
    emit('changed', saved)
  } catch (e) { failure(e) } finally { busy.value = false }
}
function validateDate(key: string) {
  const field = detailDates.find(f => f.key === key)!
  if (field.unsupported) return true
  const normalized = normalizeDetailDate(dates[key])
  if (normalized === null) { dateErrors[key] = '请输入真实日期，例如 2026-10-12'; return false }
  if (normalized && !field.planned && normalized > props.today) { dateErrors[key] = '实际发生日期不能晚于今天'; return false }
  dates[key] = normalized; delete dateErrors[key]; return true
}
async function saveDates() {
  if (busy.value) return
  const valid = detailDates.map(f => validateDate(f.key)).every(Boolean)
  if (!valid) return
  const cleared = detailDates.filter(f => !f.unsupported && project.value[f.key as keyof Project] && !dates[f.key])
  if (cleared.length && !window.confirm('将清空以下日期：\n' + cleared.map(f => f.label).join('、') + '\n确认保存？')) return
  busy.value = true; error.value = ''
  try {
    const payload = { ...project.value }
    detailDates.filter(f => !f.unsupported).forEach(f => { (payload as any)[f.key] = dates[f.key] })
    const saved = await savedProject(payload)
    emit('changed', saved)
  } catch (e) { failure(e) } finally { busy.value = false }
}
function cancelDates() { if (!busy.value && (!timeDirty.value || window.confirm('放弃时间信息的未保存修改？'))) { resetDates(); error.value = '' } }
async function openDrawer(kind: Drawer, record?: Requirement | Actual) {
  if (drawerDirty.value && !window.confirm('放弃侧栏的未保存修改？')) return
  drawerTrigger = document.activeElement as HTMLElement
  Object.keys(drawerDraft).forEach(k => delete drawerDraft[k])
  error.value = ''; message.value = ''
  selectedRequirement.value = kind === 'requirementView' ? record as Requirement : null
  Object.assign(drawerDraft, kind === 'funding' ? { occurredDate: props.today, national: '', self: '', matching: '', description: '' } :
    { metricCategory: '成果', outcomeCategory: '', outcomeName: '', unit: '项', targetValue: '', actualValue: '', targetDate: '', occurredDate: props.today, description: '', reference: '', comparison: '大于等于', targetMode: '累计目标' }, record || {})
  drawerBaseline.value = JSON.stringify(drawerDraft); drawer.value = kind
  await nextTick(); drawerElement.value?.focus()
}
function closeDrawer() {
  if (busy.value || (drawerDirty.value && !window.confirm('放弃侧栏的未保存修改？'))) return
  drawer.value = null; error.value = ''; nextTick(() => drawerTrigger?.focus())
}
function checkDate(value: string, actual = false) {
  const result = normalizeDetailDate(value)
  if (!result) throw new Error('请填写真实、完整的日期')
  if (actual && result > props.today) throw new Error('实际发生日期不能晚于今天')
  return result
}
async function saveDrawer() {
  if (busy.value) return
  busy.value = true; error.value = ''
  try {
    const value: Record<string, any> = { ...drawerDraft, projectName: project.value.projectName, successDate: project.value.successDate || '' }
    if (drawer.value === 'funding') {
      value.occurredDate = checkDate(value.occurredDate, true)
      const filled = sources.filter(s => value[s.key] !== '')
      if (!filled.length) throw new Error('请至少填写一项累计使用量，未知金额留空')
      if (filled.some(s => !/^\d+(\.\d{1,6})?$/.test(value[s.key]))) throw new Error('金额须为非负数，最多六位小数')
      await api.updateProgress(project.value.id!, project.value.version!, [], filled.map(s => ({ metricCategory: '经费' as const, fundingSource: s.key, occurredDate: value.occurredDate, actualValue: Number(value[s.key]), description: value.description || '累计使用量更新', projectName: project.value.projectName, successDate: project.value.successDate || '' })))
    } else {
      const isRequirement = drawer.value === 'requirement'
      const dateKey = isRequirement ? 'targetDate' : 'occurredDate'
      value[dateKey] = checkDate(value[dateKey], !isRequirement)
      const quantity = isRequirement ? 'targetValue' : 'actualValue'
      if (!/^\d+(\.\d{1,6})?$/.test(String(value[quantity]))) throw new Error('请填写非负目标值或实际值，最多六位小数')
      value[quantity] = Number(value[quantity])
      const resource = isRequirement ? 'requirements' : 'actuals'
      if (value.id) await api.updateRecord(resource, value.id, value)
      else await api.createRecord(resource, value)
    }
    drawer.value = null; drawerBaseline.value = ''; emit('changed', project.value); message.value = '已保存，正在刷新记录'
  } catch (e) { failure(e) } finally { busy.value = false }
}
async function exportProject() {
  if (busy.value) return
  busy.value = true; error.value = ''
  try {
    const result = await api.exportProjects([{ projectName: project.value.projectName, successDate: project.value.successDate || '' }], props.today)
    const url = URL.createObjectURL(result.blob), anchor = document.createElement('a')
    anchor.href = url; anchor.download = result.filename; anchor.click(); window.setTimeout(() => URL.revokeObjectURL(url), 1000)
  } catch (e) { failure(e) } finally { busy.value = false }
}
async function deleteProject() {
  if (!allowLeave() || !window.confirm('确定永久删除项目“' + project.value.projectName + '”？此操作不能撤销。')) return
  busy.value = true; error.value = ''
  try { await api.deleteProject(project.value.projectName, project.value.successDate || '', project.value.version); discard(); emit('deleted') } catch (e) { failure(e) } finally { busy.value = false }
}
const drawerTitle = computed(() => ({ audit: '项目记录与审计', requirement: drawerDraft.id ? '编辑成果要求' : '新增成果要求', actual: drawerDraft.id ? '编辑实际产出' : '记录实际产出', funding: '更新实际累计使用量', requirementView: '成果要求详情', fundingHistory: '实际使用量历史', timeHistory: '时间修改记录' }[drawer.value || 'audit']))
function beforeUnload(event: BeforeUnloadEvent) { if (dirty.value) { event.preventDefault(); event.returnValue = '' } }
function trapFocus(event: KeyboardEvent) {
  if (event.key === 'Escape') { event.preventDefault(); closeDrawer(); return }
  if (event.key !== 'Tab') return
  const elements = drawerElement.value?.querySelectorAll<HTMLElement>('button:not(:disabled), input:not(:disabled), select:not(:disabled), textarea:not(:disabled), summary, [tabindex="0"]')
  if (!elements?.length) return
  const first = elements[0], last = elements[elements.length - 1]
  if (event.shiftKey && (document.activeElement === first || document.activeElement === drawerElement.value)) { event.preventDefault(); last.focus() }
  else if (!event.shiftKey && (document.activeElement === last || document.activeElement === drawerElement.value)) { event.preventDefault(); first.focus() }
}
watch(drawer, value => { document.body.style.overflow = value ? 'hidden' : '' })
onMounted(() => window.addEventListener('beforeunload', beforeUnload))
onBeforeUnmount(() => { window.removeEventListener('beforeunload', beforeUnload); document.body.style.overflow = ''; emit('dirty', false) })
defineExpose({ allowLeave, discard })
</script>

<template>
  <main class="project-workspace">
    <header class="workspace-head">
      <div class="workspace-breadcrumb"><button @click="back">← 返回台账</button><span>项目详情</span></div>
      <div class="workspace-title-row"><div class="workspace-identity"><p class="workspace-status">{{ project.projectStatus || '状态未设置' }}<span v-if="project.projectType">{{ project.projectType }}</span></p><h1>{{ project.projectName }}</h1><p class="workspace-owner"><span>公司内牵头部门 <strong>{{ project.responsibleDepartment || '未填写' }}</strong></span><span>公司内项目负责人 <strong>{{ project.projectManager || '未填写' }}</strong></span></p></div><div class="workspace-actions"><button :disabled="busy" @click="exportProject">导出资料</button><button @click="openDrawer('audit')">项目记录</button></div></div>
    </header>
    <nav class="workspace-tabs" aria-label="项目信息模块"><button v-for="item in tabs" :key="item.key" :class="{ active: tab === item.key }" :aria-current="tab === item.key ? 'page' : undefined" @click="switchTab(item.key)">{{ item.label }}</button></nav>
    <div class="workspace-body">
      <p v-if="error && !drawer" class="workspace-feedback error" role="alert">{{ error }}</p><p v-if="message" class="workspace-feedback" role="status">{{ message }}</p>
      <ProjectOverview v-if="tab === 'overview'" :detail="detail" :today="today" :initial-node-id="selectedNodeId" @changed="emit('changed', project)" @dirty="moduleDirty = $event" @busy="moduleBusy = $event" />
      <section v-else-if="tab === 'basic'" class="workspace-surface">
        <form @submit.prevent="saveBasic"><div class="module-heading"><div><h2>基本信息</h2><p>项目档案、组织人员与研究内容</p></div><button v-if="!basicEditing" class="primary" type="button" @click="startBasic">编辑基本信息</button><div v-else class="module-actions"><button type="button" :disabled="busy" @click="cancelBasic">取消</button><button class="primary" :disabled="busy || !basicDirty">{{ busy ? '保存中…' : '保存基本信息' }}</button></div></div>
          <section v-for="group in groups" :key="group.title" class="basic-group"><h3>{{ group.title }}</h3><div class="field-grid"><div v-for="field in group.fields" :key="field.key" class="info-field" :class="{ wide: field.wide }"><label v-if="basicEditing">{{ field.label }}<textarea v-if="field.long" v-model="draft[field.key]" rows="3" /><input v-else v-model="draft[field.key]" :required="field.key === 'projectName'" /></label><template v-else><span class="field-label">{{ field.label }}</span><p>{{ project[field.key] || '未填写' }}</p></template></div></div></section>
        </form>
        <section class="basic-group"><h3>项目标签</h3><label v-if="basicEditing" class="tag-input-label"><span>自定义标签</span><input v-model="tagInput" placeholder="多个标签用逗号分隔，可直接新增" /></label><div v-else-if="project.tags?.length" class="plain-tags"><span v-for="(tagValue, index) in project.tags" :key="index">{{ typeof tagValue === 'string' ? tagValue : tagValue.name }}</span></div><p v-else-if="!basicEditing" class="empty-inline">暂无标签</p></section>
        <section class="basic-group"><h3>项目整体资金（万元）</h3><div class="field-grid"><div class="info-field"><span class="field-label">国拨</span><p>{{ project.nationalFunding || '未填写' }}</p></div><div class="info-field"><span class="field-label">自筹</span><p>{{ project.selfFunding || '未填写' }}</p></div><div class="info-field"><span class="field-label">项目总资金</span><p>{{ project.totalFunding || '未填写' }}</p></div></div></section><section class="basic-group"><h3>原表课题资料</h3><dl v-if="project.topicLeadUnit || project.topicLeader" class="legacy-fields"><div><dt>原表课题牵头单位</dt><dd>{{ project.topicLeadUnit || '未填写' }}</dd></div><div><dt>原表课题负责人</dt><dd>{{ project.topicLeader || '未填写' }}</dd></div></dl></section>
        <section v-if="api.isAdmin()" class="management-area"><div><h3>管理操作</h3><p>删除项目需要管理员权限，并遵循系统配置的关联数据策略。</p></div><button class="danger-button" :disabled="busy || props.dictionaries.deletePolicy !== 'cascade'" :title="props.dictionaries.deletePolicy !== 'cascade' ? '尚未配置删除关联策略' : undefined" @click="deleteProject">删除项目</button></section>
      </section>
      <section v-else-if="tab === 'time'" class="workspace-surface"><form @submit.prevent="saveDates"><div class="module-heading"><div><h2>时间信息</h2><p>直接填写日期，支持 2026-10-12、2026/10/12 或 20261012</p></div><button type="button" @click="openDrawer('timeHistory')">查看历史</button></div><div class="date-grid"><div v-for="field in detailDates" :key="field.key" class="date-field"><label :for="'date-' + field.key">{{ field.label }}</label><div class="date-input"><input :id="'date-' + field.key" v-model="dates[field.key]" type="text" inputmode="numeric" :disabled="field.unsupported" :placeholder="field.unsupported ? '尚未接入延期记录' : 'YYYY-MM-DD'" :aria-invalid="!!dateErrors[field.key]" :aria-describedby="dateErrors[field.key] ? 'error-' + field.key : undefined" @blur="validateDate(field.key)" /><label v-if="!field.unsupported" class="calendar-helper">日历<input type="date" :value="normalizeDetailDate(dates[field.key]) || ''" :max="field.planned ? undefined : today" :aria-label="field.label + '日历选择'" @change="dates[field.key] = ($event.target as HTMLInputElement).value; validateDate(field.key)" /></label><button v-if="dates[field.key] && !field.unsupported" type="button" :aria-label="'清空' + field.label" @click="dates[field.key] = ''; delete dateErrors[field.key]">清空</button></div><p v-if="dateErrors[field.key]" :id="'error-' + field.key" class="field-error">{{ dateErrors[field.key] }}</p></div></div><footer class="inline-save"><span>{{ timeDirty ? '有未保存的时间修改' : '未知日期可留空' }}</span><div class="module-actions"><button type="button" :disabled="busy || !timeDirty" @click="cancelDates">取消修改</button><button class="primary" :disabled="busy || !timeDirty">{{ busy ? '保存中…' : '保存时间信息' }}</button></div></footer></form></section>
      <DetailFundingOutcomes v-else-if="tab === 'funding' || tab === 'outcomes'" :key="tab" :detail="detail" :today="today" :mode="tab" @changed="emit('changed', project)" @dirty="moduleDirty = $event" />
      <ActivityPanel v-else :detail="detail" :today="today" issues-only @changed="emit('changed', project)" @dirty="moduleDirty = $event" @busy="moduleBusy = $event" @node="showNode" />
    </div>
    <Teleport to="body"><div v-if="drawer" class="workspace-drawer-backdrop" @mousedown.self="closeDrawer"><section ref="drawerElement" class="workspace-drawer" role="dialog" aria-modal="true" aria-labelledby="workspace-drawer-title" tabindex="-1" @keydown="trapFocus"><header><h2 id="workspace-drawer-title">{{ drawerTitle }}</h2><button :disabled="busy" aria-label="关闭侧栏" @click="closeDrawer">×</button></header><form class="drawer-form" @submit.prevent="saveDrawer"><div class="drawer-body">
      <p v-if="error" class="workspace-feedback error" role="alert">{{ error }}</p>
      <template v-if="drawer === 'audit'"><dl class="record-metadata"><div><dt>项目ID</dt><dd>{{ project.id }}</dd></div><div><dt>创建时间</dt><dd>{{ project.createdAt || '未记录' }}</dd></div><div><dt>最近修改时间</dt><dd>{{ project.updatedAt || '未记录' }}</dd></div><div><dt>版本</dt><dd>{{ project.version }}</dd></div></dl><p class="table-note">所有重要修改保留操作记录，可在下方查看。</p><AuditPanel v-if="project.id" :project-id="project.id" /></template>
      <template v-else-if="drawer === 'timeHistory'"><p class="table-note">以下为操作审计，尚未建立原始计划和历次调整的要求版本。</p><AuditPanel v-if="project.id" :project-id="project.id" dates-only /></template>
      <template v-else-if="drawer === 'fundingHistory'"><p class="table-note">本单位累计使用量快照，单位：万元</p><div class="snapshot-list"><article v-for="row in [...detail.actuals].filter(a => a.metricCategory === '经费').sort((a, b) => b.occurredDate.localeCompare(a.occurredDate) || b.id - a.id)" :key="row.id"><time>{{ row.occurredDate }}</time><strong>{{ sources.find(s => s.key === row.fundingSource)?.label }} · {{ row.actualValue }}</strong><p>{{ row.description }}</p></article><p v-if="!detail.actuals.some(a => a.metricCategory === '经费')" class="empty-inline">暂无实际快照</p></div></template>
      <template v-else-if="drawer === 'requirementView' && selectedRequirement"><dl class="record-metadata"><div><dt>类型</dt><dd>{{ selectedRequirement.outcomeCategory }}</dd></div><div><dt>要求内容</dt><dd>{{ selectedRequirement.outcomeName }}</dd></div><div><dt>目标</dt><dd>{{ selectedRequirement.targetValue }} {{ selectedRequirement.unit }}</dd></div><div><dt>完成期限</dt><dd>{{ selectedRequirement.targetDate }}</dd></div><div><dt>认定条件</dt><dd>{{ selectedRequirement.comparison }} · {{ selectedRequirement.description || '未填写其他条件' }}</dd></div></dl><p class="table-note">尚无稳定ID关联的对应产出，需人工核对。</p><button type="button" @click="openDrawer('requirement', selectedRequirement!)">编辑要求</button></template>
      <div v-else-if="drawer === 'funding'" class="drawer-fields"><p class="table-note">本单位汇总 · 一次填写各分类截至某日的累计量。未知金额留空，零金额填写 0。</p><label>实际截至日期<input v-model="drawerDraft.occurredDate" placeholder="YYYY-MM-DD" required /></label><label v-for="source in sources" :key="source.key">{{ source.label }}（万元）<input v-model="drawerDraft[source.key]" inputmode="decimal" placeholder="未知可留空" /></label><label>数据说明<textarea v-model="drawerDraft.description" /></label></div>
      <div v-else class="drawer-fields"><label>成果类型<input v-model="drawerDraft.outcomeCategory" aria-label="成果类型" list="detail-outcome-types" required /><datalist id="detail-outcome-types"><option v-for="category in dictionaries.outcomeCategories || ['论文', '专利', '软件', '硬件', '技术指标']" :key="category">{{ category }}</option></datalist></label><label>{{ drawer === 'requirement' ? '具体要求 / 指标名称' : '产出名称 / 指标名称' }}<input v-model="drawerDraft.outcomeName" required maxlength="120" /></label><div class="drawer-fields-pair"><label>{{ drawer === 'requirement' ? '目标值' : '实际值' }}<input v-if="drawer === 'requirement'" v-model="drawerDraft.targetValue" inputmode="decimal" required /><input v-else v-model="drawerDraft.actualValue" inputmode="decimal" required /></label><label>单位<input v-model="drawerDraft.unit" required maxlength="16" /></label></div><label v-if="drawer === 'requirement'">完成期限<input v-model="drawerDraft.targetDate" placeholder="YYYY-MM-DD" required /></label><label v-else>发生日期<input v-model="drawerDraft.occurredDate" placeholder="YYYY-MM-DD" required /></label><label v-if="drawer === 'requirement'">判定规则<select v-model="drawerDraft.comparison"><option>大于等于</option><option>小于等于</option><option>等于</option></select></label><label>{{ drawer === 'requirement' ? '认定条件 / 说明' : '完成情况说明' }}<textarea v-model="drawerDraft.description" :required="drawer === 'actual'" /></label><label v-if="drawer === 'actual'">证明材料引用<input v-model="drawerDraft.reference" /></label></div>
      </div><footer><span v-if="drawerDirty" class="muted">尚未保存</span><button type="button" :disabled="busy" @click="closeDrawer">{{ ['audit', 'timeHistory', 'fundingHistory', 'requirementView'].includes(drawer) ? '关闭' : '取消' }}</button><button v-if="['requirement', 'actual', 'funding'].includes(drawer)" class="primary" :disabled="busy">{{ busy ? '保存中…' : '保存' }}</button></footer></form></section></div></Teleport>
  </main>
</template>

<style scoped>
.project-workspace{--detail-blue:#446b99;--detail-border:#e1e6ed;--detail-muted:#778392;color:#263344;max-width:1480px;margin:0 auto;padding:24px clamp(18px,3vw,48px) 48px}
.project-workspace button,.workspace-drawer button{border:1px solid #d8dfe8;border-radius:5px;background:#fff;padding:8px 14px;white-space:nowrap;min-height:36px}
.project-workspace .primary,.workspace-drawer .primary{background:#446b99!important;border-color:#446b99!important;color:#fff!important}
.project-workspace button:focus-visible,.workspace-drawer button:focus-visible{outline:2px solid #446b99;outline-offset:3px}
.workspace-breadcrumb{display:flex;align-items:center;gap:16px;color:var(--detail-muted);font-size:12px;margin-bottom:22px}.workspace-breadcrumb button{padding:0;min-height:28px;border:0;background:none;color:#446b99}.workspace-breadcrumb span{border-left:1px solid #d8dfe8;padding-left:16px}
.workspace-title-row{display:flex;justify-content:space-between;align-items:flex-start;gap:28px}.workspace-identity{min-width:0;flex:1}.workspace-identity h1{font-size:26px;line-height:1.5;font-weight:650;margin:8px 0 14px;overflow-wrap:anywhere;letter-spacing:0}.workspace-status{color:#446b99;margin:0;font-size:13px}.workspace-status span{margin-left:14px;padding-left:14px;border-left:1px solid #d8dfe8;color:var(--detail-muted)}.workspace-owner{display:flex;flex-wrap:wrap;gap:12px 28px;font-size:12px;color:var(--detail-muted);margin:0}.workspace-owner strong{color:#435164;font-weight:500;margin-left:8px}.workspace-actions{display:flex;gap:8px;padding-top:28px}
.workspace-tabs{position:sticky;top:0;z-index:10;display:flex;gap:26px;margin:26px 0 20px;background:#f4f7f7;border-bottom:1px solid #dce3eb;overflow-x:auto}.workspace-tabs button{background:none;border:0;border-bottom:2px solid transparent;border-radius:0;padding:13px 2px;font-weight:500;color:#667386}.workspace-tabs button.active{color:#446b99;border-bottom-color:#446b99;font-weight:650}
.workspace-body{display:grid;gap:18px}.workspace-surface{min-width:0;background:#fff;border:1px solid var(--detail-border);border-radius:7px;overflow:hidden}.module-heading{display:flex;justify-content:space-between;align-items:center;gap:18px;padding:24px 28px;border-bottom:1px solid #edf0f4}.module-heading h2{font-size:18px;margin:0;font-weight:650}.module-heading p{font-size:12px;color:var(--detail-muted);margin:5px 0 0}.module-actions{display:flex;gap:8px;align-items:center;flex-wrap:wrap}.basic-group{padding:24px 28px;border-bottom:1px solid #edf0f4}.basic-group:last-child{border-bottom:0}.basic-group h3{font-size:14px;margin:0 0 20px;font-weight:650;color:#36465b}.field-grid{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:22px 36px}.info-field{min-width:0}.info-field.wide{grid-column:1/-1}.field-label{font-size:12px;color:var(--detail-muted)}.info-field p{font-size:14px;font-weight:400;margin:7px 0 0;white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.8}.info-field label{font-size:12px;font-weight:500}.plain-tags{display:flex;gap:10px;flex-wrap:wrap}.plain-tags span{padding:4px 10px;border:1px solid #e1e6ed;border-radius:4px;color:#526277;font-size:12px}.tag-input-label{display:grid;gap:8px;max-width:680px;color:var(--detail-muted);font-size:12px}.tag-input-label input{width:100%}.empty-inline{color:var(--detail-muted);font-size:13px;line-height:1.8;margin:0}.legacy-fields{display:flex;gap:32px;margin:16px 0 0;font-size:12px}.legacy-fields dt{color:var(--detail-muted)}.legacy-fields dd{margin:6px 0 0}.management-area{display:flex;justify-content:space-between;align-items:center;gap:20px;background:#fcfcfd;padding:22px 28px}.management-area h3{font-size:13px;margin:0}.management-area p{font-size:12px;color:var(--detail-muted);margin:5px 0 0}.project-workspace .danger-button{color:#a04c4c;border-color:#e3cfcf;background:#fff}
.date-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:22px 44px;padding:26px 28px 32px}.date-field label{margin-bottom:8px;font-size:12px;font-weight:500}.date-input{display:flex;align-items:center;gap:8px}.date-input input{min-width:0;padding:10px 12px;font-variant-numeric:tabular-nums}.calendar-helper{position:relative!important;display:block!important;flex-shrink:0;padding:8px;color:#446b99;cursor:pointer;margin:0!important}.calendar-helper input{position:absolute;inset:0;opacity:0;width:100%;height:100%;cursor:pointer}.date-input button{font-size:12px;color:#778392;border:0;padding:7px 0}.date-input input:disabled{background:#f5f7fa;color:#85909f}.field-error{font-size:12px;color:#ac4343;margin:6px 0 0}.inline-save{padding:18px 28px;border-top:1px solid #edf0f4;background:#fcfcfd;display:flex;justify-content:space-between;gap:20px;align-items:center}.inline-save>span{font-size:12px;color:var(--detail-muted)}
.workspace-table{overflow-x:auto}.workspace-table table{width:100%;border-collapse:collapse;min-width:620px;font-size:13px}.workspace-table th{font-weight:500;font-size:12px;color:#68768a;background:#f8fafc;text-align:left;border-bottom:1px solid #e7ecf2;padding:13px 22px;white-space:nowrap}.workspace-table td{padding:17px 22px;border-bottom:1px solid #edf0f4;vertical-align:top;line-height:1.7;max-width:380px;overflow-wrap:anywhere}.workspace-table tr:last-child td{border-bottom:0}.workspace-table .numeric{text-align:right;font-variant-numeric:tabular-nums}.workspace-table strong{font-weight:500}.workspace-table small{display:block;color:#85909f;font-size:12px}.table-note{font-size:12px;color:#778392;line-height:1.8;margin:0;padding:15px 28px}.workspace-empty{text-align:center;padding:54px 24px 60px;color:#85909f}.workspace-empty h3{font-size:15px;color:#657388;font-weight:500;margin:0 0 10px}.workspace-empty p{font-size:12px;line-height:1.8;margin:0}.module-switch{display:flex;gap:20px;margin:0 28px;border-bottom:1px solid #edf0f4}.module-switch button{background:none;border:0;border-bottom:2px solid transparent;border-radius:0;color:#778392;padding:16px 0;font-size:13px}.module-switch button.active{color:#446b99;border-bottom-color:#446b99}.module-switch span{color:#85909f;font-size:11px;margin-left:4px}.issue-filters{display:flex;gap:6px;padding:20px 28px 0}.issue-filters button{font-size:12px;min-height:30px;padding:4px 12px;border-color:transparent;color:#778392}.issue-filters button.active{color:#446b99;background:#eef3f9;border-color:#dce5f0}.project-workspace .text-button{color:#446b99;border:0;background:none;padding:0;min-height:26px;font-size:12px}
.progress-list{padding:4px 28px}.progress-list article{padding:22px 0;border-bottom:1px solid #edf0f4}.progress-list article:last-child{border:0}.progress-list header{display:flex;justify-content:space-between;align-items:center}.progress-list time{font-size:12px;color:#778392;font-variant-numeric:tabular-nums}.progress-list p{white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.9}.progress-list dl{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:16px;margin:14px 0 0}.progress-list dt{font-size:12px;color:#778392}.progress-list dd{font-size:13px;white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.8;margin:5px 0 0}.muted{color:#778392}.workspace-feedback{background:#edf4fa;border:1px solid #dce6f0;border-radius:5px;padding:12px 16px;margin:0;color:#446b99;font-size:13px}.workspace-feedback.error{background:#fcf3f3;border-color:#ecdada;color:#a34747}
.workspace-drawer-backdrop{position:fixed;inset:0;z-index:150;background:#1e293b40;display:flex;justify-content:flex-end}.workspace-drawer{width:clamp(440px,42vw,720px);max-width:100%;height:100dvh;display:flex;flex-direction:column;background:#fff;outline:none;--detail-muted:#778392;color:#263344}.workspace-drawer>header{display:flex;align-items:center;justify-content:space-between;gap:16px;padding:22px 28px;border-bottom:1px solid #e1e6ed;flex-shrink:0}.workspace-drawer h2{font-size:18px;margin:0;font-weight:650}.workspace-drawer>header button{font-size:23px;border:0;padding:0 4px;background:none}.drawer-form{display:flex;flex-direction:column;min-height:0;flex:1}.drawer-body{flex:1;overflow-y:auto;padding:24px 28px;min-height:0}.drawer-body .table-note{padding:0;margin:0 0 20px}.drawer-fields{display:grid;gap:20px}.drawer-fields label{font-weight:500;font-size:12px;color:#627085}.drawer-fields-pair{display:grid;grid-template-columns:1fr 1fr;gap:16px}.drawer-fields input,.drawer-fields textarea,.info-field input,.info-field textarea{border-color:#d8dfe8;border-radius:5px}.drawer-fields input:focus,.drawer-fields textarea:focus,.info-field input:focus,.info-field textarea:focus,.date-input input:focus{border-color:#446b99;box-shadow:0 0 0 3px #446b9910}.drawer-form>footer{padding:18px 28px;border-top:1px solid #e1e6ed;display:flex;justify-content:flex-end;align-items:center;gap:10px;flex-shrink:0;background:#fff}.drawer-form>footer span{margin-right:auto;font-size:12px}.record-metadata{margin:0 0 24px;display:grid;gap:18px}.record-metadata dt{color:#778392;font-size:12px}.record-metadata dd{margin:5px 0 0;white-space:pre-wrap;overflow-wrap:anywhere;line-height:1.8}.snapshot-list article{padding:18px 0;border-bottom:1px solid #e1e6ed}.snapshot-list time{display:block;font-size:12px;color:#778392;margin-bottom:8px}.snapshot-list strong{font-size:14px;font-weight:500}.snapshot-list p{font-size:13px;color:#778392;white-space:pre-wrap}
@media(max-width:1000px){.field-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.workspace-title-row{flex-direction:column;gap:16px}.workspace-actions{padding-top:0}.workspace-identity h1{font-size:24px}.progress-list dl{grid-template-columns:1fr 1fr}}
@media(max-width:640px){.project-workspace{padding:18px 14px 32px}.workspace-breadcrumb{margin-bottom:16px}.workspace-identity h1{font-size:21px}.workspace-owner{display:grid;gap:7px}.workspace-tabs{gap:24px;margin:20px 0 14px}.workspace-tabs button{font-size:13px}.module-heading{padding:20px 18px;align-items:flex-start;flex-wrap:wrap}.module-heading h2{font-size:17px}.module-heading p{line-height:1.7}.basic-group{padding:22px 18px}.field-grid{grid-template-columns:1fr;gap:18px}.info-field.wide{grid-column:auto}.date-grid{grid-template-columns:1fr;padding:22px 18px;gap:20px}.inline-save{padding:16px 18px;flex-wrap:wrap}.inline-save .module-actions{margin-left:auto}.module-switch{margin:0 18px}.table-note{padding:14px 18px}.management-area{padding:20px 18px;align-items:flex-start;flex-wrap:wrap}.legacy-fields{flex-direction:column;gap:14px}.progress-list{padding:0 18px}.progress-list dl{grid-template-columns:1fr}.issue-filters{padding:18px 18px 0}.workspace-drawer{width:100%}.workspace-drawer>header,.drawer-form>footer{padding:18px}.drawer-body{padding:22px 18px}.workspace-table table{min-width:600px}}
</style>


