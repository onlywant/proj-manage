package app

import (
	"sort"
	"strconv"
	"time"

	"github.com/shopspring/decimal"
)

func matchesWorkView(p ProjectListItem, view string) bool {
	switch view {
	case "missing_plan":
		for _, m := range p.milestones {
			if m.Status != "已取消" && m.PlannedDate == "" {
				return true
			}
		}
		return false
	case "overdue":
		for _, m := range p.milestones {
			if milestoneOverdue(m, p.AsOfDate) {
				return true
			}
		}
		return false
	case "unmet":
		for _, e := range append(append([]Evaluation{}, p.FundingEvaluations...), p.OutcomeEvaluations...) {
			if e.Met != nil && !*e.Met {
				return true
			}
		}
		return false
	case "open_risk":
		return p.OpenRisks > 0
	case "stale":
		if p.Project.Archived {
			return false
		}
		if p.CurrentStatus == nil {
			return true
		}
		asOf, _ := time.Parse("2006-01-02", p.AsOfDate)
		updated, _ := time.Parse("2006-01-02", p.CurrentStatus.RecordedAt[:10])
		return asOf.Sub(updated).Hours() >= 30*24
	default:
		return true
	}
}

type ReportGroup struct {
	Name                string          `json:"name"`
	Projects            int             `json:"projects"`
	RiskProjects        int             `json:"riskProjects"`
	OverdueProjects     int             `json:"overdueProjects"`
	MissingPlanProjects int             `json:"missingPlanProjects"`
	UnmetProjects       int             `json:"unmetProjects"`
	CompanyBudget       string          `json:"companyBudget"`
	BudgetKnown         int             `json:"budgetKnown"`
	Funding             []ReportFunding `json:"funding"`
}
type ReportFunding struct {
	Source      string   `json:"source"`
	Budget      string   `json:"budget"`
	Actual      string   `json:"actual"`
	BudgetKnown int      `json:"budgetKnown"`
	ActualKnown int      `json:"actualKnown"`
	Rate        *float64 `json:"rate"`
}
type ProjectReport struct {
	AsOfDate string        `json:"asOfDate"`
	Total    ReportGroup   `json:"total"`
	Groups   []ReportGroup `json:"groups"`
}

func reportGroupName(p Project, group string) string {
	var name string
	switch group {
	case "year":
		if p.ProjectYear != 0 {
			name = strconv.Itoa(p.ProjectYear)
		}
	case "department":
		name = p.ResponsibleDepartment
	case "manager":
		name = p.ManagerID
	case "status":
		name = p.ProjectStatus
	case "role":
		name = p.Role
	case "classification":
		name = p.ProjectClassification
	case "supervisingUnit":
		name = p.SupervisingUnit
	case "source":
		name = p.Source
	case "owner":
		name = p.Owner
	case "specificType":
		name = p.SpecificType
	default:
		name = p.Type
	}
	if name == "" {
		name = "未填写"
	}
	return name
}
func addReportProject(group *ReportGroup, p ProjectListItem) {
	group.Projects++
	if p.OpenRisks > 0 {
		group.RiskProjects++
	}
	if matchesWorkView(p, "overdue") {
		group.OverdueProjects++
	}
	if matchesWorkView(p, "missing_plan") {
		group.MissingPlanProjects++
	}
	if matchesWorkView(p, "unmet") {
		group.UnmetProjects++
	}
	if budget, err := decimal.NewFromString(p.Project.CompanyTotalFunding); err == nil {
		old, _ := decimal.NewFromString(group.CompanyBudget)
		group.CompanyBudget = old.Add(budget).String()
		group.BudgetKnown++
	}
	if len(group.Funding) == 0 {
		group.Funding = []ReportFunding{{Source: "national", Budget: "0", Actual: "0"}, {Source: "self", Budget: "0", Actual: "0"}, {Source: "matching", Budget: "0", Actual: "0"}}
	}
	for i, f := range p.Funding {
		if i >= len(group.Funding) {
			break
		}
		row := &group.Funding[i]
		if b, err := decimal.NewFromString(f.Budget); err == nil {
			old, _ := decimal.NewFromString(row.Budget)
			row.Budget = old.Add(b).String()
			row.BudgetKnown++
		}
		if a, err := decimal.NewFromString(f.Actual); err == nil {
			old, _ := decimal.NewFromString(row.Actual)
			row.Actual = old.Add(a).String()
			row.ActualKnown++
		}
		row.Rate = nil
		if row.ActualKnown == group.Projects && row.BudgetKnown == group.Projects {
			b, _ := decimal.NewFromString(row.Budget)
			if b.IsPositive() {
				a, _ := decimal.NewFromString(row.Actual)
				v, _ := a.Div(b).Float64()
				row.Rate = &v
			}
		}
	}
}
func projectReport(items []ProjectListItem, by, asOf string) ProjectReport {
	report := ProjectReport{AsOfDate: asOf, Total: ReportGroup{Name: "合计", CompanyBudget: "0"}, Groups: []ReportGroup{}}
	groups := map[string]*ReportGroup{}
	for _, p := range items {
		addReportProject(&report.Total, p)
		name := reportGroupName(p.Project, by)
		if groups[name] == nil {
			groups[name] = &ReportGroup{Name: name, CompanyBudget: "0"}
		}
		addReportProject(groups[name], p)
	}
	names := []string{}
	for name := range groups {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		report.Groups = append(report.Groups, *groups[name])
	}
	return report
}
