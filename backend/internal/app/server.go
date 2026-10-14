package app

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

type Server struct {
	db       *sql.DB
	frontend string
	mux      *http.ServeMux
	sessions map[string]User
	mu       sync.RWMutex
}

func New(path, frontend string) (*Server, error) {
	if absolute, err := filepath.Abs(path); err == nil {
		log.Printf("database: path=%s", absolute)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	databasePath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	databasePath = filepath.ToSlash(databasePath)
	if !strings.HasPrefix(databasePath, "/") {
		databasePath = "/" + databasePath
	}
	dsn := url.URL{Scheme: "file", Path: databasePath}
	pragmas := url.Values{"_pragma": {"foreign_keys(1)", "busy_timeout(5000)"}}
	dsn.RawQuery = pragmas.Encode()
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	// SQLite WAL supports concurrent readers; keep a small pool so nested reads
	// and multiple browser sessions do not wait on a single shared connection.
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)
	s := &Server{db: db, frontend: frontend, mux: http.NewServeMux(), sessions: map[string]User{}}
	if err = s.init(); err != nil {
		db.Close()
		return nil, err
	}
	s.routes()
	return s, nil
}
func (s *Server) ListenAndServe(addr string) error { return http.ListenAndServe(addr, cors(s.mux)) }

func (s *Server) init() error {
	if _, err := s.db.Exec("PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL;"); err != nil {
		return err
	}
	var legacy int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('projects') WHERE name='payload'").Scan(&legacy); err != nil {
		return err
	}
	if legacy > 0 {
		return fmt.Errorf("检测到旧版项目数据库（payload 结构），已停止初始化并保留现有数据；请先独立备份并执行迁移，或使用新的数据库路径")
	}
	var old int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('projects') WHERE name='total_funding_cents'").Scan(&old); err != nil {
		return err
	}
	if old > 0 {
		return fmt.Errorf("检测到旧版项目数据库（total_funding_cents 结构），已停止初始化并保留现有数据；请先独立备份并执行迁移，或使用新的数据库路径")
	}
	schema := `
CREATE TABLE IF NOT EXISTS schema_versions(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users(id TEXT PRIMARY KEY, username TEXT UNIQUE NOT NULL, password TEXT NOT NULL, name TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN ('admin','user')), status TEXT NOT NULL CHECK(status IN ('启用','停用')));
CREATE TABLE IF NOT EXISTS config(id INTEGER PRIMARY KEY CHECK(id=1), payload TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS projects(
project_id TEXT NOT NULL DEFAULT '',manager_id TEXT NOT NULL DEFAULT '',project_classification TEXT NOT NULL DEFAULT '',wbs TEXT NOT NULL DEFAULT '',application_date TEXT NOT NULL DEFAULT '',acceptance_date TEXT NOT NULL DEFAULT '',project_status TEXT NOT NULL DEFAULT '',lead_unit TEXT NOT NULL DEFAULT '',principal_investigator TEXT NOT NULL DEFAULT '',topic_lead_unit TEXT NOT NULL DEFAULT '',topic_leader TEXT NOT NULL DEFAULT '',undertaking_company TEXT NOT NULL DEFAULT '',technical_direction TEXT NOT NULL DEFAULT '',introduction TEXT NOT NULL DEFAULT '',research_content TEXT NOT NULL DEFAULT '',management_agency TEXT NOT NULL DEFAULT '',national_funding TEXT NOT NULL DEFAULT '',self_funding TEXT NOT NULL DEFAULT '',matching_funding TEXT NOT NULL DEFAULT '',company_national_funding TEXT NOT NULL DEFAULT '',company_self_funding TEXT NOT NULL DEFAULT '',company_matching_funding TEXT NOT NULL DEFAULT '',has_matching TEXT NOT NULL DEFAULT '',health_status TEXT NOT NULL DEFAULT '',health_reason TEXT NOT NULL DEFAULT '',
 project_name TEXT NOT NULL, project_no TEXT NOT NULL DEFAULT '', region TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '', type TEXT NOT NULL DEFAULT '', specific_type TEXT NOT NULL DEFAULT '', project_year INTEGER NOT NULL,
 responsible_department TEXT NOT NULL DEFAULT '', owner TEXT NOT NULL DEFAULT '', lead_participating_units TEXT NOT NULL DEFAULT '', total_funding TEXT NOT NULL DEFAULT '', company_total_funding TEXT NOT NULL DEFAULT '',
 planned_start_date TEXT NOT NULL DEFAULT '', planned_end_date TEXT NOT NULL DEFAULT '', success_date TEXT NOT NULL DEFAULT '', role TEXT NOT NULL DEFAULT '', internal_support_department TEXT NOT NULL DEFAULT '', external_support_department TEXT NOT NULL DEFAULT '', supervising_unit TEXT NOT NULL DEFAULT '', archived INTEGER NOT NULL DEFAULT 0,
 created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1, PRIMARY KEY(project_name));
CREATE TABLE IF NOT EXISTS project_milestones(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL, project_success_date TEXT NOT NULL, name TEXT NOT NULL, planned_date TEXT NOT NULL, actual_completion_date TEXT NOT NULL DEFAULT '', status TEXT NOT NULL CHECK(status IN ('未开始','进行中','已完成','已延期','已取消')), sort_order INTEGER NOT NULL DEFAULT 0, weight_basis_points INTEGER CHECK(weight_basis_points BETWEEN 0 AND 10000), description TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1, FOREIGN KEY(project_name) REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS metric_definitions(code TEXT PRIMARY KEY, name TEXT NOT NULL, category TEXT NOT NULL CHECK(category IN ('funding','outcome')), unit TEXT NOT NULL, precision INTEGER NOT NULL DEFAULT 0, default_aggregation TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS project_requirements(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL, project_success_date TEXT NOT NULL, outcome_name TEXT NOT NULL DEFAULT '',unit TEXT NOT NULL DEFAULT '',milestone_id INTEGER REFERENCES project_milestones(id) ON UPDATE CASCADE ON DELETE SET NULL, target_date TEXT NOT NULL, metric_code TEXT NOT NULL REFERENCES metric_definitions(code), outcome_category TEXT NOT NULL DEFAULT '', funding_source TEXT NOT NULL DEFAULT '', target_value TEXT NOT NULL, target_mode TEXT NOT NULL CHECK(target_mode IN ('cumulative','period')), comparison TEXT NOT NULL CHECK(comparison IN ('gte','lte','eq')), calculation_strategy TEXT NOT NULL CHECK(calculation_strategy IN ('LATEST_CUMULATIVE_TARGET','SUM_PERIOD_TARGETS')), description TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1, FOREIGN KEY(project_name) REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS project_actuals(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL, project_success_date TEXT NOT NULL, outcome_name TEXT NOT NULL DEFAULT '',unit TEXT NOT NULL DEFAULT '',occurred_date TEXT NOT NULL, metric_code TEXT NOT NULL REFERENCES metric_definitions(code), outcome_category TEXT NOT NULL DEFAULT '', funding_source TEXT NOT NULL DEFAULT '', value TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '', reference TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1, FOREIGN KEY(project_name) REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS project_status_records(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL, project_success_date TEXT NOT NULL, risk_closed_date TEXT NOT NULL DEFAULT '',recorded_at TEXT NOT NULL, stage TEXT NOT NULL DEFAULT '', risk_level TEXT NOT NULL CHECK(risk_level IN ('无风险','低','中','高')), needs_attention INTEGER NOT NULL DEFAULT 0, current_situation TEXT NOT NULL DEFAULT '', risk_description TEXT NOT NULL DEFAULT '', action_taken TEXT NOT NULL DEFAULT '', action_result TEXT NOT NULL DEFAULT '', next_plan TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1, FOREIGN KEY(project_name) REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS audit_logs(project_id TEXT NOT NULL DEFAULT '',id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL DEFAULT '', project_success_date TEXT NOT NULL DEFAULT '', object_type TEXT NOT NULL, record_key TEXT NOT NULL, action TEXT NOT NULL, operator TEXT NOT NULL, operated_at TEXT NOT NULL, before_json TEXT, after_json TEXT);
CREATE INDEX IF NOT EXISTS idx_projects_filters ON projects(region,project_year,type,archived);
CREATE INDEX IF NOT EXISTS idx_milestones_project_date ON project_milestones(project_name,project_success_date,planned_date,sort_order);
CREATE INDEX IF NOT EXISTS idx_requirements_project_date ON project_requirements(project_name,project_success_date,target_date,metric_code,outcome_category);
CREATE INDEX IF NOT EXISTS idx_actuals_project_date ON project_actuals(project_name,project_success_date,occurred_date,metric_code,outcome_category);
CREATE INDEX IF NOT EXISTS idx_status_project_date ON project_status_records(project_name,project_success_date,recorded_at DESC);
INSERT OR IGNORE INTO schema_versions(version,applied_at) VALUES(3,datetime('now'));
INSERT OR IGNORE INTO metric_definitions(code,name,category,unit,precision,default_aggregation,enabled) VALUES
 ('funding','经费执行','funding','万元',6,'SUM_TO_DATE',1),('outcome','成果数量','outcome','项',0,'SUM_TO_DATE',1);`
	if err := s.installNameSchema(schema); err != nil {
		return err
	}
	if err := s.ensureManagerColumn(); err != nil {
		return err
	}
	if err := s.ensureProjectIdentityColumns(); err != nil {
		return err
	}
	if err := s.ensureRiskColumn(); err != nil {
		return err
	}
	if err := s.ensureOutcomeColumns(); err != nil {
		return err
	}
	// Retire the old configurable ledger dimensions without changing project values.
	if _, err := s.db.Exec(`UPDATE config SET payload=json_remove(payload,'$.provinces','$.projectTypes','$.stages','$.riskLevels') WHERE id=1`); err != nil {
		return err
	}
	if err := s.installBusinessSchema(); err != nil {
		return err
	}
	if err := s.installDetailSchema(); err != nil {
		return err
	}
	if err := s.installActivitySchema(); err != nil {
		return err
	}
	if err := s.installWorkflowSchema(); err != nil {
		return err
	}
	return s.seedSystemData()
}

