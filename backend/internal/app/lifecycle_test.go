package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestDefaultLifecycleAndMissingPlans(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := Project{ProjectName: "空计划项目", SuccessDate: "2026-10-08", ProjectYear: 2026}
	envelope(t, call(t, s, "POST", "/api/projects/import", token, map[string]any{"projects": []Project{p}}), nil)
	nodes, err := s.fetchMilestones(p.ProjectName, p.SuccessDate)
	if err != nil || len(nodes) != 3 {
		t.Fatal(nodes, err)
	}
	for i, name := range []string{"中期", "结题", "验收"} {
		if nodes[i].Name != name || nodes[i].PlannedDate != "" || nodes[i].ActualCompletionDate != "" || nodes[i].Status != "未开始" {
			t.Fatalf("invented lifecycle data: %+v", nodes[i])
		}
		if milestoneOverdue(nodes[i], "2026-10-08") {
			t.Fatal("missing date treated as overdue")
		}
		if w := call(t, s, "DELETE", fmt.Sprintf("/api/milestones/%d", nodes[i].ID), token, nil); w.Code != 400 {
			t.Fatal("required lifecycle node deleted", w.Body.String())
		}
	}
	var count int
	if err = s.db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE operator='u-admin'").Scan(&count); err != nil || count != 4 {
		t.Fatal("project and all nodes must be audited", count, err)
	}
}

func TestLifecyclePlanSyncAndSeparateCompletion(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "计划同步")
	nodes, err := s.fetchMilestones(p.ProjectName, p.SuccessDate)
	if err != nil {
		t.Fatal(err)
	}
	var closeNode, acceptanceNode Milestone
	for _, m := range nodes {
		if m.Name == "结题" {
			closeNode = m
		}
		if m.Name == "验收" {
			acceptanceNode = m
		}
	}
	closeNode.PlannedDate = "2026-11-30"
	closeNode.ActualCompletionDate, closeNode.Status = "2026-10-08", "已完成"
	envelope(t, call(t, s, "PUT", fmt.Sprintf("/api/milestones/%d", closeNode.ID), token, closeNode), &closeNode)
	stored, err := s.getProject(p.ProjectName, p.SuccessDate)
	if err != nil || stored.PlannedEndDate != "2026-11-30" || stored.Version != p.Version+1 {
		t.Fatal("node plan not reflected in project", stored, err)
	}
	acceptanceNode.PlannedDate = "2026-12-20"
	if w := call(t, s, "PUT", fmt.Sprintf("/api/milestones/%d", acceptanceNode.ID), token, acceptanceNode); w.Code != 400 {
		t.Fatal("acceptance plan accepted", w.Body.String())
	}
	if acceptanceNode.Status != "未开始" || acceptanceNode.ActualCompletionDate != "" {
		t.Fatal("closing project completed acceptance node")
	}
	stored, _ = s.getProject(p.ProjectName, p.SuccessDate)
	stored.AcceptanceDate = "2026-10-09"
	envelope(t, call(t, s, "PUT", "/api/project?projectName="+q(stored.ProjectName)+"&successDate="+stored.SuccessDate, token, stored), &stored)
	acceptanceNode, _ = s.milestoneByID(acceptanceNode.ID)
	if acceptanceNode.ActualCompletionDate != stored.AcceptanceDate || acceptanceNode.PlannedDate != "" || acceptanceNode.Status != "已完成" || acceptanceNode.Version != 2 {
		t.Fatal("project plan not reflected in node", acceptanceNode)
	}
	closeNode.ActualCompletionDate = ""
	if w := call(t, s, "PUT", fmt.Sprintf("/api/milestones/%d", closeNode.ID), token, closeNode); w.Code != 400 {
		t.Fatal("completion without actual date accepted")
	}
}

