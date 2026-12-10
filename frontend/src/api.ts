import type { User, Project, ProjectSummary, ProjectDetail, ProjectPlan, PlanNode, PlanAction, ProjectFilters, ProjectListResult, DictionaryData, ModuleRecord, ProjectActivity, ProgressRecord, ProjectIssue, ImportRow, AuditEntry } from './types'
import type { ApprovalFields, ApprovalRecord } from './types'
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
  return (Object.prototype.hasOwnProperty.call(payload, 'data') ? payload.data : payload) as T
}
function query<T extends object>(values: T) { const params = new URLSearchParams(); Object.entries(values).forEach(([key, value]) => { if (value !== '' && value != null) params.set(key, String(value)) }); return params.toString() }


type JsonObject = Record<string, any>
const aliases: Record<string,string> = {"projectId":"id","managerId":"managementUserId","projectNo":"projectCode","region":"province","source":"projectSource","type":"projectType","owner":"projectManager","role":"undertakingRole"}
const projectKeys = ["serialNo","matchingUnit","notes","reportingDate","decisionDate","confidentialityDate","establishmentDate","startDate","plannedMidtermDate","actualMidtermDate","actualEndDate","chokePoint","broadImpact","projectId","managerId","projectName","projectNo","region","source","type","specificType","projectYear","responsibleDepartment","owner","leadParticipatingUnits","totalFunding","plannedEndDate","successDate","role","internalSupportDepartment","externalSupportDepartment","supervisingUnit","createdBy","createdAt","updatedBy","updatedAt","version","projectClassification","wbs","applicationDate","acceptanceDate","projectStatus","leadUnit","principalInvestigator","undertakingCompany","technicalDirection","introduction","researchContent","managementAgency","nationalFunding","selfFunding","matchingFunding","hasMatching"]
function projectFromApi(x: JsonObject): Project { const out: JsonObject = { ...x }; for(const [key,alias] of Object.entries(aliases)) { out[alias]=x[key]; delete out[key] } return out as Project }
function projectToApi(p: Partial<Project>): JsonObject { const input=p as JsonObject, out: JsonObject = {}; for(const key of projectKeys) { const value=input[aliases[key] || key]; if(value!==undefined) out[key]=value } return out }
function progressFromApi(v: JsonObject): ProgressRecord { return { ...v, actionsTaken:v.actionTaken } as ProgressRecord }
async function download(path: string, body?: unknown) { const requestToken=accessToken; const response=await fetch(path,{ method:body===undefined?'GET':'POST',cache:'no-store',headers:{Authorization:'Bearer '+requestToken,...(body===undefined?{}:{'Content-Type':'application/json'})},...(body===undefined?{}:{body:JSON.stringify(body)}) }); if(!response.ok){if(response.status===401&&requestToken===accessToken){setAccessToken('');localStorage.removeItem('ledger-user');onSessionExpired?.()}const payload=await response.json().catch(()=>({}));throw new ApiError(payload.error || '下载失败',response.status)}const encoded=response.headers.get('Content-Disposition')?.match(/filename\*=UTF-8''([^;]+)/i)?.[1];return { blob:await response.blob(),filename:encoded?decodeURIComponent(encoded):'项目收集模板.xlsx' } }
export const api = {
 login:(username:string,password:string)=>request<{token:string;user:User}>('/api/login',{method:'POST',body:JSON.stringify({username,password})}),
 changePassword:(currentPassword:string,newPassword:string)=>request('/api/me/password',{method:'PUT',body:JSON.stringify({currentPassword,newPassword})}),
 dictionaries:()=>request<DictionaryData>('/api/dictionaries'),config:()=>request<DictionaryData>('/api/config'),updateConfig:(value:DictionaryData)=>request<DictionaryData>('/api/config',{method:'PUT',body:JSON.stringify(value)}),
 users:()=>request<User[]>('/api/users'),createUser:(value:Partial<User>)=>request<User>('/api/users',{method:'POST',body:JSON.stringify(value)}),updateUser:(id:string,value:Partial<User>)=>request<User>('/api/users/'+id,{method:'PUT',body:JSON.stringify(value)}),projectManagers:()=>request<User[]>('/api/project-managers'),
 projects:async(filters:ProjectFilters):Promise<ProjectListResult>=>{const x=await request<JsonObject>('/api/projects?'+query(filters));return {...x,items:(x.items || []).map((v:JsonObject)=>({...projectFromApi(v.project),latestProgress:v.latestProgress,lastStatusAt:v.lastStatusAt,progressNodes:v.progressNodes || [],progressIndex:Number(v.progressIndex || 0),currentNode:v.currentNode || '',issueCount:Number(v.issueCount || 0)}))} as ProjectListResult},
 createProject:async(p:Partial<Project>)=>projectFromApi(await request<JsonObject>('/api/projects',{method:'POST',body:JSON.stringify(projectToApi(p))})),
 updateProject:async(p:Partial<Project>)=>projectFromApi(await request<JsonObject>('/api/project?'+query({projectId:p.id}),{method:'PUT',body:JSON.stringify(projectToApi(p))})),
 deleteProject:(projectId:string,version:number)=>request('/api/project?'+query({projectId,version}),{method:'DELETE'}),
 clearProjects:(confirmation:string,projectCount:number)=>request<{deleted:number}>('/api/projects',{method:'DELETE',body:JSON.stringify({confirmation,projectCount})}),
 projectDetail:async(projectId:string,asOfDate:string):Promise<ProjectDetail>=>{const x=await request<JsonObject>('/api/project?'+query({projectId,asOfDate}));return {...x,project:projectFromApi(x.project)} as ProjectDetail},
 assignProjectTagNames:(projectId:string,version:number,names:string[])=>request('/api/project/tags?'+query({projectId}),{method:'PUT',body:JSON.stringify({version,names})}),
 saveModuleRecord:(projectId:string,version:number,record:ModuleRecord)=>{const resource={topic:'topics',funding:'funding',outcome:'outcomes'}[record.kind];if(!resource)throw new Error('模块类型无效');return request('/api/project/'+resource+'?'+query({projectId}),{method:'POST',body:JSON.stringify({version,record})})},
 exportProjects:(projectIds:string[],asOfDate:string,options:{history?:boolean;template?:boolean}={})=>download('/api/projects/export',{projectIds,asOfDate,...options}),
 exportLedger:(projectIds:string[])=>download('/api/projects/export',{projectIds,ledger:true}),
 importTemplate:async()=> (await download('/api/projects/import/template')).blob,
 previewImport:(file:File)=>request<ImportRow[]>('/api/projects/import/preview',{method:'POST',headers:{'Content-Type':'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'},body:file}),
 commitImport:(items:ImportRow[])=>request<{imported:number}>('/api/projects/import',{method:'POST',body:JSON.stringify({items})}),
 projectAudits:(projectId:string,beforeId?:number,filters:Record<string,string>={})=>request<AuditEntry[]>('/api/project/audits?'+query({projectId,beforeId,...filters})),
 projectActivity:async(projectId:string):Promise<ProjectActivity>=>{const x=await request<JsonObject>('/api/project/activity?'+query({projectId}));return {records:(x.records || []).map(progressFromApi),issues:x.issues || []}},
 saveProgressRecord:(projectId:string,record:Partial<ProgressRecord>,options:{newIssue?:Partial<ProjectIssue>;resolveIssue?:boolean;actualResolveDate?:string;issueVersion?:number}={})=>{const {actionsTaken,...values}=record;return request('/api/project/activity?'+query({projectId}),{method:'POST',body:JSON.stringify({...options,record:{...values,actionTaken:actionsTaken || '',id:record.id || 0,nodeId:record.nodeId || null,issueId:record.issueId || null}})})},
 updateProjectIssue:(projectId:string,issue:ProjectIssue)=>request('/api/project/issues/'+issue.id+'?'+query({projectId}),{method:'PUT',body:JSON.stringify(issue)}),
   projectPlan: (projectId: string) => request<ProjectPlan>('/api/project/plan?' + query({ projectId })),
  initializeProjectWorkflow: (value: import('./types').WorkflowInitialization) => request<ProjectPlan>('/api/project/plan', { method: 'POST', body: JSON.stringify(value) }),
  appendPlanNode: (value: { projectId: string; phase: string; name: string; plannedEndDate?: string; afterNodeId?: number; beforeNodeId?: number; eventReason?: string; version?: number }) => request<ProjectPlan>('/api/project/plan/nodes', { method: 'POST', body: JSON.stringify(value) }),
  updatePlanNode: (id: number, value: Partial<PlanNode>) => request<ProjectPlan>('/api/project/plan/nodes/' + id, { method: 'PUT', body: JSON.stringify(value) }),
  cancelPlanNode: (id: number, value: { version: number; reason: string }) => request<ProjectPlan>('/api/project/plan/nodes/' + id, { method: 'DELETE', body: JSON.stringify(value) }),
  createPlanAction: (nodeId: number, value: Partial<PlanAction>) => request<PlanAction>('/api/project/plan/nodes/' + nodeId + '/actions', { method: 'POST', body: JSON.stringify(value) }),
  updatePlanAction: (id: number, value: Partial<PlanAction>) => request<PlanAction>('/api/project/plan/actions/' + id, { method: 'PUT', body: JSON.stringify(value) }),
  approvalRecords: (projectId: string) => request<ApprovalRecord[]>('/api/project/plan/approvals?' + query({ projectId })),
  createApprovalRecord: (value: ApprovalFields & { projectId: string; nodeId: number }) => request<ApprovalRecord>('/api/project/plan/approvals', { method: 'POST', body: JSON.stringify(value) }),
  updateApprovalRecord: (id: number, value: ApprovalFields & { projectId: string; nodeId: number; version: number }) => request<ApprovalRecord>('/api/project/plan/approvals/' + id, { method: 'PUT', body: JSON.stringify(value) }),
  configureWorkflowFollowups: (value: { projectId: string; version: number; months: number; start: string }) => request<ProjectPlan>('/api/project/plan/followups', { method: 'PUT', body: JSON.stringify(value) }),
  updateWorkflowFollowup: (id: number, value: { version: number; status: string; actualDate: string; result: string }) => request<ProjectPlan>('/api/project/plan/followups/' + id, { method: 'PUT', body: JSON.stringify(value) }),
}
