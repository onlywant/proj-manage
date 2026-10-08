package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/xuri/excelize/v2"
)

var exportLabels = map[string]string{
	"FundingSource":          "经费来源",
	"ProjectClassification":  "项目分类",
	"WBS":                    "WBS号",
	"ApplicationDate":        "申报日期",
	"AcceptanceDate":         "验收时间",
	"ProjectStatus":          "项目状态",
	"LeadUnit":               "牵头单位",
	"PrincipalInvestigator":  "项目总负责人",
	"TopicLeadUnit":          "课题牵头单位",
	"TopicLeader":            "课题负责人",
	"UndertakingCompany":     "承担公司",
	"TechnicalDirection":     "技术方向",
	"Introduction":           "项目简介",
	"ResearchContent":        "智芯研究内容",
	"ManagementAgency":       "项目管理专业机构",
	"NationalFunding":        "项目总国拨（万元）",
	"SelfFunding":            "项目总自筹（万元）",
	"MatchingFunding":        "项目国网配套（万元）",
	"CompanyNationalFunding": "我司获国拨（万元）",
	"CompanySelfFunding":     "我司纯自筹（万元）",
	"CompanyMatchingFunding": "我司获国网配套（万元）",
	"HasMatching":            "是否有国网配套",
	"HealthStatus":           "人工健康状态",
	"HealthReason":           "健康状态说明",
	"ProjectName":            "项目名称", "ProjectNo": "项目编号", "Region": "省份 / 区域", "Source": "所属专项 / 数据来源", "Type": "项目类型", "SpecificType": "具体类型", "ProjectYear": "项目年份", "ResponsibleDepartment": "主责部门", "Owner": "公司内项目负责人", "LeadParticipatingUnits": "参与单位", "TotalFunding": "项目总经费（万元）", "CompanyTotalFunding": "我司总经费（万元）", "PlannedStartDate": "计划开始日期", "PlannedEndDate": "计划结束日期", "SuccessDate": "申报成功日期", "Role": "承担角色", "InternalSupportDepartment": "内部支撑部门", "ExternalSupportDepartment": "外部支撑部门", "SupervisingUnit": "主管部门", "Archived": "已归档", "CreatedBy": "创建人", "CreatedAt": "创建时间", "UpdatedBy": "更新人", "UpdatedAt": "更新时间", "Version": "版本号",
	"ID": "记录编号", "Name": "里程碑名称", "PlannedDate": "计划日期", "ActualCompletionDate": "实际完成日期", "Status": "状态", "SortOrder": "排序号", "WeightBasisPoints": "权重", "Description": "说明", "MilestoneID": "关联里程碑", "TargetDate": "目标日期", "MetricCode": "指标", "OutcomeCategory": "成果类别", "TargetValue": "目标值", "TargetMode": "目标模式", "Comparison": "比较方式", "CalculationStrategy": "计算策略", "OccurredDate": "发生日期", "Value": "实际值", "Reference": "凭证或引用", "RecordedAt": "记录时间", "Stage": "项目阶段", "RiskLevel": "风险等级", "NeedsAttention": "需要关注", "CurrentSituation": "当前情况", "RiskDescription": "风险说明", "ActionTaken": "已采取动作", "ActionResult": "动作结果", "NextPlan": "下一步计划", "RequiredValue": "要求值", "ActualValue": "实际值", "Difference": "差额（实际−要求）", "CompletionRate": "完成率", "Met": "是否达标",
}
var exportZone = time.FixedZone("Asia/Shanghai", 8*3600)

