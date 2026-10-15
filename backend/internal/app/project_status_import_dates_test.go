package app

import (
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestLedgerImportWithMissingStatusDoesNotInferFromDates(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	f := excelize.NewFile()
	defer f.Close()
	f.SetSheetRow("Sheet1", "A1", &[]any{"项目名称", "项目状态", "申报成功日期", "启动时间", "实际结题时间", "验收时间"})
	f.SetSheetRow("Sheet1", "A2", &[]any{"缺少状态的历史项目", "", "2024-01-01", "2024-02-01", "2025-01-01", "2025-02-01"})
	rows := previewWorkbook(t, s, token, f)
	assertImportRows(t, rows)
	if len(rows) != 1 || rows[0].Project.ProjectStatus != "申报中" || len(rows[0].Warnings) == 0 {
		t.Fatalf("missing status was inferred from dates or lacked confirmation warning: %+v", rows)
	}
}
