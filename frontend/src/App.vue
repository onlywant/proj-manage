<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ApiError, api, setAccessToken, setSessionExpiredHandler } from './api'
import ProjectDetailWorkspace from './ProjectDetail.vue'
import ProjectLedger from './ProjectLedger.vue'
import ProgressUpdate from './ProgressUpdate.vue'
import LedgerImport from './LedgerImport.vue'
import { daysBetween, milestoneState, milestoneSummary } from './progress'
import type { Actual, LedgerFilterOptions, DictionaryData, Evaluation, Milestone, MilestoneStatus, Project, ProjectDetail, ProjectFilters, ProjectSummary, Requirement, RiskLevel, StatusRecord, User } from './types'

type DetailTab = 'overview' | 'basic' | 'milestones' | 'requirements' | 'actuals' | 'statuses' | 'audits' | 'funding'
type RecordResource = 'milestones' | 'requirements' | 'actuals' | 'statuses'
const localNow = new Date()
const today = `${localNow.getFullYear()}-${String(localNow.getMonth() + 1).padStart(2, '0')}-${String(localNow.getDate()).padStart(2, '0')}`
const savedUser = localStorage.getItem('ledger-user')
const user = ref<User | null>(savedUser && localStorage.getItem('ledger-token') ? JSON.parse(savedUser) : null)
const loginForm = reactive({ username: '', password: '' })
const authError = ref(''), pageError = ref(''), notice = ref('')
const loading = ref(false), saving = ref(false)
const accountMenuOpen = ref(false), profileOpen = ref(false), passwordOpen = ref(false)
let navigationVersion = 0
const systemConfigOpen = ref(false), configSection = ref<'users' | 'dictionaries'>('users')
const projectManagers = ref<User[]>([])
const managedUsers = ref<User[]>([]), userEditorOpen = ref(false), userEditorMode = ref<'create' | 'password'>('create')
const userDraft = reactive<Partial<User>>({ username: '', name: '', role: 'user', status: '启用', password: '' })
const configDraft = reactive<{ [K in keyof DictionaryData]: string | string[] }>({ milestoneStatuses: [], outcomeCategories: [] }); const configRules=reactive({importRoles:[] as string[],deletePolicy:''})
const passwordForm = reactive({ currentPassword: '', newPassword: '', confirmPassword: '' })
const passwordError = ref('')
const reportOpen = ref(false), todoOpen = ref(false), expandNodes = ref(false)
const projects = ref<ProjectSummary[]>([]), total = ref(0)
const dictionaries = ref<DictionaryData>({})
const detailWorkspace = ref<InstanceType<typeof ProjectDetailWorkspace> | null>(null)
const detail = ref<ProjectDetail | null>(null), detailTab = ref<DetailTab>('overview'), asOfDate = ref(today)
const progressUpdateOpen = ref(false), quickDetail = ref<ProjectDetail | null>(null)
const editorProject = ref<Project | null>(null), quickLoading = ref('')
const projectEditorError = ref('')
 const extraProjectFields=[{key:'serialNo',label:'序号'},{key:'matchingUnit',label:'国网配套单位'},{key:'reportingDate',label:'申报报备时间',date:true},{key:'decisionDate',label:'申报决策时间',date:true},{key:'startDate',label:'启动时间',date:true},{key:'confidentialityDate',label:'签署保密协议书时间',date:true},{key:'establishmentDate',label:'建项时间',date:true},{key:'plannedMidtermDate',label:'计划中期时间',date:true,planned:true},{key:'actualMidtermDate',label:'实际中期时间',date:true},{key:'actualEndDate',label:'实际结题时间',date:true},{key:'notes',label:'备注'}] as const
 async function stopProjectAction(project:Project){const reason=window.prompt('中止项目：'+project.projectName+'\n请填写原因');if(!reason?.trim())return;if(!window.confirm('确认中止该项目并停止后续节点待办？'))return;try{await api.stopProject(project.projectName,project.version!,reason.trim());await loadProjects();if(detail.value)await refreshDetail();flash('项目已中止')}catch(e){pageError.value=errorMessage(e)}}
 const projectStates = ['待申报决策', '待启动', '待签署保密协议书', '待建项', '待中期', '待结题', '待验收', '已验收', '中止']
