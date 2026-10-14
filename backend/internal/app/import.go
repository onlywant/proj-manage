package app

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/xuri/excelize/v2"
)

type ImportRow struct {
	Milestones []Milestone `json:"milestones"`
	Row        int         `json:"row"`
	Project    Project     `json:"project"`
	Errors     []string    `json:"errors"`
	Warnings   []string    `json:"warnings"`
	Exists     bool        `json:"exists"`
}

func cleanCell(v string) string {
	v = strings.TrimSpace(v)
	if v == "/" || v == "-" || v == "—" {
		return ""
	}
	return v
}
func parseLedgerRows(rows [][]string) ([]ImportRow, error) {
	if len(rows) < 2 {
		return nil, fmt.Errorf("工作表没有项目数据")
	}
	headers := map[string]int{}
	for i, h := range rows[0] {
		headers[strings.ReplaceAll(strings.TrimSpace(h), "\n", "")] = i
	}
	for _, h := range []string{"项目名称"} {
		if _, ok := headers[h]; !ok {
			return nil, fmt.Errorf("缺少台账表头：%s", h)
		}
	}
	result := []ImportRow{}
	seen := map[string]int{}
	for i, row := range rows[1:] {
		get := func(h string) string {
			if _, ok := headers[h]; !ok {
				aliases := map[string]string{"承担部门": "公司内牵头部门", "内部支撑部门": "公司内其他部门", "技术方向": "技术方向（标签）", "项目编号": "相关编号", "中期计划日期": "计划中期时间", "中期实际日期": "实际中期时间", "结题计划日期": "计划结题时间", "结题实际日期": "实际结题时间", "验收实际日期": "验收时间"}
				if alias := aliases[h]; alias != "" {
					h = alias
				}
			}
			col, ok := headers[h]
			if !ok || col >= len(row) {
				return ""
			}
			return cleanCell(row[col])
		}
		name := get("项目名称")
		if name == "" {
			populated := false
			for _, v := range row {
				if strings.TrimSpace(v) != "" {
					populated = true
					break
				}
			}
			if populated {
				result = append(result, ImportRow{Row: i + 2, Errors: []string{"项目名称不能为空"}, Warnings: []string{}})
			}
			continue
		}
		r := ImportRow{Row: i + 2, Errors: []string{}, Warnings: []string{}}
		p := Project{ProjectName: name, ProjectClassification: get("项目分类"), Type: get("项目大类"), SpecificType: get("项目具体类型"), SupervisingUnit: get("主管部门"), Source: get("所属专项"), WBS: get("WBS号"), LeadUnit: get("牵头单位"), PrincipalInvestigator: get("项目总负责人"), LeadParticipatingUnits: get("参与单位"), TopicLeadUnit: get("课题牵头单位"), TopicLeader: get("课题负责人"), UndertakingCompany: get("承担公司（只针对分子公司）"), ResponsibleDepartment: get("承担部门"), Owner: get("公司内项目负责人"), ProjectStatus: get("项目状态"), Role: get("本单位在项目中的角色"), TechnicalDirection: get("技术方向"), ProjectNo: get("项目编号"), Introduction: get("项目简介"), ResearchContent: get("智芯研究内容"), ManagementAgency: get("项目管理专业机构"), HasMatching: get("是否有国网配套"), HealthStatus: "正常"}
		if p.Type == "" {
			p.Type = get("项目类型")
		}
		p.ManagerID = get("项目管理人账号")
		p.SerialNo = get("序号")
		p.MatchingUnit = get("国网配套单位")
		p.InternalSupportDepartment = get("公司内其他部门")
		p.Notes = get("备注")
		p.ChokePoint = get("是否属于卡脖子")
		p.BroadImpact = get("是否属于点大面广")
		for _, entry := range []struct {
			label string
			value *string
		}{{"申报报备时间", &p.ReportingDate}, {"申报决策时间", &p.DecisionDate}, {"启动时间", &p.StartDate}, {"签署保密协议书时间", &p.ConfidentialityDate}, {"建项时间", &p.EstablishmentDate}} {
			raw := get(entry.label)
			if date, ok := ledgerDate(raw, false); ok {
				*entry.value = date
			} else {
				r.Errors = append(r.Errors, entry.label+"须为YYYY-MM-DD："+raw)
			}
		}
		for _, entry := range []struct {
			category string
			value    *string
		}{{"卡脖子", &p.ChokePoint}, {"点大面广", &p.BroadImpact}} {
			raw := *entry.value
			switch raw {
			case "", "是", "否":
			case "有":
				*entry.value = "是"
			case "无":
				*entry.value = "否"
			default:
				*entry.value = "是"
				for _, name := range strings.FieldsFunc(raw, func(r rune) bool { return r == '、' || r == '；' || r == ';' || r == '，' || r == ',' }) {
					p.Tags = append(p.Tags, Tag{Category: entry.category, Name: strings.TrimSpace(name)})
				}
			}
		}
		for _, name := range strings.FieldsFunc(p.TechnicalDirection, func(r rune) bool { return r == '、' || r == '；' || r == ';' || r == '，' || r == ',' }) {
			if tagText(name) {
				p.Tags = append(p.Tags, Tag{Category: "技术方向", Name: strings.TrimSpace(name)})
			}
		}
		if record := get("项目记录"); record != "" {
			p.Notes += "\n【原表项目记录，发生日期未提供】" + record
			r.Warnings = append(r.Warnings, "项目记录保留于备注，未伪造发生日期")
		}
		if p.ProjectStatus != "" {
			r.Warnings = append(r.Warnings, "项目状态文本仅作提示，不覆盖节点自动状态："+p.ProjectStatus)
			if p.ProjectStatus == "中止" || p.ProjectStatus == "终止" {
				r.Errors = append(r.Errors, "项目状态：中止须独立填写原因并留审计，当前导入不支持")
			}
		}

		switch p.HasMatching {
		case "有":
			p.HasMatching = "是"
		case "无":
			p.HasMatching = "否"
		case "", "是", "否":
		default:
			r.Warnings = append(r.Warnings, "国网配套标记待确认，原文已保留："+p.HasMatching)
			p.Introduction += "\n【导入原文】是否有国网配套：" + p.HasMatching
			p.HasMatching = ""
		}
		amounts := []struct {
			header string
			value  *string
		}{{"项目总经费（包括外单位、万元）", &p.TotalFunding}, {"项目总国拨（万元）", &p.NationalFunding}, {"项目总自筹（万元）", &p.SelfFunding}, {"我司总经费（万元）", &p.CompanyTotalFunding}, {"我司获国拨（万元）", &p.CompanyNationalFunding}, {"我司纯自筹（万元）", &p.CompanySelfFunding}, {"我司获国网配套（万元）", &p.CompanyMatchingFunding}}
		for _, a := range amounts {
			*a.value = strings.ReplaceAll(get(a.header), ",", "")
			if *a.value == "无" {
				*a.value = "0"
			}
			if *a.value != "" {
				if _, err := decimal.NewFromString(*a.value); err != nil {
					r.Errors = append(r.Errors, a.header+"金额格式错误："+*a.value)
				}
			}
		}
		if p.HasMatching == "否" && p.CompanyMatchingFunding == "" {
			p.CompanyMatchingFunding = "0"
		}
		dates := []struct {
			header string
			value  *string
			year   bool
		}{{"申报日期", &p.ApplicationDate, false}, {"申报成功日期", &p.SuccessDate, false}, {"开始时间", &p.PlannedStartDate, false}, {"结题计划日期", &p.PlannedEndDate, false}}
		for _, d := range dates {
			raw := get(d.header)
			parsed, ok := ledgerDate(raw, d.year)
			if ok {
				*d.value = parsed
			} else {
				r.Errors = append(r.Errors, d.header+"须精确到日，格式为 YYYY-MM-DD："+raw)
			}
		}
		r.Milestones = lifecycleMilestones(p)
		for _, d := range []struct {
			header string
			value  *string
		}{
			{"中期计划日期", &r.Milestones[0].PlannedDate},
			{"中期实际日期", &r.Milestones[0].ActualCompletionDate},
			{"结题实际日期", &r.Milestones[1].ActualCompletionDate},
			{"验收实际日期", &r.Milestones[2].ActualCompletionDate},
		} {
			raw := get(d.header)
			if date, ok := ledgerDate(raw, false); ok {
				*d.value = date
			} else {
				r.Errors = append(r.Errors, d.header+"须精确到日，格式为 YYYY-MM-DD："+raw)
			}
		}
		for j := range r.Milestones {
			m := &r.Milestones[j]
			if m.ActualCompletionDate != "" {
				m.Status = "已完成"
			}
			if m.PlannedDate == "" && m.Name != "验收" {
				r.Warnings = append(r.Warnings, m.Name+"节点计划日期未填写，导入后需补充")
			}
			if err := validMilestone(m); err != nil {
				r.Errors = append(r.Errors, m.Name+"节点："+err.Error())
			}
		}
		p.AcceptanceDate = r.Milestones[2].ActualCompletionDate
		p.PlannedMidtermDate = r.Milestones[0].PlannedDate
		p.ActualMidtermDate = r.Milestones[0].ActualCompletionDate
		p.ActualEndDate = r.Milestones[1].ActualCompletionDate
		if explicit := get("项目年份"); explicit != "" {
			year, err := strconv.Atoi(explicit)
			if err != nil {
				r.Errors = append(r.Errors, "项目年份须为四位整数")
			}
			p.ProjectYear = year
		}
		key := p.ProjectName
		if prev, ok := seen[key]; ok {
			r.Errors = append(r.Errors, fmt.Sprintf("项目名称与第 %d 行重复（%s）", prev, p.SuccessDate))
		}
		seen[key] = i + 2
		for _, v := range []struct{ label, total, a, b, c string }{{"项目总体", p.TotalFunding, p.NationalFunding, p.SelfFunding, "0"}, {"我司", p.CompanyTotalFunding, p.CompanyNationalFunding, p.CompanySelfFunding, p.CompanyMatchingFunding}} {
			t, e1 := decimal.NewFromString(v.total)
			a, e2 := decimal.NewFromString(v.a)
			b, e3 := decimal.NewFromString(v.b)
			c, e4 := decimal.NewFromString(v.c)
			if e1 == nil && e2 == nil && e3 == nil && e4 == nil && !t.Equal(a.Add(b).Add(c)) {
				r.Errors = append(r.Errors, v.label+"总经费与各来源之和不一致")
			}
		}
		if err := validateProject(&p); err != nil {
			r.Errors = append(r.Errors, err.Error())
		}
		r.Project = p
		result = append(result, r)
	}
	return result, nil
}

