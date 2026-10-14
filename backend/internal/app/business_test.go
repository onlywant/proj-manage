package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestProjectCustomTagNames(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "自定义标签"}), &p)
	envelope(t, call(t, s, "PUT", "/api/project/tags?projectName="+q(p.ProjectName), token, map[string]any{"version": p.Version, "names": []string{"自定义方向", "另一个标签", "自定义方向"}}), nil)
	tags, err := s.projectTags(p.ProjectName)
	if err != nil || len(tags) != 2 {
		t.Fatal(tags, err)
	}
	p, err = s.getProject(p.ProjectName)
	if err != nil {
		t.Fatal(err)
	}
	envelope(t, call(t, s, "PUT", "/api/project/tags?projectName="+q(p.ProjectName), token, map[string]any{"version": p.Version, "names": []string{}}), nil)
	tags, err = s.projectTags(p.ProjectName)
	if err != nil || len(tags) != 0 {
		t.Fatal(tags, err)
	}
}

func TestBusinessNameCascadeStopAndAudit(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "主键项目", PlannedMidtermDate: "2025-01-01"}), &p)
	var keys int
	s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('projects') WHERE pk>0").Scan(&keys)
	if keys != 1 {
		t.Fatal("primary key not name", keys)
	}
	if w := call(t, s, "POST", "/api/projects", token, Project{ProjectName: p.ProjectName, SuccessDate: "2026-01-01"}); w.Code != 409 {
		t.Fatal(w.Body.String())
	}
	var tag Tag
	envelope(t, call(t, s, "POST", "/api/tags", token, Tag{Category: "技术方向", Name: "芯片", Aliases: []string{"集成电路"}}), &tag)
	envelope(t, call(t, s, "PUT", "/api/project/tags?projectName="+q(p.ProjectName), token, map[string]any{"version": p.Version, "ids": []int64{tag.ID, tag.ID}}), nil)
	p, _ = s.getProject(p.ProjectName)
	var fund FundingEntry
	envelope(t, call(t, s, "POST", "/api/project/funding?projectName="+q(p.ProjectName), token, FundingEntry{Date: "2025-01-01", Kind: "receipt", Scope: "company", Source: "national", Amount: "999999999.123456"}), &fund)
	p, _ = s.getProject(p.ProjectName)
	p.ProjectName = "改名项目"
	p.SuccessDate = "2025-02-02"
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, p), &p)
	tags, err := s.projectTags(p.ProjectName)
	if err != nil || len(tags) != 1 {
		t.Fatal(tags, err)
	}
	funds, err := s.fetchFunding(p.ProjectName)
	if err != nil || len(funds) != 1 || funds[0].Amount != "999999999.123456" {
		t.Fatal(funds, err)
	}
	nodes, _ := s.fetchMilestones(p.ProjectName)
	if len(nodes) != 3 {
		t.Fatal(nodes)
	}
	var todo struct{ Total int }
	envelope(t, call(t, s, "GET", "/api/todos?projectName="+q(p.ProjectName), token, nil), &todo)
	if todo.Total != 1 {
		t.Fatal(todo)
	}
	ordinary := loginToken(t, s, "yuquanqing", "yuquanqing")
	envelope(t, call(t, s, "POST", "/api/project/stop?projectName="+q(p.ProjectName), ordinary, map[string]any{"version": p.Version, "reason": "业务取消"}), nil)
	envelope(t, call(t, s, "GET", "/api/todos?projectName="+q(p.ProjectName), token, nil), &todo)
	if todo.Total != 0 {
		t.Fatal("stopped project still due", todo)
	}
	var d ProjectDetail
	envelope(t, call(t, s, "GET", "/api/project?projectName="+q(p.ProjectName), token, nil), &d)
	if d.Project.ProjectStatus != "中止" || d.Project.Stop == nil || d.Project.Stop.PreviousStatus != "待申报决策" {
		t.Fatal(d.Project)
	}
	var historical ProjectDetail
	envelope(t, call(t, s, "GET", "/api/project?projectName="+q(p.ProjectName)+"&asOfDate=2025-02-02", token, nil), &historical)
	if historical.Project.ProjectStatus == "中止" {
		t.Fatal("current stop projected backwards")
	}
	if w := call(t, s, "DELETE", "/api/project?projectName="+q(p.ProjectName), ordinary, nil); w.Code != 403 {
		t.Fatal(w.Body.String())
	}
	envelope(t, call(t, s, "DELETE", "/api/project?projectName="+q(p.ProjectName), token, nil), nil)
	var raw string
	if err = s.db.QueryRow("SELECT before_json FROM audit_logs WHERE action='delete' AND project_name=?", p.ProjectName).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "999999999.123456") || !strings.Contains(raw, "业务取消") || !strings.Contains(raw, "芯片") {
		t.Fatal("deletion audit lacks related history", raw)
	}
}

