package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func standardFixture(t *testing.T) (*Server, string, Project, ProjectPlan) {
	t.Helper()
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "标准流程项目"}), &p)
	return s, token, p, standardRead(t, s, token, p.ID)
}
func standardRead(t *testing.T, s *Server, token, id string) ProjectPlan {
	t.Helper()
	var p ProjectPlan
	envelope(t, call(t, s, "GET", "/api/project/plan?projectId="+id, token, nil), &p)
	return p
}
func standardUpdate(t *testing.T, s *Server, token string, n PlanNode) ProjectPlan {
	t.Helper()
	var p ProjectPlan
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", n.ID), token, n), &p)
	return p
}
func standardSkipPlans(t *testing.T, s *Server, token string, n PlanNode) {
	t.Helper()
	for _, a := range n.Actions {
		a.Status = "已跳过"
		a.Result = "本次不适用，保留依据"
		envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/actions/%d", a.ID), token, a), nil)
	}
}
func standardAtResult(t *testing.T, s *Server, token string, p Project, plan ProjectPlan) ProjectPlan {
	t.Helper()
	for i := 0; i < 4; i++ {
		n := plan.Nodes[i]
		n.Status = "已跳过"
		n.CancelledReason = "本次不涉及"
		plan = standardUpdate(t, s, token, n)
	}
	return standardRead(t, s, token, p.ID)
}
func standardResult(t *testing.T, s *Server, token string, plan ProjectPlan, result, choice string) ProjectPlan {
	t.Helper()
	n := plan.Nodes[4]
	if n.Status != "已完成" {
		standardSkipPlans(t, s, token, n)
	}
	n.Status = "已完成"
	n.ActualEndDate = time.Now().Format("2006-01-02")
	n.CompletionResult = "已核对正式通知"
	n.ApplicationResult = result
	n.ExecutionChoice = choice
	return standardUpdate(t, s, token, n)
}

func TestStandardWorkflowCreationAndBoundaries(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	if len(plan.Nodes) != 5 || plan.Workflow == nil || plan.Workflow.ExecutionChoice != "" || plan.Workflow.FollowupMonths != 3 {
		t.Fatalf("new plan: %+v", plan)
	}
	for i, n := range plan.Nodes {
		if n.Name != applicationNodes[i].name || len(n.Actions) == 0 || n.ActualEndDate != "" || n.ActualStartDate != "" {
			t.Fatalf("fabricated dates or missing standard structure: %+v", n)
		}
		for _, a := range n.Actions {
			if !a.Standard || a.PlannedEndDate != "" {
				t.Fatal("standard work should not fabricate dates")
			}
		}
	}
	if w := call(t, s, "POST", "/api/project/plan", token, map[string]any{"projectId": p.ID}); w.Code != 409 {
		t.Fatal("duplicate initialization allowed")
	}
	n := plan.Nodes[0]
	n.Name = "任意更名"
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", n.ID), token, n); w.Code != 400 {
		t.Fatal("standard name changed")
	}
	n = plan.Nodes[0]
	n.Status = "已完成"
	n.ActualEndDate = time.Now().Format("2006-01-02")
	n.CompletionResult = "已完成"
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", n.ID), token, n); w.Code != 400 {
		t.Fatal("unfinished work did not block node completion")
	}
	future := plan.Nodes[1]
	future.Status = "已跳过"
	future.CancelledReason = "不涉及"
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", future.ID), token, future); w.Code != 400 {
		t.Fatal("serial order bypassed")
	}
	a := plan.Nodes[0].Actions[0]
	a.Name = "篡改标准工作"
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/actions/%d", a.ID), token, a); w.Code != 400 {
		t.Fatal("standard work renamed")
	}
	n = plan.Nodes[0]
	n.Status = "已跳过"
	n.CancelledReason = "本次不涉及"
	plan = standardUpdate(t, s, token, n)
	if plan.Nodes[0].ActualEndDate != "" || plan.Nodes[0].Status != "已跳过" || plan.Nodes[1].Status != "进行中" {
		t.Fatal("skip fabricated completion or failed to advance")
	}
	for _, a := range plan.Nodes[0].Actions {
		if a.Status != "已跳过" || a.Result != "本次不涉及" {
			t.Fatal("node skip did not close plans with reason")
		}
	}
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", n.ID), token, n); w.Code != 409 {
		t.Fatal("stale node write accepted")
	}
	s.db.SetMaxOpenConns(1)
	assertPlanReadFinishes(t, s, token, "/api/project/plan?projectId="+p.ID)
}

