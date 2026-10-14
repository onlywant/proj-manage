package app

import (
	"testing"
)

func TestImportUsesSuccessDateNotProjectYear(t *testing.T) {
	rows := [][]string{{"项目名称", "项目总经费（包括外单位、万元）", "我司获国拨（万元）", "我司纯自筹（万元）", "我司获国网配套（万元）", "申报成功日期", "项目年份"}, {"重复名称", "1", "1", "0", "0", "2024-01-01", "2026"}, {"重复名称", "1", "1", "0", "0", "2025-01-01", "2026"}}
	parsed, err := parseLedgerRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed[1].Errors) == 0 {
		t.Fatal("duplicate name must fail regardless of date")
	}
	rows = append(rows, []string{"重复名称", "1", "1", "0", "0", "2024-01-01", "2023"})
	parsed, err = parseLedgerRows(rows)
	if err != nil || len(parsed[2].Errors) == 0 {
		t.Fatal("year wrongly used as identity")
	}
	rows[3][5] = ""
	parsed, _ = parseLedgerRows(rows)
	if parsed[2].Project.SuccessDate != "" {
		t.Fatal("empty success date must be preserved", parsed[2])
	}
}
