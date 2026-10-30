package app

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestLedgerWorkbookFixedColumnsAndOverallSnapshot(t *testing.T) {
	details := []ProjectDetail{
		{Project: Project{ProjectName: "=项目乙", ProjectNo: "00001", WBS: "00002", Owner: "张三", Type: "科技项目", Source: "专项甲", Role: "参与", Tags: []Tag{{Name: "重点"}}, ApplicationDate: "2026-01-01", AcceptanceDate: "2026-06-30", SpecificType: "旧类型", ProjectYear: 2025, HasMatching: "是", MatchingUnit: "旧配套单位", NationalFunding: "100.123456", SelfFunding: "0", TotalFunding: "100.123456"}, AsOfDate: "2026-10-29", ModuleRecords: []ModuleRecord{
			{ID: "overall-old", Kind: "funding", Date: "2026-01-01", NationalBudget: "10", NationalActual: "1"},
			{ID: "overall-new", Kind: "funding", Date: "2026-10-01", NationalBudget: "20.123456", NationalActual: "0", Version: 1},
			{ID: "overall-new", Kind: "funding", Date: "2026-10-01", NationalBudget: "25.123456", NationalActual: "0", MatchingActual: "3", Progress: "按计划推进", Reference: "调整批复", Version: 2},
			{ID: "overall-future", Kind: "funding", Date: "2026-10-30", NationalBudget: "999", NationalActual: "999"},
			{ID: "topic-1", Kind: "topic", Name: "课题一"},
			{ID: "topic-fund", Kind: "funding", TopicID: "topic-1", Date: "2026-10-28", NationalBudget: "500", NationalActual: "100", MatchingActual: "0"},
		}},
		{Project: Project{ProjectName: "项目甲"}, AsOfDate: "2026-10-29", ModuleRecords: []ModuleRecord{
			{ID: "topic-2", Kind: "topic", Name: "课题二"},
			{ID: "topic-only", Kind: "funding", TopicID: "topic-2", Date: "2026-10-01", NationalBudget: "600", NationalActual: "200"},
		}},
	}
	data, err := buildLedgerWorkbook(details)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if !reflect.DeepEqual(f.GetSheetList(), []string{"项目台账", "导出说明"}) {
		t.Fatal(f.GetSheetList())
	}
	rows, err := f.GetRows("项目台账")
	if err != nil || len(rows) != 3 {
		t.Fatalf("one row per project: %v %v", rows, err)
	}
	wantHeaders := []string{
		"项目名称", "项目类型", "项目状态", "主管部门", "项目管理专业机构", "所属专项", "WBS号", "相关编号", "本单位在项目中的角色", "项目分类",
		"牵头单位", "项目总负责人", "参与单位", "公司内牵头部门", "公司内项目负责人", "公司内其他部门", "项目简介", "智芯研究内容", "备注", "项目标签",
		"申报日期", "申报成功日期", "申报报备时间", "申报决策时间", "开始时间", "签署保密协议书时间", "建项时间", "计划中期时间", "实际中期时间", "计划结题时间", "实际结题时间", "验收时间",
		"本单位资金数据截至日期", "本单位国拨要求（万元）", "本单位纯自筹要求（万元）", "本单位国网配套要求（万元）", "本单位国拨累计使用（万元）", "本单位纯自筹累计使用（万元）", "本单位国网配套累计使用（万元）", "本单位进展说明", "本单位要求调整依据",
	}
	if !reflect.DeepEqual(rows[0], wantHeaders) {
		t.Fatalf("ledger must match the current UI fields and order:\ngot %v\nwant %v", rows[0], wantHeaders)
	}
	columns := map[string]int{}
	for i, name := range rows[0] {
		if _, duplicate := columns[name]; duplicate {
			t.Fatalf("duplicate header %s", name)
		}
		columns[name] = i + 1
	}
	cell := func(header string, row int) string {
		t.Helper()
		col, ok := columns[header]
		if !ok {
			t.Fatalf("missing column %s", header)
		}
		address, _ := excelize.CoordinatesToCellName(col, row)
		return address
	}
	for _, field := range dateExportFields {
		cell(field.Label, 2)
		if columns[field.Label] >= columns["本单位资金数据截至日期"] {
			t.Fatal("dates must precede funding")
		}
	}
	for _, field := range ledgerBasicFields {
		cell(field.Label, 2)
	}
	for header, want := range map[string]string{
		"项目名称": "=项目乙", "相关编号": "00001", "WBS号": "00002", "公司内项目负责人": "张三",
		"项目类型": "科技项目", "所属专项": "专项甲", "本单位在项目中的角色": "参与", "项目标签": "重点",
		"申报日期": "2026-01-01", "验收时间": "2026-06-30",
		"本单位国拨要求（万元）": "25.123456", "本单位国拨累计使用（万元）": "100",
		"本单位纯自筹累计使用（万元）": "", "本单位国网配套累计使用（万元）": "0", "本单位资金数据截至日期": "2026-10-29",
		"本单位进展说明": "按计划推进", "本单位要求调整依据": "调整批复",
	} {
		got, err := f.GetCellValue("项目台账", cell(header, 2))
		if err != nil || got != want {
			t.Fatalf("%s: got %q want %q (%v)", header, got, want, err)
		}
	}
	for _, header := range []string{"本单位国拨要求（万元）", "本单位国拨累计使用（万元）", "本单位国网配套累计使用（万元）"} {
		kind, err := f.GetCellType("项目台账", cell(header, 2))
		// Excel stores ordinary numeric cells with an omitted type attribute.
		if err != nil || (kind != excelize.CellTypeNumber && kind != excelize.CellTypeUnset) {
			t.Fatalf("%s must be numeric, got %v (%v)", header, kind, err)
		}
	}
	for header, want := range map[string]string{"本单位资金数据截至日期": "2026-10-29", "本单位国拨要求（万元）": "", "本单位国拨累计使用（万元）": "200"} {
		got, _ := f.GetCellValue("项目台账", cell(header, 3))
		if got != want {
			t.Fatalf("topic-only project %s: got %s want %s", header, got, want)
		}
	}
	formula, _ := f.GetCellFormula("项目台账", cell("项目名称", 2))
	if formula != "" || rows[2][0] != "项目甲" {
		t.Fatal("project order or literal text changed")
	}
	for _, header := range []string{"项目ID", "项目版本", "记录ID", "课题名称", "项目具体类型", "项目年份", "是否有国网配套", "国网配套单位", "项目整体国拨（万元）", "项目整体自筹（万元）", "项目整体总资金（万元）"} {
		if columns[header] != 0 {
			t.Fatalf("unexpected ledger column %s", header)
		}
	}
}

