package app

import "testing"

func TestProjectLedgerEvaluationProgress(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "台账评价节点", ProjectStatus: "已验收", AcceptanceDate: "2025-03-04"}), &p)
	states, index, current, err := s.projectLedgerProgress(p.ID)
	if err != nil || len(states) != 11 || index != 10 || current != "评价" || states[9] != "已完成" || states[10] != "进行中" {
		t.Fatalf("evaluation missing from ledger: %v, %d, %q, %v", states, index, current, err)
	}
	if states[0] != "未开始" {
		t.Fatal("missing historical nodes should remain gray")
	}
	if _, err := s.db.Exec("UPDATE plan_nodes SET status='已完成' WHERE plan_id=(SELECT id FROM project_plans WHERE project_id=?) AND standard_code='evaluation'", p.ID); err != nil {
		t.Fatal(err)
	}
	states, index, current, err = s.projectLedgerProgress(p.ID)
	if err != nil || len(states) != 11 || index != 11 || current != "" || states[10] != "已完成" {
		t.Fatalf("finished evaluation should have no current node: %v, %d, %q, %v", states, index, current, err)
	}
	states, index, current, err = s.projectLedgerProgress("uninitialized-project")
	if err != nil || len(states) != 11 || index != 0 || current != "" {
		t.Fatalf("uninitialized ledger should retain eleven slots: %v, %d, %q, %v", states, index, current, err)
	}
	for _, status := range states {
		if status != "" {
			t.Fatal("uninitialized slots should be empty")
		}
	}
}
