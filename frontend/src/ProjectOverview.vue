<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api, ApiError } from './api'
import ActivityPanel from './ActivityPanel.vue'
import WorkflowFollowups from './WorkflowFollowups.vue'
import { orderTimelineNodes, timelineConnectionStates } from './timeline'
import { approvalPlatforms, type ApprovalFields, type ApprovalRecord } from './types'
import type { PlanAction, PlanNode, PlanNodeStatus, ProjectActivity, ProjectDetail, ProjectPlan, WorkflowStartStage } from './types'

const props = defineProps<{ detail: ProjectDetail; today: string; isAdmin: boolean; initialNodeId?: number | null }>()
const emit = defineEmits<{ changed: []; dirty: [value: boolean]; busy: [value: boolean] }>()
const activity = ref<ProjectActivity>({ records: [], issues: [] })
const selectedId = ref<number | null>(props.initialNodeId || null)
const detailView = ref<'progress' | 'actions' | 'issues' | 'approvals'>('actions')
const followupPanel = ref<InstanceType<typeof WorkflowFollowups> | null>(null)
const activityPanel = ref<InstanceType<typeof ActivityPanel> | null>(null)
const mapElement = ref<HTMLElement | null>(null), mapWidth = ref(900)
let observer: ResizeObserver | undefined
const columns = computed(() => mapWidth.value < 520 ? 1 : mapWidth.value < 760 ? 2 : mapWidth.value < 1060 ? 3 : 4)
const rowHeight = computed(() => columns.value === 1 ? 132 : 176)
const mapHeight = computed(() => Math.ceil(orderedNodes.value.length / columns.value) * rowHeight.value)
function position(index: number) {
  const row = Math.floor(index / columns.value), offset = index % columns.value
  const column = row % 2 ? columns.value - 1 - offset : offset
  return { row, column, x: columns.value === 1 ? 35 : (column + .5) * mapWidth.value / columns.value, y: row * rowHeight.value + 35 }
}
const connectionStates = computed(() => timelineConnectionStates(orderedNodes.value))
const connections = computed(() => orderedNodes.value.slice(0, -1).map((_, index) => {
  const a = position(index), b = position(index + 1), forward = a.row % 2 === 0
  let path = `M ${a.x} ${a.y} L ${b.x} ${b.y}`
  if (a.row !== b.row && columns.value > 1) {
    const edge = forward ? mapWidth.value - 12 : 12, inner = edge + (forward ? -22 : 22)
    path = `M ${a.x} ${a.y} H ${inner} Q ${edge} ${a.y} ${edge} ${a.y+22} V ${b.y-22} Q ${edge} ${b.y} ${inner} ${b.y} H ${b.x}`
  }
  return { path, done: connectionStates.value[index], arrowX: a.row === b.row ? (a.x + b.x) / 2 : columns.value === 1 ? a.x : forward ? mapWidth.value-12 : 12, arrowY: a.row === b.row ? a.y : (a.y+b.y)/2, rotation: a.row !== b.row ? 90 : forward ? 0 : 180 }
}))
const selectedNode = computed(() => orderedNodes.value.find(n => n.id === selectedId.value) || currentNode.value || orderedNodes.value[orderedNodes.value.length-1])
const selectedRecords = computed(() => activity.value.records.filter(v => v.nodeId === selectedNode.value?.id))
const selectedIssues = computed(() => activity.value.issues.filter(i => i.nodeId === selectedNode.value?.id || selectedRecords.value.some(v => v.issueId === i.id)))
function issueCount(id: number) { return activity.value.issues.filter(i => i.status !== '已解决' && (i.nodeId === id || activity.value.records.some(v => v.nodeId === id && v.issueId === i.id))).length }
function selectNode(id: number) { selectedId.value = id }
watch(() => props.initialNodeId, id => { if (id) selectNode(id) })
watch(mapElement, el => { observer?.disconnect(); if (el) { observer = new ResizeObserver(entries => { mapWidth.value = entries[0]!.contentRect.width }); observer.observe(el) } })
onBeforeUnmount(() => observer?.disconnect())
const plan = ref<ProjectPlan>({ id: 0, projectId: props.detail.project.id || '', nodes: [] })
const busy = ref(false), error = ref(''), notice = ref('')
const initializationEditor = ref(false)
const reinitializationVersion = ref<number | null>(null)
const reinitializing = computed(() => reinitializationVersion.value !== null)
const initializationDefaults = { stage: '' as WorkflowStartStage | '', executionChoice: '待确认', lastCompletedCode: '', evaluationCompleted: false, applicationFailed: false, terminated: false, actualDate: '', result: '', evidence: '', confirmReset: true }
const initialization = reactive({ ...initializationDefaults })
const applicationHistory = [{ code: 'reporting', name: '申报报备' }, { code: 'duplication_check', name: '查重' }, { code: 'decision', name: '申报决策' }, { code: 'submission', name: '正式提交' }]
const executionHistory = [{ code: 'confidentiality', name: '签署保密协议书' }, { code: 'establishment', name: '建项' }, { code: 'midterm', name: '中期' }]
const initializationMilestone = computed(() => {
  if (initialization.terminated) return { code: 'termination', name: '项目终止' }
  switch (initialization.stage) {
    case 'accepted': return initialization.evaluationCompleted ? { code: 'evaluation', name: '评价' } : { code: 'acceptance', name: '验收' }
    case 'closed': return { code: 'closing', name: '结题' }
    case 'application_success': return executionHistory.find(n => n.code === initialization.lastCompletedCode) || { code: 'application_result', name: '申报成功' }
    case 'application': return initialization.applicationFailed ? { code: 'application_result', name: '申报失败' } : applicationHistory.find(n => n.code === initialization.lastCompletedCode)
    default: return undefined
  }
})
const initializationNodes = computed(() => {
  if (initialization.terminated) return ['项目终止（已确认）']
  const completed = initializationMilestone.value
  let pending: string[] = []
  switch (initialization.stage) {
    case 'accepted': pending = initialization.evaluationCompleted ? [] : ['评价']; break
    case 'closed': pending = ['验收']; break
    case 'application_success':
      if (initialization.executionChoice === '需要执行') {
        const index = executionHistory.findIndex(n => n.code === completed?.code)
        pending = [...executionHistory.slice(index + 1).map(n => n.name), '结题', '验收']
      }
      break
    case 'application':
      if (!initialization.applicationFailed) {
        const index = applicationHistory.findIndex(n => n.code === completed?.code)
        pending = [...applicationHistory.slice(index + 1).map(n => n.name), '申报结果']
      }
      break
  }
  return [...(completed ? [completed.name + '（已完成）'] : []), ...pending]
})
watch(() => initialization.stage, () => {
  initialization.lastCompletedCode = ''; initialization.executionChoice = '待确认'
  initialization.evaluationCompleted = false; initialization.applicationFailed = false; initialization.terminated = false
})
watch(() => initialization.executionChoice, () => { initialization.lastCompletedCode = '' })
watch(() => initializationMilestone.value?.code, code => {
  const dates: Record<string, string> = { acceptance: project.value.acceptanceDate || '', closing: project.value.actualEndDate || '', application_result: initialization.applicationFailed ? '' : project.value.successDate || '', reporting: project.value.reportingDate || '', decision: project.value.decisionDate || '', submission: project.value.applicationDate || '', confidentiality: project.value.confidentialityDate || '', establishment: project.value.establishmentDate || '', midterm: project.value.actualMidtermDate || '' }
  initialization.actualDate = code && !reinitializing.value ? dates[code] || '' : ''
  initialization.result = ''; initialization.evidence = ''
})
const planEditor = ref(false), nodeEditor = ref<PlanNode | null>(null), actionEditor = ref<PlanNode | null>(null)
const draft = reactive({ phase: '', name: '', plannedEndDate: '', description: '', afterNodeId: 0, eventReason: '' })
const resultDraft = reactive({ status: '已完成' as PlanNodeStatus, actualStartDate: '', actualEndDate: '', completionResult: '', completionEvidence: '', blockedReason: '', cancelledReason: '', applicationResult: '', executionChoice: '待确认' })
const showActualStartDate = computed(() => !!nodeEditor.value && ['进行中', '已阻塞', '已完成'].includes(resultDraft.status))
const requireActualStartDate = computed(() => nodeEditor.value?.status === '未开始' && resultDraft.status === '进行中')
const actionDraft = reactive({ name: '', plannedEndDate: '', actualEndDate: '', status: '未完成', result: '', nextPlan: '', reference: '' })
const editingAction = ref<PlanAction | null>(null)
const approvals = ref<ApprovalRecord[]>([])
const approvalsLoading = ref(false), approvalsError = ref('')
const nodeApprovals = computed(() => approvals.value.filter(record => record.nodeId === selectedNode.value?.id))
const unlinkedApprovals = computed(() => approvals.value.filter(record => record.nodeId === null))
const approvalEditor = ref<{ projectId: string; node: PlanNode; record?: ApprovalRecord } | null>(null)
const approvalDraft = reactive<Omit<ApprovalFields, 'platform'> & { platform: ApprovalFields['platform'] | '' }>({
  approvalDate: '', platform: '', approvalNumber: '', subject: '', submitter: '',
})
const editorBaseline = ref(''), activityDirty = ref(false), activityBusy = ref(false), followupDirty = ref(false), followupBusy = ref(false)
const editorOpen = computed(() => initializationEditor.value || planEditor.value || !!actionEditor.value || !!approvalEditor.value)
const editorState = computed(() => JSON.stringify(initializationEditor.value ? initialization : planEditor.value ? { draft, resultDraft } : actionEditor.value ? { actionDraft } : approvalEditor.value ? approvalDraft : {}))
const editorDirty = computed(() => editorOpen.value && editorState.value !== editorBaseline.value)
watch(() => editorDirty.value || activityDirty.value || followupDirty.value, value => emit('dirty', value))
watch(() => busy.value || activityBusy.value || followupBusy.value, value => emit('busy', value))
function captureBaseline() { editorBaseline.value = editorState.value }
function closeManagement(kind: 'node' | 'action' | 'initialization' | 'approval') {
  if (busy.value || (editorDirty.value && !window.confirm('有未保存的修改，确定放弃吗？'))) return
  if (kind === 'node') planEditor.value = false
  if (kind === 'action') actionEditor.value = null
  if (kind === 'initialization') initializationEditor.value = false
  if (kind === 'approval') approvalEditor.value = null
  error.value = ''
}
function managementKeyboard(event: KeyboardEvent) {
  if (!editorOpen.value) return
  if (event.key === 'Escape') { event.preventDefault(); closeManagement(initializationEditor.value ? 'initialization' : planEditor.value ? 'node' : approvalEditor.value ? 'approval' : 'action'); return }
  if (event.key !== 'Tab') return
  const dialog = document.querySelector<HTMLElement>('.overview-dialog')
  const controls = Array.from(dialog?.querySelectorAll<HTMLElement>('button:not(:disabled),input:not(:disabled),select:not(:disabled),textarea:not(:disabled)') || [])
  const first = controls[0], last = controls[controls.length-1]
  if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last?.focus() }
  else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first?.focus() }
}
let modalTrigger: HTMLElement | null = null, oldOverflow = ''
watch(editorOpen, async open => {
  if (open) { modalTrigger = document.activeElement as HTMLElement; oldOverflow = document.body.style.overflow; document.body.style.overflow = 'hidden'; await nextTick(); document.querySelector<HTMLElement>('.overview-dialog select, .overview-dialog input')?.focus() }
  else { document.body.style.overflow = oldOverflow; await nextTick(); modalTrigger?.focus() }
})
onMounted(() => document.addEventListener('keydown', managementKeyboard))
onBeforeUnmount(() => { document.removeEventListener('keydown', managementKeyboard); if (editorOpen.value) document.body.style.overflow = oldOverflow; emit('dirty', false); emit('busy', false) })
const project = computed(() => props.detail.project)
const safeNodes = computed(() => plan.value.initializationRequired ? [] : (Array.isArray(plan.value?.nodes) ? plan.value.nodes : []).filter((node): node is PlanNode => !!node && typeof node === 'object'))
const mainNodes = computed(() => safeNodes.value.filter(n => !n.followupId).sort((a, b) => a.sortOrder - b.sortOrder || a.id - b.id))
const orderedNodes = computed(() => orderTimelineNodes(safeNodes.value))
const eventIntervals = computed(() => mainNodes.value.slice(0, -1).map((after, i) => ({ after, before: mainNodes.value[i + 1]! })))
const selectedInterval = computed(() => eventIntervals.value.find(pair => pair.after.id === draft.afterNodeId))
const workflowEnded = computed(() => !!plan.value.workflow && ['已完成', '已终止', '申报失败，已终止'].includes(plan.value.workflow.status))
const canStartEditingNode = computed(() => !!nodeEditor.value && nodeEditor.value.status === '未开始' && mainNodes.value.every(n => n.sortOrder >= nodeEditor.value!.sortOrder || ['已完成', '已跳过', '已取消'].includes(n.status)))
const currentNode = computed(() => {
  const active = mainNodes.value.find(n => n.status === '进行中') || mainNodes.value.find(n => n.status === '已阻塞')
  if (active) return active
  const pendingIndex = mainNodes.value.findIndex(n => n.status === '未开始')
  if (pendingIndex < 0) return mainNodes.value[mainNodes.value.length - 1]
  return pendingIndex > 0 ? mainNodes.value[pendingIndex - 1] : mainNodes.value[pendingIndex]
})
watch(() => selectedNode.value?.id, () => { detailView.value = 'actions' })
const completedCount = computed(() => mainNodes.value.filter(n => ['已完成', '已取消', '已跳过'].includes(n.status)).length)
const statusClass = (status: string) => ({ '已完成': 'done', '进行中': 'active', '已阻塞': 'blocked', '已取消': 'cancelled', '已跳过': 'cancelled' }[status] || 'pending')
const dateLabel = (value?: string) => value ? value.slice(0, 10) : '未设置'

