package app

import (
	"bytes"
	"github.com/xuri/excelize/v2"
	"strings"
	"testing"
	"time"
)

func moduleSave(t *testing.T, s *Server, token string, p Project, v ModuleRecord) ModuleRecord {
	t.Helper()
	stored, e := projectByID(s.db, p.ID)
	if e != nil {
		t.Fatal(e)
	}
	resource := map[string]string{"topic": "topics", "funding": "funding", "outcome": "outcomes"}[v.Kind]
	w := call(t, s, "POST", "/api/project/"+resource+"?projectId="+p.ID, token, map[string]any{"version": stored.Version, "record": v})
	if w.Code != 200 {
		t.Fatalf("module save %d: %s", w.Code, w.Body.String())
	}
	var out ModuleRecord
	envelope(t, w, &out)
	return out
}
func exportFile(t *testing.T, s *Server, token string, p Project, history, template bool) *excelize.File {
	t.Helper()
	w := call(t, s, "POST", "/api/projects/export", token, map[string]any{"projectIds": []string{p.ID, p.ID}, "asOfDate": time.Now().Format("2006-01-02"), "history": history, "template": template})
	if w.Code != 200 {
		t.Fatalf("export %d: %s", w.Code, w.Body.String())
	}
	f, e := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { f.Close() })
	return f
}
func TestCurrentExportOmitsInternalFieldsAndIncludesCurrentModules(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	topic := moduleSave(t, s, token, p, ModuleRecord{Kind: "topic", Name: "课题旧名", Number: "0001"})
	topic.Name = "课题新名"
	topic = moduleSave(t, s, token, p, topic)
	moduleSave(t, s, token, p, ModuleRecord{Kind: "funding", TopicID: topic.ID, Date: "2026-01-01", NationalBudget: "10.123456", NationalActual: "0"})
	moduleSave(t, s, token, p, ModuleRecord{Kind: "funding", TopicID: topic.ID, Date: "2026-02-01", NationalBudget: "20", NationalActual: "7"})
	moduleSave(t, s, token, p, ModuleRecord{Kind: "outcome", TopicID: topic.ID, Date: "2026-02-01", Category: "专利", Requirement: "形成2项专利", Progress: "已提交1项"})
	activitySave(t, s, token, p, ProgressRecord{NodeID: &plan.Nodes[0].ID, RecordedAt: "2026-02-01T09:00:00+08:00", CurrentSituation: "准备报备资料"}, map[string]any{"newIssue": ProjectIssue{Description: "待补证明", Owner: "张三"}})
	f := exportFile(t, s, token, p, false, false)
	for _, sheet := range f.GetSheetList() {
		rows, e := f.GetRows(sheet)
		if e != nil {
			t.Fatal(e)
		}
		for _, header := range rows[0] {
			for _, bad := range []string{"项目ID", "记录ID", "记录版本", "项目版本", "操作人", "版本号", "健康状态", "已归档", "累计到账", "累计支出", "全部项目动态"} {
				if strings.Contains(header, bad) {
					t.Fatalf("unexpected default field %s in %s", header, sheet)
				}
			}
		}
	}
	for _, sheet := range []string{"基本信息", "时间信息", "本单位课题", "资金要求与使用", "成果要求与进展", "问题清单", "跟进记录", "项目节点", "计划动作"} {
		if i, e := f.GetSheetIndex(sheet); e != nil || i < 0 {
			t.Fatalf("missing %s", sheet)
		}
	}
	topics, _ := f.GetRows("本单位课题")
	if len(topics) != 2 || !strings.Contains(strings.Join(topics[1], "/"), "课题新名") {
		t.Fatal(topics)
	}
	funds, _ := f.GetRows("资金要求与使用")
	if len(funds) != 3 || funds[1][1] != "本单位总体" || !strings.Contains(strings.Join(funds[2], "/"), "7") {
		t.Fatal(funds)
	}
	nodes, _ := f.GetRows("项目节点")
	if len(nodes) != len(plan.Nodes)+1 {
		t.Fatal("workflow nodes missing")
	}
	actions, _ := f.GetRows("计划动作")
	if len(actions) < 2 {
		t.Fatal("actions missing")
	}
	tpl := exportFile(t, s, token, p, false, true)
	rs, _ := tpl.GetRows("本单位课题")
	if !strings.Contains(strings.Join(rs[0], "/"), "记录ID") || !strings.Contains(strings.Join(rs[1], "/"), topic.ID) {
		t.Fatal("template lost stable identity")
	}
}
func TestExportAsOfCurrentRevisionsAndHistory(t *testing.T) {
	d := ProjectDetail{Project: Project{ID: "p", ProjectName: "=公式", ProjectNo: "00001"}, AsOfDate: "2026-01-02", ModuleRecords: []ModuleRecord{{ID: "t", Kind: "topic", Name: "课题", Version: 1}, {ID: "f", Kind: "funding", TopicID: "t", Date: "2026-01-01", NationalBudget: "10", NationalActual: "0", Version: 1}, {ID: "f", Kind: "funding", TopicID: "t", Date: "2026-01-03", NationalBudget: "20", Version: 2}}, Plan: ProjectPlan{Nodes: []PlanNode{}}, Activity: ProjectActivity{Records: []ProgressRecord{}, Issues: []ProjectIssue{}}}
	b, e := buildProjectWorkbook([]ProjectDetail{d}, false, false)
	if e != nil {
		t.Fatal(e)
	}
	f, e := excelize.OpenReader(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rs, _ := f.GetRows("资金要求与使用")
	if len(rs) != 3 || rs[1][1] != "本单位总体" || strings.Contains(strings.Join(rs[2], "/"), "2026-01-03") {
		t.Fatal(rs)
	}
	formula, _ := f.GetCellFormula("基本信息", "A2")
	if formula != "" {
		t.Fatal("text converted into formula")
	}
	d.Activity.Records = []ProgressRecord{{RecordedAt: "2026-01-01T09:00:00+08:00", CurrentSituation: strings.Repeat("长", 10000)}, {RecordedAt: "2026-01-01T10:00:00+08:00", CurrentSituation: strings.Repeat("长", 10000)}, {RecordedAt: "2026-01-01T11:00:00+08:00", CurrentSituation: strings.Repeat("长", 10000)}, {RecordedAt: "2026-01-01T12:00:00+08:00", CurrentSituation: strings.Repeat("长", 10000)}}
	if _, e = buildProjectWorkbook([]ProjectDetail{d}, false, false); e != nil {
		t.Fatal("long history must export as rows", e)
	}
}
func TestRemovedAPIsAndMandatoryProjectID(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	for _, route := range []string{"/api/milestones", "/api/requirements", "/api/actuals", "/api/statuses", "/api/evaluations", "/api/metrics", "/api/todos", "/api/reports", "/api/project/funding", "/api/project/detail-record"} {
		w := call(t, s, "GET", route, token, nil)
		if w.Code != 404 {
			t.Fatalf("retired API %s: %d", route, w.Code)
		}
	}
	if w := call(t, s, "GET", "/api/project?projectName=missing", token, nil); w.Code != 400 {
		t.Fatal("name identity still accepted")
	}
	if w := call(t, s, "POST", "/api/projects/export", "", map[string]any{"projectIds": []string{"missing"}}); w.Code != 401 {
		t.Fatal("export requires authentication")
	}
}
