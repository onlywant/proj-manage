import type { Actual, ProjectIdentity, LedgerFilterOptions, DictionaryData, Evaluation, Milestone, Project, ProjectDetail, ProjectFilters, ProjectListResult, Requirement, StatusRecord, User } from './types'

export class ApiError extends Error {
  constructor(message: string, public status: number, public code?: string, public details?: unknown) { super(message) }
}
let accessToken = localStorage.getItem('ledger-token') || ''
let onSessionExpired: (() => void) | undefined
export function setSessionExpiredHandler(handler?: () => void) { onSessionExpired = handler }
export function setAccessToken(value: string) { accessToken = value; value ? localStorage.setItem('ledger-token', value) : localStorage.removeItem('ledger-token') }
async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const requestToken = accessToken
  const response = await fetch(path, { ...init, cache: 'no-store', headers: { 'Content-Type': 'application/json', ...(requestToken ? { Authorization: `Bearer ${requestToken}` } : {}), ...init.headers } })
  const payload = await response.json().catch(() => ({}))
  if (response.status === 401 && path !== '/api/login' && requestToken === accessToken) {
    setAccessToken('')
    localStorage.removeItem('ledger-user')
    onSessionExpired?.()
  }
  if (!response.ok) throw new ApiError(payload.error || '请求失败', response.status, payload.code, payload.details)
  return (payload.data ?? payload) as T
}
function query<T extends object>(values: T) { const params = new URLSearchParams(); Object.entries(values).forEach(([key, value]) => { if (value !== '' && value != null) params.set(key, String(value)) }); return params.toString() }