func (s *Server) seedSystemData() error {
	defaults := []struct{ id, name, password, role string }{{"admin", "管理员", "admin123", "admin"}, {"liujingwen", "刘景文", "liujingwen", "user"}, {"yuquanqing", "蔚泉清", "yuquanqing", "user"}, {"tianyu", "田羽", "tianyu", "user"}, {"qinxiaomin", "秦晓敏", "qinxiaomin", "user"}, {"luyuhua", "卢玉华", "luyuhua", "user"}, {"wangchen", "王晨", "wangchen", "user"}}
	for _, u := range defaults {
		var exists int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM users WHERE username=?", u.id).Scan(&exists); err != nil {
			return err
		}
		if exists != 0 {
			continue
		}
		h, err := hash(u.password)
		if err != nil {
			return err
		}
		if _, err = s.db.Exec("INSERT INTO users(id,username,password,name,role,status) VALUES(?,?,?,?,?,'启用')", "u-"+u.id, u.id, h, u.name, u.role); err != nil {
			return err
		}
	}
	var exists int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM config").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		b, _ := json.Marshal(defaultConfig())
		_, err := s.db.Exec("INSERT INTO config(id,payload) VALUES(1,?)", b)
		return err
	}
	return nil
}
func defaultConfig() Dictionary {
	return Dictionary{ImportRoles: []string{"admin"}, MilestoneStatuses: []string{"未开始", "进行中", "已完成", "已延期", "已取消"}, OutcomeCategories: []string{"论文", "专利", "报告", "标准", "系统", "其他"}}
}

