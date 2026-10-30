package app

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/xuri/excelize/v2"
)

// Match the current basic information page, using the API's JSON field names.
// Keep this independent of the legacy import/detail-export schema.
var ledgerBasicFields = []exportField{
	{"projectName", "项目名称"}, {"type", "项目类型"}, {"projectStatus", "项目状态"},
	{"supervisingUnit", "主管部门"}, {"managementAgency", "项目管理专业机构"},
	{"source", "所属专项"}, {"wbs", "WBS号"}, {"projectNo", "相关编号"},
	{"role", "本单位在项目中的角色"}, {"projectClassification", "项目分类"},
	{"leadUnit", "牵头单位"}, {"principalInvestigator", "项目总负责人"},
	{"leadParticipatingUnits", "参与单位"}, {"responsibleDepartment", "公司内牵头部门"},
	{"owner", "公司内项目负责人"}, {"internalSupportDepartment", "公司内其他部门"},
	{"introduction", "项目简介"}, {"researchContent", "智芯研究内容"}, {"notes", "备注"},
	{"tags", "项目标签"},
}

var ledgerFundingFields = []exportField{
	{"date", "本单位资金数据截至日期"},
	{"nationalBudget", "本单位国拨要求（万元）"}, {"selfBudget", "本单位纯自筹要求（万元）"}, {"matchingBudget", "本单位国网配套要求（万元）"},
	{"nationalActual", "本单位国拨累计使用（万元）"}, {"selfActual", "本单位纯自筹累计使用（万元）"}, {"matchingActual", "本单位国网配套累计使用（万元）"},
	{"progress", "本单位进展说明"}, {"reference", "本单位要求调整依据"},
}

// Ledger exports keep a fixed schema and one row per project.
func buildLedgerWorkbook(details []ProjectDetail) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	headers := append(fieldHeaders(ledgerBasicFields), fieldHeaders(dateExportFields)...)
	headers = append(headers, fieldHeaders(ledgerFundingFields)...)
	rows := [][]any{}
	for _, detail := range details {
		row := append(exportCells(detail.Project, ledgerBasicFields), exportCells(detail.Project, dateExportFields)...)
		overall := overallFunding(detail.ModuleRecords, detail.AsOfDate)
		money, err := ledgerNumericCells(overall, ledgerFundingFields)
		if err != nil {
			return nil, fmt.Errorf("%s：%w", detail.Project.ProjectName, err)
		}
		rows = append(rows, append(row, money...))
	}
	if err := addWorkbookSheet(f, "项目台账", headers, rows); err != nil {
		return nil, err
	}
	asOf := ""
	if len(details) > 0 {
		asOf = details[0].AsOfDate
	}
	if err := addWorkbookSheet(f, "导出说明", []any{"事项", "内容"}, [][]any{
		{"导出范围", "仅所选项目，每行一个项目，按首页当前排序排列"},
		{"导出项目数量", len(details)},
		{"生成时间", time.Now().In(exportZone).Format("2006-01-02 15:04:05")},
		{"取数截至日期", asOf},
		{"字段范围", "按当前系统维护的基本信息、支持的业务时间信息、本单位总体资金列示；不含旧版专有字段，字段不随筛选条件改变"},
		{"资金口径", "单位：万元。本单位资金要求单独维护，累计使用自动汇总各课题"},
		{"资金快照", "按取数截至日期汇总各课题最新累计使用；同课题不同期不相加。资金数据截至日期为汇总取数日期，资金要求取该日期内最新维护值"},
		{"未知数据", "空白表示未知，数值0表示确认无金额；没有课题或某类金额有课题未填写时，该类累计使用留空"},
		{"资料口径", "基本资料及业务时间采用当前维护值，不构成全项目历史还原"},
	}); err != nil {
		return nil, err
	}
	buffer, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func ledgerNumericCells(value any, fields []exportField) ([]any, error) {
	cells := exportCells(value, fields)
	for i, field := range fields {
		switch field.Key {
		case "nationalBudget", "selfBudget", "matchingBudget", "nationalActual", "selfActual", "matchingActual":
			if cells[i] == "" {
				continue
			}
			number, err := strconv.ParseFloat(fmt.Sprint(cells[i]), 64)
			if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
				return nil, fmt.Errorf("%s不是有效金额，请核对后导出", field.Label)
			}
			cells[i] = number
		}
	}
	return cells, nil
}
