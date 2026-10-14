package app

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestProjectExportWorkbook(t *testing.T) {
	d := ProjectDetail{Project: Project{SuccessDate: "2026-01-01", ProjectName: "=公式项目", ProjectNo: "00001", TotalFunding: "123.45"}, AsOfDate: "2026-09-22",
		Milestones:   []Milestone{{ID: 1, Name: "启动"}, {ID: 2, Name: "验收"}},
		Requirements: []Requirement{{MilestoneID: exportID(2), MetricCode: "funding", FundingSource: "national", TargetValue: 10000}},
		Statuses:     []StatusRecord{{ID: 1, RecordedAt: "2026-01-01T09:00:00+08:00", CurrentSituation: "首条\n完整换行", ActionTaken: "已采取动作"}, {ID: 2, RecordedAt: "2026-02-01T09:00:00+08:00", CurrentSituation: "末条", NextPlan: "完整计划"}}}
	data, err := buildProjectWorkbook([]ProjectDetail{d})
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if len(f.GetSheetList()) != 5 {
		t.Fatal("expected ledger, funding details, topics, funding progress and outcomes")
	}
	rows, err := f.GetRows("项目台账")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected one project row, got %d", len(rows))
	}
	cells := map[string]string{}
	for i, h := range rows[0] {
		cells[h] = rows[1][i]
	}
	if cells["项目编号"] != "00001" || cells["项目总经费（万元）"] != "123.45" {
		t.Fatal(cells)
	}
	for _, word := range []string{"首条\n完整换行", "末条", "已采取动作", "完整计划"} {
		if !strings.Contains(cells["全部项目动态"], word) {
			t.Fatalf("missing %s", word)
		}
	}
	if !strings.Contains(cells["全部里程碑"], "启动") || !strings.Contains(cells["全部里程碑"], "验收") || !strings.Contains(cells["全部目标要求"], "验收（编号：2）") {
		t.Fatal("missing related records")
	}
	formula, _ := f.GetCellFormula("项目台账", "A2")
	if formula != "" {
		t.Fatal("user text became formula")
	}
	d.Statuses[0].CurrentSituation = strings.Repeat("长", 32768)
	if _, err = buildProjectWorkbook([]ProjectDetail{d}); err == nil || !strings.Contains(err.Error(), "全部项目动态") {
		t.Fatalf("expected overflow error, got %v", err)
	}
}
func exportID(v int64) *int64 { return &v }
func TestProjectExportAPI(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "导出测试")
	req := map[string]any{"projects": []ProjectIdentity{{p.ProjectName, p.SuccessDate}, {p.ProjectName, p.SuccessDate}}, "asOfDate": "2026-09-22"}
	if w := call(t, s, http.MethodPost, "/api/projects/export", "", req); w.Code != 401 {
		t.Fatal(w.Code)
	}
	w := call(t, s, http.MethodPost, "/api/projects/export", token, req)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	f, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, _ := f.GetRows("项目台账")
	if len(rows) != 2 {
		t.Fatal("duplicate selection exported twice")
	}
	for _, input := range []any{map[string]any{"projectNames": []string{}}, map[string]any{"projectNames": []string{p.ProjectName, "已删除"}}, map[string]any{"projectNames": []string{p.ProjectName}, "asOfDate": "bad"}} {
		if w := call(t, s, http.MethodPost, "/api/projects/export", token, input); w.Code != 400 {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	}
	var names []ProjectIdentity
	envelope(t, call(t, s, http.MethodGet, "/api/projects?namesOnly=true&keyword="+q("导出测试"), token, nil), &names)
	if len(names) != 1 || names[0].ProjectName != p.ProjectName {
		t.Fatal(names)
	}
}