type JsonObject = Record<string, any>
function projectFromApi(x: JsonObject): Project {
  return { projectClassification: x.projectClassification, wbs: x.wbs, applicationDate: x.applicationDate, acceptanceDate: x.acceptanceDate, projectStatus: x.projectStatus, leadUnit: x.leadUnit, principalInvestigator: x.principalInvestigator, topicLeadUnit: x.topicLeadUnit, topicLeader: x.topicLeader, undertakingCompany: x.undertakingCompany, technicalDirection: x.technicalDirection, introduction: x.introduction, researchContent: x.researchContent, managementAgency: x.managementAgency, nationalFunding: x.nationalFunding, selfFunding: x.selfFunding, matchingFunding: x.matchingFunding, companyNationalFunding: x.companyNationalFunding, companySelfFunding: x.companySelfFunding, companyMatchingFunding: x.companyMatchingFunding, hasMatching: x.hasMatching, healthStatus: x.healthStatus, healthReason: x.healthReason, projectName: x.projectName, projectCode: x.projectNo, province: x.region, projectSource: x.source, projectType: x.type, specificType: x.specificType, projectYear: x.projectYear, responsibleDepartment: x.responsibleDepartment, projectManager: x.owner, leadParticipatingUnits: x.leadParticipatingUnits, totalFunding: x.totalFunding, companyTotalFunding: x.companyTotalFunding, plannedStartDate: x.plannedStartDate, plannedEndDate: x.plannedEndDate, successDate: x.successDate, undertakingRole: x.role, internalSupportDepartment: x.internalSupportDepartment, externalSupportDepartment: x.externalSupportDepartment, supervisingUnit: x.supervisingUnit, archived: x.archived, createdBy: x.createdBy, createdAt: x.createdAt, updatedBy: x.updatedBy, updatedAt: x.updatedAt, version: x.version }
}
function projectToApi(x: Partial<Project>) {
  return { projectClassification: x.projectClassification || "", wbs: x.wbs || "", applicationDate: x.applicationDate || "", acceptanceDate: x.acceptanceDate || "", projectStatus: x.projectStatus || "", leadUnit: x.leadUnit || "", principalInvestigator: x.principalInvestigator || "", topicLeadUnit: x.topicLeadUnit || "", topicLeader: x.topicLeader || "", undertakingCompany: x.undertakingCompany || "", technicalDirection: x.technicalDirection || "", introduction: x.introduction || "", researchContent: x.researchContent || "", managementAgency: x.managementAgency || "", nationalFunding: x.nationalFunding || "", selfFunding: x.selfFunding || "", matchingFunding: x.matchingFunding || "", companyNationalFunding: x.companyNationalFunding || "", companySelfFunding: x.companySelfFunding || "", companyMatchingFunding: x.companyMatchingFunding || "", hasMatching: x.hasMatching || "", healthStatus: x.healthStatus || "", healthReason: x.healthReason || "", projectName: x.projectName, projectNo: x.projectCode || '', region: x.province || '', source: x.projectSource || '', type: x.projectType || '', specificType: x.specificType || '', projectYear: x.projectYear, responsibleDepartment: x.responsibleDepartment || '', owner: x.projectManager || '', leadParticipatingUnits: x.leadParticipatingUnits || '', totalFunding: x.totalFunding || "", companyTotalFunding: x.companyTotalFunding || "", plannedStartDate: x.plannedStartDate || '', plannedEndDate: x.plannedEndDate || '', successDate: x.successDate || '', role: x.undertakingRole || '', internalSupportDepartment: x.internalSupportDepartment || '', externalSupportDepartment: x.externalSupportDepartment || '', supervisingUnit: x.supervisingUnit || '', archived: !!x.archived, version: x.version || 0 }
}
function evaluationFromApi(x: JsonObject): Evaluation {
  const funding = x.metricCode === 'funding'
  return { fundingSource: x.fundingSource, metricCode: x.metricCode, metricName: funding ? '经费执行' : '成果数量', metricCategory: funding ? '经费' : '成果', outcomeCategory: x.outcomeCategory || undefined, requiredValue: x.requiredValue ?? undefined, actualValue: x.actualValue || 0, difference: x.difference ?? undefined, completionRate: x.completionRate ?? undefined, met: x.met ?? undefined, hasRequirement: x.requiredValue != null, targetDate: x.targetDate, calculationStrategy: x.calculationStrategy }
}
function milestoneFromApi(x: JsonObject): Milestone { return { ...x } as Milestone }
function requirementFromApi(x: JsonObject): Requirement { return { ...x, metricCategory: x.metricCode === 'funding' ? '经费' : '成果', targetMode: x.targetMode === 'period' ? '区间增量' : '累计目标', comparison: x.comparison === 'lte' ? '小于等于' : x.comparison === 'eq' ? '等于' : '大于等于' } as Requirement }
function actualFromApi(x: JsonObject): Actual { return { ...x, metricCategory: x.metricCode === 'funding' ? '经费' : '成果', actualValue: x.value, dataSource: x.source } as Actual }
function statusFromApi(x: JsonObject): StatusRecord { return { ...x, projectStage: x.stage, actionsTaken: x.actionTaken } as StatusRecord }
function detailFromApi(x: JsonObject): ProjectDetail { return { funding: x.funding || [], health: x.health, project: projectFromApi(x.project), milestones: (x.milestones || []).map(milestoneFromApi), requirements: (x.requirements || []).map(requirementFromApi), actuals: (x.actuals || []).map(actualFromApi), statuses: (x.statuses || []).map(statusFromApi), evaluations: (x.evaluation || x.evaluations || []).map(evaluationFromApi) } }
function recordToApi(resource: string, input: unknown) {
  const x = input as JsonObject
  if (resource === 'milestones') return { successDate: x.successDate, projectName: x.projectName, name: x.name, plannedDate: x.plannedDate, actualCompletionDate: x.actualCompletionDate || '', status: x.status, sortOrder: x.sortOrder || 0, weightBasisPoints: null, description: x.description || '', version: x.version || 0 }
  if (resource === 'requirements') return { successDate: x.successDate, projectName: x.projectName, milestoneId: x.milestoneId || null, targetDate: x.targetDate, fundingSource: x.metricCategory === "经费" ? x.fundingSource || "national" : "", metricCode: x.metricCategory === '经费' ? 'funding' : 'outcome', outcomeCategory: x.metricCategory === '经费' ? '' : x.outcomeCategory, targetValue: x.metricCategory === '经费' ? Number(x.targetValue) : x.targetValue, targetMode: x.targetMode === '区间增量' ? 'period' : 'cumulative', comparison: x.comparison === '小于等于' ? 'lte' : x.comparison === '等于' ? 'eq' : 'gte', calculationStrategy: x.targetMode === '区间增量' ? 'SUM_PERIOD_TARGETS' : 'LATEST_CUMULATIVE_TARGET', description: x.description || '', version: x.version || 0 }
  if (resource === 'actuals') return { successDate: x.successDate, projectName: x.projectName, occurredDate: x.occurredDate, fundingSource: x.metricCategory === "经费" ? x.fundingSource || "national" : "", metricCode: x.metricCategory === '经费' ? 'funding' : 'outcome', outcomeCategory: x.metricCategory === '经费' ? '' : x.outcomeCategory, value: x.metricCategory === '经费' ? Number(x.actualValue) : x.actualValue, description: x.description || '', source: x.dataSource || '', reference: x.reference || '', version: x.version || 0 }
  return { successDate: x.successDate, projectName: x.projectName, recordedAt: x.recordedAt?.length === 16 ? `${x.recordedAt}:00+08:00` : x.recordedAt, stage: x.projectStage || '', riskLevel: x.riskLevel, needsAttention: !!x.needsAttention, currentSituation: x.currentSituation || '', riskDescription: x.riskDescription || '', actionTaken: x.actionsTaken || '', actionResult: x.actionResult || '', nextPlan: x.nextPlan || '', version: x.version || 0 }
}
function projectQuery(filters: ProjectFilters) { return { ...filters, type: filters.projectType, owner: filters.projectManager, sortBy: filters.sortBy === 'updatedAt' ? 'latestStatusAt' : filters.sortBy } }
export const api = {
  filterOptions: () => request<LedgerFilterOptions>('/api/projects/filter-options'),
  importTemplate: async () => {
    const token = accessToken
    const response = await fetch('/api/projects/import/template', { headers: { Authorization: `Bearer ${token}` }, cache: 'no-store' })
    if (!response.ok) {
      if (response.status === 401 && token === accessToken) { setAccessToken(''); localStorage.removeItem('ledger-user'); onSessionExpired?.() }
      const payload = await response.json().catch(() => ({}))
      throw new ApiError(payload.error || '模板下载失败', response.status)
    }
    return response.blob()
  },
  previewImport: (file: File) => request<Array<{ row: number; project: Record<string, unknown>; errors: string[]; warnings: string[]; exists: boolean }>>('/api/projects/import/preview', { method: 'POST', headers: { 'Content-Type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }, body: file }),
  commitImport: (projects: Record<string, unknown>[], replaceAll: boolean) => request<{ imported: number }>('/api/projects/import', { method: 'POST', body: JSON.stringify({ projects, replaceAll }) }),
  projectNames: (filters: ProjectFilters) => request<ProjectIdentity[]>('/api/projects?' + query({ ...projectQuery(filters), namesOnly: true })),
  exportProjects: async (projects: ProjectIdentity[]) => {
    const requestToken = accessToken
    const response = await fetch('/api/projects/export', { method: 'POST', cache: 'no-store', headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + requestToken }, body: JSON.stringify({ projects }) })
    if (!response.ok) {
      const payload = await response.json().catch(() => ({}))
      if (response.status === 401 && requestToken === accessToken) { setAccessToken(''); localStorage.removeItem('ledger-user'); onSessionExpired?.() }
      throw new ApiError(payload.error || '导出失败，请重试', response.status)
    }
    const disposition = response.headers.get('Content-Disposition') || ''
    const encodedName = disposition.match(/filename\*=UTF-8''([^;]+)/i)?.[1]
    return { blob: await response.blob(), filename: encodedName ? decodeURIComponent(encodedName) : '项目台账.xlsx' }
  },
  login: (username: string, password: string) => request<{ token: string; user: User }>('/api/login', { method: 'POST', body: JSON.stringify({ username, password }) }),
  changePassword: (currentPassword: string, newPassword: string) => request<{ status: string }>('/api/me/password', { method: 'PUT', body: JSON.stringify({ currentPassword, newPassword }) }),
  dictionaries: async () => { const x = await request<JsonObject>('/api/dictionaries'); return { milestoneStatuses: x.milestoneStatuses, outcomeCategories: x.outcomeCategories } as DictionaryData },
  users: () => request<User[]>('/api/users'),
  createUser: (value: Partial<User>) => request<User>('/api/users', { method: 'POST', body: JSON.stringify(value) }),
  updateUser: (id: string, value: Partial<User>) => request<{ status: string }>(`/api/users/${encodeURIComponent(id)}`, { method: 'PUT', body: JSON.stringify(value) }),
  config: async () => { const x = await request<JsonObject>('/api/config'); return { milestoneStatuses: x.milestoneStatuses, outcomeCategories: x.outcomeCategories } as DictionaryData },
  updateConfig: async (value: DictionaryData) => { const x = await request<JsonObject>('/api/config', { method: 'PUT', body: JSON.stringify({ milestoneStatuses: value.milestoneStatuses, outcomeCategories: value.outcomeCategories }) }); return { milestoneStatuses: x.milestoneStatuses, outcomeCategories: x.outcomeCategories } as DictionaryData },
  projects: async (filters: ProjectFilters) => {
    const params = projectQuery(filters)
    const result = await request<JsonObject>(`/api/projects?${query(params)}`)
    const items = (result.items || []).map((x: JsonObject) => { const p = projectFromApi(x.project); const outcomes = (x.outcomeEvaluations || []).map(evaluationFromApi); const rates = outcomes.map((e: Evaluation) => e.completionRate).filter((v: number | undefined): v is number => v != null); return { ...p, funding: x.funding || [], health: x.health, currentStage: x.currentStatus?.stage || p.projectStatus, riskLevel: x.currentStatus?.riskLevel, needsAttention: x.currentStatus?.needsAttention, nextMilestoneName: x.nextMilestone?.name, nextMilestoneDate: x.nextMilestone?.plannedDate, nextMilestoneStatus: x.nextMilestone?.status, timeProgress: x.timeProgress, fundingCompletionRate: x.fundingEvaluation?.completionRate, fundingMet: x.fundingEvaluation?.met, outcomeCompletionRate: rates.length ? Math.min(...rates) : undefined, outcomeMet: outcomes.length ? outcomes.every((e: Evaluation) => e.met === true) : undefined, lastStatusAt: x.currentStatus?.recordedAt } })
    return { items, total: result.total, page: result.page, pageSize: result.pageSize } as ProjectListResult
  },
  createProject: async (project: Partial<Project>) => projectFromApi(await request<JsonObject>('/api/projects', { method: 'POST', body: JSON.stringify(projectToApi(project)) })),
  updateProject: async (project: Partial<Project> & { projectName: string }, originalSuccessDate: string) => projectFromApi(await request<JsonObject>(`/api/project?${query({ projectName: project.projectName, successDate: originalSuccessDate })}`, { method: 'PUT', body: JSON.stringify(projectToApi(project)) })),
  deleteProject: (projectName: string, successDate: string) => request<void>(`/api/project?${query({ projectName, successDate })}`, { method: 'DELETE' }),
  renameProject: async (projectName: string, successDate: string, newProjectName: string, version?: number) => projectFromApi(await request<JsonObject>('/api/project/rename', { method: 'POST', body: JSON.stringify({ projectName, successDate, newProjectName, version }) })),
  projectDetail: async (projectName: string, asOfDate: string, successDate: string) => detailFromApi(await request<JsonObject>(`/api/project?${query({ projectName, successDate, asOfDate })}`)),
  evaluations: async (projectName: string, asOfDate: string, successDate: string) => { const x = await request<JsonObject>(`/api/evaluations?${query({ projectName, successDate, asOfDate })}`); return (x.items || []).map(evaluationFromApi) },
  milestones: async (projectName: string, successDate: string) => (await request<JsonObject[]>(`/api/milestones?${query({ projectName, successDate })}`)).map(milestoneFromApi),
  requirements: async (projectName: string, successDate: string) => (await request<JsonObject[]>(`/api/requirements?${query({ projectName, successDate })}`)).map(requirementFromApi),
  actuals: async (projectName: string, successDate: string) => (await request<JsonObject[]>(`/api/actuals?${query({ projectName, successDate })}`)).map(actualFromApi),
  statuses: async (projectName: string, successDate: string) => (await request<JsonObject[]>(`/api/statuses?${query({ projectName, successDate })}`)).map(statusFromApi),
  createRecord: <T>(resource: 'milestones' | 'requirements' | 'actuals' | 'statuses', value: unknown) => request<T>(`/api/${resource}`, { method: 'POST', body: JSON.stringify(recordToApi(resource, value)) }),
  updateRecord: <T>(resource: 'milestones' | 'requirements' | 'actuals' | 'statuses', id: number, value: unknown) => request<T>(`/api/${resource}/${id}`, { method: 'PUT', body: JSON.stringify(recordToApi(resource, value)) }),
  deleteRecord: (resource: 'milestones' | 'requirements' | 'actuals' | 'statuses', id: number) => request<void>(`/api/${resource}/${id}`, { method: 'DELETE' }),
}