func ledgerDate(raw string, allowYear bool) (string, bool) {
	if raw == "" {
		return "", true
	}
	if len(raw) == 4 {
		if y, e := strconv.Atoi(raw); e == nil && y >= 1900 && y <= 2200 && allowYear {
			return raw, true
		}
		return "", false
	}
	for _, layout := range []string{"2006-01-02", "2006/1/2", "2006.1.2", "2006年1月2日", "2006-1-2", "1/2/06"} {
		if t, e := time.Parse(layout, raw); e == nil {
			return t.Format("2006-01-02"), true
		}
	}
	if v, e := strconv.ParseFloat(raw, 64); e == nil && v > 20000 && v < 100000 {
		if t, e := excelize.ExcelDateToTime(v, false); e == nil {
			return t.Format("2006-01-02"), true
		}
	}
	return "", false
}

func (s *Server) previewImport(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireImport(w, r); !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	f, err := excelize.OpenReader(r.Body, excelize.Options{UnzipSizeLimit: 64 << 20})
	if err != nil {
		badRequest(w, "请上传有效的 Excel .xlsx 台账（最大12MB）")
		return
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		badRequest(w, "文件没有工作表")
		return
	}
	sheet := sheets[0]
	for _, name := range sheets {
		if name == "政府科技项目（成功）" {
			sheet = name
			break
		}
	}
	rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		badRequest(w, "工作表读取失败")
		return
	}
	preview, err := parseLedgerRows(rows)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	if len(preview) == 0 || len(preview) > 5000 {
		badRequest(w, "导入数量须为1至5000条")
		return
	}
	existing, err := s.db.Query("SELECT project_name,success_date FROM projects")
	if err != nil {
		internal(w, err)
		return
	}
	names := map[string]bool{}
	for existing.Next() {
		var key ProjectIdentity
		if err = existing.Scan(&key.ProjectName, &key.SuccessDate); err != nil {
			existing.Close()
			internal(w, err)
			return
		}
		names[key.ProjectName] = true
	}
	err = existing.Err()
	existing.Close()
	if err != nil {
		internal(w, err)
		return
	}
	for i := range preview {
		preview[i].Exists = names[preview[i].Project.ProjectName]
		if preview[i].Exists {
			preview[i].Errors = append(preview[i].Errors, "项目名称与已有项目重名，不允许覆盖")
		}
		manager, err := s.resolveManager(preview[i].Project.ManagerID)
		if err != nil {
			preview[i].Errors = append(preview[i].Errors, err.Error())
		} else {
			preview[i].Project.ManagerID = manager
			if manager == "" {
				preview[i].Warnings = append(preview[i].Warnings, "项目管理人未分配，导入后需补充")
			}
		}
	}
	jsonOut(w, 200, preview)
}

