package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const projectColumns = `project_name,project_no,region,source,type,specific_type,project_year,responsible_department,owner,lead_participating_units,total_funding,company_total_funding,planned_start_date,planned_end_date,success_date,role,internal_support_department,external_support_department,supervising_unit,archived,created_by,created_at,updated_by,updated_at,version,project_classification,wbs,application_date,acceptance_date,project_status,lead_unit,principal_investigator,topic_lead_unit,topic_leader,undertaking_company,technical_direction,introduction,research_content,management_agency,national_funding,self_funding,matching_funding,company_national_funding,company_self_funding,company_matching_funding,has_matching,health_status,health_reason`

type scanner interface{ Scan(...any) error }

func scanProject(row scanner) (Project, error) {
	var p Project
	err := row.Scan(&p.ProjectName, &p.ProjectNo, &p.Region, &p.Source, &p.Type, &p.SpecificType, &p.ProjectYear, &p.ResponsibleDepartment, &p.Owner, &p.LeadParticipatingUnits, &p.TotalFunding, &p.CompanyTotalFunding, &p.PlannedStartDate, &p.PlannedEndDate, &p.SuccessDate, &p.Role, &p.InternalSupportDepartment, &p.ExternalSupportDepartment, &p.SupervisingUnit, &p.Archived, &p.CreatedBy, &p.CreatedAt, &p.UpdatedBy, &p.UpdatedAt, &p.Version, &p.ProjectClassification, &p.WBS, &p.ApplicationDate, &p.AcceptanceDate, &p.ProjectStatus, &p.LeadUnit, &p.PrincipalInvestigator, &p.TopicLeadUnit, &p.TopicLeader, &p.UndertakingCompany, &p.TechnicalDirection, &p.Introduction, &p.ResearchContent, &p.ManagementAgency, &p.NationalFunding, &p.SelfFunding, &p.MatchingFunding, &p.CompanyNationalFunding, &p.CompanySelfFunding, &p.CompanyMatchingFunding, &p.HasMatching, &p.HealthStatus, &p.HealthReason)
	return p, err
}
func (s *Server) getProject(name string, dates ...string) (Project, error) {
	date, err := s.resolveProjectDate(name, dates...)
	if err != nil {
		return Project{}, err
	}
	return scanProject(s.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_name=? AND success_date=?", name, date))
}
func validDate(value string, required bool) bool {
	if value == "" {
		return !required
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}
func validateProject(p *Project) error {
	p.SuccessDate = strings.TrimSpace(p.SuccessDate)
	if !validSuccessDate(p.SuccessDate) {
		return fmt.Errorf("申报成功日期不能为空，格式须为 YYYY 或 YYYY-MM-DD")
	}
	p.ProjectName = strings.TrimSpace(p.ProjectName)
	if p.ProjectName == "" {
		return fmt.Errorf("项目名称不能为空")
	}
	if p.ProjectYear < 0 || p.ProjectYear > 2200 {
		return fmt.Errorf("项目年份必须有效")
	}
	if err := validateLedger(p); err != nil {
		return err
	}
	if !validDate(p.PlannedStartDate, false) || !validDate(p.PlannedEndDate, false) {
		return fmt.Errorf("日期格式必须为 YYYY-MM-DD")
	}
	if p.PlannedStartDate != "" && p.PlannedEndDate != "" && p.PlannedStartDate > p.PlannedEndDate {
		return fmt.Errorf("计划开始日期不能晚于结束日期")
	}
	return nil
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	var p Project
	if decode(r, &p) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	if err := validateProject(&p); err != nil {
		badRequest(w, err.Error())
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	p.CreatedBy = u.Name
	p.CreatedAt = now
	p.UpdatedBy = u.Name
	p.UpdatedAt = now
	p.Version = 1
	_, err := insertProject(s.db, p)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			conflict(w, "同名同申报成功日期项目已存在")
		} else {
			internal(w, err)
		}
		return
	}
	s.audit(p.ProjectName, "project", p.ProjectName, "create", u.Name, nil, p)
	jsonOut(w, 201, p)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	original := strings.TrimSpace(r.URL.Query().Get("projectName"))
	if original == "" {
		badRequest(w, "projectName 不能为空")
		return
	}
	var p Project
	if decode(r, &p) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	if p.ProjectName == "" {
		p.ProjectName = original
	}
	if err := validateProject(&p); err != nil {
		badRequest(w, err.Error())
		return
	}
	old, err := s.getProject(original, requestProjectDate(r))
	if err == sql.ErrNoRows {
		notFound(w, "项目不存在")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE projects SET project_classification=?,wbs=?,application_date=?,acceptance_date=?,project_status=?,lead_unit=?,principal_investigator=?,topic_lead_unit=?,topic_leader=?,undertaking_company=?,technical_direction=?,introduction=?,research_content=?,management_agency=?,national_funding=?,self_funding=?,matching_funding=?,company_national_funding=?,company_self_funding=?,company_matching_funding=?,has_matching=?,health_status=?,health_reason=?,project_name=?,project_no=?,region=?,source=?,type=?,specific_type=?,project_year=?,responsible_department=?,owner=?,lead_participating_units=?,total_funding=?,company_total_funding=?,planned_start_date=?,planned_end_date=?,success_date=?,role=?,internal_support_department=?,external_support_department=?,supervising_unit=?,archived=?,updated_by=?,updated_at=?,version=version+1 WHERE project_name=? AND success_date=? AND version=?`, p.ProjectClassification, p.WBS, p.ApplicationDate, p.AcceptanceDate, p.ProjectStatus, p.LeadUnit, p.PrincipalInvestigator, p.TopicLeadUnit, p.TopicLeader, p.UndertakingCompany, p.TechnicalDirection, p.Introduction, p.ResearchContent, p.ManagementAgency, p.NationalFunding, p.SelfFunding, p.MatchingFunding, p.CompanyNationalFunding, p.CompanySelfFunding, p.CompanyMatchingFunding, p.HasMatching, p.HealthStatus, p.HealthReason, p.ProjectName, p.ProjectNo, p.Region, p.Source, p.Type, p.SpecificType, p.ProjectYear, p.ResponsibleDepartment, p.Owner, p.LeadParticipatingUnits, p.TotalFunding, p.CompanyTotalFunding, p.PlannedStartDate, p.PlannedEndDate, p.SuccessDate, p.Role, p.InternalSupportDepartment, p.ExternalSupportDepartment, p.SupervisingUnit, p.Archived, u.Name, now, original, old.SuccessDate, p.Version)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			conflict(w, "同名同申报成功日期项目已存在")
		} else {
			internal(w, err)
		}
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		conflict(w, "项目已被其他用户修改，请刷新后重试")
		return
	}
	if p.ProjectName != original || p.SuccessDate != old.SuccessDate {
		if _, err = tx.Exec("UPDATE audit_logs SET project_name=?,project_success_date=? WHERE project_name=? AND project_success_date=?", p.ProjectName, p.SuccessDate, original, old.SuccessDate); err != nil {
			internal(w, err)
			return
		}
	}
	p.CreatedAt = old.CreatedAt
	p.CreatedBy = old.CreatedBy
	p.UpdatedAt = now
	p.UpdatedBy = u.Name
	p.Version++
	if err = insertAudit(tx, p.ProjectName, "project", p.ProjectName, "update", u.Name, old, p); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, p)
}

func (s *Server) renameProject(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, "admin", "user"); !ok {
		return
	}
	var q struct {
		ProjectName    string `json:"projectName"`
		SuccessDate    string `json:"successDate"`
		NewProjectName string `json:"newProjectName"`
		Version        int64  `json:"version"`
	}
	if decode(r, &q) != nil || !validSuccessDate(q.SuccessDate) {
		badRequest(w, "请求格式错误")
		return
	}
	p, err := s.getProject(strings.TrimSpace(q.ProjectName), q.SuccessDate)
	if err == sql.ErrNoRows {
		notFound(w, "项目不存在")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	p.ProjectName = strings.TrimSpace(q.NewProjectName)
	p.Version = q.Version
	b, _ := json.Marshal(p)
	r.Body = http.NoBody
	clone := r.Clone(r.Context())
	clone.URL.RawQuery = "projectName=" + url.QueryEscape(q.ProjectName) + "&successDate=" + url.QueryEscape(q.SuccessDate)
	clone.Body = newJSONBody(b)
	s.updateProject(w, clone)
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin")
	if !ok {
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("projectName"))
	if name == "" {
		badRequest(w, "projectName 不能为空")
		return
	}
	res, err := s.db.Exec("DELETE FROM projects WHERE project_name=? AND success_date=?", name, requestProjectDate(r))
	if err != nil {
		internal(w, err)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		notFound(w, "项目不存在")
		return
	}
	s.audit(name, "project", name, "delete", u.Name, nil, nil, requestProjectDate(r))
	jsonOut(w, 200, map[string]string{"status": "deleted"})
}
func (s *Server) clearProjects(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin")
	if !ok {
		return
	}
	res, err := s.db.Exec("DELETE FROM projects")
	if err != nil {
		internal(w, err)
		return
	}
	n, _ := res.RowsAffected()
	s.audit("", "project", "*", "clear", u.Name, nil, map[string]int64{"deleted": n})
	jsonOut(w, 200, map[string]any{"status": "deleted", "deleted": n})
}

type ProjectListItem struct {
	FundingEvaluations []Evaluation     `json:"fundingEvaluations"`
	Funding            []FundingSummary `json:"funding"`
	Health             HealthAssessment `json:"health"`
	Project            Project          `json:"project"`
	CurrentStatus      *StatusRecord    `json:"currentStatus"`
	NextMilestone      *Milestone       `json:"nextMilestone"`
	TimeProgress       *float64         `json:"timeProgress"`
	FundingEvaluation  *Evaluation      `json:"fundingEvaluation"`
	OutcomeEvaluations []Evaluation     `json:"outcomeEvaluations"`
	milestones         []Milestone
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	q := r.URL.Query()
	where := []string{"1=1"}
	args := []any{}
	filters := []struct{ key, col string }{{"region", "region"}, {"type", "type"}, {"specificType", "specific_type"}, {"responsibleDepartment", "responsible_department"}, {"owner", "owner"}, {"projectClassification", "project_classification"}, {"supervisingUnit", "supervising_unit"}, {"projectSource", "source"}, {"projectStatus", "project_status"}, {"undertakingRole", "role"}, {"undertakingCompany", "undertaking_company"}, {"technicalDirection", "technical_direction"}, {"hasMatching", "has_matching"}}
	for _, f := range filters {
		if v := q.Get(f.key); v != "" {
			where = append(where, f.col+"=?")
			args = append(args, v)
		}
	}
	if v := q.Get("keyword"); v != "" {
		where = append(where, "(project_name LIKE ? OR project_no LIKE ? OR wbs LIKE ?)")
		args = append(args, "%"+v+"%", "%"+v+"%", "%"+v+"%")
	}
	if v := q.Get("projectYear"); v != "" {
		where = append(where, "project_year=?")
		args = append(args, v)
	}
	if v := q.Get("archived"); v != "" {
		where = append(where, "archived=?")
		args = append(args, v == "true")
	}
	if v := q.Get("plannedStartFrom"); v != "" {
		where = append(where, "planned_start_date>=?")
		args = append(args, v)
	}
	if v := q.Get("plannedStartTo"); v != "" {
		where = append(where, "planned_start_date<=?")
		args = append(args, v)
	}
	if v := q.Get("plannedEndFrom"); v != "" {
		where = append(where, "planned_end_date>=?")
		args = append(args, v)
	}
	if v := q.Get("plannedEndTo"); v != "" {
		where = append(where, "planned_end_date<=?")
		args = append(args, v)
	}
	rows, err := s.db.Query("SELECT "+projectColumns+" FROM projects WHERE "+strings.Join(where, " AND "), args...)
	if err != nil {
		internal(w, err)
		return
	}
	projects := []Project{}
	for rows.Next() {
		p, e := scanProject(rows)
		if e == nil {
			projects = append(projects, p)
		}
	}
	rows.Close()
	asOf := q.Get("asOfDate")
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	if !validDate(asOf, true) {
		badRequest(w, "统计日期格式必须为 YYYY-MM-DD")
		return
	}
	items := make([]ProjectListItem, 0, len(projects))
	for _, p := range projects {
		item := s.enrichProject(p, asOf)
		item.FundingEvaluation = nil
		for i := range item.FundingEvaluations {
			if item.FundingEvaluations[i].FundingSource == q.Get("fundingSource") || q.Get("fundingSource") == "" && item.FundingEvaluations[i].FundingSource == "national" {
				item.FundingEvaluation = &item.FundingEvaluations[i]
				break
			}
		}
		if !matchesDerived(item, q) {
			continue
		}
		items = append(items, item)
	}
	sortProjectItems(items, q.Get("sortBy"), q.Get("sortOrder") == "desc")
	if q.Get("namesOnly") == "true" {
		names := make([]ProjectIdentity, len(items))
		for i, item := range items {
			names[i] = ProjectIdentity{item.Project.ProjectName, item.Project.SuccessDate}
		}
		jsonOut(w, 200, names)
		return
	}
	page := positiveInt(q.Get("page"), 1)
	pageSize := positiveInt(q.Get("pageSize"), 20)
	if pageSize > 200 {
		pageSize = 200
	}
	total := len(items)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	jsonOut(w, 200, map[string]any{"items": items[start:end], "total": total, "page": page, "pageSize": pageSize, "asOfDate": asOf})
}

func (s *Server) enrichProject(p Project, asOf string) ProjectListItem {
	item := ProjectListItem{Project: p, OutcomeEvaluations: []Evaluation{}}
	statuses, _ := s.fetchStatuses(p.ProjectName, p.SuccessDate)
	for i := range statuses {
		if len(statuses[i].RecordedAt) >= 10 && statuses[i].RecordedAt[:10] <= asOf {
			item.CurrentStatus = &statuses[i]
			break
		}
	}
	milestones, _ := s.fetchMilestones(p.ProjectName, p.SuccessDate)
	item.milestones = milestones
	for i := range milestones {
		if milestones[i].Status != "已完成" && milestones[i].Status != "已取消" && (item.NextMilestone == nil || milestones[i].PlannedDate < item.NextMilestone.PlannedDate) {
			m := milestones[i]
			item.NextMilestone = &m
		}
	}
	if p.PlannedStartDate != "" && p.PlannedEndDate != "" && p.PlannedEndDate > p.PlannedStartDate {
		a, _ := time.Parse("2006-01-02", p.PlannedStartDate)
		b, _ := time.Parse("2006-01-02", p.PlannedEndDate)
		d, _ := time.Parse("2006-01-02", asOf)
		rate := d.Sub(a).Hours() / b.Sub(a).Hours()
		if rate < 0 {
			rate = 0
		}
		if rate > 1 {
			rate = 1
		}
		item.TimeProgress = &rate
	}
	evals, _ := s.calculate(p.ProjectName, asOf, p.SuccessDate)
	for i := range evals {
		e := evals[i]
		if e.MetricCode == "funding" {
			item.FundingEvaluation = &e
			item.FundingEvaluations = append(item.FundingEvaluations, e)
		} else {
			item.OutcomeEvaluations = append(item.OutcomeEvaluations, e)
		}
	}
	actuals, _ := s.fetchActuals(p.ProjectName, p.SuccessDate)
	item.Funding = fundingSummary(p, actuals, asOf)
	item.Health = assessHealth(p, milestones, statuses, evals, asOf, actuals)
	return item
}
func matchesDerived(x ProjectListItem, q mapQuery) bool {
	if v := q.Get("healthStatus"); v != "" && x.Health.Status != v {
		return false
	}
	stage := x.Project.ProjectStatus
	if x.CurrentStatus != nil && x.CurrentStatus.Stage != "" {
		stage = x.CurrentStatus.Stage
	}
	if v := q.Get("stage"); v != "" && stage != v {
		return false
	}
	if v := q.Get("riskLevel"); v != "" && (x.CurrentStatus == nil || x.CurrentStatus.RiskLevel != v) {
		return false
	}
	if v := q.Get("needsAttention"); v != "" && (x.CurrentStatus == nil || x.CurrentStatus.NeedsAttention != (v == "true")) {
		return false
	}
	if v := q.Get("milestoneStatus"); v != "" {
		found := false
		for i := range x.milestones {
			found = found || x.milestones[i].Status == v
		}
		if !found {
			return false
		}
	}
	overdueFilter := q.Get("milestoneOverdue")
	if overdueFilter == "" {
		overdueFilter = q.Get("delayed")
	}
	if v := overdueFilter; v != "" {
		overdue := false
		for i := range x.milestones {
			m := x.milestones[i]
			overdue = overdue || (m.PlannedDate < time.Now().Format("2006-01-02") && m.Status != "已完成" && m.Status != "已取消")
		}
		if overdue != (v == "true") {
			return false
		}
	}
	if v := q.Get("nextMilestoneFrom"); v != "" && (x.NextMilestone == nil || x.NextMilestone.PlannedDate < v) {
		return false
	}
	if v := q.Get("nextMilestoneTo"); v != "" && (x.NextMilestone == nil || x.NextMilestone.PlannedDate > v) {
		return false
	}
	if v := q.Get("hasFundingRequirement"); v != "" {
		has := x.FundingEvaluation != nil && x.FundingEvaluation.RequiredValue != nil
		if has != (v == "true") {
			return false
		}
	}
	if v := q.Get("fundingMet"); v != "" {
		if x.FundingEvaluation == nil || x.FundingEvaluation.Met == nil || *x.FundingEvaluation.Met != (v == "true") {
			return false
		}
	}
	if !rateWithin(x.FundingEvaluation, q.Get("fundingRateMin"), q.Get("fundingRateMax")) {
		return false
	}
	category := q.Get("outcomeCategory")
	matchingOutcomes := x.OutcomeEvaluations
	if category != "" {
		matchingOutcomes = nil
		for i := range x.OutcomeEvaluations {
			if x.OutcomeEvaluations[i].OutcomeCategory == category {
				matchingOutcomes = append(matchingOutcomes, x.OutcomeEvaluations[i])
			}
		}
	}
	if v := q.Get("hasOutcomeRequirement"); v != "" {
		has := false
		for i := range matchingOutcomes {
			has = has || matchingOutcomes[i].RequiredValue != nil
		}
		if has != (v == "true") {
			return false
		}
	}
	if v := q.Get("outcomeMet"); v != "" {
		found := false
		for i := range matchingOutcomes {
			found = found || (matchingOutcomes[i].Met != nil && *matchingOutcomes[i].Met == (v == "true"))
		}
		if !found {
			return false
		}
	}
	if q.Get("outcomeRateMin") != "" || q.Get("outcomeRateMax") != "" {
		found := false
		for i := range matchingOutcomes {
			e := matchingOutcomes[i]
			found = found || rateWithin(&e, q.Get("outcomeRateMin"), q.Get("outcomeRateMax"))
		}
		if !found {
			return false
		}
	}
	statusFrom := q.Get("latestStatusFrom")
	if statusFrom == "" {
		statusFrom = q.Get("statusUpdatedFrom")
	}
	statusTo := q.Get("latestStatusTo")
	if statusTo == "" {
		statusTo = q.Get("statusUpdatedTo")
	}
	if v := statusFrom; v != "" && (x.CurrentStatus == nil || x.CurrentStatus.RecordedAt < v) {
		return false
	}
	if v := statusTo; v != "" && (x.CurrentStatus == nil || x.CurrentStatus.RecordedAt > v+"T23:59:59Z") {
		return false
	}
	return true
}

type mapQuery interface{ Get(string) string }

func rateWithin(e *Evaluation, min, max string) bool {
	if min == "" && max == "" {
		return true
	}
	if e == nil || e.CompletionRate == nil {
		return false
	}
	if min != "" {
		v, _ := strconv.ParseFloat(min, 64)
		if *e.CompletionRate < v {
			return false
		}
	}
	if max != "" {
		v, _ := strconv.ParseFloat(max, 64)
		if *e.CompletionRate > v {
			return false
		}
	}
	return true
}
func sortProjectItems(xs []ProjectListItem, by string, desc bool) {
	sort.SliceStable(xs, func(i, j int) bool {
		a, b := xs[i], xs[j]
		if desc {
			a, b = b, a
		}
		less := false
		switch by {
		case "projectYear":
			less = a.Project.ProjectYear < b.Project.ProjectYear
		case "plannedEndDate":
			less = a.Project.PlannedEndDate < b.Project.PlannedEndDate
		case "nextMilestoneDate":
			less = dateOf(a.NextMilestone) < dateOf(b.NextMilestone)
		case "riskLevel":
			less = riskRank(a.CurrentStatus) < riskRank(b.CurrentStatus)
		case "fundingCompletionRate":
			less = rateOf(a.FundingEvaluation) < rateOf(b.FundingEvaluation)
		case "latestStatusAt":
			less = statusDate(a.CurrentStatus) < statusDate(b.CurrentStatus)
		default:
			less = a.Project.ProjectName < b.Project.ProjectName
		}
		return less
	})
}
func dateOf(m *Milestone) string {
	if m == nil {
		return "9999-12-31"
	}
	return m.PlannedDate
}
func statusDate(s *StatusRecord) string {
	if s == nil {
		return ""
	}
	return s.RecordedAt
}
func riskRank(s *StatusRecord) int {
	if s == nil {
		return -1
	}
	return map[string]int{"无风险": 0, "低": 1, "中": 2, "高": 3}[s.RiskLevel]
}
func rateOf(e *Evaluation) float64 {
	if e == nil || e.CompletionRate == nil {
		return -1
	}
	return *e.CompletionRate
}

func (s *Server) projectDetail(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	name := r.URL.Query().Get("projectName")
	p, err := s.getProject(name, requestProjectDate(r))
	if err == sql.ErrNoRows {
		notFound(w, "项目不存在")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	asOf := r.URL.Query().Get("asOfDate")
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	ms, _ := s.fetchMilestones(name, p.SuccessDate)
	reqs, _ := s.fetchRequirements(name, p.SuccessDate)
	actuals, _ := s.fetchActuals(name, p.SuccessDate)
	statuses, _ := s.fetchStatuses(name, p.SuccessDate)
	evals, err := s.calculate(name, asOf, p.SuccessDate)
	if err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, ProjectDetail{Funding: fundingSummary(p, actuals, asOf), Project: p, Milestones: ms, Requirements: reqs, Actuals: actuals, Statuses: statuses, Evaluation: evals, AsOfDate: asOf, Health: assessHealth(p, ms, statuses, evals, asOf, actuals)})
}

func positiveInt(raw string, fallback int) int {
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return fallback
	}
	return v
}
func (s *Server) audit(projectName, objectType, recordKey, action, operator string, before, after any, dates ...string) {
	_, _ = s.db.Exec("INSERT INTO audit_logs(project_name,project_success_date,object_type,record_key,action,operator,operated_at,before_json,after_json) VALUES(?,?,?,?,?,?,?,?,?)", projectName, auditProjectDate(before, after, dates...), objectType, recordKey, action, operator, time.Now().UTC().Format(time.RFC3339Nano), jsonString(before), jsonString(after))
}
func insertAudit(tx *sql.Tx, projectName, objectType, recordKey, action, operator string, before, after any, dates ...string) error {
	_, err := tx.Exec("INSERT INTO audit_logs(project_name,project_success_date,object_type,record_key,action,operator,operated_at,before_json,after_json) VALUES(?,?,?,?,?,?,?,?,?)", projectName, auditProjectDate(before, after, dates...), objectType, recordKey, action, operator, time.Now().UTC().Format(time.RFC3339Nano), jsonString(before), jsonString(after))
	return err
}
func jsonString(v any) any {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return string(b)
}

type byteReadCloser struct{ *strings.Reader }

func (b byteReadCloser) Close() error     { return nil }
func newJSONBody(b []byte) byteReadCloser { return byteReadCloser{strings.NewReader(string(b))} }

type projectExecer interface {
	Exec(string, ...any) (sql.Result, error)
}

func insertProject(db projectExecer, p Project) (sql.Result, error) {
	return db.Exec(`INSERT INTO projects(project_name,project_no,region,source,type,specific_type,project_year,responsible_department,owner,lead_participating_units,total_funding,company_total_funding,planned_start_date,planned_end_date,success_date,role,internal_support_department,external_support_department,supervising_unit,archived,created_by,created_at,updated_by,updated_at,version,project_classification,wbs,application_date,acceptance_date,project_status,lead_unit,principal_investigator,topic_lead_unit,topic_leader,undertaking_company,technical_direction,introduction,research_content,management_agency,national_funding,self_funding,matching_funding,company_national_funding,company_self_funding,company_matching_funding,has_matching,health_status,health_reason) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, p.ProjectName, p.ProjectNo, p.Region, p.Source, p.Type, p.SpecificType, p.ProjectYear, p.ResponsibleDepartment, p.Owner, p.LeadParticipatingUnits, p.TotalFunding, p.CompanyTotalFunding, p.PlannedStartDate, p.PlannedEndDate, p.SuccessDate, p.Role, p.InternalSupportDepartment, p.ExternalSupportDepartment, p.SupervisingUnit, p.Archived, p.CreatedBy, p.CreatedAt, p.UpdatedBy, p.UpdatedAt, p.Version, p.ProjectClassification, p.WBS, p.ApplicationDate, p.AcceptanceDate, p.ProjectStatus, p.LeadUnit, p.PrincipalInvestigator, p.TopicLeadUnit, p.TopicLeader, p.UndertakingCompany, p.TechnicalDirection, p.Introduction, p.ResearchContent, p.ManagementAgency, p.NationalFunding, p.SelfFunding, p.MatchingFunding, p.CompanyNationalFunding, p.CompanySelfFunding, p.CompanyMatchingFunding, p.HasMatching, p.HealthStatus, p.HealthReason)
}