async function loadApprovals() {
  const projectId = project.value.id
  if (!projectId) return
  approvalsLoading.value = true
  approvalsError.value = ''
  try {
    const records = await api.approvalRecords(projectId)
    if (project.value.id === projectId) approvals.value = records
  } catch (e) {
    if (project.value.id === projectId) approvalsError.value = e instanceof ApiError ? e.message : '审批记录加载失败'
  } finally {
    if (project.value.id === projectId) approvalsLoading.value = false
  }
}
watch(() => project.value.id, () => {
  approvals.value = []
  void loadApprovals()
}, { immediate: true })

function openApproval(node: PlanNode, record?: ApprovalRecord) {
  const projectId = project.value.id
  if (!projectId) return
  approvalEditor.value = { projectId, node, record }
  approvalDraft.approvalDate = record?.approvalDate ?? props.today
  approvalDraft.platform = record?.platform ?? ''
  approvalDraft.approvalNumber = record?.approvalNumber ?? ''
  approvalDraft.subject = record?.subject ?? ''
  approvalDraft.submitter = record?.submitter ?? ''
  error.value = ''
  captureBaseline()
}

async function saveApproval() {
  const editor = approvalEditor.value
  const platform = approvalDraft.platform
  if (!editor || !platform || busy.value) return
  const value = { ...approvalDraft, platform, projectId: editor.projectId, nodeId: editor.node.id }
  busy.value = true
  error.value = ''
  try {
    const saved = editor.record
      ? await api.updateApprovalRecord(editor.record.id, { ...value, version: editor.record.version })
      : await api.createApprovalRecord(value)
    if (project.value.id === editor.projectId) {
      approvals.value = [...approvals.value.filter(record => record.id !== saved.id), saved]
        .sort((a, b) => b.approvalDate.localeCompare(a.approvalDate) || b.id - a.id)
    }
    approvalEditor.value = null
    flash('审批记录已保存')
  } catch (e) {
    error.value = e instanceof ApiError ? e.message : '审批记录保存失败'
  } finally {
    busy.value = false
  }
}

async function load() {
  if (!project.value.id) return
  try {
    const loadedPlan = await api.projectPlan(project.value.id)
    plan.value = loadedPlan && typeof loadedPlan === 'object' ? { ...loadedPlan, nodes: Array.isArray(loadedPlan.nodes) ? loadedPlan.nodes.filter(Boolean) : [] } : { id: 0, projectId: project.value.id, nodes: [] }
    if (plan.value.initializationRequired) openInitialization()
  } catch (e) { error.value = e instanceof ApiError ? e.message : '推进计划加载失败' }
}
function flash(message: string) { notice.value = message; window.setTimeout(() => { if (notice.value === message) notice.value = '' }, 2600) }
function openNode(node?: PlanNode) {
  nodeEditor.value = node || null
  Object.assign(draft, node ? { phase: node.phase, name: node.name, plannedEndDate: node.plannedEndDate, description: '', eventReason: node.eventReason || '', afterNodeId: 0 } : { phase: '', name: '', plannedEndDate: '', description: '', eventReason: '', afterNodeId: eventIntervals.value[0]?.after.id || 0 })
  Object.assign(resultDraft, {
    status: node?.status || '未开始',
    actualStartDate: node?.actualStartDate || '',
    actualEndDate: node?.actualEndDate || '',
    completionResult: node?.completionResult || '',
    completionEvidence: node?.completionEvidence || '',
    blockedReason: node?.blockedReason || '',
    cancelledReason: node?.cancelledReason || '',
    applicationResult: node?.applicationResult || '',
    executionChoice: node?.executionChoice || '待确认',
  })
  planEditor.value = true
  error.value = ''
  captureBaseline()
}
function openAction(node: PlanNode, action?: PlanAction) { actionEditor.value = node; editingAction.value = action || null; Object.assign(actionDraft, action || { name: '', plannedEndDate: '', actualEndDate: '', status: '未完成', result: '', nextPlan: '', reference: '' }); error.value = ''; captureBaseline() }
async function saveNode() {
  if (!draft.name.trim()) { error.value = '请填写节点名称'; return }
  busy.value = true; error.value = ''
  try {
    if (!plan.value.id) {
      throw new Error('请先确认项目流程起点')
    } else if (nodeEditor.value) {
      await api.updatePlanNode(nodeEditor.value.id, {
        ...nodeEditor.value,
        phase: draft.phase,
        name: draft.name,
        plannedEndDate: draft.plannedEndDate,
        ...resultDraft,
        actualStartDate: showActualStartDate.value ? resultDraft.actualStartDate : nodeEditor.value.actualStartDate,
        actualEndDate: resultDraft.status === '已完成' ? resultDraft.actualEndDate : '',
      })
    } else {
      if (plan.value.workflow && !selectedInterval.value) { error.value = '请选择事件发生的相邻节点区间'; return }
      await api.appendPlanNode({ projectId: project.value.id!, phase: draft.phase.trim(), name: draft.name.trim(), plannedEndDate: draft.plannedEndDate, afterNodeId: selectedInterval.value?.after.id, beforeNodeId: selectedInterval.value?.before.id, eventReason: draft.eventReason, version: plan.value.workflow?.version })
    }
    planEditor.value = false; await load(); flash('节点计划已保存'); emit('changed')
  } catch (e) { error.value = e instanceof ApiError ? e.message : '节点保存失败' } finally { busy.value = false }
}
async function cancelNode(node: PlanNode) {
  if (busy.value || node.status === '已完成' || node.status === '已取消' || node.status === '已跳过' || (node.standardCode && !node.followupId)) return
  const reason = window.prompt('请填写撤销作废原因')?.trim()
  if (!reason) return
  busy.value = true; error.value = ''
  try { await api.cancelPlanNode(node.id, { version: node.version || 0, reason }); await load(); flash('节点已撤销作废'); emit('changed') }
  catch (e) { error.value = e instanceof ApiError ? e.message : '节点撤销失败' }
  finally { busy.value = false }
}
async function saveAction() {
  if (!actionEditor.value || !actionDraft.name.trim() || (!editingAction.value?.standard && !actionDraft.plannedEndDate)) { error.value = '特殊计划须填写名称和计划完成日期'; return }
  if (actionDraft.status === '已跳过' && !actionDraft.result.trim()) { error.value = '请填写跳过原因'; return }
  busy.value = true; error.value = ''
  try { const value = { ...actionDraft, actualEndDate: plan.value.workflow && actionDraft.status !== '已完成' ? '' : actionDraft.actualEndDate }; if (editingAction.value) await api.updatePlanAction(editingAction.value.id, { ...value, version: editingAction.value.version }); else await api.createPlanAction(actionEditor.value.id, value); actionEditor.value = null; await load(); flash('计划动作已保存'); emit('changed') } catch (e) { error.value = e instanceof ApiError ? e.message : '动作保存失败' } finally { busy.value = false }
}
function maintainNode(node: PlanNode) {
  if (!node.followupId) { openNode(node); return }
  const followup = plan.value.workflow?.followups.find(f => f.id === node.followupId)
  if (followup) followupPanel.value?.openRecord(followup)
}
async function completeNode(node: PlanNode) {
  if (node.followupId) {
    const followup = plan.value.workflow?.followups.find(f => f.id === node.followupId)
    if (followup) followupPanel.value?.openRecord(followup, true)
    return
  }
  openNode(node); resultDraft.status = '已完成'; resultDraft.actualEndDate = node.actualEndDate || props.today; captureBaseline()
}
function openInitialization(reinitialize = false) {
  reinitializationVersion.value = reinitialize ? project.value.version || 0 : null
  Object.assign(initialization, initializationDefaults)
  initializationEditor.value = true; error.value = ''; captureBaseline()
}
async function initializePlan() {
  if (!initialization.stage) { error.value = '请选择当前进度'; return }
  const reset = reinitializing.value
  busy.value = true; error.value = ''
  try {
    plan.value = await api.initializeProjectWorkflow({ ...initialization, stage: initialization.stage, projectId: project.value.id!, version: reinitializationVersion.value ?? project.value.version ?? 0, reinitialize: reset || undefined })
    initializationEditor.value = false; selectedId.value = null
    if (!reset) activity.value = { records: [], issues: [] }
    emit('changed'); flash(reset ? '项目节点已重新初始化' : '项目节点已初始化')
  } catch (e) { error.value = e instanceof ApiError ? e.message : '初始化失败，请重试' } finally { busy.value = false }
}
async function followupChanged() { await load(); emit('changed') }
onMounted(load)
</script>