func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/project-managers", s.projectManagers)
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("POST /api/login", s.login)
	s.mux.HandleFunc("PUT /api/me/password", s.changePassword)
	s.mux.HandleFunc("GET /api/dictionaries", s.dict)
	s.mux.HandleFunc("GET /api/config", s.config)
	s.mux.HandleFunc("PUT /api/config", s.updateConfig)
	s.mux.HandleFunc("GET /api/users", s.users)
	s.mux.HandleFunc("POST /api/users", s.createUser)
	s.mux.HandleFunc("PUT /api/users/{id}", s.updateUser)
	s.mux.HandleFunc("GET /api/metrics", s.metrics)
	s.mux.HandleFunc("GET /api/projects", s.listProjects)
	s.mux.HandleFunc("GET /api/todos", s.listTodos)
	s.businessRoutes()
	s.activityRoutes()
	s.mux.HandleFunc("POST /api/project/detail-record", s.requireProjectDate(s.saveDetailRecord))
	s.mux.HandleFunc("GET /api/projects/filter-options", s.projectFilterOptions)
	s.mux.HandleFunc("POST /api/projects", s.createProject)
	s.mux.HandleFunc("POST /api/projects/export", s.exportProjects)
	s.mux.HandleFunc("POST /api/projects/import/preview", s.previewImport)
	s.mux.HandleFunc("GET /api/projects/import/template", s.importTemplate)
	s.mux.HandleFunc("POST /api/projects/import", s.commitImport)

	s.mux.HandleFunc("GET /api/project", s.requireProjectDate(s.projectDetail))
	s.mux.HandleFunc("GET /api/project/audits", s.requireProjectDate(s.projectAudits))
	s.mux.HandleFunc("POST /api/project/progress", s.requireProjectDate(s.updateProgress))
	s.mux.HandleFunc("PUT /api/project", s.requireProjectDate(s.updateProject))
	s.mux.HandleFunc("DELETE /api/project", s.requireProjectDate(s.deleteProject))
	s.mux.HandleFunc("POST /api/project/rename", s.renameProject)
	s.mux.HandleFunc("GET /api/evaluations", s.requireProjectDate(s.evaluations))
	s.mux.HandleFunc("GET /api/milestones", s.requireProjectDate(s.listMilestones))
	s.mux.HandleFunc("POST /api/milestones", s.createMilestone)
	s.mux.HandleFunc("GET /api/milestones/{id}", s.getMilestone)
	s.mux.HandleFunc("PUT /api/milestones/{id}", s.updateMilestone)
	s.mux.HandleFunc("DELETE /api/milestones/{id}", s.deleteMilestone)
	s.mux.HandleFunc("GET /api/requirements", s.requireProjectDate(s.listRequirements))
	s.mux.HandleFunc("POST /api/requirements", s.createRequirement)
	s.mux.HandleFunc("GET /api/requirements/{id}", s.getRequirement)
	s.mux.HandleFunc("PUT /api/requirements/{id}", s.updateRequirement)
	s.mux.HandleFunc("DELETE /api/requirements/{id}", s.deleteRequirement)
	s.mux.HandleFunc("GET /api/actuals", s.requireProjectDate(s.listActuals))
	s.mux.HandleFunc("POST /api/actuals", s.createActual)
	s.mux.HandleFunc("GET /api/actuals/{id}", s.getActual)
	s.mux.HandleFunc("PUT /api/actuals/{id}", s.updateActual)
	s.mux.HandleFunc("DELETE /api/actuals/{id}", s.deleteActual)
	s.mux.HandleFunc("GET /api/statuses", s.requireProjectDate(s.listStatuses))
	s.mux.HandleFunc("POST /api/statuses", s.createStatus)
	s.mux.HandleFunc("GET /api/statuses/{id}", s.getStatus)
	s.mux.HandleFunc("PUT /api/statuses/{id}", s.updateStatus)
	s.mux.HandleFunc("DELETE /api/statuses/{id}", s.deleteStatus)
	s.mux.HandleFunc("/", s.static)
}
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	jsonOut(w, 200, map[string]string{"status": "ok"})
}
func hash(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	sum := sha256.Sum256(append(salt, []byte(password)...))
	return hex.EncodeToString(salt) + "$" + hex.EncodeToString(sum[:]), nil
}
func verify(encoded, password string) bool {
	p := strings.Split(encoded, "$")
	if len(p) != 2 {
		return false
	}
	salt, e := hex.DecodeString(p[0])
	if e != nil {
		return false
	}
	sum := sha256.Sum256(append(salt, []byte(password)...))
	want, e := hex.DecodeString(p[1])
	return e == nil && subtle.ConstantTimeCompare(want, sum[:]) == 1
}
func token() string { b := make([]byte, 24); _, _ = rand.Read(b); return hex.EncodeToString(b) }
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if decode(r, &q) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	var u User
	var encoded string
	if s.db.QueryRow("SELECT id,username,password,name,role,status FROM users WHERE username=?", q.Username).Scan(&u.ID, &u.Username, &encoded, &u.Name, &u.Role, &u.Status) != nil || !verify(encoded, q.Password) || u.Status != "启用" {
		fail(w, 401, "unauthenticated", "用户名或密码错误", nil)
		return
	}
	t := token()
	s.mu.Lock()
	s.sessions[t] = u
	s.mu.Unlock()
	jsonOut(w, 200, map[string]any{"token": t, "user": u})
}
func (s *Server) auth(r *http.Request, roles ...string) (User, bool) {
	t := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.RLock()
	u, ok := s.sessions[t]
	s.mu.RUnlock()
	if !ok {
		return User{}, false
	}
	if s.db.QueryRow("SELECT status,role,name FROM users WHERE id=?", u.ID).Scan(&u.Status, &u.Role, &u.Name) != nil || u.Status != "启用" {
		return User{}, false
	}
	if len(roles) == 0 {
		return u, true
	}
	for _, role := range roles {
		if u.Role == role {
			return u, true
		}
	}
	return u, false
}
func (s *Server) require(w http.ResponseWriter, r *http.Request, roles ...string) (User, bool) {
	u, ok := s.auth(r)
	if !ok {
		fail(w, 401, "unauthenticated", "请先登录", nil)
		return u, false
	}
	if len(roles) == 0 {
		return u, true
	}
	for _, role := range roles {
		if u.Role == role {
			return u, true
		}
	}
	fail(w, 403, "forbidden", "无权执行此操作", nil)
	return u, false
}
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r)
	if !ok {
		return
	}
	var q struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if decode(r, &q) != nil || len(q.NewPassword) < 8 {
		badRequest(w, "新密码至少需要8位")
		return
	}
	var old string
	if s.db.QueryRow("SELECT password FROM users WHERE id=?", u.ID).Scan(&old) != nil || !verify(old, q.CurrentPassword) {
		badRequest(w, "当前密码不正确")
		return
	}
	h, err := hash(q.NewPassword)
	if err != nil {
		internal(w, err)
		return
	}
	if _, err = s.db.Exec("UPDATE users SET password=? WHERE id=?", h, u.ID); err != nil {
		internal(w, err)
		return
	}
	s.revokeSessions(u.ID, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	jsonOut(w, 200, map[string]string{"status": "saved"})
}
func (s *Server) revokeSessions(id, keep string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, u := range s.sessions {
		if u.ID == id && k != keep {
			delete(s.sessions, k)
		}
	}
}
func (s *Server) dict(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	s.dictAuthenticated(w)
}
func (s *Server) config(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, "admin"); !ok {
		return
	}
	s.dictAuthenticated(w)
}
func (s *Server) dictAuthenticated(w http.ResponseWriter) {
	var raw string
	if err := s.db.QueryRow("SELECT payload FROM config WHERE id=1").Scan(&raw); err != nil {
		internal(w, err)
		return
	}
	var d Dictionary
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, d)
}
func (s *Server) updateConfig(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin")
	if !ok {
		return
	}
	var d Dictionary
	if decode(r, &d) != nil || len(d.MilestoneStatuses) == 0 || len(d.OutcomeCategories) == 0 {
		badRequest(w, "里程碑状态和成果类别不能为空")
		return
	}
	for _, role := range d.ImportRoles {
		if role != "admin" && role != "user" {
			badRequest(w, "导入角色无效")
			return
		}
	}
	if d.DeletePolicy != "" && d.DeletePolicy != "cascade" {
		badRequest(w, "删除策略无效")
		return
	}
	old, err := s.businessConfig()
	if err != nil {
		internal(w, err)
		return
	}
	b, _ := json.Marshal(d)
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE config SET payload=? WHERE id=1", b); err != nil {
		internal(w, err)
		return
	}
	if err = insertAudit(tx, "", "config", "1", "update", u.ID, old, d); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, d)
}
func (s *Server) users(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	rows, err := s.db.Query("SELECT id,username,name,role,status FROM users ORDER BY name")
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		if rows.Scan(&u.ID, &u.Username, &u.Name, &u.Role, &u.Status) == nil {
			out = append(out, u)
		}
	}
	jsonOut(w, 200, out)
}
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, "admin"); !ok {
		return
	}
	var u User
	if decode(r, &u) != nil || strings.TrimSpace(u.Username) == "" || strings.TrimSpace(u.Name) == "" || len(u.Password) < 8 || (u.Role != "admin" && u.Role != "user") {
		badRequest(w, "账号、姓名、角色和至少8位密码必须有效")
		return
	}
	if u.Status == "" {
		u.Status = "启用"
	}
	h, err := hash(u.Password)
	if err != nil {
		internal(w, err)
		return
	}
	u.ID = "u-" + token()[:12]
	if _, err = s.db.Exec("INSERT INTO users VALUES(?,?,?,?,?,?)", u.ID, u.Username, h, u.Name, u.Role, u.Status); err != nil {
		conflict(w, "账号已存在")
		return
	}
	u.Password = ""
	jsonOut(w, 201, u)
}
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, "admin"); !ok {
		return
	}
	var u User
	if decode(r, &u) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	if u.Role != "" && u.Role != "admin" && u.Role != "user" {
		badRequest(w, "角色无效")
		return
	}
	if u.Status != "" && u.Status != "启用" && u.Status != "停用" {
		badRequest(w, "状态无效")
		return
	}
	h := ""
	var err error
	if u.Password != "" {
		if len(u.Password) < 8 {
			badRequest(w, "密码至少需要8位")
			return
		}
		h, err = hash(u.Password)
		if err != nil {
			internal(w, err)
			return
		}
	}
	id := r.PathValue("id")
	res, err := s.db.Exec("UPDATE users SET name=COALESCE(NULLIF(?,''),name),role=COALESCE(NULLIF(?,''),role),status=COALESCE(NULLIF(?,''),status),password=COALESCE(NULLIF(?,''),password) WHERE id=?", u.Name, u.Role, u.Status, h, id)
	if err != nil {
		internal(w, err)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		notFound(w, "用户不存在")
		return
	}
	if u.Password != "" || u.Status == "停用" || u.Role != "" {
		s.revokeSessions(id, "")
	}
	jsonOut(w, 200, map[string]string{"status": "saved"})
}
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	rows, err := s.db.Query("SELECT code,name,category,unit,precision,default_aggregation,enabled FROM metric_definitions ORDER BY code")
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	out := []MetricDefinition{}
	for rows.Next() {
		var x MetricDefinition
		if rows.Scan(&x.Code, &x.Name, &x.Category, &x.Unit, &x.Precision, &x.DefaultAggregation, &x.Enabled) == nil {
			out = append(out, x)
		}
	}
	jsonOut(w, 200, out)
}
func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(s.frontend, r.URL.Path)
	if r.URL.Path == "/" {
		path = filepath.Join(s.frontend, "index.html")
	}
	if _, err := os.Stat(path); err != nil {
		path = filepath.Join(s.frontend, "index.html")
	}
	http.ServeFile(w, r, path)
}
func decode(r *http.Request, v any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	return d.Decode(v)
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": v})
}
func fail(w http.ResponseWriter, status int, code, msg string, details any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg, "code": code, "details": details})
}
func badRequest(w http.ResponseWriter, msg string) { fail(w, 400, "invalid_argument", msg, nil) }
func notFound(w http.ResponseWriter, msg string)   { fail(w, 404, "not_found", msg, nil) }
func conflict(w http.ResponseWriter, msg string)   { fail(w, 409, "conflict", msg, nil) }
func internal(w http.ResponseWriter, err error) {
	log.Printf("internal error: %v", err)
	fail(w, 500, "internal_error", "服务器内部错误", nil)
}
func cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}
