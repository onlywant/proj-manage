export type UserRole = 'admin' | 'user'

export interface User { id?: string; username: string; name: string; role: UserRole; status?: '启用' | '停用'; password?: string }
export interface Project { serialNo?: string; matchingUnit?: string; notes?: string; reportingDate?: string; decisionDate?: string; confidentialityDate?: string; establishmentDate?: string; startDate?: string; plannedMidtermDate?: string; actualMidtermDate?: string; actualEndDate?: string; chokePoint?: string; broadImpact?: string; tags?: Array<{ id: number; name: string }>; id?: string; managementUserId?: string; projectName: string; projectCode?: string; province?: string; projectSource?: string; projectType?: string; specificType?: string; projectYear?: number; responsibleDepartment?: string; projectManager?: string; leadParticipatingUnits?: string; totalFunding?: string; plannedEndDate?: string; successDate?: string; undertakingRole?: string; internalSupportDepartment?: string; externalSupportDepartment?: string; supervisingUnit?: string; createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string; version?: number; projectClassification?: string; wbs?: string; applicationDate?: string; acceptanceDate?: string; projectStatus?: string; leadUnit?: string; principalInvestigator?: string; undertakingCompany?: string; technicalDirection?: string; introduction?: string; researchContent?: string; managementAgency?: string; nationalFunding?: string; selfFunding?: string; matchingFunding?: string; hasMatching?: string }
export type PlanNodeStatus = '未开始' | '进行中' | '已完成' | '已阻塞' | '已取消' | '已跳过'
export interface PlanAction { id: number; nodeId: number; name: string; plannedEndDate: string; actualEndDate?: string; status: string; result?: string; nextPlan?: string; reference?: string; version?: number; createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string; standard?: boolean }
export interface PlanNode { id: number; planId: number; followupId?: number; phase: string; name: string; sortOrder: number; plannedEndDate: string; actualStartDate?: string; actualEndDate?: string; status: PlanNodeStatus; completionResult?: string; completionEvidence?: string; blockedReason?: string; cancelledReason?: string; version?: number; actions?: PlanAction[]; standardCode?: string; eventReason?: string; applicationResult?: string; executionChoice?: string }
export interface WorkflowFollowup { id: number; planId: number; plannedDate: string; actualDate: string; status: string; result: string; version: number }
export interface StandardWorkflow { status: string; applicationResult: string; executionChoice: string; followupMonths: number; followupStart: string; followupStop: string; version: number; followups: WorkflowFollowup[] }
export type WorkflowStartStage = 'accepted' | 'closed' | 'application_success' | 'application'
export interface WorkflowInitialization { projectId: string; stage: WorkflowStartStage; executionChoice?: string; lastCompletedCode?: string; evaluationCompleted?: boolean; applicationFailed?: boolean; terminated?: boolean; actualDate?: string; result?: string; evidence?: string; version: number; confirmReset: boolean; reinitialize?: boolean }
export interface ProjectPlan { id: number; projectId: string; initializationRequired?: boolean; templateName?: string; nodes: PlanNode[]; workflow?: StandardWorkflow }
export interface ProgressRecord { id: number; projectId: string; nodeId: number | null; issueId: number | null; recordedAt: string; currentSituation: string; actionsTaken?: string; actionResult?: string; nextPlan?: string; version: number; createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string }
export interface ProjectIssue { id: number; projectId: string; nodeId: number | null; topicId: string; description: string; raisedDate: string; impact: string; owner: string; plannedResolveDate: string; measures: string; status: '未解决' | '处理中' | '已解决'; actualResolveDate: string; resolution: string; version: number; createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string }
export interface ProjectActivity { records: ProgressRecord[]; issues: ProjectIssue[] }
export interface ModuleRecord { id: string; kind: string; topicId: string; name: string; number: string; category: string; requirement: string; progress: string; progressPercent: string; date: string; deadline: string; reference: string; nationalBudget: string; selfBudget: string; matchingBudget: string; nationalActual: string; selfActual: string; matchingActual: string; version: number; updatedBy: string; updatedAt: string }
export interface ProjectDetail { workflowInitializationRequired: boolean; moduleRecords: ModuleRecord[]; project: Project; plan: ProjectPlan; activity: ProjectActivity; asOfDate: string }
export interface ProjectSummary extends Project {
  latestProgress?: string; lastStatusAt?: string;
  progressNodes?: string[]; progressIndex?: number; currentNode?: string; issueCount?: number
}
export interface ProjectFilters { keyword?: string; projectClassification?: string; projectType?: string; specificType?: string; supervisingUnit?: string; projectSource?: string; projectStatus?: string; responsibleDepartment?: string; projectManager?: string; projectYear?: string; undertakingRole?: string; managerId?: string; sortBy?: string; sortOrder?: 'asc' | 'desc'; page: number; pageSize: number }
export type LedgerFilterOptions = Record<string, string[]>
export interface ProjectListResult { items: ProjectSummary[]; total: number; page: number; pageSize: number }
export interface DictionaryData { importRoles?: string[]; deletePolicy?: string; projectStatuses?: string[]; outcomeCategories?: string[] }
export interface AuditEntry { id: number; recordKey: string; objectType: string; action: string; operator: string; operatorName: string; operatedAt: string; changes: Array<{ field: string; before: string; after: string }> }
export interface ImportRow { sourceSheet?: string; sheet: string; row: number; project: Record<string, unknown>; fields: Record<string,string>; record?: ModuleRecord; errors: string[]; warnings: string[]; exists: boolean }
export const approvalPlatforms = ['芯+', '业务协同平台', '经法'] as const

export interface ApprovalFields {
  approvalDate: string
  platform: typeof approvalPlatforms[number]
  approvalNumber: string
  subject: string
  submitter: string
}

export interface ApprovalRecord extends ApprovalFields {
  id: number
  nodeId: number | null
  nodeName: string
  version: number
}
