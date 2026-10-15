package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	s, e := New(t.TempDir()+"/app.db", "")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.db.Close() })
	// Test fixtures explicitly authorize import and cascade deletion. Production defaults remain unconfigured.
	d := defaultConfig()
	d.ImportRoles = []string{"admin"}
	d.DeletePolicy = "cascade"
	raw, _ := json.Marshal(d)
	if _, e = s.db.Exec("UPDATE config SET payload=? WHERE id=1", raw); e != nil {
		t.Fatal(e)
	}
	return s
}
func call(t *testing.T, s *Server, method, path, bearer string, value any) *httptest.ResponseRecorder {
	t.Helper()
	var body []byte
	if value != nil {
		body, _ = json.Marshal(value)
	}
	// Existing single-project fixtures use successDate=2026; identity boundary tests use raw requests.
	parsed, _ := url.Parse(path)
	if method == "DELETE" && parsed.Path == "/api/project" && parsed.Query().Get("version") == "" {
		var version int64
		if s.db.QueryRow("SELECT version FROM projects WHERE project_name=?", parsed.Query().Get("projectName")).Scan(&version) == nil {
			values := parsed.Query()
			values.Set("version", fmt.Sprint(version))
			parsed.RawQuery = values.Encode()
			path = parsed.String()
		}
	}
	if parsed.Query().Get("projectName") != "" && parsed.Query().Get("successDate") == "" {
		values := parsed.Query()
		values.Set("successDate", "2026-01-01")
		parsed.RawQuery = values.Encode()
		path = parsed.String()
	}
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, r)
	return w
}
func envelope(t *testing.T, w *httptest.ResponseRecorder, out any) {
	t.Helper()
	var e struct {
		Data  json.RawMessage `json:"data"`
		Error string          `json:"error"`
		Code  string          `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
		t.Fatalf("invalid response %d: %s", w.Code, w.Body.String())
	}
	if e.Error != "" {
		t.Fatalf("response %d %s: %s", w.Code, e.Code, e.Error)
	}
	if out != nil {
		if err := json.Unmarshal(e.Data, out); err != nil {
			t.Fatalf("decode data: %v (%s)", err, e.Data)
		}
	}
}
func loginToken(t *testing.T, s *Server, username, password string) string {
	t.Helper()
	var v struct {
		Token string `json:"token"`
	}
	w := call(t, s, http.MethodPost, "/api/login", "", map[string]string{"username": username, "password": password})
	if w.Code != 200 {
		t.Fatalf("login %d: %s", w.Code, w.Body.String())
	}
	envelope(t, w, &v)
	return v.Token
}
func createProjectForTest(t *testing.T, s *Server, token, name string) Project {
	t.Helper()
	p := Project{SuccessDate: "2026-01-01", ProjectName: name, ProjectNo: "P-1", Region: "江苏", Type: "科技项目", SpecificType: "研发", ProjectYear: 2026, Owner: "张三", TotalFunding: "10001", PlannedEndDate: "2026-12-31"}
	w := call(t, s, http.MethodPost, "/api/projects", token, p)
	if w.Code != 201 {
		t.Fatalf("create project %d: %s", w.Code, w.Body.String())
	}
	envelope(t, w, &p)
	return p
}
func q(v string) string { return url.QueryEscape(v) }
func assertPlanReadFinishes(t *testing.T, s *Server, token, path string) {
	t.Helper()
	done := make(chan int, 1)
	go func() { done <- call(t, s, "GET", path, token, nil).Code }()
	select {
	case code := <-done:
		if code != 200 {
			t.Fatalf("plan read %d", code)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("plan read blocked with one connection")
	}
}

func TestPasswordAndDisabledSession(t *testing.T) {
	s := newTestServer(t)
	admin := loginToken(t, s, "admin", "admin123")
	ordinary := loginToken(t, s, "tianyu", "tianyu")
	if w := call(t, s, http.MethodPut, "/api/me/password", admin, map[string]string{"currentPassword": "admin123", "newPassword": "newadmin123"}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := call(t, s, http.MethodPost, "/api/login", "", map[string]string{"username": "admin", "password": "newadmin123"}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := call(t, s, http.MethodPut, "/api/users/u-tianyu", admin, map[string]string{"status": "停用"}); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := call(t, s, http.MethodGet, "/api/dictionaries", ordinary, nil); w.Code != 401 {
		t.Fatalf("disabled session=%d", w.Code)
	}
}

func TestAuthenticationAndAuthorizationAreDistinct(t *testing.T) {
	s := newTestServer(t)
	for _, token := range []string{"", "expired-token"} {
		if w := call(t, s, http.MethodDelete, "/api/project?projectId=missing", token, nil); w.Code != 401 {
			t.Fatalf("expired admin operation = %d", w.Code)
		}
		for _, path := range []string{"/api/dictionaries", "/api/users", "/api/config"} {
			if w := call(t, s, http.MethodGet, path, token, nil); w.Code != 401 {
				t.Fatalf("unauthenticated %s = %d: %s", path, w.Code, w.Body.String())
			}
		}
	}
	ordinary := loginToken(t, s, "yuquanqing", "yuquanqing")
	if w := call(t, s, http.MethodDelete, "/api/project?projectName=missing", ordinary, nil); w.Code != 403 {
		t.Fatalf("authenticated non-admin = %d: %s", w.Code, w.Body.String())
	}
}