const projectEditorOpen = ref(false), projectEditorMode = ref<'create' | 'edit'>('create')
const recordEditor = ref<{ resource: RecordResource; id?: number } | null>(null)
const defaultFilters = (): ProjectFilters => ({ managerId: '', workView: '', specificType: '', keyword: '', projectClassification: '', projectType: '', supervisingUnit: '', projectSource: '', projectStatus: '', responsibleDepartment: '', projectManager: '', projectYear: '', undertakingRole: '', undertakingCompany: '', technicalDirection: '', hasMatching: '', healthStatus: '', plannedStartFrom: '', plannedEndTo: '', archived: '', sortBy: 'latestStatusAt', sortOrder: 'desc', page: 1, pageSize: 100 })
const filterOptions = ref<LedgerFilterOptions>({"projectClassification":[],"projectType":[],"supervisingUnit":[],"projectSource":[],"projectStatus":[],"responsibleDepartment":[],"projectManager":[],"projectYear":[],"undertakingRole":[],"undertakingCompany":[],"technicalDirection":[],"hasMatching":[],"healthStatus":[]})
let projectRequestVersion = 0
const blankProject = (): Partial<Project> => ({ managementUserId: user.value?.id || '', projectName: '', totalFunding: "", companyTotalFunding: "" })
const projectDraft = reactive<Partial<Project>>(blankProject())
function fundingTotal(values: Array<string | undefined>) {
  if (values.some(value => !value || !/^\d+(\.\d{1,6})?$/.test(value))) return undefined
  const micros = values.reduce((sum, value) => sum + Math.round(Number(value) * 1_000_000), 0)
  return (micros / 1_000_000).toFixed(6).replace(/\.?0+$/, '') || '0'
}
const projectBudgetTotal = computed(() => fundingTotal([projectDraft.nationalFunding, projectDraft.selfFunding]))
const companyBudgetTotal = computed(() => fundingTotal([projectDraft.companyNationalFunding, projectDraft.companySelfFunding, projectDraft.companyMatchingFunding]))
watch(projectBudgetTotal, value => { if (value !== undefined) projectDraft.totalFunding = value })
watch(companyBudgetTotal, value => { if (value !== undefined) projectDraft.companyTotalFunding = value })
const recordDraft = reactive<Partial<Milestone & Requirement & Actual & StatusRecord> & Record<string, string | number | boolean | undefined>>({})
const tabs: Array<{ key: DetailTab; label: string }> = [{ key: 'overview', label: '项目总览' }, { key: 'milestones', label: '计划与节点' }, { key: 'funding',label:'经费与标签' },{key:'actuals',label:'成果'},{ key: 'requirements', label: '成果目标' }, { key: 'statuses', label: '项目动态' }, { key: 'basic', label: '基本信息' }, { key: 'audits', label: '操作记录' }]
const milestoneStatuses: MilestoneStatus[] = ['未开始', '进行中', '已完成', '已延期', '已取消']
const riskLevels: RiskLevel[] = ['无风险', '低', '中', '高']
const outcomeCategories = computed(() => dictionaries.value.outcomeCategories || ['论文', '专利', '报告', '标准', '系统', '其他'])
const latestStatus = computed(() => [...(detail.value?.statuses || [])].filter(item => item.recordedAt.slice(0, 10) <= asOfDate.value).sort((a, b) => b.recordedAt.localeCompare(a.recordedAt))[0])
function evaluationFor(category: '经费' | '成果', outcomeCategory = '', fundingSource = '', outcomeName = '', unit = '项'): Evaluation | undefined {
  const current = detail.value?.evaluations?.find(item => item.metricCategory === category && (category === '经费' ? item.fundingSource === fundingSource : item.outcomeCategory === outcomeCategory && (item.outcomeName || item.outcomeCategory) === (outcomeName || outcomeCategory) && (item.unit || '项') === unit))
  if (current?.hasRequirement) return current
  const next = [...(detail.value?.requirements || [])].filter(item => item.metricCategory === category && (category === '经费' ? item.fundingSource === fundingSource : item.outcomeCategory === outcomeCategory && (item.outcomeName || item.outcomeCategory) === (outcomeName || outcomeCategory) && (item.unit || '项') === unit) && item.targetDate > asOfDate.value).sort((a, b) => a.targetDate.localeCompare(b.targetDate))[0]
  if (!next) return current
  const recorded = (detail.value?.actuals || []).filter(item => item.metricCategory === category && (category === '经费' ? item.fundingSource === fundingSource : item.outcomeCategory === outcomeCategory && (item.outcomeName || item.outcomeCategory) === (outcomeName || outcomeCategory) && (item.unit || '项') === unit) && item.occurredDate <= asOfDate.value).sort((a, b) => b.occurredDate.localeCompare(a.occurredDate) || b.id - a.id)
  const hasActual = current?.hasActual ?? recorded.length > 0
  const actual = current?.actualValue ?? (category === '经费' ? recorded[0]?.actualValue ?? 0 : recorded.reduce((sum, item) => sum + item.actualValue, 0))
  return { outcomeName: next.outcomeName, unit: next.unit, fundingSource: next.fundingSource, metricCode: next.metricCode, metricName: category === '经费' ? '经费执行' : '成果数量', metricCategory: category, outcomeCategory: next.outcomeCategory, requiredValue: next.targetValue, actualValue: actual, hasActual, difference: hasActual ? actual - next.targetValue : undefined, completionRate: hasActual && next.targetValue > 0 ? actual / next.targetValue : undefined, hasRequirement: true, targetDate: next.targetDate, calculationStrategy: next.calculationStrategy, pending: true }
}
const fundingSources = [{ value: 'national', label: '国拨' }, { value: 'self', label: '自筹' }, { value: 'matching', label: '国网配套' }]
const fundingEvaluations = computed(() => fundingSources.map(source => evaluationFor('经费', '', source.value)).filter((item): item is Evaluation => !!item))
function evaluationName(item: Evaluation) { return item.metricCategory === '经费' ? (fundingSources.find(source => source.value === item.fundingSource)?.label || '') + '经费' : item.outcomeName || item.outcomeCategory || item.metricName }
const outcomeEvaluations = computed(() => {
  const indicators = new Map<string, { category: string; name: string; unit: string }>()
  for (const item of [...(detail.value?.evaluations || []), ...(detail.value?.requirements || [])]) {
    if (item.metricCategory !== '成果') continue
    const indicator = { category: item.outcomeCategory || '其他', name: item.outcomeName || item.outcomeCategory || '其他', unit: item.unit || '项' }
    indicators.set(JSON.stringify(indicator), indicator)
  }
  return [...indicators.values()].map(item => evaluationFor('成果', item.category, '', item.name, item.unit)).filter((item): item is Evaluation => !!item)
})
const outcomeGoals = computed(() => detail.value?.requirements.filter(item => item.metricCategory === '成果') || [])
function useOutcomeUnit() {
  const goal = outcomeGoals.value.find(item => item.outcomeName === recordDraft.outcomeName && item.outcomeCategory === recordDraft.outcomeCategory)
  if (goal) recordDraft.unit = goal.unit || '项'
}
const progress = computed(() => milestoneSummary(detail.value?.milestones || [], asOfDate.value, today))
const delayedMilestones = computed(() => progress.value.delayed)
const upcomingMilestones = computed(() => sortedMilestones().filter(item => item.status !== '已取消' && milestoneState(item, asOfDate.value, today) !== '已完成' && item.plannedDate >= asOfDate.value).slice(0, 3))
const nextMilestone = computed(() => upcomingMilestones.value[0])
type AttentionItem = { key: string; title: string; text: string; action: string; milestone?: Milestone; evaluation?: Evaluation }
const attentionItems = computed<AttentionItem[]>(() => {
  const items: AttentionItem[] = delayedMilestones.value.map(item => ({ key: 'node-' + item.id, title: item.name, text: item.plannedDate < asOfDate.value ? '计划 ' + item.plannedDate + '，已延期 ' + daysBetween(item.plannedDate, asOfDate.value) + ' 天' : '计划 ' + item.plannedDate + '，已标记延期', action: '更新节点', milestone: item }))
  for (const item of detail.value?.milestones || []) {
    if (!item.plannedDate && item.status !== '已取消') items.push({ key: 'plan-' + item.id, title: item.name + '计划待补充', text: '未填写计划日期', action: '补充计划', milestone: item })
  }
  for (const item of [...fundingEvaluations.value, ...outcomeEvaluations.value]) {
    if (!item?.hasRequirement || item.pending || item.met !== false) continue
    const difference = item.difference
    const gap = difference == null ? '尚未达标' : difference < 0 ? '尚差 ' + metric(-difference, item.metricCategory) : difference > 0 ? '超出目标 ' + metric(difference, item.metricCategory) : '未符合目标要求'
    items.push({ key: 'metric-' + item.metricCode + '-' + (item.fundingSource || item.outcomeCategory + '-' + item.outcomeName), title: evaluationName(item) + '目标未达标', text: '目标日期 ' + (item.targetDate || asOfDate.value) + ' · ' + gap, action: '查看目标', evaluation: item })
  }
  if (latestStatus.value && (latestStatus.value.needsAttention || ['中', '高'].includes(latestStatus.value.riskLevel))) items.push({ key: 'risk', title: latestStatus.value.riskLevel + '风险 · ' + (latestStatus.value.projectStage || '项目动态'), text: latestStatus.value.riskDescription || latestStatus.value.currentSituation || '最新状态标记为需要关注', action: '查看动态' })
  return items
})
function openActual(category: '经费' | '成果', outcomeCategory = '') {
  openRecordEditor('actuals')
  recordDraft.metricCategory = category
  recordDraft.outcomeCategory = outcomeCategory
}
function handleAttention(item: AttentionItem) {
  if (item.milestone) openRecordEditor('milestones', item.milestone)
  else detailTab.value = item.evaluation ? 'requirements' : 'statuses'
}

