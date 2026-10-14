export type UserRole = 'admin' | 'user'

export interface User { id?: string; username: string; name: string; role: UserRole; status?: '启用' | '停用'; password?: string }
export type MilestoneStatus = '未开始' | '进行中' | '已完成' | '已延期' | '已取消'
export type RiskLevel = '无风险' | '低' | '中' | '高'
export type MetricCategory = '经费' | '成果'
export type TargetMode = '累计目标' | '区间增量'
export type Comparison = '大于等于' | '小于等于' | '等于'

export interface ProjectIdentity { projectName: string; successDate: string }
export interface Project {
serialNo?:string; matchingUnit?:string; notes?:string; reportingDate?:string; decisionDate?:string; confidentialityDate?:string; establishmentDate?:string; startDate?:string; plannedMidtermDate?:string; actualMidtermDate?:string; actualEndDate?:string; chokePoint?:string; broadImpact?:string; tags?:any[]; stop?:any; stateEvidence?:string;

projectClassification?: string; wbs?: string; applicationDate?: string; acceptanceDate?: string; projectStatus?: string; leadUnit?: string; principalInvestigator?: string; topicLeadUnit?: string; topicLeader?: string; undertakingCompany?: string; technicalDirection?: string; introduction?: string; researchContent?: string; managementAgency?: string; nationalFunding?: string; selfFunding?: string; matchingFunding?: string; companyNationalFunding?: string; companySelfFunding?: string; companyMatchingFunding?: string; hasMatching?: string; healthStatus?: string; healthReason?: string;

