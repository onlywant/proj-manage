package app

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
	Name     string `json:"name"`
	Role     string `json:"role"`
	Status   string `json:"status"`
}

type Dictionary struct {
	ImportRoles       []string `json:"importRoles"`
	DeletePolicy      string   `json:"deletePolicy"`
	MilestoneStatuses []string `json:"milestoneStatuses"`
	OutcomeCategories []string `json:"outcomeCategories"`
}

type Project struct {
	SerialNo            string     `json:"serialNo"`
	MatchingUnit        string     `json:"matchingUnit"`
	Notes               string     `json:"notes"`
	ReportingDate       string     `json:"reportingDate"`
	DecisionDate        string     `json:"decisionDate"`
	ConfidentialityDate string     `json:"confidentialityDate"`
	EstablishmentDate   string     `json:"establishmentDate"`
	StartDate           string     `json:"startDate"`
	PlannedMidtermDate  string     `json:"plannedMidtermDate"`
	ActualMidtermDate   string     `json:"actualMidtermDate"`
	ActualEndDate       string     `json:"actualEndDate"`
	ChokePoint          string     `json:"chokePoint"`
	BroadImpact         string     `json:"broadImpact"`
	Tags                []Tag      `json:"tags,omitempty"`
	Stop                *StopEvent `json:"stop,omitempty"`
	StateEvidence       string     `json:"stateEvidence"`

	ID                        string `json:"projectId"`
	ManagerID                 string `json:"managerId"`
	ProjectName               string `json:"projectName"`
	ProjectNo                 string `json:"projectNo"`
	Region                    string `json:"region"`
	Source                    string `json:"source"`
	Type                      string `json:"type"`
	SpecificType              string `json:"specificType"`
	ProjectYear               int    `json:"projectYear"`
	ResponsibleDepartment     string `json:"responsibleDepartment"`
	Owner                     string `json:"owner"`
	LeadParticipatingUnits    string `json:"leadParticipatingUnits"`
	TotalFunding              string `json:"totalFunding"`
	CompanyTotalFunding       string `json:"companyTotalFunding"`
	PlannedStartDate          string `json:"plannedStartDate"`
	PlannedEndDate            string `json:"plannedEndDate"`
	SuccessDate               string `json:"successDate"`
	Role                      string `json:"role"`
	InternalSupportDepartment string `json:"internalSupportDepartment"`
	ExternalSupportDepartment string `json:"externalSupportDepartment"`
	SupervisingUnit           string `json:"supervisingUnit"`
	Archived                  bool   `json:"archived"`
	CreatedBy                 string `json:"createdBy"`
	CreatedAt                 string `json:"createdAt"`
	UpdatedBy                 string `json:"updatedBy"`
	UpdatedAt                 string `json:"updatedAt"`
	Version                   int64  `json:"version"`
	ProjectClassification     string `json:"projectClassification"`
	WBS                       string `json:"wbs"`
	ApplicationDate           string `json:"applicationDate"`
	AcceptanceDate            string `json:"acceptanceDate"`
	ProjectStatus             string `json:"projectStatus"`
	LeadUnit                  string `json:"leadUnit"`
	PrincipalInvestigator     string `json:"principalInvestigator"`
	TopicLeadUnit             string `json:"topicLeadUnit"`
	TopicLeader               string `json:"topicLeader"`
	UndertakingCompany        string `json:"undertakingCompany"`
	TechnicalDirection        string `json:"technicalDirection"`
	Introduction              string `json:"introduction"`
	ResearchContent           string `json:"researchContent"`
	ManagementAgency          string `json:"managementAgency"`
	NationalFunding           string `json:"nationalFunding"`
	SelfFunding               string `json:"selfFunding"`
	MatchingFunding           string `json:"matchingFunding"`
	CompanyNationalFunding    string `json:"companyNationalFunding"`
	CompanySelfFunding        string `json:"companySelfFunding"`
	CompanyMatchingFunding    string `json:"companyMatchingFunding"`
	HasMatching               string `json:"hasMatching"`
	HealthStatus              string `json:"healthStatus"`
	HealthReason              string `json:"healthReason"`
}