function errorMessage(error: unknown) { if (error instanceof ApiError && error.status === 409) return '数据已被其他用户更新，请刷新后重试'; return error instanceof Error ? error.message : '请求失败' }
function flash(message: string) { notice.value = message; window.setTimeout(() => { if (notice.value === message) notice.value = '' }, 3000) }
async function login() { if (loading.value) return; authError.value = ''; loading.value = true; try { const result = await api.login(loginForm.username.trim(), loginForm.password); loginForm.password = ''; setAccessToken(result.token); user.value = result.user; localStorage.setItem('ledger-user', JSON.stringify(result.user)); await boot() } catch (e) { authError.value = errorMessage(e) } finally { loading.value = false } }
function logout() { sessionStorage.removeItem('ledger-context'); sessionStorage.removeItem('ledger-view-v3'); todoOpen.value = false; quickDetail.value = null; progressUpdateOpen.value = false; reportOpen.value = false; projectRequestVersion++; navigationVersion++; accountMenuOpen.value = false; systemConfigOpen.value = false; profileOpen.value = false; passwordOpen.value = false; userEditorOpen.value = false; projectEditorOpen.value = false; recordEditor.value = null; pageError.value = ''; loginForm.password = ''; loading.value = false; setAccessToken(''); localStorage.removeItem('ledger-user'); user.value = null; detail.value = null; projects.value = []; total.value = 0; managedUsers.value = []; notice.value = ''; saving.value = false }
async function openSystemConfig() {
  if (detailWorkspace.value && !detailWorkspace.value.allowLeave()) return
  detailWorkspace.value?.discard()
  todoOpen.value = false
  if (user.value?.role !== 'admin') return
  navigationVersion++; accountMenuOpen.value = false; detail.value = null; systemConfigOpen.value = true; configSection.value = 'users'; reportOpen.value = false; if (window.location.hash !== '#/system') window.history.pushState(null, '', '#/system'); loading.value = true; pageError.value = ''
  try {
    const [users, config] = await Promise.all([api.users(), api.config()]); managedUsers.value = users
    Object.assign(configRules,{importRoles:config.importRoles||[],deletePolicy:config.deletePolicy||''}); Object.assign(configDraft, {milestoneStatuses:config.milestoneStatuses,outcomeCategories:config.outcomeCategories}, { milestoneStatuses: config.milestoneStatuses?.length ? config.milestoneStatuses : [...milestoneStatuses], outcomeCategories: config.outcomeCategories?.length ? config.outcomeCategories : [...outcomeCategories.value] })
  } catch (e) { pageError.value = errorMessage(e) } finally { loading.value = false }
}
function closeSystemConfig() { navigationVersion++; systemConfigOpen.value = false; userEditorOpen.value = false; accountMenuOpen.value = false; pageError.value = '' }
function openUserEditor(mode: 'create' | 'password', target?: User) { userEditorMode.value = mode; Object.assign(userDraft, { username: '', name: '', role: 'user', status: '启用', password: '' }, target || {}); userEditorOpen.value = true }
async function saveUser() {
  saving.value = true
  try {
    if (userEditorMode.value === 'create') { if (!userDraft.username || !userDraft.name || !userDraft.password || userDraft.password.length < 8) throw new Error('账号、姓名和至少 8 位密码必须填写'); await api.createUser(userDraft); flash('用户已新增') }
    else if (userDraft.id) { if (!userDraft.password || userDraft.password.length < 8) throw new Error('新密码至少需要 8 位'); await api.updateUser(userDraft.id, { password: userDraft.password }) ; flash('密码已重置') }
    userEditorOpen.value = false; managedUsers.value = await api.users()
  } catch (e) { pageError.value = errorMessage(e) } finally { saving.value = false }
}
async function toggleUser(target: User) {
  if (!target.id || target.id === user.value?.id) { flash('不能停用当前登录账号'); return }
  try { await api.updateUser(target.id, { status: target.status === '停用' ? '启用' : '停用' }); managedUsers.value = await api.users(); flash(target.status === '停用' ? '用户已启用' : '用户已停用') } catch (e) { pageError.value = errorMessage(e) }
}
async function saveConfig() {
  saving.value = true
  try {
    const normalized = Object.fromEntries(Object.entries(configDraft).map(([key, value]) => [key, typeof value === 'string' ? value.split(/[\n,，]/).map(item => item.trim()).filter(Boolean) : value])) as DictionaryData
    const saved = await api.updateConfig({...normalized,...configRules}); Object.assign(configDraft, saved); dictionaries.value = { ...dictionaries.value, ...saved }; flash('系统管理已保存')
  } catch (e) { pageError.value = errorMessage(e) } finally { saving.value = false }
}
function openPassword() { accountMenuOpen.value = false; passwordError.value = ''; Object.assign(passwordForm, { currentPassword: '', newPassword: '', confirmPassword: '' }); passwordOpen.value = true }
async function changePassword() {
  passwordError.value = ''
  if (passwordForm.newPassword.length < 8) { passwordError.value = '新密码至少需要 8 位'; return }
  if (passwordForm.newPassword !== passwordForm.confirmPassword) { passwordError.value = '两次输入的新密码不一致'; return }
  saving.value = true
  try { await api.changePassword(passwordForm.currentPassword, passwordForm.newPassword); passwordOpen.value = false; flash('密码已修改，请使用新密码登录'); logout() } catch (e) { passwordError.value = errorMessage(e) } finally { saving.value = false }
}
setSessionExpiredHandler(() => { logout(); authError.value = '登录已失效，请重新登录' })
onUnmounted(() => { setSessionExpiredHandler(); window.removeEventListener('hashchange', applyRoute); window.removeEventListener('popstate', applyRoute) })
async function boot() { const session = navigationVersion; const results = await Promise.allSettled([api.dictionaries(), api.projectManagers(), api.filterOptions()]); if (session !== navigationVersion) return; if (results[0].status === 'fulfilled') dictionaries.value = results[0].value; if (results[1].status === 'fulfilled') projectManagers.value = results[1].value; if (results[2].status === 'fulfilled') filterOptions.value = results[2].value; if (user.value) { await loadProjects(); await applyRoute() } }
async function loadProjects() {
  const version = ++projectRequestVersion
  loading.value = true; pageError.value = ''
  // Legacy API caps each request at 200; collect all pages before displaying or filtering.
  const requestedFilters = { ...defaultFilters(), sortBy: 'projectName', sortOrder: 'asc' as const, pageSize: 200 }
  try {
    const first = await api.projects(requestedFilters)
    if (version !== projectRequestVersion) return
    const all = [...first.items]
    let page = 1
    while (all.length < first.total) {
      const result = await api.projects({ ...requestedFilters, page: ++page })
      if (version !== projectRequestVersion) return
      if (!result.items.length) throw new Error('全量台账加载不完整，请重新加载')
      all.push(...result.items)
    }
    if (version !== projectRequestVersion) return
    projects.value = Array.from(new Map(all.map(project => [project.id || project.projectName, project])).values())
    total.value = projects.value.length
  } catch (e) { if (version === projectRequestVersion) { projects.value = []; total.value = 0; pageError.value = errorMessage(e) } }
  finally { if (version === projectRequestVersion) loading.value = false }
}
async function openProject(name: string, successDate: string, projectId?: string, updateRoute = true) {
  todoOpen.value = false
  closeSystemConfig()
  const requestVersion = navigationVersion
  loading.value = true
  try {
    const result = await api.projectDetail(name, asOfDate.value, successDate, projectId)
    if (requestVersion !== navigationVersion) return
    detail.value = result; reportOpen.value = false; detailTab.value = 'overview'; if (updateRoute) window.history.pushState(null, '', '#/projects?' + new URLSearchParams({ name, date: successDate || '', ...(projectId ? { id: projectId } : {}) })); window.scrollTo({ top: 0 })
  } catch (e) { if (requestVersion === navigationVersion) pageError.value = errorMessage(e) }
  finally { if (requestVersion === navigationVersion) loading.value = false }
}
async function detailChanged(project: Project) {
  if (!detail.value) return
  detail.value.project = project
  window.history.replaceState(null, '', '#/projects?' + new URLSearchParams({ name: project.projectName, date: project.successDate || '', ...(project.id ? { id: project.id } : {}) }))
  try { await refreshDetail(); await loadProjects() } catch (e) { pageError.value = errorMessage(e) }
}
async function refreshDetail() {
  if (!detail.value) return
  const current = detail.value.project, session = navigationVersion
  const refreshed = await api.projectDetail(current.projectName, asOfDate.value, current.successDate || '', current.id)
  if (session === navigationVersion && detail.value?.project.id === current.id && detail.value?.project.projectName === current.projectName) detail.value = refreshed
}
async function changeAsOfDate() { if (!detail.value) return; loading.value = true; try { detail.value = await api.projectDetail(detail.value.project.projectName, asOfDate.value, detail.value.project.successDate!, detail.value.project.id) } catch (e) { pageError.value = errorMessage(e) } finally { loading.value = false } }
function goLedger() { if (detailWorkspace.value && !detailWorkspace.value.allowLeave()) return; detailWorkspace.value?.discard(); todoOpen.value = false; closeSystemConfig(); detail.value = null; reportOpen.value = false; window.location.hash = '/ledger' }
async function applyRoute() {
  if (!user.value) return
  const route = window.location.hash.slice(1)
  if (detail.value && detailWorkspace.value) {
    const current = '#/projects?' + new URLSearchParams({ name: detail.value!.project.projectName, date: detail.value!.project.successDate || '', ...(detail.value!.project.id ? { id: detail.value!.project.id } : {}) })
    if (!detailWorkspace.value.allowLeave()) { window.history.pushState(null, '', current); return }
    detailWorkspace.value.discard()
  }
  if (route !== '/todos') todoOpen.value = false
  if (route.startsWith('/projects?')) {
    const params = new URLSearchParams(route.split('?')[1])
    await openProject(params.get('name') || '', params.get('date') || '', params.get('id') || undefined, false)
  } else if (route === '/todos' || route === '/reports') { goLedger() }
  else if (route === '/system' && user.value.role === 'admin') await openSystemConfig()
  else { closeSystemConfig(); detail.value = null; reportOpen.value = false }
}
function openProjectEditor(mode: 'create' | 'edit', target?: Project) { projectEditorError.value = ''; editorProject.value = mode === 'edit' ? target || detail.value?.project || null : null; projectEditorMode.value = mode; for (const key of Object.keys(projectDraft)) delete projectDraft[key as keyof Project]; Object.assign(projectDraft, blankProject(), mode === 'edit' ? editorProject.value : {}); projectEditorOpen.value = true }
async function saveProject() { if (!projectDraft.projectName?.trim()) return; saving.value = true; projectEditorError.value = ''; try { const payload = { ...projectDraft, projectName: projectDraft.projectName.trim() }; const saved = projectEditorMode.value === 'create' ? await api.createProject(payload) : await api.updateProject(payload as Project,editorProject.value?.successDate || ''); projectEditorOpen.value = false; flash(projectEditorMode.value === 'create' ? '项目已创建' : '基本信息已保存'); if (projectEditorMode.value === 'create' || detail.value) await openProject(saved.projectName,saved.successDate || '',saved.id); await loadProjects() } catch (e) { projectEditorError.value = errorMessage(e) } finally { saving.value = false } }
async function openQuickProgress(project: Project, nodes = false) {
  expandNodes.value = nodes
  if (quickLoading.value) return
  quickLoading.value = project.projectName; pageError.value = ''
  try { quickDetail.value = await api.projectDetail(project.projectName, today, project.successDate || '', project.id); progressUpdateOpen.value = true }
  catch (e) { pageError.value = errorMessage(e) }
  finally { quickLoading.value = '' }
}
async function progressSaved() {
  progressUpdateOpen.value = false; quickDetail.value = null
  await loadProjects()
  if (detail.value) await refreshDetail()
  flash('进展已更新')
}
function resourceForTab(tab: DetailTab): RecordResource { return tab === 'milestones' ? 'milestones' : tab === 'requirements' ? 'requirements' : tab === 'actuals' ? 'actuals' : 'statuses' }
function openRecordEditor(resource: RecordResource, record?: Milestone | Requirement | Actual | StatusRecord) { recordEditor.value = { resource, id: record?.id }; Object.keys(recordDraft).forEach(key => delete recordDraft[key]); const defaults: Record<RecordResource, Record<string, string | number | boolean>> = { milestones: { name: '', plannedDate: today, actualCompletionDate: '', status: '未开始', sortOrder: (detail.value?.milestones.length || 0) + 1, description: '' }, requirements: { targetDate: today, metricCategory: '成果', metricCode: 'outcome', fundingSource: 'national', outcomeCategory: '', outcomeName: '', unit: '项', targetValue: 0, targetMode: '累计目标', comparison: '大于等于', calculationStrategy: 'LATEST_CUMULATIVE_TARGET', description: '' }, actuals: { occurredDate: today, metricCategory: '成果', metricCode: 'outcome', fundingSource: 'national', outcomeCategory: '', outcomeName: '', unit: '项', actualValue: 0, description: '', dataSource: '', reference: '' }, statuses: { recordedAt: `${today}T09:00`,  riskLevel: '无风险', needsAttention: false, currentSituation: '', riskDescription: '', actionsTaken: '', actionResult: '', nextPlan: '' } }; Object.assign(recordDraft, defaults[resource], record || {}); }
function useMilestoneDate() { const milestone = detail.value?.milestones.find(item => item.id === Number(recordDraft.milestoneId)); if (milestone) recordDraft.targetDate = milestone.plannedDate }
function recordPayload(resource: RecordResource) { const value: Record<string, string | number | boolean | undefined> = { ...recordDraft, projectName: detail.value?.project.projectName, successDate: detail.value?.project.successDate }; if (resource === 'requirements' || resource === 'actuals') { const funding = value.metricCategory === '经费'; value.metricCode = funding ? 'FUNDING' : `OUTCOME_${String(value.outcomeCategory || 'OTHER').toUpperCase()}`; value.outcomeCategory = funding ? '' : value.outcomeCategory } return value }
async function saveRecord() { if(recordEditor.value?.resource==='milestones') recordDraft.status=recordDraft.actualCompletionDate?'已完成':'未开始'; if (!recordEditor.value) return; saving.value = true; try { const { resource, id } = recordEditor.value; if (id) await api.updateRecord(resource, id, recordPayload(resource)); else await api.createRecord(resource, recordPayload(resource)); recordEditor.value = null; await refreshDetail(); flash(id ? '记录已更新' : '记录已新增') } catch (e) { pageError.value = errorMessage(e) } finally { saving.value = false } }
async function removeRecord(resource: RecordResource, id: number) { if (!window.confirm('确认删除这条记录？')) return; try { await api.deleteRecord(resource, id); await refreshDetail(); flash('记录已删除') } catch (e) { pageError.value = errorMessage(e) } }
function sortedMilestones() { return [...(detail.value?.milestones || [])].sort((a, b) => Number(!a.plannedDate) - Number(!b.plannedDate) || a.plannedDate.localeCompare(b.plannedDate) || a.sortOrder - b.sortOrder) }
function formatDate(value?: string) { return value ? value.slice(0, 10) : '未设置' }
function isDefaultNode(name: string) { return ['中期', '结题', '验收'].includes(name) }
function formatTime(value?: string) { return value ? value.replace('T', ' ').slice(0, 16) : '未记录' }
function money(value?: string | number) { return value == null || value === '' ? '未填写' : String(value) }
function metric(value: number | undefined, category: string, unit = '项') { return value == null ? '—' : category === '经费' ? money(value) : `${value} ${unit}` }
function percent(rate?: number) { return rate == null ? '—' : `${(rate * 100).toFixed(rate >= 1 ? 0 : 1)}%` }
function barWidth(rate?: number) { return `${Math.max(0, Math.min(100, (rate || 0) * 100))}%` }
function riskClass(value?: string) { return value === '高' ? 'danger' : value === '中' ? 'warning' : value === '低' ? 'info' : 'success' }
function milestoneClass(value?: string) { return value === '已延期' ? 'danger' : value === '已完成' ? 'success' : value === '进行中' ? 'info' : value === '已取消' ? 'muted' : 'neutral' }
function evalClass(item?: Evaluation) { return !item?.hasRequirement || item.hasActual === false ? 'neutral' : item.pending ? 'info' : item.met ? 'success' : 'danger' }
function evalLabel(item?: Evaluation) { return !item?.hasRequirement ? '未设置目标' : item.hasActual === false ? '待更新' : item.pending ? '尚未到期' : item.met ? '已达标' : '未达标' }
onMounted(() => { window.addEventListener('hashchange', applyRoute); window.addEventListener('popstate', applyRoute); if (user.value) boot().catch(e => pageError.value = errorMessage(e)) })
</script>

