package app

import (
	"bytes"
	"net/http/httptest"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestImportTemplatePreviewAndCommit(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	if w := call(t, s, "GET", "/api/projects/import/template", "", nil); w.Code != 401 {
		t.Fatal("template allows unauthenticated access")
	}
	response := call(t, s, "GET", "/api/projects/import/template", token, nil)
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	f, err := excelize.OpenReader(bytes.NewReader(response.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cells := map[string]string{"F2": "模板导入项目", "J2": "100.123456", "K2": "100", "L2": "0.123456", "M2": "100", "N2": "0", "O2": "否", "H2": "2026-01-01", "I2": "2026-02-01", "AD2": "2027-06-30", "AB2": "2026-12-15", "AC2": "2026-10-08"}
	for cell, value := range cells {
		if err = f.SetCellStr("政府科技项目（成功）", cell, value); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	preview := func() []ImportRow {
		r := httptest.NewRequest("POST", "/api/projects/import/preview", bytes.NewReader(buf.Bytes()))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.mux.ServeHTTP(w, r)
		var rows []ImportRow
		envelope(t, w, &rows)
		return rows
	}
	rows := preview()
	if len(rows) != 1 || len(rows[0].Errors) != 0 || rows[0].Exists || rows[0].Project.CompanyNationalFunding != "0.123456" {
		t.Fatalf("invalid preview %+v", rows)
	}
	envelope(t, call(t, s, "POST", "/api/projects/import", token, map[string]any{"projects": []Project{rows[0].Project}, "milestones": [][]Milestone{rows[0].Milestones}}), nil)
	rows = preview()
	if !rows[0].Exists {
		t.Fatal("existing project absent from preflight")
	}
	p, err := s.getProject("模板导入项目")
	if err != nil || p.CompanyNationalFunding != "0.123456" {
		t.Fatal(p, err)
	}
	standard := standardRead(t, s, token, p.ID)
	if !standard.InitializationRequired || standard.Workflow != nil || len(standard.Nodes) != 0 {
		t.Fatal("imported project must wait for the user to confirm its historical starting point")
	}
	nodes, err := s.fetchMilestones(p.ProjectName, p.SuccessDate)
	if err != nil || len(nodes) != 3 || nodes[0].Name != "中期" || nodes[0].PlannedDate != "2026-12-15" || nodes[0].ActualCompletionDate != "2026-10-08" || nodes[0].Status != "已完成" || nodes[1].Name != "结题" || nodes[2].Name != "验收" {
		t.Fatalf("lifecycle not imported: %+v %v", nodes, err)
	}
}
