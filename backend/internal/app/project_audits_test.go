package app

import (
	"net/url"
	"testing"
)

func TestProjectIdentityAndImmutableAudit(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "改名前")
	if p.ID == "" {
		t.Fatal("system ID missing")
	}
	w := call(t, s, "POST", "/api/project/rename", token, map[string]any{"projectName": p.ProjectName, "successDate": p.SuccessDate, "newProjectName": "改名后", "version": p.Version})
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
	if len(logs) != 5 || logs[0].Operator != "admin" || len(logs[0].Changes) == 0 {
		t.Fatal(logs)
	}
}
