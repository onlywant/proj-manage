package app

import (
	"bytes"
	"database/sql"
	"fmt"
	"github.com/xuri/excelize/v2"
	"net/http/httptest"
	"testing"
	"time"
)

func previewWorkbook(t *testing.T, s *Server, bearer string, f *excelize.File) []ImportRow {
	t.Helper()
	buffer, e := f.WriteToBuffer()
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "/api/projects/import/preview", bytes.NewReader(buffer.Bytes()))
	r.Header.Set("Authorization", "Bearer "+bearer)
	w := httptest.NewRecorder()
	s.mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var rows []ImportRow
	envelope(t, w, &rows)
	return rows
}
func assertImportRows(t *testing.T, rows []ImportRow) {
	t.Helper()
	for _, r := range rows {
		if len(r.Errors) > 0 {
			t.Fatalf("%s:%d %v", r.Sheet, r.Row, r.Errors)
		}
	}
}
func setWorkbookCell(t *testing.T, f *excelize.File, sheet, label string, row int, value any) {
	t.Helper()
	rows, e := f.GetRows(sheet)
	if e != nil {
		t.Fatal(e)
	}
	for col, h := range rows[0] {
		if h == label {
			cell, _ := excelize.CoordinatesToCellName(col+1, row)
			if e = f.SetCellValue(sheet, cell, value); e != nil {
				t.Fatal(e)
			}
			return
		}
	}
	t.Fatal("missing header", label)
}

func TestTemplateRoundTripUpdatesAndKeepsBlankValues(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "模板回填")
	topic := moduleSave(t, s, token, p, ModuleRecord{Kind: "topic", Name: "课题", Number: "01"})
	moduleSave(t, s, token, p, ModuleRecord{Kind: "funding", TopicID: topic.ID, Date: "2026-01-01", NationalBudget: "0.123456", NationalActual: "0", SelfActual: "2"})
	f := exportFile(t, s, token, p, false, true)
	rows := previewWorkbook(t, s, token, f)
	assertImportRows(t, rows)
	p, _ = projectByID(s.db, p.ID)
	w := call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": rows})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result map[string]int
	envelope(t, w, &result)
	if result["imported"] != 0 {
		t.Fatal("unchanged template wrote records", result)
	}
	after, _ := projectByID(s.db, p.ID)
	if after.Version != p.Version {
		t.Fatal("unchanged project version changed")
	}
	setWorkbookCell(t, f, "资金要求与使用", "国拨累计使用（万元）", 2, "0.012345")
	setWorkbookCell(t, f, "资金要求与使用", "纯自筹累计使用（万元）", 2, "")
	rows = previewWorkbook(t, s, token, f)
	assertImportRows(t, rows)
	w = call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": rows})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	all, e := fetchModuleRecords(s.db, p.ID)
	if e != nil {
		t.Fatal(e)
	}
	funds := currentFunding(all, time.Now().In(exportZone).Format("2006-01-02"))
	if len(funds) != 1 || funds[0].NationalActual != "0.012345" || funds[0].SelfActual != "2" || funds[0].NationalBudget != "0.123456" {
		t.Fatal(funds)
	}
	w = call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": rows})
	if w.Code != 409 {
		t.Fatal("stale preview accepted", w.Code, w.Body.String())
	}
}

