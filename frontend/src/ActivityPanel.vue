<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { api } from './api'
import { normalizeDetailDate } from './detail'
import ProgressHistory from './ProgressHistory.vue'
import type { PlanNode, ProgressRecord, ProjectActivity, ProjectDetail, ProjectIssue } from './types'

const props = defineProps<{ detail: ProjectDetail; today: string; nodeId?: number | null; issuesOnly?: boolean; embedded?: boolean; view?: 'progress' | 'issues' }>()
const emit = defineEmits<{ changed: []; loaded: [activity: ProjectActivity]; dirty: [value: boolean]; busy: [value: boolean]; node: [id: number] }>()
const activity = ref<ProjectActivity>({ records: [], issues: [] }), nodes = ref<PlanNode[]>([])
const loading = ref(true), error = ref(''), notice = ref(''), busy = ref(false)
const filter = ref('未解决'), selectedIssue = ref<ProjectIssue | null>(null)
const editor = ref<'progress' | 'issue' | 'view' | null>(null), baseline = ref('')
const formElement = ref<HTMLElement | null>(null)
let trigger: HTMLElement | null = null
let requestSerial = 0
const recordDraft = reactive({ id: 0, version: 0, businessDate: '', nodeId: null as number | null, issueId: null as number | null, mode: 'normal', currentSituation: '', actionsTaken: '', actionResult: '', nextPlan: '', resolveIssue: false, actualResolveDate: '' })
const issueDraft = reactive({ description: '', topicId: '', impact: '', owner: '', plannedResolveDate: '', measures: '', status: '未解决' as ProjectIssue['status'] })
const initialRecord = ref<ProgressRecord | null>(null)
const topics = computed(() => {
  const map = new Map<string, NonNullable<ProjectDetail['detailRecords']>[number]>()
  for (const v of props.detail.detailRecords || []) if (v.kind === 'topic' && (!map.has(v.id) || map.get(v.id)!.version < v.version)) map.set(v.id, v)
  return [...map.values()]
})
const contextRecords = computed(() => activity.value.records.filter(v => (v.nodeId || null) === (props.nodeId || null)))
const unlinkedRecords = computed(() => activity.value.records.filter(v => !v.nodeId))
const contextIssues = computed(() => activity.value.issues.filter(i => i.nodeId === props.nodeId || activity.value.records.some(v => v.nodeId === props.nodeId && v.issueId === i.id)))
const filteredIssues = computed(() => activity.value.issues.filter(i => filter.value === '全部' || (filter.value === '已解决' ? i.status === '已解决' : i.status !== '已解决')))
const issueRecords = computed(() => activity.value.records.filter(v => v.issueId === selectedIssue.value?.id))
const chosenIssue = computed(() => activity.value.issues.find(v => v.id === recordDraft.issueId))
const canResolve = computed(() => !recordDraft.id && recordDraft.mode === 'existing' && chosenIssue.value?.status !== '已解决')
const dirty = computed(() => editor.value && editor.value !== 'view' && JSON.stringify({ recordDraft, issueDraft }) !== baseline.value)
watch(dirty, v => emit('dirty', !!v))
watch(busy, v => emit('busy', v))
let previousOverflow = ''
watch(() => !!editor.value, open => { if (open) { previousOverflow = document.body.style.overflow; document.body.style.overflow = 'hidden' } else document.body.style.overflow = previousOverflow })
onBeforeUnmount(() => { requestSerial++; if (editor.value) document.body.style.overflow = previousOverflow; emit('dirty', false); emit('busy', false) })

async function load() {
  const serial = ++requestSerial
  loading.value = true; error.value = ''
  try {
    const [data, plan] = await Promise.all([api.projectActivity(props.detail.project.id!), api.projectPlan(props.detail.project.id!)])
    if (serial !== requestSerial) return
    activity.value = data; nodes.value = plan.nodes || []
    if (selectedIssue.value) selectedIssue.value = data.issues.find(v => v.id === selectedIssue.value!.id) || null
    emit('loaded', data)
  } catch (e) { if (serial === requestSerial) error.value = e instanceof Error ? e.message : '推进记录加载失败' }
  finally { if (serial === requestSerial) loading.value = false }
}
watch(() => props.detail, load, { immediate: true })

