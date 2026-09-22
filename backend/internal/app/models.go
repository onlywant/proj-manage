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
	Provinces         []string `json:"provinces"`
	ProjectTypes      []string `json:"projectTypes"`
	Stages            []string `json:"stages"`
	RiskLevels        []string `json:"riskLevels"`
	MilestoneStatuses []string `json:"milestoneStatuses"`
	OutcomeCategories []string `json:"outcomeCategories"`
}

type Project struct {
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
	TotalFundingCents         int64  `json:"totalFundingCents"`
	ContractAmountCents       int64  `json:"contractAmountCents"`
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
}

type Milestone struct {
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
	ID                  int64  `json:"id"`
	ProjectName         string `json:"projectName"`
	MilestoneID         *int64 `json:"milestoneId,omitempty"`
	TargetDate          string `json:"targetDate"`
	MetricCode          string `json:"metricCode"`
	OutcomeCategory     string `json:"outcomeCategory"`
	TargetValue         int64  `json:"targetValue"`
	TargetMode          string `json:"targetMode"`
	Comparison          string `json:"comparison"`
	CalculationStrategy string `json:"calculationStrategy"`
	Description         string `json:"description"`
	CreatedBy           string `json:"createdBy"`
	CreatedAt           string `json:"createdAt"`
	UpdatedBy           string `json:"updatedBy"`
	UpdatedAt           string `json:"updatedAt"`
	Version             int64  `json:"version"`
}

type Actual struct {
	ID              int64  `json:"id"`
	ProjectName     string `json:"projectName"`
	OccurredDate    string `json:"occurredDate"`
	MetricCode      string `json:"metricCode"`
	OutcomeCategory string `json:"outcomeCategory"`
	Value           int64  `json:"value"`
	Description     string `json:"description"`
	Source          string `json:"source"`
	Reference       string `json:"reference"`
	CreatedBy       string `json:"createdBy"`
	CreatedAt       string `json:"createdAt"`
	UpdatedBy       string `json:"updatedBy"`
	UpdatedAt       string `json:"updatedAt"`
	Version         int64  `json:"version"`
}

type StatusRecord struct {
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
	MetricCode          string   `json:"metricCode"`
	OutcomeCategory     string   `json:"outcomeCategory,omitempty"`
	RequiredValue       *int64   `json:"requiredValue"`
	ActualValue         int64    `json:"actualValue"`
	Difference          *int64   `json:"difference"`
	CompletionRate      *float64 `json:"completionRate"`
	Met                 *bool    `json:"met"`
	TargetDate          string   `json:"targetDate,omitempty"`
	CalculationStrategy string   `json:"calculationStrategy,omitempty"`
	Comparison          string   `json:"comparison,omitempty"`
}

type ProjectDetail struct {
	Project      Project        `json:"project"`
	Milestones   []Milestone    `json:"milestones"`
	Requirements []Requirement  `json:"requirements"`
	Actuals      []Actual       `json:"actuals"`
	Statuses     []StatusRecord `json:"statuses"`
	Evaluation   []Evaluation   `json:"evaluation"`
	AsOfDate     string         `json:"asOfDate"`
}
