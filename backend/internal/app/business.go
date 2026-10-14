package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

type Tag struct {
	ID       int64    `json:"id"`
	Category string   `json:"category"`
	Name     string   `json:"name"`
	Aliases  []string `json:"aliases"`
	Version  int64    `json:"version"`
}
type StopEvent struct {
	ID             int64  `json:"id"`
	ProjectName    string `json:"projectName"`
	PreviousStatus string `json:"previousStatus"`
	Reason         string `json:"reason"`
	Operator       string `json:"operator"`
	OperatedAt     string `json:"operatedAt"`
}
type FundingEntry struct {
	ID          int64  `json:"id"`
	ProjectName string `json:"projectName"`
	Date        string `json:"date"`
	Kind        string `json:"kind"`
	Scope       string `json:"scope"`
	Source      string `json:"source"`
	Amount      string `json:"amount"`
	Description string `json:"description"`
	Reference   string `json:"reference"`
	CreatedBy   string `json:"createdBy"`
	CreatedAt   string `json:"createdAt"`
	UpdatedBy   string `json:"updatedBy"`
	UpdatedAt   string `json:"updatedAt"`
	Version     int64  `json:"version"`
}
type FundingTotals struct {
	Scope      string `json:"scope"`
	Source     string `json:"source"`
	Budget     string `json:"budget"`
	Adjustment string `json:"adjustment"`
	Received   string `json:"received"`
	Spent      string `json:"spent"`
}

var extraFields = []struct{ Field, Column, Label string }{
	{"SerialNo", "serial_no", "序号"}, {"MatchingUnit", "matching_unit", "国网配套单位"}, {"Notes", "notes", "备注"},
	{"ReportingDate", "reporting_date", "申报报备时间"}, {"DecisionDate", "decision_date", "申报决策时间"}, {"ConfidentialityDate", "confidentiality_date", "签署保密协议书时间"}, {"EstablishmentDate", "establishment_date", "建项时间"}, {"StartDate", "start_date", "启动时间"},
	{"PlannedMidtermDate", "planned_midterm_date", "计划中期时间"}, {"ActualMidtermDate", "actual_midterm_date", "实际中期时间"}, {"ActualEndDate", "actual_end_date", "实际结题时间"},
	{"ChokePoint", "choke_point", "是否属于卡脖子"}, {"BroadImpact", "broad_impact", "是否属于点大面广"},
}