func exportValue(field string, value reflect.Value, funding bool, milestones map[int64]string) any {
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			if field == "MilestoneID" {
				return "未关联"
			}
			return "未设置"
		}
		value = value.Elem()
	}
	if field == "MilestoneID" {
		return fmt.Sprintf("%s（编号：%d）", milestones[value.Int()], value.Int())
	}
	if field == "TotalFunding" || field == "CompanyTotalFunding" {
		return value.String()
	}
	if field == "WeightBasisPoints" {
		return fmt.Sprintf("%.2f%%", float64(value.Int())/100)
	}
	if field == "CompletionRate" {
		return fmt.Sprintf("%.2f%%", value.Float()*100)
	}
	if funding && (field == "Value" || field == "TargetValue" || field == "ActualValue" || field == "RequiredValue" || field == "Difference") {
		return fmt.Sprintf("%s 万元", decimalText(value.Float()))
	}
	if value.Kind() == reflect.Bool {
		if value.Bool() {
			return "是"
		}
		return "否"
	}
	if value.Kind() == reflect.String {
		raw := value.String()
		if field == "FundingSource" {
			return map[string]string{"national": "国拨", "self": "自筹", "matching": "国网配套"}[raw]
		}
		if raw == "" {
			return "未填写"
		}
		if field == "CreatedAt" || field == "UpdatedAt" || field == "RecordedAt" {
			if t, e := time.Parse(time.RFC3339Nano, raw); e == nil {
				return t.In(exportZone).Format("2006-01-02 15:04:05")
			}
		}
		translations := map[string]map[string]string{"MetricCode": {"funding": "经费（万元）", "outcome": "成果（项）"}, "TargetMode": {"period": "区间增量", "cumulative": "累计目标"}, "Comparison": {"gte": "大于等于", "lte": "小于等于", "eq": "等于"}, "CalculationStrategy": {"SUM_PERIOD_TARGETS": "区间目标求和", "LATEST_CUMULATIVE_TARGET": "最新累计目标"}}
		if label := translations[field][raw]; label != "" {
			return label
		}
		return raw
	}
	return value.Interface()
}
func exportRecordBlocks(records any, milestones map[int64]string) string {
	list := reflect.ValueOf(records)
	blocks := []string{}
	for i := 0; i < list.Len(); i++ {
		item := list.Index(i)
		metric := item.FieldByName("MetricCode")
		funding := metric.IsValid() && metric.String() == "funding"
		lines := []string{fmt.Sprintf("【第%d条】", i+1)}
		for j := 0; j < item.NumField(); j++ {
			field := item.Type().Field(j).Name
			if field == "ProjectName" {
				continue
			}
			lines = append(lines, fmt.Sprintf("%s：%v", exportLabels[field], exportValue(field, item.Field(j), funding, milestones)))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	if len(blocks) == 0 {
		return "暂无记录"
	}
	return strings.Join(blocks, "\n\n")
}
func exportQuery[T any](tx *sql.Tx, columns, table, order, name string, date string, scan func(scanner) (T, error)) ([]T, error) {
	rows, err := tx.Query("SELECT "+columns+" FROM "+table+" WHERE project_name=? AND project_success_date=? ORDER BY "+order, name, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []T{}
	for rows.Next() {
		v, e := scan(rows)
		if e != nil {
			return nil, e
		}
		result = append(result, v)
	}
	return result, rows.Err()
}
func exportDetail(tx *sql.Tx, name, asOf string, date string) (ProjectDetail, error) {
	d := ProjectDetail{AsOfDate: asOf}
	var err error
	d.Project, err = scanProject(tx.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_name=? AND success_date=?", name, date))
	if err != nil {
		return d, err
	}
	d.Milestones, err = exportQuery(tx, milestoneCols, "project_milestones", "planned_date,sort_order,id", name, date, scanMilestone)
	if err != nil {
		return d, err
	}
	d.Requirements, err = exportQuery(tx, requirementCols, "project_requirements", "target_date,id", name, date, scanRequirement)
	if err != nil {
		return d, err
	}
	d.Actuals, err = exportQuery(tx, actualCols, "project_actuals", "occurred_date,id", name, date, scanActual)
	if err != nil {
		return d, err
	}
	d.Statuses, err = exportQuery(tx, statusCols, "project_status_records", "recorded_at,id", name, date, scanStatus)
	if err != nil {
		return d, err
	}
	d.Evaluation = calculateRecords(d.Requirements, d.Actuals, asOf)
	return d, nil
}
func exportRow(d ProjectDetail) []any {
	row := []any{}
	p := reflect.ValueOf(d.Project)
	for i := 0; i < p.NumField(); i++ {
		row = append(row, exportValue(p.Type().Field(i).Name, p.Field(i), false, nil))
	}
	stage, risk, attention := d.Project.ProjectStatus, "未设置", "未设置"
	if stage == "" {
		stage = "未设置"
	}
	for _, v := range d.Statuses {
		if len(v.RecordedAt) >= 10 && v.RecordedAt[:10] <= d.AsOfDate {
			stage = v.Stage
			risk = v.RiskLevel
			attention = fmt.Sprint(exportValue("NeedsAttention", reflect.ValueOf(v.NeedsAttention), false, nil))
		}
	}
	progress := "未设置"
	if d.Project.PlannedStartDate != "" && d.Project.PlannedEndDate > d.Project.PlannedStartDate {
		a, _ := time.Parse("2006-01-02", d.Project.PlannedStartDate)
		b, _ := time.Parse("2006-01-02", d.Project.PlannedEndDate)
		c, _ := time.Parse("2006-01-02", d.AsOfDate)
		rate := max(0., min(1., c.Sub(a).Hours()/b.Sub(a).Hours()))
		progress = fmt.Sprintf("%.2f%%", rate*100)
	}
	names := map[int64]string{}
	for _, m := range d.Milestones {
		names[m.ID] = m.Name
	}
	for _, funding := range fundingSummary(d.Project, d.Actuals, d.AsOfDate) {
		rate := "不适用"
		if funding.Rate != nil {
			rate = fmt.Sprintf("%.2f%%", *funding.Rate*100)
		}
		row = append(row, funding.Actual, funding.Remaining, rate)
	}
	health := assessHealth(d.Project, d.Milestones, d.Statuses, d.Evaluation, d.AsOfDate, d.Actuals)
	return append(row, health.Status, strings.Join(health.Reasons, "；"), stage, risk, attention, progress, d.AsOfDate, len(d.Statuses), exportRecordBlocks(d.Milestones, names), exportRecordBlocks(d.Requirements, names), exportRecordBlocks(d.Actuals, names), exportRecordBlocks(d.Evaluation, names), exportRecordBlocks(d.Statuses, names))
}
func buildProjectWorkbook(details []ProjectDetail) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "项目台账"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	headers := []any{}
	t := reflect.TypeOf(Project{})
	for i := 0; i < t.NumField(); i++ {
		headers = append(headers, exportLabels[t.Field(i).Name])
	}
	for _, label := range []string{"国拨", "自筹", "国网配套"} {
		headers = append(headers, "我司"+label+"累计执行（万元）", "我司"+label+"剩余（万元）", "我司"+label+"执行率")
	}
	headers = append(headers, "健康状态", "异常原因", "当前阶段", "当前风险", "需要关注", "时间进度", "统计日期", "动态条数", "全部里程碑", "全部目标要求", "全部实际执行", "指标评价", "全部项目动态")
	rows := [][]any{headers}
	for _, d := range details {
		rows = append(rows, exportRow(d))
	}
	for i, row := range rows {
		for j, value := range row {
			if str, ok := value.(string); ok && len(utf16.Encode([]rune(str))) > 32767 {
				return nil, fmt.Errorf("项目“%s”的“%v”超过 Excel 单元格 32767 字符限制，无法完整导出；请取消勾选该项目后重试", details[i-1].Project.ProjectName, headers[j])
			}
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			return nil, err
		}
	}
	end, _ := excelize.CoordinatesToCellName(len(headers), len(rows))
	last, _ := excelize.ColumnNumberToName(len(headers))
	body, err := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	if err != nil {
		return nil, err
	}
	if err = f.SetCellStyle(sheet, "A1", end, body); err != nil {
		return nil, err
	}
	head, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Color: "FFFFFF"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"176E65"}, Pattern: 1}, Alignment: &excelize.Alignment{WrapText: true, Vertical: "center"}})
	if err != nil {
		return nil, err
	}
	if err = f.SetCellStyle(sheet, "A1", last+"1", head); err != nil {
		return nil, err
	}
	money, err := f.NewStyle(&excelize.Style{NumFmt: 4, Alignment: &excelize.Alignment{Vertical: "top"}})
	if err != nil {
		return nil, err
	}
	if len(details) > 0 {
		if err = f.SetCellStyle(sheet, "K2", fmt.Sprintf("L%d", len(rows)), money); err != nil {
			return nil, err
		}
	}
	if err = f.SetColWidth(sheet, "A", last, 20); err != nil {
		return nil, err
	}
	if err = f.SetColWidth(sheet, "AF", last, 65); err != nil {
		return nil, err
	}
	if err = f.SetPanes(sheet, &excelize.Panes{Freeze: true, XSplit: 1, YSplit: 1, TopLeftCell: "B2", ActivePane: "bottomRight"}); err != nil {
		return nil, err
	}
	if err = f.AutoFilter(sheet, "A1:"+end, nil); err != nil {
		return nil, err
	}
	buffer, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