  id?: string; projectName: string; projectCode?: string; province?: string; projectSource?: string; projectType?: string
  managementUserId?: string; specificType?: string; projectYear?: number; responsibleDepartment?: string; projectManager?: string
  leadParticipatingUnits?: string; totalFunding?: string; companyTotalFunding?: string
  plannedStartDate?: string; plannedEndDate?: string; successDate?: string; undertakingRole?: string
  internalSupportDepartment?: string; externalSupportDepartment?: string; supervisingUnit?: string; archived?: boolean
  createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string; version?: number
}
export interface Milestone { successDate: string; id: number; projectName: string; name: string; plannedDate: string; actualCompletionDate?: string; status: MilestoneStatus; sortOrder: number; description?: string; version?: number }
export type PlanNodeStatus = '未开始' | '进行中' | '已完成' | '已阻塞' | '已取消' | '已跳过'
export interface PlanAction { id: number; nodeId: number; name: string; plannedEndDate: string; actualEndDate?: string; status: string; result?: string; nextPlan?: string; reference?: string; version?: number; createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string; standard?: boolean }
export interface PlanNode { id: number; planId: number; followupId?: number; phase: string; name: string; sortOrder: number; plannedEndDate: string; actualStartDate?: string; actualEndDate?: string; status: PlanNodeStatus; completionResult?: string; completionEvidence?: string; blockedReason?: string; cancelledReason?: string; version?: number; actions?: PlanAction[]; standardCode?: string; eventReason?: string; applicationResult?: string; executionChoice?: string }
export interface PlanTemplateNode { id?: number; templateId?: number; phase: string; name: string; sortOrder: number; description?: string }
export interface PlanTemplate { id: number; name: string; projectType: string; description?: string; version?: number; nodes: PlanTemplateNode[] }
export interface WorkflowFollowup { id: number; planId: number; plannedDate: string; actualDate: string; status: string; result: string; version: number }
export interface StandardWorkflow { status: string; applicationResult: string; executionChoice: string; followupMonths: number; followupStart: string; followupStop: string; version: number; followups: WorkflowFollowup[] }
export type WorkflowStartStage = 'accepted' | 'acceptance' | 'execution' | 'application_success' | 'application'
export interface WorkflowInitialization { projectId: string; stage: WorkflowStartStage; executionChoice?: string; actualDate?: string; result?: string; evidence?: string; version: number; confirmReset: boolean }
export interface ProjectPlan { id: number; projectId: string; initializationRequired?: boolean; templateId?: number; templateName?: string; nodes: PlanNode[]; workflow?: StandardWorkflow }
export interface Requirement { outcomeName?: string; unit?: string; successDate: string; fundingSource?: string; id: number; projectName: string; milestoneId?: number; targetDate: string; metricCode: string; metricCategory: MetricCategory; outcomeCategory?: string; targetValue: number; targetMode: TargetMode; comparison: Comparison; calculationStrategy: string; description?: string; version?: number }
export interface Actual { outcomeName?: string; unit?: string; successDate: string; fundingSource?: string; id: number; projectName: string; occurredDate: string; metricCode: string; metricCategory: MetricCategory; outcomeCategory?: string; actualValue: number; description?: string; dataSource?: string; reference?: string; version?: number }
export interface StatusRecord { riskClosedDate?: string; successDate: string; id: number; projectName: string; recordedAt: string; projectStage: string; riskLevel: RiskLevel; needsAttention: boolean; currentSituation: string; riskDescription?: string; actionsTaken?: string; actionResult?: string; nextPlan?: string; version?: number }
export interface ProgressRecord extends StatusRecord { nodeId: number | null; issueId: number | null; createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string }
export interface ProjectIssue { id: number; projectId: string; nodeId: number | null; topicId: string; description: string; raisedDate: string; impact: string; owner: string; plannedResolveDate: string; measures: string; status: '未解决' | '处理中' | '已解决'; actualResolveDate: string; resolution: string; version: number; createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string }
export interface ProjectActivity { records: ProgressRecord[]; issues: ProjectIssue[] }
export interface Evaluation { outcomeName?: string; unit?: string; fundingSource?: string; metricCode: string; metricName: string; metricCategory: MetricCategory; outcomeCategory?: string; requiredValue?: number; actualValue: number; hasActual?: boolean; difference?: number; completionRate?: number; met?: boolean; hasRequirement: boolean; targetDate?: string; calculationStrategy?: string; pending?: boolean }
export interface ProjectSummary extends Project { latestProgress?: string; funding: FundingSummary[]; health: HealthAssessment; currentStage?: string; riskLevel?: RiskLevel; needsAttention?: boolean; currentMilestone?: string; nextMilestoneName?: string; nextMilestoneDate?: string; nextMilestoneStatus?: MilestoneStatus; timeProgress?: number; fundingCompletionRate?: number; fundingMet?: boolean; outcomeCompletionRate?: number; outcomeMet?: boolean; lastStatusAt?: string }
export interface FundingSummary { source: string; label: string; budget: string; actual: string; remaining: string; updatedOn?: string; rate?: number }
export interface HealthAssessment { status: string; reasons: string[] }
export interface DetailRecord { id: string; kind: string; topicId: string; name: string; number: string; category: string; requirement: string; progress: string; progressPercent: string; date: string; deadline: string; reference: string; nationalBudget: string; selfBudget: string; matchingBudget: string; nationalActual: string; selfActual: string; matchingActual: string; legacyRequirementId: number; version: number; updatedBy: string; updatedAt: string }
export interface ProjectDetail { workflowInitializationRequired?: boolean; detailRecords?: DetailRecord[]; funding: FundingSummary[]; health: HealthAssessment; project: Project; milestones: Milestone[]; requirements: Requirement[]; actuals: Actual[]; statuses: StatusRecord[]; evaluations: Evaluation[]; plan?: ProjectPlan }
export interface ProjectFilters {
 managerId?: string; workView?: string; specificType?: string; keyword: string; projectClassification: string; projectType: string; supervisingUnit: string; projectSource: string; projectStatus: string; responsibleDepartment: string; projectManager: string; projectYear: string; undertakingRole: string; undertakingCompany: string; technicalDirection: string; hasMatching: string; healthStatus: string; plannedStartFrom: string; plannedEndTo: string; tagIds?:string; chokePoint?:string; broadImpact?:string; latestStatusFrom?:string; latestStatusTo?:string; archived: string; sortBy: string; sortOrder: 'asc' | 'desc'; page: number; pageSize: number
}
export type LedgerFilterOptions = Record<'projectClassification' | 'projectType' | 'supervisingUnit' | 'projectSource' | 'projectStatus' | 'responsibleDepartment' | 'projectManager' | 'projectYear' | 'undertakingRole' | 'undertakingCompany' | 'technicalDirection' | 'hasMatching' | 'healthStatus', string[]>
export interface ProjectListResult { items: ProjectSummary[]; total: number; page: number; pageSize: number }
export interface TodoItem { project: Project; milestone: Milestone; overdueDays: number; dueDate: string }
export interface TodoResult { items: TodoItem[]; total: number; page: number; pageSize: number; asOfDate: string }
export interface DictionaryData { importRoles?:string[]; deletePolicy?:string; milestoneStatuses?: string[]; outcomeCategories?: string[] }

export interface AuditEntry { id: number; objectType: string; action: string; operator: string; operatorName: string; operatedAt: string; changes: Array<{ field: string; before: string; after: string }> }
export interface ReportGroup { name: string; projects: number; riskProjects: number; overdueProjects: number; missingPlanProjects: number; unmetProjects: number; companyBudget: string; budgetKnown: number; funding: Array<{ source: string; budget: string; actual: string; budgetKnown: number; actualKnown: number; rate?: number }> }
export interface ProjectReport { asOfDate: string; total: ReportGroup; groups: ReportGroup[] }
