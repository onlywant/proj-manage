package app

import (
	"fmt"
	"testing"
	"time"
)

func TestFollowupNodesLinkRecordsAndDoNotBlockMainFlow(t *testing.T) {
	s, token, p := importedWorkflowFixture(t)
	var plan ProjectPlan
	envelope(t, call(t, s, "POST", "/api/project/plan", token, workflowInitializationInput{ProjectID: p.ID, Stage: "application_success", ExecutionChoice: "需要执行", Result: "历史申报成功", Version: p.Version, ConfirmReset: true}), &plan)
	settings := map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 1, "start": ""}
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	if len(plan.Workflow.Followups) != 0 {
		t.Fatal("unknown anchor generated dated followups")
	}
	settings["version"], settings["start"] = plan.Workflow.Version, time.Now().Format("2006-01-02")
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	if len(plan.Workflow.Followups) != 1 {
		t.Fatal("schedule not generated without main dates")
	}
	f := plan.Workflow.Followups[0]
	var node PlanNode
	for _, n := range plan.Nodes {
		if n.FollowupID == f.ID {
			node = n
		}
	}
	if node.ID == 0 || node.PlannedEndDate != f.PlannedDate || node.Status != "未开始" {
		t.Fatal("followup is not an actual linked node")
	}
	// Idempotent refresh preserves the node ID, version and links.
	settings["version"] = plan.Workflow.Version
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	if len(plan.Nodes) != 7 {
		t.Fatal("refresh duplicated followup nodes")
	}
	for _, n := range plan.Nodes {
		if n.FollowupID == f.ID && (n.ID != node.ID || n.Version != node.Version) {
			t.Fatal("refresh replaced or changed unchanged node")
		}
	}
	envelope(t, call(t, s, "POST", "/api/project/activity?projectId="+p.ID, token, map[string]any{
		"record":   map[string]any{"recordedAt": time.Now().Format(time.RFC3339), "currentSituation": "本期进度", "nodeId": node.ID},
		"newIssue": map[string]any{"description": "本期问题", "raisedDate": time.Now().Format("2006-01-02")},
	}), nil)
	var activity struct {
		Records []ProgressRecord `json:"records"`
		Issues  []ProjectIssue   `json:"issues"`
	}
	envelope(t, call(t, s, "GET", "/api/project/activity?projectId="+p.ID, token, nil), &activity)
	if len(activity.Records) != 1 || len(activity.Issues) != 1 || activity.Records[0].NodeID == nil || *activity.Records[0].NodeID != node.ID || activity.Issues[0].NodeID == nil || *activity.Issues[0].NodeID != node.ID {
		t.Fatal("progress and issue could not link to followup node")
	}
	f.Status = "进行中"
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/followups/%d", f.ID), token, f), &plan)
	// An active followup must not stop automatic main-node advancement.
	n := plan.Nodes[1]
	n.Status = "已跳过"
	n.CancelledReason = "无需保密协议"
	plan = standardUpdate(t, s, token, n)
	if plan.Nodes[2].StandardCode != "establishment" || plan.Nodes[2].Status != "进行中" {
		t.Fatal("active followup blocked main advancement")
	}
	var action PlanAction
	envelope(t, call(t, s, "POST", fmt.Sprintf("/api/project/plan/nodes/%d/actions", node.ID), token, PlanAction{Name: "收集补充资料", PlannedEndDate: f.PlannedDate, Status: "未完成"}), &action)
	f = plan.Workflow.Followups[0]
	f.Status = "已完成"
	f.ActualDate = time.Now().Format("2006-01-02")
	f.Result = "本期完成"
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/followups/%d", f.ID), token, f); w.Code != 400 {
		t.Fatal("unfinished followup action ignored")
	}
	action.Status = "已跳过"
	action.Result = "不再需要"
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/actions/%d", action.ID), token, action), nil)
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/followups/%d", f.ID), token, f), &plan)
	for _, n := range plan.Nodes {
		if n.FollowupID == f.ID && (n.Status != "已完成" || n.ActualEndDate != f.ActualDate || n.CompletionResult != f.Result) {
			t.Fatal("followup completion not reflected in node")
		}
	}
	if err := s.installFollowupNodes(); err != nil {
		t.Fatal(err)
	}
	if len(standardRead(t, s, token, p.ID).Nodes) != 7 {
		t.Fatal("migration duplicated nodes")
	}
	// Completing acceptance still advances to evaluation while a followup exists.
	for _, code := range []string{"establishment", "midterm", "closing", "acceptance"} {
		for _, v := range plan.Nodes {
			if v.StandardCode == code {
				n = v
				break
			}
		}
		standardSkipPlans(t, s, token, n)
		n.Status = "已完成"
		n.ActualEndDate = time.Now().Format("2006-01-02")
		n.CompletionResult = "通过"
		plan = standardUpdate(t, s, token, n)
	}
	var evaluation PlanNode
	for _, n := range plan.Nodes {
		if n.StandardCode == "evaluation" {
			evaluation = n
		}
	}
	if evaluation.ID == 0 || evaluation.Status != "进行中" {
		t.Fatal("followup displaced evaluation")
	}
}

