package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/xuri/excelize/v2"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf16"
)

var exportZone = time.FixedZone("Asia/Shanghai", 8*3600)

type exportField struct{ Key, Label string }

var basicExportFields = []exportField{
	{"projectName", "项目名称"}, {"projectStatus", "项目状态"}, {"projectClassification", "项目分类"}, {"type", "项目类型"}, {"specificType", "项目具体类型"}, {"projectYear", "项目年份"}, {"source", "所属专项"}, {"supervisingUnit", "主管部门"}, {"managementAgency", "项目管理专业机构"}, {"wbs", "WBS号"}, {"projectNo", "相关编号"}, {"role", "本单位角色"}, {"leadUnit", "牵头单位"}, {"principalInvestigator", "项目总负责人"}, {"leadParticipatingUnits", "参与单位"}, {"responsibleDepartment", "公司内牵头部门"}, {"owner", "公司内项目负责人"}, {"internalSupportDepartment", "公司内其他部门"}, {"introduction", "项目简介"}, {"researchContent", "智芯研究内容"}, {"notes", "备注"}, {"nationalFunding", "项目整体国拨（万元）"}, {"selfFunding", "项目整体自筹（万元）"}, {"totalFunding", "项目整体总资金（万元）"}, {"hasMatching", "是否有国网配套"}, {"matchingUnit", "国网配套单位"}, {"tags", "标签"},
}
var dateExportFields = []exportField{{"applicationDate", "申报日期"}, {"successDate", "申报成功日期"}, {"reportingDate", "申报报备时间"}, {"decisionDate", "申报决策时间"}, {"startDate", "开始时间"}, {"confidentialityDate", "签署保密协议书时间"}, {"establishmentDate", "建项时间"}, {"plannedMidtermDate", "计划中期时间"}, {"actualMidtermDate", "实际中期时间"}, {"plannedEndDate", "计划结题时间"}, {"actualEndDate", "实际结题时间"}, {"acceptanceDate", "验收时间"}}
var topicFields = []exportField{{"name", "课题名称"}, {"number", "课题编号"}}
var fundingFields = []exportField{{"date", "数据截至日期"}, {"nationalBudget", "国拨要求（万元）"}, {"selfBudget", "纯自筹要求（万元）"}, {"matchingBudget", "国网配套要求（万元）"}, {"nationalActual", "国拨累计使用（万元）"}, {"selfActual", "纯自筹累计使用（万元）"}, {"matchingActual", "国网配套累计使用（万元）"}, {"progress", "进展说明"}, {"reference", "调整依据引用"}}
var outcomeFields = []exportField{{"category", "成果类别"}, {"requirement", "要求内容"}, {"deadline", "完成期限"}, {"progress", "完成进度"}, {"progressPercent", "完成百分比"}, {"date", "数据截至日期"}, {"reference", "证明材料引用"}}
var issueFields = []exportField{{"description", "问题描述"}, {"raisedDate", "提出日期"}, {"impact", "影响"}, {"owner", "责任人"}, {"plannedResolveDate", "计划解决日期"}, {"measures", "解决措施"}, {"status", "问题状态"}, {"actualResolveDate", "实际解决日期"}, {"resolution", "解决结果"}}
var progressFields = []exportField{{"recordedAt", "跟进时间"}, {"currentSituation", "本次进展"}, {"actionTaken", "已采取动作"}, {"actionResult", "动作结果"}, {"nextPlan", "下一步计划"}}
var exportLabels = map[string]string{"ID": "记录编号", "Version": "版本", "UpdatedBy": "维护人", "UpdatedAt": "维护时间", "CreatedBy": "创建人", "CreatedAt": "创建时间", "NodeID": "关联节点", "IssueID": "关联问题", "ProjectID": "项目ID"}

func init() {
	for _, set := range [][]exportField{basicExportFields, dateExportFields, topicFields, fundingFields, outcomeFields, issueFields, progressFields} {
		for _, f := range set {
			exportLabels[strings.ToUpper(f.Key[:1])+f.Key[1:]] = f.Label
		}
	}
	exportLabels["ProjectName"] = "项目名称"
	exportLabels["ProjectNo"] = "相关编号"
	exportLabels["Owner"] = "公司内项目负责人"
	exportLabels["Type"] = "项目类型"
	exportLabels["WBS"] = "WBS号"
}
func objectMap(value any) map[string]any {
	raw, _ := json.Marshal(value)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}
