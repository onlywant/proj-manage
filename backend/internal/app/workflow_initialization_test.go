package app

import (
	"fmt"
	"testing"
)

func importedWorkflowFixture(t *testing.T) (*Server, string, Project) {
	t.Helper()
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := Project{ProjectName: "历史导入项目"}
	envelope(t, call(t, s, "POST", "/api/projects/import", token, map[string]any{"projects": []Project{p}, "milestones": [][]Milestone{lifecycleMilestones(p)}}), nil)
	p, err := s.getProject(p.ProjectName)
	if err != nil {
		t.Fatal(err)
	}
	return s, token, p
}

func TestImportedWorkflowStartsFromConfirmedStage(t *testing.T) {
	for _, tc := range []struct{ stage, choice, codes, status string }{
		{"accepted", "", "acceptance,evaluation", "已验收，待评价"},
		{"acceptance", "", "acceptance", "执行中"},
		{"execution", "", "confidentiality,establishment,midterm,closing,acceptance", "执行中"},
		{"application_success", "需要执行", "confidentiality,establishment,midterm,closing,acceptance", "执行中"},
		{"application_success", "待确认", "application_result", "申报成功，待确认是否执行"},
		{"application_success", "无需执行", "application_result", "已完成"},
		{"application", "", "reporting,decision,submission,application_result", "申报中"},
	} {
		t.Run(tc.stage+tc.choice, func(t *testing.T) {
			s, token, p := importedWorkflowFixture(t)
			before := standardRead(t, s, token, p.ID)
			var detail ProjectDetail
			envelope(t, call(t, s, "GET", "/api/project?projectId="+p.ID, token, nil), &detail)
			if !detail.WorkflowInitializationRequired {
				t.Fatal("detail did not request first-entry initialization")
			}
			if !before.InitializationRequired || before.ID != 0 || len(before.Nodes) != 0 {
				t.Fatalf("premature initialization: %+v", before)
			}
			in := workflowInitializationInput{ProjectID: p.ID, Stage: tc.stage, ExecutionChoice: tc.choice, Result: "用户确认历史结果", Version: p.Version, ConfirmReset: true}
			var plan ProjectPlan
			envelope(t, call(t, s, "POST", "/api/project/plan", token, in), &plan)
			codes := ""
			for i, n := range plan.Nodes {
				if i > 0 {
					codes += ","
				}
				codes += n.StandardCode
				if n.ActualEndDate != "" || n.ActualStartDate != "" {
					t.Fatal("unknown historical dates were fabricated")
				}
			}
			if codes != tc.codes || plan.Workflow.Status != tc.status || plan.InitializationRequired {
				t.Fatalf("wrong starting point: %+v", plan)
			}
			envelope(t, call(t, s, "GET", "/api/project?projectId="+p.ID, token, nil), &detail)
			if detail.WorkflowInitializationRequired {
				t.Fatal("detail requested initialization again after confirmation")
			}
			if tc.stage == "accepted" && (plan.Nodes[0].Status != "已完成" || len(plan.Nodes[0].Actions) != 0 || plan.Nodes[1].Status != "进行中") {
				t.Fatal("acceptance must be confirmed and evaluation must be current")
			}
			if tc.stage == "execution" && plan.Nodes[0].Status != "进行中" {
				t.Fatal("execution did not start")
			}
			if w := call(t, s, "POST", "/api/project/plan", token, in); w.Code != 409 {
				t.Fatalf("repeated initialization accepted: %d %s", w.Code, w.Body.String())
			}
			if err := s.installWorkflowInitializationSchema(); err != nil {
				t.Fatal(err)
			}
			if standardRead(t, s, token, p.ID).InitializationRequired {
				t.Fatal("restart reset initialization marker")
			}
			// A historical success with unknown date can still choose execution later.
			if tc.stage == "application_success" && tc.choice == "待确认" {
				n := plan.Nodes[0]
				n.ExecutionChoice = "需要执行"
				plan = standardUpdate(t, s, token, n)
				if len(plan.Nodes) != 6 || plan.Nodes[1].Status != "进行中" {
					t.Fatal("later execution decision failed")
				}
			}
		})
	}
}

