package app

import (
	"database/sql"
	"strings"
)

func baselineHeaders() []any {
	return []any{"序号", "项目分类", "项目类型", "主管部门", "所属专项", "项目名称", "WBS号", "申报日期", "申报成功日期", "项目总国拨（万元）", "项目总自筹（万元）", "我司获国拨（万元）", "我司纯自筹（万元）", "我司获国网配套（万元）", "是否有国网配套", "国网配套单位", "牵头单位", "项目总负责人", "参与单位", "公司内牵头部门", "公司内其他部门", "公司内项目负责人", "申报报备时间", "申报决策时间", "签署保密协议书时间", "建项时间", "启动时间", "计划中期时间", "实际中期时间", "计划结题时间", "实际结题时间", "验收时间", "项目状态", "项目记录", "本单位在项目中的角色", "相关编号", "备注", "项目简介", "智芯研究内容", "项目管理专业机构", "是否属于卡脖子", "是否属于点大面广", "技术方向（标签）"}
}
func importProjectTags(tx *sql.Tx, p Project, operator, now string) error {
	for _, tag := range p.Tags {
		if !tagText(tag.Name) {
			continue
		}
		id, err := upsertImportTag(tx, tag.Category, strings.TrimSpace(tag.Name), operator, now)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO project_tags VALUES(?,?,?,?)", p.ProjectName, id, operator, now); err != nil {
			return err
		}
	}
	for _, v := range []struct{ category, flag string }{{"卡脖子", p.ChokePoint}, {"点大面广", p.BroadImpact}} {
		if v.flag != "是" {
			continue
		}
		id, err := upsertImportTag(tx, v.category, v.category, operator, now)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT OR IGNORE INTO project_tags VALUES(?,?,?,?)", p.ProjectName, id, operator, now); err != nil {
			return err
		}
	}
	return nil
}
