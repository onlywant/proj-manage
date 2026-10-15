package app

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestClearProjectsRequiresAdminAndExplicitConfirmation(t *testing.T) {
	s := newTestServer(t)
	admin := loginToken(t, s, "admin", "admin123")
	ordinary := loginToken(t, s, "tianyu", "tianyu")
	p := createProjectForTest(t, s, admin, "不能误删")
	valid := map[string]any{"confirmation": clearProjectsConfirmation, "projectCount": 1}
	for _, tc := range []struct {
		name, token string
		body        any
		status      int
	}{
		{"anonymous", "", valid, http.StatusUnauthorized},
		{"expired", "expired-token", valid, http.StatusUnauthorized},
		{"ordinary", ordinary, valid, http.StatusForbidden},
		{"no body", admin, nil, http.StatusBadRequest},
		{"wrong confirmation", admin, map[string]any{"confirmation": "清空", "projectCount": 1}, http.StatusBadRequest},
		{"missing count", admin, map[string]any{"confirmation": clearProjectsConfirmation}, http.StatusBadRequest},
		{"negative count", admin, map[string]any{"confirmation": clearProjectsConfirmation, "projectCount": -1}, http.StatusBadRequest},
		{"stale count", admin, map[string]any{"confirmation": clearProjectsConfirmation, "projectCount": 0}, http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := call(t, s, "DELETE", "/api/projects", tc.token, tc.body)
			if w.Code != tc.status {
				t.Fatalf("status=%d: %s", w.Code, w.Body.String())
			}
			if _, err := projectByID(s.db, p.ID); err != nil {
				t.Fatal("rejected request deleted project", err)
			}
		})
	}
	if _, err := s.db.Exec("UPDATE users SET status='停用' WHERE id='u-admin'"); err != nil {
		t.Fatal(err)
	}
	if w := call(t, s, "DELETE", "/api/projects", admin, valid); w.Code != http.StatusUnauthorized {
		t.Fatalf("disabled admin=%d: %s", w.Code, w.Body.String())
	}
}

func TestClearProjectsCascadesAllDataAndPreservesSystemData(t *testing.T) {
	s, admin, p, plan := standardFixture(t)
	createProjectForTest(t, s, admin, "第二个项目")
	topic := moduleSave(t, s, admin, p, ModuleRecord{Kind: "topic", Name: "课题"})
	moduleSave(t, s, admin, p, ModuleRecord{Kind: "funding", TopicID: topic.ID, Date: "2026-01-01", NationalBudget: "10", NationalActual: "1"})
	moduleSave(t, s, admin, p, ModuleRecord{Kind: "outcome", TopicID: topic.ID, Date: "2026-02-01", Category: "专利", Requirement: "形成2项专利", Progress: "已提交1项"})
	activitySave(t, s, admin, p, ProgressRecord{NodeID: &plan.Nodes[0].ID, RecordedAt: "2026-01-01T09:00:00+08:00", CurrentSituation: "检查"}, map[string]any{"newIssue": ProjectIssue{Description: "待核对"}})
	for _, query := range []string{
		`INSERT INTO workflow_followups(plan_id,planned_date,created_by,created_at,updated_by,updated_at) VALUES(?,'2026-01-01','u-admin','x','u-admin','x')`,
		`INSERT INTO project_workflow_initializations(project_id,initialized) VALUES(?,1)`,
	} {
		var id any = plan.ID
		if query == `INSERT INTO project_workflow_initializations(project_id,initialized) VALUES(?,1)` {
			id = p.ID
		}
		if _, err := s.db.Exec(query, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec("INSERT INTO tags(name) VALUES('保留标签'); INSERT INTO project_tags(project_id,tag_id) VALUES(?,(SELECT id FROM tags WHERE name='保留标签'))", p.ID); err != nil {
		t.Fatal(err)
	}
	var usersBefore, auditsBefore int
	var configBefore string
	if err := s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&usersBefore); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&auditsBefore); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("SELECT payload FROM config WHERE id=1").Scan(&configBefore); err != nil {
		t.Fatal(err)
	}
	w := call(t, s, "DELETE", "/api/projects", admin, map[string]any{"confirmation": clearProjectsConfirmation, "projectCount": 2})
	var result struct{ Deleted int }
	envelope(t, w, &result)
	if w.Code != http.StatusOK || result.Deleted != 2 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, table := range []string{"projects", "project_topics", "funding_requirements", "funding_usage_snapshots", "outcome_requirements", "outcome_progress_records", "project_issues", "project_progress_records", "progress_links", "project_plans", "plan_nodes", "plan_actions", "standard_workflows", "workflow_followups", "project_status_history", "project_tags", "project_workflow_initializations"} {
		var count int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Fatal(table, count, err)
		}
	}
	for table, want := range map[string]int{"users": usersBefore, "tags": 1, "audit_logs": auditsBefore + 3} {
		var count int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil || count != want {
			t.Fatal(table, count, err)
		}
	}
	var configAfter, operator, operatedAt, before string
	if err := s.db.QueryRow("SELECT payload FROM config WHERE id=1").Scan(&configAfter); err != nil || configAfter != configBefore {
		t.Fatal("config changed", err)
	}
	if err := s.db.QueryRow("SELECT operator,operated_at,before_json FROM audit_logs WHERE action='clear'").Scan(&operator, &operatedAt, &before); err != nil || operator != "u-admin" || operatedAt == "" {
		t.Fatal("clear audit missing", operator, operatedAt, err)
	}
	var auditResult map[string]int
	if err := json.Unmarshal([]byte(before), &auditResult); err != nil || auditResult["deleted"] != 2 {
		t.Fatal("wrong audit count", auditResult, err)
	}
	// Existing accounts can continue working, including starting a new ledger.
	createProjectForTest(t, s, admin, p.ProjectName)
}

func TestClearProjectsRollsBackDeletionAndAuditOnFailure(t *testing.T) {
	s := newTestServer(t)
	admin := loginToken(t, s, "admin", "admin123")
	createProjectForTest(t, s, admin, "第一个项目")
	createProjectForTest(t, s, admin, "第二个项目")
	var auditsBefore int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&auditsBefore); err != nil {
		t.Fatal(err)
	}
	// Fail the final audit after DELETE has run to verify transaction rollback.
	if _, err := s.db.Exec(`CREATE TRIGGER fail_clear_audit BEFORE INSERT ON audit_logs WHEN NEW.action='clear' BEGIN SELECT RAISE(ABORT,'test failure'); END;`); err != nil {
		t.Fatal(err)
	}
	w := call(t, s, "DELETE", "/api/projects", admin, map[string]any{"confirmation": clearProjectsConfirmation, "projectCount": 2})
	if w.Code != http.StatusInternalServerError {
		t.Fatal(w.Code, w.Body.String())
	}
	for table, want := range map[string]int{"projects": 2, "audit_logs": auditsBefore} {
		var count int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil || count != want {
			t.Fatal("partial clear", table, count, err)
		}
	}
}

func TestClearProjectsEmptyLedger(t *testing.T) {
	s := newTestServer(t)
	admin := loginToken(t, s, "admin", "admin123")
	w := call(t, s, "DELETE", "/api/projects", admin, map[string]any{"confirmation": clearProjectsConfirmation, "projectCount": 0})
	var result struct{ Deleted int }
	envelope(t, w, &result)
	if w.Code != http.StatusOK || result.Deleted != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
}