func TestHistoricalWorkflowResetRemovesOldDataAtomically(t *testing.T) {
	s, token, p, old := standardFixture(t)
	// Simulate a previously imported project with maintained workflow data.
	if err := insertImportAuditForTest(s, p); err != nil {
		t.Fatal(err)
	}
	if err := s.installWorkflowInitializationSchema(); err != nil {
		t.Fatal(err)
	}
	if !standardRead(t, s, token, p.ID).InitializationRequired {
		t.Fatal("previous imports were not detected")
	}
	envelope(t, call(t, s, "POST", "/api/project/activity?projectId="+p.ID, token, map[string]any{
		"record":   map[string]any{"recordedAt": "2026-01-01T00:00:00Z", "currentSituation": "旧进展", "nodeId": old.Nodes[0].ID},
		"newIssue": map[string]any{"description": "旧问题", "raisedDate": "2026-01-01"},
	}), nil)
	if _, err := s.db.Exec(`INSERT INTO workflow_followups(plan_id,planned_date,created_by,created_at,updated_by,updated_at) VALUES(?,'2026-01-01','admin','x','admin','x')`, old.ID); err != nil {
		t.Fatal(err)
	}
	in := workflowInitializationInput{ProjectID: p.ID, Stage: "accepted", Result: "历史验收通过", ActualDate: "2026-01-02", Version: p.Version, ConfirmReset: true}
	bad := in
	bad.ConfirmReset = false
	if w := call(t, s, "POST", "/api/project/plan", token, bad); w.Code != 400 {
		t.Fatal("reset without confirmation accepted")
	}
	bad = in
	bad.Version++
	if w := call(t, s, "POST", "/api/project/plan", token, bad); w.Code != 409 {
		t.Fatal("stale project accepted")
	}
	// Failure after deletion must restore the entire old workflow and records.
	if _, err := s.db.Exec(`CREATE TRIGGER reject_historical_evaluation BEFORE INSERT ON plan_nodes WHEN NEW.standard_code='evaluation' BEGIN SELECT RAISE(ABORT,'test failure'); END;`); err != nil {
		t.Fatal(err)
	}
	if w := call(t, s, "POST", "/api/project/plan", token, in); w.Code != 500 {
		t.Fatalf("expected rollback: %d %s", w.Code, w.Body.String())
	}
	var records int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM project_status_records WHERE project_name=?", p.ProjectName).Scan(&records); err != nil || records != 1 {
		t.Fatal("failed reset lost old records", err)
	}
	if restored := standardRead(t, s, token, p.ID); restored.ID != old.ID || len(restored.Nodes) != 4 || !restored.InitializationRequired {
		t.Fatal("failed reset changed workflow")
	}
	if _, err := s.db.Exec("DROP TRIGGER reject_historical_evaluation"); err != nil {
		t.Fatal(err)
	}
	var plan ProjectPlan
	envelope(t, call(t, s, "POST", "/api/project/plan", token, in), &plan)
	for _, table := range []string{"project_status_records", "project_issues", "progress_links", "workflow_followups"} {
		if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&records); err != nil || records != 0 {
			t.Fatalf("old %s retained: %d %v", table, records, err)
		}
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM plan_nodes WHERE plan_id=?", old.ID).Scan(&records); err != nil || records != 0 {
		t.Fatal("old nodes retained", err)
	}
	if plan.Nodes[0].ActualEndDate != in.ActualDate || plan.Nodes[1].ActualStartDate != in.ActualDate {
		t.Fatal("confirmed acceptance date was not carried forward")
	}
	stored, err := projectByID(s.db, p.ID)
	if err != nil || stored.AcceptanceDate != in.ActualDate {
		t.Fatal("acceptance date not synchronized", err)
	}
	// Evaluation still follows the normal completion rules.
	standardSkipPlans(t, s, token, plan.Nodes[1])
	n := standardRead(t, s, token, p.ID).Nodes[1]
	n.Status, n.ActualEndDate, n.CompletionResult = "已完成", "2026-01-03", "评价完成"
	if final := standardUpdate(t, s, token, n); final.Workflow.Status != "已完成" {
		t.Fatal("evaluation did not end workflow")
	}
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", old.Nodes[0].ID), token, old.Nodes[0]); w.Code != 404 {
		t.Fatal("old node remains writable")
	}
}

func insertImportAuditForTest(s *Server, p Project) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = insertAudit(tx, p.ProjectName, "project", p.ID, "import", p.CreatedBy, nil, p); err != nil {
		return err
	}
	return tx.Commit()
}
