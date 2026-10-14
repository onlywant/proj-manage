package app

import (
	"fmt"
	"testing"
	"time"
)

func TestNameOnlyLedgerProgressAndRename(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "  新建项目  ", ProjectStatus: "已验收"}), &p)
	if p.ProjectName != "新建项目" || p.SuccessDate != "" || p.ProjectYear != 0 || p.ProjectStatus != "申报中" {
		t.Fatal("name-only creation changed unknown values or accepted manual status", p)
	}
	if w := call(t, s, "POST", "/api/projects", token, Project{ProjectName: p.ProjectName, SuccessDate: "2026-01-01"}); w.Code != 409 {
		t.Fatal("duplicate name with a different date accepted", w.Body.String())
	}
	endpoint := "/api/project/progress?projectId=" + p.ID
	for i, entry := range []StatusRecord{
		{RecordedAt: "2025-02-01T12:00:00+08:00", CurrentSituation: "最新业务进展", Stage: "已验收"},
		{RecordedAt: "2025-01-01T12:00:00+08:00", CurrentSituation: "补录旧进展", Stage: "待结题"},
	} {
		envelope(t, call(t, s, "POST", endpoint, token, ProgressUpdate{Version: p.Version + int64(i), Status: &entry}), nil)
	}
	item := s.enrichProject(p, "2025-03-01")
	if item.CurrentStatus == nil || item.CurrentStatus.CurrentSituation != "最新业务进展" || item.CurrentStatus.Stage != "" || item.Project.ProjectStatus != "待申报决策" {
		t.Fatal("backfill or text progress changed ledger state", item)
	}
	nodes, _ := s.fetchMilestones(p.ProjectName, p.SuccessDate)
	future := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	nodes[0].ActualCompletionDate, nodes[0].Status = future, "已完成"
	if w := call(t, s, "POST", endpoint, token, ProgressUpdate{Version: p.Version + 2, Milestones: []Milestone{nodes[0]}}); w.Code != 400 {
		t.Fatal("future actual completion accepted", w.Body.String())
	}
	stored, _ := s.getProject(p.ProjectName, "")
	if stored.Version != p.Version+2 {
		t.Fatal("failed update modified project", stored)
	}
	stored.ProjectName, stored.ProjectStatus = "改名项目", "已验收"
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, stored), &stored)
	if stored.ProjectStatus != "申报中" {
		t.Fatal("edit accepted manual project state", stored)
	}
	statuses, _ := s.fetchStatuses(stored.ProjectName, "")
	nodes, _ = s.fetchMilestones(stored.ProjectName, "")
	if len(statuses) != 2 || len(nodes) != 3 {
		t.Fatal("rename did not cascade", statuses, nodes)
	}
	var other Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "已有名称", SuccessDate: "2025-01-01"}), &other)
	stored.ProjectName = other.ProjectName
	if w := call(t, s, "PUT", "/api/project?projectId="+p.ID, token, stored); w.Code != 409 {
		t.Fatal("rename created duplicate name", w.Body.String())
	}
}

func TestConfirmedNodeStatusAndAcceptanceEvidence(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "节点证据"}), &p)
	nodes, _ := s.fetchMilestones(p.ProjectName, "")
	for i, want := range []string{"待结题", "待验收", "已验收"} {
		m := nodes[i]
		m.ActualCompletionDate, m.Status = "2025-01-01", "已完成"
		envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/milestones/%d", m.ID), token, m), nil)
		var d ProjectDetail
		envelope(t, call(t, s, "GET", "/api/project?projectId="+p.ID, token, nil), &d)
		item := s.enrichProject(d.Project, "2025-02-01")
		if d.Project.ProjectStatus != want || item.Project.ProjectStatus != want {
			t.Fatal("status sources disagree", d.Project, item.Project)
		}
		if i == 2 && (d.Project.AcceptanceDate != "2025-01-01" || item.NextMilestone != nil) {
			t.Fatal("acceptance is not actual evidence", d.Project, item.NextMilestone)
		}
	}
	var accepted Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "已知验收", AcceptanceDate: "2025-01-01"}), &accepted)
	if accepted.ProjectStatus != "已验收" {
		t.Fatal("create response missed acceptance evidence", accepted)
	}
}
