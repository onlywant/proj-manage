package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestLedgerDecimalAndSources(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := Project{SuccessDate: "2026-01-01", ProjectName: "精确经费", ProjectYear: 2026, TotalFunding: "3129.5903", CompanyNationalFunding: "0.3", CompanySelfFunding: "20", CompanyMatchingFunding: "0"}
	envelope(t, call(t, s, "POST", "/api/projects", token, p), &p)
	for _, a := range []Actual{{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-01-01", MetricCode: "funding", FundingSource: "national", Value: 0.1}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-01-02", MetricCode: "funding", FundingSource: "national", Value: 0.2}, {SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-01-02", MetricCode: "funding", FundingSource: "self", Value: 5}} {
		envelope(t, call(t, s, "POST", "/api/actuals", token, a), nil)
	}
	var stored, kind string
	if err := s.db.QueryRow("SELECT total_funding,typeof(total_funding) FROM projects WHERE project_name=?", p.ProjectName).Scan(&stored, &kind); err != nil || stored != "3129.5903" || kind != "text" {
		t.Fatalf("decimal persistence %s %s %v", stored, kind, err)
	}
	var detail ProjectDetail
	envelope(t, call(t, s, "GET", "/api/project?projectName="+q(p.ProjectName)+"&asOfDate=2026-01-02", token, nil), &detail)
	if detail.Funding[0].Actual != "0.2" || detail.Funding[0].Remaining != "0.1" || detail.Funding[1].Actual != "5" || detail.Funding[2].Actual != "" {
		t.Fatalf("sources/precision: %+v", detail.Funding)
	}
	if w := call(t, s, "POST", "/api/actuals", token, Actual{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-01-01", MetricCode: "funding", Value: 1}); w.Code != 400 {
		t.Fatal("missing source accepted")
	}
	if w := call(t, s, "POST", "/api/actuals", token, Actual{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, OccurredDate: "2026-01-01", MetricCode: "outcome", OutcomeCategory: "技术", OutcomeName: "测试覆盖面积", Unit: "平方米", Value: 0.5}); w.Code != 201 {
		t.Fatal("decimal outcome rejected")
	}
	p.CompanyNationalFunding = "0.1234567"
	if w := call(t, s, "PUT", "/api/project?projectName="+q(p.ProjectName), token, p); w.Code != 400 {
		t.Fatal("excess decimal precision accepted")
	}
}

func TestHealthConsistencyAndFilter(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "异常项目")
	envelope(t, call(t, s, "POST", "/api/milestones", token, Milestone{SuccessDate: "2026-01-01", ProjectName: p.ProjectName, Name: "到期节点", PlannedDate: "2026-01-01", Status: "未开始"}), nil)
	var list struct {
		Items []ProjectListItem `json:"items"`
		Total int               `json:"total"`
	}
	envelope(t, call(t, s, "GET", "/api/projects?healthStatus="+q("有问题")+"&asOfDate=2026-02-01", token, nil), &list)
	var d ProjectDetail
	envelope(t, call(t, s, "GET", "/api/project?projectName="+q(p.ProjectName)+"&asOfDate=2026-02-01", token, nil), &d)
	if list.Total != 1 || d.Health.Status != "有问题" || list.Items[0].Health.Status != d.Health.Status {
		t.Fatal(list, d.Health)
	}
	workbook, err := buildProjectWorkbook([]ProjectDetail{d})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(workbook))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, _ := f.GetRows("项目台账")
	found := false
	for i, h := range rows[0] {
		if h == "健康状态" {
			found = rows[1][i] == d.Health.Status
		}
	}
	if !found {
		t.Fatal("export health differs")
	}
	p.HealthStatus = "有风险"
	if err := validateProject(&p); err == nil {
		t.Fatal("missing reason accepted")
	}
	p.HealthReason = "供应商交期存在不确定性"
	if err := validateProject(&p); err != nil {
		t.Fatal(err)
	}
	if h := assessHealth(p, nil, nil, nil, "2026-02-01"); h.Status != "有风险" {
		t.Fatal(h)
	}
}