func TestStandardWorkflowUserChoosesExecution(t *testing.T) {
	for _, branch := range []struct {
		result, choice, status, projectStatus string
		nodes                                 int
	}{{"失败", "", "申报失败，已终止", "申报失败", 5}, {"成功", "无需执行", "已完成", "已完成", 5}, {"成功", "待确认", "申报成功，待确认是否执行", "申报成功", 5}, {"成功", "需要执行", "执行中", "执行中", 10}} {
		t.Run(branch.result+branch.choice, func(t *testing.T) {
			s, token, p, plan := standardFixture(t)
			plan = standardAtResult(t, s, token, p, plan)
			plan = standardResult(t, s, token, plan, branch.result, branch.choice)
			if plan.Workflow.Status != branch.status || len(plan.Nodes) != branch.nodes {
				t.Fatalf("wrong branch: %+v", plan)
			}
			var detail ProjectDetail
			envelope(t, call(t, s, "GET", "/api/project?projectId="+p.ID, token, nil), &detail)
			if detail.Project.ProjectStatus != branch.projectStatus {
				t.Fatalf("incorrect project status after confirmed workflow result: %s", detail.Project.ProjectStatus)
			}
			ledger, err := projectAt(s.db, detail.Project, time.Now().Format("2006-01-02"))
			if err != nil || ledger.ProjectStatus != branch.projectStatus {
				t.Fatal("ledger and overview status disagree")
			}
			if branch.choice == "待确认" {
				plan = standardResult(t, s, token, plan, "成功", "需要执行")
				if len(plan.Nodes) != 10 || plan.Nodes[5].Status != "进行中" {
					t.Fatal("later manual execution choice not honored")
				}
				plan = standardResult(t, s, token, plan, "成功", "需要执行")
				if len(plan.Nodes) != 10 {
					t.Fatal("duplicate execution nodes")
				}
			}
			if branch.result == "成功" {
				stored, err := projectByID(s.db, p.ID)
				if err != nil || stored.SuccessDate != time.Now().Format("2006-01-02") {
					t.Fatal("success date not synchronized")
				}
			}
			for _, n := range plan.Nodes {
				if n.StandardCode == "evaluation" {
					t.Fatal("premature evaluation")
				}
			}
		})
	}
}

func TestCorrectCompletedWorkflowNodeDate(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	plan = standardAtResult(t, s, token, p, plan)
	plan = standardResult(t, s, token, plan, "成功", "需要执行")
	n := plan.Nodes[4]
	n.ActualEndDate = time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	corrected := standardUpdate(t, s, token, n)
	if corrected.Nodes[4].ActualEndDate != n.ActualEndDate || corrected.Nodes[4].Status != "已完成" ||
		len(corrected.Nodes) != len(plan.Nodes) || corrected.Workflow.Status != plan.Workflow.Status {
		t.Fatalf("date correction changed the workflow: %+v", corrected)
	}
	stored, err := projectByID(s.db, p.ID)
	if err != nil || stored.SuccessDate != n.ActualEndDate {
		t.Fatalf("corrected success date was not synchronized: %q, %v", stored.SuccessDate, err)
	}
	n = corrected.Nodes[4]
	n.ActualEndDate = ""
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", n.ID), token, n); w.Code != 400 {
		t.Fatalf("clearing a recorded completion date returned %d", w.Code)
	}
}

