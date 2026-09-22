export type UserRole = 'admin' | 'user'

export interface User { id?: string; username: string; name: string; role: UserRole; status?: '启用' | '停用'; password?: string }
export type MilestoneStatus = '未开始' | '进行中' | '已完成' | '已延期' | '已取消'
export type RiskLevel = '无风险' | '低' | '中' | '高'
export type MetricCategory = '经费' | '成果'
export type TargetMode = '累计目标' | '区间增量'
export type Comparison = '大于等于' | '小于等于' | '等于'

export interface Project {
  projectName: string; projectCode?: string; province?: string; projectSource?: string; projectType?: string
  specificType?: string; projectYear?: number; responsibleDepartment?: string; projectManager?: string
  leadParticipatingUnits?: string; totalFundingCents?: number; contractAmountCents?: number
  plannedStartDate?: string; plannedEndDate?: string; successDate?: string; undertakingRole?: string
  internalSupportDepartment?: string; externalSupportDepartment?: string; supervisingUnit?: string; archived?: boolean
  createdBy?: string; createdAt?: string; updatedBy?: string; updatedAt?: string; version?: number
}
export interface Milestone { id: number; projectName: string; name: string; plannedDate: string; actualCompletionDate?: string; status: MilestoneStatus; sortOrder: number; weight?: number; description?: string; version?: number }
export interface Requirement { id: number; projectName: string; milestoneId?: number; targetDate: string; metricCode: string; metricCategory: MetricCategory; outcomeCategory?: string; targetValue: number; targetMode: TargetMode; comparison: Comparison; calculationStrategy: string; description?: string; version?: number }
export interface Actual { id: number; projectName: string; occurredDate: string; metricCode: string; metricCategory: MetricCategory; outcomeCategory?: string; actualValue: number; description?: string; dataSource?: string; reference?: string; version?: number }
export interface StatusRecord { id: number; projectName: string; recordedAt: string; projectStage: string; riskLevel: RiskLevel; needsAttention: boolean; currentSituation: string; riskDescription?: string; actionsTaken?: string; actionResult?: string; nextPlan?: string; version?: number }
export interface Evaluation { metricCode: string; metricName: string; metricCategory: MetricCategory; outcomeCategory?: string; requiredValue?: number; actualValue: number; difference?: number; completionRate?: number; met?: boolean; hasRequirement: boolean; targetDate?: string; calculationStrategy?: string; pending?: boolean }
export interface ProjectSummary extends Project { currentStage?: string; riskLevel?: RiskLevel; needsAttention?: boolean; currentMilestone?: string; nextMilestoneName?: string; nextMilestoneDate?: string; nextMilestoneStatus?: MilestoneStatus; timeProgress?: number; fundingCompletionRate?: number; fundingMet?: boolean; outcomeCompletionRate?: number; outcomeMet?: boolean; lastStatusAt?: string }
export interface ProjectDetail { project: Project; milestones: Milestone[]; requirements: Requirement[]; actuals: Actual[]; statuses: StatusRecord[]; evaluations: Evaluation[] }
export interface ProjectFilters {
  keyword: string; province: string; projectYear: string; projectType: string; specificType: string
  responsibleDepartment: string; projectManager: string; plannedStartFrom: string; plannedEndTo: string
  currentStage: string; riskLevel: string; needsAttention: string; milestoneStatus: string; delayed: string
  nextMilestoneFrom: string; nextMilestoneTo: string; hasFundingRequirement: string; hasOutcomeRequirement: string
  fundingRateMin: string; fundingRateMax: string; fundingMet: string; outcomeCategory: string
  outcomeRateMin: string; outcomeRateMax: string; outcomeMet: string; statusUpdatedFrom: string
  statusUpdatedTo: string; archived: string; sortBy: string; sortOrder: 'asc' | 'desc'; page: number; pageSize: number
}
export interface ProjectListResult { items: ProjectSummary[]; total: number; page: number; pageSize: number }
export interface DictionaryData { provinces?: string[]; projectTypes?: string[]; projectStages?: string[]; riskLevels?: string[]; milestoneStatuses?: string[]; outcomeCategories?: string[] }