func TestImportTransactionAndPermissions(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "保留事务项目")
	input := map[string]any{"replaceAll": false, "projects": []Project{{SuccessDate: "2026-01-01", ProjectName: "新增", ProjectYear: 2026}, {SuccessDate: "2026-01-01", ProjectName: "错误", ProjectYear: 2026, TotalFunding: "abc"}}}
	if w := call(t, s, "POST", "/api/projects/import", token, input); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	if _, err := s.getProject(p.ProjectName); err != nil {
		t.Fatal("failed preflight deleted data")
	}
	input["projects"] = []Project{{SuccessDate: "2026-01-01", ProjectName: "新基线", ProjectYear: 2026, TotalFunding: "0.1234"}}
	envelope(t, call(t, s, "POST", "/api/projects/import", token, input), nil)
	if _, err := s.getProject(p.ProjectName); err != nil {
		t.Fatal("new-only import removed original")
	}
	if w := call(t, s, http.MethodPost, "/api/projects/import", "", input); w.Code != 401 {
		t.Fatal("unauthenticated import accepted")
	}
}

func TestProvidedWorkbookPreflight(t *testing.T) {
	// The supplied workbook is optional outside this workspace.
	path := "../../../政府项目汇总表-20260923.xlsx"
	data, err := os.ReadFile(path)
	if err != nil {
		t.Skip(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := f.GetRows(f.GetSheetList()[0], excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := parseLedgerRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	errors, warnings := 0, 0
	for _, r := range preview {
		errors += len(r.Errors)
		warnings += len(r.Warnings)
		if len(r.Errors) > 0 {
			t.Logf("row %d: %v", r.Row, r.Errors)
		}
	}
	t.Logf("preflight: %d rows, %d errors, %d warnings", len(preview), errors, warnings)
	if len(preview) < 200 {
		t.Fatal("workbook rows missing")
	}
	// Validate that preflight results serialize without loss.
	if _, err = json.Marshal(preview); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyLedgerInitializationPreservesData(t *testing.T) {
	path := t.TempDir() + "/old.db"
	s, err := New(path, "")
	if err != nil {
		t.Fatal(err)
	}
	token := loginToken(t, s, "admin", "admin123")
	createProjectForTest(t, s, token, "旧基线")
	if _, err = s.db.Exec("ALTER TABLE projects RENAME COLUMN total_funding TO total_funding_cents"); err != nil {
		t.Fatal(err)
	}
	s.db.Close()
	s, err = New(path, "")
	if err == nil || s != nil || !strings.Contains(err.Error(), "保留现有数据") {
		t.Fatal("legacy initialization must fail without deleting data", s, err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name, amount string
	if err = db.QueryRow("SELECT project_name,total_funding_cents FROM projects").Scan(&name, &amount); err != nil || name != "旧基线" || amount != "10001" {
		t.Fatal("legacy project changed", name, amount, err)
	}
	var nodes, audits int
	if err = db.QueryRow("SELECT COUNT(*) FROM project_milestones").Scan(&nodes); err != nil || nodes != 3 {
		t.Fatal("legacy nodes lost", nodes, err)
	}
	if err = db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&audits); err != nil || audits != 4 {
		t.Fatal("legacy audits lost", audits, err)
	}
}

func TestOriginalPayloadDatabaseInitializationPreservesData(t *testing.T) {
	path := t.TempDir() + "/original.db"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE projects(project_name TEXT PRIMARY KEY,payload TEXT NOT NULL); CREATE TABLE histories(id INTEGER PRIMARY KEY,payload TEXT); CREATE TABLE audit_logs(id INTEGER PRIMARY KEY,payload TEXT); CREATE TABLE import_batches(id INTEGER PRIMARY KEY,payload TEXT); INSERT INTO projects VALUES('原始项目','{"amount":123}'); INSERT INTO histories VALUES(1,'原始历史'); INSERT INTO audit_logs VALUES(1,'原始审计'); INSERT INTO import_batches VALUES(1,'原始批次')`)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(path, "")
	if err == nil || s != nil || !strings.Contains(err.Error(), "payload") {
		t.Fatal("original schema should require explicit migration", s, err)
	}
	var payload string
	if err = db.QueryRow("SELECT payload FROM projects WHERE project_name='原始项目'").Scan(&payload); err != nil || payload != `{"amount":123}` {
		t.Fatal("original project lost", payload, err)
	}
	for _, table := range []string{"histories", "audit_logs", "import_batches"} {
		var count int
		if err = db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil || count != 1 {
			t.Fatal("original related data lost", table, count, err)
		}
	}
}
