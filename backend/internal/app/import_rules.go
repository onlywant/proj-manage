package app

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

func addImportRules(f *excelize.File, headers []any) error {
	const sheet = "填写规则"
	if _, err := f.NewSheet(sheet); err != nil {
		return err
	}
	row := []any{"字段", "是否必填", "填写规则"}
	if err := f.SetSheetRow(sheet, "A1", &row); err != nil {
		return err
	}
	for i, value := range headers {
		name := value.(string)
		required, rule := "否", "填写原表内容；未知留空。"
		switch {
		case name == "项目名称":
			required, rule = "是", "填写完整唯一名称；文件内或与已有项目重名均阻止整批导入，不覆盖已有数据。"
		case name == "申报成功日期":
			rule = "YYYY-MM-DD，例如2026-10-08；未知留空，不用年份代替。"
		case name == "项目管理人账号":
			rule = "填写已启用的登录账号，例如liujingwen；与公司内项目负责人不同。留空后在项目详情分配。"
		case name == "项目大类":
			rule = "填写项目上层类别；原项目类型可拆分为大类和具体类型。"
		case name == "项目具体类型":
			rule = "填写具体资助计划或项目类型，可与项目大类共同筛选。"
		case name == "项目年份":
			rule = "四位整数，1900至2200；未知留空，不从申报成功日期推算年份。"
		case name == "是否有国网配套":
			rule = "是或否，未知留空；填否时我司获国网配套不可大于0。"
		case name == "项目总经费（包括外单位、万元）":
			rule = "项目总国拨＋项目总自筹；两项齐全时可留空自动计算，填写不一致会阻止导入。"
		case name == "我司总经费（万元）":
			rule = "我司获国拨＋我司纯自筹＋我司获国网配套；三项齐全时可留空自动计算，填写不一致会阻止导入。"
		case strings.Contains(name, "万元"):
			rule = "以万元为单位，非负数字，最多6位小数，不超过99999999；0表示确认无经费，空白表示未知。"
		case strings.HasSuffix(name, "实际日期") || strings.HasPrefix(name, "实际") || name == "验收时间":
			rule = "YYYY-MM-DD；已完成时填写，自动将对应节点设为已完成；结题不自动完成验收。"
		case strings.HasSuffix(name, "计划日期") || strings.HasPrefix(name, "计划"):
			rule = "YYYY-MM-DD；留空则对应节点计划待补充。每个项目均自动建立中期、结题、验收三个节点。"
		case name == "申报日期" || strings.HasSuffix(name, "时间"):
			rule = "YYYY-MM-DD；Excel日期单元格也可，无法确定具体日期时留空后补充，不填年份。"
		case name == "项目状态":
			rule = "仅作预检提示，不覆盖自动状态；中止文本需另行维护原因和审计，不能直接导入。"
		case name == "项目记录":
			rule = "保留在备注，不凭空推算跟进发生日期。"
		case name == "技术方向（标签）":
			rule = "可用逗号、分号分隔多个标签；空白、否及斜杠不生成标签。"
		case name == "项目编号":
			rule = "填写政府或合同中的外部项目编号；系统内部标识不需要用户填写。"
		}
		row = []any{name, required, rule}
		if err := f.SetSheetRow(sheet, fmt.Sprintf("A%d", i+2), &row); err != nil {
			return err
		}
	}
	if err := f.SetColWidth(sheet, "A", "A", 36); err != nil {
		return err
	}
	if err := f.SetColWidth(sheet, "B", "B", 12); err != nil {
		return err
	}
	return f.SetColWidth(sheet, "C", "C", 100)
}
