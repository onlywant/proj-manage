package app

import "testing"

func TestTemplateApplicationAndSaveAs(t *testing.T) {
	s, token, p, originalPlan := activityFixture(t)
	input := templateInput{Name: "推进模板", ProjectType: p.Type, Nodes: []planNodeInput{{Name: "确认需求"}, {Name: "交付"}}}
	var templates []PlanTemplate
	envelope(t, call(t, s, "POST", "/api/project/plan/templates", token, input), &templates)
	original := templates[0]
	if w := call(t, s, "POST", "/api/project/plan/templates", token, input); w.Code != 409 {
		t.Fatal("same-name save-as overwrote original template")
	}
	input.Name = "推进模板副本"
	input.Nodes = []planNodeInput{{Name: "另一流程"}}
	envelope(t, call(t, s, "POST", "/api/project/plan/templates", token, input), &templates)
	if len(templates) != 2 {
		t.Fatal("save-as should create independent template")
	}
	for _, v := range templates {
		if v.ID == original.ID && len(v.Nodes) != 2 {
			t.Fatal("original template changed")
		}
	}
	var plan ProjectPlan
	envelope(t, call(t, s, "GET", "/api/project/plan?projectId="+p.ID, token, nil), &plan)
	if plan.TemplateID != nil || plan.Nodes[0].ID != originalPlan.Nodes[0].ID {
		t.Fatal("save-as should not apply template to project")
	}
	envelope(t, call(t, s, "POST", "/api/project/plan/apply", token, map[string]any{"projectId": p.ID, "templateId": original.ID}), &plan)
	if len(plan.Nodes) != 2 || plan.Nodes[0].Name != "确认需求" || plan.Nodes[0].Status != "进行中" || plan.Nodes[1].Status != "未开始" || plan.TemplateID == nil || *plan.TemplateID != original.ID {
		t.Fatal("template not applied to unworked plan")
	}
	activitySave(t, s, token, p, ProgressRecord{NodeID: &plan.Nodes[0].ID, StatusRecord: StatusRecord{RecordedAt: "2026-03-01T09:00:00+08:00", CurrentSituation: "已开始确认需求"}}, nil)
	if w := call(t, s, "POST", "/api/project/plan/apply", token, map[string]any{"projectId": p.ID, "templateId": original.ID}); w.Code != 409 {
		t.Fatal("template application overwrote business history")
	}
	var after ProjectPlan
	envelope(t, call(t, s, "GET", "/api/project/plan?projectId="+p.ID, token, nil), &after)
	if after.Nodes[0].ID != plan.Nodes[0].ID || len(activityGet(t, s, token, p).Records) != 1 {
		t.Fatal("rejected application changed existing records")
	}
}
