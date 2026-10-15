package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/shopspring/decimal"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

type scanner interface{ Scan(...any) error }
type projectExecer interface {
	Exec(string, ...any) (sql.Result, error)
}
type mapQuery interface{ Get(string) string }

func scanProject(row scanner) (Project, error) {
	var p Project
	v := reflect.ValueOf(&p).Elem()
	args := []any{}
	for _, i := range projectFields {
		args = append(args, v.Field(i).Addr().Interface())
	}
	err := row.Scan(args...)
	return p, err
}
func (s *Server) getProject(name string) (Project, error) {
	return scanProject(s.db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_name=?", name))
}
func validDate(v string, required bool) bool {
	if v == "" {
		return !required
	}
	t, e := time.Parse("2006-01-02", v)
	return e == nil && t.Format("2006-01-02") == v
}
func validateProject(p *Project) error {
	p.ProjectName = strings.TrimSpace(p.ProjectName)
	if p.ProjectName == "" || len([]rune(p.ProjectName)) > 300 {
		return fmt.Errorf("项目名称必填且最多300字")
	}
	if p.ProjectYear != 0 && (p.ProjectYear < 1900 || p.ProjectYear > 2200) {
		return fmt.Errorf("项目年份须为1900至2200或留空")
	}
	today := time.Now().In(exportZone).Format("2006-01-02")
	v := reflect.ValueOf(p).Elem()
	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := t.Field(i).Name
		if strings.HasSuffix(field, "Date") {
			raw := v.Field(i).String()
			if !validDate(raw, false) {
				return fmt.Errorf("%s日期无效", field)
			}
			if !strings.HasPrefix(field, "Planned") && raw > today {
				return fmt.Errorf("实际日期不能晚于今天")
			}
		}
	}
	for _, amount := range []*string{&p.TotalFunding, &p.NationalFunding, &p.SelfFunding, &p.MatchingFunding} {
		*amount = strings.TrimSpace(*amount)
		if *amount != "" {
			d, e := decimal.NewFromString(*amount)
			if e != nil || d.IsNegative() || d.Exponent() < -6 || d.GreaterThan(decimal.NewFromInt(999999999999999)) {
				return fmt.Errorf("资金金额须为非负万元数，最多六位小数")
			}
			*amount = d.String()
		}
	}
	if p.HasMatching != "" && p.HasMatching != "是" && p.HasMatching != "否" {
		return fmt.Errorf("是否有国网配套须为是、否或留空")
	}
	return nil
}
func (s *Server) validateProjectStatus(status string) error {
	return validateProjectStatus(status)
}
func insertProjectRecord(db projectExecer, p Project) (sql.Result, error) {
	v := reflect.ValueOf(p)
	args := []any{}
	for _, i := range projectFields {
		args = append(args, v.Field(i).Interface())
	}
	return db.Exec("INSERT INTO projects("+projectColumns+") VALUES("+strings.TrimRight(strings.Repeat("?,", len(args)), ",")+")", args...)
}
func insertProject(db projectExecer, p Project) (sql.Result, error) {
	res, e := insertProjectRecord(db, p)
	if e == nil {
		e = initializeWorkflow(db, p)
	}
	return res, e
}
func updateProjectRecord(db projectExecer, p Project, expected int64) (sql.Result, error) {
	v := reflect.ValueOf(p)
	sets := []string{}
	args := []any{}
	for j, i := range projectFields {
		if projectColumnNames[j] == "project_id" {
			continue
		}
		sets = append(sets, projectColumnNames[j]+"=?")
		args = append(args, v.Field(i).Interface())
	}
	args = append(args, p.ID, expected)
	return db.Exec("UPDATE projects SET "+strings.Join(sets, ",")+" WHERE project_id=? AND version=?", args...)
}
func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r)
	if !ok {
		return
	}
	var p Project
	if decode(r, &p) != nil {
		badRequest(w, "项目数据无效")
		return
	}
	if e := validateProject(&p); e != nil {
		badRequest(w, e.Error())
		return
	}
	if p.ProjectStatus == "" {
		p.ProjectStatus = "申报中"
	}
	if e := s.validateProjectStatus(p.ProjectStatus); e != nil {
		badRequest(w, e.Error())
		return
	}
	manager, e := s.resolveManager(p.ManagerID)
	if e != nil {
		badRequest(w, e.Error())
		return
	}
	p.ManagerID = manager
	p.ID = "p-" + token()
	p.CreatedBy = u.ID
	p.UpdatedBy = u.ID
	p.CreatedAt = nowRFC()
	p.UpdatedAt = p.CreatedAt
	p.Version = 1
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	if _, e = insertProject(tx, p); e != nil {
		writeConstraint(w, e)
		return
	}
	if e = writeStatusHistory(tx, p, p.ProjectStatus, todayBusiness(), "建档", u.ID); e == nil {
		e = insertAudit(tx, p.ProjectName, "project", p.ID, "create", u.ID, nil, p)
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 201, p)
}
func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	u, _ := s.auth(r)
	old, e := projectByID(s.db, r.URL.Query().Get("projectId"))
	if e != nil {
		notFound(w, "项目不存在")
		return
	}
	var patch map[string]json.RawMessage
	if decode(r, &patch) != nil {
		badRequest(w, "项目数据无效")
		return
	}
	raw, _ := json.Marshal(old)
	base := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &base)
	for k, v := range patch {
		if k != "projectId" && k != "createdAt" && k != "createdBy" && k != "tags" {
			base[k] = v
		}
	}
	raw, _ = json.Marshal(base)
	var p Project
	if e = json.Unmarshal(raw, &p); e != nil {
		badRequest(w, "项目数据无效")
		return
	}
	if p.Version != old.Version {
		conflict(w, "项目已更新，请刷新后重试")
		return
	}
	if e = validateProject(&p); e != nil {
		badRequest(w, e.Error())
		return
	}
	if e = s.validateProjectStatus(p.ProjectStatus); e != nil {
		badRequest(w, e.Error())
		return
	}
	p.ManagerID, e = s.resolveManager(p.ManagerID)
	if e != nil {
		badRequest(w, e.Error())
		return
	}
	p.UpdatedBy = u.ID
	p.UpdatedAt = nowRFC()
	p.Version++
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := updateProjectRecord(tx, p, old.Version)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	if !changed(res) {
		conflict(w, "项目已更新")
		return
	}
	if p.ProjectStatus != old.ProjectStatus {
		e = writeStatusHistory(tx, p, p.ProjectStatus, todayBusiness(), "手动修改", u.ID)
	}
	if e == nil {
		e = syncStandardPlanDates(tx, p, u.ID, p.UpdatedAt)
	}
	if e == nil {
		e = autoInitializeAcceptedProject(tx, p, u.ID, p.UpdatedAt)
	}
	if e == nil {
		e = insertAudit(tx, p.ProjectName, "project", p.ID, "update", u.ID, old, p)
	}
	if e == nil {
		e = tx.Commit()
	}
	if e != nil {
		internal(w, e)
		return
	}
	p.Tags, _ = readProjectTags(s.db, p.ID)
	jsonOut(w, 200, p)
}
func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin")
	if !ok {
		return
	}
	p, e := projectByID(s.db, r.URL.Query().Get("projectId"))
	if e != nil {
		notFound(w, "项目不存在")
		return
	}
	expected, _ := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
	if expected != p.Version {
		conflict(w, "项目已更新")
		return
	}
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	if e = insertAudit(tx, p.ProjectName, "project", p.ID, "delete", u.ID, p, nil); e != nil {
		internal(w, e)
		return
	}
	res, e := tx.Exec("DELETE FROM projects WHERE project_id=? AND version=?", p.ID, expected)
	if e != nil {
		internal(w, e)
		return
	}
	if !changed(res) {
		conflict(w, "项目已更新")
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, nil)
}
func writeStatusHistory(tx *sql.Tx, p Project, status, date, reason, operator string) error {
	if err := validateProjectStatus(status); err != nil {
		return err
	}
	_, e := tx.Exec("INSERT INTO project_status_history(project_id,status,effective_date,reason,operator,recorded_at) VALUES(?,?,?,?,?,?)", p.ID, status, date, reason, operator, nowRFC())
	return e
}
func projectAt(db businessReader, p Project, asOf string) (Project, error) {
	var status string
	e := db.QueryRow("SELECT status FROM project_status_history WHERE project_id=? AND effective_date<=? ORDER BY effective_date DESC,id DESC LIMIT 1", p.ID, asOf).Scan(&status)
	if e != nil && e != sql.ErrNoRows {
		return p, e
	}
	if e == nil {
		p.ProjectStatus = status
	} else {
		p.ProjectStatus = ""
	}
	p.Tags, e = readProjectTags(db, p.ID)
	return p, e
}
func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	asOf := r.URL.Query().Get("asOfDate")
	if asOf == "" {
		asOf = time.Now().In(exportZone).Format("2006-01-02")
	}
	if !validDate(asOf, true) {
		badRequest(w, "统计日期无效")
		return
	}
	rows, e := s.db.Query("SELECT " + projectColumns + " FROM projects ORDER BY project_name")
	if e != nil {
		internal(w, e)
		return
	}
	ps := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			rows.Close()
			internal(w, err)
			return
		}
		ps = append(ps, p)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		internal(w, e)
		return
	}
	items := []ProjectListItem{}
	for _, p := range ps {
		p, e = projectAt(s.db, p, asOf)
		if e != nil {
			internal(w, e)
			return
		}
		item := ProjectListItem{Project: p}
		item.ProgressNodes, item.ProgressIndex, item.CurrentNode, e = s.projectLedgerProgress(p.ID)
		if e != nil {
			internal(w, e)
			return
		}
		if e = s.db.QueryRow(`SELECT COUNT(*) FROM project_issues WHERE project_id=? AND json_extract(payload,'$.status') IN ('未解决','处理中')`, p.ID).Scan(&item.IssueCount); e != nil {
			internal(w, e)
			return
		}
		records, err := fetchProgress(s.db, p.ID)
		if err != nil {
			internal(w, err)
			return
		}
		for _, v := range records {
			if v.RecordedAt[:10] <= asOf {
				item.LatestProgress = v.CurrentSituation
				item.LastStatusAt = v.RecordedAt
				break
			}
		}
		if matchesProject(p, r.URL.Query()) {
			items = append(items, item)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].Project.ProjectName, items[j].Project.ProjectName
		if r.URL.Query().Get("sortOrder") == "desc" {
			return a > b
		}
		return a < b
	})
	page, size := positiveInt(r.URL.Query().Get("page"), 1), positiveInt(r.URL.Query().Get("pageSize"), 200)
	if size > 200 {
		size = 200
	}
	start := (page - 1) * size
	if start > len(items) {
		start = len(items)
	}
	end := start + size
	if end > len(items) {
		end = len(items)
	}
	jsonOut(w, 200, map[string]any{"items": items[start:end], "total": len(items), "page": page, "pageSize": size})
}

