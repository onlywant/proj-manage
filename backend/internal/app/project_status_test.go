package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestFixedProjectStatusesAcrossConfigurationAndWrites(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	want := []string{"申报中", "申报失败", "申报成功", "执行中", "已结题", "已验收", "已完成", "已终止"}
	legacy := defaultConfig()
	legacy.ProjectStatuses = []string{"申报中", "验收中", "已完成", "已终止"}
	raw, _ := json.Marshal(legacy)
	if _, err := s.db.Exec("UPDATE config SET payload=? WHERE id=1", raw); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/dictionaries", "/api/config"} {
		var config Dictionary
		envelope(t, call(t, s, "GET", path, token, nil), &config)
		if !reflect.DeepEqual(config.ProjectStatuses, want) {
			t.Fatalf("%s: got %v", path, config.ProjectStatuses)
		}
	}
	var options map[string][]string
	envelope(t, call(t, s, "GET", "/api/projects/filter-options", token, nil), &options)
	if !reflect.DeepEqual(options["projectStatus"], want) {
		t.Fatal("status filter differs from fixed dictionary", options)
	}
	if w := call(t, s, "PUT", "/api/config", token, legacy); w.Code != 400 {
		t.Fatalf("custom status dictionary accepted: %d %s", w.Code, w.Body.String())
	}
	legacy.ProjectStatuses = nil
	var config Dictionary
	envelope(t, call(t, s, "PUT", "/api/config", token, legacy), &config)
	if !reflect.DeepEqual(config.ProjectStatuses, want) {
		t.Fatal("saving other configuration removed fixed statuses", config.ProjectStatuses)
	}
	for i, status := range want {
		var p Project
		envelope(t, call(t, s, "POST", "/api/projects", token, Project{ProjectName: fmt.Sprintf("状态测试%d", i), ProjectStatus: status}), &p)
		if p.ProjectStatus != status {
			t.Fatal(p)
		}
		p.ProjectStatus = "验收中"
		if w := call(t, s, "PUT", "/api/project?projectId="+p.ID, token, p); w.Code != 400 {
			t.Fatal("invalid project status update accepted", w.Code, w.Body.String())
		}
	}
	if w := call(t, s, "POST", "/api/projects", token, Project{ProjectName: "不允许的状态", ProjectStatus: "未知状态"}); w.Code != 400 {
		t.Fatal("invalid project status create accepted", w.Code, w.Body.String())
	}
}

func TestLedgerImportMapsToFixedProjectStatuses(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	for _, tc := range []struct{ source, want string }{
		{"申报中", "申报中"}, {"申报失败", "申报失败"}, {"执行中", "执行中"}, {"已结题", "已结题"}, {"已验收", "已验收"},
		{"在研", "执行中"}, {"结题", "已结题"}, {"待建项", "执行中"}, {"任务书编制", "执行中"},
		{"申报成功", "申报成功"}, {"申报成功，待确认是否执行", "申报成功"}, {"已完成", "已完成"}, {"已终止", "已终止"},
		{"验收中", "已结题"}, {"申报失败，已终止", "申报失败"}, {"已验收，待评价", "已验收"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			f := excelize.NewFile()
			defer f.Close()
			f.SetSheetRow("Sheet1", "A1", &[]any{"项目名称", "项目状态"})
			f.SetSheetRow("Sheet1", "A2", &[]any{"导入状态" + tc.source, tc.source})
			rows := previewWorkbook(t, s, token, f)
			assertImportRows(t, rows)
			if len(rows) != 1 || rows[0].Project.ProjectStatus != tc.want {
				t.Fatalf("expected %s, got %+v", tc.want, rows)
			}
			envelope(t, call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": rows}), nil)
			p, err := s.getProject("导入状态" + tc.source)
			if err != nil || p.ProjectStatus != tc.want {
				t.Fatal(p.ProjectStatus, err)
			}
		})
	}
}
