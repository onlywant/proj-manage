package app

import (
	"bytes"
	"database/sql"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestLegacyCompoundSchemaPreservesData(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("CREATE TABLE projects(project_name TEXT,success_date TEXT,PRIMARY KEY(project_name,success_date)); INSERT INTO projects VALUES('保留项目','2025-01-01')"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := New(path, "")
	if err == nil {
		s.db.Close()
		t.Fatal("legacy schema silently accepted")
	}
	if !strings.Contains(err.Error(), "保留") {
		t.Fatal(err)
	}
	db, err = sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var name string
	if err = db.QueryRow("SELECT project_name FROM projects").Scan(&name); err != nil || name != "保留项目" {
		t.Fatal(name, err)
	}
}

func TestExportRetainsBusinessEvidenceAndPreciseFunds(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "导出业务证据", ActualMidtermDate: "2025-01-01"}), &p)
	var tag Tag
	envelope(t, call(t, s, "POST", "/api/tags", token, Tag{Category: "技术方向", Name: "芯片", Aliases: []string{"集成电路"}}), &tag)
	envelope(t, call(t, s, "PUT", "/api/project/tags?projectName="+q(p.ProjectName), token, map[string]any{"version": p.Version, "ids": []int64{tag.ID}}), nil)
	envelope(t, call(t, s, "POST", "/api/project/funding?projectName="+q(p.ProjectName), token, FundingEntry{Date: "2025-01-02", Kind: "receipt", Scope: "company", Source: "national", Amount: "0.123456"}), nil)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	d, err := exportDetail(tx, p.ProjectName, "2025-02-01", "")
	tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	if d.Project.ProjectStatus != "待结题" || !strings.Contains(d.Project.StateEvidence, "中期") || len(d.Tags) != 1 {
		t.Fatal(d.Project)
	}
	data, err := buildProjectWorkbook([]ProjectDetail{d})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, _ := f.GetRows("项目台账")
	cells := map[string]string{}
	for i, h := range rows[0] {
		if i < len(rows[1]) {
			cells[h] = rows[1][i]
		}
	}
	if !strings.Contains(cells["标签"], "芯片") || !strings.Contains(cells["判定依据"], "2025-01-01") {
		t.Fatal(cells)
	}
	funds, _ := f.GetRows("资金明细")
	if len(funds) != 2 || funds[1][5] != "0.123456" {
		t.Fatal(funds)
	}
}

func TestDeleteRejectsStaleVersion(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "并发删除")
	p.Owner = "更新后"
	envelope(t, call(t, s, "PUT", "/api/project?projectName="+q(p.ProjectName), token, p), nil)
	if w := call(t, s, "DELETE", "/api/project?projectName="+q(p.ProjectName)+"&version=1", token, nil); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := s.getProject(p.ProjectName); err != nil {
		t.Fatal("stale delete removed project", err)
	}
}

func TestReportUsesLedgerFieldFilters(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	for _, p := range []Project{
		{ProjectName: "筛选命中", ProjectYear: 2025, UndertakingCompany: "单位甲", SpecificType: "类型甲", PlannedStartDate: "2025-03-01"},
		{ProjectName: "筛选排除", ProjectYear: 2024, UndertakingCompany: "单位乙", SpecificType: "类型乙", PlannedStartDate: "2024-03-01"},
	} {
		envelope(t, call(t, s, "POST", "/api/projects", token, p), nil)
	}
	for _, filter := range []string{"projectYear=2025", "undertakingCompany=" + q("单位甲"), "specificType=" + q("类型甲"), "plannedStartFrom=2025-01-01"} {
		var report BusinessReport
		envelope(t, call(t, s, "GET", "/api/reports?"+filter, token, nil), &report)
		if report.Total != 1 || report.Details[0].Project.ProjectName != "筛选命中" {
			t.Fatal(filter, report)
		}
	}
}
