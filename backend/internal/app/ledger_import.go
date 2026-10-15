package app

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

// Spreadsheet adapters only translate input into the current model.
// A ledger workbook uses its first worksheet; auxiliary worksheets are never read.
type ledgerImportCheck struct {
	Sheet            string
	Warnings, Errors []string
}

func ledgerImportFields() []exportField {
	fields := append(append([]exportField{}, basicExportFields...), dateExportFields...)
	return append(fields, exportField{"serialNo", "序号"}, exportField{"chokePoint", "是否属于卡脖子"}, exportField{"broadImpact", "是否属于点大面广"})
}

func cleanLedgerCell(v string) string {
	v = strings.TrimSpace(v)
	if v == "/" || v == "-" || v == "—" {
		return ""
	}
	return v
}

func ledgerImportDate(raw string) (string, bool) {
	if raw == "" {
		return "", true
	}
	for _, layout := range []string{"2006-01-02", "2006-1-2", "2006/1/2", "2006.1.2", "2006年1月2日", "1/2/06"} {
		if d, err := time.Parse(layout, raw); err == nil {
			return d.Format("2006-01-02"), true
		}
	}
	if n, err := strconv.ParseFloat(raw, 64); err == nil && n >= 20000 && n <= 100000 {
		if d, err := excelize.ExcelDateToTime(n, false); err == nil {
			return d.Format("2006-01-02"), true
		}
	}
	return "", false
}

