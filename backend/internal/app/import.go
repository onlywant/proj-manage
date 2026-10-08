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
	Row      int      `json:"row"`
	Project  Project  `json:"project"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
	Exists   bool     `json:"exists"`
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
	for _, h := range []string{"项目名称", "项目总经费（包括外单位、万元）", "我司获国拨（万元）", "我司纯自筹（万元）", "我司获国网配套（万元）"} {
		if _, ok := headers[h]; !ok {
			return nil, fmt.Errorf("缺少台账表头：%s", h)
		}
	}
	result := []ImportRow{}
	seen := map[ProjectIdentity]int{}
	for i, row := range rows[1:] {
		get := func(h string) string {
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
		p := Project{ProjectName: name, ProjectClassification: get("项目分类"), Type: get("项目类型"), SupervisingUnit: get("主管部门"), Source: get("所属专项"), WBS: get("WBS号"), LeadUnit: get("牵头单位"), PrincipalInvestigator: get("项目总负责人"), LeadParticipatingUnits: get("参与单位"), TopicLeadUnit: get("课题牵头单位"), TopicLeader: get("课题负责人"), UndertakingCompany: get("承担公司（只针对分子公司）"), ResponsibleDepartment: get("承担部门"), Owner: get("公司内项目负责人"), ProjectStatus: get("项目状态"), Role: get("本单位在项目中的角色"), TechnicalDirection: get("技术方向"), ProjectNo: get("项目编号"), Introduction: get("项目简介"), ResearchContent: get("智芯研究内容"), ManagementAgency: get("项目管理专业机构"), HasMatching: get("是否有国网配套"), HealthStatus: "正常"}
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
		}{{"申报日期", &p.ApplicationDate, true}, {"申报成功日期", &p.SuccessDate, true}, {"开始时间", &p.PlannedStartDate, false}, {"结题时间", &p.PlannedEndDate, false}, {"验收时间", &p.AcceptanceDate, false}}
		for _, d := range dates {
			raw := get(d.header)
			parsed, ok := ledgerDate(raw, d.year)
			if ok {
				*d.value = parsed
			} else {
				r.Warnings = append(r.Warnings, d.header+"未能转换，原文已保留在项目简介："+raw)
				p.Introduction += "\n【导入原文】" + d.header + "：" + raw
			}
		}
		for _, v := range []string{p.SuccessDate, p.ApplicationDate, p.PlannedStartDate} {
			if len(v) >= 4 {
				if y, err := strconv.Atoi(v[:4]); err == nil {
					p.ProjectYear = y
					break
				}
			}
		}
		if explicit := get("项目年份"); explicit != "" {
			year, err := strconv.Atoi(explicit)
			if err != nil {
				r.Errors = append(r.Errors, "项目年份须为四位整数")
			}
			p.ProjectYear = year
		}
		key := ProjectIdentity{p.ProjectName, p.SuccessDate}
		if prev, ok := seen[key]; ok {
			r.Errors = append(r.Errors, fmt.Sprintf("项目名称＋申报成功日期与第 %d 行重复（%s）", prev, p.SuccessDate))
		}
		seen[key] = i + 2
		for _, v := range []struct{ label, total, a, b string }{{"项目总体", p.TotalFunding, p.NationalFunding, p.SelfFunding}, {"我司", p.CompanyTotalFunding, p.CompanyNationalFunding, p.CompanySelfFunding}} {
			t, e1 := decimal.NewFromString(v.total)
			a, e2 := decimal.NewFromString(v.a)
			b, e3 := decimal.NewFromString(v.b)
			if e1 == nil && e2 == nil && e3 == nil && !t.Equal(a.Add(b)) {
				r.Warnings = append(r.Warnings, v.label+"总额与国拨、自筹之和不一致，保留原始总额，请核实配套是否已计入")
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
	if _, ok := s.require(w, r, "admin"); !ok {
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
	rows, err := f.GetRows(sheets[0], excelize.Options{RawCellValue: true})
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
	names := map[ProjectIdentity]bool{}
	for existing.Next() {
		var key ProjectIdentity
		if err = existing.Scan(&key.ProjectName, &key.SuccessDate); err != nil {
			existing.Close()
			internal(w, err)
			return
		}
		names[key] = true
	}
	err = existing.Err()
	existing.Close()
	if err != nil {
		internal(w, err)
		return
	}
	for i := range preview {
		preview[i].Exists = names[ProjectIdentity{preview[i].Project.ProjectName, preview[i].Project.SuccessDate}]
	}
	jsonOut(w, 200, preview)
}

func (s *Server) importTemplate(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, "admin"); !ok {
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	headers := []any{"序号", "项目分类", "项目类型", "主管部门", "所属专项", "项目名称", "WBS号", "申报日期", "申报成功日期", "项目总经费（包括外单位、万元）", "项目总国拨（万元）", "项目总自筹（万元）", "我司总经费（万元）", "我司获国拨（万元）", "我司纯自筹（万元）", "是否有国网配套", "我司获国网配套（万元）", "牵头单位", "项目总负责人", "参与单位", "课题牵头单位", "课题负责人", "承担公司（只针对分子公司）", "承担部门", "公司内项目负责人", "开始时间", "结题时间", "验收时间", "项目状态", "本单位在项目中的角色", "技术方向", "项目编号", "项目简介", "智芯研究内容", "项目管理专业机构", "项目年份"}
	if err := f.SetSheetRow("Sheet1", "A1", &headers); err != nil {
		internal(w, err)
		return
	}
	if err := f.SetColWidth("Sheet1", "A", "AI", 24); err != nil {
		internal(w, err)
		return
	}
	style, err := f.NewStyle(&excelize.Style{NumFmt: 49})
	if err != nil {
		internal(w, err)
		return
	}
	if err = f.SetColStyle("Sheet1", "A:AI", style); err != nil {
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
	u, ok := s.require(w, r, "admin")
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	var input struct {
		Projects   []Project `json:"projects"`
		ReplaceAll bool      `json:"replaceAll"`
	}
	if decode(r, &input) != nil || len(input.Projects) == 0 || len(input.Projects) > 5000 {
		badRequest(w, "导入数量须为1至5000条")
		return
	}
	seen := map[ProjectIdentity]bool{}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for i := range input.Projects {
		p := &input.Projects[i]
		if err := validateProject(p); err != nil {
			badRequest(w, fmt.Sprintf("第%d条：%s", i+1, err))
			return
		}
		key := ProjectIdentity{p.ProjectName, p.SuccessDate}
		if seen[key] {
			badRequest(w, "项目名称＋申报成功日期重复："+p.ProjectName)
			return
		}
		seen[key] = true
		p.CreatedBy = u.Name
		p.UpdatedBy = u.Name
		p.CreatedAt = now
		p.UpdatedAt = now
		p.Version = 1
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	if input.ReplaceAll {
		if _, err = tx.Exec("DELETE FROM projects"); err != nil {
			internal(w, err)
			return
		}
		if _, err = tx.Exec("DELETE FROM audit_logs"); err != nil {
			internal(w, err)
			return
		}
	}
	for _, p := range input.Projects {
		if _, err = insertProject(tx, p); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				conflict(w, "同名同申报成功日期项目已存在："+p.ProjectName+"，本次导入已回滚")
				return
			}
			internal(w, err)
			return
		}
		if err = insertAudit(tx, p.ProjectName, "project", p.ProjectName, "import", u.Name, nil, p); err != nil {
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
