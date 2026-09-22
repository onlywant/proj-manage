package app

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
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

var provinces = []string{"北京", "天津", "河北", "山西", "内蒙古", "辽宁", "吉林", "黑龙江", "上海", "江苏", "浙江", "安徽", "福建", "江西", "山东", "河南", "湖北", "湖南", "广东", "广西", "海南", "重庆", "四川", "贵州", "云南", "西藏", "陕西", "甘肃", "青海", "宁夏", "新疆"}

func New(path, frontend string) (*Server, error) {
	if absolute, err := filepath.Abs(path); err == nil {
		log.Printf("database: path=%s", absolute)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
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
	_ = s.db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='projects' AND sql LIKE '%payload%'").Scan(&legacy)
	if legacy > 0 {
		// The new data model intentionally has no legacy-data compatibility contract.
		if _, err := s.db.Exec(`DROP TABLE IF EXISTS histories; DROP TABLE IF EXISTS audit_logs; DROP TABLE IF EXISTS import_batches; DROP TABLE IF EXISTS projects;`); err != nil {
			return err
		}
	}
	schema := `
CREATE TABLE IF NOT EXISTS schema_versions(version INTEGER PRIMARY KEY, applied_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users(id TEXT PRIMARY KEY, username TEXT UNIQUE NOT NULL, password TEXT NOT NULL, name TEXT NOT NULL, role TEXT NOT NULL CHECK(role IN ('admin','user')), status TEXT NOT NULL CHECK(status IN ('启用','停用')));
CREATE TABLE IF NOT EXISTS config(id INTEGER PRIMARY KEY CHECK(id=1), payload TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS projects(
 project_name TEXT PRIMARY KEY, project_no TEXT NOT NULL DEFAULT '', region TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '', type TEXT NOT NULL DEFAULT '', specific_type TEXT NOT NULL DEFAULT '', project_year INTEGER NOT NULL,
 responsible_department TEXT NOT NULL DEFAULT '', owner TEXT NOT NULL DEFAULT '', lead_participating_units TEXT NOT NULL DEFAULT '', total_funding_cents INTEGER NOT NULL DEFAULT 0 CHECK(total_funding_cents>=0), contract_amount_cents INTEGER NOT NULL DEFAULT 0 CHECK(contract_amount_cents>=0),
 planned_start_date TEXT NOT NULL DEFAULT '', planned_end_date TEXT NOT NULL DEFAULT '', success_date TEXT NOT NULL DEFAULT '', role TEXT NOT NULL DEFAULT '', internal_support_department TEXT NOT NULL DEFAULT '', external_support_department TEXT NOT NULL DEFAULT '', supervising_unit TEXT NOT NULL DEFAULT '', archived INTEGER NOT NULL DEFAULT 0,
 created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS project_milestones(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE, name TEXT NOT NULL, planned_date TEXT NOT NULL, actual_completion_date TEXT NOT NULL DEFAULT '', status TEXT NOT NULL CHECK(status IN ('未开始','进行中','已完成','已延期','已取消')), sort_order INTEGER NOT NULL DEFAULT 0, weight_basis_points INTEGER CHECK(weight_basis_points BETWEEN 0 AND 10000), description TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS metric_definitions(code TEXT PRIMARY KEY, name TEXT NOT NULL, category TEXT NOT NULL CHECK(category IN ('funding','outcome')), unit TEXT NOT NULL, precision INTEGER NOT NULL DEFAULT 0, default_aggregation TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS project_requirements(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE, milestone_id INTEGER REFERENCES project_milestones(id) ON UPDATE CASCADE ON DELETE SET NULL, target_date TEXT NOT NULL, metric_code TEXT NOT NULL REFERENCES metric_definitions(code), outcome_category TEXT NOT NULL DEFAULT '', target_value INTEGER NOT NULL CHECK(target_value>=0), target_mode TEXT NOT NULL CHECK(target_mode IN ('cumulative','period')), comparison TEXT NOT NULL CHECK(comparison IN ('gte','lte','eq')), calculation_strategy TEXT NOT NULL CHECK(calculation_strategy IN ('LATEST_CUMULATIVE_TARGET','SUM_PERIOD_TARGETS')), description TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS project_actuals(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE, occurred_date TEXT NOT NULL, metric_code TEXT NOT NULL REFERENCES metric_definitions(code), outcome_category TEXT NOT NULL DEFAULT '', value INTEGER NOT NULL CHECK(value>=0), description TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '', reference TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS project_status_records(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE, recorded_at TEXT NOT NULL, stage TEXT NOT NULL DEFAULT '', risk_level TEXT NOT NULL CHECK(risk_level IN ('无风险','低','中','高')), needs_attention INTEGER NOT NULL DEFAULT 0, current_situation TEXT NOT NULL DEFAULT '', risk_description TEXT NOT NULL DEFAULT '', action_taken TEXT NOT NULL DEFAULT '', action_result TEXT NOT NULL DEFAULT '', next_plan TEXT NOT NULL DEFAULT '', created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS audit_logs(id INTEGER PRIMARY KEY AUTOINCREMENT, project_name TEXT NOT NULL DEFAULT '', object_type TEXT NOT NULL, record_key TEXT NOT NULL, action TEXT NOT NULL, operator TEXT NOT NULL, operated_at TEXT NOT NULL, before_json TEXT, after_json TEXT);
CREATE INDEX IF NOT EXISTS idx_projects_filters ON projects(region,project_year,type,archived);
CREATE INDEX IF NOT EXISTS idx_milestones_project_date ON project_milestones(project_name,planned_date,sort_order);
CREATE INDEX IF NOT EXISTS idx_requirements_project_date ON project_requirements(project_name,target_date,metric_code,outcome_category);
CREATE INDEX IF NOT EXISTS idx_actuals_project_date ON project_actuals(project_name,occurred_date,metric_code,outcome_category);
CREATE INDEX IF NOT EXISTS idx_status_project_date ON project_status_records(project_name,recorded_at DESC);
INSERT OR IGNORE INTO schema_versions(version,applied_at) VALUES(1,datetime('now'));
INSERT OR IGNORE INTO metric_definitions(code,name,category,unit,precision,default_aggregation,enabled) VALUES
 ('funding','经费执行','funding','分',2,'SUM_TO_DATE',1),('outcome','成果数量','outcome','项',0,'SUM_TO_DATE',1);`
	if _, err := s.db.Exec(schema); err != nil {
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
	return Dictionary{Provinces: provinces, ProjectTypes: []string{"政府项目", "国网项目", "科技项目", "其他"}, Stages: []string{"策划中", "申报中", "已立项", "执行中", "已完成", "暂停", "失败", "终止"}, RiskLevels: []string{"无风险", "低", "中", "高"}, MilestoneStatuses: []string{"未开始", "进行中", "已完成", "已延期", "已取消"}, OutcomeCategories: []string{"论文", "专利", "报告", "标准", "系统", "其他"}}
}

func (s *Server) routes() {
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
	s.mux.HandleFunc("POST /api/projects", s.createProject)
	s.mux.HandleFunc("DELETE /api/projects", s.clearProjects)
	s.mux.HandleFunc("GET /api/project", s.projectDetail)
	s.mux.HandleFunc("PUT /api/project", s.updateProject)
	s.mux.HandleFunc("DELETE /api/project", s.deleteProject)
	s.mux.HandleFunc("POST /api/project/rename", s.renameProject)
	s.mux.HandleFunc("GET /api/evaluations", s.evaluations)
	s.mux.HandleFunc("GET /api/milestones", s.listMilestones)
	s.mux.HandleFunc("POST /api/milestones", s.createMilestone)
	s.mux.HandleFunc("GET /api/milestones/{id}", s.getMilestone)
	s.mux.HandleFunc("PUT /api/milestones/{id}", s.updateMilestone)
	s.mux.HandleFunc("DELETE /api/milestones/{id}", s.deleteMilestone)
	s.mux.HandleFunc("GET /api/requirements", s.listRequirements)
	s.mux.HandleFunc("POST /api/requirements", s.createRequirement)
	s.mux.HandleFunc("GET /api/requirements/{id}", s.getRequirement)
	s.mux.HandleFunc("PUT /api/requirements/{id}", s.updateRequirement)
	s.mux.HandleFunc("DELETE /api/requirements/{id}", s.deleteRequirement)
	s.mux.HandleFunc("GET /api/actuals", s.listActuals)
	s.mux.HandleFunc("POST /api/actuals", s.createActual)
	s.mux.HandleFunc("GET /api/actuals/{id}", s.getActual)
	s.mux.HandleFunc("PUT /api/actuals/{id}", s.updateActual)
	s.mux.HandleFunc("DELETE /api/actuals/{id}", s.deleteActual)
	s.mux.HandleFunc("GET /api/statuses", s.listStatuses)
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
	u, ok := s.auth(r, roles...)
	if !ok {
		status := 401
		code := "unauthenticated"
		msg := "请先登录"
		if len(roles) > 0 {
			status = 403
			code = "forbidden"
			msg = "无权执行此操作"
		}
		fail(w, status, code, msg, nil)
	}
	return u, ok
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
	if _, ok := s.require(w, r, "admin"); !ok {
		return
	}
	var d Dictionary
	if decode(r, &d) != nil || len(d.Provinces) == 0 || len(d.ProjectTypes) == 0 || len(d.Stages) == 0 || len(d.RiskLevels) == 0 {
		badRequest(w, "省份、项目类型、阶段和风险等级不能为空")
		return
	}
	b, _ := json.Marshal(d)
	if _, err := s.db.Exec("UPDATE config SET payload=? WHERE id=1", b); err != nil {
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