<template>
  <main v-if="!user" class="login-page">
    <form class="login-panel" @submit.prevent="login">
      <div class="login-heading"><span class="brand-mark" aria-hidden="true">项</span><h1>全过程项目管理</h1><p>登录你的账户</p></div>
      <label for="username">用户名<input id="username" v-model="loginForm.username" autocomplete="username" placeholder="请输入用户名" required autofocus :disabled="loading"></label>
      <label for="password">密码<input id="password" v-model="loginForm.password" type="password" autocomplete="current-password" placeholder="请输入密码" required :disabled="loading"></label>
      <p v-if="authError" class="form-error" role="alert">{{ authError }}</p>
      <button type="submit" class="primary full" :disabled="loading">{{ loading ? '登录中…' : '登录' }}</button>
    </form>
  </main>
  <div v-else class="app-shell" @click="accountMenuOpen = false" @keydown.esc="accountMenuOpen = false">
    <header class="topbar"><button class="brand top-brand" @click="goLedger"><span class="brand-mark">项</span><span><strong>全过程项目管理</strong></span></button><nav><button :class="{ active: !systemConfigOpen && !reportOpen && !todoOpen }" @click="goLedger">项目台账</button><button v-if="user.role === 'admin'" :class="{ active: systemConfigOpen }" @click="openSystemConfig">系统管理</button></nav><div class="account" @click.stop><button type="button" class="account-trigger" title="打开账户菜单" aria-label="账户菜单" :aria-expanded="accountMenuOpen" aria-controls="account-menu" @click="accountMenuOpen = !accountMenuOpen" @keydown.esc="accountMenuOpen = false"><span class="avatar">{{ user.name.slice(0, 1) }}</span><span><strong>{{ user.name }}</strong><small>{{ user.role === 'admin' ? '管理员' : '普通用户' }}</small></span><span class="account-chevron">⌄</span></button><div v-if="accountMenuOpen" id="account-menu" class="account-menu" @keydown.esc="accountMenuOpen = false"><button @click="accountMenuOpen = false; profileOpen = true">用户配置</button><button v-if="user.role === 'admin'" @click="openSystemConfig">系统管理</button><button @click="openPassword">修改密码</button><button class="logout-action" @click="logout">退出登录</button></div></div></header>
    <div v-if="notice" class="toast success-toast">{{ notice }}</div><div v-if="pageError" class="toast error-toast">{{ pageError }}<button @click="pageError = ''">×</button></div>

    <ProjectLedger v-if="!detail && !systemConfigOpen && !reportOpen && !todoOpen" :projects="projects" :loading="loading" :error="pageError" @open="p => openProject(p.projectName, p.successDate || '', p.id)" @create="openProjectEditor('create')" @retry="loadProjects()">
      <template #import><LedgerImport v-if="user.role === 'admin' || dictionaries.importRoles?.includes(user.role)" @imported="loadProjects()"/></template>
    </ProjectLedger>

    <ProjectDetailWorkspace v-else-if="detail && !systemConfigOpen" ref="detailWorkspace" :key="detail.project.id || detail.project.projectName" :detail="detail" :today="today" :dictionaries="dictionaries" @changed="detailChanged" @back="goLedger" @deleted="goLedger(); loadProjects()" />

    <div v-if="projectEditorOpen" class="modal-backdrop" @mousedown.self="projectEditorOpen = false"><form class="modal wide-modal" @submit.prevent="saveProject"><header><div><p class="eyebrow">项目档案</p><h2>{{ projectEditorMode === 'create' ? '新增项目' : '编辑基本信息' }}</h2></div><button type="button" class="close-button" @click="projectEditorOpen = false">×</button></header><div v-if="projectEditorMode === 'create'" class="form-grid"><label class="span-2">项目名称<input v-model="projectDraft.projectName" required maxlength="160" autofocus></label></div><div v-else class="form-grid"><h3 class="span-2 form-section-title">分类与标识</h3><label class="span-2">项目名称<input v-model="projectDraft.projectName" required maxlength="160"></label><label>项目编号<input v-model="projectDraft.projectCode"></label><label>省份 / 区域（辅助信息）<input v-model="projectDraft.province"></label><label>项目年份<input v-model.number="projectDraft.projectYear" type="number" min="1900" max="2200" step="1"></label><label>所属专项<input v-model="projectDraft.projectSource"></label><label>项目大类<input v-model="projectDraft.projectType" list="project-types"><datalist id="project-types"><option v-for="x in filterOptions.projectType" :key="x" :value="x"/></datalist></label><label>项目具体类型<input v-model="projectDraft.specificType"></label><h3 class="span-2 form-section-title">组织与人员</h3><label>公司内牵头部门<input v-model="projectDraft.responsibleDepartment"></label><label>公司内项目负责人<input v-model="projectDraft.projectManager"></label><label>项目管理人<select v-model="projectDraft.managementUserId"><option value="">未分配</option><option v-if="projectDraft.managementUserId && !projectManagers.some(u => u.id === projectDraft.managementUserId)" :value="projectDraft.managementUserId">已停用账号</option><option v-for="manager in projectManagers" :key="manager.id" :value="manager.id">{{ manager.name }}（{{ manager.username }}）</option></select></label><label class="span-2">参与单位<input v-model="projectDraft.leadParticipatingUnits"></label><h3 class="span-2 form-section-title">经费预算（万元）</h3><label>项目总经费（万元）<input v-model="projectDraft.totalFunding" :readonly="projectBudgetTotal !== undefined" inputmode="decimal" placeholder="未填写"></label><label>项目总国拨（万元）<input v-model="projectDraft.nationalFunding" inputmode="decimal" placeholder="未填写"></label><label>项目总自筹（万元）<input v-model="projectDraft.selfFunding" inputmode="decimal" placeholder="未填写"></label><label>我司总经费（万元）<input v-model="projectDraft.companyTotalFunding" :readonly="companyBudgetTotal !== undefined" inputmode="decimal" placeholder="未填写"></label><label>我司获国拨（万元）<input v-model="projectDraft.companyNationalFunding" inputmode="decimal" placeholder="未填写"></label><label>我司纯自筹（万元）<input v-model="projectDraft.companySelfFunding" inputmode="decimal" placeholder="未填写"></label><label>我司获国网配套（万元）<input v-model="projectDraft.companyMatchingFunding" inputmode="decimal" placeholder="未填写"></label><h3 class="span-2 form-section-title">节点日期</h3><label>计划开始日期<input v-model="projectDraft.plannedStartDate" type="date"></label><label>结题计划日期<input v-model="projectDraft.plannedEndDate" type="date"></label><label>申报成功日期<input v-model="projectDraft.successDate" type="date"></label><label>承担角色<input v-model="projectDraft.undertakingRole"></label><label>公司内其他部门<input v-model="projectDraft.internalSupportDepartment"></label><label>外部支撑部门<input v-model="projectDraft.externalSupportDepartment"></label><label class="span-2">主管部门<input v-model="projectDraft.supervisingUnit"></label><label>项目分类<input v-model="projectDraft.projectClassification"></label><label>WBS号<input v-model="projectDraft.wbs"></label><label>申报日期<input v-model="projectDraft.applicationDate" type="date"></label><label>实际验收日期<input v-model="projectDraft.acceptanceDate" type="date" :max="today"></label><label>项目状态<input :value="projectDraft.projectStatus || '待申报决策'" readonly></label><label>牵头单位<input v-model="projectDraft.leadUnit"></label><label>项目总负责人<input v-model="projectDraft.principalInvestigator"></label><label>课题牵头单位<input v-model="projectDraft.topicLeadUnit"></label><label>课题负责人<input v-model="projectDraft.topicLeader"></label><label>承担公司<input v-model="projectDraft.undertakingCompany"></label><label>技术方向<input v-model="projectDraft.technicalDirection"></label><h3 class="span-2 form-section-title">补充资料</h3><label v-for="field in extraProjectFields" :key="field.key">{{field.label}}<input v-model="projectDraft[field.key]" :type="'date' in field ? 'date':'text'" :max="'date' in field && !('planned' in field) ? today:undefined"></label><label>是否属于卡脖子<select v-model="projectDraft.chokePoint"><option value="">尚未确认</option><option>是</option><option>否</option></select></label><label>是否属于点大面广<select v-model="projectDraft.broadImpact"><option value="">尚未确认</option><option>是</option><option>否</option></select></label><label class="span-2">项目简介<textarea v-model="projectDraft.introduction" rows="4"></textarea></label><label class="span-2">智芯研究内容<textarea v-model="projectDraft.researchContent" rows="4"></textarea></label><label>项目管理专业机构<input v-model="projectDraft.managementAgency"></label><label>是否有国网配套<select v-model="projectDraft.hasMatching"><option value="">待确认</option><option>是</option><option>否</option></select></label></div><p v-if="projectEditorError" class="form-error editor-error" role="alert">{{ projectEditorError }}</p><footer class="modal-actions"><button type="button" @click="projectEditorOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
    <div v-if="recordEditor" class="modal-backdrop" @mousedown.self="recordEditor = null"><form class="modal" @submit.prevent="saveRecord"><header><div><p class="eyebrow">业务记录</p><h2>{{ recordEditor.id ? '编辑' : '新增' }}{{ recordEditor.resource === 'milestones' ? '里程碑' : recordEditor.resource === 'requirements' ? '要求' : recordEditor.resource === 'actuals' ? '实际情况' : '状态与动作' }}</h2></div><button type="button" class="close-button" @click="recordEditor = null">×</button></header>
      <div v-if="recordEditor.resource === 'milestones'" class="form-grid"><label class="span-2">里程碑名称<input v-model="recordDraft.name" :readonly="!!recordEditor.id && isDefaultNode(String(recordDraft.name))" required></label><label v-if="recordDraft.name !== '验收'">计划日期<input v-model="recordDraft.plannedDate" type="date"></label><label>实际完成日期<input v-model="recordDraft.actualCompletionDate" type="date" :max="today" :required="recordDraft.status === '已完成'" @change="recordDraft.actualCompletionDate && (recordDraft.status = '已完成')"></label><label>节点状态<input :value="recordDraft.actualCompletionDate?'已完成':'未完成'" readonly></label><label>排序号<input v-model.number="recordDraft.sortOrder" type="number" min="0"></label><label class="span-2">说明<textarea v-model="recordDraft.description"></textarea></label></div>
      <div v-else-if="recordEditor.resource === 'requirements'" class="form-grid"><label>关联里程碑<select v-model="recordDraft.milestoneId" @change="useMilestoneDate"><option value="">不关联</option><option v-for="x in sortedMilestones()" :key="x.id" :value="x.id">{{ x.name }}</option></select><small>关联后自动带入计划日期，也可单独调整。</small></label><label>目标日期<input v-model="recordDraft.targetDate" type="date" required></label><label>指标大类<select v-model="recordDraft.metricCategory"><option>成果</option></select></label><label v-if="recordDraft.metricCategory === '经费'">经费来源<select v-model="recordDraft.fundingSource" required><option v-for="source in fundingSources" :value="source.value" :key="source.value">{{ source.label }}</option></select><small>执行记录采用我司承担口径。</small></label><label v-if="recordDraft.metricCategory === '成果'">成果类别<input v-model="recordDraft.outcomeCategory" list="outcome-categories" required><datalist id="outcome-categories"><option v-for="x in outcomeCategories" :key="x" :value="x"/></datalist></label><template v-if="recordDraft.metricCategory === '成果'"><label>指标名称<input v-model="recordDraft.outcomeName" list="outcome-names" required maxlength="120"></label><label>单位<input v-model="recordDraft.unit" required maxlength="16"></label></template><label>目标值{{ recordDraft.metricCategory === '经费' ? '（万元）' : '（' + recordDraft.unit + '）' }}<input v-model.number="recordDraft.targetValue" type="number" min="0" :step="0.000001" required></label><details class="span-2 record-advanced"><summary>高级设置：达标条件（{{ recordDraft.comparison }}）</summary><label>比较方式<select v-model="recordDraft.comparison"><option>大于等于</option><option>小于等于</option><option>等于</option></select></label><small>默认实际达到目标即达标；经费上限可选择“小于等于”。</small></details><label class="span-2">说明<textarea v-model="recordDraft.description"></textarea></label></div>
      <div v-else-if="recordEditor.resource === 'actuals'" class="form-grid"><label>发生日期<input v-model="recordDraft.occurredDate" type="date" required></label><label>指标大类<select v-model="recordDraft.metricCategory"><option>成果</option></select></label><label v-if="recordDraft.metricCategory === '经费'">经费来源<select v-model="recordDraft.fundingSource" required><option v-for="source in fundingSources" :value="source.value" :key="source.value">{{ source.label }}</option></select></label><label v-if="recordDraft.metricCategory === '成果'">成果类别<input v-model="recordDraft.outcomeCategory" list="outcome-categories" required><datalist id="outcome-categories"><option v-for="x in outcomeCategories" :key="x" :value="x"/></datalist></label><template v-if="recordDraft.metricCategory === '成果'"><label>指标名称<input v-model="recordDraft.outcomeName" list="outcome-names" required maxlength="120" @change="useOutcomeUnit"></label><label>单位<input v-model="recordDraft.unit" required maxlength="16"></label></template><label>{{ recordDraft.metricCategory === '经费' ? '累计执行（万元）' : '本次新增完成值（' + recordDraft.unit + '）' }}<input v-model.number="recordDraft.actualValue" type="number" min="0" :step="0.000001" required></label><label class="span-2">内容说明<textarea v-model="recordDraft.description" required></textarea></label><label>数据来源<input v-model="recordDraft.dataSource"></label><label>凭证或引用<input v-model="recordDraft.reference"></label></div>
      <div v-else class="form-grid"><label>记录时间<input v-model="recordDraft.recordedAt" type="datetime-local" required></label><label>风险等级<select v-model="recordDraft.riskLevel"><option v-for="x in riskLevels" :key="x">{{ x }}</option></select></label><label class="checkbox"><input v-model="recordDraft.needsAttention" type="checkbox">需要关注</label><label class="span-2">当前情况<textarea v-model="recordDraft.currentSituation" required></textarea></label><label v-if="recordDraft.riskLevel !== '无风险' || recordDraft.needsAttention">风险解决日期<input v-model="recordDraft.riskClosedDate" type="date"></label><label class="span-2">风险说明<textarea v-model="recordDraft.riskDescription"></textarea></label><label class="span-2">已采取动作<textarea v-model="recordDraft.actionsTaken"></textarea></label><label class="span-2">动作结果<textarea v-model="recordDraft.actionResult"></textarea></label><label class="span-2">下一步计划<textarea v-model="recordDraft.nextPlan"></textarea></label></div>
      <datalist id="outcome-names"><option v-for="goal in outcomeGoals" :key="goal.id" :value="goal.outcomeName">{{ goal.outcomeCategory }}（{{ goal.unit }}）</option></datalist><footer class="modal-actions"><button type="button" @click="recordEditor = null">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
    <ProgressUpdate v-if="progressUpdateOpen && (quickDetail || detail)" :detail="(quickDetail || detail)!" :today="today" :expand-nodes="expandNodes" @close="progressUpdateOpen = false; quickDetail = null" @saved="progressSaved" />
    <div v-if="profileOpen" class="modal-backdrop" @mousedown.self="profileOpen = false"><section class="modal small-modal"><header><div><p class="eyebrow">账户信息</p><h2>用户配置</h2></div><button type="button" class="close-button" @click="profileOpen = false">×</button></header><div class="profile-form"><label>用户名<input :value="user.username" readonly></label><label>姓名<input :value="user.name" readonly></label><label>角色<input :value="user.role === 'admin' ? '管理员' : '普通用户'" readonly></label><p class="muted">账户资料由系统管理员维护。如需修改，请联系管理员。</p></div><footer class="modal-actions"><button class="primary" type="button" @click="profileOpen = false">完成</button></footer></section></div>
    <div v-if="passwordOpen" class="modal-backdrop" @mousedown.self="passwordOpen = false"><form class="modal small-modal" @submit.prevent="changePassword"><header><div><p class="eyebrow">账户安全</p><h2>修改密码</h2></div><button type="button" class="close-button" @click="passwordOpen = false">×</button></header><div class="form-grid password-form"><label class="span-2">当前密码<input v-model="passwordForm.currentPassword" type="password" autocomplete="current-password" required></label><label>新密码<input v-model="passwordForm.newPassword" type="password" autocomplete="new-password" minlength="8" required></label><label>确认新密码<input v-model="passwordForm.confirmPassword" type="password" autocomplete="new-password" minlength="8" required></label><p v-if="passwordError" class="form-error span-2">{{ passwordError }}</p></div><footer class="modal-actions"><button type="button" @click="passwordOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存并退出' }}</button></footer></form></div>
    <section v-if="systemConfigOpen" class="config-overlay"><div class="config-sheet"><div class="page-heading"><div><p class="eyebrow">ADMINISTRATION</p><h1>系统管理</h1><p>管理系统用户和项目基础字典。</p></div><button class="secondary" @click="goLedger">返回项目台账</button></div><div class="config-tabs"><button :class="{ active: configSection === 'users' }" @click="configSection = 'users'">用户管理</button><button :class="{ active: configSection === 'dictionaries' }" @click="configSection = 'dictionaries'">基础字典</button></div><section v-if="configSection === 'users'" class="config-panel"><div class="panel-title"><div><h3>系统用户</h3><p>新增账号、停用账号或为用户重置密码。</p></div><button class="primary" @click="openUserEditor('create')">＋ 新增用户</button></div><div v-if="loading" class="state-panel compact">正在加载用户…</div><div v-else class="user-list"><div v-for="item in managedUsers" :key="item.id" class="user-row"><span class="user-avatar">{{ item.name.slice(0, 1) }}</span><span class="user-identity"><strong>{{ item.name }}</strong><small>{{ item.username }}</small></span><span class="role-label">{{ item.role === 'admin' ? '管理员' : '普通用户' }}</span><span class="badge" :class="item.status === '停用' ? 'danger' : 'success'">{{ item.status || '启用' }}</span><button class="reset-button" @click="openUserEditor('password', item)">重置密码</button><button class="status-button" :class="{ stopped: item.status === '启用' }" @click="toggleUser(item)">{{ item.status === '停用' ? '启用' : '停用' }}</button></div></div></section><section v-else class="config-panel"><div class="panel-title"><div><h3>基础字典</h3><p>每行一个选项，保存后会同步到项目表单。</p></div></div><div class="dictionary-grid"><fieldset><legend>导入角色（未选表示待确认）</legend><label class="checkbox"><input v-model="configRules.importRoles" type="checkbox" value="admin">管理员可导入</label><label class="checkbox"><input v-model="configRules.importRoles" type="checkbox" value="user">普通用户可导入</label></fieldset><label>删除关联策略<select v-model="configRules.deletePolicy"><option value="">待确认，暂不执行删除</option><option value="cascade">删除关联业务记录，永久保留审计</option></select></label><label><span>里程碑状态</span><textarea v-model="configDraft.milestoneStatuses" rows="5"></textarea></label><label><span>成果类别</span><textarea v-model="configDraft.outcomeCategories" rows="5"></textarea></label></div><div class="config-foot"><span class="muted">请用逗号或换行分隔选项。</span><button class="primary" :disabled="saving" @click="saveConfig">{{ saving ? '保存中…' : '保存字典配置' }}</button></div></section></div></section>
    <div v-if="userEditorOpen" class="modal-backdrop" @mousedown.self="userEditorOpen = false"><form class="modal small-modal" @submit.prevent="saveUser"><header><div><p class="eyebrow">系统用户</p><h2>{{ userEditorMode === 'create' ? '新增用户' : '重置用户密码' }}</h2></div><button type="button" class="close-button" @click="userEditorOpen = false">×</button></header><div class="form-grid"><template v-if="userEditorMode === 'create'"><label>登录账号<input v-model="userDraft.username" autocomplete="off" required></label><label>姓名<input v-model="userDraft.name" required></label><label>角色<select v-model="userDraft.role"><option value="user">普通用户</option><option value="admin">管理员</option></select></label><label>状态<select v-model="userDraft.status"><option>启用</option><option>停用</option></select></label></template><label class="span-2">{{ userEditorMode === 'create' ? '初始密码' : '新密码' }}<input v-model="userDraft.password" type="password" minlength="8" autocomplete="new-password" required><small>密码至少 8 位。</small></label></div><footer class="modal-actions"><button type="button" @click="userEditorOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
  </div>