function allowDiscard() { return !busy.value && (!dirty.value || window.confirm('有未保存的记录，确定放弃修改吗？')) }
async function showEditor(kind: typeof editor.value) {
  trigger = document.activeElement as HTMLElement
  error.value = ''; editor.value = kind; baseline.value = JSON.stringify({ recordDraft, issueDraft })
  await nextTick(); formElement.value?.focus()
}
function openProgress(record?: ProgressRecord, issue?: ProjectIssue, newIssue = false) {
  if (!allowDiscard()) return
  initialRecord.value = record || null
  const defaultNode = props.nodeId || nodes.value.find(n => n.status === '进行中' || n.status === '已阻塞')?.id || null
  Object.assign(recordDraft, { id: record?.id || 0, version: record?.version || 0, businessDate: record?.recordedAt.slice(0,10) || props.today, nodeId: record ? record.nodeId : defaultNode, issueId: record?.issueId || issue?.id || null, mode: newIssue ? 'new' : record?.issueId || issue ? 'existing' : 'normal', currentSituation: record?.currentSituation || '', actionsTaken: record?.actionsTaken || '', actionResult: record?.actionResult || '', nextPlan: record?.nextPlan || '', resolveIssue: false, actualResolveDate: props.today })
  Object.assign(issueDraft, { description: '', topicId: '', impact: '', owner: '', plannedResolveDate: '', measures: '', status: '未解决' })
  showEditor('progress')
}
defineExpose({ openProgress })
function viewIssue(issue: ProjectIssue) { if (!allowDiscard()) return; selectedIssue.value = issue; showEditor('view') }
function editIssue() { if (!selectedIssue.value || !allowDiscard()) return; Object.assign(issueDraft, selectedIssue.value); showEditor('issue') }
function close() { if (!allowDiscard()) return; editor.value = null; error.value = ''; nextTick(() => trigger?.focus()) }
function goNode(id: number) { if (!allowDiscard()) return; editor.value = null; emit('node', id) }
function checkedDate(value: string, actual = false) {
  const date = normalizeDetailDate(value)
  if (!date || (actual && date > props.today)) throw new Error(actual ? '请填写不晚于今天的真实业务日期' : '请填写真实日期')
  return date
}
async function save() {
  if (busy.value) return
  busy.value = true; error.value = ''
  try {
    if (editor.value === 'issue' && selectedIssue.value) {
      const deadline = issueDraft.plannedResolveDate ? checkedDate(issueDraft.plannedResolveDate) : ''
      await api.updateProjectIssue(props.detail.project.id!, { ...selectedIssue.value, ...issueDraft, plannedResolveDate: deadline })
    } else {
      if (!recordDraft.currentSituation.trim()) throw new Error('请填写本次进展')
      if (recordDraft.mode === 'existing' && !chosenIssue.value) throw new Error('请选择关联问题')
      if (recordDraft.mode === 'new' && !issueDraft.description.trim()) throw new Error('请填写问题描述')
      const resolve = canResolve.value && recordDraft.resolveIssue
      const record: Partial<ProgressRecord> = { ...initialRecord.value, id: recordDraft.id, version: recordDraft.version, nodeId: recordDraft.nodeId, issueId: recordDraft.mode === 'existing' ? recordDraft.issueId : null, recordedAt: checkedDate(recordDraft.businessDate, true) + 'T09:00:00+08:00', currentSituation: recordDraft.currentSituation.trim(), actionsTaken: recordDraft.actionsTaken, actionResult: recordDraft.actionResult, nextPlan: recordDraft.nextPlan, riskLevel: initialRecord.value?.riskLevel || '无风险' }
      await api.saveProgressRecord(props.detail.project.id!, record, { newIssue: recordDraft.mode === 'new' ? { ...issueDraft, plannedResolveDate: issueDraft.plannedResolveDate ? checkedDate(issueDraft.plannedResolveDate) : '' } : undefined, resolveIssue: resolve, actualResolveDate: resolve ? checkedDate(recordDraft.actualResolveDate, true) : undefined, issueVersion: chosenIssue.value?.version })
    }
    editor.value = null; notice.value = '记录已保存'; await load(); emit('changed')
  } catch (e) { error.value = e instanceof Error ? e.message : '保存失败，请重试' }
  finally { busy.value = false }
}
function trapFocus(event: KeyboardEvent) {
  if (event.key === 'Escape') { event.preventDefault(); close(); return }
  if (event.key !== 'Tab') return
  const controls = Array.from(formElement.value?.querySelectorAll<HTMLElement>('button:not(:disabled),input:not(:disabled),select:not(:disabled),textarea:not(:disabled),[tabindex="0"]') || [])
  const first = controls[0], last = controls[controls.length-1]
  if (event.shiftKey && (document.activeElement === first || document.activeElement === formElement.value)) { event.preventDefault(); last?.focus() }
  else if (!event.shiftKey && (document.activeElement === last || document.activeElement === formElement.value)) { event.preventDefault(); first?.focus() }
}
</script>

