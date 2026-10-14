package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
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
	p := Project{SuccessDate: "2026-01-01", ProjectName: name, ProjectNo: "P-1", Region: "江苏", Type: "科技项目", SpecificType: "研发", ProjectYear: 2026, Owner: "张三", TotalFunding: "10001", CompanyTotalFunding: "9001", PlannedStartDate: "2026-01-01", PlannedEndDate: "2026-12-31"}
	w := call(t, s, http.MethodPost, "/api/projects", token, p)
	if w.Code != 201 {
		t.Fatalf("create project %d: %s", w.Code, w.Body.String())
	}
	envelope(t, w, &p)
	return p
}
func q(v string) string { return url.QueryEscape(v) }

func TestProjectNamePrimaryKeyAndCascadeRename(t *testing.T) {
	s := newTestServer(t)
	admin := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, admin, "主键项目")
	if w := call(t, s, http.MethodPost, "/api/projects", admin, p); w.Code != 409 {
		t.Fatalf("duplicate project=%d: %s", w.Code, w.Body.String())
	}
	var m Milestone
	w := call(t, s, http.MethodPost, "/api/milestones", admin, Milestone{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, Name: "技术评审", PlannedDate: "2026-06-01", Status: "未开始"})
	if w.Code != 201 {
		t.Fatalf("milestone=%d %s", w.Code, w.Body.String())
	}
	envelope(t, w, &m)
	w = call(t, s, http.MethodPost, "/api/project/rename", admin, map[string]any{"successDate": "2026-01-01", "projectName": p.ProjectName, "newProjectName": "改名后项目", "version": p.Version})
	if w.Code != 200 {
		t.Fatalf("rename=%d %s", w.Code, w.Body.String())
	}
	var renamed Project
	envelope(t, w, &renamed)
	if renamed.ProjectName != "改名后项目" || renamed.Version != 2 {
		t.Fatalf("renamed=%+v", renamed)
	}
	var childName string
	if e := s.db.QueryRow("SELECT project_name FROM project_milestones WHERE id=?", m.ID).Scan(&childName); e != nil || childName != "改名后项目" {
		t.Fatalf("cascade name=%q err=%v", childName, e)
	}
	var detail ProjectDetail
	w = call(t, s, http.MethodGet, "/api/project?projectName="+q("改名后项目")+"&asOfDate=2026-06-01", admin, nil)
	if w.Code != 200 {
		t.Fatalf("detail=%d %s", w.Code, w.Body.String())
	}
	envelope(t, w, &detail)
	if len(detail.Milestones) != 4 {
		t.Fatalf("milestones=%d", len(detail.Milestones))
	}
}

func TestForeignKeyAndRenameTransactionRollback(t *testing.T) {
	s := newTestServer(t)
	admin := loginToken(t, s, "admin", "admin123")
	first := createProjectForTest(t, s, admin, "项目甲")
	createProjectForTest(t, s, admin, "项目乙")
	w := call(t, s, http.MethodPost, "/api/milestones", admin, Milestone{SuccessDate: "2026-01-01", ProjectName: first.ProjectName, Name: "节点", PlannedDate: "2026-03-01", Status: "未开始"})
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	w = call(t, s, http.MethodPost, "/api/project/rename", admin, map[string]any{"successDate": "2026-01-01", "projectName": "项目甲", "newProjectName": "项目乙", "version": first.Version})
	if w.Code != 409 {
		t.Fatalf("duplicate rename=%d %s", w.Code, w.Body.String())
	}
	var count int
	if e := s.db.QueryRow("SELECT COUNT(*) FROM project_milestones WHERE project_name='项目甲'").Scan(&count); e != nil || count != 4 {
		t.Fatalf("rename rollback count=%d err=%v", count, e)
	}
	if _, e := s.db.Exec("INSERT INTO project_actuals(project_name,occurred_date,metric_code,outcome_category,value,created_by,created_at,updated_by,updated_at) VALUES('不存在','2026-01-01','funding','',1,'x','x','x','x')"); e == nil {
		t.Fatal("foreign key accepted missing project")
	}
}