type Milestone struct {
	SuccessDate          string `json:"successDate"`
	ID                   int64  `json:"id"`
	ProjectName          string `json:"projectName"`
	Name                 string `json:"name"`
	PlannedDate          string `json:"plannedDate"`
	ActualCompletionDate string `json:"actualCompletionDate"`
	Status               string `json:"status"`
	SortOrder            int    `json:"sortOrder"`
	WeightBasisPoints    *int   `json:"weightBasisPoints,omitempty"`
	Description          string `json:"description"`
	CreatedBy            string `json:"createdBy"`
	CreatedAt            string `json:"createdAt"`
	UpdatedBy            string `json:"updatedBy"`
	UpdatedAt            string `json:"updatedAt"`
	Version              int64  `json:"version"`
}

type PlanTemplate struct {
	ID          int64              `json:"id"`
	Name        string             `json:"name"`
	ProjectType string             `json:"projectType"`
	Description string             `json:"description"`
	Version     int64              `json:"version"`
	CreatedBy   string             `json:"createdBy"`
	CreatedAt   string             `json:"createdAt"`
	UpdatedBy   string             `json:"updatedBy"`
	UpdatedAt   string             `json:"updatedAt"`
	Nodes       []PlanTemplateNode `json:"nodes,omitempty"`
}

type PlanTemplateNode struct {
	ID          int64  `json:"id"`
	TemplateID  int64  `json:"templateId"`
	Phase       string `json:"phase"`
	Name        string `json:"name"`
	SortOrder   int    `json:"sortOrder"`
	Description string `json:"description"`
}

type ProjectPlan struct {
	InitializationRequired bool              `json:"initializationRequired"`
	ID                     int64             `json:"id"`
	ProjectID              string            `json:"projectId"`
	TemplateID             *int64            `json:"templateId,omitempty"`
	TemplateName           string            `json:"templateName"`
	Nodes                  []PlanNode        `json:"nodes"`
	Workflow               *StandardWorkflow `json:"workflow,omitempty"`
}

type PlanNode struct {
	FollowupID         int64        `json:"followupId,omitempty"`
	ID                 int64        `json:"id"`
	PlanID             int64        `json:"planId"`
	Phase              string       `json:"phase"`
	Name               string       `json:"name"`
	SortOrder          int          `json:"sortOrder"`
	PlannedEndDate     string       `json:"plannedEndDate"`
	ActualStartDate    string       `json:"actualStartDate"`
	ActualEndDate      string       `json:"actualEndDate"`
	Status             string       `json:"status"`
	CompletionResult   string       `json:"completionResult"`
	CompletionEvidence string       `json:"completionEvidence"`
	BlockedReason      string       `json:"blockedReason"`
	CancelledReason    string       `json:"cancelledReason"`
	Version            int64        `json:"version"`
	Actions            []PlanAction `json:"actions,omitempty"`
	StandardCode       string       `json:"standardCode,omitempty"`
	EventReason        string       `json:"eventReason,omitempty"`
	Skipped            bool         `json:"-"`
	ApplicationResult  string       `json:"applicationResult,omitempty"`
	ExecutionChoice    string       `json:"executionChoice,omitempty"`
}

type PlanAction struct {
	ID             int64  `json:"id"`
	NodeID         int64  `json:"nodeId"`
	Name           string `json:"name"`
	PlannedEndDate string `json:"plannedEndDate"`
	ActualEndDate  string `json:"actualEndDate"`
	Status         string `json:"status"`
	Result         string `json:"result"`
	NextPlan       string `json:"nextPlan"`
	Reference      string `json:"reference"`
	Version        int64  `json:"version"`
	CreatedBy      string `json:"createdBy"`
	CreatedAt      string `json:"createdAt"`
	UpdatedBy      string `json:"updatedBy"`
	UpdatedAt      string `json:"updatedAt"`
	Standard       bool   `json:"standard,omitempty"`
}

type MetricDefinition struct {
	Code               string `json:"code"`
	Name               string `json:"name"`
	Category           string `json:"category"`
	Unit               string `json:"unit"`
	Precision          int    `json:"precision"`
	DefaultAggregation string `json:"defaultAggregation"`
	Enabled            bool   `json:"enabled"`
}