<template>
  <section class="activity-panel" :class="{ 'issues-page': issuesOnly, embedded }">
    <header v-if="!embedded" class="activity-heading"><div><h2>{{ issuesOnly ? '问题信息' : '项目进展' }}</h2></div><button class="primary" :disabled="loading" @click="openProgress(undefined, undefined, !!issuesOnly)">{{ issuesOnly ? '＋ 提出问题' : '＋ 记录进展' }}</button></header>
    <p v-if="error && !editor" class="feedback error" role="alert">{{ error }} <button @click="load">重新加载</button></p><p v-if="notice" class="feedback" role="status">{{ notice }}</p>
    <p v-if="loading" class="empty" role="status">正在加载推进记录…</p>
    <template v-else-if="!error || editor">
      <template v-if="issuesOnly">
        <div class="issue-filters"><button v-for="f in ['未解决','全部','已解决']" :key="f" :class="{ selected: filter === f }" @click="filter = f">{{ f }} <span>{{ activity.issues.filter(i => f === '全部' || (f === '已解决' ? i.status === '已解决' : i.status !== '已解决')).length }}</span></button></div>
        <div v-if="!filteredIssues.length" class="empty"><span class="empty-symbol">✓</span><strong>{{ filter === '未解决' ? '当前没有未解决问题' : '暂无对应问题' }}</strong><p>推进中遇到问题，可在节点下记录，也可以在这里提出。</p></div>
        <div v-else class="issue-list"><article v-for="issue in filteredIssues" :key="issue.id" class="issue-card"><header><span class="issue-number">问题 {{ String(issue.id).padStart(3,'0') }}</span><span class="issue-status" :class="{ resolved: issue.status === '已解决' }">{{ issue.status }}</span></header><button class="issue-title" @click="viewIssue(issue)">{{ issue.description }}</button><div class="issue-meta"><span>{{ issue.raisedDate }} 提出</span><button v-if="issue.nodeId && nodes.some(n => n.id === issue.nodeId)" @click="goNode(issue.nodeId)">发现于 {{ nodes.find(n => n.id === issue.nodeId)?.name }} ↗</button><span v-else>项目级问题</span><span v-if="issue.topicId">{{ topics.find(t => t.id === issue.topicId)?.name || '关联课题' }}</span><span v-if="issue.owner">责任人 {{ issue.owner }}</span><span v-if="issue.plannedResolveDate">计划解决 {{ issue.plannedResolveDate }}</span></div><p v-if="activity.records.find(v => v.issueId === issue.id)" class="latest-followup">最近跟进 · {{ activity.records.find(v => v.issueId === issue.id)?.currentSituation }}</p><footer><button class="text-button" @click="viewIssue(issue)">查看完整过程</button><button class="text-button" @click="openProgress(undefined, issue)">{{ issue.status === '已解决' ? '追加记录' : '追加跟进' }} →</button></footer></article></div>
      </template>
      <template v-else>
        <template v-if="view === 'issues'"><div class="node-issue-heading"><span>{{ contextIssues.filter(i => i.status !== '已解决').length }} 个未解决问题</span><button class="text-button" @click="openProgress(undefined, undefined, true)">＋ 提出问题</button></div><div v-if="contextIssues.length" class="node-issues"><button v-for="issue in contextIssues" :key="issue.id" class="linked-issue" @click="viewIssue(issue)"><span class="issue-mark" :class="{ resolved: issue.status === '已解决' }">{{ issue.status === '已解决' ? '✓' : '!' }}</span><strong>{{ issue.description }}</strong><span>{{ issue.status }}</span><b>↗</b></button></div><p v-else class="history-empty">该节点暂无关联问题。</p></template>
        <template v-else><div v-if="!embedded" class="history-heading"><h3>项目级记录 <span>{{ contextRecords.length }}</span></h3><small>按业务发生日期展示</small></div><div v-else class="record-order">按业务发生日期，从新到旧</div>
        <ProgressHistory :hide-node="!!nodeId" :records="contextRecords" :nodes="nodes" :issues="activity.issues" @edit="openProgress" @issue="viewIssue" @node="goNode" /></template>
        <details v-if="view !== 'issues' && nodeId && unlinkedRecords.length" class="unlinked-history"><summary>项目级 / 历史未关联记录 <span>{{ unlinkedRecords.length }} 条</span></summary><p>保留原始记录；点击编辑可补选所属节点。</p><ProgressHistory :records="unlinkedRecords" :nodes="nodes" :issues="activity.issues" @edit="openProgress" @issue="viewIssue" @node="goNode" /></details>
      </template>
    </template>
  </section>
  <Teleport to="body"><div v-if="editor" class="activity-backdrop" @mousedown.self="close"><section ref="formElement" class="activity-drawer" role="dialog" aria-modal="true" aria-labelledby="activity-title" tabindex="-1" @keydown="trapFocus"><header><div><h2 id="activity-title">{{ editor === 'view' ? '问题与跟进过程' : editor === 'issue' ? '维护问题信息' : recordDraft.id ? '编辑推进记录' : '记录进展' }}</h2></div><button class="close-button" :disabled="busy" aria-label="关闭侧栏" @click="close">×</button></header>
    <form @submit.prevent="save"><div class="drawer-body">
      <p v-if="error" class="feedback error" role="alert">{{ error }}</p>
      <template v-if="editor === 'view' && selectedIssue">
        <span class="issue-status" :class="{ resolved: selectedIssue.status === '已解决' }">{{ selectedIssue.status }}</span><h3 class="issue-description">{{ selectedIssue.description }}</h3>
        <dl class="issue-details"><div><dt>提出日期</dt><dd>{{ selectedIssue.raisedDate }}</dd></div><div><dt>发现节点</dt><dd><button v-if="selectedIssue.nodeId && nodes.some(n => n.id === selectedIssue!.nodeId)" class="text-button" @click="goNode(selectedIssue.nodeId)">{{ nodes.find(n => n.id === selectedIssue!.nodeId)?.name }} ↗</button><template v-else>项目级</template></dd></div><div v-if="selectedIssue.topicId"><dt>关联课题</dt><dd>{{ topics.find(t => t.id === selectedIssue!.topicId)?.name }}</dd></div><div><dt>责任人</dt><dd>{{ selectedIssue.owner || '未填写' }}</dd></div><div><dt>计划解决日期</dt><dd>{{ selectedIssue.plannedResolveDate || '未填写' }}</dd></div><div v-if="selectedIssue.impact"><dt>影响</dt><dd>{{ selectedIssue.impact }}</dd></div><div v-if="selectedIssue.measures"><dt>解决措施</dt><dd>{{ selectedIssue.measures }}</dd></div></dl>
        <div v-if="selectedIssue.status === '已解决'" class="resolution"><strong>✓ {{ selectedIssue.actualResolveDate }} 已解决</strong><p>{{ selectedIssue.resolution }}</p></div>
        <div class="history-heading"><h3>完整跟进过程 <span>{{ issueRecords.length }}</span></h3><button type="button" class="text-button" @click="editIssue">维护问题信息</button></div><ProgressHistory :records="issueRecords" :nodes="nodes" :issues="[]" @edit="openProgress" @node="goNode" />
      </template>
      <template v-else>
        <template v-if="editor === 'progress'">
          <div class="field-pair"><label>业务发生日期<input v-model="recordDraft.businessDate" placeholder="年-月-日" required /></label><label>所属节点<select v-model="recordDraft.nodeId"><option :value="null">项目级 / 暂不关联节点</option><option v-for="node in nodes" :key="node.id" :value="node.id">{{ node.sortOrder }} · {{ node.name }}</option></select></label></div>
          <label>本次进展<textarea v-model="recordDraft.currentSituation" rows="3" placeholder="这次推进到哪里了？" required /></label>
          <div class="mode-switch" aria-label="问题关联"><button v-for="m in [{key:'normal',label:'普通进展'},{key:'new',label:'提出新问题'},{key:'existing',label:'跟进已有问题'}]" :key="m.key" type="button" :class="{ selected: recordDraft.mode === m.key }" :disabled="!!initialRecord?.issueId && recordDraft.mode !== m.key" @click="recordDraft.mode = m.key; recordDraft.resolveIssue = false">{{ m.label }}</button></div>
          <label v-if="recordDraft.mode === 'existing'">关联问题<select v-model="recordDraft.issueId" :disabled="!!initialRecord?.issueId" required><option :value="null" disabled>选择要跟进的问题</option><option v-for="issue in activity.issues" :key="issue.id" :value="issue.id">{{ issue.status }} · {{ issue.description }}</option></select></label>
        </template>
        <div v-if="editor === 'issue' || recordDraft.mode === 'new'" class="issue-form">
          <h3>{{ editor === 'issue' ? '问题信息' : '新问题' }}</h3><label>问题描述<textarea v-model="issueDraft.description" rows="3" required placeholder="遇到了什么问题？" /></label><label v-if="topics.length">关联课题<select v-model="issueDraft.topicId"><option value="">项目整体</option><option v-for="topic in topics" :key="topic.id" :value="topic.id">{{ topic.name }}</option></select></label><label>影响<textarea v-model="issueDraft.impact" rows="2" placeholder="对当前推进有什么影响？" /></label><div class="field-pair"><label>责任人<input v-model="issueDraft.owner" placeholder="可选" /></label><label>计划解决日期<input v-model="issueDraft.plannedResolveDate" placeholder="年-月-日，可选" /></label></div><label>解决措施<textarea v-model="issueDraft.measures" rows="2" /></label><label v-if="editor === 'issue' && selectedIssue?.status !== '已解决'">当前状态<select v-model="issueDraft.status"><option>未解决</option><option>处理中</option></select></label>
        </div>
        <template v-if="editor === 'progress'"><label>管理手段<textarea v-model="recordDraft.actionsTaken" rows="2" placeholder="做了哪些沟通或处理？可选" /></label><label>管理结果<textarea v-model="recordDraft.actionResult" rows="2" :required="canResolve && recordDraft.resolveIssue" placeholder="形成了什么结果？" /></label><label>下一步计划<textarea v-model="recordDraft.nextPlan" rows="2" placeholder="接下来准备怎么做？可选" /></label><div v-if="canResolve" class="resolve-control"><label class="checkbox-label"><input v-model="recordDraft.resolveIssue" type="checkbox" /> 本次跟进后，标记问题已解决</label><label v-if="recordDraft.resolveIssue">实际解决日期<input v-model="recordDraft.actualResolveDate" placeholder="年-月-日" required /></label></div></template>
      </template>
    </div><footer><span class="unsaved">{{ dirty ? '尚未保存' : '' }}</span><button type="button" class="secondary" :disabled="busy" @click="close">{{ editor === 'view' ? '关闭' : '取消' }}</button><button v-if="editor === 'view' && selectedIssue" type="button" class="primary" @click="openProgress(undefined, selectedIssue)">{{ selectedIssue.status === '已解决' ? '追加记录' : '追加跟进 / 解决问题' }}</button><button v-else class="primary" :disabled="busy">{{ busy ? '保存中…' : '保存记录' }}</button></footer></form>
  </section></div></Teleport>