func TestNewProjectMultiSheetAndRepeatedImport(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	f := excelize.NewFile()
	defer f.Close()
	// Intentionally reverse physical sheet order; dependencies must still resolve.
	for _, spec := range []struct {
		sheet   string
		headers []any
		row     []any
	}{
		{"资金要求与使用", []any{"项目名称", "课题名称", "数据截至日期", "国拨要求（万元）", "国拨累计使用（万元）"}, []any{"新项目", "课题甲", "2026-01-01", "10.123456", "0"}},
		{"本单位课题", []any{"项目名称", "课题名称", "课题编号"}, []any{"新项目", "课题甲", "0001"}},
		{"基本信息", []any{"项目名称", "项目状态", "公司内项目负责人", "项目整体总资金（万元）"}, []any{"新项目", "执行中", "张三", "100.123456"}},
		{"跟进记录", []any{"项目名称", "跟进时间", "本次进展"}, []any{"新项目", "2026-01-02", "进行方案评审"}},
		{"问题清单", []any{"项目名称", "问题描述", "提出日期", "问题状态"}, []any{"新项目", "待确认接口", "2026-01-01", "未解决"}},
	} {
		if e := addWorkbookSheet(f, spec.sheet, spec.headers, [][]any{spec.row}); e != nil {
			t.Fatal(e)
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		rows := previewWorkbook(t, s, token, f)
		assertImportRows(t, rows)
		if attempt == 0 {
			var count int
			s.db.QueryRow("SELECT COUNT(*) FROM projects").Scan(&count)
			if count != 0 {
				t.Fatal("preview persisted project")
			}
		}
		w := call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": rows})
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for table, want := range map[string]int{"projects": 1, "project_topics": 1, "funding_usage_snapshots": 1, "project_issues": 1, "project_progress_records": 1} {
		var count int
		if e := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); e != nil || count != want {
			t.Fatal(table, count, e)
		}
	}
	p, e := s.getProject("新项目")
	if e != nil || p.ProjectStatus != "执行中" || p.Owner != "张三" || p.TotalFunding != "100.123456" {
		t.Fatal(p, e)
	}
}

func TestImportRejectsForgedFieldsAndRollsBackWholeBatch(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "原名")
	cases := [][]ImportRow{
		{{Sheet: "基本信息", Row: 2, Project: p, Exists: true, Fields: map[string]string{"projectId": "forged", "projectName": "改名"}}},
		{{Sheet: "基本信息", Row: 2, Project: p, Exists: true, Fields: map[string]string{"projectName": "改名"}}, {Sheet: "资金要求与使用", Row: 2, Project: p, Exists: true, Record: &ModuleRecord{Kind: "funding", TopicID: "other-project", Date: "2026-01-01"}, Fields: map[string]string{"date": "2026-01-01"}}},
	}
	for _, items := range cases {
		w := call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": items})
		if w.Code == 200 {
			t.Fatal("invalid import accepted")
		}
		current, e := projectByID(s.db, p.ID)
		if e != nil || current.ProjectName != p.ProjectName || current.Version != p.Version {
			t.Fatal("partial commit", current, e)
		}
	}
}

func TestHistoryExportSeparatesCurrentSnapshots(t *testing.T) {
	d := ProjectDetail{Project: Project{ProjectName: "历史"}, AsOfDate: "2026-02-01", ModuleRecords: []ModuleRecord{
		{ID: "t", Kind: "topic", Name: "课题", Version: 1}, {ID: "t", Kind: "topic", Name: "课题新名", Version: 2},
		{ID: "f1", Kind: "funding", TopicID: "t", Date: "2026-01-01", NationalActual: "10", Version: 1},
		{ID: "f2", Kind: "funding", TopicID: "t", Date: "2026-02-01", NationalActual: "20", Version: 1},
		{ID: "overall", Kind: "funding", Date: "2026-02-01", NationalActual: "30", Version: 1},
	}}
	data, e := buildProjectWorkbook([]ProjectDetail{d}, true, false)
	if e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenReader(bytes.NewReader(data))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	for sheet, want := range map[string]int{"本单位课题": 2, "本单位课题维护历史": 3, "资金要求与使用": 3, "资金要求与使用维护历史": 4} {
		rows, e := f.GetRows(sheet)
		if e != nil || len(rows) != want {
			t.Fatal(sheet, rows, e)
		}
	}
}

func TestSchemaResetPreservesAccountsAndRestartPreservesNewProjects(t *testing.T) {
	path := t.TempDir() + "/reset.db"
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`CREATE TABLE projects(project_name TEXT);INSERT INTO projects VALUES('旧项目');CREATE TABLE project_actuals(id INTEGER);CREATE TABLE users(id TEXT PRIMARY KEY,username TEXT UNIQUE,password TEXT,name TEXT,role TEXT,status TEXT);INSERT INTO users VALUES('existing','existing','hash','保留账号','admin','启用');CREATE TABLE config(id INTEGER PRIMARY KEY,payload TEXT);INSERT INTO config VALUES(1,'{}');`)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	s, e := New(path, "")
	if e != nil {
		t.Fatal(e)
	}
	var count int
	if e = s.db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name='project_actuals'").Scan(&count); e != nil || count != 0 {
		t.Fatal("old schema retained", count, e)
	}
	if e = s.db.QueryRow("SELECT COUNT(*) FROM users WHERE id='existing' AND password='hash'").Scan(&count); e != nil || count != 1 {
		t.Fatal("account changed", count, e)
	}
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "新模型项目")
	s.db.Close()
	s, e = New(path, "")
	if e != nil {
		t.Fatal(e)
	}
	defer s.db.Close()
	if _, e = projectByID(s.db, p.ID); e != nil {
		t.Fatal("restart cleared new projects", e)
	}
	rows, e := s.db.Query("PRAGMA foreign_key_check")
	if e != nil {
		t.Fatal(e)
	}
	if rows.Next() {
		t.Fatal("foreign key violation")
	}
	rows.Close()
	_, e = s.db.Exec(fmt.Sprintf("PRAGMA user_version=%d", currentSchemaVersion+1))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = New(path, ""); e == nil {
		t.Fatal("future schema version was cleared")
	}
	if _, e = projectByID(s.db, p.ID); e != nil {
		t.Fatal("future version check removed data", e)
	}
}