<template>
  <section class="overview-panel">
    <div class="overview-heading">
      <div><h2>项目推进</h2></div>
      <div v-if="plan.id && !plan.workflow && !plan.initializationRequired" class="overview-actions"><button class="primary" @click="openNode()">{{ safeNodes.length ? '新增节点' : '建立推进计划' }}</button></div>
      <div v-else class="overview-actions">
        <button v-if="plan.initializationRequired || !plan.id" class="primary" :disabled="busy" @click="openInitialization()">初始化项目节点</button>
        <button v-else class="secondary" :disabled="busy || workflowEnded || !eventIntervals.length" @click="openNode()">插入事件节点</button>
        <button v-if="!plan.initializationRequired && plan.workflow?.executionChoice === '需要执行'" class="secondary" :disabled="busy || followupBusy || workflowEnded || !!plan.workflow.followupStop || ['已结题，待验收', '已验收，待评价'].includes(plan.workflow.status)" @click="followupPanel?.openSettings()">修改跟进周期</button>
        <button v-if="props.isAdmin && plan.workflow && !plan.initializationRequired" class="secondary" :disabled="busy || followupBusy || followupDirty" @click="openInitialization(true)">重新初始化节点</button>
      </div>
    </div>
    <p v-if="error" class="overview-error" role="alert">{{ error }}</p><p v-if="notice" class="overview-notice" role="status">{{ notice }}</p>
    <div v-if="!safeNodes.length" class="empty-plan"><div class="empty-mark">01</div><div><strong>尚未建立推进流程</strong><p>请确认项目当前进度，系统从对应起点生成节点及标准计划。</p></div></div>
    <template v-else>
      <div v-if="plan.workflow" class="workflow-summary"><div><strong>流程进度：{{ plan.workflow.status }}</strong><p>{{ plan.workflow.executionChoice === '无需执行' ? '用户确认无需后续执行，项目直接完成，无需评价。' : workflowEnded ? '流程已结束，保留已确认的历史结果。' : `从${mainNodes[0]?.name || '当前阶段'}开始管理，节点按顺序推进。` }}</p></div><button v-if="plan.workflow.executionChoice === '待确认' && !workflowEnded" class="primary" :disabled="busy" @click="openNode(orderedNodes.find(n => n.standardCode === 'application_result'))">判断是否需要执行</button></div>
    <WorkflowFollowups ref="followupPanel" v-if="!plan.initializationRequired && plan.workflow?.executionChoice === '需要执行'" :project-id="project.id!" :workflow="plan.workflow" :today="today" @changed="followupChanged" @dirty="followupDirty = $event" @busy="followupBusy = $event" />
      <div class="journey-map"><div class="map-heading"><span>推进路线 <small>点击节点查看详情</small></span><div class="map-legend"><span class="map-node-count">主流程已结束 {{ completedCount }} / {{ mainNodes.length }}</span><span><i class="done" /> 已完成</span><span><i class="active" /> 当前</span><span><i class="pending" /> 待推进</span></div></div><div ref="mapElement" class="map-canvas" :class="{ vertical: columns === 1 }" :style="{ height: mapHeight + 'px', gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))`, gridAutoRows: rowHeight + 'px' }">
        <svg class="journey-path" :viewBox="`0 0 ${mapWidth} ${mapHeight}`" preserveAspectRatio="none" aria-hidden="true"><g v-for="(line,index) in connections" :key="index"><path :d="line.path" class="road-base" /><path :d="line.path" :class="line.done ? 'road-complete' : 'road-pending'" /><path d="M -4 -4 L 0 0 L -4 4" :transform="`translate(${line.arrowX} ${line.arrowY}) rotate(${line.rotation})`" class="road-arrow" :class="{ complete: line.done }" /></g></svg>
        <button v-for="(node,index) in orderedNodes" :key="node.id" class="map-node" :class="[statusClass(node.status), { selected: selectedNode?.id === node.id, current: currentNode?.id === node.id }]" :style="{ gridRow: position(index).row + 1, gridColumn: position(index).column + 1 }" :aria-pressed="selectedNode?.id === node.id" :aria-label="`${index+1}，${node.name}，${node.status}`" @click="selectNode(node.id)"><span class="node-marker"><svg v-if="currentNode?.id === node.id" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="M6 21V3m0 1c5-4 7 4 13 0v10c-6 4-8-4-13 0" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" /></svg><svg v-else-if="node.status === '已完成'" viewBox="0 0 24 24" fill="none" aria-hidden="true"><path d="m5 12 4 4L19 6" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" /></svg><span v-else>{{ ['已取消', '已跳过'].includes(node.status) ? '−' : String(index+1).padStart(2,'0') }}</span><span v-if="currentNode?.id === node.id" class="current-label">当前</span></span><span class="node-label"><small>{{ String(index+1).padStart(2,'0') }} · {{ node.phase || '项目推进' }}</small><strong>{{ node.name }}</strong><span class="node-date">{{ node.status === '已完成' ? '完成 ' + dateLabel(node.actualEndDate) : ['已取消', '已跳过'].includes(node.status) ? node.status : '计划 ' + dateLabel(node.plannedEndDate) }}</span><span v-if="issueCount(node.id)" class="node-issue-badge">{{ issueCount(node.id) }} 个未解决问题</span><span v-else class="node-state-label">{{ node.followupId ? '周期跟进 · ' : '' }}{{ node.status }}</span></span></button>
      </div></div>
      <article v-if="selectedNode" class="selected-detail">
        <div class="node-summary">
      <header class="selected-heading"><div><p class="selected-node-label">节点 {{ String(orderedNodes.findIndex(n => n.id === selectedNode!.id) + 1).padStart(2,'0') }}<span v-if="selectedNode.phase"> · {{ selectedNode.phase }}</span></p><div class="selected-title-row"><h3>{{ selectedNode.name }}</h3><span class="status-pill" :class="statusClass(selectedNode.status)">{{ selectedNode.status }}</span></div></div><div class="detail-controls"><button class="node-control" :disabled="busy || activityBusy || followupBusy || selectedNode.status === '已取消'" @click="maintainNode(selectedNode)">维护节点</button><button v-if="selectedNode.status === '未开始' || selectedNode.status === '进行中' || selectedNode.status === '已阻塞'" class="node-control" :disabled="busy || activityBusy || followupBusy" @click="completeNode(selectedNode)">完成节点</button><button v-if="(!selectedNode.standardCode || selectedNode.followupId) && !['已完成','已取消','已跳过'].includes(selectedNode.status)" class="node-control" :disabled="busy || activityBusy || followupBusy" @click="cancelNode(selectedNode)">撤销作废</button><button class="node-control" :disabled="busy || activityBusy || followupBusy" @click="activityPanel?.openProgress()">记录进展</button></div></header>
          <div class="detail-dates"><div><span>实际开始</span><strong>{{ dateLabel(selectedNode.actualStartDate) }}</strong></div><div><span>计划完成</span><strong>{{ dateLabel(selectedNode.plannedEndDate) }}</strong></div><div><span>实际完成</span><strong>{{ dateLabel(selectedNode.actualEndDate) }}</strong></div></div>
        <p v-if="selectedNode.eventReason" class="node-result"><b>事件原因</b>{{ selectedNode.eventReason }}</p><p v-if="selectedNode.completionResult" class="node-result"><b>节点结果</b>{{ selectedNode.completionResult }}</p><p v-if="selectedNode.completionEvidence" class="node-result"><b>完成依据</b>{{ selectedNode.completionEvidence }}</p><p v-if="selectedNode.status === '已阻塞' && selectedNode.blockedReason" class="node-result blocked-text"><b>阻塞原因</b>{{ selectedNode.blockedReason }}</p><p v-if="['已取消', '已跳过'].includes(selectedNode.status) && selectedNode.cancelledReason" class="node-result"><b>{{ selectedNode.status === '已跳过' ? '跳过原因' : '取消原因' }}</b>{{ selectedNode.cancelledReason }}</p>
        </div>
        <nav class="node-detail-tabs" aria-label="节点详情内容"><button :class="{ active: detailView === 'actions' }" :aria-pressed="detailView === 'actions'" @click="detailView = 'actions'">计划动作 <span>{{ selectedNode.actions?.length || 0 }}</span></button><button :class="{ active: detailView === 'progress' }" :aria-pressed="detailView === 'progress'" @click="detailView = 'progress'">推进记录 <span>{{ selectedRecords.length }}</span></button><button :class="{ active: detailView === 'issues' }" :aria-pressed="detailView === 'issues'" @click="detailView = 'issues'">关联问题 <span :class="{ 'unresolved-count': selectedIssues.some(i => i.status !== '已解决') }">{{ selectedIssues.length }}</span></button>
          <button :class="{ active: detailView === 'approvals' }" :aria-pressed="detailView === 'approvals'" @click="detailView = 'approvals'">审批记录 <span v-if="!approvalsLoading && !approvalsError">{{ nodeApprovals.length }}</span></button>
        </nav>
        <section v-show="detailView === 'actions'" class="planned-actions"><header><span class="section-hint">完成标准工作，可补充特殊计划</span><button class="text-button" @click="openAction(selectedNode)">＋ 补充特殊计划</button></header><p v-if="!selectedNode.actions?.length" class="muted">需要提前安排的工作，可以添加计划动作。</p><div v-for="action in selectedNode.actions" :key="action.id" class="plan-action-row"><span class="action-state" :class="{ done: action.status === '已完成', cancelled: ['已取消', '已跳过'].includes(action.status) }" /><div><strong>{{ action.name }} <small v-if="action.standard">标准计划</small><small>{{ action.status }}</small></strong><p>计划 {{ dateLabel(action.plannedEndDate) }}<template v-if="action.actualEndDate"> · 实际完成 {{ dateLabel(action.actualEndDate) }}</template></p><p v-if="action.result">结果：{{ action.result }}</p><p v-if="action.nextPlan">下一步：{{ action.nextPlan }}</p><p v-if="action.reference">依据：{{ action.reference }}</p></div><button class="text-button" @click="openAction(selectedNode, action)">更新</button></div></section>
        <div v-show="detailView === 'progress' || detailView === 'issues'"><ActivityPanel ref="activityPanel" embedded :view="detailView === 'issues' ? 'issues' : 'progress'" :detail="detail" :today="today" :node-id="selectedNode.id" @loaded="activity = $event" @changed="emit('changed')" @dirty="activityDirty = $event" @busy="activityBusy = $event" @node="selectNode" /></div>
        <section v-if="detailView === 'approvals'" class="planned-actions" aria-label="审批记录">
          <p v-if="approvalsLoading" class="muted" role="status">正在加载审批记录…</p>
          <template v-else-if="approvalsError">
            <p class="overview-error" role="alert">{{ approvalsError }}</p>
            <button class="text-button" @click="loadApprovals">重新加载</button>
          </template>
          <template v-else>
            <header class="approval-toolbar"><button class="text-button" @click="openApproval(selectedNode)">＋ 新增审批记录</button></header>
            <p v-if="!nodeApprovals.length" class="muted">该节点暂无审批记录。</p>
            <template v-for="group in [{ label: '', records: nodeApprovals }, { label: '本项目待关联的审批记录', records: unlinkedApprovals }]" :key="group.label">
              <h4 v-if="group.label && group.records.length">{{ group.label }}</h4>
              <div v-for="record in group.records" :key="record.id" class="plan-action-row approval-row">
                <div>
                  <strong>{{ record.subject }}</strong>
                  <p>{{ record.approvalDate }} · {{ record.platform }} · {{ record.approvalNumber }}</p>
                  <p>提流程部门及人员：{{ record.submitter }}</p>
                  <p v-if="record.nodeId === null">原节点：{{ record.nodeName }}</p>
                </div>
                <button class="text-button" @click="openApproval(selectedNode, record)">{{ record.nodeId === null ? '关联到当前节点' : '编辑' }}</button>
              </div>
            </template>
          </template>
        </section>
      </article>
    </template>
    <ActivityPanel v-if="!safeNodes.length" :detail="detail" :today="today" @loaded="activity = $event" @changed="emit('changed')" @dirty="activityDirty = $event" @busy="activityBusy = $event" />

  </section>
  <div v-if="initializationEditor" class="overview-modal" @mousedown.self="closeManagement('initialization')">
    <form class="overview-dialog" role="dialog" aria-modal="true" aria-labelledby="initialization-title" @submit.prevent="initializePlan">
      <header><h3 id="initialization-title">{{ reinitializing ? '重新初始化节点' : '初始化项目节点' }}</h3><button type="button" class="icon-close" :disabled="busy" aria-label="关闭初始化" @click="closeManagement('initialization')">×</button></header>
      <div class="dialog-body">
        <p v-if="reinitializing" class="section-hint">确认后将按所选阶段替换现有节点、节点计划和周期跟进。请按实际情况填写日期。</p>
        <p v-else class="section-hint">请确认最近一个已完成节点及剩余工作。已有日期仅供核对，是否执行由你确认。</p>
        <p v-if="error" class="overview-error" role="alert">{{ error }}</p>
        <label>项目当前进度<select v-model="initialization.stage" required :disabled="busy"><option value="" disabled>请选择当前进度</option><option value="accepted">已完成验收，从验收开始</option><option value="closed">已完成结题，从结题开始</option><option value="application_success">申报成功，从申报成功开始，确认是否执行</option><option value="application">申报中，从申报报备开始</option></select></label>
        <label v-if="initialization.stage" class="reset-confirmation"><input v-model="initialization.terminated" type="checkbox" :disabled="busy" /><span>项目已终止，仅记录终止结果</span></label>
        <template v-if="!initialization.terminated">
          <label v-if="initialization.stage === 'accepted'">评价进度<select v-model="initialization.evaluationCompleted" :disabled="busy"><option :value="false">尚未完成评价，继续评价</option><option :value="true">已完成评价，结束流程</option></select></label>
          <label v-if="initialization.stage === 'application_success'">是否需要后续执行<select v-model="initialization.executionChoice" :disabled="busy"><option>待确认</option><option>需要执行</option><option>无需执行</option></select></label>
          <label v-if="initialization.stage === 'application_success' && initialization.executionChoice === '需要执行'">最近一个已完成的执行节点<select v-model="initialization.lastCompletedCode" :disabled="busy"><option value="">尚未完成执行节点，从申报成功继续</option><option v-for="node in executionHistory" :key="node.code" :value="node.code">已完成{{ node.name }}，从该节点继续</option></select></label>
          <template v-if="initialization.stage === 'application'">
            <label>申报结果<select v-model="initialization.applicationFailed" :disabled="busy"><option :value="false">仍在申报，继续推进</option><option :value="true">已确认申报失败，结束流程</option></select></label>
            <label v-if="!initialization.applicationFailed">最近一个已完成的申报节点<select v-model="initialization.lastCompletedCode" :disabled="busy"><option value="">尚未完成申报节点，从申报报备开始</option><option v-for="node in applicationHistory" :key="node.code" :value="node.code">已完成{{ node.name }}，从该节点继续</option></select></label>
          </template>
        </template>
        <template v-if="initializationMilestone">
          <label>实际{{ initializationMilestone.name }}日期<input v-model="initialization.actualDate" type="date" :max="today" :disabled="busy" /></label>
          <label>{{ initializationMilestone.name }}结果<textarea v-model="initialization.result" rows="3" required :disabled="busy" /></label>
          <label>结果依据<textarea v-model="initialization.evidence" rows="2" :disabled="busy" /></label>
          <p class="section-hint">请填写已确认的历史结果，未知日期可留空。历史完成节点不补造工作计划。</p>
        </template>
        <div v-if="initializationNodes.length" class="initialization-preview"><strong>将生成的节点</strong><p>{{ initializationNodes.join(' → ') }}</p><small>保留最近一个已完成节点和后续待推进节点。验收通过后再生成评价。</small></div>
      </div>
      <footer><button type="button" class="secondary" :disabled="busy" @click="closeManagement('initialization')">{{ reinitializing ? '取消' : '暂不初始化' }}</button><button class="primary" :disabled="busy || !initialization.stage">{{ busy ? '初始化中…' : reinitializing ? '确认并重新生成' : '确认并生成节点' }}</button></footer>
    </form>
  </div>
  <div v-if="planEditor" class="overview-modal" @mousedown.self="closeManagement('node')"><form class="overview-dialog" role="dialog" aria-modal="true" @submit.prevent="saveNode"><header><h3>{{ nodeEditor ? '维护项目节点' : plan.workflow ? '插入事件节点' : '新增项目节点' }}</h3><button type="button" class="icon-close" @click="closeManagement('node')">×</button></header><div class="dialog-body"><p v-if="error" class="overview-error" role="alert">{{ error }}</p>
    <template v-if="!nodeEditor && plan.workflow"><label>插入区间<select aria-label="插入区间" v-model="draft.afterNodeId" required><option v-for="pair in eventIntervals" :key="pair.after.id" :value="pair.after.id">{{ pair.after.name }} → {{ pair.before.name }}</option></select></label><label>事件原因<textarea v-model="draft.eventReason" rows="3" required /></label></template>
    <label v-if="nodeEditor">所属阶段<input v-model="draft.phase" :readonly="!!nodeEditor.standardCode" /></label><label>节点名称<input v-model="draft.name" :readonly="!!nodeEditor?.standardCode" required placeholder="填写独立事件的名称" /></label><label>计划完成日期<input v-model="draft.plannedEndDate" type="date" /></label>
    <label v-if="nodeEditor">节点状态<select aria-label="节点状态" v-model="resultDraft.status"><template v-if="canStartEditingNode || nodeEditor.status === '进行中' || nodeEditor.status === '已阻塞'"><option v-if="nodeEditor.status === '未开始'">未开始</option><option>进行中</option><option>已完成</option><option v-if="nodeEditor.status !== '未开始'">已阻塞</option><option v-if="plan.workflow && !['application_result','acceptance','evaluation'].includes(nodeEditor.standardCode || '')">已跳过</option><option v-if="!plan.workflow">已取消</option></template><option v-else>{{ nodeEditor.status }}</option></select></label>
    <p v-if="nodeEditor?.status === '未开始' && !canStartEditingNode" class="section-hint">请先完成或跳过前序节点，再开始此节点。</p>
    <label v-if="showActualStartDate">实际开始日期<input v-model="resultDraft.actualStartDate" type="date" :max="today" :required="requireActualStartDate" /></label>
    <template v-if="nodeEditor?.standardCode === 'application_result' && resultDraft.status === '已完成'"><label>申报结果<select aria-label="申报结果" v-model="resultDraft.applicationResult" :disabled="nodeEditor.status === '已完成'" required><option value="" disabled>请选择实际申报结果</option><option value="成功">申报成功</option><option value="失败">申报失败，终止流程</option></select></label><label v-if="resultDraft.applicationResult === '成功'">是否需要后续执行<select aria-label="是否需要后续执行" v-model="resultDraft.executionChoice" :disabled="nodeEditor.status === '已完成' && nodeEditor.executionChoice !== '待确认'"><option value="待确认">暂不确定，稍后判断</option><option value="需要执行">需要执行，生成执行节点</option><option value="无需执行">无需执行，直接完成项目</option></select></label><p class="section-hint">是否执行由你根据实际情况判断。无需执行的项目直接完成，不需要评价。</p></template>
    <p v-if="nodeEditor?.standardCode === 'acceptance' && resultDraft.status === '已完成'" class="section-hint">仅在验收通过后完成此节点，系统随后生成评价。未通过时保留进行中或阻塞，补充整改计划。</p>
    <label v-if="nodeEditor && resultDraft.status === '已完成'">实际完成日期<input v-model="resultDraft.actualEndDate" type="date" :min="resultDraft.actualStartDate || undefined" :max="today" :required="nodeEditor.status !== '已完成' || !!nodeEditor.actualEndDate" /></label><label v-if="nodeEditor && resultDraft.status === '已完成'">{{ resultDraft.applicationResult === '失败' ? '失败原因及结果' : '完成结果' }}<textarea v-model="resultDraft.completionResult" required rows="3" /></label><label v-if="nodeEditor && resultDraft.status === '已完成'">完成依据<textarea v-model="resultDraft.completionEvidence" rows="2" /></label><label v-if="nodeEditor && resultDraft.status === '已阻塞'">阻塞原因<textarea v-model="resultDraft.blockedReason" required rows="3" /></label><label v-if="nodeEditor && ['已取消','已跳过'].includes(resultDraft.status)">{{ resultDraft.status === '已跳过' ? '跳过原因' : '取消原因' }}<textarea v-model="resultDraft.cancelledReason" required rows="3" /></label>
    <p v-if="nodeEditor && plan.workflow" class="section-hint">完成前须将本节点的计划逐项完成或明确跳过。周期跟进不阻塞主流程。</p>
  </div><footer><button type="button" class="secondary" @click="closeManagement('node')">取消</button><button class="primary" :disabled="busy">{{ busy ? '保存中…' : '保存节点' }}</button></footer></form></div>
  <div v-if="actionEditor" class="overview-modal" @mousedown.self="closeManagement('action')"><form class="overview-dialog" role="dialog" aria-modal="true" @submit.prevent="saveAction"><header><div><h3>{{ editingAction ? '更新计划动作' : '新增计划动作' }}</h3><p class="dialog-context">{{ actionEditor.name }}</p></div><button type="button" class="icon-close" @click="closeManagement('action')">×</button></header><div class="dialog-body"><p v-if="error" class="overview-error" role="alert">{{ error }}</p><label>动作名称<input v-model="actionDraft.name" :readonly="!!editingAction?.standard" required placeholder="例如：跟踪审查结果" /></label><label>计划完成日期<input v-model="actionDraft.plannedEndDate" type="date" :required="!editingAction?.standard" /></label><label>实际完成日期<input v-model="actionDraft.actualEndDate" type="date" /></label><label>计划状态<select aria-label="计划状态" v-model="actionDraft.status"><option>未完成</option><option>进行中</option><option>已完成</option><option v-if="plan.workflow">已跳过</option><option v-else>已取消</option></select></label><label>{{ actionDraft.status === '已跳过' ? '跳过原因' : '计划结果' }}<textarea v-model="actionDraft.result" :required="actionDraft.status === '已跳过'" rows="3" placeholder="记录动作带来的结果" /></label><label>下一步计划<textarea v-model="actionDraft.nextPlan" rows="2" /></label><label>依据或引用<input v-model="actionDraft.reference" placeholder="通知、编号或文件名称" /></label></div><footer><button type="button" class="secondary" @click="closeManagement('action')">取消</button><button class="primary" :disabled="busy">保存计划动作</button></footer></form></div>

  <div v-if="approvalEditor" class="overview-modal" @mousedown.self="closeManagement('approval')">
    <form class="overview-dialog" role="dialog" aria-modal="true" aria-labelledby="approval-title" @submit.prevent="saveApproval">
      <header>
        <div>
          <h3 id="approval-title">{{ !approvalEditor.record ? '新增审批记录' : approvalEditor.record.nodeId === null ? '关联审批记录' : '编辑审批记录' }}</h3>
          <p class="dialog-context">{{ approvalEditor.node.name }}</p>
        </div>
        <button type="button" class="icon-close" aria-label="关闭" @click="closeManagement('approval')">×</button>
      </header>
      <div class="dialog-body">
        <p v-if="error" class="overview-error" role="alert">{{ error }}</p>
        <label>审批时间<input v-model="approvalDraft.approvalDate" type="date" required /></label>
        <label>审批平台<select v-model="approvalDraft.platform" required>
          <option value="" disabled>请选择审批平台</option>
          <option v-for="platform in approvalPlatforms" :key="platform">{{ platform }}</option>
        </select></label>
        <label>审批单号<input v-model.trim="approvalDraft.approvalNumber" required /></label>
        <label>审批事项<input v-model.trim="approvalDraft.subject" required /></label>
        <label>提流程部门及人员<input v-model.trim="approvalDraft.submitter" required /></label>
      </div>
      <footer>
        <button type="button" class="secondary" @click="closeManagement('approval')">取消</button>
        <button class="primary" :disabled="busy">保存</button>
      </footer>
    </form>
  </div>