</template>

<style scoped>
.activity-panel{border-top:1px solid #e6eaee;padding-top:28px;margin-top:26px}.activity-panel.issues-page{margin:0;padding:28px 30px;background:#fff;border:1px solid #e1e5e9;border-radius:16px}.activity-heading{display:flex;align-items:center;justify-content:space-between;gap:18px;margin-bottom:24px}.eyebrow{font-size:12px;letter-spacing:.15em;font-weight:700;color:#828d99;margin:0 0 8px}.activity-heading h2{font-size:19px;color:#293748;margin:0}.activity-heading p:last-child{font-size:13px;color:#878e95;margin:8px 0 0;line-height:1.8}.primary,.secondary{padding:10px 16px;border:1px solid #355477;border-radius:8px;background:#355477;color:#fff;font:inherit;font-size:14px;cursor:pointer;white-space:nowrap}.secondary{background:#fff;border-color:#d9dee4;color:#637181}.primary:disabled,.secondary:disabled{opacity:.5;cursor:wait}.text-button{background:none;border:0;padding:0;color:#476383;font:inherit;font-size:13px;cursor:pointer;text-align:left}.issue-filters{display:flex;gap:8px;padding-bottom:22px}.issue-filters button{border:1px solid #e3e7eb;background:#f7f8fa;color:#7c838c;padding:8px 14px;border-radius:7px;cursor:pointer}.issue-filters button.selected{background:#e8edf3;border-color:#c8d3e0;color:#345274}.issue-filters span{margin-left:7px;opacity:.7}.issue-list{display:grid;gap:14px}.issue-card{padding:22px;border:1px solid #e5e8ec;border-radius:12px}.issue-card header{display:flex;justify-content:space-between;align-items:center;margin-bottom:12px}.issue-number{font-size:12px;letter-spacing:.12em;color:#999fa6}.issue-status{display:inline-block;background:#fff1df;color:#a07635;border-radius:5px;padding:4px 8px;font-size:12px;white-space:nowrap}.issue-status.resolved{background:#e8eef4;color:#4d6989}.issue-title{font:inherit;font-size:16px;font-weight:650;color:#303e4f;background:none;border:0;padding:0;text-align:left;white-space:pre-wrap;overflow-wrap:anywhere;cursor:pointer}.issue-meta{display:flex;flex-wrap:wrap;gap:8px 18px;margin-top:13px;font-size:12px;color:#858c95}.issue-meta button{background:none;border:0;padding:0;font:inherit;color:#576c83;cursor:pointer}.latest-followup{margin:16px 0 0;background:#f7f8fa;border-radius:6px;padding:11px 14px;color:#737e8a;font-size:13px;line-height:1.8;white-space:pre-wrap;overflow-wrap:anywhere}.issue-card footer{display:flex;justify-content:space-between;margin-top:16px}.empty{color:#8a939d;padding:38px;text-align:center;font-size:14px}.empty strong{display:block;font-size:16px;color:#525f6e;margin:14px 0 8px}.empty p{line-height:1.8}.empty-symbol{display:inline-grid;place-items:center;width:46px;height:46px;background:#eff2f6;border-radius:50%;color:#8190a1;font-size:24px}.node-issues{margin-bottom:24px}.node-issues h3,.history-heading h3{font-size:15px;color:#435160;margin:0}.node-issues h3 span,.history-heading h3 span{font-size:12px;color:#9198a1;margin-left:8px;font-weight:400}.linked-issue{display:flex;align-items:center;gap:12px;width:100%;text-align:left;background:#fffcf6;border:1px solid #eee6d7;border-radius:8px;padding:12px 15px;margin-top:10px;color:#a78e65;cursor:pointer}.linked-issue strong{font-size:14px;color:#79694d;flex:1;overflow-wrap:anywhere}.linked-issue>span:last-of-type{font-size:12px;white-space:nowrap}.issue-mark{display:grid;place-items:center;border-radius:50%;background:#f5e6cd;width:23px;height:23px;font-weight:700;flex:none}.issue-mark.resolved{background:#e7ecf1;color:#65778b}.history-heading{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:20px}.history-heading small{font-size:12px;color:#9ba2aa}.unlinked-history{margin-top:12px;border-top:1px solid #e5e8ec;padding-top:18px}.unlinked-history summary{font-size:13px;color:#6d7a89;cursor:pointer}.unlinked-history summary span{margin-left:12px;color:#9ba3ad}.unlinked-history>p{font-size:12px;color:#979ea7;margin:12px 0 20px}.feedback{padding:10px 14px;border-radius:8px;background:#eef2f7;color:#5b6f86;font-size:13px;line-height:1.8}.feedback.error{background:#fff0ed;color:#ab6854}.feedback button{background:none;border:0;color:inherit;text-decoration:underline;cursor:pointer}.activity-backdrop{position:fixed;inset:0;z-index:60;background:#1a293b36;display:flex;justify-content:flex-end;backdrop-filter:blur(3px)}.activity-drawer{width:min(660px,100%);height:100%;background:#fff;display:flex;flex-direction:column;box-shadow:-12px 0 50px #19283920;outline:0}.activity-drawer>header{display:flex;align-items:center;justify-content:space-between;padding:25px 30px;border-bottom:1px solid #e7eaee}.activity-drawer h2{font-size:20px;color:#304053;margin:0}.close-button{background:none;border:0;font-size:26px;color:#8e98a3;cursor:pointer}.activity-drawer>form{display:flex;flex-direction:column;flex:1;min-height:0}.drawer-body{overflow:auto;flex:1;padding:26px 30px;display:flex;flex-direction:column;gap:18px}.drawer-body label{display:flex;flex-direction:column;gap:8px;color:#576472;font-size:13px}.drawer-body input,.drawer-body select,.drawer-body textarea{border:1px solid #dce1e7;border-radius:7px;background:#fbfcfd;color:#314358;width:100%;box-sizing:border-box;padding:10px 12px;font:inherit;font-size:14px}.drawer-body textarea{resize:vertical;line-height:1.8}.field-pair{display:grid;grid-template-columns:1fr 1fr;gap:15px}.mode-switch{display:flex;padding:4px;border-radius:8px;background:#f1f3f5;gap:4px}.mode-switch button{flex:1;padding:9px 4px;border:0;background:none;color:#8c949d;font-size:13px;border-radius:5px;cursor:pointer}.mode-switch button.selected{background:#fff;color:#445d7a;box-shadow:0 2px 7px #1b2a3b10}.mode-switch button:disabled{opacity:.45;cursor:default}.issue-form{display:grid;gap:16px;padding:20px;border:1px solid #e8e7db;background:#fdfcf8;border-radius:10px}.issue-form h3{font-size:14px;color:#9b8659;margin:0}.resolve-control{background:#eff3f7;padding:16px;border-radius:8px;display:grid;gap:16px}.resolve-control .checkbox-label{flex-direction:row;align-items:center}.checkbox-label input{width:auto}.activity-drawer form>footer{display:flex;align-items:center;justify-content:flex-end;gap:10px;padding:18px 30px;border-top:1px solid #e5e8ec}.unsaved{margin-right:auto;font-size:12px;color:#a08d63}.issue-description{color:#394758;font-size:18px;line-height:1.8;white-space:pre-wrap;overflow-wrap:anywhere;margin:0}.issue-details{margin:0;display:grid;grid-template-columns:1fr 1fr;gap:18px}.issue-details dt{color:#9ba2aa;font-size:12px}.issue-details dd{color:#566371;font-size:14px;line-height:1.8;margin:6px 0 0;white-space:pre-wrap;overflow-wrap:anywhere}.resolution{padding:16px 18px;background:#ecf1f6;border-radius:9px;color:#5c6f84;font-size:14px;line-height:1.8}.resolution p{margin:7px 0 0;white-space:pre-wrap}@media(max-width:640px){.activity-panel.issues-page{padding:22px 18px}.activity-heading{align-items:flex-start;flex-wrap:wrap}.activity-drawer>header,.drawer-body,.activity-drawer form>footer{padding-left:20px;padding-right:20px}.activity-drawer form>footer{flex-wrap:wrap}.field-pair,.issue-details{grid-template-columns:1fr}.linked-issue{gap:8px;padding:12px}.issue-card{padding:18px}}
.activity-panel{padding-top:20px;margin-top:20px;border-color:#e1e6ed;color:#263344}.activity-panel.issues-page{padding:24px;border-color:#e1e6ed;border-radius:8px}.activity-heading{margin-bottom:18px;gap:14px}.activity-heading h2{font-size:19px;color:#263344}.activity-heading p:last-child{font-size:14px;color:#778392;margin-top:6px}.eyebrow{font-size:12px;color:#778392;letter-spacing:.07em;margin-bottom:6px}.primary{background:#446b99!important;border-color:#446b99!important;color:#fff!important}.primary,.secondary{font-size:14px;padding:8px 13px;border-radius:5px;min-height:36px}.text-button{font-size:14px;color:#446b99}.history-heading{margin-bottom:16px}.history-heading h3,.node-issues h3{font-size:16px;color:#263344}.history-heading small,.history-heading h3 span,.node-issues h3 span{font-size:13px;color:#778392}.node-issues{margin-bottom:20px}.linked-issue strong{font-size:15px}.linked-issue>span:last-of-type{font-size:13px}.issue-card{padding:18px}.issue-meta{font-size:13px;gap:7px 16px}.issue-number{font-size:12px}.issue-status{font-size:13px}.latest-followup{font-size:14px;padding:10px 13px;margin-top:12px}.issue-card footer{margin-top:12px}.unlinked-history{padding-top:16px}.unlinked-history summary{font-size:14px;color:#446b99}.unlinked-history>p{font-size:13px;color:#778392}.issue-filters button{font-size:14px}.drawer-body{padding:22px 26px;gap:16px}.drawer-body label{font-size:14px;color:#627085}.drawer-body input,.drawer-body select,.drawer-body textarea{font-size:15px;color:#263344;border-color:#d8dfe8}.activity-drawer>header{padding:21px 26px}.activity-drawer form>footer{padding:16px 26px}.mode-switch button{font-size:14px}.issue-form{padding:18px}.issue-form h3{font-size:15px}.issue-details dt{font-size:13px}.issue-details dd{font-size:15px;color:#45556d}.resolution{font-size:15px;background:#eef3fa;color:#446b99}.issue-status.resolved{background:#e8eff8;color:#446b99}.issue-mark.resolved{background:#e8eff8;color:#446b99}.feedback{font-size:14px;background:#eef3fa;color:#446b99}.feedback.error{background:#fcf3f3;color:#a34747}.resolve-control{background:#eef3fa}.linked-issue:has(.issue-mark.resolved){background:#f8fafc;border-color:#e1e6ed}.linked-issue:has(.issue-mark.resolved) strong{color:#45556d}.linked-issue:has(.issue-mark.resolved){color:#778392}
@media(max-width:640px){.activity-panel.issues-page{padding:20px 18px}.drawer-body{padding:20px 18px}.activity-drawer>header,.activity-drawer form>footer{padding-left:18px;padding-right:18px}}
.activity-panel .text-button{font-size:14px;min-height:28px}
.activity-panel.embedded{padding:20px 24px 24px;border:0;margin:0}.embedded .record-order{font-size:13px;color:#778392;margin:0 0 18px}.node-issue-heading{display:flex;align-items:center;justify-content:space-between;gap:14px;font-size:13px;color:#778392;margin-bottom:14px}.embedded .node-issues{margin:0}.embedded .linked-issue{margin-top:10px}.history-empty{font-size:14px;color:#778392;padding:16px 0}.issue-number{letter-spacing:0}.activity-heading h2{font-size:20px}
@media(max-width:640px){.activity-panel.embedded{padding:18px 16px 20px}}
</style>
