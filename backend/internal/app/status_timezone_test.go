package app

import "testing"

func TestProgressBusinessDateRetainsTimezone(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "业务时区"}), &p)
	for _, entry := range []StatusRecord{
		{RecordedAt: "2025-01-02T00:30:00+08:00", CurrentSituation: "凌晨业务", RiskClosedDate: "2025-01-02", ActionResult: "同日解决"},
		{RecordedAt: "2025-01-01T17:00:00Z", CurrentSituation: "较晚发生的业务"},
	} {
		envelope(t, call(t, s, "POST", "/api/statuses", token, StatusRecord{ProjectName: p.ProjectName, RecordedAt: entry.RecordedAt, CurrentSituation: entry.CurrentSituation, RiskClosedDate: entry.RiskClosedDate, ActionResult: entry.ActionResult}), nil)
	}
	statuses, err := s.fetchStatuses(p.ProjectName, "")
	if err != nil || len(statuses) != 2 || statuses[0].CurrentSituation != "较晚发生的业务" || statuses[1].RecordedAt != "2025-01-02T00:30:00+08:00" {
		t.Fatal("business date or chronological order changed", statuses, err)
	}
	item := s.enrichProject(p, "2025-01-01")
	if item.CurrentStatus == nil || item.CurrentStatus.CurrentSituation != "较晚发生的业务" {
		t.Fatal("cutoff used converted business date", item.CurrentStatus)
	}
	one := StatusRecord{ProjectName: p.ProjectName, RecordedAt: "2025-01-02T00:30:00+08:00", RiskClosedDate: "2025-01-01", ActionResult: "过早解决"}
	if err := validStatus(&one); err == nil {
		t.Fatal("risk closure before local business date accepted")
	}
}