func (s *Server) exportProjects(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	var input struct {
		Projects []ProjectIdentity `json:"projects"`
		AsOfDate string            `json:"asOfDate"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if decode(r, &input) != nil || len(input.Projects) == 0 {
		badRequest(w, "请选择需要导出的项目")
		return
	}
	if input.AsOfDate == "" {
		input.AsOfDate = time.Now().In(exportZone).Format("2006-01-02")
	}
	if !validDate(input.AsOfDate, true) {
		badRequest(w, "统计日期格式必须为 YYYY-MM-DD")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	details := []ProjectDetail{}
	seen := map[ProjectIdentity]bool{}
	for _, key := range input.Projects {
		name := key.ProjectName
		if !validSuccessDate(key.SuccessDate) {
			badRequest(w, "导出必须提供项目名称和申报成功日期")
			return
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		d, e := exportDetail(tx, name, input.AsOfDate, key.SuccessDate)
		if e == sql.ErrNoRows {
			badRequest(w, "项目“"+name+"”已删除或重命名，请刷新台账后重新选择")
			return
		}
		if e != nil {
			internal(w, e)
			return
		}
		details = append(details, d)
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	data, err := buildProjectWorkbook(details)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	filename := "项目台账_" + time.Now().In(exportZone).Format("20060102_150405") + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=projects.xlsx; filename*=UTF-8''"+url.PathEscape(filename))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}