</template>

<style scoped>
.initialization-preview{padding:14px;background:#f2f5f8;border-radius:8px;color:#53667c;font-size:14px;line-height:1.8}.initialization-preview p{margin:8px 0;overflow-wrap:anywhere}.initialization-preview small{color:#7b8897}.dialog-body .reset-confirmation{display:flex;align-items:flex-start;gap:10px;line-height:1.8}.dialog-body .reset-confirmation input{width:auto;flex:none;margin-top:6px}

.overview-panel{padding:28px 30px 24px;border:1px solid #dfe3e8;background:#fff}.overview-heading{display:flex;justify-content:space-between;gap:20px;align-items:flex-start}.overview-kicker{margin:0 0 7px;color:#658391;font-size:12px;letter-spacing:.14em;font-weight:750}.overview-heading h2{margin:0;color:#192839;font-size:25px}.overview-subtitle{margin:8px 0 0;color:#708186}.overview-actions{display:flex;gap:10px}.overview-summary{display:grid;grid-template-columns:repeat(4,1fr);gap:1px;margin:28px 0 34px;background:#dfe3e8;border:1px solid #dfe3e8}.overview-summary>div{padding:16px 18px;background:#f8f9fa}.overview-summary span{display:block;color:#728084;font-size:13px;margin-bottom:8px}.overview-summary strong{color:#1c2b3d;font-size:16px}.overview-summary strong.active{color:#304c6b}.overview-summary strong.blocked{color:#b15a45}.overview-summary strong.done{color:#3a5b81}.timeline-wrap{position:relative;padding:2px 0 4px}.timeline-line{position:absolute;left:18px;top:12px;bottom:20px;width:2px;background:#d6dce3}.timeline-item{position:relative;display:grid;grid-template-columns:38px minmax(0,1fr);gap:20px;padding-bottom:20px}.timeline-dot{position:relative;z-index:1;width:38px;height:38px;border-radius:50%;display:grid;place-items:center;background:#eef0f3;border:4px solid #fff;box-shadow:0 0 0 1px #cad2db;color:#717a84;font-size:12px;font-weight:750}.timeline-item.active .timeline-dot{background:#335071;color:#fff;box-shadow:0 0 0 4px #dce5ef}.timeline-item.done .timeline-dot{background:#e3eaf1;color:#365477;box-shadow:0 0 0 1px #b9c7d7}.timeline-item.blocked .timeline-dot{background:#f9e9e3;color:#b15a45;box-shadow:0 0 0 1px #e8c3b6}.node-card{border:1px solid #dfe3e8;background:#fff;padding:20px 22px}.timeline-item.active .node-card{border-color:#a6b8cd;box-shadow:0 5px 18px rgba(43,103,101,.08)}.node-card header{display:flex;justify-content:space-between;gap:16px;align-items:flex-start}.node-phase{margin:0 0 6px;color:#6d7986;font-size:13px}.node-card h3{margin:0;color:#1d2d40;font-size:18px}.status-pill{padding:5px 10px;border-radius:999px;background:#eef0f2;color:#656e78;font-size:13px;white-space:nowrap}.status-pill.active{background:#e1e8f0;color:#2e4967}.status-pill.done{background:#e4eaf1;color:#365477}.status-pill.blocked{background:#fae8e2;color:#ab5948}.status-pill.cancelled{background:#f0f0ef;color:#888}.node-meta{display:flex;flex-wrap:wrap;gap:16px;margin-top:14px;color:#718084;font-size:13px}.node-result{margin:14px 0 0;padding:11px 12px;background:#f6f7f9;color:#525d6a;font-size:14px;line-height:1.7}.node-result b{margin-right:10px;color:#354f6d}.blocked-text{background:#fff6f1;color:#9a5948}.action-list{margin-top:16px;border-top:1px solid #e7eaee}.action-row{display:flex;align-items:flex-start;gap:10px;padding:12px 0 0}.action-state{width:7px;height:7px;margin-top:6px;border-radius:50%;background:#d5a45e}.action-state.done{background:#4c709a}.action-row strong{display:block;color:#374556;font-size:14px}.action-row small{display:block;margin-top:4px;color:#7b828b;font-size:13px}.node-card footer{display:flex;gap:16px;margin-top:17px;padding-top:13px;border-top:1px solid #edeff1}.text-button{border:0;background:none;padding:0;color:#4f6278;font-size:14px;cursor:pointer}.complete-button{margin-left:auto;border:1px solid #b6c4d3;background:#f0f4f8;color:#345274;padding:6px 11px;cursor:pointer}.template-footer{display:flex;justify-content:space-between;border-top:1px solid #e8ebee;margin-top:4px;padding-top:15px;color:#7a828b;font-size:13px}.empty-plan{display:grid;grid-template-columns:auto 1fr;gap:14px;align-items:center;padding:24px;margin-top:30px;background:#f7f8fa;border:1px dashed #cbd3dc}.empty-mark{width:42px;height:42px;display:grid;place-items:center;background:#dce5ef;color:#345275;font-weight:750}.empty-plan strong{color:#27374a}.empty-plan p{margin:6px 0 0;color:#748386;font-size:14px}.template-picks{grid-column:2;display:flex;flex-wrap:wrap;gap:8px;margin-top:4px}.template-chip{display:flex;gap:10px;align-items:center;border:1px solid #c6d0db;background:#fff;color:#3e5570;padding:8px 11px;cursor:pointer}.template-chip small{color:#848c95}.muted{color:#8b9299;font-size:13px}.overview-error,.overview-notice{padding:10px 12px;margin:18px 0 0;font-size:14px}.overview-error{background:#fff4f0;color:#a35043}.overview-notice{background:#eef2f7;color:#345274}.overview-modal{position:fixed;inset:0;z-index:30;display:grid;place-items:center;padding:20px;background:rgba(25,48,51,.25)}.overview-dialog{width:min(560px,100%);max-height:min(760px,calc(100vh - 40px));overflow:auto;background:#fff;box-shadow:0 18px 55px rgba(24,54,58,.22)}.overview-dialog>header{display:flex;justify-content:space-between;padding:24px 26px 18px;border-bottom:1px solid #e6e9ed}.overview-dialog h3{margin:0;color:#203043;font-size:20px}.dialog-context{margin:7px 0 0;color:#78808a;font-size:13px}.icon-close{border:0;background:none;color:#818992;font-size:23px;cursor:pointer}.icon-close.small{font-size:18px}.dialog-body{display:grid;gap:16px;padding:22px 26px}.dialog-body label{display:grid;gap:7px;color:#525e6b;font-size:14px}.dialog-body input,.dialog-body select,.dialog-body textarea{width:100%;box-sizing:border-box;border:1px solid #cfd6dd;background:#fbfcfd;padding:10px 11px;color:#283749;font:inherit}.dialog-body textarea{resize:vertical}.overview-dialog>footer{display:flex;justify-content:flex-end;gap:10px;padding:16px 26px;border-top:1px solid #e6e9ed}.template-node-editor{border-top:1px solid #e6e9ed;padding-top:15px}.template-node-head{display:flex;justify-content:space-between;align-items:center;margin-bottom:10px;color:#505d6b;font-size:14px}.template-node-row{display:grid;grid-template-columns:28px 1fr 1.8fr 25px;gap:7px;align-items:center;margin-top:8px}.template-node-row b{color:#939aa2;font-size:13px}.template-node-row input{padding:8px 9px}.template-node-row button{padding:0}.primary,.secondary{border:1px solid #6a7a8c;padding:9px 14px;background:#355170;color:#fff;cursor:pointer}.secondary{background:#fff;color:#4d5e72;border-color:#c4ccd5}.primary:disabled{opacity:.55;cursor:wait}
@media(max-width:700px){.overview-panel{padding:22px 16px}.overview-heading{display:block}.overview-actions{margin-top:17px}.overview-summary{grid-template-columns:repeat(2,1fr);margin-bottom:26px}.timeline-item{grid-template-columns:30px minmax(0,1fr);gap:12px}.timeline-line{left:14px}.timeline-dot{width:30px;height:30px;font-size:12px}.node-card{padding:17px 15px}.node-card header{display:block}.status-pill{display:inline-block;margin-top:12px}.template-footer{display:block;line-height:1.8}.empty-plan{grid-template-columns:auto 1fr}.template-picks{grid-column:1 / -1}.overview-dialog>header,.dialog-body,.overview-dialog>footer{padding-left:18px;padding-right:18px}.template-node-row{grid-template-columns:22px 1fr 25px}.template-node-row input:first-of-type{grid-column:2}.template-node-row input:nth-of-type(2){grid-column:2}.template-node-row button{grid-column:3;grid-row:1 / span 2}}
.overview-panel{border-radius:18px;border-color:#e0e4e9;padding:30px;background:#fff}.overview-kicker{color:#87919c;font-size:12px}.overview-heading h2{font-size:24px;color:#273749}.overview-subtitle{font-size:14px;color:#8b929b}.primary,.secondary{border-radius:8px;background:#355477;border-color:#355477;font-size:13px;padding:10px 15px}.secondary{background:#fff;color:#687685;border-color:#dbe0e6}.text-button{color:#516a87}.journey-summary{display:flex;align-items:center;gap:18px;background:linear-gradient(115deg,#eef2f7,#f6f8fa);border:1px solid #dfe6ed;border-radius:12px;padding:22px 26px;margin:26px 0 22px}.journey-flag{display:grid;place-items:center;width:50px;height:50px;flex:none;border-radius:13px;background:#d9e3ee;color:#566a81}.journey-flag svg{width:26px;height:26px}.current-info{display:flex;flex-direction:column;gap:7px}.current-info>span{font-size:12px;color:#7d8691;letter-spacing:.05em}.current-info strong{font-size:19px;color:#38495c}.current-info small{font-size:12px;color:#7f8994}.journey-count{margin-left:auto;padding-left:28px;border-left:1px solid #d8dfe8;display:flex;flex-direction:column;gap:6px;white-space:nowrap}.journey-count strong{font-size:26px;color:#4a5f76;font-weight:600}.journey-count strong small{font-size:15px;color:#9da7b3}.journey-count>span{font-size:12px;color:#909dab}.journey-map{padding:22px 20px 6px;border:1px solid #dfe5eb;border-radius:14px;background-color:#f5f8fb;background-image:radial-gradient(#d5dde75e 1px,transparent 1px);background-size:16px 16px}.map-heading{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:30px;padding:0 6px}.map-heading>span{font-size:14px;font-weight:650;color:#546375}.map-heading small{font-size:12px;color:#98a2ad;font-weight:400;margin-left:12px}.map-legend{display:flex;gap:14px;align-items:center;font-size:12px;color:#919ca8}.map-legend>span{display:flex;gap:5px;align-items:center;white-space:nowrap}.map-legend i{width:6px;height:6px;border-radius:50%;background:#ccd4de}.map-legend i.done{background:#6d839d}.map-legend i.active{background:#c6a368}.map-canvas{position:relative;display:grid;width:100%;isolation:isolate}.journey-path{position:absolute;inset:0;width:100%;height:100%;overflow:visible;z-index:-1}.road-base{fill:none;stroke:#dee5ec;stroke-width:9;stroke-linecap:round;stroke-linejoin:round}.road-complete{fill:none;stroke:#9aaec4;stroke-width:4;stroke-linecap:round}.road-pending{fill:none;stroke:#bfcbd9;stroke-width:3;stroke-dasharray:3 9;stroke-linecap:round}.road-arrow{fill:none;stroke:#9eacbd;stroke-width:2;stroke-linecap:round;stroke-linejoin:round}.road-arrow.complete{stroke:#798ea7}.map-node{position:relative;display:flex;flex-direction:column;align-items:center;border:0;padding:10px 16px 0;background:none;text-align:center;font:inherit;cursor:pointer;min-width:0;outline-offset:4px;border-radius:10px}.node-marker{box-sizing:border-box;position:relative;width:50px;height:50px;display:grid;place-items:center;border:3px solid #fff;box-shadow:0 0 0 1px #cdd7e3,0 3px 7px #2c3e530b;background:#e8edf2;color:#95a2b0;border-radius:50%;font-weight:650;font-size:15px;flex:none;transition:transform .2s,box-shadow .2s}.node-marker svg{width:24px;height:24px}.map-node.done .node-marker{background:#748ba5;box-shadow:0 0 0 1px #8a9fb6,0 3px 9px #475e7915;color:#fff}.map-node.active .node-marker,.map-node.blocked .node-marker{background:#fff5da;border-color:#fffdf4;box-shadow:0 0 0 1px #d6bd86,0 0 0 7px #ead9a730,0 5px 14px #b89e5230;color:#ac8946}.map-node.blocked .node-marker{background:#fff0e3;color:#b47443;box-shadow:0 0 0 1px #d6a67f,0 0 0 7px #edd7be40}.map-node.cancelled .node-marker{background:#e7eaed;color:#9ca3ab}.current-label{position:absolute;top:-18px;left:50%;transform:translateX(-50%);font-size:12px;line-height:1;background:#c7aa69;color:#fff;padding:4px 8px;border-radius:4px;font-weight:500;white-space:nowrap;box-shadow:0 2px 5px #a88c5120}.node-label{width:100%;box-sizing:border-box;border:1px solid transparent;padding:11px 8px 9px;margin-top:9px;border-radius:9px;display:flex;flex-direction:column;gap:7px;transition:background .2s,border-color .2s}.node-label>small{font-size:12px;color:#96a1ad;letter-spacing:.02em}.node-label>strong{font-size:15px;font-weight:600;color:#526274;overflow-wrap:anywhere;display:-webkit-box;-webkit-line-clamp:2;-webkit-box-orient:vertical;overflow:hidden;line-height:1.5}.node-date{font-size:12px;color:#909dab}.node-state-label{font-size:12px;color:#95a2b0}.node-issue-badge{color:#b48e4b;background:#fbf0d9;padding:3px 7px;border-radius:4px;font-size:12px;align-self:center}.map-node.selected .node-label{border-color:#c0cddc;background:#ffffffd9;box-shadow:0 3px 10px #596b8010}.map-node.selected .node-label>strong{color:#394e65}.map-node:hover .node-marker{transform:translateY(-2px)}.map-node:hover .node-label{background:#fff9}.selected-detail{margin-top:24px;border:1px solid #dfe4e9;border-radius:13px;padding:26px;background:#fff;box-shadow:0 6px 24px #25374c10;position:relative}.selected-detail:before{content:'';position:absolute;top:0;left:26px;width:42px;height:3px;background:#788ea7;border-radius:0 0 3px 3px}.selected-heading{display:flex;align-items:center;justify-content:space-between;gap:18px}.selected-heading h3{font-size:21px;color:#344456;margin:0;display:flex;gap:12px;align-items:center}.detail-controls{display:flex;gap:8px}.status-pill{font-size:12px;border-radius:5px;padding:5px 8px}.status-pill.active{background:#f9f0d8;color:#a18a51}.status-pill.done{background:#e5ecf3;color:#667688}.status-pill.blocked{background:#fff0e0;color:#ae7c4d}.detail-dates{display:grid;grid-template-columns:repeat(4,minmax(0,1fr));gap:16px;margin:22px 0 0;padding:19px 0;border-top:1px solid #e9edf1;border-bottom:1px solid #e9edf1}.detail-dates>div{display:flex;flex-direction:column;gap:7px}.detail-dates span{color:#969faa;font-size:12px}.detail-dates strong{font-size:13px;font-weight:500;color:#5f6d7e;font-variant-numeric:tabular-nums}.node-result{border-radius:7px;background:#f2f5f8;white-space:pre-wrap;overflow-wrap:anywhere;color:#627081}.node-result b{color:#5b6d81}.blocked-text{background:#fff6eb;color:#a58052}.latest-progress{display:grid;grid-template-columns:1.5fr 1fr;gap:24px;background:#f5f7fa;padding:18px 20px;border-radius:9px;margin-top:20px}.latest-progress span{font-size:12px;color:#8795a4}.latest-progress p{font-size:14px;line-height:1.8;margin:7px 0 0;color:#57697e;white-space:pre-wrap;overflow-wrap:anywhere}.latest-progress b{font-size:12px;margin-right:8px;color:#7f8ea0}.planned-actions{margin-top:24px}.planned-actions>header{display:flex;justify-content:space-between;gap:12px;align-items:center}.planned-actions h4{font-size:15px;color:#475a6f;margin:0}.planned-actions h4 span{font-size:12px;color:#96a2b0;font-weight:400;margin-left:8px}.planned-actions>.muted{margin:14px 0 0;font-size:13px;color:#98a2ad}.plan-action-row{display:flex;align-items:flex-start;gap:12px;border-bottom:1px solid #e9edf1;padding:16px 0}.plan-action-row>div{flex:1;min-width:0}.plan-action-row strong{font-size:14px;color:#56677a;font-weight:500}.plan-action-row small{margin-left:8px;font-size:12px;color:#92a0b0;font-weight:400}.plan-action-row p{font-size:12px;color:#8291a2;line-height:1.8;margin:7px 0 0;white-space:pre-wrap;overflow-wrap:anywhere}.action-state{flex:none;margin-top:5px;background:#d3bb84}.action-state.done{background:#7b93af}.action-state.cancelled{background:#b9c0c7}.template-footer{padding-top:18px;margin-top:24px;color:#98a1ac}.overview-dialog{border-radius:13px}.overview-modal{z-index:50;backdrop-filter:blur(3px)}.overview-dialog>header{background:#f6f8fa}.overview-dialog h3{color:#394b60}.dialog-body input,.dialog-body select,.dialog-body textarea{border-radius:7px;border-color:#d6dde6;background:#fafbfd;color:#475c73}.empty-plan{border-radius:10px}.empty-mark{border-radius:10px}
@media(max-width:900px){.selected-heading{align-items:flex-start;flex-wrap:wrap}.journey-summary{padding:20px;gap:12px}.journey-count{padding-left:18px}.map-heading{align-items:flex-start;flex-wrap:wrap}.latest-progress{grid-template-columns:1fr;gap:12px}}
@media(max-width:640px){.overview-panel{padding:22px 16px}.overview-heading h2{font-size:21px}.journey-summary{flex-wrap:wrap;padding:18px 14px}.current-info{flex:1}.current-info strong{font-size:16px}.journey-count{border:0;padding:0;margin-left:68px;flex-direction:row;align-items:baseline;gap:8px}.journey-count strong{font-size:19px}.journey-count strong small{font-size:13px}.journey-map{padding:20px 12px 4px}.map-heading small{display:block;margin:6px 0 0}.map-legend{gap:9px}.selected-detail{padding:22px 16px}.selected-heading h3{font-size:18px;flex-wrap:wrap}.detail-dates{grid-template-columns:1fr 1fr}.detail-controls{width:100%;justify-content:flex-end}.overview-actions{flex-wrap:wrap}.template-footer{font-size:12px}}
.map-canvas.vertical .map-node{flex-direction:row;align-items:flex-start;gap:20px;text-align:left;padding:10px 10px}.map-canvas.vertical .node-label{margin-top:0;padding:8px 12px;width:calc(100% - 76px);max-width:360px}.map-canvas.vertical .node-issue-badge{align-self:flex-start}.map-canvas.vertical .node-marker{box-sizing:border-box}
.overview-panel{padding:24px;border-radius:8px;color:#263344;border-color:#e1e6ed}.overview-heading h2{color:#263344}.overview-actions{gap:8px}.primary{background:#446b99!important;border-color:#446b99!important;color:#fff!important}.secondary{color:#446b99;border-color:#d8dfe8}.primary,.secondary{border-radius:5px;font-size:14px;padding:8px 13px;min-height:36px}.secondary:disabled{opacity:.5;cursor:default}.journey-summary{margin:20px 0 18px;padding:16px 20px;background:#f5f8fc;border-color:#e1e6ed;gap:14px}.current-info>span,.current-info small{font-size:13px;color:#778392}.current-info strong{font-size:20px;color:#263344}.journey-flag{background:#e7eef7;color:#446b99;width:46px;height:46px}.journey-count strong{color:#446b99}.journey-count>span{font-size:13px;color:#778392}.journey-map{padding:18px 16px 4px;background-color:#f8fafc;background-image:radial-gradient(#d8dfe866 1px,transparent 1px);border-color:#e1e6ed}.map-heading{margin-bottom:22px}.map-heading>span{font-size:15px;color:#263344}.map-heading small,.map-legend{font-size:13px;color:#778392}.node-label{padding:8px 6px;margin-top:7px;gap:4px}.node-label>small{font-size:12px;color:#778392}.node-label>strong{font-size:16px;color:#45556d;line-height:1.4}.node-date,.node-state-label{font-size:13px;color:#778392}.node-issue-badge{font-size:12px;padding:2px 6px}.map-node.selected .node-label{border-color:#c7d6e8;background:#fff}.map-node.selected .node-label>strong{color:#365d8a}.map-node.done .node-marker{background:#6586af;color:#fff;box-shadow:0 0 0 1px #8ea8c9,0 3px 9px #446b9915}.road-complete{stroke:#9cb3d0}.road-pending{stroke:#ced8e5}.road-base{stroke:#e5ebf3}.road-arrow.complete{stroke:#7f9cc2}.map-legend i.done{background:#6586af}.current-label{font-size:12px;top:-21px;padding:4px 7px}.selected-detail{margin-top:18px;padding:20px;border-radius:8px;border-color:#e1e6ed;box-shadow:0 3px 14px #26334408}.selected-detail:before{background:#446b99;left:20px}.selected-heading h3{font-size:21px;color:#263344}.overview-kicker{font-size:12px;color:#778392;letter-spacing:.06em}.status-pill{font-size:13px}.detail-dates{padding:15px 0;margin-top:16px}.detail-dates span{font-size:13px;color:#778392}.detail-dates strong{font-size:14px;color:#45556d}.latest-progress{padding:15px 18px;margin-top:16px;gap:20px;background:#f8fafc}.latest-progress span{font-size:13px;color:#778392}.latest-progress p{font-size:15px;color:#45556d;line-height:1.7}.latest-progress b{font-size:13px}.planned-actions{margin-top:20px}.planned-actions h4{font-size:16px;color:#263344}.plan-action-row{padding:13px 0}.plan-action-row strong{font-size:15px}.plan-action-row p{font-size:14px;line-height:1.7;margin-top:5px}.plan-action-row small{font-size:13px}.planned-actions>.muted{font-size:14px}.template-footer{margin-top:18px;padding-top:14px;align-items:center;gap:12px;font-size:13px;color:#778392;flex-wrap:wrap}.template-footer label{display:flex;align-items:center;gap:10px;font-size:13px;color:#627085}.template-footer select{min-width:180px;border:1px solid #d8dfe8;border-radius:5px;background:#fff;padding:7px 10px;color:#45556d;font:inherit}.overview-dialog>header,.dialog-body{padding:20px 24px}.overview-dialog>footer{padding:15px 24px}.dialog-body label{font-size:14px;color:#627085}.dialog-body{gap:14px}.dialog-body input,.dialog-body textarea,.dialog-body select{font-size:15px;color:#263344}.text-button{font-size:14px;color:#446b99}.map-canvas.vertical .node-label{padding:6px 10px;gap:4px}.node-result{font-size:15px;line-height:1.7}.template-chip,.template-chip small,.muted{font-size:13px}
@media(max-width:640px){.overview-panel{padding:20px 16px}.journey-summary{padding:14px 12px}.journey-map{padding:17px 10px 4px}.selected-detail{padding:18px 14px}.map-legend{font-size:12px}.current-info strong{font-size:18px}.current-info>span,.current-info small{font-size:12px}.template-footer{font-size:13px}.map-node{padding-left:10px;padding-right:10px}.node-label>strong{font-size:16px}.template-footer select{min-width:150px}}
.template-description{margin:0;color:#778392;font-size:14px;line-height:1.7;white-space:pre-wrap}.template-preview-heading{display:flex;justify-content:space-between;font-size:15px;font-weight:600;color:#263344}.template-preview-heading span{font-size:13px;color:#778392;font-weight:400}.template-preview{list-style:none;padding:0;margin:0;display:grid;gap:8px}.template-preview li{display:flex;gap:14px;align-items:flex-start;padding:12px 15px;border:1px solid #e1e6ed;border-radius:6px;background:#f8fafc}.template-preview li>span{display:grid;place-items:center;width:28px;height:28px;flex:none;background:#e7eef7;border-radius:50%;color:#446b99;font-size:13px}.template-preview strong{font-size:15px;color:#263344;font-weight:500}.template-preview small{display:block;font-size:13px;color:#778392;margin-top:4px}.template-preview p{font-size:14px;color:#627085;line-height:1.7;margin:6px 0 0;white-space:pre-wrap}.template-apply-note{background:#eef3fa;border-radius:6px;padding:12px 15px;font-size:14px;line-height:1.8;color:#627085;margin:0}
.overview-panel .text-button{font-size:14px;min-height:28px}
.overview-heading{align-items:center;margin-bottom:18px}.overview-heading h2{font-size:20px}.journey-map{margin-top:0}.map-heading{margin-bottom:22px}.map-heading>span{font-weight:600}.map-legend{flex-wrap:wrap;justify-content:flex-end}.map-node-count{padding-right:14px;margin-right:2px;border-right:1px solid #d8dfe8;color:#627085}.selected-detail{padding:0;overflow:hidden;margin-top:22px;border-color:#c8d7ea;box-shadow:none}.selected-detail:before{display:none}.node-summary{padding:22px 24px 18px;background:#f1f5fb;border-bottom:1px solid #dce5f1;border-left:4px solid #446b99}.selected-heading{align-items:center}.selected-node-label{font-size:13px;color:#627085;font-weight:500;margin:0 0 9px}.selected-node-label span{font-weight:400}.selected-title-row{display:flex;align-items:center;gap:14px;flex-wrap:wrap}.selected-title-row h3{font-size:26px;font-weight:700;line-height:1.35;color:#233954;margin:0;overflow-wrap:anywhere}.selected-title-row .status-pill{font-size:13px;margin:0;flex:none}.detail-controls{gap:10px;align-items:center}.detail-controls .text-button{margin-right:4px}.detail-dates{grid-template-columns:repeat(3,minmax(0,1fr));max-width:740px;padding:0;border:0;margin-top:20px;gap:18px}.detail-dates span{font-size:13px;color:#778392}.detail-dates strong{font-size:15px;font-weight:500;color:#45556d}.node-summary .node-result{background:#fff;margin-top:16px;border:1px solid #dce5f1;font-size:14px}.node-summary .blocked-text{background:#fff7ed;border-color:#eee2d0}.node-detail-tabs{display:flex;gap:26px;padding:0 24px;border-bottom:1px solid #e1e6ed;background:#fff}.node-detail-tabs button{background:none!important;border:0!important;border-bottom:2px solid transparent!important;border-radius:0!important;padding:16px 0!important;color:#778392;font-size:15px;font-weight:500;cursor:pointer}.node-detail-tabs button.active{border-bottom-color:#446b99!important;color:#365d8a;font-weight:650}.node-detail-tabs span{display:inline-block;background:#f0f3f7;color:#8190a4;border-radius:5px;font-size:12px;padding:2px 6px;margin-left:6px;line-height:1.3;min-width:18px;box-sizing:border-box}.node-detail-tabs .unresolved-count{background:#fff0d9;color:#a17b36}.planned-actions{padding:20px 24px 24px;margin:0}.planned-actions>header{margin-bottom:4px}.section-hint{font-size:13px;color:#778392}.planned-actions>.muted{padding:18px 0;margin:0}.plan-action-row:last-child{border-bottom:0}.template-footer{margin-top:16px}
@media(max-width:900px){.selected-heading{align-items:flex-start}.detail-controls{flex-wrap:wrap}.node-summary{padding:20px}.selected-title-row h3{font-size:24px}}
@media(max-width:640px){.overview-heading{align-items:flex-start}.overview-actions{margin-top:12px}.map-heading{gap:14px}.map-legend{justify-content:flex-start}.map-node-count{padding-right:10px}.node-summary{padding:18px 16px;border-left-width:3px}.selected-title-row h3{font-size:23px}.detail-controls{width:100%;justify-content:flex-start;margin-top:2px;gap:8px}.detail-dates{gap:16px;grid-template-columns:1fr 1fr;margin-top:18px}.node-detail-tabs{padding:0 16px;gap:18px}.node-detail-tabs button{font-size:14px;padding:14px 0!important}.node-detail-tabs span{margin-left:4px}.planned-actions{padding:18px 16px}.selected-detail{padding:0}}
.workflow-summary{display:flex;align-items:center;justify-content:space-between;gap:14px;padding:16px 18px;margin-bottom:18px;border:1px solid #e1e6ed;border-radius:6px;background:#f8fafc}.workflow-summary strong{font-size:17px;color:#263344}.workflow-summary p{margin:8px 0 0;font-size:13px;color:#778392;line-height:1.7}.dialog-body input[readonly]{background:#f0f3f7;color:#778392}@media(max-width:640px){.workflow-summary{align-items:flex-start;flex-direction:column}}
.overview-panel .detail-controls .node-control{box-sizing:border-box;display:inline-flex;align-items:center;justify-content:center;min-height:36px;padding:8px 13px;border:1px solid #bdcde0;border-radius:6px;background:#fff;color:#446b99;font:inherit;font-size:14px;font-weight:500;line-height:1.3;white-space:nowrap;box-shadow:none;cursor:pointer}.overview-panel .detail-controls .node-control:hover:not(:disabled){background:#e8eff8;border-color:#8ba7c7}.overview-panel .detail-controls .node-control:focus-visible{outline:2px solid #446b99;outline-offset:2px}.overview-panel .detail-controls .node-control:disabled{opacity:.5;cursor:default}
@media(max-width:640px){.map-heading{flex-direction:column;align-items:flex-start}.map-legend{max-width:100%}.planned-actions>header{flex-wrap:wrap;row-gap:10px}}
.node-detail-tabs { overflow-x: auto; }
.node-detail-tabs button { flex-shrink: 0; white-space: nowrap; }
@media (max-width: 640px) {
  .node-detail-tabs { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 0; padding: 0 8px; }
  .node-detail-tabs button { display: flex; flex-direction: column; align-items: center; gap: 4px; font-size: 13px; }
  .node-detail-tabs span { margin-left: 0; }
}
.approval-toolbar { display: flex; justify-content: flex-end; }
.approval-row { display: flex; justify-content: space-between; align-items: start; gap: 12px; }
.approval-row > div { min-width: 0; overflow-wrap: anywhere; }
.approval-row > button { flex-shrink: 0; }
</style>
