package app

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestLedgerFirstWorksheetMappingAndRepeatImport(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	f := excelize.NewFile()
	defer f.Close()
	f.SetSheetName("Sheet1", "任意主表名 ")
	f.SetSheetRow("任意主表名 ", "A1", &[]any{"序号", "项目名称", "项目类型", "承担部门", "本单位在项目中的角色", "启动时间", "计划结题时间", "申报成功日期", "我司获国拨（万元）", "我司纯自筹（万元）", "项目状态", "技术方向（标签）", "项目记录"})
	f.SetSheetRow("任意主表名 ", "A2", &[]any{"1", "主表项目", "研发", "研发部", "参与", "2023.1.2", "2028-01-01", 44927, "1,200.25", "无", "在研", "通信", "原项目记录"})
	f.NewSheet("不要导入")
	f.SetSheetRow("不要导入", "A1", &[]any{"项目名称"})
	f.SetSheetRow("不要导入", "A2", &[]any{"后面工作表的项目"})
	rows := previewWorkbook(t, s, token, f)
	assertImportRows(t, rows)
	if len(rows) != 2 {
		t.Fatalf("expected project and company funding only, got %d", len(rows))
	}
	for _, r := range rows {
		if r.Project.ProjectName != "主表项目" || r.SourceSheet != "任意主表名 " {
			t.Fatal(r)
		}
	}
	w := call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": rows})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	p, err := s.getProject("主表项目")
	if err != nil {
		t.Fatal(err)
	}
	if p.Type != "研发" || p.ResponsibleDepartment != "研发部" || p.Role != "参与" || p.StartDate != "2023-01-02" || p.SuccessDate != "2023-01-01" || p.ProjectStatus != "执行中" || p.SerialNo != "1" {
		t.Fatal(p)
	}
	all, err := fetchModuleRecords(s.db, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	funds := currentFunding(all, todayBusiness())
	if len(funds) != 1 || funds[0].NationalBudget != "1200.25" || funds[0].SelfBudget != "0" || funds[0].NationalActual != "" {
		t.Fatal(funds)
	}
	tags, err := readProjectTags(s.db, p.ID)
	if err != nil || len(tags) != 1 || tags[0].Name != "通信" {
		t.Fatal(tags, err)
	}
	rows = previewWorkbook(t, s, token, f)
	assertImportRows(t, rows)
	w = call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": rows})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result map[string]int
	envelope(t, w, &result)
	if result["created"] != 0 || result["imported"] != 0 {
		t.Fatal(result)
	}
}

func TestActualWorkbookFirstWorksheetPreview(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	f, err := excelize.OpenFile(filepath.Join("..", "..", "..", "政府项目汇总表-1009-0915.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows := previewWorkbook(t, s, token, f)
	sourceName := f.GetSheetList()[0]
	sourceRows, err := f.GetRows(sourceName)
	if err != nil {
		t.Fatal(err)
	}
	nameCol := -1
	for i, h := range sourceRows[0] {
		if h == "项目名称" {
			nameCol = i
		}
	}
	if nameCol < 0 {
		t.Fatal("project name header missing")
	}
	expected := 0
	for _, row := range sourceRows[1:] {
		if nameCol < len(row) && cleanLedgerCell(row[nameCol]) != "" {
			expected++
		}
	}
	projects, invalid := 0, 0
	valid := []ImportRow{}
	for _, r := range rows {
		if r.SourceSheet != sourceName {
			t.Fatal("read another worksheet", r.SourceSheet)
		}
		if r.Sheet == "项目台账" {
			projects++
			if len(r.Errors) > 0 {
				invalid++
				t.Logf("row %d: %v", r.Row, r.Errors)
			}
		}
		if len(r.Errors) == 0 {
			valid = append(valid, r)
		}
	}
	if projects != expected {
		t.Fatalf("expected %d source project rows, got %d", expected, projects)
	}

	t.Logf("source projects=%d invalid=%d valid records=%d", projects, invalid, len(valid))
	w := call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": rows})
	if invalid > 0 && w.Code == 200 {
		t.Fatal("whole invalid workbook must not write")
	}
	if invalid == 0 && w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var count int
	s.db.QueryRow("SELECT count(*) FROM projects").Scan(&count)
	if invalid > 0 && count != 0 {
		t.Fatal("failed import left projects", count)
	}
	if invalid == 0 {
		if count != expected {
			t.Fatal("projects lost", count, expected)
		}
		return
	}
	w = call(t, s, "POST", "/api/projects/import", token, map[string]any{"items": valid})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	s.db.QueryRow("SELECT count(*) FROM projects").Scan(&count)
	if count != projects-invalid {
		t.Fatal("valid projects lost", count, projects-invalid)
	}
}
