package app

import (
	"fmt"
	"net/http"
	"testing"
)

func importedWorkflowFixture(t *testing.T) (*Server, string, Project) {
	t.Helper()
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := Project{ID: "p-import-test", ProjectName: "导入项目", ProjectStatus: "申报中"}
	envelope(t, call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": []ImportRow{{Sheet: "基本信息", Row: 2, Project: p, Fields: map[string]string{"projectName": p.ProjectName}}}}), nil)
	p, err := s.getProject(p.ProjectName)
	if err != nil {
		t.Fatal(err)
	}
	return s, token, p
}

func TestAdminReinitializesWorkflowAndRestoresDates(t *testing.T) {
	s, admin, p := importedWorkflowFixture(t)
	ordinary := loginToken(t, s, "tianyu", "tianyu")
	const endpoint = "/api/project/plan"
	var old ProjectPlan
	envelope(t, call(t, s, "POST", endpoint, admin, workflowInitializationInput{
		ProjectID: p.ID, Stage: "accepted", Result: "选错的验收节点", ActualDate: "2026-01-02", Version: p.Version, ConfirmReset: true,
	}), &old)
	readProject := func() Project {
		t.Helper()
		current, err := projectByID(s.db, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		return current
	}
	wrong := readProject()
	reset := workflowInitializationInput{ProjectID: p.ID, Stage: "application", Version: wrong.Version, Reinitialize: true, ConfirmReset: true}
	if w := call(t, s, "POST", endpoint, ordinary, reset); w.Code != http.StatusForbidden {
		t.Fatalf("ordinary user reset: %d %s", w.Code, w.Body.String())
	}
	if _, err := s.db.Exec(`CREATE TRIGGER reject_reset_reporting BEFORE INSERT ON plan_nodes WHEN NEW.standard_code='reporting' BEGIN SELECT RAISE(ABORT,'test failure'); END;`); err != nil {
		t.Fatal(err)
	}
	if w := call(t, s, "POST", endpoint, admin, reset); w.Code != http.StatusInternalServerError {
		t.Fatalf("expected reset failure: %d %s", w.Code, w.Body.String())
	}
	if current := readProject(); current.AcceptanceDate != "2026-01-02" || current.Version != wrong.Version || standardRead(t, s, admin, p.ID).ID != old.ID {
		t.Fatalf("failed reset changed the project: %+v", current)
	}
	if _, err := s.db.Exec("DROP TRIGGER reject_reset_reporting"); err != nil {
		t.Fatal(err)
	}
	var rebuilt ProjectPlan
	envelope(t, call(t, s, "POST", endpoint, admin, reset), &rebuilt)
	if rebuilt.ID == old.ID || rebuilt.InitializationRequired || len(rebuilt.Nodes) != len(applicationNodes) || rebuilt.Nodes[0].StandardCode != "reporting" {
		t.Fatalf("incorrect rebuilt workflow: %+v", rebuilt)
	}
	if current := readProject(); current.AcceptanceDate != "" || current.ProjectStatus != "申报中" {
		t.Fatalf("incorrect corrected project: %+v", current)
	}
	if w := call(t, s, "POST", endpoint, admin, reset); w.Code != http.StatusConflict {
		t.Fatalf("replayed reset: %d %s", w.Code, w.Body.String())
	}
}

func TestImportedWorkflowStartsFromConfirmedStage(t *testing.T) {
	for _, tc := range []struct {
		name                                                     string
		input                                                    workflowInitializationInput
		codes, status, projectStatus, completedCode, currentCode string
	}{
		{"accepted", workflowInitializationInput{Stage: "accepted"}, "acceptance,evaluation", "已验收，待评价", "已验收", "acceptance", "evaluation"},
		{"evaluated", workflowInitializationInput{Stage: "accepted", EvaluationCompleted: true}, "evaluation", "已完成", "已验收", "evaluation", ""},
		{"closed", workflowInitializationInput{Stage: "closed"}, "closing,acceptance", "已结题，待验收", "已结题", "closing", "acceptance"},
		{"success-execution", workflowInitializationInput{Stage: "application_success", ExecutionChoice: "需要执行"}, "application_result,confidentiality,establishment,midterm,closing,acceptance", "执行中", "执行中", "application_result", "confidentiality"},
		{"success-pending", workflowInitializationInput{Stage: "application_success", ExecutionChoice: "待确认"}, "application_result", "申报成功，待确认是否执行", "申报成功", "application_result", ""},
		{"success-no-execution", workflowInitializationInput{Stage: "application_success", ExecutionChoice: "无需执行"}, "application_result", "已完成", "已完成", "application_result", ""},
		{"confidentiality", workflowInitializationInput{Stage: "application_success", ExecutionChoice: "需要执行", LastCompletedCode: "confidentiality"}, "confidentiality,establishment,midterm,closing,acceptance", "执行中", "执行中", "confidentiality", "establishment"},
		{"established", workflowInitializationInput{Stage: "application_success", ExecutionChoice: "需要执行", LastCompletedCode: "establishment"}, "establishment,midterm,closing,acceptance", "执行中", "执行中", "establishment", "midterm"},
		{"midterm", workflowInitializationInput{Stage: "application_success", ExecutionChoice: "需要执行", LastCompletedCode: "midterm"}, "midterm,closing,acceptance", "执行中", "执行中", "midterm", "closing"},
		{"application", workflowInitializationInput{Stage: "application"}, "reporting,duplication_check,decision,submission,application_result", "申报中", "申报中", "", "reporting"},
		{"reported", workflowInitializationInput{Stage: "application", LastCompletedCode: "reporting"}, "reporting,duplication_check,decision,submission,application_result", "申报中", "申报中", "reporting", "duplication_check"},
		{"checked", workflowInitializationInput{Stage: "application", LastCompletedCode: "duplication_check"}, "duplication_check,decision,submission,application_result", "申报中", "申报中", "duplication_check", "decision"},
		{"decided", workflowInitializationInput{Stage: "application", LastCompletedCode: "decision"}, "decision,submission,application_result", "申报中", "申报中", "decision", "submission"},
		{"submitted", workflowInitializationInput{Stage: "application", LastCompletedCode: "submission"}, "submission,application_result", "申报中", "申报中", "submission", "application_result"},
		{"failed", workflowInitializationInput{Stage: "application", ApplicationFailed: true}, "application_result", "申报失败，已终止", "申报失败", "application_result", ""},
		{"terminated", workflowInitializationInput{Stage: "application_success", Terminated: true}, "termination", "已终止", "已终止", "termination", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, token, p := importedWorkflowFixture(t)
			before := standardRead(t, s, token, p.ID)
			var detail ProjectDetail
			envelope(t, call(t, s, "GET", "/api/project?projectId="+p.ID, token, nil), &detail)
			if !detail.WorkflowInitializationRequired || !before.InitializationRequired || before.ID != 0 || len(before.Nodes) != 0 {
				t.Fatalf("premature initialization: %+v", before)
			}
			in := tc.input
			in.ProjectID, in.Result, in.Version, in.ConfirmReset = p.ID, "用户确认历史结果", p.Version, true
			var plan ProjectPlan
			envelope(t, call(t, s, "POST", "/api/project/plan", token, in), &plan)
			codes, current := "", ""
			for i, n := range plan.Nodes {
				if i > 0 {
					codes += ","
				}
				codes += n.StandardCode
				if n.ActualEndDate != "" || n.ActualStartDate != "" {
					t.Fatal("unknown historical dates were fabricated")
				}
				if n.StandardCode == tc.completedCode {
					if n.Status != "已完成" || len(n.Actions) != 0 || n.CompletionResult != in.Result {
						t.Fatalf("historical milestone has incorrect result or fabricated plans: %+v", n)
					}
				} else if len(n.Actions) == 0 {
					t.Fatalf("remaining node has no standard plans: %+v", n)
				}
				if n.Status == "进行中" {
					if current != "" {
						t.Fatal("multiple current nodes")
					}
					current = n.StandardCode
				}
			}
			if codes != tc.codes || current != tc.currentCode || plan.Workflow.Status != tc.status || plan.InitializationRequired {
				t.Fatalf("wrong starting point: %+v", plan)
			}
			envelope(t, call(t, s, "GET", "/api/project?projectId="+p.ID, token, nil), &detail)
			if detail.Project.ProjectStatus != tc.projectStatus || detail.WorkflowInitializationRequired {
				t.Fatalf("wrong initialized detail: %+v", detail)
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
			if tc.name == "success-pending" {
				n := plan.Nodes[0]
				n.ExecutionChoice = "需要执行"
				plan = standardUpdate(t, s, token, n)
				if len(plan.Nodes) != 6 || plan.Nodes[1].Status != "进行中" {
					t.Fatal("later execution decision failed")
				}
				stored, err := projectByID(s.db, p.ID)
				if err != nil || stored.ProjectStatus != "执行中" {
					t.Fatal("execution decision did not synchronize project status", err)
				}
			}
		})
	}
}

func TestHistoricalInitializationRejectsInvalidProgress(t *testing.T) {
	for _, in := range []workflowInitializationInput{
		{Stage: "execution"}, {Stage: "acceptance"},
		{Stage: "application_success"},
		{Stage: "application_success", ExecutionChoice: "需要执行", LastCompletedCode: "closing"},
		{Stage: "application_success", ExecutionChoice: "待确认", LastCompletedCode: "midterm"},
		{Stage: "application_success", ExecutionChoice: "无需执行", LastCompletedCode: "establishment"},
		{Stage: "application", LastCompletedCode: "midterm"},
		{Stage: "application", EvaluationCompleted: true},
		{Stage: "closed", ApplicationFailed: true},
		{Stage: "closed", LastCompletedCode: "midterm"},
		{Stage: "application", ActualDate: "2025-01-01"},
		{Stage: "closed"},
	} {
		t.Run(fmt.Sprintf("%+v", in), func(t *testing.T) {
			s, token, p := importedWorkflowFixture(t)
			in.ProjectID, in.Version, in.ConfirmReset = p.ID, p.Version, true
			if w := call(t, s, "POST", "/api/project/plan", token, in); w.Code != 400 {
				t.Fatalf("invalid historical progress accepted: %d %s", w.Code, w.Body.String())
			}
			plan := standardRead(t, s, token, p.ID)
			if plan.ID != 0 || !plan.InitializationRequired {
				t.Fatal("rejected initialization changed project")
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
	if err := s.db.QueryRow("SELECT COUNT(*) FROM project_progress_records WHERE project_id=?", p.ID).Scan(&records); err != nil || records != 1 {
		t.Fatal("failed reset lost old records", err)
	}
	if restored := standardRead(t, s, token, p.ID); restored.ID != old.ID || len(restored.Nodes) != 5 || !restored.InitializationRequired {
		t.Fatal("failed reset changed workflow")
	}
	if _, err := s.db.Exec("DROP TRIGGER reject_historical_evaluation"); err != nil {
		t.Fatal(err)
	}
	var plan ProjectPlan
	envelope(t, call(t, s, "POST", "/api/project/plan", token, in), &plan)
	for _, table := range []string{"project_progress_records", "project_issues", "progress_links", "workflow_followups"} {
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

func TestHistoricalInitializationDatesSynchronizeWithoutCreatingPastWork(t *testing.T) {
	for _, tc := range []struct{ stage, choice, code string }{
		{"closed", "", "closing"},
		{"application_success", "需要执行", "establishment"},
		{"application", "", "submission"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			s, token, p := importedWorkflowFixture(t)
			in := workflowInitializationInput{ProjectID: p.ID, Stage: tc.stage, ExecutionChoice: tc.choice, ActualDate: "2025-01-01", Result: "已确认完成", Version: p.Version, ConfirmReset: true}
			if tc.stage != "closed" {
				in.LastCompletedCode = tc.code
			}
			var plan ProjectPlan
			envelope(t, call(t, s, "POST", "/api/project/plan", token, in), &plan)
			if plan.Nodes[0].ActualEndDate != in.ActualDate || plan.Nodes[1].ActualStartDate != in.ActualDate || len(plan.Nodes[0].Actions) != 0 {
				t.Fatal("historical date or remaining work is incorrect")
			}
			stored, err := projectByID(s.db, p.ID)
			if err != nil {
				t.Fatal(err)
			}
			date := stored.ActualEndDate
			if tc.code == "establishment" {
				date = stored.EstablishmentDate
				if plan.Workflow.FollowupStart != date {
					t.Fatal("confirmed establishment was not used as followup anchor")
				}
			}
			if tc.code == "submission" {
				date = stored.ApplicationDate
			}
			if date != in.ActualDate {
				t.Fatal("historical completion date was not synchronized")
			}
			for _, f := range plan.Workflow.Followups {
				if f.PlannedDate <= todayBusiness() {
					t.Fatal("historical followup tasks were invented")
				}
			}
		})
	}
}

func TestHistoricalClosingWithUnknownDateDoesNotGenerateFutureFollowups(t *testing.T) {
	s, token, p := importedWorkflowFixture(t)
	p.EstablishmentDate = "2025-01-01"
	p.PlannedEndDate = "2099-01-01"
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, p), &p)
	var plan ProjectPlan
	envelope(t, call(t, s, "POST", "/api/project/plan", token, workflowInitializationInput{ProjectID: p.ID, Stage: "closed", Result: "确认已结题，实际日期未知", Version: p.Version, ConfirmReset: true}), &plan)
	if len(plan.Nodes) != 2 || len(plan.Workflow.Followups) != 0 || plan.Nodes[0].ActualEndDate != "" {
		t.Fatal("completed closing generated execution work or fabricated a date")
	}
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 1, "start": "2025-01-01"}), &plan)
	if len(plan.Nodes) != 2 || len(plan.Workflow.Followups) != 0 {
		t.Fatal("changing followup settings generated work after historical closing")
	}
}