func (s *Server) installBusinessSchema() error {
	for _, f := range extraFields {
		var n int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('projects') WHERE name=?", f.Column).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := s.db.Exec("ALTER TABLE projects ADD COLUMN " + f.Column + " TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}
	_, err := s.db.Exec(`
 CREATE TABLE IF NOT EXISTS project_stops(id INTEGER PRIMARY KEY AUTOINCREMENT,project_name TEXT NOT NULL REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE,previous_status TEXT NOT NULL,reason TEXT NOT NULL,operator TEXT NOT NULL,operated_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS tags(id INTEGER PRIMARY KEY AUTOINCREMENT,category TEXT NOT NULL,name TEXT NOT NULL,aliases TEXT NOT NULL DEFAULT '[]',created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1,UNIQUE(category,name));
 CREATE TABLE IF NOT EXISTS tag_aliases(category TEXT NOT NULL,alias TEXT NOT NULL,tag_id INTEGER NOT NULL REFERENCES tags(id) ON DELETE CASCADE,PRIMARY KEY(category,alias));
 CREATE TABLE IF NOT EXISTS project_tags(project_name TEXT NOT NULL REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE,tag_id INTEGER NOT NULL REFERENCES tags(id),created_by TEXT NOT NULL,created_at TEXT NOT NULL,PRIMARY KEY(project_name,tag_id));
 CREATE TABLE IF NOT EXISTS funding_entries(id INTEGER PRIMARY KEY AUTOINCREMENT,project_name TEXT NOT NULL REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE,date TEXT NOT NULL,kind TEXT NOT NULL CHECK(kind IN ('budget','receipt','expense','adjustment')),scope TEXT NOT NULL CHECK(scope IN ('project','company')),source TEXT NOT NULL CHECK(source IN ('national','self','matching')),amount TEXT NOT NULL,description TEXT NOT NULL,reference TEXT NOT NULL,created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1);
 CREATE INDEX IF NOT EXISTS idx_stops_project_date ON project_stops(project_name,operated_at);
 CREATE INDEX IF NOT EXISTS idx_funding_project_date ON funding_entries(project_name,date,kind,source);
 CREATE INDEX IF NOT EXISTS idx_project_tags_tag ON project_tags(tag_id,project_name);
 CREATE INDEX IF NOT EXISTS idx_business_filters ON projects(responsible_department,manager_id,application_date,success_date);
 CREATE TABLE IF NOT EXISTS plan_templates(id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL,project_type TEXT NOT NULL,description TEXT NOT NULL DEFAULT '',created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1,UNIQUE(name,project_type));
 CREATE TABLE IF NOT EXISTS plan_template_nodes(id INTEGER PRIMARY KEY AUTOINCREMENT,template_id INTEGER NOT NULL REFERENCES plan_templates(id) ON DELETE CASCADE,phase TEXT NOT NULL DEFAULT '',name TEXT NOT NULL,sort_order INTEGER NOT NULL,description TEXT NOT NULL DEFAULT '');
 CREATE TABLE IF NOT EXISTS project_plans(id INTEGER PRIMARY KEY AUTOINCREMENT,project_id TEXT NOT NULL,template_id INTEGER REFERENCES plan_templates(id) ON DELETE SET NULL,template_name TEXT NOT NULL DEFAULT '',created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1,UNIQUE(project_id));
 CREATE TABLE IF NOT EXISTS plan_nodes(id INTEGER PRIMARY KEY AUTOINCREMENT,plan_id INTEGER NOT NULL REFERENCES project_plans(id) ON DELETE CASCADE,phase TEXT NOT NULL DEFAULT '',name TEXT NOT NULL,sort_order INTEGER NOT NULL,planned_end_date TEXT NOT NULL DEFAULT '',actual_start_date TEXT NOT NULL DEFAULT '',actual_end_date TEXT NOT NULL DEFAULT '',status TEXT NOT NULL CHECK(status IN ('未开始','进行中','已完成','已阻塞','已取消')),completion_result TEXT NOT NULL DEFAULT '',completion_evidence TEXT NOT NULL DEFAULT '',blocked_reason TEXT NOT NULL DEFAULT '',cancelled_reason TEXT NOT NULL DEFAULT '',created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1);
 CREATE TABLE IF NOT EXISTS plan_actions(id INTEGER PRIMARY KEY AUTOINCREMENT,node_id INTEGER NOT NULL REFERENCES plan_nodes(id) ON DELETE CASCADE,name TEXT NOT NULL,planned_end_date TEXT NOT NULL,actual_end_date TEXT NOT NULL DEFAULT '',status TEXT NOT NULL DEFAULT '未完成',result TEXT NOT NULL DEFAULT '',next_plan TEXT NOT NULL DEFAULT '',reference TEXT NOT NULL DEFAULT '',created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1);
 CREATE INDEX IF NOT EXISTS idx_plan_nodes_plan_order ON plan_nodes(plan_id,sort_order,id);
 CREATE INDEX IF NOT EXISTS idx_plan_actions_node_date ON plan_actions(node_id,planned_end_date,id);
 `)
	return err
}
func saveProjectExtras(db projectExecer, p Project) error {
	set := []string{}
	args := []any{}
	v := reflect.ValueOf(p)
	for _, f := range extraFields {
		set = append(set, f.Column+"=?")
		args = append(args, v.FieldByName(f.Field).String())
	}
	args = append(args, p.ProjectName)
	_, err := db.Exec("UPDATE projects SET "+strings.Join(set, ",")+" WHERE project_name=?", args...)
	return err
}
func validateExtraDates(p Project) error {
	today := time.Now().Format("2006-01-02")
	v := reflect.ValueOf(p)
	for _, f := range extraFields {
		if !strings.HasSuffix(f.Field, "Date") {
			continue
		}
		date := v.FieldByName(f.Field).String()
		if !validDate(date, false) {
			return fmt.Errorf("%s格式必须为YYYY-MM-DD", f.Label)
		}
		if f.Field != "PlannedMidtermDate" && date > today {
			return fmt.Errorf("%s不得晚于当前日期", f.Label)
		}
	}
	for _, v := range []string{p.ChokePoint, p.BroadImpact} {
		if v != "" && v != "是" && v != "否" {
			return fmt.Errorf("标签总体属性须为是、否或空白")
		}
	}
	return nil
}
func (s *Server) businessRoutes() {
	s.mux.HandleFunc("POST /api/project/stop", s.requireProjectDate(s.stopProject))
	s.mux.HandleFunc("GET /api/tags", s.listTags)
	s.mux.HandleFunc("POST /api/tags", s.saveTag)
	s.mux.HandleFunc("PUT /api/tags/{id}", s.saveTag)
	s.mux.HandleFunc("PUT /api/project/tags", s.requireProjectDate(s.assignTags))
	s.mux.HandleFunc("GET /api/project/funding", s.requireProjectDate(s.projectFunding))
	s.mux.HandleFunc("POST /api/project/funding", s.requireProjectDate(s.saveFunding))
	s.mux.HandleFunc("PUT /api/project/funding/{id}", s.requireProjectDate(s.saveFunding))
	s.mux.HandleFunc("GET /api/reports", s.businessReport)
	s.mux.HandleFunc("GET /api/project/plan", s.requireProjectPlan(s.projectPlan))
	s.mux.HandleFunc("POST /api/project/plan", s.requireProjectPlan(s.createProjectPlan))
	s.mux.HandleFunc("POST /api/project/plan/nodes", s.requireProjectPlan(s.appendPlanNode))
	s.mux.HandleFunc("POST /api/project/plan/apply", s.requireProjectPlan(s.applyProjectPlanTemplate))
	s.mux.HandleFunc("POST /api/project/plan/templates", s.requireProjectPlan(s.savePlanTemplate))
	s.mux.HandleFunc("GET /api/project/plan/templates", s.requireProjectPlan(s.listPlanTemplates))
	s.mux.HandleFunc("PUT /api/project/plan/nodes/{id}", s.requireProjectPlan(s.updatePlanNode))
	s.mux.HandleFunc("POST /api/project/plan/nodes/{id}/actions", s.requireProjectPlan(s.createPlanAction))
	s.mux.HandleFunc("PUT /api/project/plan/actions/{id}", s.requireProjectPlan(s.updatePlanAction))
	s.mux.HandleFunc("PUT /api/project/plan/followups", s.requireProjectPlan(s.configureWorkflowFollowups))
	s.mux.HandleFunc("PUT /api/project/plan/followups/{id}", s.requireProjectPlan(s.updateWorkflowFollowup))
}