// projectLedgerProgress aligns every project to the same serial main workflow.
// Periodic followups and inserted event nodes do not consume a ledger position.
func (s *Server) projectLedgerProgress(projectID string) ([]string, int, string, error) {
	canonical := []struct{ code, name string }{
		{"reporting", "申报报备"}, {"duplication_check", "查重"}, {"decision", "申报决策"}, {"submission", "正式提交"}, {"application_result", "申报结果"},
		{"confidentiality", "签署保密协议书"}, {"establishment", "建项"}, {"midterm", "中期"}, {"closing", "结题"}, {"acceptance", "验收"}, {"evaluation", "评价"},
	}
	var planID int64
	if err := s.db.QueryRow("SELECT id FROM project_plans WHERE project_id=?", projectID).Scan(&planID); err == sql.ErrNoRows {
		return make([]string, len(canonical)), 0, "", nil
	} else if err != nil {
		return nil, 0, "", err
	}
	rows, err := s.db.Query(`SELECT standard_code,status FROM plan_nodes WHERE plan_id=? AND standard_code NOT LIKE 'followup_%' AND event_reason=''`, planID)
	if err != nil {
		return nil, 0, "", err
	}
	defer rows.Close()
	byCode := map[string]string{}
	for rows.Next() {
		var code, status string
		if err = rows.Scan(&code, &status); err != nil {
			return nil, 0, "", err
		}
		byCode[code] = status
	}
	if err = rows.Err(); err != nil {
		return nil, 0, "", err
	}
	if len(byCode) == 0 {
		return make([]string, len(canonical)), 0, "", nil
	}
	states := make([]string, len(canonical))
	current := ""
	index := len(states)
	for i, node := range canonical {
		status, exists := byCode[node.code]
		states[i] = status
		if states[i] == "" {
			states[i] = "未开始"
		}
		if exists && current == "" && status != "已完成" && status != "已跳过" && status != "已取消" {
			current = node.name
			index = i
		}
	}
	return states, index, current, nil
}
func matchesProject(p Project, q mapQuery) bool {
	fields := map[string]string{"projectClassification": p.ProjectClassification, "type": p.Type, "projectType": p.Type, "specificType": p.SpecificType, "supervisingUnit": p.SupervisingUnit, "projectSource": p.Source, "projectStatus": p.ProjectStatus, "responsibleDepartment": p.ResponsibleDepartment, "projectManager": p.Owner, "managerId": p.ManagerID, "projectYear": strconv.Itoa(p.ProjectYear), "undertakingRole": p.Role}
	for k, v := range fields {
		if f := strings.TrimSpace(q.Get(k)); f != "" && !strings.Contains(strings.ToLower(v), strings.ToLower(f)) {
			return false
		}
	}
	if k := strings.TrimSpace(q.Get("keyword")); k != "" && !strings.Contains(strings.ToLower(p.ProjectName+" "+p.ProjectNo+" "+p.WBS), strings.ToLower(k)) {
		return false
	}
	return true
}
func (s *Server) projectDetail(w http.ResponseWriter, r *http.Request) {
	asOf := r.URL.Query().Get("asOfDate")
	if asOf == "" {
		asOf = time.Now().In(exportZone).Format("2006-01-02")
	}
	if !validDate(asOf, true) {
		badRequest(w, "统计日期无效")
		return
	}
	d, e := loadProjectDetail(s.db, r.URL.Query().Get("projectId"), asOf)
	if e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, d)
}
func loadProjectDetail(db businessReader, id, asOf string) (ProjectDetail, error) {
	d := ProjectDetail{AsOfDate: asOf}
	var e error
	d.Project, e = scanProject(db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_id=?", id))
	if e != nil {
		return d, e
	}
	d.Project, e = projectAt(db, d.Project, asOf)
	if e != nil {
		return d, e
	}
	d.ModuleRecords, e = fetchModuleRecords(db, id)
	if e != nil {
		return d, e
	}
	d.Plan, e = readProjectPlan(db, id)
	if e != nil {
		return d, e
	}
	d.Activity, e = fetchActivity(db, id)
	if e != nil {
		return d, e
	}
	d.WorkflowInitializationRequired = d.Plan.InitializationRequired
	return d, nil
}
func positiveInt(s string, fallback int) int {
	v, e := strconv.Atoi(s)
	if e != nil || v < 1 {
		return fallback
	}
	return v
}
func insertAudit(tx *sql.Tx, name, kind, key, action, operator string, before, after any) error {
	var id string
	if name != "" {
		if e := tx.QueryRow("SELECT project_id FROM projects WHERE project_name=?", name).Scan(&id); e != nil {
			return e
		}
	}
	_, e := tx.Exec("INSERT INTO audit_logs(project_id,project_name,object_type,record_key,action,operator,operated_at,before_json,after_json) VALUES(?,?,?,?,?,?,?,?,?)", id, name, kind, key, action, operator, nowRFC(), jsonString(before), jsonString(after))
	return e
}
func jsonString(v any) any {
	if v == nil {
		return nil
	}
	b, _ := json.Marshal(v)
	return string(b)
}
