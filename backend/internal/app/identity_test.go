package app

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompositeSchemaUpgradePreservesLedger(t *testing.T) {
	s := newTestServer(t)
	rows, err := s.db.Query("SELECT sql FROM sqlite_master WHERE sql IS NOT NULL AND type IN ('table','index') AND name NOT LIKE 'sqlite_%' ORDER BY type DESC,name")
	if err != nil {
		t.Fatal(err)
	}
	definitions := []string{}
	for rows.Next() {
		var sql string
		if err = rows.Scan(&sql); err != nil {
			t.Fatal(err)
		}
		definitions = append(definitions, sql)
	}
	rows.Close()
	schema := strings.Join(definitions, ";\n") + ";"
	schema = strings.ReplaceAll(schema, "CREATE TABLE ", "CREATE TABLE IF NOT EXISTS ")
	schema = strings.ReplaceAll(schema, "CREATE INDEX ", "CREATE INDEX IF NOT EXISTS ")
	if _, err = s.db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"project_requirements", "project_actuals", "project_milestones", "project_status_records", "audit_logs", "projects"} {
		if _, err = s.db.Exec("DROP TABLE " + table); err != nil {
			t.Fatal(err)
		}
	}
	legacy := strings.ReplaceAll(schema, "project_name TEXT NOT NULL, project_no", "project_name TEXT PRIMARY KEY, project_no")
	legacy = strings.ReplaceAll(legacy, ", PRIMARY KEY(project_name,success_date)", "")
	legacy = strings.ReplaceAll(legacy, "project_name TEXT NOT NULL, project_success_date TEXT NOT NULL,", "project_name TEXT NOT NULL REFERENCES projects(project_name) ON UPDATE CASCADE ON DELETE CASCADE,")
	legacy = strings.ReplaceAll(legacy, ", FOREIGN KEY(project_name,project_success_date) REFERENCES projects(project_name,success_date) ON UPDATE CASCADE ON DELETE CASCADE", "")
	legacy = strings.ReplaceAll(legacy, "project_success_date TEXT NOT NULL DEFAULT '', ", "")
	legacy = strings.ReplaceAll(legacy, "(project_name,project_success_date,", "(project_name,")
	if _, err = s.db.Exec(legacy); err != nil {
		t.Fatal(err)
	}
	p := Project{ProjectName: "升级项目", SuccessDate: "2023", ProjectYear: 2026, Version: 1}
	if _, err = insertProject(s.db, p); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO project_actuals(project_name,occurred_date,metric_code,funding_source,value,created_by,created_at,updated_by,updated_at) VALUES('升级项目','2026-01-01','funding','national','0.123456','a','t','a','t')`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}
	if err = s.installCompositeSchema(schema); err != nil {
		t.Fatal(err)
	}
	actuals, err := s.fetchActuals("升级项目", "2023")
	if err != nil || len(actuals) != 1 || actuals[0].SuccessDate != "2023" {
		t.Fatal(actuals, err)
	}
	p.SuccessDate = "2024"
	if _, err = insertProject(s.db, p); err != nil {
		t.Fatal("composite uniqueness not installed", err)
	}
	if err = s.installCompositeSchema(schema); err != nil {
		t.Fatal("restart", err)
	}
}

func TestSuccessDateCompositeIdentityIsolation(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	a := Project{ProjectName: "同名项目", SuccessDate: "2025-03-01", ProjectYear: 2026}
	b := a
	b.SuccessDate = "2025-06-01"
	envelope(t, call(t, s, "POST", "/api/projects", token, a), &a)
	envelope(t, call(t, s, "POST", "/api/projects", token, b), &b)
	if w := call(t, s, "POST", "/api/projects", token, a); w.Code != 409 {
		t.Fatal("same name/date accepted")
	}
	var milestone Milestone
	envelope(t, call(t, s, "POST", "/api/milestones", token, Milestone{ProjectName: a.ProjectName, SuccessDate: a.SuccessDate, Name: "甲节点", PlannedDate: "2026-12-01", Status: "未开始"}), &milestone)
	envelope(t, call(t, s, "POST", "/api/actuals", token, Actual{ProjectName: b.ProjectName, SuccessDate: b.SuccessDate, OccurredDate: "2026-01-01", MetricCode: "funding", FundingSource: "national", Value: 12.34}), nil)
	if w := call(t, s, "POST", "/api/requirements", token, Requirement{ProjectName: b.ProjectName, SuccessDate: b.SuccessDate, MilestoneID: &milestone.ID, TargetDate: "2026-12-01", MetricCode: "funding", FundingSource: "national", TargetMode: "cumulative", Comparison: "gte", TargetValue: 10}); w.Code != 400 {
		t.Fatal("cross-project milestone linked")
	}
	read := func(p Project) ProjectDetail {
		var d ProjectDetail
		envelope(t, call(t, s, "GET", "/api/project?projectName="+q(p.ProjectName)+"&successDate="+q(p.SuccessDate), token, nil), &d)
		return d
	}
	da, db := read(a), read(b)
	if len(da.Actuals) != 0 || len(db.Milestones) != 0 || len(da.Milestones) != 1 || len(db.Actuals) != 1 {
		t.Fatal("cross-project leakage")
	}
	original := a.SuccessDate
	a.SuccessDate = "2024"
	envelope(t, call(t, s, "PUT", "/api/project?projectName="+q(a.ProjectName)+"&successDate="+q(original), token, a), &a)
	da = read(a)
	if len(da.Milestones) != 1 || da.Milestones[0].SuccessDate != "2024" {
		t.Fatal("date cascade failed")
	}
	original = a.SuccessDate
	a.SuccessDate = b.SuccessDate
	if w := call(t, s, "PUT", "/api/project?projectName="+q(a.ProjectName)+"&successDate="+q(original), token, a); w.Code != 409 {
		t.Fatal("date collision accepted")
	}
	a.SuccessDate = original
	w := call(t, s, "POST", "/api/projects/export", token, map[string]any{"projects": []ProjectIdentity{{a.ProjectName, a.SuccessDate}, {b.ProjectName, b.SuccessDate}}})
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	f, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, _ := f.GetRows("项目台账")
	if len(rows) != 3 {
		t.Fatal("export lost same-name project")
	}
	r := httptest.NewRequest("GET", "/api/project?projectName="+q(a.ProjectName), nil)
	r.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	s.mux.ServeHTTP(rec, r)
	if rec.Code != 400 {
		t.Fatal("missing success date accepted")
	}
	envelope(t, call(t, s, "DELETE", "/api/project?projectName="+q(a.ProjectName)+"&successDate="+q(a.SuccessDate), token, nil), nil)
	if len(read(b).Actuals) != 1 {
		t.Fatal("deletion affected other project")
	}
}

func TestImportUsesSuccessDateNotProjectYear(t *testing.T) {
	rows := [][]string{{"项目名称", "项目总经费（包括外单位、万元）", "我司获国拨（万元）", "我司纯自筹（万元）", "我司获国网配套（万元）", "申报成功日期", "项目年份"}, {"重复名称", "1", "1", "0", "0", "2024", "2026"}, {"重复名称", "1", "1", "0", "0", "2025", "2026"}}
	parsed, err := parseLedgerRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range parsed {
		if len(r.Errors) > 0 {
			t.Fatal(r.Errors)
		}
	}
	rows = append(rows, []string{"重复名称", "1", "1", "0", "0", "2024", "2023"})
	parsed, err = parseLedgerRows(rows)
	if err != nil || len(parsed[2].Errors) == 0 {
		t.Fatal("year wrongly used as identity")
	}
	rows[3][5] = ""
	parsed, _ = parseLedgerRows(rows)
	if len(parsed[2].Errors) == 0 {
		t.Fatal("missing success date invented")
	}
}