</template>

<style scoped>
.form-section-title { font-size: 14px; padding-top: 14px; margin: 4px 0 0; border-top: 1px solid #e3e8e7; }
.editor-error { padding: 0 var(--modal-gutter, 24px); }
.ledger-actions { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.project-name-link { border: 0; background: transparent; color: #17675e; padding: 0; text-align: left; font-weight: 600; white-space: normal; overflow-wrap: anywhere; }
.row-actions { display: flex; align-items: center; gap: 5px; flex-wrap: wrap; }
.row-actions button { padding: 6px 8px; font-size: 12px; }
.ledger-progress summary { cursor: pointer; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.ledger-progress p { white-space: pre-wrap; overflow-wrap: anywhere; }
.mobile-project-heading { display: flex; align-items: flex-start; gap: 12px; justify-content: space-between; }
.mobile-project-heading .badge { flex-shrink: 0; }
.mobile-progress { white-space: pre-wrap; overflow-wrap: anywhere; }
.ledger-surface .desktop-ledger th:nth-child(2), .ledger-surface .desktop-ledger td:nth-child(2) { position: sticky; left: 0; background: #fff; z-index: 2; }
.ledger-surface .desktop-ledger th:last-child, .ledger-surface .desktop-ledger td:last-child { position: sticky; right: 0; background: #fff; z-index: 2; box-shadow: -5px 0 8px #203b3a08; }
.ledger-surface .desktop-ledger th:nth-child(2), .ledger-surface .desktop-ledger th:last-child { z-index: 4; background: #f8fafa; }
.ledger-surface .desktop-ledger td .project-name-link { display: block; max-width: 100%; white-space: normal; line-height: 1.4; }
.ledger-surface .desktop-ledger td:has(.ledger-progress[open]) { height: auto; white-space: normal; }
@media (max-width: 800px) {
  .page-shell:has(.ledger-surface) { height: auto; min-height: calc(100dvh - 110px); overflow: visible; }
  .ledger-surface .desktop-ledger { display: none; }
  .ledger-surface > .mobile-projects { display: grid; overflow: visible; }
  .project-card dl { display: block; }
  .project-card .row-actions { justify-content: flex-start; margin-top: 12px; }
  .project-card .mobile-progress { display: block; overflow: visible; }
}
.funding-source-switch { max-width: 1280px; margin: 12px auto; padding: 0 18px; }
.funding-source-switch label { max-width: 320px; }
.login-page {
  min-height: 100vh;
  min-height: 100dvh;
  padding: 32px 20px;
  background: radial-gradient(ellipse at 50% 0%, #e2efeb, transparent 65%), #f5f7f8 !important;
}
.login-panel {
  width: min(400px, 100%);
  padding: 36px;
  border: 1px solid #e0e8e6;
  border-radius: 16px;
  background: #fff;
  box-shadow: 0 16px 48px #233e3510;
}
.login-heading { text-align: center; margin-bottom: 30px; }
.login-heading .brand-mark { margin: 0 auto 18px; width: 44px; height: 44px; border-radius: 12px; background: #167c72; color: #fff; font-size: 20px; }
.login-heading h1 { margin: 0; color: #203b3a; font-size: 23px; letter-spacing: .02em; }
.login-heading p { margin: 10px 0 0; color: #83918e; font-size: 14px; }
.login-panel label { margin: 0 0 20px; gap: 8px; font-size: 13px; }
.login-panel input { min-height: 46px; border-radius: 8px; padding: 11px 13px; background: #fbfcfc; }
.login-panel input::placeholder { color: #a0aba8; }
.login-panel input:focus { background: #fff; border-color: #167c72; box-shadow: 0 0 0 3px #167c7214; }
.login-panel .full { min-height: 46px; margin-top: 4px; border-radius: 8px; font-size: 15px; }
.account-trigger { text-align: left; }
.account-trigger strong, .account-trigger small { display: block; }
.config-overlay { position: static; padding: 28px clamp(18px, 4vw, 64px) !important; }
@media (max-width: 800px) {
  .app-shell > .topbar { display: flex !important; height: auto; min-height: 60px; flex-wrap: wrap; gap: 10px; padding: 12px 16px; }
  .topbar .top-brand { display: flex; min-width: 0; flex: 1; gap: 8px; }
  .topbar .top-brand .brand-mark { flex-shrink: 0; }
  .topbar .top-brand strong { display: block; font-size: 13px; white-space: normal; }
  .topbar .top-brand small { font-size: 9px; }
  .topbar .account-trigger > span:nth-child(2) { display: none; }
  .topbar .account { width: auto; margin-left: auto; }
  .topbar nav { display: flex; order: 3; width: 100%; }
  .topbar nav button { flex: 1; padding: 10px; }
  .login-panel { padding: 30px 24px; }
}
</style>