func TestStandardWorkflowEventInsertionAndAtomicBranches(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	input := appendPlanNodeInput{ProjectID: p.ID, Name: "申报方案调整", AfterNodeID: plan.Nodes[0].ID, BeforeNodeID: plan.Nodes[1].ID, EventReason: "主管部门要求变更", Version: plan.Workflow.Version}
	var inserted ProjectPlan
	envelope(t, call(t, s, "POST", "/api/project/plan/nodes", token, input), &inserted)
	if len(inserted.Nodes) != 6 || inserted.Nodes[1].Name != input.Name || inserted.Nodes[1].EventReason != input.EventReason || inserted.Nodes[2].StandardCode != "duplication_check" {
		t.Fatal("event interval incorrect")
	}
	if w := call(t, s, "POST", "/api/project/plan/nodes", token, input); w.Code != 409 {
		t.Fatal("stale insertion accepted")
	}
	if w := call(t, s, "POST", "/api/project/plan/nodes", token, map[string]any{"projectId": p.ID, "name": "随意追加"}); w.Code != 400 {
		t.Fatal("unpositioned append accepted")
	}
	// Finish the inserted flow by skipping applicable work, then force branch creation to fail.
	plan = inserted
	for i := 0; i < 5; i++ {
		n := plan.Nodes[i]
		n.Status = "已跳过"
		n.CancelledReason = "不适用"
		plan = standardUpdate(t, s, token, n)
	}
	n := plan.Nodes[5]
	standardSkipPlans(t, s, token, n)
	n.Status = "已完成"
	n.ActualEndDate = time.Now().Format("2006-01-02")
	n.CompletionResult = "成功"
	n.ApplicationResult = "成功"
	n.ExecutionChoice = "需要执行"
	if _, err := s.db.Exec(`CREATE TRIGGER fail_execution BEFORE INSERT ON plan_nodes WHEN NEW.standard_code='midterm' BEGIN SELECT RAISE(ABORT,'branch failure'); END`); err != nil {
		t.Fatal(err)
	}
	w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", n.ID), token, n)
	if w.Code != 500 {
		t.Fatalf("expected forced rollback: %d", w.Code)
	}
	plan = standardRead(t, s, token, p.ID)
	if len(plan.Nodes) != 6 || plan.Nodes[5].Status != "进行中" || plan.Workflow.ApplicationResult != "" {
		t.Fatal("failed branch partially persisted")
	}
	if _, err := s.db.Exec("DROP TRIGGER fail_execution"); err != nil {
		t.Fatal(err)
	}
	plan = standardUpdate(t, s, token, n)
	if len(plan.Nodes) != 11 {
		t.Fatal("retry did not build exactly one execution flow")
	}
	var audit int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE project_id=? AND object_type='plan_node'", p.ID).Scan(&audit); err != nil || audit < 5 {
		t.Fatal("missing node audit")
	}
}

