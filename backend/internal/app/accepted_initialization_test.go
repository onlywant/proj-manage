package app

import "testing"

func assertAcceptedInitialization(t *testing.T, s *Server, token string, p Project) ProjectPlan {
	t.Helper()
	plan := standardRead(t, s, token, p.ID)
	if plan.InitializationRequired || len(plan.Nodes) != 2 || plan.Workflow.Status != "已验收，待评价" || len(plan.Workflow.Followups) != 0 {
		t.Fatalf("incorrect automatic initialization: %+v", plan)
	}
	a, e := plan.Nodes[0], plan.Nodes[1]
	if a.StandardCode != "acceptance" || a.Status != "已完成" || a.ActualEndDate != p.AcceptanceDate || len(a.Actions) != 0 || a.CompletionResult == "" {
		t.Fatalf("incorrect historical acceptance: %+v", a)
	}
	if e.StandardCode != "evaluation" || e.Status != "进行中" || e.ActualStartDate != p.AcceptanceDate || e.ActualEndDate != "" || len(e.Actions) != 2 {
		t.Fatalf("incorrect pending evaluation: %+v", e)
	}
	var detail ProjectDetail
	envelope(t, call(t, s, "GET", "/api/project?projectId="+p.ID, token, nil), &detail)
	if detail.WorkflowInitializationRequired {
		t.Fatal("detail still requires manual initialization")
	}
	return plan
}

func TestAcceptedImportAutomaticallyInitializes(t *testing.T) {
	for _, tc := range []struct{ name, status, date string }{
		{"date", "执行中", "2025-01-02"},
		{"status", "已验收", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestServer(t)
			token := loginToken(t, s, "admin", "admin123")
			fields := map[string]string{"projectName": "自动初始化验收", "projectStatus": tc.status, "acceptanceDate": tc.date}
			envelope(t, call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": []ImportRow{{Sheet: "项目台账", Row: 2, Project: Project{ID: "p-auto-accepted", ProjectName: fields["projectName"]}, Fields: fields}}}), nil)
			p, err := s.getProject(fields["projectName"])
			if err != nil {
				t.Fatal(err)
			}
			first := assertAcceptedInitialization(t, s, token, p)
			if err = s.init(); err != nil {
				t.Fatal(err)
			}
			if second := assertAcceptedInitialization(t, s, token, p); second.ID != first.ID || second.Nodes[1].ID != first.Nodes[1].ID {
				t.Fatal("restart regenerated workflow")
			}
		})
	}
}

func TestExistingAcceptedProjectInitializesOnStartup(t *testing.T) {
	s, token, p, old := standardFixture(t)
	if _, err := s.db.Exec(`UPDATE projects SET acceptance_date='2025-01-02',project_status='已验收' WHERE project_id=?`, p.ID); err != nil {
		t.Fatal(err)
	}
	if err := insertImportAuditForTest(s, p); err != nil {
		t.Fatal(err)
	}
	envelope(t, call(t, s, "POST", "/api/project/activity?projectId="+p.ID, token, map[string]any{
		"record":   map[string]any{"recordedAt": "2025-01-01T00:00:00Z", "currentSituation": "历史进展", "nodeId": old.Nodes[0].ID},
		"newIssue": map[string]any{"description": "历史问题", "raisedDate": "2025-01-01"},
	}), nil)
	if _, err := s.db.Exec(`CREATE TRIGGER reject_auto_evaluation BEFORE INSERT ON plan_nodes WHEN NEW.standard_code='evaluation' BEGIN SELECT RAISE(ABORT,'test failure'); END;`); err != nil {
		t.Fatal(err)
	}
	if err := s.init(); err == nil {
		t.Fatal("expected initialization failure")
	}
	if plan := standardRead(t, s, token, p.ID); plan.ID != old.ID || len(plan.Nodes) != 5 {
		t.Fatal("failed initialization did not restore old nodes")
	}
	if _, err := s.db.Exec("DROP TRIGGER reject_auto_evaluation"); err != nil {
		t.Fatal(err)
	}
	if err := s.init(); err != nil {
		t.Fatal(err)
	}
	p.AcceptanceDate = "2025-01-02"
	plan := assertAcceptedInitialization(t, s, token, p)
	activity, err := fetchActivity(s.db, p.ID)
	if err != nil || len(activity.Records) != 1 || len(activity.Issues) != 1 || activity.Records[0].NodeID != nil {
		t.Fatal("automatic initialization lost project history or retained stale node link", activity, err)
	}
	standardSkipPlans(t, s, token, plan.Nodes[1])
	n := standardRead(t, s, token, p.ID).Nodes[1]
	n.Status, n.ActualEndDate, n.CompletionResult = "已完成", "2025-01-03", "评价已完成"
	standardUpdate(t, s, token, n)
	if err := s.init(); err != nil {
		t.Fatal(err)
	}
	final := standardRead(t, s, token, p.ID)
	if final.ID != plan.ID || final.Workflow.Status != "已完成" || final.Nodes[1].Status != "已完成" {
		t.Fatal("startup reset completed evaluation")
	}
}

func TestAcceptedProjectCreationAndImportUpdate(t *testing.T) {
	s, token, p := importedWorkflowFixture(t)
	envelope(t, call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": []ImportRow{{Sheet: "时间信息", Row: 2, Exists: true, Project: p, Fields: map[string]string{"acceptanceDate": "2025-02-03"}}}}), nil)
	p.AcceptanceDate = "2025-02-03"
	assertAcceptedInitialization(t, s, token, p)
	var created Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "手工建档已验收", ProjectStatus: "已验收", AcceptanceDate: "2025-03-04"}), &created)
	assertAcceptedInitialization(t, s, token, created)
}
