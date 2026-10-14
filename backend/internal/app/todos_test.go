package app

import (
	"testing"
	"time"
)

type todoPage struct {
	Items    []TodoItem `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"pageSize"`
	AsOfDate string     `json:"asOfDate"`
}

func TestTodosRecalculateFromNodeEvidence(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "跟进待办", ResponsibleDepartment: "研发部", Owner: "负责人"}), &p)
	query := "/api/todos?projectName=" + q(p.ProjectName)
	read := func() todoPage {
		t.Helper()
		var result todoPage
		envelope(t, call(t, s, "GET", query, token, nil), &result)
		return result
	}
	if result := read(); result.Total != 0 {
		t.Fatal("missing plans produced todos", result)
	}
	nodes, _ := s.fetchMilestones(p.ProjectName, "")
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	nodes[0].PlannedDate, nodes[1].PlannedDate = yesterday, today
	endpoint := "/api/project/progress?projectId=" + p.ID
	envelope(t, call(t, s, "POST", endpoint, token, ProgressUpdate{Version: p.Version, Milestones: nodes}), nil)
	first := read()
	if first.Total != 2 || first.Items[0].OverdueDays != 1 || first.Items[1].OverdueDays != 0 || first.AsOfDate != today || first.Items[0].Project.ID != p.ID || first.Items[0].Project.Version != p.Version+1 {
		t.Fatal(first)
	}
	var auditCount int
	s.db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&auditCount)
	for i := 0; i < 3; i++ {
		if result := read(); result.Total != 2 {
			t.Fatal("refresh duplicates or loses todo", result)
		}
	}
	var after int
	s.db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&after)
	if after != auditCount {
		t.Fatal("read generated durable side effects", auditCount, after)
	}
	envelope(t, call(t, s, "POST", endpoint, token, ProgressUpdate{Version: first.Items[0].Project.Version, Status: &StatusRecord{RecordedAt: today + "T12:00:00+08:00", CurrentSituation: "已跟进，尚未完成"}}), nil)
	if result := read(); result.Total != 2 {
		t.Fatal("text progress cleared todo", result)
	}
	stored, _ := s.getProject(p.ProjectName, "")
	nodes, _ = s.fetchMilestones(p.ProjectName, "")
	nodes[0].ActualCompletionDate, nodes[0].Status = today, "已完成"
	envelope(t, call(t, s, "POST", endpoint, token, ProgressUpdate{Version: stored.Version, Milestones: []Milestone{nodes[0]}}), nil)
	if result := read(); result.Total != 1 || result.Items[0].Milestone.Name != "结题" {
		t.Fatal("actual completion did not clear node todo", result)
	}
	stored, _ = s.getProject(p.ProjectName, "")
	nodes, _ = s.fetchMilestones(p.ProjectName, "")
	nodes[1].PlannedDate = tomorrow
	envelope(t, call(t, s, "POST", endpoint, token, ProgressUpdate{Version: stored.Version, Milestones: []Milestone{nodes[1]}}), nil)
	if result := read(); result.Total != 0 {
		t.Fatal("plan change did not recalculate", result)
	}
	stored, _ = s.getProject(p.ProjectName, "")
	stored.AcceptanceDate = today
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, stored), &stored)
	nodes, _ = s.fetchMilestones(p.ProjectName, "")
	nodes[1].PlannedDate = yesterday
	envelope(t, call(t, s, "POST", endpoint, token, ProgressUpdate{Version: stored.Version, Milestones: []Milestone{nodes[1]}}), nil)
	if result := read(); result.Total != 0 {
		t.Fatal("accepted project generated todo", result)
	}
}

func TestTodoFiltersPaginationAndNodeGuards(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	if w := call(t, s, "GET", "/api/todos", "", nil); w.Code != 401 {
		t.Fatal("todos exposed without login")
	}
	for _, name := range []string{"待办甲", "待办乙"} {
		var p Project
		envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: name, ResponsibleDepartment: name, ManagerID: "u-admin", PlannedEndDate: "2025-01-01", ProjectStatus: "中止"}), &p)
		nodes, _ := s.fetchMilestones(p.ProjectName, "")
		nodes[0].Status, nodes[0].Description = "已取消", "不能跳过必经节点"
		if w := call(t, s, "POST", "/api/project/progress?projectId="+p.ID, token, ProgressUpdate{Version: p.Version, Milestones: []Milestone{nodes[0]}}); w.Code != 400 {
			t.Fatal("required node cancellation accepted", w.Body.String())
		}
	}
	var result todoPage
	envelope(t, call(t, s, "GET", "/api/todos?pageSize=1&page=2&managerId=u-admin", token, nil), &result)
	if result.Total != 2 || len(result.Items) != 1 || result.Page != 2 || result.PageSize != 1 {
		t.Fatal(result)
	}
	envelope(t, call(t, s, "GET", "/api/todos?responsibleDepartment="+q("待办甲")+"&projectName="+q("甲"), token, nil), &result)
	if result.Total != 1 || result.Items[0].Project.ProjectName != "待办甲" {
		t.Fatal(result)
	}
	envelope(t, call(t, s, "GET", "/api/todos?managerId=missing&page=999999999999999999", token, nil), &result)
	if result.Total != 0 || len(result.Items) != 0 {
		t.Fatal(result)
	}
}