func TestFundingPrecisionBatchRollbackAndReports(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "资金报告", CompanyNationalFunding: "1", ResponsibleDepartment: "研发", Role: "牵头"}), &p)
	endpoint := "/api/project/funding?projectName=" + q(p.ProjectName)
	for _, f := range []FundingEntry{{Date: "2025-01-01", Kind: "receipt", Scope: "company", Source: "national", Amount: "0.1"}, {Date: "2025-01-02", Kind: "receipt", Scope: "company", Source: "national", Amount: "0.2"}, {Date: "2025-01-02", Kind: "expense", Scope: "company", Source: "national", Amount: "0"}, {Date: "2025-01-03", Kind: "adjustment", Scope: "company", Source: "national", Amount: "-0.000001", Description: "预算调整依据"}} {
		envelope(t, call(t, s, "POST", endpoint, token, f), nil)
	}
	entries, _ := s.fetchFunding(p.ProjectName)
	totals := fundingTotals(p, entries, "2025-02-01", "")
	var row FundingTotals
	for _, v := range totals {
		if v.Scope == "company" && v.Source == "national" {
			row = v
		}
	}
	if row.Received != "0.3" || row.Spent != "0" || row.Budget != "0.999999" {
		t.Fatal(row)
	}
	if w := call(t, s, "POST", endpoint, token, FundingEntry{Date: "2025-01-01", Kind: "receipt", Scope: "company", Source: "national", Amount: "0.1234567"}); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	p, _ = s.getProject(p.ProjectName)
	update := ProgressUpdate{Version: p.Version, Status: &StatusRecord{RecordedAt: "2025-01-02T12:00:00+08:00", CurrentSituation: "组合记录"}, Funding: []FundingEntry{{Date: "2025-01-02", Kind: "expense", Scope: "company", Source: "national", Amount: "0.1"}}}
	if _, err := s.db.Exec("CREATE TRIGGER fail_fund BEFORE INSERT ON funding_entries BEGIN SELECT RAISE(ABORT,'failure'); END"); err != nil {
		t.Fatal(err)
	}
	if w := call(t, s, "POST", "/api/project/progress?projectName="+q(p.ProjectName), token, update); w.Code != 500 {
		t.Fatal(w.Body.String())
	}
	statuses, _ := s.fetchStatuses(p.ProjectName)
	if len(statuses) != 0 {
		t.Fatal("partial progress survived rollback")
	}
	s.db.Exec("DROP TRIGGER fail_fund")
	envelope(t, call(t, s, "POST", "/api/project/progress?projectName="+q(p.ProjectName), token, update), nil)
	var report BusinessReport
	envelope(t, call(t, s, "GET", "/api/reports?mode=progress&from=2025-01-01&to=2025-01-02&groupBy=department_role", token, nil), &report)
	if report.Total != 1 || len(report.Details) != 1 || len(report.Details[0].Progress) != 1 || len(report.Details[0].Funding) != 4 || report.Groups[0].Name != "研发 × 牵头" {
		t.Fatal(report)
	}
	update.Version = p.Version
	if w := call(t, s, "POST", "/api/project/progress?projectName="+q(p.ProjectName), token, update); w.Code != 409 {
		t.Fatal("stale combined update accepted", w.Body.String())
	}
}

func TestTagAliasDedupAndMultiGroupTotals(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var tags []Tag
	for _, v := range []Tag{{Category: "技术方向", Name: "芯片", Aliases: []string{"IC"}}, {Category: "卡脖子", Name: "关键器件"}} {
		var tag Tag
		envelope(t, call(t, s, "POST", "/api/tags", token, v), &tag)
		tags = append(tags, tag)
	}
	if w := call(t, s, "POST", "/api/tags", token, Tag{Category: "技术方向", Name: "IC"}); w.Code != 409 {
		t.Fatal("alias duplicate accepted", w.Body.String())
	}
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "多标签"}), &p)
	envelope(t, call(t, s, "PUT", "/api/project/tags?projectName="+q(p.ProjectName), token, map[string]any{"version": p.Version, "ids": []int64{tags[0].ID, tags[1].ID}}), nil)
	var report BusinessReport
	envelope(t, call(t, s, "GET", "/api/reports?mode=counts&asOfDate=2025-01-01&groupBy=tags", token, nil), &report)
	if report.Total != 1 || len(report.Groups) != 2 {
		t.Fatal(report)
	}
	var list struct{ Total int }
	envelope(t, call(t, s, "GET", fmt.Sprintf("/api/projects?tagIds=%d,%d", tags[0].ID, tags[1].ID), token, nil), &list)
	if list.Total != 1 {
		t.Fatal(list)
	}
	raw, _ := json.Marshal(report)
	if !strings.Contains(string(raw), "projectNames") {
		t.Fatal("no drilldown")
	}
}