type Requirement struct {
	OutcomeName         string  `json:"outcomeName"`
	Unit                string  `json:"unit"`
	SuccessDate         string  `json:"successDate"`
	FundingSource       string  `json:"fundingSource"`
	ID                  int64   `json:"id"`
	ProjectName         string  `json:"projectName"`
	MilestoneID         *int64  `json:"milestoneId,omitempty"`
	TargetDate          string  `json:"targetDate"`
	MetricCode          string  `json:"metricCode"`
	OutcomeCategory     string  `json:"outcomeCategory"`
	TargetValue         float64 `json:"targetValue"`
	TargetMode          string  `json:"targetMode"`
	Comparison          string  `json:"comparison"`
	CalculationStrategy string  `json:"calculationStrategy"`
	Description         string  `json:"description"`
	CreatedBy           string  `json:"createdBy"`
	CreatedAt           string  `json:"createdAt"`
	UpdatedBy           string  `json:"updatedBy"`
	UpdatedAt           string  `json:"updatedAt"`
	Version             int64   `json:"version"`
}

type Actual struct {
	OutcomeName     string  `json:"outcomeName"`
	Unit            string  `json:"unit"`
	SuccessDate     string  `json:"successDate"`
	FundingSource   string  `json:"fundingSource"`
	ID              int64   `json:"id"`
	ProjectName     string  `json:"projectName"`
	OccurredDate    string  `json:"occurredDate"`
	MetricCode      string  `json:"metricCode"`
	OutcomeCategory string  `json:"outcomeCategory"`
	Value           float64 `json:"value"`
	Description     string  `json:"description"`
	Source          string  `json:"source"`
	Reference       string  `json:"reference"`
	CreatedBy       string  `json:"createdBy"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedBy       string  `json:"updatedBy"`
	UpdatedAt       string  `json:"updatedAt"`
	Version         int64   `json:"version"`
}

type StatusRecord struct {
	RiskClosedDate   string `json:"riskClosedDate"`
	SuccessDate      string `json:"successDate"`
	ID               int64  `json:"id"`
	ProjectName      string `json:"projectName"`
	RecordedAt       string `json:"recordedAt"`
	Stage            string `json:"stage"`
	RiskLevel        string `json:"riskLevel"`
	NeedsAttention   bool   `json:"needsAttention"`
	CurrentSituation string `json:"currentSituation"`
	RiskDescription  string `json:"riskDescription"`
	ActionTaken      string `json:"actionTaken"`
	ActionResult     string `json:"actionResult"`
	NextPlan         string `json:"nextPlan"`
	CreatedBy        string `json:"createdBy"`
	CreatedAt        string `json:"createdAt"`
	UpdatedBy        string `json:"updatedBy"`
	UpdatedAt        string `json:"updatedAt"`
	Version          int64  `json:"version"`
}

type Evaluation struct {
	OutcomeName         string   `json:"outcomeName"`
	Unit                string   `json:"unit"`
	HasActual           bool     `json:"hasActual"`
	FundingSource       string   `json:"fundingSource"`
	MetricCode          string   `json:"metricCode"`
	OutcomeCategory     string   `json:"outcomeCategory,omitempty"`
	RequiredValue       *float64 `json:"requiredValue"`
	ActualValue         float64  `json:"actualValue"`
	Difference          *float64 `json:"difference"`
	CompletionRate      *float64 `json:"completionRate"`
	Met                 *bool    `json:"met"`
	TargetDate          string   `json:"targetDate,omitempty"`
	CalculationStrategy string   `json:"calculationStrategy,omitempty"`
	Comparison          string   `json:"comparison,omitempty"`
}

type ProjectDetail struct {
	WorkflowInitializationRequired bool             `json:"workflowInitializationRequired"`
	DetailRecords                  []DetailRecord   `json:"detailRecords"`
	FundingEntries                 []FundingEntry   `json:"fundingEntries"`
	Stops                          []StopEvent      `json:"stops"`
	Tags                           []Tag            `json:"tags"`
	Funding                        []FundingSummary `json:"funding"`
	Project                        Project          `json:"project"`
	Milestones                     []Milestone      `json:"milestones"`
	Requirements                   []Requirement    `json:"requirements"`
	Actuals                        []Actual         `json:"actuals"`
	Statuses                       []StatusRecord   `json:"statuses"`
	Evaluation                     []Evaluation     `json:"evaluation"`
	Health                         HealthAssessment `json:"health"`
	AsOfDate                       string           `json:"asOfDate"`
}
