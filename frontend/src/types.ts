export type UserRole = 'admin' | 'user'

export interface User { id?: string; username: string; name: string; role: UserRole; status?: '启用' | '停用'; password?: string }
export type MilestoneStatus = '未开始' | '进行中' | '已完成' | '已延期' | '已取消'
export type RiskLevel = '无风险' | '低' | '中' | '高'
export type MetricCategory = '经费' | '成果'
export type TargetMode = '累计目标' | '区间增量'
export type Comparison = '大于等于' | '小于等于' | '等于'

export interface ProjectIdentity { projectName: string; successDate: string }
export interface Project {
projectClassification?: string; wbs?: string; applicationDate?: string; acceptanceDate?: string; projectStatus?: string; leadUnit?: string; principalInvestigator?: string; topicLeadUnit?: string; topicLeader?: string; undertakingCompany?: string; technicalDirection?: string; introduction?: string; researchContent?: string; managementAgency?: string; nationalFunding?: string; selfFunding?: string; matchingFunding?: string; companyNationalFunding?: string; companySelfFunding?: string; companyMatchingFunding?: string; hasMatching?: string; healthStatus?: string; healthReason?: string;

  projectName: string; projectCode?: string; province?: string; projectSource?: string; projectType?: string
  specificType?: string; projectYear?: number; responsibleDepartment?: string; projectManager?: string
  leadParticipatingUnits?: string; totalFunding?: string; companyTotalFunding?: string
  plannedStartDate?: string; plannedEndDate?: string; successDate?: string; undertakingRole?: string
  internalSupportDepartment?: string; externalSupportDepartment?: string; supervisingUnit?: string; archived?: boolean
  createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string; version?: number
}
export interface Milestone { successDate: string; id: number; projectName: string; name: string; plannedDate: string; actualCompletionDate?: string; status: MilestoneStatus; sortOrder: number; description?: string; version?: number }
export interface Requirement { successDate: string; fundingSource?: string; id: number; projectName: string; milestoneId?: number; targetDate: string; metricCode: string; metricCategory: MetricCategory; outcomeCategory?: string; targetValue: number; targetMode: TargetMode; comparison: Comparison; calculationStrategy: string; description?: string; version?: number }
export interface Actual { successDate: string; fundingSource?: string; id: number; projectName: string; occurredDate: string; metricCode: string; metricCategory: MetricCategory; outcomeCategory?: string; actualValue: number; description?: string; dataSource?: string; reference?: string; version?: number }
export interface StatusRecord { successDate: string; id: number; projectName: string; recordedAt: string; projectStage: string; riskLevel: RiskLevel; needsAttention: boolean; currentSituation: string; riskDescription?: string; actionsTaken?: string; actionResult?: string; nextPlan?: string; version?: number }
export interface Evaluation { fundingSource?: string; metricCode: string; metricName: string; metricCategory: MetricCategory; outcomeCategory?: string; requiredValue?: number; actualValue: number; difference?: number; completionRate?: number; met?: boolean; hasRequirement: boolean; targetDate?: string; calculationStrategy?: string; pending?: boolean }
export interface ProjectSummary extends Project { funding: FundingSummary[]; health: HealthAssessment; currentStage?: string; riskLevel?: RiskLevel; needsAttention?: boolean; currentMilestone?: string; nextMilestoneName?: string; nextMilestoneDate?: string; nextMilestoneStatus?: MilestoneStatus; timeProgress?: number; fundingCompletionRate?: number; fundingMet?: boolean; outcomeCompletionRate?: number; outcomeMet?: boolean; lastStatusAt?: string }
export interface FundingSummary { source: string; label: string; budget: string; actual: string; remaining: string; rate?: number }
export interface HealthAssessment { status: string; reasons: string[] }
export interface ProjectDetail { funding: FundingSummary[]; health: HealthAssessment; project: Project; milestones: Milestone[]; requirements: Requirement[]; actuals: Actual[]; statuses: StatusRecord[]; evaluations: Evaluation[] }
export interface ProjectFilters {
 keyword: string; projectClassification: string; projectType: string; supervisingUnit: string; projectSource: string; projectStatus: string; responsibleDepartment: string; projectManager: string; projectYear: string; undertakingRole: string; undertakingCompany: string; technicalDirection: string; hasMatching: string; healthStatus: string; plannedStartFrom: string; plannedEndTo: string; archived: string; sortBy: string; sortOrder: 'asc' | 'desc'; page: number; pageSize: number
}
export type LedgerFilterOptions = Record<'projectClassification' | 'projectType' | 'supervisingUnit' | 'projectSource' | 'projectStatus' | 'responsibleDepartment' | 'projectManager' | 'projectYear' | 'undertakingRole' | 'undertakingCompany' | 'technicalDirection' | 'hasMatching' | 'healthStatus', string[]>
export interface ProjectListResult { items: ProjectSummary[]; total: number; page: number; pageSize: number }
export interface DictionaryData { milestoneStatuses?: string[]; outcomeCategories?: string[] }