func TestFailedSchemaResetLeavesOriginalDatabaseIntact(t *testing.T) {
	path := t.TempDir() + "/failed-reset.db"
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	// A malformed preserved account table makes initialization fail after dropping old tables.
	_, e = db.Exec(`CREATE TABLE projects(project_name TEXT);INSERT INTO projects VALUES('旧项目');CREATE TABLE project_actuals(id INTEGER);INSERT INTO project_actuals VALUES(1);CREATE TABLE users(id TEXT PRIMARY KEY);`)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = New(path, ""); e == nil {
		t.Fatal("expected reset failure")
	}
	var name string
	if e = db.QueryRow("SELECT project_name FROM projects").Scan(&name); e != nil || name != "旧项目" {
		t.Fatal("failed initialization destroyed original projects", name, e)
	}
	var count int
	if e = db.QueryRow("SELECT COUNT(*) FROM project_actuals").Scan(&count); e != nil || count != 1 {
		t.Fatal("failed initialization destroyed old records", count, e)
	}
	var version int
	if e = db.QueryRow("PRAGMA user_version").Scan(&version); e != nil || version != 0 {
		t.Fatal("failed initialization marked schema current", version, e)
	}
}

func TestProjectDeletionCascadesCurrentEntities(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	topic := moduleSave(t, s, token, p, ModuleRecord{Kind: "topic", Name: "课题"})
	moduleSave(t, s, token, p, ModuleRecord{Kind: "funding", TopicID: topic.ID, Date: "2026-01-01", NationalActual: "0"})
	activitySave(t, s, token, p, ProgressRecord{NodeID: &plan.Nodes[0].ID, RecordedAt: "2026-01-01T09:00:00+08:00", CurrentSituation: "检查"}, map[string]any{"newIssue": ProjectIssue{Description: "待核对"}})
	p, _ = projectByID(s.db, p.ID)
	w := call(t, s, "DELETE", fmt.Sprintf("/api/project?projectId=%s&version=%d", p.ID, p.Version), token, nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, table := range []string{"project_topics", "funding_requirements", "funding_usage_snapshots", "project_issues", "project_progress_records", "progress_links", "project_plans", "plan_nodes", "plan_actions", "standard_workflows", "workflow_followups", "project_status_history"} {
		var count int
		if e := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); e != nil || count != 0 {
			t.Fatal(table, count, e)
		}
	}
}

func TestImportCorrectsResolutionAndRejectsEmptyResult(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	first := activitySave(t, s, token, p, ProgressRecord{NodeID: &plan.Nodes[0].ID, RecordedAt: "2026-01-01T09:00:00+08:00", CurrentSituation: "发现问题"}, map[string]any{"newIssue": ProjectIssue{Description: "待核对"}})
	activity, e := fetchActivity(s.db, p.ID)
	if e != nil {
		t.Fatal(e)
	}
	issue := activity.Issues[0]
	resolved := activitySave(t, s, token, p, ProgressRecord{NodeID: &plan.Nodes[0].ID, IssueID: first.IssueID, RecordedAt: "2026-01-02T09:00:00+08:00", CurrentSituation: "完成核对", ActionResult: "原解决结果"}, map[string]any{"resolveIssue": true, "actualResolveDate": "2026-01-02", "issueVersion": issue.Version})
	f := exportFile(t, s, token, p, false, true)
	rows, e := f.GetRows("跟进记录")
	if e != nil {
		t.Fatal(e)
	}
	for row := 2; row <= len(rows); row++ {
		var target bool
		for _, value := range rows[row-1] {
			if value == fmt.Sprint(resolved.ID) {
				target = true
			}
		}
		if target {
			setWorkbookCell(t, f, "跟进记录", "动作结果", row, "纠正解决结果")
			break
		}
	}
	preview := previewWorkbook(t, s, token, f)
	assertImportRows(t, preview)
	w := call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": preview})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	activity, e = fetchActivity(s.db, p.ID)
	if e != nil || activity.Issues[0].Resolution != "纠正解决结果" {
		t.Fatal(activity, e)
	}
	p, _ = projectByID(s.db, p.ID)
	var record ProgressRecord
	for _, v := range activity.Records {
		if v.ID == resolved.ID {
			record = v
		}
	}
	w = call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": []ImportRow{{Sheet: "跟进记录", Row: 2, Project: p, Exists: true, Progress: &record, Fields: map[string]string{"actionResult": " ", "recordedAt": "2026-01-02T09:00:00+08:00"}}}})
	if w.Code == 200 {
		t.Fatal("empty resolution accepted")
	}
	activity, _ = fetchActivity(s.db, p.ID)
	if activity.Issues[0].Resolution != "纠正解决结果" {
		t.Fatal("failed import changed resolution")
	}
}
