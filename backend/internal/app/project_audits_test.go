package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"testing"
)

func TestAuditChangesCoverWorkflowAndTags(t *testing.T) {
	for _, tc := range []struct{ kind, before, after, field, previous, next string }{
		{"plan_node", `{"status":"未开始","plannedEndDate":"2026-01-01"}`, `{"status":"进行中","plannedEndDate":"2026-02-01"}`, "状态", "未开始", "进行中"},
		{"plan_action", `{"result":"旧结果"}`, `{"result":"新结果"}`, "结果", "旧结果", "新结果"},
		{"workflow_followup", `{"actualDate":""}`, `{"actualDate":"2026-01-01"}`, "实际日期", "未填写", "2026-01-01"},
		{"project_plan", `{"months":3}`, `{"months":6}`, "跟进周期（月）", "3", "6"},
		{"tags", `[{"id":1,"name":"重点"}]`, `["示范"]`, "项目标签", "重点", "示范"},
		{"project", `{"tags":[]}`, `{"tags":[{"id":1,"name":"重点"}]}`, "标签", "未填写", "重点"},
	} {
		t.Run(tc.kind+tc.field, func(t *testing.T) {
			changes := auditChanges(tc.kind, json.RawMessage(tc.before), json.RawMessage(tc.after))
			for _, change := range changes {
				if change.Field == tc.field && change.Before == tc.previous && change.After == tc.next {
					return
				}
			}
			t.Fatalf("missing readable difference: %+v", changes)
		})
	}
}

func TestAuditFiltersAndPagination(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "筛选审计")
	createProjectForTest(t, s, token, "其他项目")
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, map[string]any{"projectName": "改名审计", "version": p.Version}), nil)
	for _, tc := range []struct {
		query string
		count int
	}{
		{"&objectType=project&action=update&operator=admin", 1},
		{"&objectType=issue", 0}, {"&operator=nobody", 0},
		{"&from=2099-01-01", 0}, {"&to=2000-01-01", 0}, {"&limit=1", 1},
	} {
		var logs []AuditEntry
		envelope(t, call(t, s, "GET", "/api/project/audits?projectId="+p.ID+tc.query, token, nil), &logs)
		if len(logs) != tc.count {
			t.Fatalf("%s: %+v", tc.query, logs)
		}
	}
	var page []AuditEntry
	envelope(t, call(t, s, "GET", "/api/project/audits?projectId="+p.ID+"&limit=1", token, nil), &page)
	var next []AuditEntry
	envelope(t, call(t, s, "GET", "/api/project/audits?projectId="+p.ID+"&beforeId="+fmt.Sprint(page[0].ID), token, nil), &next)
	if len(next) != 1 || next[0].ID >= page[0].ID {
		t.Fatal("invalid cursor page", next)
	}
	if w := call(t, s, "GET", "/api/project/audits?projectId="+p.ID+"&from=invalid", token, nil); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := call(t, s, "GET", "/api/project/audits?projectId="+p.ID, "", nil); w.Code != 401 {
		t.Fatal("unauthenticated audit access", w.Code)
	}
}

func TestWorkflowResetPreservesAuditHistory(t *testing.T) {
	s, token, p, _ := standardFixture(t)
	if err := insertImportAuditForTest(s, p); err != nil {
		t.Fatal(err)
	}
	if err := s.installWorkflowInitializationSchema(); err != nil {
		t.Fatal(err)
	}
	envelope(t, call(t, s, "POST", "/api/project/activity?projectId="+p.ID, token, map[string]any{
		"record": map[string]any{"recordedAt": "2026-01-01T00:00:00Z", "currentSituation": "初始化前的进展"},
	}), nil)
	var id int64
	if err := s.db.QueryRow("SELECT id FROM audit_logs WHERE project_id=? AND object_type='progress'", p.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	envelope(t, call(t, s, "POST", "/api/project/plan", token, workflowInitializationInput{ProjectID: p.ID, Stage: "application", Version: p.Version, ConfirmReset: true}), nil)
	var retained int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE id=?", id).Scan(&retained); err != nil || retained != 1 {
		t.Fatal("reset erased audit", err)
	}
}

func TestProjectIdentityAndImmutableAudit(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "改名前")
	if p.ID == "" {
		t.Fatal("system ID missing")
	}
	w := call(t, s, "PUT", "/api/project?projectId="+p.ID, token, map[string]any{"projectName": "改名后", "version": p.Version})
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var renamed Project
	envelope(t, w, &renamed)
	if renamed.ID != p.ID {
		t.Fatal("rename changed identity")
	}
	w = call(t, s, "GET", "/api/project?projectId="+url.QueryEscape(p.ID), token, nil)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var d ProjectDetail
	envelope(t, w, &d)
	if d.Project.ProjectName != "改名后" {
		t.Fatal(d.Project)
	}
	var name string
	if err := s.db.QueryRow("SELECT project_name FROM audit_logs WHERE project_id=? AND action='create' AND object_type='project'", p.ID).Scan(&name); err != nil || name != "改名前" {
		t.Fatal(name, err)
	}
	w = call(t, s, "GET", "/api/project/audits?projectId="+url.QueryEscape(p.ID), token, nil)
	var logs []AuditEntry
	envelope(t, w, &logs)
	if len(logs) != 2 || logs[0].Operator != "admin" || len(logs[0].Changes) == 0 {
		t.Fatal(logs)
	}
}
