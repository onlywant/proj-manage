package app

import (
	"testing"
	"time"
)

func TestApplicationDuplicationCheckProgress(t *testing.T) {
	s, token, p, plan := standardFixture(t)
	if len(plan.Nodes) != 5 || plan.Nodes[1].StandardCode != "duplication_check" || plan.Nodes[1].Name != "查重" || len(plan.Nodes[1].Actions) != 3 {
		t.Fatalf("missing duplication check: %+v", plan.Nodes)
	}
	n := plan.Nodes[0]
	standardSkipPlans(t, s, token, n)
	n.Status, n.ActualEndDate, n.CompletionResult = "已完成", time.Now().Format("2006-01-02"), "报备完成"
	plan = standardUpdate(t, s, token, n)
	states, index, current, err := s.projectLedgerProgress(p.ID)
	if err != nil || len(states) != 11 || index != 1 || current != "查重" || states[0] != "已完成" {
		t.Fatalf("ledger disagrees with overview: %v %d %s %v", states, index, current, err)
	}
	n = plan.Nodes[1]
	standardSkipPlans(t, s, token, n)
	n.Status, n.ActualEndDate, n.CompletionResult = "已完成", time.Now().Format("2006-01-02"), "查重通过"
	standardUpdate(t, s, token, n)
	_, index, current, err = s.projectLedgerProgress(p.ID)
	if err != nil || index != 2 || current != "申报决策" {
		t.Fatalf("check did not precede decision: %d %s %v", index, current, err)
	}
}

func TestDuplicationCheckMigration(t *testing.T) {
	for _, advanced := range []bool{false, true} {
		t.Run(map[bool]string{false: "reporting", true: "decision"}[advanced], func(t *testing.T) {
			s, token, p, plan := standardFixture(t)
			if _, err := s.db.Exec("DELETE FROM plan_nodes WHERE plan_id=? AND standard_code='duplication_check'", plan.ID); err != nil {
				t.Fatal(err)
			}
			if advanced {
				if _, err := s.db.Exec("UPDATE plan_nodes SET status=CASE standard_code WHEN 'reporting' THEN '已完成' WHEN 'decision' THEN '进行中' ELSE status END WHERE plan_id=?", plan.ID); err != nil {
					t.Fatal(err)
				}
			}
			for i := 0; i < 2; i++ {
				tx, err := s.db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				if err = installDuplicationCheckNodes(tx); err != nil {
					tx.Rollback()
					t.Fatal(err)
				}
				if err = tx.Commit(); err != nil {
					t.Fatal(err)
				}
			}
			plan = standardRead(t, s, token, p.ID)
			check := plan.Nodes[1]
			if len(plan.Nodes) != 5 || check.StandardCode != "duplication_check" || check.ActualEndDate != "" || check.ActualStartDate != "" {
				t.Fatalf("migration changed order or fabricated history: %+v", plan.Nodes)
			}
			if advanced && (check.Status != "已跳过" || check.CancelledReason == "" || plan.Nodes[2].Status != "进行中") {
				t.Fatal("migration lost existing decision progress")
			}
			if !advanced {
				_, index, current, err := s.projectLedgerProgress(p.ID)
				if err != nil || index != 0 || current != "申报报备" || check.Status != "未开始" {
					t.Fatal("migration advanced reporting")
				}
			}
		})
	}
}

func TestHistoricalDuplicationCheckStart(t *testing.T) {
	d, err := historicalWorkflowStart(workflowInitializationInput{Stage: "application", LastCompletedCode: "duplication_check"})
	if err != nil || len(d.specs) != 4 || d.completedCode != "duplication_check" || d.specs[1].code != "decision" || len(d.specs[0].actions) != 0 {
		t.Fatalf("invalid check initialization: %+v %v", d, err)
	}
}
