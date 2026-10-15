package app

import "testing"

func TestEditingIntermediateDatesDoesNotChangeProjectStatus(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var p Project
	envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: "日期不驱动状态", ProjectStatus: "执行中"}), &p)
	p.SuccessDate = "2024-01-01"
	p.StartDate = "2024-02-01"
	p.EstablishmentDate = "2024-03-01"
	p.ActualMidtermDate = "2024-06-01"
	p.PlannedEndDate = "2024-12-01"
	p.ActualEndDate = "2025-01-01"
	p.AcceptanceDate = "2025-02-01"
	envelope(t, call(t, s, "PUT", "/api/project?projectId="+p.ID, token, p), &p)
	if p.ProjectStatus != "执行中" {
		t.Fatal("editing dates changed the manually maintained project status", p.ProjectStatus)
	}
	at, err := projectAt(s.db, p, todayBusiness())
	if err != nil || at.ProjectStatus != "执行中" {
		t.Fatal("ledger inferred project status from dates", at.ProjectStatus, err)
	}
}
