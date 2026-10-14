package app

import (
	"strconv"
	"testing"
)

func TestProgressBatchAndRollback(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "整批更新")
	// Set an old acceptance date to exercise validation of the final combined plan.
	p.AcceptanceDate = "2026-01-01"
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, p), &p)
	nodes, _ := s.fetchMilestones(p.ProjectName, p.SuccessDate)
	for i := range nodes {
		switch nodes[i].Name {
		case "中期":
			nodes[i].PlannedDate = "2026-10-01"
			nodes[i].ActualCompletionDate = "2026-10-08"
			nodes[i].Status = "已完成"
		case "结题":
			nodes[i].PlannedDate = "2027-02-01"
		case "验收":
			nodes[i].PlannedDate = ""
		}
	}
	update := ProgressUpdate{Version: p.Version, Milestones: nodes, Actuals: []Actual{
		{OccurredDate: "2026-10-08", MetricCode: "funding", FundingSource: "national", Value: 12.5},
		{OccurredDate: "2026-10-08", MetricCode: "outcome", OutcomeCategory: "专利", OutcomeName: "发明专利", Unit: "件", Value: 2},
	}, Status: &StatusRecord{RecordedAt: "2026-10-08T12:00:00+08:00", Stage: "中期", RiskLevel: "中", CurrentSituation: "进度已更新", RiskDescription: "测试延期风险"}}
	endpoint := "/api/project/progress?projectId=" + p.ID
	envelope(t, call(t, s, "POST", endpoint, token, update), nil)
	stored, _ := s.getProject(p.ProjectName, p.SuccessDate)
	if stored.PlannedEndDate != "2027-02-01" || stored.AcceptanceDate != "2026-01-01" || stored.Version != p.Version+1 {
		t.Fatal(stored)
	}
	actuals, _ := s.fetchActuals(p.ProjectName, p.SuccessDate)
	statuses, _ := s.fetchStatuses(p.ProjectName, p.SuccessDate)
	if len(actuals) != 2 || len(statuses) != 1 {
		t.Fatal(actuals, statuses)
	}
	if w := call(t, s, "POST", endpoint, token, update); w.Code != 409 {
		t.Fatal("stale update accepted", w.Body.String())
	}
	var before int
	s.db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&before)
	if _, err := s.db.Exec(`CREATE TRIGGER fail_progress_audit BEFORE INSERT ON audit_logs WHEN NEW.object_type='status' BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	update.Version = stored.Version
	update.Milestones = nil
	if w := call(t, s, "POST", endpoint, token, update); w.Code != 500 {
		t.Fatal(w.Body.String())
	}
	actuals, _ = s.fetchActuals(p.ProjectName, p.SuccessDate)
	statuses, _ = s.fetchStatuses(p.ProjectName, p.SuccessDate)
	var after int
	s.db.QueryRow("SELECT COUNT(*) FROM audit_logs").Scan(&after)
	stored, _ = s.getProject(p.ProjectName, p.SuccessDate)
	if len(actuals) != 2 || len(statuses) != 1 || before != after || stored.Version != update.Version {
		t.Fatal("partial batch committed", actuals, statuses, before, after, stored.Version)
	}
}

func TestRiskPersistsAndReportMatchesFilter(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "风险项目")
	var risk StatusRecord
	envelope(t, call(t, s, "POST", "/api/statuses", token, StatusRecord{ProjectName: p.ProjectName, SuccessDate: p.SuccessDate, RecordedAt: "2026-10-01T12:00:00+08:00", Stage: "中期", RiskLevel: "中", RiskDescription: "未解决问题", CurrentSituation: "有风险"}), &risk)
	envelope(t, call(t, s, "POST", "/api/statuses", token, StatusRecord{ProjectName: p.ProjectName, SuccessDate: p.SuccessDate, RecordedAt: "2026-10-08T12:00:00+08:00", Stage: "中期", RiskLevel: "无风险", CurrentSituation: "其他进展"}), nil)
	item := s.enrichProject(p, "2026-10-08")
	if item.OpenRisks != 1 || !matchesWorkView(item, "open_risk") || item.Health.Status == "正常" {
		t.Fatal(item)
	}
	for _, reason := range item.Health.Reasons {
		if reason == "最新动态存在风险或需要关注：" {
			t.Fatal("empty warning hides an older open risk", item.Health)
		}
	}
	var list struct {
		Total int `json:"total"`
	}
	envelope(t, call(t, s, "GET", "/api/projects?workView=open_risk&asOfDate=2026-10-08&pageSize=1", token, nil), &list)
	var report ProjectReport
	envelope(t, call(t, s, "GET", "/api/projects?workView=open_risk&asOfDate=2026-10-08&pageSize=1&summaryOnly=true&groupBy=department", token, nil), &report)
	if report.Total.Projects != list.Total || report.Total.RiskProjects != 1 {
		t.Fatal(list, report)
	}
	for _, f := range report.Total.Funding {
		if f.Rate != nil || f.ActualKnown != 0 {
			t.Fatal("unknown funding counted as zero", f)
		}
	}
	risk.RiskClosedDate = "2026-10-09"
	risk.ActionResult = "问题已解决"
	envelope(t, call(t, s, "PUT", "/api/statuses/"+strconv.FormatInt(risk.ID, 10), token, risk), &risk)
	if s.enrichProject(p, "2026-10-08").OpenRisks != 1 || s.enrichProject(p, "2026-10-09").OpenRisks != 0 {
		t.Fatal("risk closure date ignored")
	}
}