func exportCells(value any, fields []exportField) []any {
	m := objectMap(value)
	out := []any{}
	for _, f := range fields {
		v := m[f.Key]
		if v == nil {
			v = ""
		}
		if f.Key == "tags" {
			names := []string{}
			if tags, ok := m["tags"].([]any); ok {
				for _, tag := range tags {
					if t, ok := tag.(map[string]any); ok {
						names = append(names, fmt.Sprint(t["name"]))
					}
				}
			}
			v = strings.Join(names, "；")
		}
		if f.Key == "projectYear" && v == float64(0) {
			v = ""
		}
		out = append(out, v)
	}
	return out
}
func fieldHeaders(fields []exportField) []any {
	out := []any{}
	for _, f := range fields {
		out = append(out, f.Label)
	}
	return out
}
func addWorkbookSheet(f *excelize.File, name string, headers []any, rows [][]any) error {
	if len(f.GetSheetList()) == 1 && f.GetSheetList()[0] == "Sheet1" {
		if e := f.SetSheetName("Sheet1", name); e != nil {
			return e
		}
	} else {
		if _, e := f.NewSheet(name); e != nil {
			return e
		}
	}
	all := append([][]any{headers}, rows...)
	for i, row := range all {
		for j, v := range row {
			if s, ok := v.(string); ok && len(utf16.Encode([]rune(s))) > 32767 {
				return fmt.Errorf("%s第%d行“%v”文字超过Excel单元格限制", name, i+1, headers[j])
			}
		}
		if e := f.SetSheetRow(name, fmt.Sprintf("A%d", i+1), &row); e != nil {
			return e
		}
	}
	last, _ := excelize.ColumnNumberToName(len(headers))
	body, e := f.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{WrapText: true, Vertical: "top"}})
	if e != nil {
		return e
	}
	head, e := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Color: []string{"E8EFF7"}, Pattern: 1}})
	if e != nil {
		return e
	}
	if e = f.SetCellStyle(name, "A1", fmt.Sprintf("%s%d", last, len(all)), body); e != nil {
		return e
	}
	if e = f.SetCellStyle(name, "A1", last+"1", head); e != nil {
		return e
	}
	if e = f.SetColWidth(name, "A", last, 24); e != nil {
		return e
	}
	if e = f.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); e != nil {
		return e
	}
	return f.AutoFilter(name, fmt.Sprintf("A1:%s%d", last, len(all)), nil)
}
func buildProjectWorkbook(details []ProjectDetail, history, template bool) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	prefix := func(p Project) []any {
		if template {
			return []any{p.ID, p.ProjectName, p.Version}
		}
		return []any{p.ProjectName}
	}
	baseHeaders := []any{"项目名称"}
	if template {
		baseHeaders = []any{"项目ID", "项目名称", "项目版本"}
	}
	basicFields := basicExportFields[1:]
	basic := [][]any{}
	dates := [][]any{}
	for _, d := range details {
		basic = append(basic, append(prefix(d.Project), exportCells(d.Project, basicFields)...))
		dates = append(dates, append(prefix(d.Project), exportCells(d.Project, dateExportFields)...))
	}
	if e := addWorkbookSheet(f, "基本信息", append(append([]any{}, baseHeaders...), fieldHeaders(basicFields)...), basic); e != nil {
		return nil, e
	}
	if e := addWorkbookSheet(f, "时间信息", append(append([]any{}, baseHeaders...), fieldHeaders(dateExportFields)...), dates); e != nil {
		return nil, e
	}
	moduleSheets := []struct {
		Kind, Sheet string
		Fields      []exportField
		History     bool
	}{{"topic", "本单位课题", topicFields, false}, {"funding", "资金要求与使用", fundingFields, false}, {"outcome", "成果要求与进展", outcomeFields, false}}
	if history && !template {
		for _, spec := range append([]struct {
			Kind, Sheet string
			Fields      []exportField
			History     bool
		}{}, moduleSheets...) {
			spec.Sheet += "维护历史"
			spec.History = true
			moduleSheets = append(moduleSheets, spec)
		}
	}
	for _, spec := range moduleSheets {
		heads := append([]any{}, baseHeaders...)
		if spec.Kind != "topic" {
			heads = append(heads, "课题名称")
		}
		if template {
			heads = append(heads, "记录ID", "记录版本", "课题ID")
		}
		if spec.History {
			heads = append(heads, "版本", "维护时间")
		}
		heads = append(heads, fieldHeaders(spec.Fields)...)
		rows := [][]any{}
		for _, d := range details {
			records := currentModuleRecords(d.ModuleRecords, d.AsOfDate)
			if spec.Kind == "funding" && !spec.History {
				records = currentFunding(d.ModuleRecords, d.AsOfDate)
				if !template {
					topicsOnly := []ModuleRecord{overallFunding(d.ModuleRecords, d.AsOfDate)}
					for _, record := range records {
						if record.TopicID != "" {
							topicsOnly = append(topicsOnly, record)
						}
					}
					records = topicsOnly
				} else {
					for i := range records {
						if records[i].TopicID == "" {
							records[i].NationalActual, records[i].SelfActual, records[i].MatchingActual = "", "", ""
						}
					}
				}
			}
			if spec.History {
				records = d.ModuleRecords
			}
			names := map[string]string{}
			for _, v := range currentModuleRecords(d.ModuleRecords, d.AsOfDate) {
				if v.Kind == "topic" {
					names[v.ID] = v.Name
				}
			}
			for _, v := range records {
				if v.Kind != spec.Kind || v.Date > d.AsOfDate {
					continue
				}
				row := prefix(d.Project)
				if spec.Kind != "topic" {
					name := names[v.TopicID]
					if spec.Kind == "funding" && v.TopicID == "" {
						name = "本单位总体"
					}
					row = append(row, name)
				}
				if template {
					row = append(row, v.ID, v.Version, v.TopicID)
				}
				if spec.History {
					row = append(row, v.Version, formatExportTime(v.UpdatedAt))
				}
				row = append(row, exportCells(v, spec.Fields)...)
				rows = append(rows, row)
			}
		}
		if len(rows) > 0 || template {
			if e := addWorkbookSheet(f, spec.Sheet, heads, rows); e != nil {
				return nil, e
			}
		}
	}
	for _, spec := range []struct {
		Sheet  string
		Fields []exportField
	}{{"问题清单", issueFields}, {"跟进记录", progressFields}} {
		heads := append([]any{}, baseHeaders...)
		heads = append(heads, "关联节点", "关联课题", "关联问题")
		if template {
			heads = append(heads, "记录ID", "记录版本", "节点ID", "课题ID", "问题ID")
		}
		heads = append(heads, fieldHeaders(spec.Fields)...)
		rows := [][]any{}
		for _, d := range details {
			nodes := map[int64]string{}
			for _, n := range d.Plan.Nodes {
				nodes[n.ID] = n.Name
			}
			topics := map[string]string{}
			for _, v := range currentModuleRecords(d.ModuleRecords, d.AsOfDate) {
				if v.Kind == "topic" {
					topics[v.ID] = v.Name
				}
			}
			issues := map[int64]string{}
			for _, v := range d.Activity.Issues {
				issues[v.ID] = v.Description
			}
			if spec.Sheet == "问题清单" {
				for _, v := range d.Activity.Issues {
					if v.RaisedDate > d.AsOfDate {
						continue
					}
					node := ""
					if v.NodeID != nil {
						node = nodes[*v.NodeID]
					}
					row := append(prefix(d.Project), node, topics[v.TopicID], "")
					if template {
						row = append(row, v.ID, v.Version, v.NodeID, v.TopicID, "")
					}
					rows = append(rows, append(row, exportCells(v, spec.Fields)...))
				}
			} else {
				for _, v := range d.Activity.Records {
					if v.RecordedAt[:10] > d.AsOfDate {
						continue
					}
					node, issue := "", ""
					if v.NodeID != nil {
						node = nodes[*v.NodeID]
					}
					if v.IssueID != nil {
						issue = issues[*v.IssueID]
					}
					row := append(prefix(d.Project), node, "", issue)
					if template {
						row = append(row, v.ID, v.Version, v.NodeID, "", v.IssueID)
					}
					rows = append(rows, append(row, exportCells(v, spec.Fields)...))
				}
			}
		}
		if len(rows) > 0 || template {
			if e := addWorkbookSheet(f, spec.Sheet, heads, rows); e != nil {
				return nil, e
			}
		}
	}
	if !template {
		nodes := [][]any{}
		actions := [][]any{}
		for _, d := range details {
			for _, n := range d.Plan.Nodes {
				nodes = append(nodes, []any{d.Project.ProjectName, n.Name, n.Phase, n.Status, n.PlannedEndDate, n.ActualStartDate, n.ActualEndDate, n.CompletionResult, n.CompletionEvidence, n.BlockedReason, n.CancelledReason})
				for _, a := range n.Actions {
					actions = append(actions, []any{d.Project.ProjectName, n.Name, a.Name, a.PlannedEndDate, a.ActualEndDate, a.Status, a.Result, a.NextPlan, a.Reference})
				}
			}
		}
		if len(nodes) > 0 {
			if e := addWorkbookSheet(f, "项目节点", []any{"项目名称", "节点", "阶段", "状态", "计划完成日期", "实际开始日期", "实际完成日期", "完成结果", "完成依据", "阻塞原因", "取消或跳过原因"}, nodes); e != nil {
				return nil, e
			}
		}
		if len(actions) > 0 {
			if e := addWorkbookSheet(f, "计划动作", []any{"项目名称", "节点", "动作", "计划完成日期", "实际完成日期", "状态", "结果", "下一步", "依据引用"}, actions); e != nil {
				return nil, e
			}
		}
	}
	mode := "当前资料"
	if history {
		mode = "当前资料及维护历史"
	}
	if template {
		mode = "收集回填模板"
	}
	asOf := ""
	if len(details) > 0 {
		asOf = details[0].AsOfDate
	}
	if e := addWorkbookSheet(f, "导出说明", []any{"事项", "内容"}, [][]any{{"用途", mode}, {"数据截至日期", asOf}, {"截至日期口径", "资金、成果、跟进及状态按业务日期取数；基本资料、节点及问题采用当前维护值，不构成全项目历史还原"}, {"生成时间", time.Now().In(exportZone).Format("2006-01-02 15:04:05")}, {"资金口径", "本单位资金要求单独维护，累计使用按截至日期自动汇总各课题最新累计值；同课题不同期不相加；有课题金额未知时该类汇总留空；历史页保留原始维护记录"}, {"未知数据", "空白表示未知，0表示确认无金额"}, {"回填规则", "使用收集模板回填；系统ID及版本不得修改；空白保留原值，清空请在详情维护"}}); e != nil {
		return nil, e
	}
	b, e := f.WriteToBuffer()
	if e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func formatExportTime(s string) string {
	t, e := time.Parse(time.RFC3339Nano, s)
	if e != nil {
		return s
	}
	return t.In(exportZone).Format("2006-01-02 15:04:05")
}
func (s *Server) exportProjects(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	var in struct {
		ProjectIDs []string `json:"projectIds"`
		AsOfDate   string   `json:"asOfDate"`
		History    bool     `json:"history"`
		Template   bool     `json:"template"`
		Ledger     bool     `json:"ledger"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if decode(r, &in) != nil || len(in.ProjectIDs) == 0 || len(in.ProjectIDs) > 5000 {
		badRequest(w, "请选择需要导出的项目")
		return
	}
	if in.AsOfDate == "" {
		in.AsOfDate = time.Now().In(exportZone).Format("2006-01-02")
	}
	if !validDate(in.AsOfDate, true) {
		badRequest(w, "统计日期无效")
		return
	}
	if in.Ledger && (in.History || in.Template) {
		badRequest(w, "台账导出不支持历史或收集模板模式")
		return
	}
	tx, e := s.db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	seen := map[string]bool{}
	details := []ProjectDetail{}
	for _, id := range in.ProjectIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		d, err := loadProjectDetail(tx, id, in.AsOfDate)
		if err == sql.ErrNoRows {
			badRequest(w, "项目已删除，请刷新后重试")
			return
		}
		if err != nil {
			internal(w, err)
			return
		}
		details = append(details, d)
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	var data []byte
	if in.Ledger {
		data, e = buildLedgerWorkbook(details)
	} else {
		data, e = buildProjectWorkbook(details, in.History, in.Template)
	}
	if e != nil {
		badRequest(w, e.Error())
		return
	}
	name := "项目资料"
	if in.Template {
		name = "项目收集模板"
	}
	if in.Ledger {
		name = "项目台账"
	}
	filename := name + "_" + time.Now().In(exportZone).Format("20060102_150405") + ".xlsx"
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=projects.xlsx; filename*=UTF-8''"+url.PathEscape(filename))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}
