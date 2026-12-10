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
func seedSystemData(db schemaDatabase) error {
	defaults := []struct{ id, name, password, role string }{{"admin", "管理员", "admin123", "admin"}, {"liujingwen", "刘景文", "liujingwen", "user"}, {"yuquanqing", "蔚泉清", "yuquanqing", "user"}, {"tianyu", "田羽", "tianyu", "user"}, {"qinxiaomin", "秦晓敏", "qinxiaomin", "user"}, {"luyuhua", "卢玉华", "luyuhua", "user"}, {"wangchen", "王晨", "wangchen", "user"}}
	for _, u := range defaults {
		var exists int
		if err := db.QueryRow("SELECT COUNT(*) FROM users WHERE username=?", u.id).Scan(&exists); err != nil {
			return err
		}
		if exists != 0 {
			continue
		}
		h, err := hash(u.password)
		if err != nil {
			return err
		}
		if _, err = db.Exec("INSERT INTO users(id,username,password,name,role,status) VALUES(?,?,?,?,?,'启用')", "u-"+u.id, u.id, h, u.name, u.role); err != nil {
			return err
		}
	}
	var exists int
	if err := db.QueryRow("SELECT COUNT(*) FROM config").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		b, _ := json.Marshal(defaultConfig())
		_, err := db.Exec("INSERT INTO config(id,payload) VALUES(1,?)", b)
		return err
	}
	return nil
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
	d, err := s.businessConfig()
	if err != nil {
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
	if decode(r, &d) != nil || len(d.OutcomeCategories) == 0 {
		badRequest(w, "成果类别不能为空")
		return
	}
	if err := validateStatusConfig(d.ProjectStatuses); err != nil {
		badRequest(w, err.Error())
		return
	}
	d.ProjectStatuses = projectStatuses()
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
func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		notFound(w, "接口不存在")
		return
	}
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
func defaultConfig() Dictionary {
	return Dictionary{ImportRoles: []string{"admin"}, DeletePolicy: "cascade", ProjectStatuses: projectStatuses(), OutcomeCategories: []string{"论文", "专利", "报告", "标准", "系统", "其他"}}
}
func (s *Server) routes() {
	s.mux.HandleFunc("GET /api/health", s.health)
	s.mux.HandleFunc("POST /api/login", s.login)
	s.mux.HandleFunc("PUT /api/me/password", s.changePassword)
	s.mux.HandleFunc("GET /api/users", s.users)
	s.mux.HandleFunc("POST /api/users", s.createUser)
	s.mux.HandleFunc("PUT /api/users/{id}", s.updateUser)
	s.mux.HandleFunc("GET /api/config", s.config)
	s.mux.HandleFunc("PUT /api/config", s.updateConfig)
	s.mux.HandleFunc("GET /api/dictionaries", s.dict)
	s.mux.HandleFunc("GET /api/project-managers", s.projectManagers)
	s.mux.HandleFunc("GET /api/projects", s.listProjects)
	s.mux.HandleFunc("POST /api/projects", s.createProject)
	s.mux.HandleFunc("DELETE /api/projects", s.clearProjects)
	s.mux.HandleFunc("GET /api/projects/filter-options", s.projectFilterOptions)
	s.mux.HandleFunc("GET /api/project", s.requireProject(s.projectDetail))
	s.mux.HandleFunc("PUT /api/project", s.requireProject(s.updateProject))
	s.mux.HandleFunc("DELETE /api/project", s.requireProject(s.deleteProject))
	s.mux.HandleFunc("GET /api/project/audits", s.requireProject(s.projectAudits))
	s.mux.HandleFunc("GET /api/project/activity", s.requireProject(s.projectActivity))
	s.mux.HandleFunc("POST /api/project/activity", s.requireProject(s.saveProgressRecord))
	s.mux.HandleFunc("PUT /api/project/issues/{id}", s.requireProject(s.updateProjectIssue))
	s.mux.HandleFunc("POST /api/projects/export", s.exportProjects)
	s.mux.HandleFunc("GET /api/projects/import/template", s.importTemplate)
	s.mux.HandleFunc("POST /api/projects/import/preview", s.previewImport)
	s.mux.HandleFunc("POST /api/projects/import", s.commitImport)
	s.mux.HandleFunc("GET /api/tags", s.listTags)
	s.mux.HandleFunc("PUT /api/project/tags", s.requireProject(s.assignTags))
	for _, resource := range []string{"topics", "funding", "outcomes"} {
		s.mux.HandleFunc("POST /api/project/"+resource, s.requireProject(s.saveModuleRecord))
	}
	s.mux.HandleFunc("GET /api/project/plan", s.requireProjectPlan(s.projectPlan))
	s.mux.HandleFunc("POST /api/project/plan", s.requireProjectPlan(s.createProjectPlan))
	s.mux.HandleFunc("POST /api/project/plan/nodes", s.requireProjectPlan(s.appendPlanNode))
	s.mux.HandleFunc("PUT /api/project/plan/nodes/{id}", s.requireProjectPlan(s.updatePlanNode))
	s.mux.HandleFunc("DELETE /api/project/plan/nodes/{id}", s.requireProjectPlan(s.cancelPlanNode))
	s.mux.HandleFunc("POST /api/project/plan/nodes/{id}/actions", s.requireProjectPlan(s.createPlanAction))
	s.mux.HandleFunc("PUT /api/project/plan/actions/{id}", s.requireProjectPlan(s.updatePlanAction))
	s.mux.HandleFunc("GET /api/project/plan/approvals", s.requireProjectPlan(s.listApprovalRecords))
	s.mux.HandleFunc("POST /api/project/plan/approvals", s.requireProjectPlan(s.createApprovalRecord))
	s.mux.HandleFunc("PUT /api/project/plan/approvals/{id}", s.requireProjectPlan(s.updateApprovalRecord))
	s.mux.HandleFunc("PUT /api/project/plan/followups", s.requireProjectPlan(s.configureWorkflowFollowups))
	s.mux.HandleFunc("PUT /api/project/plan/followups/{id}", s.requireProjectPlan(s.updateWorkflowFollowup))
	s.mux.HandleFunc("/", s.static)
}
