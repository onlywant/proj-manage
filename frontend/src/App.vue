<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { ApiError, api, setAccessToken, setSessionExpiredHandler } from './api'
import ProjectTimeline from './ProjectTimeline.vue'
import FundingPanel from './FundingPanel.vue'
import LedgerImport from './LedgerImport.vue'
import { daysBetween, milestoneState, milestoneSummary, projectPeriod } from './progress'
import type { Actual, LedgerFilterOptions, DictionaryData, Evaluation, Milestone, MilestoneStatus, Project, ProjectDetail, ProjectFilters, ProjectSummary, Requirement, RiskLevel, StatusRecord, User } from './types'

type DetailTab = 'overview' | 'basic' | 'milestones' | 'requirements' | 'actuals' | 'statuses'
type RecordResource = 'milestones' | 'requirements' | 'actuals' | 'statuses'
const localNow = new Date()
const today = `${localNow.getFullYear()}-${String(localNow.getMonth() + 1).padStart(2, '0')}-${String(localNow.getDate()).padStart(2, '0')}`
const savedUser = localStorage.getItem('ledger-user')
const user = ref<User | null>(savedUser && localStorage.getItem('ledger-token') ? JSON.parse(savedUser) : null)
const loginForm = reactive({ username: '', password: '' })
const authError = ref(''), pageError = ref(''), notice = ref('')
const loading = ref(false), loadingMore = ref(false), saving = ref(false), filtersExpanded = ref(false)
const accountMenuOpen = ref(false), profileOpen = ref(false), passwordOpen = ref(false)
let navigationVersion = 0
const systemConfigOpen = ref(false), configSection = ref<'users' | 'dictionaries'>('users')
const managedUsers = ref<User[]>([]), userEditorOpen = ref(false), userEditorMode = ref<'create' | 'password'>('create')
const userDraft = reactive<Partial<User>>({ username: '', name: '', role: 'user', status: '启用', password: '' })
const configDraft = reactive<{ [K in keyof DictionaryData]: string | string[] }>({ milestoneStatuses: [], outcomeCategories: [] })
const passwordForm = reactive({ currentPassword: '', newPassword: '', confirmPassword: '' })
const passwordError = ref('')
const projects = ref<ProjectSummary[]>([]), total = ref(0)
const dictionaries = ref<DictionaryData>({})
const detail = ref<ProjectDetail | null>(null), detailTab = ref<DetailTab>('overview'), asOfDate = ref(today)
const projectEditorOpen = ref(false), projectEditorMode = ref<'create' | 'edit'>('create')
const renameOpen = ref(false), renameValue = ref('')
const recordEditor = ref<{ resource: RecordResource; id?: number } | null>(null)
const defaultFilters = (): ProjectFilters => ({ keyword: '', projectClassification: '', projectType: '', supervisingUnit: '', projectSource: '', projectStatus: '', responsibleDepartment: '', projectManager: '', projectYear: '', undertakingRole: '', undertakingCompany: '', technicalDirection: '', hasMatching: '', healthStatus: '', plannedStartFrom: '', plannedEndTo: '', archived: '', sortBy: 'latestStatusAt', sortOrder: 'desc', page: 1, pageSize: 100 })
const filters = reactive<ProjectFilters>(defaultFilters())
const filterOptions = ref<LedgerFilterOptions>({"projectClassification":[],"projectType":[],"supervisingUnit":[],"projectSource":[],"projectStatus":[],"responsibleDepartment":[],"projectManager":[],"projectYear":[],"undertakingRole":[],"undertakingCompany":[],"technicalDirection":[],"hasMatching":[],"healthStatus":[]})
const ledgerFilterFields: {key: keyof LedgerFilterOptions; label: string}[] = [{"key":"projectClassification","label":"项目分类"},{"key":"projectType","label":"项目类型"},{"key":"supervisingUnit","label":"主管部门"},{"key":"projectSource","label":"所属专项"},{"key":"projectStatus","label":"项目状态"},{"key":"responsibleDepartment","label":"承担部门"},{"key":"projectManager","label":"公司内项目负责人"},{"key":"projectYear","label":"项目年份"},{"key":"undertakingRole","label":"本单位角色"},{"key":"undertakingCompany","label":"承担公司"},{"key":"technicalDirection","label":"技术方向"},{"key":"hasMatching","label":"是否有国网配套"},{"key":"healthStatus","label":"健康状态"}]
function projectKey(p: Pick<Project, 'projectName' | 'successDate'>) { return JSON.stringify([p.projectName,p.successDate]) }
const selectedProjects = ref(new Set<string>())
const ledgerColumns = [
  { label: '选择', width: 42, min: 42 }, { label: '项目', width: 230, min: 120 },
  { label: '状态 / 类型', width: 140, min: 90 }, { label: '分类 / 主管部门', width: 175, min: 100 },
  { label: '承担部门', width: 120, min: 80 }, { label: '健康状态', width: 100, min: 80 },
  { label: '我司经费', width: 126, min: 90 }, { label: '近期节点', width: 140, min: 90 },
  { label: '时间进度', width: 100, min: 90 }, { label: '经费执行率', width: 130, min: 100 },
  { label: '成果目标', width: 110, min: 90 }, { label: '最近更新', width: 120, min: 100 },
]
const ledgerWidthStorageKey = 'ledger-column-widths-v1'
function savedLedgerWidths(): number[] {
  try {
    const saved = JSON.parse(localStorage.getItem(ledgerWidthStorageKey) || '[]')
    return ledgerColumns.map((column, index) => Number.isFinite(saved[index]) && saved[index] >= column.min && saved[index] <= 800 ? saved[index] : column.width)
  } catch { return ledgerColumns.map(column => column.width) }
}
const ledgerWidths = ref(savedLedgerWidths())
const ledgerTableWidth = computed(() => ledgerWidths.value.reduce((sum, width) => sum + width, 0))
let resizingColumn: { index: number; startX: number; startWidth: number; pointerId: number } | null = null
function startColumnResize(event: PointerEvent, index: number) {
  if (event.button !== 0) return
  event.preventDefault()
  resizingColumn = { index, startX: event.clientX, startWidth: ledgerWidths.value[index], pointerId: event.pointerId }
  document.body.classList.add('ledger-resizing')
  window.addEventListener('pointermove', moveColumnResize)
  window.addEventListener('pointerup', stopColumnResize)
  window.addEventListener('pointercancel', stopColumnResize)
}
function moveColumnResize(event: PointerEvent) {
  if (!resizingColumn || event.pointerId !== resizingColumn.pointerId) return
  const { index, startX, startWidth } = resizingColumn
  ledgerWidths.value[index] = Math.min(800, Math.max(ledgerColumns[index].min, startWidth + event.clientX - startX))
}
function stopColumnResize(event?: PointerEvent) {
  if (event && resizingColumn && event.pointerId !== resizingColumn.pointerId) return
  if (resizingColumn) saveLedgerWidths()
  resizingColumn = null
  document.body.classList.remove('ledger-resizing')
  window.removeEventListener('pointermove', moveColumnResize)
  window.removeEventListener('pointerup', stopColumnResize)
  window.removeEventListener('pointercancel', stopColumnResize)
}
function saveLedgerWidths() {
  try { localStorage.setItem(ledgerWidthStorageKey, JSON.stringify(ledgerWidths.value)) } catch { /* Keep resizing available when browser storage is unavailable. */ }
}
const exporting = ref(false), selectingAll = ref(false)
let selectionVersion = 0
let projectRequestVersion = 0
let appliedFilters = { ...filters }
const allPageSelected = computed(() => projects.value.length > 0 && projects.value.every(p => selectedProjects.value.has(projectKey(p))))
const somePageSelected = computed(() => projects.value.some(p => selectedProjects.value.has(projectKey(p))))
function clearSelection() { selectionVersion++; selectedProjects.value = new Set() }
function toggleProject(name: string) { selectionVersion++; const next = new Set(selectedProjects.value); next.has(name) ? next.delete(name) : next.add(name); selectedProjects.value = next }
function togglePage() { selectionVersion++; const next = new Set(selectedProjects.value); projects.value.forEach(p => allPageSelected.value ? next.delete(projectKey(p)) : next.add(projectKey(p))); selectedProjects.value = next }
async function selectAllFiltered() {
  const version = ++selectionVersion; selectingAll.value = true; pageError.value = ''
  try { const names = await api.projectNames(appliedFilters); if (version === selectionVersion) selectedProjects.value = new Set(names.map(projectKey)) } catch (e) { if (version === selectionVersion) pageError.value = errorMessage(e) } finally { selectingAll.value = false }
}
async function exportSelected() {
  if (exporting.value || !selectedProjects.value.size) return
  exporting.value = true; pageError.value = ''; const session = navigationVersion
  try {
    const result = await api.exportProjects([...selectedProjects.value].map(key => { const [projectName,successDate] = JSON.parse(key); return {projectName,successDate} })); if (session !== navigationVersion) return
    const url = URL.createObjectURL(result.blob); const link = document.createElement('a'); link.href = url; link.download = result.filename; document.body.appendChild(link); link.click(); link.remove(); window.setTimeout(() => URL.revokeObjectURL(url), 1000); flash('项目台账已生成，已开始下载')
  } catch (e) { if (session === navigationVersion) pageError.value = errorMessage(e) } finally { exporting.value = false }
}
const blankProject = (): Partial<Project> => ({ projectName: '', projectYear: new Date().getFullYear(), totalFunding: "", companyTotalFunding: "", healthStatus: "正常", archived: false })
const projectDraft = reactive<Partial<Project>>(blankProject())
const recordDraft = reactive<Partial<Milestone & Requirement & Actual & StatusRecord> & Record<string, string | number | boolean | undefined>>({})
const tabs: Array<{ key: DetailTab; label: string }> = [{ key: 'overview', label: '项目总览' }, { key: 'milestones', label: '计划与节点' }, { key: 'requirements', label: '经费与成果' }, { key: 'statuses', label: '项目动态' }, { key: 'basic', label: '基本信息' }]
const milestoneStatuses: MilestoneStatus[] = ['未开始', '进行中', '已完成', '已延期', '已取消']
const riskLevels: RiskLevel[] = ['无风险', '低', '中', '高']
const outcomeCategories = computed(() => dictionaries.value.outcomeCategories || ['论文', '专利', '报告', '标准', '系统', '其他'])
const activeFilterCount = computed(() => Object.entries(filters).filter(([key, value]) => !['page', 'pageSize', 'sortBy', 'sortOrder'].includes(key) && value !== '').length)
const latestStatus = computed(() => [...(detail.value?.statuses || [])].filter(item => item.recordedAt.slice(0, 10) <= asOfDate.value).sort((a, b) => b.recordedAt.localeCompare(a.recordedAt))[0])
function evaluationFor(category: '经费' | '成果', outcomeCategory = '', fundingSource = ''): Evaluation | undefined {
  const current = detail.value?.evaluations?.find(item => item.metricCategory === category && (category === '经费' ? item.fundingSource === fundingSource : item.outcomeCategory === outcomeCategory))
  if (current?.hasRequirement) return current
  const next = [...(detail.value?.requirements || [])].filter(item => item.metricCategory === category && (category === '经费' ? item.fundingSource === fundingSource : item.outcomeCategory === outcomeCategory) && item.targetDate > asOfDate.value).sort((a, b) => a.targetDate.localeCompare(b.targetDate))[0]
  if (!next) return current
  const actual = current?.actualValue ?? (detail.value?.actuals || []).filter(item => item.metricCategory === category && (category === '经费' ? item.fundingSource === fundingSource : item.outcomeCategory === outcomeCategory) && item.occurredDate <= asOfDate.value).reduce((sum, item) => sum + item.actualValue, 0)
  return { fundingSource: next.fundingSource, metricCode: next.metricCode, metricName: category === '经费' ? '经费执行' : '成果数量', metricCategory: category, outcomeCategory: next.outcomeCategory, requiredValue: next.targetValue, actualValue: actual, difference: actual - next.targetValue, completionRate: next.targetValue > 0 ? actual / next.targetValue : undefined, hasRequirement: true, targetDate: next.targetDate, calculationStrategy: next.calculationStrategy, pending: true }
}
const fundingSources = [{ value: 'national', label: '国拨' }, { value: 'self', label: '自筹' }, { value: 'matching', label: '国网配套' }]
const fundingEvaluations = computed(() => fundingSources.map(source => evaluationFor('经费', '', source.value)).filter((item): item is Evaluation => !!item))
function evaluationName(item: Evaluation) { return item.metricCategory === '经费' ? (fundingSources.find(source => source.value === item.fundingSource)?.label || '') + '经费' : item.outcomeCategory || item.metricName }
const outcomeEvaluations = computed(() => {
  const categories = new Set<string>()
  detail.value?.evaluations?.filter(item => item.metricCategory === '成果').forEach(item => categories.add(item.outcomeCategory || '其他'))
  detail.value?.requirements?.filter(item => item.metricCategory === '成果').forEach(item => categories.add(item.outcomeCategory || '其他'))
  return [...categories].map(category => evaluationFor('成果', category)).filter((item): item is Evaluation => !!item)
})
const progress = computed(() => milestoneSummary(detail.value?.milestones || [], asOfDate.value, today))
const delayedMilestones = computed(() => progress.value.delayed)
const upcomingMilestones = computed(() => sortedMilestones().filter(item => item.status !== '已取消' && milestoneState(item, asOfDate.value, today) !== '已完成' && item.plannedDate >= asOfDate.value).slice(0, 3))
const nextMilestone = computed(() => upcomingMilestones.value[0])
type AttentionItem = { key: string; title: string; text: string; action: string; milestone?: Milestone; evaluation?: Evaluation }
const attentionItems = computed<AttentionItem[]>(() => {
  const items: AttentionItem[] = delayedMilestones.value.map(item => ({ key: 'node-' + item.id, title: item.name, text: item.plannedDate < asOfDate.value ? '计划 ' + item.plannedDate + '，已延期 ' + daysBetween(item.plannedDate, asOfDate.value) + ' 天' : '计划 ' + item.plannedDate + '，已标记延期', action: '更新节点', milestone: item }))
  for (const item of [...fundingEvaluations.value, ...outcomeEvaluations.value]) {
    if (!item?.hasRequirement || item.pending || item.met !== false) continue
    const difference = item.difference
    const gap = difference == null ? '尚未达标' : difference < 0 ? '尚差 ' + metric(-difference, item.metricCategory) : difference > 0 ? '超出目标 ' + metric(difference, item.metricCategory) : '未符合目标要求'
    items.push({ key: 'metric-' + item.metricCode + '-' + (item.fundingSource || item.outcomeCategory), title: evaluationName(item) + '目标未达标', text: '目标日期 ' + (item.targetDate || asOfDate.value) + ' · ' + gap, action: '查看目标', evaluation: item })
  }
  if (latestStatus.value && (latestStatus.value.needsAttention || ['中', '高'].includes(latestStatus.value.riskLevel))) items.push({ key: 'risk', title: latestStatus.value.riskLevel + '风险 · ' + (latestStatus.value.projectStage || '项目动态'), text: latestStatus.value.riskDescription || latestStatus.value.currentSituation || '最新状态标记为需要关注', action: '查看动态' })
  return items
})
const managementVerdict = computed(() => {
 const h = detail.value?.health
 if (h) return { label: h.status, tone: healthClass(h.status), text: h.reasons.join('；') || '当前未发现异常；健康状态依据已维护数据判断。' }
  if (asOfDate.value > today) return { label: '未来计划预览', tone: 'info', text: '展示所选日期的计划目标与已录入实际，不作未来风险判断。' }
  if (asOfDate.value < today) return { label: '历史数据回看', tone: 'info', text: '目标和实际按统计日期计算；节点历史状态不完整，暂不作整体进度判断。' }
  if (delayedMilestones.value.length || latestStatus.value?.riskLevel === '高') return { label: '需要关注', tone: 'danger', text: delayedMilestones.value.length ? delayedMilestones.value.length + ' 个节点延期，请优先跟进下方事项。' : '最新项目动态记录了高风险，请优先跟进。' }
  if (attentionItems.value.length) return { label: '需要关注', tone: 'warning', text: attentionItems.value.length + ' 项目标或风险事项需要跟进，具体差额和处理入口见下方。' }
  if (!detail.value || !projectPeriod(detail.value.project) || !progress.value.total || !latestStatus.value) return { label: '暂无法判断', tone: 'neutral', text: '请完善项目周期、有效里程碑和项目动态后，再判断整体推进情况。' }
  return { label: '暂无已知异常', tone: 'success', text: '截至 ' + asOfDate.value + '，未发现逾期未完成节点或已到期未达标目标。最近动态：' + latestStatus.value.recordedAt.slice(0, 10) + '。' }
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
function logout() { projectRequestVersion++; clearSelection(); navigationVersion++; accountMenuOpen.value = false; systemConfigOpen.value = false; profileOpen.value = false; passwordOpen.value = false; userEditorOpen.value = false; projectEditorOpen.value = false; renameOpen.value = false; recordEditor.value = null; pageError.value = ''; loginForm.password = ''; loading.value = false; setAccessToken(''); localStorage.removeItem('ledger-user'); user.value = null; detail.value = null; projects.value = []; total.value = 0; managedUsers.value = []; notice.value = ''; saving.value = false }
async function openSystemConfig() {
  if (user.value?.role !== 'admin') return
  navigationVersion++; accountMenuOpen.value = false; detail.value = null; systemConfigOpen.value = true; configSection.value = 'users'; loading.value = true; pageError.value = ''
  try {
    const [users, config] = await Promise.all([api.users(), api.config()]); managedUsers.value = users
    Object.assign(configDraft, config, { milestoneStatuses: config.milestoneStatuses?.length ? config.milestoneStatuses : [...milestoneStatuses], outcomeCategories: config.outcomeCategories?.length ? config.outcomeCategories : [...outcomeCategories.value] })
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
    const saved = await api.updateConfig(normalized); Object.assign(configDraft, saved); dictionaries.value = { ...dictionaries.value, ...saved }; flash('系统配置已保存')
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
onUnmounted(() => { setSessionExpiredHandler(); stopColumnResize() })
async function boot() { const dict = await Promise.allSettled([api.dictionaries()]); if (dict[0].status === 'fulfilled') dictionaries.value = dict[0].value; if (user.value) await loadProjects() }
async function loadProjects(queryFilters: ProjectFilters = filters) { const version = ++projectRequestVersion; const requestedFilters = { ...queryFilters, page: 1 }; loading.value = true; loadingMore.value = false; pageError.value = ''; try { const [result, options] = await Promise.all([api.projects(requestedFilters), api.filterOptions()]); if (version !== projectRequestVersion) return; filterOptions.value = options; appliedFilters = requestedFilters; projects.value = result.items || []; total.value = result.total || 0; filters.page = 1 } catch (e) { if (version === projectRequestVersion) pageError.value = errorMessage(e) } finally { if (version === projectRequestVersion) loading.value = false } }
async function loadMoreProjects() { if (loading.value || loadingMore.value || projects.value.length >= total.value) return; const version = projectRequestVersion; const nextPage = filters.page + 1; loadingMore.value = true; try { const result = await api.projects({ ...appliedFilters, page: nextPage }); if (version !== projectRequestVersion) return; projects.value.push(...result.items); filters.page = nextPage; total.value = result.total } catch (e) { if (version === projectRequestVersion) pageError.value = errorMessage(e) } finally { if (version === projectRequestVersion) loadingMore.value = false } }
function onLedgerScroll(event: Event) { const el = event.target as HTMLElement; if (el.scrollTop + el.clientHeight >= el.scrollHeight - 180) loadMoreProjects() }
function applyFilters() { const scope = (value: ProjectFilters) => JSON.stringify(Object.entries(value).filter(([key]) => !['page', 'pageSize', 'sortBy', 'sortOrder'].includes(key))); if (scope(filters) !== scope(appliedFilters)) clearSelection(); filters.page = 1; loadProjects() }
function resetFilters() { clearSelection(); Object.assign(filters, defaultFilters()); loadProjects() }
async function openProject(name: string, successDate: string) {
  closeSystemConfig()
  const requestVersion = navigationVersion
  loading.value = true
  try {
    const result = await api.projectDetail(name, asOfDate.value, successDate)
    if (requestVersion !== navigationVersion) return
    detail.value = result; detailTab.value = 'overview'; window.scrollTo({ top: 0 })
  } catch (e) { if (requestVersion === navigationVersion) pageError.value = errorMessage(e) }
  finally { if (requestVersion === navigationVersion) loading.value = false }
}
async function refreshDetail() { if (detail.value) detail.value = await api.projectDetail(detail.value.project.projectName, asOfDate.value, detail.value.project.successDate!) }
async function changeAsOfDate() { if (!detail.value) return; loading.value = true; try { detail.value = await api.projectDetail(detail.value.project.projectName, asOfDate.value, detail.value.project.successDate!) } catch (e) { pageError.value = errorMessage(e) } finally { loading.value = false } }
function openProjectEditor(mode: 'create' | 'edit') { projectEditorMode.value = mode; for (const key of Object.keys(projectDraft)) delete projectDraft[key as keyof Project]; Object.assign(projectDraft, blankProject(), mode === 'edit' ? detail.value?.project : {}); projectEditorOpen.value = true }
function openRename() { if (!detail.value) return; renameValue.value = detail.value.project.projectName; renameOpen.value = true }
async function renameProject() {
  if (!detail.value || !renameValue.value.trim() || renameValue.value.trim() === detail.value.project.projectName) return
  saving.value = true
  try {
    const saved = await api.renameProject(detail.value.project.projectName, detail.value.project.successDate!, renameValue.value.trim(), detail.value.project.version)
    renameOpen.value = false
    flash('项目名称已更新')
    await openProject(saved.projectName,saved.successDate!)
  } catch (e) { pageError.value = errorMessage(e) } finally { saving.value = false }
}
async function saveProject() { if (!projectDraft.projectName?.trim()) return; saving.value = true; try { const payload = { ...projectDraft, projectName: projectDraft.projectName.trim() }; const saved = projectEditorMode.value === 'create' ? await api.createProject(payload) : await api.updateProject(payload as Project,detail.value!.project.successDate!); projectEditorOpen.value = false; flash(projectEditorMode.value === 'create' ? '项目已创建' : '基本信息已保存'); await openProject(saved.projectName,saved.successDate!) } catch (e) { pageError.value = errorMessage(e) } finally { saving.value = false } }
function resourceForTab(tab: DetailTab): RecordResource { return tab === 'milestones' ? 'milestones' : tab === 'requirements' ? 'requirements' : tab === 'actuals' ? 'actuals' : 'statuses' }
function openRecordEditor(resource: RecordResource, record?: Milestone | Requirement | Actual | StatusRecord) { recordEditor.value = { resource, id: record?.id }; Object.keys(recordDraft).forEach(key => delete recordDraft[key]); const defaults: Record<RecordResource, Record<string, string | number | boolean>> = { milestones: { name: '', plannedDate: today, actualCompletionDate: '', status: '未开始', sortOrder: (detail.value?.milestones.length || 0) + 1, description: '' }, requirements: { targetDate: today, metricCategory: '经费', metricCode: 'funding', fundingSource: 'national', outcomeCategory: '', targetValue: 0, targetMode: '累计目标', comparison: '大于等于', calculationStrategy: 'LATEST_CUMULATIVE_TARGET', description: '' }, actuals: { occurredDate: today, metricCategory: '经费', metricCode: 'funding', fundingSource: 'national', outcomeCategory: '', actualValue: 0, description: '', dataSource: '', reference: '' }, statuses: { recordedAt: `${today}T09:00`, projectStage: latestStatus.value?.projectStage || '', riskLevel: '无风险', needsAttention: false, currentSituation: '', riskDescription: '', actionsTaken: '', actionResult: '', nextPlan: '' } }; Object.assign(recordDraft, defaults[resource], record || {}); }
function useMilestoneDate() { const milestone = detail.value?.milestones.find(item => item.id === Number(recordDraft.milestoneId)); if (milestone) recordDraft.targetDate = milestone.plannedDate }
function recordPayload(resource: RecordResource) { const value: Record<string, string | number | boolean | undefined> = { ...recordDraft, projectName: detail.value?.project.projectName, successDate: detail.value?.project.successDate }; if (resource === 'requirements' || resource === 'actuals') { const funding = value.metricCategory === '经费'; value.metricCode = funding ? 'FUNDING' : `OUTCOME_${String(value.outcomeCategory || 'OTHER').toUpperCase()}`; value.outcomeCategory = funding ? '' : value.outcomeCategory } return value }
async function saveRecord() { if (!recordEditor.value) return; saving.value = true; try { const { resource, id } = recordEditor.value; if (id) await api.updateRecord(resource, id, recordPayload(resource)); else await api.createRecord(resource, recordPayload(resource)); recordEditor.value = null; await refreshDetail(); flash(id ? '记录已更新' : '记录已新增') } catch (e) { pageError.value = errorMessage(e) } finally { saving.value = false } }
async function removeRecord(resource: RecordResource, id: number) { if (!window.confirm('确认删除这条记录？')) return; try { await api.deleteRecord(resource, id); await refreshDetail(); flash('记录已删除') } catch (e) { pageError.value = errorMessage(e) } }
function sortedMilestones() { return [...(detail.value?.milestones || [])].sort((a, b) => a.plannedDate.localeCompare(b.plannedDate) || a.sortOrder - b.sortOrder) }
function formatDate(value?: string) { return value ? value.slice(0, 10) : '未设置' }
function formatTime(value?: string) { return value ? value.replace('T', ' ').slice(0, 16) : '未记录' }
function money(value?: string | number) { return value == null || value === '' ? '未填写' : String(value) }
function metric(value: number | undefined, category: string) { return value == null ? '—' : category === '经费' ? money(value) : `${value} 项` }
function percent(rate?: number) { return rate == null ? '—' : `${(rate * 100).toFixed(rate >= 1 ? 0 : 1)}%` }
function barWidth(rate?: number) { return `${Math.max(0, Math.min(100, (rate || 0) * 100))}%` }
function healthClass(value?: string) { return value === '有问题' ? 'danger' : value === '有风险' ? 'warning' : 'success' }
function riskClass(value?: string) { return value === '高' ? 'danger' : value === '中' ? 'warning' : value === '低' ? 'info' : 'success' }
function milestoneClass(value?: string) { return value === '已延期' ? 'danger' : value === '已完成' ? 'success' : value === '进行中' ? 'info' : value === '已取消' ? 'muted' : 'neutral' }
function evalClass(item?: Evaluation) { return !item?.hasRequirement ? 'neutral' : item.pending ? 'info' : item.met ? 'success' : 'danger' }
function evalLabel(item?: Evaluation) { return !item?.hasRequirement ? '待设置' : item.pending ? '尚未到期' : item.met ? '已达标' : '未达标' }
onMounted(() => { if (user.value) boot().catch(e => pageError.value = errorMessage(e)) })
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
    <header class="topbar"><button class="brand top-brand" @click="closeSystemConfig(); detail = null"><span class="brand-mark">项</span><span><strong>全过程项目管理</strong><small>PROJECT CONTROL</small></span></button><nav><button :class="{ active: !systemConfigOpen }" @click="closeSystemConfig(); detail = null">项目台账</button><button v-if="user.role === 'admin'" :class="{ active: systemConfigOpen }" @click="openSystemConfig">系统配置</button></nav><div class="account" @click.stop><button type="button" class="account-trigger" title="打开账户菜单" aria-label="账户菜单" :aria-expanded="accountMenuOpen" aria-controls="account-menu" @click="accountMenuOpen = !accountMenuOpen" @keydown.esc="accountMenuOpen = false"><span class="avatar">{{ user.name.slice(0, 1) }}</span><span><strong>{{ user.name }}</strong><small>{{ user.role === 'admin' ? '管理员' : '普通用户' }}</small></span><span class="account-chevron">⌄</span></button><div v-if="accountMenuOpen" id="account-menu" class="account-menu" @keydown.esc="accountMenuOpen = false"><button @click="accountMenuOpen = false; profileOpen = true">用户配置</button><button v-if="user.role === 'admin'" @click="openSystemConfig">系统配置</button><button @click="openPassword">修改密码</button><button class="logout-action" @click="logout">退出登录</button></div></div></header>
    <div v-if="notice" class="toast success-toast">{{ notice }}</div><div v-if="pageError" class="toast error-toast">{{ pageError }}<button @click="pageError = ''">×</button></div>

    <section v-if="!detail && !systemConfigOpen" class="page-shell">
      <div class="page-heading"><h1>项目台账</h1><div class="ledger-actions"><LedgerImport v-if="user.role === 'admin'" @imported="clearSelection(); loadProjects()"/><button class="primary command compact-command" @click="openProjectEditor('create')">＋ 新增项目</button></div></div>
      <section class="filter-panel"><div class="filter-grid ledger-filter-grid" :class="{ expanded: filtersExpanded }"><label class="search"><span>项目名称 / 编号 / WBS号</span><input v-model="filters.keyword" placeholder="搜索台账" @keyup.enter="applyFilters"></label><label v-for="(field, index) in ledgerFilterFields.slice(0, filtersExpanded ? ledgerFilterFields.length : 5)" :key="field.key" class="ledger-filter-field" :class="'filter-priority-' + index"><span>{{ field.label }}</span><select v-model="filters[field.key]"><option value="">全部</option><option v-for="value in filterOptions[field.key]" :key="value" :value="value">{{ value }}</option></select></label><template v-if="filtersExpanded"><label>开始时间不早于<input v-model="filters.plannedStartFrom" type="date"></label><label>结题时间不晚于<input v-model="filters.plannedEndTo" type="date"></label><label>归档状态<select v-model="filters.archived"><option value="">全部</option><option value="false">未归档</option><option value="true">已归档</option></select></label></template><div class="filter-actions"><select v-model="filters.sortBy" aria-label="排序方式" title="排序方式"><option value="latestStatusAt">最近更新</option><option value="projectName">项目名称</option><option value="projectYear">项目年份</option><option value="plannedEndDate">结题时间</option></select><button class="primary" @click="applyFilters">查询</button><button @click="resetFilters">清除筛选</button><button @click="filtersExpanded = !filtersExpanded">{{ filtersExpanded ? '收起' : '更多筛选' }} <b v-if="activeFilterCount">{{ activeFilterCount }}</b></button></div></div></section>
      <div class="export-toolbar"><span>已筛选出 {{ total }} 个项目 · 已选择 {{ selectedProjects.size }} 个</span><button :disabled="loading || selectingAll || !projects.length" @click="togglePage">{{ allPageSelected ? '取消已加载' : '全选已加载' }}</button><button :disabled="loading || selectingAll || !total" @click="selectAllFiltered">{{ selectingAll ? '正在选择…' : '选择全部筛选结果' }}</button><button :disabled="!selectedProjects.size" @click="clearSelection">清空选择</button><button class="primary" :disabled="loading || exporting || selectingAll || !selectedProjects.size" @click="exportSelected">{{ exporting ? '正在生成…' : '导出所选项目（' + selectedProjects.size + '）' }}</button></div>
      <section class="ledger-surface"><div v-if="loading" class="state-panel">正在加载项目台账…</div><div v-else-if="!projects.length" class="state-panel"><strong>没有符合条件的项目</strong><span>调整筛选条件，或创建第一个项目。</span></div><template v-else><div class="table-scroll desktop-ledger" @scroll.passive="onLedgerScroll"><table :style="{ width: ledgerTableWidth + 'px' }"><colgroup><col v-for="(width, index) in ledgerWidths" :key="index" :style="{ width: width + 'px' }"></colgroup><thead><tr><th v-for="(column, index) in ledgerColumns" :key="column.label"><input v-if="index === 0" type="checkbox" aria-label="选择已加载全部项目" :checked="allPageSelected" :indeterminate="somePageSelected && !allPageSelected" @change="togglePage"><template v-else>{{ column.label }}<span class="ledger-resize-handle" role="separator" :aria-label="'调整' + column.label + '列宽'" aria-orientation="vertical" :aria-valuenow="ledgerWidths[index]" :aria-valuemin="column.min" aria-valuemax="800" tabindex="0" @pointerdown.stop="startColumnResize($event, index)" @keydown.left.prevent="ledgerWidths[index] = Math.max(column.min, ledgerWidths[index] - 10); saveLedgerWidths()" @keydown.right.prevent="ledgerWidths[index] = Math.min(800, ledgerWidths[index] + 10); saveLedgerWidths()"></span></template></th></tr></thead><tbody><tr v-for="p in projects" :key="projectKey(p)" tabindex="0" @click="openProject(p.projectName,p.successDate!)" @keyup.enter="openProject(p.projectName,p.successDate!)"><td @click.stop @keyup.stop><input type="checkbox" :aria-label="'选择项目：' + p.projectName" :checked="selectedProjects.has(projectKey(p))" @change="toggleProject(projectKey(p))"></td><td class="project-cell" :title="[p.projectName, '申报成功：' + p.successDate, p.projectCode || p.wbs, p.projectManager].filter(Boolean).join(' · ')"><strong>{{ p.projectName }}</strong><small>{{ p.projectCode || p.wbs || p.successDate }} · {{ p.projectManager || '负责人未设置' }}</small></td><td :title="[p.projectStatus, p.projectType].filter(Boolean).join(' · ')">{{ p.projectStatus || '未填写' }}<small>{{ p.projectType || '类型未设置' }}</small></td><td :title="[p.projectClassification, p.supervisingUnit].filter(Boolean).join(' · ')">{{ p.projectClassification || '未填写' }}<small>{{ p.supervisingUnit || '主管部门未填写' }}</small></td><td :title="p.responsibleDepartment">{{ p.responsibleDepartment || '未填写' }}</td><td><span class="badge" :class="healthClass(p.health?.status)" :title="p.health?.reasons.join('；')">{{ p.health?.status || '正常' }}</span></td><td :title="'国拨 ' + money(p.companyNationalFunding) + ' · 自筹 ' + money(p.companySelfFunding) + ' · 国网配套 ' + money(p.companyMatchingFunding)"><strong>{{ money(p.companyTotalFunding) }}</strong></td><td :title="p.nextMilestoneName || '暂无节点'">{{ p.nextMilestoneName || '暂无' }}<small>{{ formatDate(p.nextMilestoneDate) }}</small></td><td><div class="mini-progress"><span :style="{ width: barWidth(p.timeProgress) }"></span></div><small>{{ percent(p.timeProgress) }}</small></td><td :title="p.funding.map(f => f.label + '：' + percent(f.rate)).join(' · ')"><span class="ledger-rate">{{ p.funding.length ? p.funding.map(f => percent(f.rate)).join(' / ') : '—' }}</span></td><td><strong>{{ percent(p.outcomeCompletionRate) }}</strong><small>{{ p.outcomeMet == null ? '未设置' : p.outcomeMet ? '已达标' : '未达标' }}</small></td><td>{{ formatDate(p.lastStatusAt || p.updatedAt) }}</td></tr></tbody></table><div v-if="loadingMore" class="ledger-loading-more">正在加载更多项目…</div></div>
        <div class="mobile-projects"><article v-for="p in projects" :key="projectKey(p)" class="project-card"><label class="mobile-project-select"><input type="checkbox" :checked="selectedProjects.has(projectKey(p))" @change="toggleProject(projectKey(p))">选择此项目</label><button class="text-action" @click="openProject(p.projectName,p.successDate!)">查看详情 →</button><div><strong>{{ p.projectName }}</strong><small>申报成功：{{ p.successDate }}</small><span class="badge" :class="riskClass(p.riskLevel)">{{ p.riskLevel || '无状态' }}</span></div><p>{{ p.projectStatus || '状态未填写' }} · {{ p.projectManager || '负责人未设置' }}</p><dl><div><dt>近期节点</dt><dd>{{ p.nextMilestoneName || '暂无' }}</dd></div><div><dt>我司全周期经费</dt><dd>{{ money(p.companyTotalFunding) }}</dd></div><div><dt>成果目标</dt><dd>{{ percent(p.outcomeCompletionRate) }}</dd></div></dl></article></div></template></section>
    </section>

    <template v-else-if="detail && !systemConfigOpen"><section class="detail-head"><div class="detail-head-inner"><button class="back" @click="detail = null; loadProjects()">← 返回台账</button><div class="detail-title"><div><div class="detail-meta"><span class="badge" :class="healthClass(detail.health?.status)" :title="detail.health?.reasons.join('；')">{{ detail.health?.status || '正常' }}</span><span>{{ detail.project.province || '区域未设置' }}</span><span>{{ detail.project.projectYear || '年份未设置' }}</span></div><h1>{{ detail.project.projectName }}</h1><p>{{ detail.project.projectType || '项目类型未设置' }} · {{ detail.project.projectManager || '负责人未设置' }}</p></div><div class="detail-commands"><label>统计日期<input v-model="asOfDate" type="date" @change="changeAsOfDate"></label><button class="secondary" @click="openRename">重命名</button><button class="secondary" @click="openProjectEditor('edit')">编辑信息</button></div></div></div><nav class="detail-tabs"><button v-for="tab in tabs" :key="tab.key" :class="{ active: detailTab === tab.key || (tab.key === 'requirements' && detailTab === 'actuals') }" @click="detailTab = tab.key">{{ tab.label }}<span v-if="tab.key === 'milestones'">{{ detail.milestones.length }}</span><span v-if="tab.key === 'requirements'">{{ detail.requirements.length }}</span><span v-if="tab.key === 'actuals'">{{ detail.actuals.length }}</span><span v-if="tab.key === 'statuses'">{{ detail.statuses.length }}</span></button></nav></section>
      <section class="detail-content">
        <template v-if="detailTab === 'overview'"><section class="management-summary"><div><p class="eyebrow">管理判断 · 截至 {{ asOfDate }}</p><h2>{{ managementVerdict.label }}</h2><p>{{ managementVerdict.text }}</p></div><span class="badge neutral">阶段：{{ latestStatus?.projectStage || detail.project.projectStatus || '未设置' }}</span></section>
          <details class="health-rules"><summary>健康状态如何判断？</summary><p>按统计日期综合判断，取最高异常等级：有问题 ＞ 有风险 ＞ 正常。</p><ul><li>有问题：人工标记有问题；未完成且未取消的节点已延期或超过计划日期；到期目标未达标；我司任一经费来源累计执行超出对应全周期预算；超过计划结束日期且未归档，项目状态也不是已验收、已完成、已结题或终止。</li><li>有风险：人工标记有风险，或截至统计日期的最新动态存在风险（低、中、高）或标记需要关注。</li><li>正常：以上条件均未触发，仅表示已维护数据中未发现异常。阶段未设置本身不触发异常，也不代表资料完整。</li></ul></details>
          <ProjectTimeline :project="detail.project" :milestones="detail.milestones" :as-of="asOfDate" :today="today" @edit="openRecordEditor('milestones', $event)" @manage="detailTab = 'milestones'" />
          <div class="overview-columns overview-priorities">
            <section><div class="section-heading small"><h2>{{ asOfDate > today ? '计划差距与已记录风险' : '需要处理' }} <span v-if="attentionItems.length">{{ attentionItems.length }}</span></h2></div><div v-if="attentionItems.length" class="attention-list"><div v-for="item in attentionItems" :key="item.key" class="attention-row actionable-row"><div><strong>{{ item.title }}</strong><p>{{ item.text }}</p></div><button @click="handleAttention(item)">{{ item.action }} →</button></div></div><div v-else class="inline-empty">暂无已识别的异常事项；请保持节点和动态记录更新。</div></section>
            <section><div class="section-heading small"><h2>下一节点</h2><button @click="detailTab = 'milestones'">全部节点 →</button></div><template v-if="nextMilestone"><strong>{{ nextMilestone.name }}</strong><p>计划 {{ nextMilestone.plannedDate }} · {{ daysBetween(asOfDate, nextMilestone.plannedDate) === 0 ? '统计日期当天到期' : '距统计日期 ' + daysBetween(asOfDate, nextMilestone.plannedDate) + ' 天' }}</p><button class="text-action" @click="openRecordEditor('milestones', nextMilestone)">更新节点状态 →</button></template><div v-else class="inline-empty">暂无后续计划节点</div><div v-if="latestStatus?.nextPlan" class="next-plan"><strong>下一步计划</strong><p>{{ latestStatus.nextPlan }}</p></div></section>
          </div>
          <div class="section-heading metrics-heading"><div><p class="eyebrow">目标执行</p><h2>阶段目标进展</h2></div><button class="text-action" @click="detailTab = 'requirements'">查看目标明细 →</button></div><div class="metric-grid"><article v-for="item in fundingEvaluations" :key="item.fundingSource" class="metric-card"><header><div><span class="metric-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m7 4 5 7 5-7M6 11h12M6 15h12M12 11v9" /></svg></span><div><small>{{ evaluationName(item) }}目标</small><strong>{{ item?.hasRequirement ? percent(item.completionRate) : '未设置' }}</strong></div></div><span class="badge" :class="evalClass(item)">{{ evalLabel(item) }}</span></header><p class="target-context"><template v-if="item?.targetDate">{{ item.pending ? '下一阶段目标（尚未到期）' : '截至统计日期的目标' }} · 目标日期 {{ formatDate(item.targetDate) }}</template><template v-else>尚未设置目标日期</template></p><div class="metric-progress"><span :style="{ width: barWidth(item?.completionRate) }"></span></div><dl><div><dt>要求</dt><dd>{{ metric(item?.requiredValue, '经费') }}</dd></div><div><dt>实际</dt><dd>{{ metric(item?.actualValue, '经费') }}</dd></div><div><dt>差额</dt><dd>{{ metric(item?.difference, '经费') }}</dd></div></dl></article><article v-if="!fundingEvaluations.length" class="empty-metric">尚未设置经费目标<span>可通过“查看目标明细”设置</span></article><article v-for="item in outcomeEvaluations" :key="`${item.metricCode}-${item.outcomeCategory}`" class="metric-card"><header><div><span class="metric-icon" aria-hidden="true"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M14 3H5v18h14V8l-5-5Z M14 3v5h5 M8 12h8 M8 16h5" /></svg></span><div><small>{{ item.outcomeCategory || item.metricName }}</small><strong>{{ item.hasRequirement ? percent(item.completionRate) : '未设置' }}</strong></div></div><span class="badge" :class="evalClass(item)">{{ evalLabel(item) }}</span></header><p class="target-context"><template v-if="item.targetDate">{{ item.pending ? '下一阶段目标（尚未到期）' : '截至统计日期的目标' }} · 目标日期 {{ formatDate(item.targetDate) }}</template><template v-else>尚未设置目标日期</template></p><div class="metric-progress"><span :style="{ width: barWidth(item.completionRate) }"></span></div><dl><div><dt>要求</dt><dd>{{ metric(item.requiredValue, '成果') }}</dd></div><div><dt>实际</dt><dd>{{ metric(item.actualValue, '成果') }}</dd></div><div><dt>差额</dt><dd>{{ metric(item.difference, '成果') }}</dd></div></dl></article><article v-if="!outcomeEvaluations.length" class="empty-metric">尚未设置成果目标<span>可通过“查看目标明细”设置</span></article></div>
          <FundingPanel :project="detail.project" :funding="detail.funding" :as-of="asOfDate" />
        </template>
        <template v-else-if="detailTab === 'basic'"><div class="section-heading"><div><p class="eyebrow">项目档案</p><h2>基本信息</h2></div></div><dl class="info-grid"><div><dt>项目名称</dt><dd>{{ detail.project.projectName }}</dd></div><div><dt>项目编号</dt><dd>{{ detail.project.projectCode || '—' }}</dd></div><div><dt>省份 / 区域</dt><dd>{{ detail.project.province || '—' }}</dd></div><div><dt>项目年份</dt><dd>{{ detail.project.projectYear || '—' }}</dd></div><div><dt>所属专项</dt><dd>{{ detail.project.projectSource || '—' }}</dd></div><div><dt>项目类型</dt><dd>{{ detail.project.projectType || '—' }}</dd></div><div><dt>具体类型</dt><dd>{{ detail.project.specificType || '—' }}</dd></div><div><dt>主责部门</dt><dd>{{ detail.project.responsibleDepartment || '—' }}</dd></div><div><dt>项目负责人</dt><dd>{{ detail.project.projectManager || '—' }}</dd></div><div><dt>参与单位</dt><dd>{{ detail.project.leadParticipatingUnits || '—' }}</dd></div><div><dt>项目总经费</dt><dd>{{ money(detail.project.totalFunding) }}</dd></div><div><dt>我司全周期总经费</dt><dd>{{ money(detail.project.companyTotalFunding) }}</dd></div><div><dt>计划周期</dt><dd>{{ formatDate(detail.project.plannedStartDate) }} 至 {{ formatDate(detail.project.plannedEndDate) }}</dd></div><div><dt>申报成功日期</dt><dd>{{ formatDate(detail.project.successDate) }}</dd></div><div><dt>承担角色</dt><dd>{{ detail.project.undertakingRole || '—' }}</dd></div><div><dt>内部支撑部门</dt><dd>{{ detail.project.internalSupportDepartment || '—' }}</dd></div><div><dt>外部支撑部门</dt><dd>{{ detail.project.externalSupportDepartment || '—' }}</dd></div><div><dt>主管部门</dt><dd>{{ detail.project.supervisingUnit || '—' }}</dd></div><div><dt>项目分类</dt><dd>{{ detail.project.projectClassification || '—' }}</dd></div><div><dt>WBS号</dt><dd>{{ detail.project.wbs || '—' }}</dd></div><div><dt>申报日期</dt><dd>{{ detail.project.applicationDate || '—' }}</dd></div><div><dt>验收时间</dt><dd>{{ detail.project.acceptanceDate || '—' }}</dd></div><div><dt>项目状态</dt><dd>{{ detail.project.projectStatus || '—' }}</dd></div><div><dt>牵头单位</dt><dd>{{ detail.project.leadUnit || '—' }}</dd></div><div><dt>项目总负责人</dt><dd>{{ detail.project.principalInvestigator || '—' }}</dd></div><div><dt>课题牵头单位</dt><dd>{{ detail.project.topicLeadUnit || '—' }}</dd></div><div><dt>课题负责人</dt><dd>{{ detail.project.topicLeader || '—' }}</dd></div><div><dt>承担公司</dt><dd>{{ detail.project.undertakingCompany || '—' }}</dd></div><div><dt>技术方向</dt><dd>{{ detail.project.technicalDirection || '—' }}</dd></div><div><dt>项目简介</dt><dd>{{ detail.project.introduction || '—' }}</dd></div><div><dt>智芯研究内容</dt><dd>{{ detail.project.researchContent || '—' }}</dd></div><div><dt>项目管理专业机构</dt><dd>{{ detail.project.managementAgency || '—' }}</dd></div><div><dt>项目总国拨（万元）</dt><dd>{{ detail.project.nationalFunding || '—' }}</dd></div><div><dt>项目总自筹（万元）</dt><dd>{{ detail.project.selfFunding || '—' }}</dd></div><div><dt>项目国网配套（万元）</dt><dd>{{ detail.project.matchingFunding || '—' }}</dd></div><div><dt>我司获国拨（万元）</dt><dd>{{ detail.project.companyNationalFunding || '—' }}</dd></div><div><dt>我司纯自筹（万元）</dt><dd>{{ detail.project.companySelfFunding || '—' }}</dd></div><div><dt>我司获国网配套（万元）</dt><dd>{{ detail.project.companyMatchingFunding || '—' }}</dd></div><div><dt>是否有国网配套</dt><dd>{{ detail.project.hasMatching || '—' }}</dd></div><div><dt>人工健康状态</dt><dd>{{ detail.project.healthStatus || '—' }}</dd></div><div><dt>健康状态说明</dt><dd>{{ detail.project.healthReason || '—' }}</dd></div></dl></template>
        <template v-else><div class="section-heading"><div><p class="eyebrow">业务维护</p><h2>{{ detailTab === 'actuals' ? '经费与成果' : tabs.find(x => x.key === detailTab)?.label }}</h2></div><div v-if="detailTab === 'requirements' || detailTab === 'actuals'" class="record-actions"><button class="primary command" @click="openRecordEditor('requirements')">设置目标</button><button class="primary command" @click="openActual('经费')">登记经费</button><button class="primary command" @click="openActual('成果')">登记成果</button></div><button v-else class="primary command" @click="openRecordEditor(resourceForTab(detailTab))">＋ {{ detailTab === 'milestones' ? '添加节点' : '更新动态' }}</button></div>
          <template v-if="detailTab === 'requirements' || detailTab === 'actuals'">
            <p class="delivery-context">截至 {{ asOfDate }}，目标与实际同屏对照；登记后自动刷新。未到期目标仅作准备参考。</p>
            <div class="data-surface table-scroll delivery-summary"><table><thead><tr><th>指标</th><th>目标日期</th><th>目标</th><th>实际</th><th>差额（实际 − 目标）</th><th>状态</th></tr></thead><tbody><tr v-for="item in [...fundingEvaluations, ...outcomeEvaluations]" :key="item.metricCode + '-' + (item.fundingSource || item.outcomeCategory)"><td>{{ evaluationName(item) }}</td><td>{{ formatDate(item.targetDate) }}</td><td>{{ metric(item.requiredValue, item.metricCategory) }}</td><td>{{ metric(item.actualValue, item.metricCategory) }}</td><td>{{ metric(item.difference, item.metricCategory) }}</td><td><span class="badge" :class="evalClass(item)">{{ evalLabel(item) }}</span></td></tr></tbody></table><div v-if="!fundingEvaluations.length && !outcomeEvaluations.length" class="inline-empty">尚无目标或实际记录，可先设置目标，也可直接登记经费与成果。</div></div>
            <nav class="delivery-tabs" aria-label="经费与成果明细"><button :class="{ active: detailTab === 'requirements' }" @click="detailTab = 'requirements'">目标设置（{{ detail.requirements.length }}）</button><button :class="{ active: detailTab === 'actuals' }" @click="detailTab = 'actuals'">实际记录（{{ detail.actuals.length }}）</button></nav>
          </template>
          <div v-if="detailTab === 'milestones'" class="data-surface table-scroll"><table><thead><tr><th>里程碑</th><th>计划日期</th><th>实际完成</th><th>状态</th><th>说明</th><th></th></tr></thead><tbody><tr v-for="x in sortedMilestones()" :key="x.id"><td><strong>{{ x.name }}</strong></td><td>{{ formatDate(x.plannedDate) }}</td><td>{{ formatDate(x.actualCompletionDate) }}</td><td><span class="badge" :class="milestoneClass(x.status)">{{ x.status }}</span></td><td>{{ x.description || '—' }}</td><td class="row-actions"><button @click="openRecordEditor('milestones', x)">编辑</button><button @click="removeRecord('milestones', x.id)">删除</button></td></tr></tbody></table><div v-if="!detail.milestones.length" class="state-panel compact">暂无里程碑记录</div></div>
          <div v-if="detailTab === 'requirements'" class="data-surface table-scroll"><table><thead><tr><th>目标日期</th><th>关联里程碑</th><th>指标</th><th>经费来源 / 成果类别</th><th>目标值</th><th>口径</th><th>比较</th><th>说明</th><th></th></tr></thead><tbody><tr v-for="x in detail.requirements" :key="x.id"><td>{{ formatDate(x.targetDate) }}</td><td>{{ detail.milestones.find(m => m.id === x.milestoneId)?.name || '项目级目标' }}</td><td>{{ x.metricCategory }}</td><td>{{ x.metricCategory === '经费' ? fundingSources.find(s => s.value === x.fundingSource)?.label : x.outcomeCategory || '—' }}</td><td><strong>{{ metric(x.targetValue, x.metricCategory) }}</strong></td><td>{{ x.targetMode }}</td><td>{{ x.comparison }}</td><td>{{ x.description || '—' }}</td><td class="row-actions"><button @click="openRecordEditor('requirements', x)">编辑</button><button @click="removeRecord('requirements', x.id)">删除</button></td></tr></tbody></table><div v-if="!detail.requirements.length" class="state-panel compact">暂无要求记录</div></div>
          <div v-if="detailTab === 'actuals'" class="data-surface table-scroll"><table><thead><tr><th>发生日期</th><th>指标</th><th>经费来源 / 成果类别</th><th>实际值</th><th>内容说明</th><th>数据来源</th><th></th></tr></thead><tbody><tr v-for="x in detail.actuals" :key="x.id"><td>{{ formatDate(x.occurredDate) }}</td><td>{{ x.metricCategory }}</td><td>{{ x.metricCategory === '经费' ? fundingSources.find(s => s.value === x.fundingSource)?.label : x.outcomeCategory || '—' }}</td><td><strong>{{ metric(x.actualValue, x.metricCategory) }}</strong></td><td>{{ x.description || '—' }}</td><td>{{ x.dataSource || '—' }}</td><td class="row-actions"><button @click="openRecordEditor('actuals', x)">编辑</button><button @click="removeRecord('actuals', x.id)">删除</button></td></tr></tbody></table><div v-if="!detail.actuals.length" class="state-panel compact">暂无实际情况记录</div></div>
          <div v-if="detailTab === 'statuses'" class="status-timeline"><article v-for="x in detail.statuses" :key="x.id"><div class="status-rail"><i :class="riskClass(x.riskLevel)"></i></div><div class="status-record"><header><div><span class="badge" :class="riskClass(x.riskLevel)">{{ x.riskLevel }}</span><strong>{{ x.projectStage }}</strong><span v-if="x.needsAttention" class="attention">需要关注</span></div><time>{{ formatTime(x.recordedAt) }}</time></header><p>{{ x.currentSituation }}</p><dl><div v-if="x.riskDescription"><dt>风险说明</dt><dd>{{ x.riskDescription }}</dd></div><div v-if="x.actionsTaken"><dt>已采取动作</dt><dd>{{ x.actionsTaken }}</dd></div><div v-if="x.actionResult"><dt>动作结果</dt><dd>{{ x.actionResult }}</dd></div><div v-if="x.nextPlan"><dt>下一步计划</dt><dd>{{ x.nextPlan }}</dd></div></dl><footer><button @click="openRecordEditor('statuses', x)">编辑</button><button @click="removeRecord('statuses', x.id)">删除</button></footer></div></article><div v-if="!detail.statuses.length" class="state-panel compact">暂无状态与动作记录</div></div>
        </template>
      </section>
    </template>

    <div v-if="projectEditorOpen" class="modal-backdrop" @mousedown.self="projectEditorOpen = false"><form class="modal wide-modal" @submit.prevent="saveProject"><header><div><p class="eyebrow">项目档案</p><h2>{{ projectEditorMode === 'create' ? '新增项目' : '编辑基本信息' }}</h2></div><button type="button" class="close-button" @click="projectEditorOpen = false">×</button></header><div class="form-grid"><label class="span-2">项目名称<input v-model="projectDraft.projectName" :disabled="projectEditorMode === 'edit'" required maxlength="160"><small v-if="projectEditorMode === 'edit'">名称变更需使用项目重命名操作。</small></label><label>项目编号<input v-model="projectDraft.projectCode"></label><label>省份 / 区域<input v-model="projectDraft.province"></label><label>项目年份<input v-model.number="projectDraft.projectYear" type="number" min="1900" max="2200" step="1"></label><label>所属专项<input v-model="projectDraft.projectSource"></label><label>项目类型<input v-model="projectDraft.projectType" list="project-types"><datalist id="project-types"><option v-for="x in filterOptions.projectType" :key="x" :value="x"/></datalist></label><label>具体类型<input v-model="projectDraft.specificType"></label><label>主责部门<input v-model="projectDraft.responsibleDepartment"></label><label>公司内项目负责人<input v-model="projectDraft.projectManager"></label><label class="span-2">参与单位<input v-model="projectDraft.leadParticipatingUnits"></label><p class="span-2">经费按整个项目周期维护，单位：万元。留空表示未知，0 表示无经费。项目总经费保留台账口径，国网配套不自动重复加计。</p><label>项目总经费（万元）<input v-model="projectDraft.totalFunding" inputmode="decimal" placeholder="未填写"></label><label>项目总国拨（万元）<input v-model="projectDraft.nationalFunding" inputmode="decimal" placeholder="未填写"></label><label>项目总自筹（万元）<input v-model="projectDraft.selfFunding" inputmode="decimal" placeholder="未填写"></label><label>项目国网配套（万元）<input v-model="projectDraft.matchingFunding" inputmode="decimal" placeholder="未填写"></label><label>我司总经费（万元）<input v-model="projectDraft.companyTotalFunding" inputmode="decimal" placeholder="未填写"></label><label>我司获国拨（万元）<input v-model="projectDraft.companyNationalFunding" inputmode="decimal" placeholder="未填写"></label><label>我司纯自筹（万元）<input v-model="projectDraft.companySelfFunding" inputmode="decimal" placeholder="未填写"></label><label>我司获国网配套（万元）<input v-model="projectDraft.companyMatchingFunding" inputmode="decimal" placeholder="未填写"></label><label>计划开始日期<input v-model="projectDraft.plannedStartDate" type="date"></label><label>计划结束日期<input v-model="projectDraft.plannedEndDate" type="date"></label><label>申报成功日期<input v-model="projectDraft.successDate" required placeholder="YYYY 或 YYYY-MM-DD"></label><label>承担角色<input v-model="projectDraft.undertakingRole"></label><label>内部支撑部门<input v-model="projectDraft.internalSupportDepartment"></label><label>外部支撑部门<input v-model="projectDraft.externalSupportDepartment"></label><label class="span-2">主管部门<input v-model="projectDraft.supervisingUnit"></label><label>项目分类<input v-model="projectDraft.projectClassification"></label><label>WBS号<input v-model="projectDraft.wbs"></label><label>申报日期<input v-model="projectDraft.applicationDate"></label><label>验收时间<input v-model="projectDraft.acceptanceDate"></label><label>项目状态<input v-model="projectDraft.projectStatus"></label><label>牵头单位<input v-model="projectDraft.leadUnit"></label><label>项目总负责人<input v-model="projectDraft.principalInvestigator"></label><label>课题牵头单位<input v-model="projectDraft.topicLeadUnit"></label><label>课题负责人<input v-model="projectDraft.topicLeader"></label><label>承担公司<input v-model="projectDraft.undertakingCompany"></label><label>技术方向<input v-model="projectDraft.technicalDirection"></label><label class="span-2">项目简介<textarea v-model="projectDraft.introduction" rows="4"></textarea></label><label class="span-2">智芯研究内容<textarea v-model="projectDraft.researchContent" rows="4"></textarea></label><label>项目管理专业机构<input v-model="projectDraft.managementAgency"></label><label>是否有国网配套<select v-model="projectDraft.hasMatching"><option value="">待确认</option><option>是</option><option>否</option></select></label><label>健康状态<select v-model="projectDraft.healthStatus"><option>正常</option><option>有风险</option><option>有问题</option></select></label><label class="span-2">状态说明<textarea v-model="projectDraft.healthReason" :required="projectDraft.healthStatus !== '正常'"></textarea><small>系统发现节点延期或到期目标未达标时，会自动提高异常等级。</small></label><label class="checkbox span-2"><input v-model="projectDraft.archived" type="checkbox">项目已归档</label></div><footer class="modal-actions"><button type="button" @click="projectEditorOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
    <div v-if="recordEditor" class="modal-backdrop" @mousedown.self="recordEditor = null"><form class="modal" @submit.prevent="saveRecord"><header><div><p class="eyebrow">业务记录</p><h2>{{ recordEditor.id ? '编辑' : '新增' }}{{ recordEditor.resource === 'milestones' ? '里程碑' : recordEditor.resource === 'requirements' ? '要求' : recordEditor.resource === 'actuals' ? '实际情况' : '状态与动作' }}</h2></div><button type="button" class="close-button" @click="recordEditor = null">×</button></header>
      <div v-if="recordEditor.resource === 'milestones'" class="form-grid"><label class="span-2">里程碑名称<input v-model="recordDraft.name" required></label><label>计划日期<input v-model="recordDraft.plannedDate" type="date" required></label><label>实际完成日期<input v-model="recordDraft.actualCompletionDate" type="date"></label><label>状态<select v-model="recordDraft.status"><option v-for="x in milestoneStatuses" :key="x">{{ x }}</option></select></label><label>排序号<input v-model.number="recordDraft.sortOrder" type="number" min="0"></label><label class="span-2">说明<textarea v-model="recordDraft.description"></textarea></label></div>
      <div v-else-if="recordEditor.resource === 'requirements'" class="form-grid"><label>目标类型<select v-model="recordDraft.targetMode"><option>累计目标</option><option>区间增量</option></select><small>{{ recordDraft.targetMode === '累计目标' ? '统计截至目标日期的累计完成量' : '按目标日期记录各阶段新增要求' }}</small></label><label>关联里程碑<select v-model="recordDraft.milestoneId" @change="useMilestoneDate"><option value="">不关联</option><option v-for="x in sortedMilestones()" :key="x.id" :value="x.id">{{ x.name }}</option></select><small>关联后自动带入计划日期，也可单独调整。</small></label><label>目标日期<input v-model="recordDraft.targetDate" type="date" required></label><label>指标大类<select v-model="recordDraft.metricCategory"><option>经费</option><option>成果</option></select></label><label v-if="recordDraft.metricCategory === '经费'">经费来源<select v-model="recordDraft.fundingSource" required><option v-for="source in fundingSources" :value="source.value" :key="source.value">{{ source.label }}</option></select><small>执行记录采用我司承担口径。</small></label><label v-if="recordDraft.metricCategory === '成果'">成果类别<select v-model="recordDraft.outcomeCategory" required><option value="">请选择</option><option v-for="x in outcomeCategories" :key="x">{{ x }}</option></select></label><label>目标值{{ recordDraft.metricCategory === '经费' ? '（万元）' : '（项）' }}<input v-model.number="recordDraft.targetValue" type="number" min="0" :step="recordDraft.metricCategory === '经费' ? 0.000001 : 1" required></label><details class="span-2 record-advanced"><summary>高级设置：达标条件（{{ recordDraft.comparison }}）</summary><label>比较方式<select v-model="recordDraft.comparison"><option>大于等于</option><option>小于等于</option><option>等于</option></select></label><small>默认实际达到目标即达标；经费上限可选择“小于等于”。</small></details><label class="span-2">说明<textarea v-model="recordDraft.description"></textarea></label></div>
      <div v-else-if="recordEditor.resource === 'actuals'" class="form-grid"><label>发生日期<input v-model="recordDraft.occurredDate" type="date" required></label><label>指标大类<select v-model="recordDraft.metricCategory"><option>经费</option><option>成果</option></select></label><label v-if="recordDraft.metricCategory === '成果'">成果类别<select v-model="recordDraft.outcomeCategory" required><option value="">请选择</option><option v-for="x in outcomeCategories" :key="x">{{ x }}</option></select></label><label>实际值{{ recordDraft.metricCategory === '经费' ? '（万元）' : '（项）' }}<input v-model.number="recordDraft.actualValue" type="number" min="0" :step="recordDraft.metricCategory === '经费' ? 0.000001 : 1" required></label><label class="span-2">内容说明<textarea v-model="recordDraft.description" required></textarea></label><label>数据来源<input v-model="recordDraft.dataSource"></label><label>凭证或引用<input v-model="recordDraft.reference"></label></div>
      <div v-else class="form-grid"><label>记录时间<input v-model="recordDraft.recordedAt" type="datetime-local" required></label><label>项目阶段<input v-model="recordDraft.projectStage" required></label><label>风险等级<select v-model="recordDraft.riskLevel"><option v-for="x in riskLevels" :key="x">{{ x }}</option></select></label><label class="checkbox"><input v-model="recordDraft.needsAttention" type="checkbox">需要关注</label><label class="span-2">当前情况<textarea v-model="recordDraft.currentSituation" required></textarea></label><label class="span-2">风险说明<textarea v-model="recordDraft.riskDescription"></textarea></label><label class="span-2">已采取动作<textarea v-model="recordDraft.actionsTaken"></textarea></label><label class="span-2">动作结果<textarea v-model="recordDraft.actionResult"></textarea></label><label class="span-2">下一步计划<textarea v-model="recordDraft.nextPlan"></textarea></label></div>
      <footer class="modal-actions"><button type="button" @click="recordEditor = null">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
    <div v-if="renameOpen" class="modal-backdrop" @mousedown.self="renameOpen = false"><form class="modal small-modal" @submit.prevent="renameProject"><header><div><p class="eyebrow">项目身份</p><h2>重命名项目</h2></div><button type="button" class="close-button" @click="renameOpen = false">×</button></header><p class="muted">项目名称是项目主键，重命名会同步更新所有里程碑、要求、实际和状态记录。</p><label>新项目名称<input v-model="renameValue" maxlength="160" required autofocus></label><footer class="modal-actions"><button type="button" @click="renameOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '确认重命名' }}</button></footer></form></div>
    <div v-if="profileOpen" class="modal-backdrop" @mousedown.self="profileOpen = false"><section class="modal small-modal"><header><div><p class="eyebrow">账户信息</p><h2>用户配置</h2></div><button type="button" class="close-button" @click="profileOpen = false">×</button></header><div class="profile-form"><label>用户名<input :value="user.username" readonly></label><label>姓名<input :value="user.name" readonly></label><label>角色<input :value="user.role === 'admin' ? '管理员' : '普通用户'" readonly></label><p class="muted">账户资料由系统管理员维护。如需修改，请联系管理员。</p></div><footer class="modal-actions"><button class="primary" type="button" @click="profileOpen = false">完成</button></footer></section></div>
    <div v-if="passwordOpen" class="modal-backdrop" @mousedown.self="passwordOpen = false"><form class="modal small-modal" @submit.prevent="changePassword"><header><div><p class="eyebrow">账户安全</p><h2>修改密码</h2></div><button type="button" class="close-button" @click="passwordOpen = false">×</button></header><div class="form-grid password-form"><label class="span-2">当前密码<input v-model="passwordForm.currentPassword" type="password" autocomplete="current-password" required></label><label>新密码<input v-model="passwordForm.newPassword" type="password" autocomplete="new-password" minlength="8" required></label><label>确认新密码<input v-model="passwordForm.confirmPassword" type="password" autocomplete="new-password" minlength="8" required></label><p v-if="passwordError" class="form-error span-2">{{ passwordError }}</p></div><footer class="modal-actions"><button type="button" @click="passwordOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存并退出' }}</button></footer></form></div>
    <section v-if="systemConfigOpen" class="config-overlay"><div class="config-sheet"><div class="page-heading"><div><p class="eyebrow">ADMINISTRATION</p><h1>系统配置</h1><p>管理系统用户和项目基础字典。</p></div><button class="secondary" @click="closeSystemConfig">返回项目台账</button></div><div class="config-tabs"><button :class="{ active: configSection === 'users' }" @click="configSection = 'users'">用户管理</button><button :class="{ active: configSection === 'dictionaries' }" @click="configSection = 'dictionaries'">基础字典</button></div><section v-if="configSection === 'users'" class="config-panel"><div class="panel-title"><div><h3>系统用户</h3><p>新增账号、停用账号或为用户重置密码。</p></div><button class="primary" @click="openUserEditor('create')">＋ 新增用户</button></div><div v-if="loading" class="state-panel compact">正在加载用户…</div><div v-else class="user-list"><div v-for="item in managedUsers" :key="item.id" class="user-row"><span class="user-avatar">{{ item.name.slice(0, 1) }}</span><span class="user-identity"><strong>{{ item.name }}</strong><small>{{ item.username }}</small></span><span class="role-label">{{ item.role === 'admin' ? '管理员' : '普通用户' }}</span><span class="badge" :class="item.status === '停用' ? 'danger' : 'success'">{{ item.status || '启用' }}</span><button class="reset-button" @click="openUserEditor('password', item)">重置密码</button><button class="status-button" :class="{ stopped: item.status === '启用' }" @click="toggleUser(item)">{{ item.status === '停用' ? '启用' : '停用' }}</button></div></div></section><section v-else class="config-panel"><div class="panel-title"><div><h3>基础字典</h3><p>每行一个选项，保存后会同步到项目表单。</p></div></div><div class="dictionary-grid"><label><span>里程碑状态</span><textarea v-model="configDraft.milestoneStatuses" rows="5"></textarea></label><label><span>成果类别</span><textarea v-model="configDraft.outcomeCategories" rows="5"></textarea></label></div><div class="config-foot"><span class="muted">请用逗号或换行分隔选项。</span><button class="primary" :disabled="saving" @click="saveConfig">{{ saving ? '保存中…' : '保存字典配置' }}</button></div></section></div></section>
    <div v-if="userEditorOpen" class="modal-backdrop" @mousedown.self="userEditorOpen = false"><form class="modal small-modal" @submit.prevent="saveUser"><header><div><p class="eyebrow">系统用户</p><h2>{{ userEditorMode === 'create' ? '新增用户' : '重置用户密码' }}</h2></div><button type="button" class="close-button" @click="userEditorOpen = false">×</button></header><div class="form-grid"><template v-if="userEditorMode === 'create'"><label>登录账号<input v-model="userDraft.username" autocomplete="off" required></label><label>姓名<input v-model="userDraft.name" required></label><label>角色<select v-model="userDraft.role"><option value="user">普通用户</option><option value="admin">管理员</option></select></label><label>状态<select v-model="userDraft.status"><option>启用</option><option>停用</option></select></label></template><label class="span-2">{{ userEditorMode === 'create' ? '初始密码' : '新密码' }}<input v-model="userDraft.password" type="password" minlength="8" autocomplete="new-password" required><small>密码至少 8 位。</small></label></div><footer class="modal-actions"><button type="button" @click="userEditorOpen = false">取消</button><button class="primary" :disabled="saving">{{ saving ? '保存中…' : '保存' }}</button></footer></form></div>
  </div>
</template>

<style scoped>
.ledger-actions { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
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
  .topbar .account { width: auto; margin-left: auto; }
  .topbar nav { display: flex; order: 3; width: 100%; }
  .topbar nav button { flex: 1; padding: 10px; }
  .login-panel { padding: 30px 24px; }
}
</style>