func TestFollowupNodesRollbackAndMigration(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	plan = standardAtResult(t, s, token, p, plan)
	plan = standardResult(t, s, token, plan, "成功", "需要执行")
	if _, err := s.db.Exec(`CREATE TRIGGER fail_followup_node BEFORE INSERT ON plan_nodes WHEN NEW.standard_code LIKE 'followup_%' BEGIN SELECT RAISE(ABORT,'followup node failure'); END;`); err != nil {
		t.Fatal(err)
	}
	settings := map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 1, "start": time.Now().Format("2006-01-02")}
	if w := call(t, s, "PUT", "/api/project/plan/followups", token, settings); w.Code != 500 {
		t.Fatal("node generation failure not reported")
	}
	plan = standardRead(t, s, token, p.ID)
	if len(plan.Workflow.Followups) != 0 || plan.Workflow.FollowupMonths != 3 || len(plan.Nodes) != 10 {
		t.Fatal("failed schedule left partial nodes or settings")
	}
	if _, err := s.db.Exec("DROP TRIGGER fail_followup_node"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO workflow_followups(plan_id,planned_date,actual_date,status,result,created_by,created_at,updated_by,updated_at) VALUES(?,'2026-01-01','2026-01-02','已完成','旧跟进','admin','x','admin','x')`, plan.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.installFollowupNodes(); err != nil {
		t.Fatal(err)
	}
	plan = standardRead(t, s, token, p.ID)
	if len(plan.Nodes) != 11 || plan.Nodes[10].Status != "已完成" || plan.Nodes[10].CompletionResult != "旧跟进" {
		t.Fatal("existing followup not migrated to node")
	}
}

func TestDefaultFollowupsDoNotPrependExecutionToAcceptanceHistory(t *testing.T) {
	s, token, p := importedWorkflowFixture(t)
	anchor := time.Now().AddDate(0, -12, 0)
	p.EstablishmentDate = anchor.Format("2006-01-02")
	p.PlannedEndDate = time.Now().AddDate(0, 6, 0).Format("2006-01-02")
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, p), nil)
	p, err := projectByID(s.db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	var plan ProjectPlan
	envelope(t, call(t, s, "POST", "/api/project/plan", token, workflowInitializationInput{ProjectID: p.ID, Stage: "closed", Result: "历史结题完成", Version: p.Version, ConfirmReset: true}), &plan)
	if plan.Workflow.FollowupMonths != 3 || len(plan.Workflow.Followups) != 0 || len(plan.Nodes) != 2 || plan.Nodes[0].StandardCode != "closing" || plan.Nodes[1].StandardCode != "acceptance" {
		t.Fatal("default followups added execution nodes before a historical acceptance starting point")
	}
}

func TestFollowupSchedulesExpandThroughClosing(t *testing.T) {
	s, token, p := importedWorkflowFixture(t)
	var plan ProjectPlan
	envelope(t, call(t, s, "POST", "/api/project/plan", token, workflowInitializationInput{ProjectID: p.ID, Stage: "application_success", ExecutionChoice: "需要执行", Result: "历史申报成功", Version: p.Version, ConfirmReset: true}), &plan)
	anchor, _ := time.Parse("2006-01-02", time.Now().Format("2006-01-02"))
	settings := map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 1, "start": anchor.Format("2006-01-02")}
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	if len(plan.Workflow.Followups) != 1 {
		t.Fatal("unknown closing date should schedule the next period")
	}
	first := plan.Nodes[len(plan.Nodes)-1]
	stored, err := projectByID(s.db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored.PlannedEndDate = workflowMonthDate(anchor, 6).Format("2006-01-02")
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, stored), nil)
	plan = standardRead(t, s, token, p.ID)
	if len(plan.Workflow.Followups) != 5 || len(plan.Nodes) != 11 {
		t.Fatalf("closing date did not expand all periods: %+v", plan.Workflow.Followups)
	}
	for i, f := range plan.Workflow.Followups {
		if f.PlannedDate != workflowMonthDate(anchor, i+1).Format("2006-01-02") || f.PlannedDate >= stored.PlannedEndDate {
			t.Fatal("period missing or scheduled on/after closing")
		}
	}
	settings["version"] = plan.Workflow.Version
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	if len(plan.Workflow.Followups) != 5 || plan.Nodes[6].ID != first.ID || plan.Nodes[6].Version != first.Version {
		t.Fatal("refresh changed existing nodes or duplicated periods")
	}
	// Extending closing through the node editor immediately creates further periods.
	for _, n := range plan.Nodes {
		if n.StandardCode == "closing" {
			n.PlannedEndDate = workflowMonthDate(anchor, 8).Format("2006-01-02")
			plan = standardUpdate(t, s, token, n)
			break
		}
	}
	if len(plan.Workflow.Followups) != 7 {
		t.Fatal("node date edit did not extend the full schedule")
	}
}

func TestFollowupScheduleChangesReconcileEveryFuturePeriod(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	plan = standardAtResult(t, s, token, p, plan)
	plan = standardResult(t, s, token, plan, "成功", "需要执行")
	anchor, _ := time.Parse("2006-01-02", time.Now().Format("2006-01-02"))
	n := plan.Nodes[8]
	n.PlannedEndDate = workflowMonthDate(anchor, 7).Format("2006-01-02")
	plan = standardUpdate(t, s, token, n)
	settings := map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 1, "start": anchor.Format("2006-01-02")}
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	original := append([]WorkflowFollowup(nil), plan.Workflow.Followups...)
	if len(original) != 6 {
		t.Fatal("full monthly schedule missing")
	}
	for _, months := range []int{2, 1} {
		before := append([]WorkflowFollowup(nil), plan.Workflow.Followups...)
		settings["months"], settings["version"] = months, plan.Workflow.Version
		envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
		if len(plan.Workflow.Followups) != 6/months || len(plan.Nodes) != 10+6/months {
			t.Fatal("cycle adjustment left obsolete periods or nodes")
		}
		for i, f := range plan.Workflow.Followups {
			if f.Status != "未完成" || f.PlannedDate != workflowMonthDate(anchor, (i+1)*months).Format("2006-01-02") {
				t.Fatalf("cycle %d did not reschedule period %d: %+v", months, i+1, f)
			}
		}
		for _, f := range before {
			var count int
			if err := s.db.QueryRow("SELECT COUNT(*) FROM workflow_followups WHERE id=?", f.ID).Scan(&count); err != nil || count != 0 {
				t.Fatal("obsolete followup was retained instead of deleted")
			}
			if err := s.db.QueryRow("SELECT COUNT(*) FROM plan_nodes WHERE plan_id=? AND standard_code=?", plan.ID, fmt.Sprintf("followup_%d", f.ID)).Scan(&count); err != nil || count != 0 {
				t.Fatal("obsolete timeline node was retained instead of deleted")
			}
		}
	}
	original = append([]WorkflowFollowup(nil), plan.Workflow.Followups...)
	// Explicit skips and started periods must survive horizon changes.
	f := plan.Workflow.Followups[1]
	f.Status, f.Result = "已跳过", "本期无需跟进"
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/followups/%d", f.ID), token, f), &plan)
	f = plan.Workflow.Followups[5]
	f.Status = "进行中"
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/project/plan/followups/%d", f.ID), token, f), &plan)
	n = plan.Nodes[8]
	n.PlannedEndDate = workflowMonthDate(anchor, 3).Format("2006-01-02")
	plan = standardUpdate(t, s, token, n)
	if len(plan.Workflow.Followups) != 3 || len(plan.Nodes) != 13 {
		t.Fatal("shortened closing retained superseded periods")
	}
	for i, f := range plan.Workflow.Followups {
		expected := []string{"未完成", "已跳过", "进行中"}[i]
		if f.Status != expected {
			t.Fatalf("shortened closing changed period %d incorrectly: %+v", i+1, f)
		}
	}
	n = plan.Nodes[8]
	n.PlannedEndDate = workflowMonthDate(anchor, 7).Format("2006-01-02")
	plan = standardUpdate(t, s, token, n)
	if len(plan.Workflow.Followups) != 6 {
		t.Fatal("restored closing did not regenerate every period")
	}
	for i, f := range plan.Workflow.Followups {
		expected := []string{"未完成", "已跳过", "未完成", "未完成", "未完成", "进行中"}[i]
		if f.Status != expected || ((i == 1 || i == 5) && f.ID != original[i].ID) {
			t.Fatalf("restored closing did not reconcile period %d: %+v", i+1, f)
		}
	}
}

func TestFollowupMigrationExpandsExistingSinglePeriodSchedule(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	plan = standardAtResult(t, s, token, p, plan)
	plan = standardResult(t, s, token, plan, "成功", "需要执行")
	anchor := time.Now()
	settings := map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 2, "start": anchor.Format("2006-01-02")}
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	if len(plan.Workflow.Followups) != 1 {
		t.Fatal("fixture should simulate the old single-period schedule")
	}
	if _, err := s.db.Exec("UPDATE plan_nodes SET planned_end_date=? WHERE plan_id=? AND standard_code='closing'", workflowMonthDate(anchor, 8).Format("2006-01-02"), plan.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.installFollowupNodes(); err != nil {
			t.Fatal(err)
		}
		plan = standardRead(t, s, token, p.ID)
		if len(plan.Workflow.Followups) != 3 || len(plan.Nodes) != 13 {
			t.Fatal("migration failed to fill every interval before closing idempotently")
		}
	}
}

func TestDefaultFollowupCycleAndCorrectionRollback(t *testing.T) {
	s, token, p := importedWorkflowFixture(t)
	var plan ProjectPlan
	envelope(t, call(t, s, "POST", "/api/project/plan", token, workflowInitializationInput{ProjectID: p.ID, Stage: "application_success", ExecutionChoice: "需要执行", Result: "历史申报成功", Version: p.Version, ConfirmReset: true}), &plan)
	if plan.Workflow.FollowupMonths != 3 || len(plan.Workflow.Followups) != 0 {
		t.Fatal("three-month default should wait for a real start date")
	}
	anchor := time.Now()
	stored, err := projectByID(s.db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored.EstablishmentDate = anchor.Format("2006-01-02")
	stored.PlannedEndDate = workflowMonthDate(anchor, 9).Format("2006-01-02")
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, stored), nil)
	plan = standardRead(t, s, token, p.ID)
	if plan.Workflow.FollowupMonths != 3 || len(plan.Workflow.Followups) != 2 || plan.Nodes[1].Status != "进行中" {
		t.Fatal("date maintenance did not generate the default cycle independently of main flow")
	}
	for i, f := range plan.Workflow.Followups {
		if f.PlannedDate != workflowMonthDate(anchor, (i+1)*3).Format("2006-01-02") {
			t.Fatal("default cycle did not schedule every three months before closing")
		}
	}
	old := plan
	if _, err := s.db.Exec(`CREATE TRIGGER fail_cycle_audit BEFORE INSERT ON audit_logs WHEN NEW.action='configure_followups' BEGIN SELECT RAISE(ABORT,'cycle audit failure'); END;`); err != nil {
		t.Fatal(err)
	}
	settings := map[string]any{"projectId": p.ID, "version": plan.Workflow.Version, "months": 2, "start": plan.Workflow.FollowupStart}
	if w := call(t, s, "PUT", "/api/project/plan/followups", token, settings); w.Code != 500 {
		t.Fatal("failed cycle correction was not reported")
	}
	plan = standardRead(t, s, token, p.ID)
	if plan.Workflow.FollowupMonths != 3 || plan.Workflow.Version != old.Workflow.Version || len(plan.Nodes) != len(old.Nodes) {
		t.Fatal("failed cycle correction partially persisted settings or nodes")
	}
	for i, f := range plan.Workflow.Followups {
		if f.ID != old.Workflow.Followups[i].ID || f.Status != "未完成" || plan.Nodes[6+i].ID != old.Nodes[6+i].ID {
			t.Fatal("failed correction did not restore deleted nodes")
		}
	}
	if _, err := s.db.Exec("DROP TRIGGER fail_cycle_audit"); err != nil {
		t.Fatal(err)
	}
	// Planned actions are deleted with obsolete nodes; real project activity is unlinked.
	node := plan.Nodes[6]
	var action PlanAction
	envelope(t, call(t, s, "POST", fmt.Sprintf("/api/project/plan/nodes/%d/actions", node.ID), token, PlanAction{Name: "本期计划", PlannedEndDate: node.PlannedEndDate, Status: "未完成"}), &action)
	envelope(t, call(t, s, "POST", "/api/project/activity?projectId="+p.ID, token, map[string]any{
		"record":   map[string]any{"recordedAt": anchor.Format(time.RFC3339), "currentSituation": "关联进展", "nodeId": node.ID},
		"newIssue": map[string]any{"description": "关联问题", "raisedDate": anchor.Format("2006-01-02")},
	}), nil)
	envelope(t, call(t, s, "PUT", "/api/project/plan/followups", token, settings), &plan)
	if len(plan.Workflow.Followups) != 4 || len(plan.Nodes) != 10 {
		t.Fatal("two-month correction did not replace default arrangements")
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM plan_actions WHERE id=?", action.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("deleted node left an orphaned action")
	}
	var activity struct {
		Records []ProgressRecord `json:"records"`
		Issues  []ProjectIssue   `json:"issues"`
	}
	envelope(t, call(t, s, "GET", "/api/project/activity?projectId="+p.ID, token, nil), &activity)
	if len(activity.Records) != 1 || len(activity.Issues) != 1 || activity.Records[0].NodeID != nil || activity.Issues[0].NodeID != nil {
		t.Fatal("deleted node left dangling activity links or erased project activity")
	}
}

func TestFollowupMigrationDefaultsAndRemovesOldScheduleCancellations(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	plan = standardAtResult(t, s, token, p, plan)
	plan = standardResult(t, s, token, plan, "成功", "需要执行")
	anchor := time.Now()
	if _, err := s.db.Exec("UPDATE standard_workflows SET followup_months=0,followup_start=? WHERE plan_id=?", anchor.Format("2006-01-02"), plan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE plan_nodes SET planned_end_date=? WHERE plan_id=? AND standard_code='closing'", workflowMonthDate(anchor, 9).Format("2006-01-02"), plan.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO workflow_followups(plan_id,planned_date,status,result,created_by,created_at,updated_by,updated_at)
 VALUES(?,?,'已取消','跟进周期或起算日期调整','admin','x','admin','x')`, plan.ID, workflowMonthDate(anchor, 1).Format("2006-01-02")); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err = syncFollowupNodes(tx, plan.ID, "admin", nowPlan()); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.installFollowupNodes(); err != nil {
			t.Fatal(err)
		}
		plan = standardRead(t, s, token, p.ID)
		if plan.Workflow.FollowupMonths != 3 || len(plan.Workflow.Followups) != 2 || len(plan.Nodes) != 12 {
			t.Fatal("migration retained old cancellation or failed to apply the three-month default")
		}
		for _, f := range plan.Workflow.Followups {
			if f.Status == "已取消" {
				t.Fatal("migration left a cancelled schedule node")
			}
		}
	}
}
