package app

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"net/http"
	"testing"
)

func TestDetailTopicsProgressAndExport(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "多课题文字进度"}), &p)
	save := func(v DetailRecord) DetailRecord {
		t.Helper()
		var result DetailRecord
		envelope(t, call(t, s, "POST", "/api/project/detail-record?projectId="+p.ID, token, map[string]any{"version": p.Version, "record": v}), &result)
		p.Version++
		return result
	}
	t1 := save(DetailRecord{Kind: "topic", Name: "课题甲", Number: "001"})
	t2 := save(DetailRecord{Kind: "topic", Name: "课题乙"})
	save(DetailRecord{Kind: "funding", TopicID: t1.ID, Date: "2026-01-01", NationalBudget: "10.123456", NationalActual: "0", Progress: "试制中"})
	save(DetailRecord{Kind: "funding", TopicID: t2.ID, Date: "2026-01-02", SelfBudget: "5", SelfActual: "0.123456"})
	save(DetailRecord{Kind: "funding", Date: "2026-01-03", NationalActual: "1.123456", Progress: "总体按计划推进"})
	out := save(DetailRecord{Kind: "outcome", TopicID: t1.ID, Category: "软件", Requirement: "完成原型并通过内部评审", Progress: "初稿已完成，正在评审", Date: "2026-01-04"})
	out.Progress = "评审通过"
	out.Date = "2026-01-05"
	save(out)
	stale := call(t, s, "POST", "/api/project/detail-record?projectId="+p.ID, token, map[string]any{"version": p.Version - 1, "record": DetailRecord{Kind: "topic", Name: "不应保存"}})
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale write: %d %s", stale.Code, stale.Body.String())
	}
	cross := call(t, s, "POST", "/api/project/detail-record?projectId="+p.ID, token, map[string]any{"version": p.Version, "record": DetailRecord{Kind: "funding", TopicID: "other-project-topic", Date: "2026-01-05"}})
	if cross.Code != http.StatusBadRequest {
		t.Fatal(cross.Code, cross.Body.String())
	}
	invalid := call(t, s, "POST", "/api/project/detail-record?projectId="+p.ID, token, map[string]any{"version": p.Version, "record": DetailRecord{Kind: "funding", Date: "2026-01-05", NationalActual: "0.1234567"}})
	if invalid.Code != http.StatusBadRequest {
		t.Fatal(invalid.Code)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	d, err := exportDetail(tx, p.ProjectName, "2026-02-01", "")
	tx.Rollback()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.DetailRecords) != 7 {
		t.Fatalf("lost revisions: %d", len(d.DetailRecords))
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
	funds, _ := f.GetRows("资金要求与进度")
	if len(funds) != 5 {
		t.Fatal(funds)
	}
	for _, row := range funds[1:] {
		if row[2] == t1.ID && (row[10] != "10.123456" || row[13] != "0") {
			t.Fatal(row)
		}
		if row[2] == t2.ID && row[14] != "0.123456" {
			t.Fatal(row)
		}
	}
	outcomes, _ := f.GetRows("成果要求与进度")
	if len(outcomes) != 3 || outcomes[1][11] != "初稿已完成，正在评审" || outcomes[2][11] != "评审通过" {
		t.Fatal(outcomes)
	}
	// Audit failure must roll back both the revision and project version.
	if _, err = s.db.Exec(`CREATE TRIGGER detail_audit_fail BEFORE INSERT ON audit_logs BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	fail := call(t, s, "POST", "/api/project/detail-record?projectId="+p.ID, token, map[string]any{"version": p.Version, "record": DetailRecord{Kind: "topic", Name: "回滚课题"}})
	if fail.Code != 500 {
		t.Fatal(fail.Code)
	}
	current, err := s.getProject(p.ProjectName, "")
	if err != nil || current.Version != p.Version {
		t.Fatal(current.Version, err)
	}
	records, err := fetchDetailRecords(s.db, p.ID)
	if err != nil || len(records) != 7 {
		t.Fatal(records, err)
	}
}