func TestImportNodeFailureRollsBackReplacementAndAudit(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "保留原项目")
	var before int
	s.db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&before)
	if _, err := s.db.Exec(`CREATE TRIGGER fail_node BEFORE INSERT ON project_milestones WHEN NEW.name='验收' BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	w := call(t, s, "POST", "/api/projects/import", token, map[string]any{"replaceAll": false, "projects": []Project{{ProjectName: "新项目", SuccessDate: "2026-10-08"}}})
	if w.Code != 500 {
		t.Fatal("node failure must fail entire import", w.Body.String())
	}
	if _, err := s.getProject(p.ProjectName, p.SuccessDate); err != nil {
		t.Fatal("replacement not rolled back", err)
	}
	var after int
	s.db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&after)
	if after != before {
		t.Fatal("failed import left audit entries", before, after)
	}
}

func TestReplacementIsRejectedWithoutDeletingData(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "保留项目")
	if w := call(t, s, "POST", "/api/projects/import", token, map[string]any{"replaceAll": true, "projects": []Project{{ProjectName: "新项目"}}}); w.Code != 400 {
		t.Fatal(w.Body.String())
	}
	if _, err := s.getProject(p.ProjectName); err != nil {
		t.Fatal(err)
	}
	var n int
	s.db.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE project_name=?", p.ProjectName).Scan(&n)
	if n == 0 {
		t.Fatal("audit lost")
	}
}

func TestAuditFailureRollsBackRecordChanges(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "审计原子性")
	var a Actual
	envelope(t, call(t, s, "POST", "/api/actuals", token, Actual{ProjectName: p.ProjectName, SuccessDate: p.SuccessDate, OccurredDate: "2026-10-08", MetricCode: "funding", FundingSource: "national", Value: 100}), &a)
	if _, err := s.db.Exec(`CREATE TRIGGER fail_audit BEFORE INSERT ON audit_logs BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	a.Value = 150
	endpoint := fmt.Sprintf("/api/actuals/%d", a.ID)
	if w := call(t, s, "PUT", endpoint, token, a); w.Code != 500 {
		t.Fatal(w.Body.String())
	}
	if w := call(t, s, "DELETE", endpoint, token, nil); w.Code != 500 {
		t.Fatal(w.Body.String())
	}
	stored, err := s.actualByID(a.ID)
	if err != nil || stored.Value != 100 || stored.Version != 1 {
		t.Fatal("unlogged update or deletion committed", stored, err)
	}
}

func TestFundingSnapshotsAndUnknownValues(t *testing.T) {
	p := Project{CompanyNationalFunding: "200", CompanySelfFunding: "10", CompanyMatchingFunding: "0"}
	actuals := []Actual{
		{ID: 2, MetricCode: "funding", FundingSource: "national", OccurredDate: "2026-10-01", Value: 150},
		{ID: 1, MetricCode: "funding", FundingSource: "national", OccurredDate: "2026-09-01", Value: 100},
		{ID: 3, MetricCode: "funding", FundingSource: "national", OccurredDate: "2026-11-01", Value: 180},
		{ID: 4, MetricCode: "funding", FundingSource: "matching", OccurredDate: "2026-10-01", Value: 0},
	}
	rows := fundingSummary(p, actuals, "2026-10-08")
	if rows[0].Actual != "150" || rows[0].Remaining != "50" || rows[0].UpdatedOn != "2026-10-01" || rows[1].Actual != "" || rows[1].Remaining != "" || rows[2].Actual != "0" {
		t.Fatal("snapshot or unknown values incorrect", rows)
	}
	reqs := []Requirement{{MetricCode: "funding", FundingSource: "national", TargetDate: "2026-10-01", TargetValue: 120, TargetMode: "cumulative", Comparison: "gte"}, {MetricCode: "funding", FundingSource: "self", TargetDate: "2026-10-01", TargetValue: 10, TargetMode: "cumulative", Comparison: "gte"}}
	for _, e := range calculateRecords(reqs, actuals, "2026-10-08") {
		if e.FundingSource == "national" && (e.ActualValue != 150 || e.Met == nil || !*e.Met) {
			t.Fatal(e)
		}
		if e.FundingSource == "self" && (e.HasActual || e.Met != nil || e.CompletionRate != nil) {
			t.Fatal("unknown execution treated as zero", e)
		}
	}
}

func TestImportDatesAndFundingFormula(t *testing.T) {
	rows := [][]string{{"项目名称", "项目总经费（包括外单位、万元）", "我司获国拨（万元）", "我司纯自筹（万元）", "我司获国网配套（万元）", "申报成功日期", "我司总经费（万元）", "中期计划日期"}, {"公式项目", "", "0.1", "0.2", "0.3", "2026-10-08", "0.6", ""}}
	parsed, err := parseLedgerRows(rows)
	if err != nil || len(parsed[0].Errors) != 0 || parsed[0].Project.CompanyTotalFunding != "0.6" || len(parsed[0].Milestones) != 3 {
		t.Fatal(parsed, err)
	}
	rows[1][6] = "0.3"
	parsed, _ = parseLedgerRows(rows)
	if len(parsed[0].Errors) == 0 {
		t.Fatal("company matching omitted from total")
	}
	rows[1][6], rows[1][5], rows[1][7] = "0.6", "2026", "2026-02-30"
	parsed, _ = parseLedgerRows(rows)
	if len(parsed[0].Errors) < 2 || !strings.Contains(strings.Join(parsed[0].Errors, ";"), "精确到日") {
		t.Fatal(parsed)
	}
}