func TestCRUDAndOptimisticLock(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "tianyu", "tianyu")
	p := createProjectForTest(t, s, token, "CRUD 项目")
	var m Milestone
	w := call(t, s, http.MethodPost, "/api/milestones", token, Milestone{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, Name: "技术评审", PlannedDate: "2026-10-01", Status: "进行中", SortOrder: 1})
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	envelope(t, w, &m)
	m.Status = "已完成"
	m.ActualCompletionDate = "2026-09-30"
	w = call(t, s, http.MethodPut, fmt.Sprintf("/api/milestones/%d", m.ID), token, m)
	if w.Code != 200 {
		t.Fatalf("update=%d %s", w.Code, w.Body.String())
	}
	var updated Milestone
	envelope(t, w, &updated)
	if updated.Version != 2 {
		t.Fatalf("version=%d", updated.Version)
	}
	m.Description = "stale"
	if w = call(t, s, http.MethodPut, fmt.Sprintf("/api/milestones/%d", m.ID), token, m); w.Code != 409 {
		t.Fatalf("stale update=%d", w.Code)
	}
	var status StatusRecord
	w = call(t, s, http.MethodPost, "/api/statuses", token, StatusRecord{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, RecordedAt: "2026-05-01T08:00:00Z", Stage: "执行中", RiskLevel: "中", NeedsAttention: true, CurrentSituation: "待协调", ActionTaken: "召开会议", ActionResult: "已确认"})
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	envelope(t, w, &status)
	status.ActionResult = "已解决"
	w = call(t, s, http.MethodPut, fmt.Sprintf("/api/statuses/%d", status.ID), token, status)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var requirement Requirement
	w = call(t, s, http.MethodPost, "/api/requirements", token, Requirement{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, TargetDate: "2026-09-01", MetricCode: "funding", FundingSource: "national", TargetValue: 5000, TargetMode: "cumulative", Comparison: "gte"})
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	envelope(t, w, &requirement)
	requirement.TargetValue = 6000
	if w = call(t, s, http.MethodPut, fmt.Sprintf("/api/requirements/%d", requirement.ID), token, requirement); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var actual Actual
	w = call(t, s, http.MethodPost, "/api/actuals", token, Actual{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-08-01", MetricCode: "funding", FundingSource: "national", Value: 1000})
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	envelope(t, w, &actual)
	actual.Value = 2000
	if w = call(t, s, http.MethodPut, fmt.Sprintf("/api/actuals/%d", actual.ID), token, actual); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	for _, endpoint := range []string{fmt.Sprintf("/api/milestones/%d", m.ID), fmt.Sprintf("/api/statuses/%d", status.ID), fmt.Sprintf("/api/requirements/%d", requirement.ID), fmt.Sprintf("/api/actuals/%d", actual.ID)} {
		if w = call(t, s, http.MethodDelete, endpoint, token, nil); w.Code != 200 {
			t.Fatalf("delete %s: %d %s", endpoint, w.Code, w.Body.String())
		}
		if w = call(t, s, http.MethodGet, endpoint, token, nil); w.Code != 404 {
			t.Fatalf("deleted get %s=%d", endpoint, w.Code)
		}
	}
}

func TestEvaluationDatesModesPrecisionAndCategories(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "计算项目")
	requests := []Requirement{{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, TargetDate: "2026-03-31", MetricCode: "funding", FundingSource: "national", TargetValue: 10001, TargetMode: "cumulative", Comparison: "gte"}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, TargetDate: "2026-06-30", MetricCode: "funding", FundingSource: "national", TargetValue: 20003, TargetMode: "cumulative", Comparison: "gte"}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, TargetDate: "2026-03-31", MetricCode: "outcome", OutcomeCategory: "论文", TargetValue: 2, TargetMode: "period", Comparison: "gte"}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, TargetDate: "2026-06-30", MetricCode: "outcome", OutcomeCategory: "论文", TargetValue: 3, TargetMode: "period", Comparison: "gte"}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, TargetDate: "2026-06-30", MetricCode: "outcome", OutcomeCategory: "专利", TargetValue: 1, TargetMode: "cumulative", Comparison: "gte"}}
	for _, x := range requests {
		w := call(t, s, http.MethodPost, "/api/requirements", token, x)
		if w.Code != 201 {
			t.Fatalf("requirement=%d %s", w.Code, w.Body.String())
		}
	}
	actuals := []Actual{{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-03-31", MetricCode: "funding", FundingSource: "national", Value: 10000}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-06-30", MetricCode: "funding", FundingSource: "national", Value: 10003}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-04-01", MetricCode: "outcome", OutcomeCategory: "论文", Value: 4}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-05-01", MetricCode: "outcome", OutcomeCategory: "专利", Value: 2}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-05-02", MetricCode: "outcome", OutcomeCategory: "报告", Value: 1}}
	for _, x := range actuals {
		w := call(t, s, http.MethodPost, "/api/actuals", token, x)
		if w.Code != 201 {
			t.Fatalf("actual=%d %s", w.Code, w.Body.String())
		}
	}
	var result struct {
		Items []Evaluation `json:"items"`
	}
	w := call(t, s, http.MethodGet, "/api/evaluations?projectName="+q(p.ProjectName)+"&asOfDate=2026-06-30", token, nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	envelope(t, w, &result)
	if len(result.Items) != 4 {
		t.Fatalf("evaluations=%+v", result.Items)
	}
	byCategory := map[string]Evaluation{}
	for _, e := range result.Items {
		byCategory[e.MetricCode+":"+e.OutcomeCategory] = e
	}
	funding := byCategory["funding:"]
	if funding.RequiredValue == nil || *funding.RequiredValue != 20003 || funding.ActualValue != 10003 || funding.Met == nil || *funding.Met {
		t.Fatalf("funding=%+v", funding)
	}
	papers := byCategory["outcome:论文"]
	if papers.RequiredValue == nil || *papers.RequiredValue != 5 || papers.ActualValue != 4 || papers.Met == nil || *papers.Met {
		t.Fatalf("papers=%+v", papers)
	}
	patents := byCategory["outcome:专利"]
	if patents.ActualValue != 2 || patents.RequiredValue == nil || *patents.RequiredValue != 1 {
		t.Fatalf("patents=%+v", patents)
	}
	reports := byCategory["outcome:报告"]
	if reports.RequiredValue != nil || reports.ActualValue != 1 || reports.CompletionRate != nil || reports.Met != nil {
		t.Fatalf("actual-only evaluation=%+v", reports)
	}
	w = call(t, s, http.MethodGet, "/api/evaluations?projectName="+q(p.ProjectName)+"&asOfDate=2026-02-01", token, nil)
	envelope(t, w, &result)
	if len(result.Items) != 0 {
		t.Fatalf("before boundary=%+v", result.Items)
	}
}