func TestLedgerExportAPISelectedProjectsAndValidation(t *testing.T) {
	s, token, p, _ := standardFixture(t)
	other := createProjectForTest(t, s, token, "另一项目")
	createProjectForTest(t, s, token, "未选择项目")
	request := map[string]any{"projectIds": []string{other.ID, p.ID, other.ID}, "ledger": true}
	w := call(t, s, "POST", "/api/projects/export", token, request)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "%E9%A1%B9%E7%9B%AE%E5%8F%B0%E8%B4%A6") {
		t.Fatal("missing ledger filename", w.Header())
	}
	f, err := excelize.OpenReader(bytes.NewReader(w.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, _ := f.GetRows("项目台账")
	if len(rows) != 3 || rows[1][0] != other.ProjectName || rows[2][0] != p.ProjectName {
		t.Fatal("selection, order or deduplication failed", rows)
	}
	for _, body := range []map[string]any{
		{"projectIds": []string{}, "ledger": true},
		{"projectIds": []string{"missing"}, "ledger": true},
		{"projectIds": []string{p.ID}, "ledger": true, "history": true},
		{"projectIds": []string{p.ID}, "ledger": true, "template": true},
	} {
		if result := call(t, s, "POST", "/api/projects/export", token, body); result.Code != 400 {
			t.Fatalf("invalid request accepted: %v %d", body, result.Code)
		}
	}
	if result := call(t, s, "POST", "/api/projects/export", "", request); result.Code != 401 {
		t.Fatal("ledger must require authentication")
	}
}

func TestLedgerExportRejectsInvalidMoney(t *testing.T) {
	for _, amount := range []string{"NaN", "+Inf", "金额待确认"} {
		_, err := buildLedgerWorkbook([]ProjectDetail{{Project: Project{ProjectName: "金额异常"}, AsOfDate: "2026-10-29", ModuleRecords: []ModuleRecord{{ID: "overall", Kind: "funding", Date: "2026-10-01", NationalBudget: amount}}}})
		if err == nil || !strings.Contains(err.Error(), "金额异常") {
			t.Fatalf("invalid amount %q must not silently become zero", amount)
		}
	}
}