func (s *Server) importTemplate(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireImport(w, r); !ok {
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	headers := baselineHeaders()
	f.SetSheetName("Sheet1", "政府科技项目（成功）")

	if err := f.SetSheetRow("政府科技项目（成功）", "A1", &headers); err != nil {
		internal(w, err)
		return
	}
	if err := f.SetColWidth("政府科技项目（成功）", "A", "AO", 24); err != nil {
		internal(w, err)
		return
	}
	style, err := f.NewStyle(&excelize.Style{NumFmt: 49})
	if err != nil {
		internal(w, err)
		return
	}
	if err = f.SetColStyle("政府科技项目（成功）", "A:AO", style); err != nil {
		internal(w, err)
		return
	}
	if err = addImportRules(f, headers); err != nil {
		internal(w, err)
		return
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=ledger-import-template.xlsx")
	w.Write(buf.Bytes())
}

func (s *Server) commitImport(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireImport(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	var input struct {
		Projects   []Project     `json:"projects"`
		Milestones [][]Milestone `json:"milestones"`
		ReplaceAll bool          `json:"replaceAll"`
	}
	if decode(r, &input) != nil || len(input.Projects) == 0 || len(input.Projects) > 5000 {
		badRequest(w, "导入数量须为1至5000条")
		return
	}
	seen := map[string]bool{}
	if input.Milestones != nil && len(input.Milestones) != len(input.Projects) {
		badRequest(w, "节点计划数量必须与项目数量一致")
		return
	}
	if input.Milestones == nil {
		input.Milestones = make([][]Milestone, len(input.Projects))
		for i, p := range input.Projects {
			input.Milestones[i] = lifecycleMilestones(p)
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for i := range input.Projects {
		p := &input.Projects[i]
		manager, err := s.resolveManager(p.ManagerID)
		if err != nil {
			badRequest(w, fmt.Sprintf("第%d条：%s", i+1, err))
			return
		}
		p.ManagerID = manager
		if err := validateProject(p); err != nil {
			badRequest(w, fmt.Sprintf("第%d条：%s", i+1, err))
			return
		}
		if err := validateLifecycle(*p, input.Milestones[i]); err != nil {
			badRequest(w, fmt.Sprintf("第%d条：%s", i+1, err))
			return
		}
		key := p.ProjectName
		if seen[key] {
			badRequest(w, "项目名称重复："+p.ProjectName)
			return
		}
		seen[key] = true
		p.CreatedBy = u.ID
		p.UpdatedBy = u.ID
		p.CreatedAt = now
		p.UpdatedAt = now
		p.Version = 1
		p.ID = "p-" + token()
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	if input.ReplaceAll {
		badRequest(w, "不提供重新初始化或覆盖导入")
		return
	}

	for i, p := range input.Projects {
		if err = checkProjectName(tx, p.ProjectName, ""); err != nil {
			conflict(w, "项目名称重名："+p.ProjectName+"，整批已回滚")
			return
		}
		if _, err = insertProjectRecord(tx, p); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				conflict(w, "同名同申报成功日期项目已存在："+p.ProjectName+"，本次导入已回滚")
				return
			}
			internal(w, err)
			return
		}
		if err = insertAudit(tx, p.ProjectName, "project", p.ProjectName, "import", u.ID, nil, p); err != nil {
			internal(w, err)
			return
		}
		if _, err = tx.Exec("INSERT INTO project_workflow_initializations(project_id) VALUES(?)", p.ID); err != nil {
			internal(w, err)
			return
		}
		if err = importProjectTags(tx, p, u.ID, now); err != nil {
			internal(w, err)
			return
		}
		if err = insertLifecycle(tx, p, input.Milestones[i], u.ID, now); err != nil {
			internal(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, map[string]any{"imported": len(input.Projects)})
}