func TestWorkflowFollowupMonthEndsAdjustmentAndAcceptance(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	plan = standardAtResult(t, s, token, p, plan)
	plan = standardResult(t, s, token, plan, "成功", "需要执行")
	// Explicitly skip the protocol; use a past month end as the actual establishment date.
	n := plan.Nodes[5]
	n.Status = "已跳过"
	n.CancelledReason = "无需保密协议"
	plan = standardUpdate(t, s, token, n)
	anchor := time.Date(time.Now().Year(), time.Now().Month()-7, 31, 0, 0, 0, 0, time.Local)
	anchor = time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, time.Local).AddDate(0, 1, -1)
	n = plan.Nodes[6]
	standardSkipPlans(t, s, token, n)
	n.Status = "已完成"
	n.ActualEndDate = time.Now().Format("2006-01-02")
	n.CompletionResult = "建项完成"
	plan = standardUpdate(t, s, token, n)
	if plan.Workflow.FollowupStart != n.ActualEndDate {
		t.Fatal("default followup start is not the actual establishment date")
	}
	settings := map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 1, "start": anchor.Format("2006-01-02")}
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	if len(plan.Workflow.Followups) < 5 || plan.Workflow.FollowupStart != anchor.Format("2006-01-02") {
		t.Fatal("custom followup anchor not honored")
	}
	for i, f := range plan.Workflow.Followups {
		if f.PlannedDate != workflowMonthDate(anchor, i+1).Format("2006-01-02") {
			t.Fatal("month-end schedule drift")
		}
	}
	completed := plan.Workflow.Followups[0]
	completed.Status = "已完成"
	completed.ActualDate = completed.PlannedDate
	completed.Result = "收集了本期进度"
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/followups/%d", completed.ID), token, completed), &plan)
	if plan.Nodes[7].Status != "进行中" {
		t.Fatal("followup changed current main node")
	}
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/followups/%d", completed.ID), token, completed); w.Code != 409 {
		t.Fatal("stale followup accepted")
	}
	old := plan.Workflow.Followups
	settings["version"] = plan.Workflow.Version
	settings["months"] = 2
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	for _, f := range old {
		if f.Status != "未完成" {
			found := false
			for _, v := range plan.Workflow.Followups {
				if v.ID == f.ID && v.Status == f.Status && v.Result == f.Result {
					found = true
				}
			}
			if !found {
				t.Fatal("adjustment overwrote existing history")
			}
		}
	}
	if w := call(t, s, "PUT", "/api/project/plan/followups", token, settings); w.Code != 409 {
		t.Fatal("stale cycle settings accepted")
	}
	for i := 7; i <= 9; i++ {
		n = plan.Nodes[i]
		standardSkipPlans(t, s, token, n)
		n.Status = "已完成"
		n.ActualEndDate = time.Now().Format("2006-01-02")
		n.CompletionResult = "已核对，通过"
		plan = standardUpdate(t, s, token, n)
		stored, err := projectByID(s.db, p.ID)
		want := "执行中"
		if n.StandardCode == "closing" {
			want = "已结题"
		}
		if n.StandardCode == "acceptance" {
			want = "已验收"
		}
		if err != nil || stored.ProjectStatus != want {
			t.Fatalf("%s: expected %s, got %s (%v)", n.StandardCode, want, stored.ProjectStatus, err)
		}
	}
	if len(plan.Nodes) != 11+len(plan.Workflow.Followups) || plan.Nodes[10].StandardCode != "evaluation" || plan.Nodes[10].Status != "进行中" || plan.Workflow.FollowupStop != time.Now().Format("2006-01-02") {
		t.Fatal("acceptance did not create evaluation or stop followups")
	}
	for _, f := range plan.Workflow.Followups {
		if f.PlannedDate > plan.Workflow.FollowupStop && f.Status == "未完成" {
			t.Fatal("future followup not stopped")
		}
		for _, node := range plan.Nodes {
			if node.FollowupID == f.ID && f.PlannedDate > plan.Workflow.FollowupStop && node.Status != "已取消" {
				t.Fatal("future followup node not cancelled after acceptance")
			}
		}
	}
	n = plan.Nodes[10]
	standardSkipPlans(t, s, token, n)
	n.Status = "已完成"
	n.ActualEndDate = time.Now().Format("2006-01-02")
	n.CompletionResult = "评价完成"
	plan = standardUpdate(t, s, token, n)
	if plan.Workflow.Status != "已完成" {
		t.Fatal("evaluation failed to complete workflow")
	}
	stored, err := projectByID(s.db, p.ID)
	if err != nil || stored.ProjectStatus != "已验收" {
		t.Fatal("evaluation changed accepted project status", stored.ProjectStatus, err)
	}
	// Editing old success details must not reset an already completed workflow to execution.
	n = plan.Nodes[4]
	n.CompletionEvidence = "补充编号"
	plan = standardUpdate(t, s, token, n)
	if plan.Workflow.Status != "已完成" {
		t.Fatal("old result edit reset workflow state")
	}
}

