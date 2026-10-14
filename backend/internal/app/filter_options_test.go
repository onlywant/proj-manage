package app

import (
	"strings"
	"testing"
)

func TestLedgerFilterOptionsAndMatching(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	first := Project{SuccessDate: "2026-01-01", AcceptanceDate: "2026-01-02", ProjectName: "台账甲", ProjectYear: 2026, Type: "表内类型", ProjectClassification: "研发类", SupervisingUnit: "科技部", Source: "专项甲", ProjectStatus: "已验收", ResponsibleDepartment: "研发部", Owner: "负责人甲"}
	second := Project{SuccessDate: "2026-01-01", ProjectName: "台账乙", ProjectYear: 2025, Type: "另一类型", ProjectStatus: "执行中", Archived: true}
	envelope(t, call(t, s, "POST", "/api/projects", token, first), nil)
	envelope(t, call(t, s, "POST", "/api/projects", token, second), nil)
	envelope(t, call(t, s, "POST", "/api/statuses", token, StatusRecord{SuccessDate: "2026-01-01", ProjectName: first.ProjectName, RecordedAt: "2026-01-01T00:00:00+08:00", Stage: "动态中的阶段", RiskLevel: "无风险", CurrentSituation: "测试"}), nil)
	var options map[string][]string
	envelope(t, call(t, s, "GET", "/api/projects/filter-options", token, nil), &options)
	if len(options["projectType"]) != 2 || len(options["projectStatus"]) != 2 || strings.Contains(strings.Join(options["projectStatus"], ","), "动态中的阶段") {
		t.Fatal(options)
	}
	for key, value := range map[string]string{"projectClassification": "研发类", "type": "表内类型", "supervisingUnit": "科技部", "projectSource": "专项甲", "projectStatus": "已验收", "responsibleDepartment": "研发部", "owner": "负责人甲"} {
		var result struct {
			Items []ProjectListItem `json:"items"`
			Total int               `json:"total"`
		}
		envelope(t, call(t, s, "GET", "/api/projects?"+key+"="+q(value)+"&pageSize=1", token, nil), &result)
		if result.Total != 1 || result.Items[0].Project.ProjectName != first.ProjectName {
			t.Fatalf("%s mismatch: %+v", key, result)
		}
	}
	if w := call(t, s, "GET", "/api/projects/filter-options", "", nil); w.Code != 401 {
		t.Fatal("options must require login")
	}
}

func TestRemovedConfigurationFields(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	var config map[string]any
	envelope(t, call(t, s, "GET", "/api/config", token, nil), &config)
	for _, key := range []string{"provinces", "projectTypes", "stages", "riskLevels"} {
		if _, ok := config[key]; ok {
			t.Fatal("obsolete config exposed", key)
		}
	}
	envelope(t, call(t, s, "PUT", "/api/config", token, map[string]any{"milestoneStatuses": []string{"未开始", "已完成"}, "outcomeCategories": []string{"报告"}}), nil)
}