func TestValidationFilteringAndPermissions(t *testing.T) {
	s := newTestServer(t)
	admin := loginToken(t, s, "admin", "admin123")
	ordinary := loginToken(t, s, "yuquanqing", "yuquanqing")
	p := createProjectForTest(t, s, admin, "筛选目标项目")
	bad := call(t, s, http.MethodPost, "/api/actuals", admin, Actual{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-01-01", MetricCode: "outcome", Value: 1})
	if bad.Code != 400 {
		t.Fatalf("outcome without category=%d", bad.Code)
	}
	bad = call(t, s, http.MethodPost, "/api/actuals", admin, Actual{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-01-01", MetricCode: "funding", FundingSource: "national", Value: -1})
	if bad.Code != 400 {
		t.Fatalf("negative funding=%d", bad.Code)
	}
	w := call(t, s, http.MethodPost, "/api/statuses", admin, StatusRecord{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, RecordedAt: "2026-01-02T00:00:00Z", Stage: "执行中", RiskLevel: "高", NeedsAttention: true})
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	var list struct {
		Items    []ProjectListItem `json:"items"`
		Total    int               `json:"total"`
		Page     int               `json:"page"`
		PageSize int               `json:"pageSize"`
	}
	w = call(t, s, http.MethodGet, "/api/projects?keyword="+q("目标")+"&region="+q("江苏")+"&stage="+q("待申报决策")+"&riskLevel="+q("高")+"&needsAttention=true&page=1&pageSize=10", ordinary, nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	envelope(t, w, &list)
	if list.Total != 1 || list.Items[0].Project.ProjectName != p.ProjectName {
		t.Fatalf("filter result=%+v", list)
	}
	if w = call(t, s, http.MethodDelete, "/api/project?projectName="+q(p.ProjectName), ordinary, nil); w.Code != 403 {
		t.Fatalf("ordinary delete=%d", w.Code)
	}
	if w = call(t, s, http.MethodDelete, "/api/project?projectName="+q(p.ProjectName), admin, nil); w.Code != 200 {
		t.Fatalf("admin delete=%d %s", w.Code, w.Body.String())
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
		if w := call(t, s, http.MethodDelete, "/api/project?projectName=missing", token, nil); w.Code != 401 {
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