func (s *Server) businessConfig() (Dictionary, error) {
	var raw string
	var d Dictionary
	err := s.db.QueryRow("SELECT payload FROM config WHERE id=1").Scan(&raw)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &d)
	}
	return d, err
}
func (s *Server) requireImport(w http.ResponseWriter, r *http.Request) (User, bool) {
	u, ok := s.require(w, r)
	if !ok {
		return u, false
	}
	d, err := s.businessConfig()
	if err != nil {
		internal(w, err)
		return u, false
	}
	// Older databases were initialized before importRoles was part of the
	// default configuration. Keep the administrator import entry usable while
	// still requiring explicit configuration for ordinary users.
	if len(d.ImportRoles) == 0 && u.Role == "admin" {
		return u, true
	}
	if len(d.ImportRoles) == 0 {
		badRequest(w, "导入角色范围尚未确认，请管理员维护导入权限配置")
		return u, false
	}
	for _, role := range d.ImportRoles {
		if role == u.Role {
			return u, true
		}
	}
	fail(w, 403, "forbidden", "当前角色无导入权限", nil)
	return u, false
}
func (s *Server) businessProject(p Project, nodes []Milestone, asOf string) Project {
	p, _ = decorateBusinessProject(s.db, p, nodes, asOf)
	return p
}