func TestStandardActionAuditFailureAndTemplateProtection(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	for _, route := range []string{"/api/project/plan/templates", "/api/project/plan/apply"} {
		if w := call(t, s, "POST", route, token, nil); w.Code != 404 {
			t.Fatal("retired template route exists")
		}
	}
	a := plan.Nodes[0].Actions[0]
	a.Status = "已跳过"
	a.Result = "本次不涉及"
	if _, err := s.db.Exec(`CREATE TRIGGER fail_action_audit BEFORE INSERT ON audit_logs WHEN NEW.object_type='plan_action' BEGIN SELECT RAISE(ABORT,'audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/actions/%d", a.ID), token, a); w.Code != 500 {
		t.Fatal("audit failure not surfaced")
	}
	plan = standardRead(t, s, token, p.ID)
	if plan.Nodes[0].Actions[0].Status != "未完成" {
		t.Fatal("action partially persisted without audit")
	}
	if _, err := s.db.Exec("DROP TRIGGER fail_action_audit"); err != nil {
		t.Fatal(err)
	}
	a.Standard = true
	a.PlannedEndDate = ""
	a.Status = "已完成"
	a.ActualEndDate = time.Now().Format("2006-01-02")
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/actions/%d", a.ID), token, a), nil)
	if w := call(t, s, "POST", fmt.Sprintf("/api/project/plan/nodes/%d/actions", plan.Nodes[0].ID), token, PlanAction{Name: "特殊工作", Standard: true}); w.Code != 400 {
		t.Fatal("client bypassed special plan date validation")
	}
	for _, route := range []string{"/api/project/plan/followups", "/api/project/plan/followups/1"} {
		if w := call(t, s, "PUT", route, "", nil); w.Code != 401 {
			t.Fatal("unauthenticated workflow write")
		}
	}
	if !strings.Contains(plan.TemplateName, "标准") {
		t.Fatal("standard plan not identifiable")
	}
}

func TestStandardWorkflowStopAndDeletionRetainAudit(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	if _, err := s.db.Exec("UPDATE standard_workflows SET execution_choice='需要执行',status='执行中',followup_months=1,followup_start='2026-01-31' WHERE plan_id=?", plan.ID); err != nil {
		t.Fatal(err)
	}
	// Materialize a plan using the public schedule endpoint, without changing any node.
	settings := map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 1, "start": "2026-01-31"}
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	storedBefore, _ := projectByID(s.db, p.ID)
	// Workflow cancellation is separate from the fixed project status dictionary.
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err = terminateStandardWorkflow(tx, storedBefore, "u-admin", nowPlan(), "测试停止流程"); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	plan = standardRead(t, s, token, p.ID)
	if plan.Workflow.Status != "已终止" || plan.Workflow.FollowupStop == "" {
		t.Fatal("stop did not terminate standard workflow")
	}
	for _, n := range plan.Nodes {
		if n.Status != "已取消" {
			t.Fatal("stop left an active main node")
		}
	}
	for _, f := range plan.Workflow.Followups {
		if f.PlannedDate > plan.Workflow.FollowupStop && f.Status != "已取消" {
			t.Fatal("stop left future followup")
		}
	}
	settings["version"] = plan.Workflow.Version
	if w := call(t, s, "PUT", "/api/project/plan/followups", token, settings); w.Code != 400 {
		t.Fatal("terminated project generated followups")
	}
	stored, err := projectByID(s.db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	envelope(t, call(t, s, "DELETE", "/api/project?projectId="+p.ID+"&version="+fmt.Sprint(stored.Version), token, nil), nil)
	var remaining, audits int
	if err = s.db.QueryRow("SELECT COUNT(*) FROM project_plans WHERE project_id=?", p.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("deleted project left orphaned plan")
	}
	if err = s.db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE project_id=?", p.ID).Scan(&audits); err != nil || audits == 0 {
		t.Fatal("deletion removed audit history")
	}
}

func TestStandardPlanDatesStaySynchronizedWithoutCompletingNodes(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	stored, err := projectByID(s.db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored.PlannedMidtermDate = time.Now().AddDate(0, 3, 0).Format("2006-01-02")
	stored.PlannedEndDate = time.Now().AddDate(0, 9, 0).Format("2006-01-02")
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, stored), nil)
	plan = standardAtResult(t, s, token, p, plan)
	plan = standardResult(t, s, token, plan, "成功", "需要执行")
	if plan.Nodes[7].PlannedEndDate != stored.PlannedMidtermDate || plan.Nodes[8].PlannedEndDate != stored.PlannedEndDate {
		t.Fatal("execution flow ignored known plan dates")
	}
	stored, err = projectByID(s.db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored.PlannedMidtermDate = time.Now().AddDate(0, 4, 0).Format("2006-01-02")
	stored.AcceptanceDate = time.Now().Format("2006-01-02")
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, stored), nil)
	plan = standardRead(t, s, token, p.ID)
	if plan.Nodes[7].PlannedEndDate != stored.PlannedMidtermDate || plan.Nodes[9].Status != "未开始" || len(plan.Nodes) != 10 || plan.Workflow.Status != "执行中" {
		t.Fatal("time maintenance either failed to sync plan or implicitly completed acceptance")
	}
}

func TestStandardWorkflowCreationFailureDoesNotLeavePartialProject(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	if _, err := s.db.Exec(`CREATE TRIGGER fail_initial_plan BEFORE INSERT ON plan_actions WHEN NEW.standard=1 BEGIN SELECT RAISE(ABORT,'plan failure'); END`); err != nil {
		t.Fatal(err)
	}
	if w := call(t, s, "POST", "/api/projects", token, Project{ProjectName: "事务建档"}); w.Code != 500 {
		t.Fatal("failed standard plan creation not surfaced")
	}
	for _, table := range []string{"projects", "project_plans", "plan_nodes", "plan_actions", "standard_workflows", "audit_logs"} {
		var count int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial creation left %s records: %d", table, count)
		}
	}
}
