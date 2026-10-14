package app

import (
	"fmt"
	"github.com/xuri/excelize/v2"
	"unicode/utf16"
)

func exportDetailSheets(f *excelize.File, details []ProjectDetail) error {
	for _, spec := range []struct {
		kind, name string
		headers    []any
	}{
		{"topic", "本单位课题", []any{"课题名称", "课题编号"}},
		{"funding", "资金要求与进度", []any{"范围", "截至日期", "国拨要求（万元）", "纯自筹要求（万元）", "国网配套要求（万元）", "国拨累计使用（万元）", "纯自筹累计使用（万元）", "国网配套累计使用（万元）", "进展说明"}},
		{"outcome", "成果要求与进度", []any{"类别", "要求内容", "完成期限", "完成进度", "完成百分比", "截至日期", "证明材料引用", "原有要求ID"}},
	} {
		if _, err := f.NewSheet(spec.name); err != nil {
			return err
		}
		header := append([]any{"项目ID", "项目名称", "课题ID", "课题名称", "记录ID", "版本", "操作人", "操作时间"}, spec.headers...)
		rows := [][]any{header}
		for _, d := range details {
			if spec.kind == "funding" {
				if total, ok := topicFundingTotal(d.DetailRecords, d.AsOfDate); ok {
					rows = append(rows, []any{d.Project.ID, d.Project.ProjectName, "", "", "", "", "", "", "本单位总体（各课题自动汇总）", total.Date, total.NationalBudget, total.SelfBudget, total.MatchingBudget, total.NationalActual, total.SelfActual, total.MatchingActual, total.Progress})
				}
			}
			names := map[string]string{}
			versions := map[string]int64{}
			for _, v := range d.DetailRecords {
				if v.Kind == "topic" && v.Version > versions[v.ID] {
					names[v.ID] = v.Name
					versions[v.ID] = v.Version
				}
			}
			for _, v := range d.DetailRecords {
				if v.Kind != spec.kind {
					continue
				}
				row := []any{d.Project.ID, d.Project.ProjectName, v.TopicID, names[v.TopicID], v.ID, v.Version, v.UpdatedBy, v.UpdatedAt}
				switch v.Kind {
				case "topic":
					row[2] = v.ID
					row[3] = v.Name
					row = append(row, v.Name, v.Number)
				case "funding":
					scope := "原有总体历史（不参与课题汇总）"
					if v.TopicID != "" {
						scope = "课题"
					}
					row = append(row, scope, v.Date, v.NationalBudget, v.SelfBudget, v.MatchingBudget, v.NationalActual, v.SelfActual, v.MatchingActual, v.Progress)
				case "outcome":
					row = append(row, v.Category, v.Requirement, v.Deadline, v.Progress, v.ProgressPercent, v.Date, v.Reference, v.LegacyRequirementID)
				}
				rows = append(rows, row)
			}
		}
		for i, row := range rows {
			for _, v := range row {
				if text, ok := v.(string); ok && len(utf16.Encode([]rune(text))) > 32767 {
					return fmt.Errorf("%s第%d行文字超过Excel限制，无法完整导出", spec.name, i+1)
				}
			}
			if err := f.SetSheetRow(spec.name, fmt.Sprintf("A%d", i+1), &row); err != nil {
				return err
			}
		}
		last, _ := excelize.ColumnNumberToName(len(header))
		end := fmt.Sprintf("%s%d", last, len(rows))
		style, err := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
		if err != nil {
			return err
		}
		if err = f.SetCellStyle(spec.name, "A1", end, style); err != nil {
			return err
		}
		if err = f.SetColWidth(spec.name, "A", last, 24); err != nil {
			return err
		}
		if err = f.SetPanes(spec.name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
			return err
		}
		if err = f.AutoFilter(spec.name, "A1:"+end, nil); err != nil {
			return err
		}
	}
	return nil
}