type businessReader interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func decorateBusinessProject(db businessReader, p Project, nodes []Milestone, asOf string) (Project, error) {
	p.ProjectStatus = calculatedProjectStatus(p, nodes, asOf)
	p.StateEvidence = "无有效实际完成证据"
	for _, v := range []struct{ Date, Label string }{{p.AcceptanceDate, "验收"}, {p.ActualEndDate, "结题"}, {p.ActualMidtermDate, "中期"}} {
		if v.Date != "" && v.Date <= asOf {
			p.StateEvidence = v.Label + "实际完成：" + v.Date
			break
		}
	}
	for _, m := range nodes {
		if m.ActualCompletionDate != "" && m.ActualCompletionDate <= asOf && ((p.ProjectStatus == "已验收" && m.Name == "验收") || (p.ProjectStatus == "待验收" && m.Name == "结题") || (p.ProjectStatus == "待结题" && m.Name == "中期")) {
			p.StateEvidence = m.Name + "实际完成：" + m.ActualCompletionDate
		}
	}
	// Explicit workflow confirmations take precedence over the legacy date-derived view.
	var workflowStatus, effectiveDate string
	workflowErr := db.QueryRow(`SELECT json_extract(a.after_json,'$.status'),json_extract(a.after_json,'$.effectiveDate') FROM audit_logs a JOIN project_plans p ON p.project_id=a.project_id JOIN standard_workflows f ON f.plan_id=p.id WHERE a.project_id=? AND a.object_type='workflow_status' AND json_extract(a.after_json,'$.effectiveDate')<=? ORDER BY json_extract(a.after_json,'$.effectiveDate') DESC,a.id DESC LIMIT 1`, p.ID, asOf).Scan(&workflowStatus, &effectiveDate)
	if workflowErr == nil {
		p.ProjectStatus = workflowStatus
		p.StateEvidence = "用户确认：" + effectiveDate
	}
	if workflowErr == sql.ErrNoRows && p.ProjectStatus == "待申报决策" && p.SuccessDate == "" && p.CreatedAt[:min(len(p.CreatedAt), 10)] <= asOf {
		var standard int
		if err := db.QueryRow("SELECT COUNT(*) FROM standard_workflows f JOIN project_plans p ON p.id=f.plan_id WHERE p.project_id=?", p.ID).Scan(&standard); err != nil {
			return p, err
		}
		if standard > 0 {
			p.ProjectStatus = "申报中"
			p.StateEvidence = "已建立标准申报流程"
		}
	}
	if workflowErr != nil && workflowErr != sql.ErrNoRows {
		return p, workflowErr
	}
	var stop StopEvent
	err := db.QueryRow("SELECT id,project_name,previous_status,reason,operator,operated_at FROM project_stops WHERE project_name=? AND substr(operated_at,1,10)<=? ORDER BY id DESC LIMIT 1", p.ProjectName, asOf).Scan(&stop.ID, &stop.ProjectName, &stop.PreviousStatus, &stop.Reason, &stop.Operator, &stop.OperatedAt)
	if err == nil {
		p.Stop = &stop
		p.ProjectStatus = "中止"
		p.StateEvidence = "中止：" + stop.Reason
	}
	if err != nil && err != sql.ErrNoRows {
		return p, err
	}
	p.Tags, err = readProjectTags(db, p.ProjectName)
	return p, err
}
func (s *Server) stopProject(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r)
	if !ok {
		return
	}
	var in struct {
		Version int64  `json:"version"`
		Reason  string `json:"reason"`
	}
	if decode(r, &in) != nil || strings.TrimSpace(in.Reason) == "" {
		badRequest(w, "中止必须填写原因")
		return
	}
	p, err := s.getProject(r.URL.Query().Get("projectName"))
	if err != nil {
		notFound(w, "项目不存在")
		return
	}
	nodes, err := s.fetchMilestones(p.ProjectName)
	if err != nil {
		internal(w, err)
		return
	}
	p = s.businessProject(p, nodes, time.Now().Format("2006-01-02"))
	if p.Stop != nil {
		conflict(w, "项目已中止")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	now := time.Now().In(exportZone).Format(time.RFC3339Nano)
	res, err := tx.Exec("UPDATE projects SET version=version+1,updated_by=?,updated_at=? WHERE project_name=? AND version=?", u.ID, now, p.ProjectName, in.Version)
	if err != nil {
		internal(w, err)
		return
	}
	if !changed(res) {
		conflict(w, "项目已更新，请刷新后重试")
		return
	}
	event := StopEvent{ProjectName: p.ProjectName, PreviousStatus: p.ProjectStatus, Reason: strings.TrimSpace(in.Reason), Operator: u.ID, OperatedAt: now}
	res, err = tx.Exec("INSERT INTO project_stops(project_name,previous_status,reason,operator,operated_at) VALUES(?,?,?,?,?)", event.ProjectName, event.PreviousStatus, event.Reason, u.ID, now)
	if err != nil {
		internal(w, err)
		return
	}
	event.ID, _ = res.LastInsertId()
	if err = insertAudit(tx, p.ProjectName, "stop", strconv.FormatInt(event.ID, 10), "stop", u.ID, p, event); err != nil {
		internal(w, err)
		return
	}
	if err = terminateStandardWorkflow(tx, p, u.ID, now, event.Reason); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 201, event)
}
func (s *Server) projectTags(name string) ([]Tag, error) {
	return readProjectTags(s.db, name)
}
func readProjectTags(db businessReader, name string) ([]Tag, error) {
	rows, err := db.Query("SELECT t.id,t.category,t.name,t.aliases,t.version FROM tags t JOIN project_tags p ON p.tag_id=t.id WHERE p.project_name=? ORDER BY t.category,t.name", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tag{}
	for rows.Next() {
		var t Tag
		var raw string
		if err = rows.Scan(&t.ID, &t.Category, &t.Name, &raw, &t.Version); err != nil {
			return nil, err
		}
		json.Unmarshal([]byte(raw), &t.Aliases)
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Server) listTags(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	rows, err := s.db.Query("SELECT id,category,name,aliases,version FROM tags ORDER BY category,name")
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	out := []Tag{}
	for rows.Next() {
		var t Tag
		var raw string
		if err = rows.Scan(&t.ID, &t.Category, &t.Name, &raw, &t.Version); err != nil {
			internal(w, err)
			return
		}
		json.Unmarshal([]byte(raw), &t.Aliases)
		out = append(out, t)
	}
	jsonOut(w, 200, out)
}
func tagText(v string) bool {
	return strings.TrimSpace(v) != "" && v != "否" && v != "/" && v != "—"
}
func upsertImportTag(tx *sql.Tx, category, name, operator, now string) (int64, error) {
	var id int64
	if err := tx.QueryRow("SELECT tag_id FROM tag_aliases WHERE category=? AND alias=?", category, name).Scan(&id); err == nil {
		return id, nil
	} else if err != sql.ErrNoRows {
		return 0, err
	}
	res, err := tx.Exec("INSERT INTO tags(category,name,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?)", category, name, operator, now, operator, now)
	if err != nil {
		return 0, err
	}
	id, _ = res.LastInsertId()
	_, err = tx.Exec("INSERT INTO tag_aliases(category,alias,tag_id) VALUES(?,?,?)", category, name, id)
	if err == nil {
		err = insertAudit(tx, "", "tag", strconv.FormatInt(id, 10), "create", operator, nil, Tag{ID: id, Category: category, Name: name, Version: 1})
	}
	return id, err
}
func (s *Server) saveTag(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin")
	if !ok {
		return
	}
	var t Tag
	if decode(r, &t) != nil {
		badRequest(w, "标签格式无效")
		return
	}
	t.Name = strings.TrimSpace(t.Name)
	t.Category = strings.TrimSpace(t.Category)
	if !tagText(t.Name) || !tagText(t.Category) {
		badRequest(w, "标签名称和类别不能为空或否")
		return
	}
	aliases := []string{t.Name}
	seen := map[string]bool{t.Name: true}
	for _, a := range t.Aliases {
		a = strings.TrimSpace(a)
		if !tagText(a) {
			badRequest(w, "同义名称无效")
			return
		}
		if !seen[a] {
			aliases = append(aliases, a)
			seen[a] = true
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	now := nowRFC()
	var old Tag
	if r.Method == "PUT" {
		t.ID, _ = strconv.ParseInt(r.PathValue("id"), 10, 64)
		var raw string
		err = tx.QueryRow("SELECT id,category,name,aliases,version FROM tags WHERE id=?", t.ID).Scan(&old.ID, &old.Category, &old.Name, &raw, &old.Version)
		if err == sql.ErrNoRows {
			notFound(w, "标签不存在")
			return
		}
		if err != nil {
			internal(w, err)
			return
		}
		json.Unmarshal([]byte(raw), &old.Aliases)
		if t.Version != old.Version {
			conflict(w, "标签已更新")
			return
		}
		res, e := tx.Exec("UPDATE tags SET category=?,name=?,aliases=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?", t.Category, t.Name, jsonString(t.Aliases), u.ID, now, t.ID, t.Version)
		if e != nil {
			conflict(w, "标签名称已存在")
			return
		}
		if !changed(res) {
			conflict(w, "标签已更新")
			return
		}
		tx.Exec("DELETE FROM tag_aliases WHERE tag_id=?", t.ID)
		t.Version++
	} else {
		res, e := tx.Exec("INSERT INTO tags(category,name,aliases,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?)", t.Category, t.Name, jsonString(t.Aliases), u.ID, now, u.ID, now)
		if e != nil {
			conflict(w, "标签名称已存在")
			return
		}
		t.ID, _ = res.LastInsertId()
		t.Version = 1
	}
	for _, a := range aliases {
		if _, err = tx.Exec("INSERT INTO tag_aliases(category,alias,tag_id) VALUES(?,?,?)", t.Category, a, t.ID); err != nil {
			conflict(w, "标签或同义名称重复："+a)
			return
		}
	}
	if err = insertAudit(tx, "", "tag", strconv.FormatInt(t.ID, 10), "save", u.ID, old, t); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, t)
}
func (s *Server) assignTags(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r)
	if !ok {
		return
	}
	var in struct {
		Version int64    `json:"version"`
		IDs     []int64  `json:"ids"`
		Names   []string `json:"names"`
	}
	if decode(r, &in) != nil || len(in.IDs) > 200 {
		badRequest(w, "标签关系无效")
		return
	}
	name := r.URL.Query().Get("projectName")
	old, err := s.projectTags(name)
	if err != nil {
		internal(w, err)
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	now := nowRFC()
	res, err := tx.Exec("UPDATE projects SET version=version+1,updated_by=?,updated_at=? WHERE project_name=? AND version=?", u.ID, now, name, in.Version)
	if err != nil {
		internal(w, err)
		return
	}
	if !changed(res) {
		conflict(w, "项目已更新")
		return
	}
	if _, err = tx.Exec("DELETE FROM project_tags WHERE project_name=?", name); err != nil {
		internal(w, err)
		return
	}
	seen := map[int64]bool{}
	for _, raw := range in.Names {
		name := strings.TrimSpace(raw)
		if !tagText(name) || len([]rune(name)) > 100 {
			badRequest(w, "项目标签不能为空且不能超过100字")
			return
		}
		id, e := upsertImportTag(tx, "项目标签", name, u.ID, now)
		if e != nil {
			internal(w, e)
			return
		}
		if !seen[id] {
			in.IDs = append(in.IDs, id)
		}
	}
	for _, id := range in.IDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if _, err = tx.Exec("INSERT INTO project_tags VALUES(?,?,?,?)", name, id, u.ID, now); err != nil {
			badRequest(w, "标签不存在")
			return
		}
	}
	if err = insertAudit(tx, name, "tags", name, "update", u.ID, old, in.IDs); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, map[string]string{"status": "updated"})
}
func (s *Server) matchesBusiness(p Project, q mapQuery) bool {
	for _, id := range strings.Split(q.Get("tagIds"), ",") {
		if id == "" {
			continue
		}
		found := false
		for _, tag := range p.Tags {
			if strconv.FormatInt(tag.ID, 10) == id {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	if v := q.Get("chokePoint"); v != "" && p.ChokePoint != v {
		return false
	}
	if v := q.Get("broadImpact"); v != "" && p.BroadImpact != v {
		return false
	}
	return true
}

const fundingCols = "id,project_name,date,kind,scope,source,amount,description,reference,created_by,created_at,updated_by,updated_at,version"

func scanFunding(row scanner) (FundingEntry, error) {
	var f FundingEntry
	err := row.Scan(&f.ID, &f.ProjectName, &f.Date, &f.Kind, &f.Scope, &f.Source, &f.Amount, &f.Description, &f.Reference, &f.CreatedBy, &f.CreatedAt, &f.UpdatedBy, &f.UpdatedAt, &f.Version)
	return f, err
}
func (s *Server) fetchFunding(name string) ([]FundingEntry, error) {
	rows, err := s.db.Query("SELECT "+fundingCols+" FROM funding_entries WHERE project_name=? ORDER BY date DESC,id DESC", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FundingEntry{}
	for rows.Next() {
		f, e := scanFunding(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
func fundingTotals(p Project, entries []FundingEntry, asOf, from string) []FundingTotals {
	out := []FundingTotals{}
	for _, scope := range []string{"project", "company"} {
		for _, source := range []string{"national", "self", "matching"} {
			base := map[string]string{"project/national": p.NationalFunding, "project/self": p.SelfFunding, "project/matching": p.MatchingFunding, "company/national": p.CompanyNationalFunding, "company/self": p.CompanySelfFunding, "company/matching": p.CompanyMatchingFunding}[scope+"/"+source]
			row := FundingTotals{Scope: scope, Source: source, Budget: base}
			adjust, receipt, expense := decimal.Zero, decimal.Zero, decimal.Zero
			hasA, hasR, hasE := false, false, false
			for _, e := range entries {
				if e.Scope != scope || e.Source != source || e.Date > asOf {
					continue
				}
				amount, _ := decimal.NewFromString(e.Amount)
				switch e.Kind {
				case "budget":
					base = e.Amount
				case "adjustment":
					adjust = adjust.Add(amount)
					hasA = true
				case "receipt":
					if from == "" || e.Date >= from {
						receipt = receipt.Add(amount)
						hasR = true
					}
				case "expense":
					if from == "" || e.Date >= from {
						expense = expense.Add(amount)
						hasE = true
					}
				}
			}
			// entries arrive newest first; latest budget wins.
			for _, e := range entries {
				if e.Kind == "budget" && e.Scope == scope && e.Source == source && e.Date <= asOf {
					base = e.Amount
					break
				}
			}
			if d, err := decimal.NewFromString(base); err == nil {
				row.Budget = d.Add(adjust).String()
			} else {
				row.Budget = ""
			}
			if hasA {
				row.Adjustment = adjust.String()
			}
			if hasR {
				row.Received = receipt.String()
			}
			if hasE {
				row.Spent = expense.String()
			}
			out = append(out, row)
		}
	}
	return out
}
func exactAmount(v string, signed bool) (string, error) {
	if v == "" {
		return "", fmt.Errorf("金额不能为空")
	}
	d, err := decimal.NewFromString(v)
	if err != nil || d.Exponent() < -6 || (!signed && d.IsNegative()) {
		return "", fmt.Errorf("金额须为精确十进制，最多六位小数；只有预算调整允许负数")
	}
	return d.String(), nil
}

func validateFunding(f *FundingEntry) error {
	if !validDate(f.Date, true) || !map[string]bool{"budget": true, "receipt": true, "expense": true, "adjustment": true}[f.Kind] || !map[string]bool{"project": true, "company": true}[f.Scope] || !map[string]bool{"national": true, "self": true, "matching": true}[f.Source] {
		return fmt.Errorf("资金发生日期、类型、范围或来源无效")
	}
	amount, err := exactAmount(f.Amount, f.Kind == "adjustment")
	if err != nil {
		return err
	}
	f.Amount = amount
	if f.Kind == "adjustment" && strings.TrimSpace(f.Description) == "" {
		return fmt.Errorf("预算调整须填写说明")
	}
	return nil
}
func insertFunding(tx *sql.Tx, f FundingEntry, operator, now string) error {
	res, err := tx.Exec("INSERT INTO funding_entries(project_name,date,kind,scope,source,amount,description,reference,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", f.ProjectName, f.Date, f.Kind, f.Scope, f.Source, f.Amount, f.Description, f.Reference, operator, now, operator, now)
	if err != nil {
		return err
	}
	f.ID, _ = res.LastInsertId()
	f.Version = 1
	f.CreatedBy, f.UpdatedBy, f.CreatedAt, f.UpdatedAt = operator, operator, now, now
	return insertAudit(tx, f.ProjectName, "funding", strconv.FormatInt(f.ID, 10), "create", operator, nil, f)
}
func (s *Server) projectFunding(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	p, err := s.getProject(r.URL.Query().Get("projectName"))
	if err != nil {
		notFound(w, "项目不存在")
		return
	}
	entries, err := s.fetchFunding(p.ProjectName)
	if err != nil {
		internal(w, err)
		return
	}
	asOf := r.URL.Query().Get("asOfDate")
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	if !validDate(asOf, true) {
		badRequest(w, "截至日期无效")
		return
	}
	jsonOut(w, 200, map[string]any{"entries": entries, "totals": fundingTotals(p, entries, asOf, ""), "asOfDate": asOf})
}
func (s *Server) saveFunding(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r)
	if !ok {
		return
	}
	var f FundingEntry
	if decode(r, &f) != nil {
		badRequest(w, "资金记录格式无效")
		return
	}
	f.ProjectName = r.URL.Query().Get("projectName")
	if !validDate(f.Date, true) || !map[string]bool{"budget": true, "receipt": true, "expense": true, "adjustment": true}[f.Kind] || !map[string]bool{"project": true, "company": true}[f.Scope] || !map[string]bool{"national": true, "self": true, "matching": true}[f.Source] {
		badRequest(w, "日期、类型、范围或来源无效")
		return
	}
	amount, err := exactAmount(f.Amount, f.Kind == "adjustment")
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	f.Amount = amount
	if f.Kind == "adjustment" && strings.TrimSpace(f.Description) == "" {
		badRequest(w, "预算调整须填写说明")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	now := nowRFC()
	var old FundingEntry
	if r.Method == "PUT" {
		f.ID, _ = strconv.ParseInt(r.PathValue("id"), 10, 64)
		old, err = scanFunding(tx.QueryRow("SELECT "+fundingCols+" FROM funding_entries WHERE id=? AND project_name=?", f.ID, f.ProjectName))
		if err != nil {
			notFound(w, "资金记录不存在")
			return
		}
		if strings.TrimSpace(f.Description) == "" {
			badRequest(w, "纠错修订须填写说明")
			return
		}
		res, e := tx.Exec("UPDATE funding_entries SET date=?,kind=?,scope=?,source=?,amount=?,description=?,reference=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?", f.Date, f.Kind, f.Scope, f.Source, f.Amount, f.Description, f.Reference, u.ID, now, f.ID, f.Version)
		if e != nil {
			internal(w, e)
			return
		}
		if !changed(res) {
			conflict(w, "资金记录已更新")
			return
		}
		f.CreatedBy, f.CreatedAt, f.Version = old.CreatedBy, old.CreatedAt, f.Version+1
	} else {
		res, e := tx.Exec("INSERT INTO funding_entries(project_name,date,kind,scope,source,amount,description,reference,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)", f.ProjectName, f.Date, f.Kind, f.Scope, f.Source, f.Amount, f.Description, f.Reference, u.ID, now, u.ID, now)
		if e != nil {
			internal(w, e)
			return
		}
		f.ID, _ = res.LastInsertId()
		f.CreatedBy, f.CreatedAt, f.Version = u.ID, now, 1
	}
	f.UpdatedBy, f.UpdatedAt = u.ID, now
	if _, err = tx.Exec("UPDATE projects SET version=version+1,updated_by=?,updated_at=? WHERE project_name=?", u.ID, now, f.ProjectName); err != nil {
		internal(w, err)
		return
	}
	if err = insertAudit(tx, f.ProjectName, "funding", strconv.FormatInt(f.ID, 10), "save", u.ID, old, f); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, f)
}
