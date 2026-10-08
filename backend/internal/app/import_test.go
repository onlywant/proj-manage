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
	cells := map[string]string{"F2": "模板导入项目", "J2": "100.123456", "M2": "100.123456", "N2": "0.123456", "O2": "100", "P2": "否", "Q2": "0", "H2": "2026", "I2": "2026"}
	for cell, value := range cells {
		if err = f.SetCellStr("Sheet1", cell, value); err != nil {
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
	envelope(t, call(t, s, "POST", "/api/projects/import", token, map[string]any{"projects": []Project{rows[0].Project}}), nil)
	rows = preview()
	if !rows[0].Exists {
		t.Fatal("existing project absent from preflight")
	}
	p, err := s.getProject("模板导入项目")
	if err != nil || p.CompanyNationalFunding != "0.123456" {
		t.Fatal(p, err)
	}
}
