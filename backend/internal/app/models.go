package app

import "encoding/json"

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
	ProjectStatuses   []string `json:"projectStatuses"`
	OutcomeCategories []string `json:"outcomeCategories"`
}
type Project struct {
	SerialNo            string `json:"serialNo"`
	MatchingUnit        string `json:"matchingUnit"`
	Notes               string `json:"notes"`
	ReportingDate       string `json:"reportingDate"`
	DecisionDate        string `json:"decisionDate"`
	ConfidentialityDate string `json:"confidentialityDate"`
	EstablishmentDate   string `json:"establishmentDate"`
	StartDate           string `json:"startDate"`
	PlannedMidtermDate  string `json:"plannedMidtermDate"`
	ActualMidtermDate   string `json:"actualMidtermDate"`
	ActualEndDate       string `json:"actualEndDate"`
	ChokePoint          string `json:"chokePoint"`
	BroadImpact         string `json:"broadImpact"`
	Tags                []Tag  `json:"tags,omitempty"`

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
	PlannedEndDate            string `json:"plannedEndDate"`
	SuccessDate               string `json:"successDate"`
	Role                      string `json:"role"`
	InternalSupportDepartment string `json:"internalSupportDepartment"`
	ExternalSupportDepartment string `json:"externalSupportDepartment"`
	SupervisingUnit           string `json:"supervisingUnit"`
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
	UndertakingCompany        string `json:"undertakingCompany"`
	TechnicalDirection        string `json:"technicalDirection"`
	Introduction              string `json:"introduction"`
	ResearchContent           string `json:"researchContent"`
	ManagementAgency          string `json:"managementAgency"`
	NationalFunding           string `json:"nationalFunding"`
	SelfFunding               string `json:"selfFunding"`
	MatchingFunding           string `json:"matchingFunding"`
	HasMatching               string `json:"hasMatching"`
}

type ProjectPlan struct {
	InitializationRequired bool              `json:"initializationRequired"`
	ID                     int64             `json:"id"`
	ProjectID              string            `json:"projectId"`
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

type ProjectDetail struct {
	Project                        Project         `json:"project"`
	ModuleRecords                  []ModuleRecord  `json:"moduleRecords"`
	Plan                           ProjectPlan     `json:"plan"`
	Activity                       ProjectActivity `json:"activity"`
	AsOfDate                       string          `json:"asOfDate"`
	WorkflowInitializationRequired bool            `json:"workflowInitializationRequired"`
}
type ProjectActivity struct {
	Records []ProgressRecord `json:"records"`
	Issues  []ProjectIssue   `json:"issues"`
}
type ProjectListItem struct {
	Project        Project  `json:"project"`
	LatestProgress string   `json:"latestProgress"`
	LastStatusAt   string   `json:"lastStatusAt"`
	ProgressNodes  []string `json:"progressNodes"`
	ProgressIndex  int      `json:"progressIndex"`
	CurrentNode    string   `json:"currentNode"`
	IssueCount     int      `json:"issueCount"`
}
type AuditEntry struct {
	ID           int64           `json:"id"`
	ObjectType   string          `json:"objectType"`
	RecordKey    string          `json:"recordKey"`
	Action       string          `json:"action"`
	Operator     string          `json:"operator"`
	OperatorName string          `json:"operatorName"`
	OperatedAt   string          `json:"operatedAt"`
	Before       json.RawMessage `json:"before,omitempty"`
	After        json.RawMessage `json:"after,omitempty"`
	Changes      []AuditChange   `json:"changes"`
}