func prepareLedgerWorkbook(input *excelize.File) (*excelize.File, map[int]ledgerImportCheck, error) {
	sheets := input.GetSheetList()
	if len(sheets) == 0 {
		return input, nil, nil
	}
	first := sheets[0]
	// Current module collection templates retain their explicitly named sheets.
	if importFields(first) != nil && first != "项目台账" {
		return input, nil, nil
	}
	rows, err := input.GetRows(first, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, nil, err
	}
	if len(rows) < 2 {
		return nil, nil, fmt.Errorf("第一个工作表没有项目数据")
	}
	headers := map[string]int{}
	for i, h := range rows[0] {
		headers[strings.ReplaceAll(strings.TrimSpace(h), "\n", "")] = i
	}
	if _, ok := headers["项目名称"]; !ok {
		return nil, nil, fmt.Errorf("第一个工作表缺少台账表头：项目名称")
	}
	aliases := map[string][]string{
		"项目类型": {"项目大类"}, "本单位角色": {"本单位在项目中的角色", "承担角色"},
		"公司内牵头部门": {"承担部门"}, "公司内其他部门": {"内部支撑部门"}, "公司内项目负责人": {"项目负责人"},
		"相关编号": {"项目编号"}, "开始时间": {"启动时间"},
		"计划中期时间": {"中期计划日期"}, "实际中期时间": {"中期实际日期"},
		"计划结题时间": {"结题计划日期", "完成时间"}, "实际结题时间": {"结题实际日期"}, "验收时间": {"验收实际日期"},
		"项目整体国拨（万元）": {"项目总国拨（万元）"}, "项目整体自筹（万元）": {"项目总自筹（万元）"},
		"项目整体总资金（万元）": {"项目总经费（包括外单位、万元）", "项目总经费（万元）（包括外单位）"},
		"标签":          {"技术方向（标签）", "技术方向"},
		"国拨要求（万元）":    {"我司获国拨（万元）", "我司获资助经费（万元）"},
		"纯自筹要求（万元）":   {"我司纯自筹（万元）", "我司自筹经费（万元）"},
		"国网配套要求（万元）":  {"我司获国网配套（万元）"},
	}
	fields := ledgerImportFields()
	basic, funds := [][]any{}, [][]any{}
	checks := map[int]ledgerImportCheck{}
	seen := map[string]int{}
	for i, row := range rows[1:] {
		rowNumber := i + 2
		get := func(label string) string {
			for _, h := range append([]string{label}, aliases[label]...) {
				if col, ok := headers[h]; ok && col < len(row) {
					return cleanLedgerCell(row[col])
				}
			}
			return ""
		}
		check := ledgerImportCheck{Sheet: first}
		name := get("项目名称")
		if name == "" {
			// Ignore formatting, totals and annotations without a project name.
			basic = append(basic, []any{})
			funds = append(funds, []any{})
			continue
		}
		values := map[string]string{}
		for _, f := range fields {
			values[f.Key] = get(f.Label)
		}
		notes := []string{values["notes"]}
		preserve := func(label, raw, reason string) {
			if raw != "" {
				notes = append(notes, "【原表"+label+"】"+raw)
				check.Warnings = append(check.Warnings, reason)
			}
		}
		if prev, ok := seen[name]; ok {
			check.Errors = append(check.Errors, fmt.Sprintf("项目名称与第%d行重复，请区分项目名称后重新上传", prev))
		} else {
			seen[name] = rowNumber
		}
		for _, f := range dateExportFields {
			raw := values[f.Key]
			date, ok := ledgerImportDate(raw)
			if !ok {
				check.Errors = append(check.Errors, f.Label+"日期格式不完整或无效："+raw)
			}
			values[f.Key] = date
			if date != "" && !strings.HasPrefix(f.Key, "planned") && date > todayBusiness() {
				check.Errors = append(check.Errors, f.Label+"晚于今天："+date)
			}
		}
		amount := func(label, raw string) string {
			raw = strings.ReplaceAll(strings.ReplaceAll(raw, ",", ""), "，", "")
			if raw == "无" {
				return "0"
			}
			if raw == "" {
				return ""
			}
			d, err := decimal.NewFromString(raw)
			if err != nil || d.IsNegative() || d.Exponent() < -6 || d.GreaterThan(decimal.NewFromInt(999999999999999)) {
				check.Errors = append(check.Errors, label+"金额格式错误："+raw)
				return ""
			}
			return d.String()
		}
		for _, key := range []string{"nationalFunding", "selfFunding", "totalFunding"} {
			values[key] = amount(key, values[key])
		}
		if values["totalFunding"] == "" && values["nationalFunding"] != "" && values["selfFunding"] != "" {
			a, _ := decimal.NewFromString(values["nationalFunding"])
			b, _ := decimal.NewFromString(values["selfFunding"])
			values["totalFunding"] = a.Add(b).String()
		}
		status := values["projectStatus"]
		switch {
		case strings.HasPrefix(status, "在研"):
			values["projectStatus"] = "执行中"
		case strings.HasPrefix(status, "结题"):
			values["projectStatus"] = "已结题"
		case strings.HasPrefix(status, "待建项"), status == "任务书编制":
			values["projectStatus"] = "执行中"
		case status == "申报失败，已终止":
			values["projectStatus"] = "申报失败"
		case status == "申报成功，待确认是否执行":
			values["projectStatus"] = "申报成功"
		case status == "验收中":
			values["projectStatus"] = "已结题"
		case status == "已验收，待评价":
			values["projectStatus"] = "已验收"
		case status == "":
			values["projectStatus"] = "申报中"
			check.Warnings = append(check.Warnings, "原表未提供项目状态，默认申报中，请人工确认")
		}
		if status != "" && status != values["projectStatus"] {
			preserve("项目状态", status, "原表状态已映射为"+values["projectStatus"]+"，原文保留于备注")
		}
		if v := get("项目记录"); v != "" {
			preserve("项目记录，发生日期未提供", v, "项目记录保留于备注")
		}
		for _, key := range []string{"hasMatching", "chokePoint", "broadImpact"} {
			if values[key] == "有" {
				values[key] = "是"
			}
			if values[key] == "无" {
				values[key] = "否"
			}
		}
		values["notes"] = strings.TrimSpace(strings.Join(notes, "\n"))
		b := []any{}
		for _, f := range fields {
			b = append(b, values[f.Key])
		}
		basic = append(basic, b)
		fundValues := map[string]string{}
		hasFunding := false
		for _, label := range []string{"国拨要求（万元）", "纯自筹要求（万元）", "国网配套要求（万元）"} {
			raw := get(label)
			if raw != "" {
				hasFunding = true
			}
			fundValues[label] = amount(label, raw)
		}
		if hasFunding {
			fundValues["数据截至日期"] = todayBusiness()
			fundValues["调整依据引用"] = "原表：" + first + fmt.Sprintf("，第%d行；日期为导入确认日期，未提供原预算生效日期", rowNumber)
			f := []any{name, "本单位总体"}
			for _, field := range fundingFields {
				f = append(f, fundValues[field.Label])
			}
			funds = append(funds, f)
		} else {
			funds = append(funds, []any{})
		}
		checks[rowNumber] = check
	}
	book := excelize.NewFile()
	if err = addWorkbookSheet(book, "项目台账", fieldHeaders(fields), basic); err == nil {
		err = addWorkbookSheet(book, "资金要求与使用", append([]any{"项目名称", "课题名称"}, fieldHeaders(fundingFields)...), funds)
	}
	if err != nil {
		book.Close()
		return nil, nil, err
	}
	return book, checks, nil
}
