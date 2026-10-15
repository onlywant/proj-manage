package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/xuri/excelize/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type ImportRow struct {
	Sheet       string            `json:"sheet"`
	SourceSheet string            `json:"sourceSheet,omitempty"`
	Row         int               `json:"row"`
	Project     Project           `json:"project"`
	Fields      map[string]string `json:"fields"`
	Record      *ModuleRecord     `json:"record,omitempty"`
	Issue       *ProjectIssue     `json:"issue,omitempty"`
	Progress    *ProgressRecord   `json:"progress,omitempty"`
	Errors      []string          `json:"errors"`
	Warnings    []string          `json:"warnings"`
	Exists      bool              `json:"exists"`
}

func importFields(sheet string) []exportField {
	switch sheet {
	case "项目台账":
		return ledgerImportFields()
	case "基本信息":
		return basicExportFields
	case "时间信息":
		return dateExportFields
	case "本单位课题":
		return topicFields
	case "资金要求与使用":
		return fundingFields
	case "成果要求与进展":
		return outcomeFields
	case "问题清单":
		return issueFields
	case "跟进记录":
		return progressFields
	}
	return nil
}
func applyProjectFields(p Project, fields map[string]string) (Project, error) {
	m := objectMap(p)
	allowed := map[string]bool{}
	for _, f := range ledgerImportFields() {
		allowed[f.Key] = true
	}
	for k, v := range fields {
		if !allowed[k] {
			return p, fmt.Errorf("导入字段%s无效", k)
		}
		if v == "" {
			continue
		}
		switch k {
		case "projectYear":
			n, e := strconv.Atoi(v)
			if e != nil {
				return p, fmt.Errorf("项目年份须为整数")
			}
			m[k] = n
		case "tags":
			continue
		default:
			m[k] = v
		}
	}
	raw, e := json.Marshal(m)
	if e != nil {
		return p, e
	}
	e = json.Unmarshal(raw, &p)
	if e == nil {
		e = validateProject(&p)
	}
	return p, e
}
func (s *Server) previewImport(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireImport(w, r); !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	f, e := excelize.OpenReader(r.Body, excelize.Options{UnzipSizeLimit: 64 << 20})
	if e != nil {
		badRequest(w, "请上传不超过12MB的有效xlsx文件")
		return
	}
	defer f.Close()
	adapted, ledgerChecks, adapterErr := prepareLedgerWorkbook(f)
	if adapterErr != nil {
		badRequest(w, adapterErr.Error())
		return
	}
	if adapted != f {
		defer adapted.Close()
		f = adapted
	}
	out := []ImportRow{}
	staged := map[string]Project{}
	topicNames := map[string]string{}
	sheets := []string{"项目台账", "基本信息", "时间信息", "本单位课题", "资金要求与使用", "成果要求与进展", "问题清单", "跟进记录"}
	for _, sheet := range sheets {
		if index, _ := f.GetSheetIndex(sheet); index < 0 {
			continue
		}
		fields := importFields(sheet)
		if fields == nil {
			continue
		}
		rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
		if err != nil {
			badRequest(w, "工作表读取失败")
			return
		}
		if len(rows) == 0 {
			continue
		}
		headers := map[string]int{}
		for i, h := range rows[0] {
			headers[strings.TrimSpace(h)] = i
		}
		for i, row := range rows[1:] {
			nonempty := false
			for _, s := range row {
				if strings.TrimSpace(s) != "" {
					nonempty = true
				}
			}
			if !nonempty {
				continue
			}
			get := func(h string) string {
				j, ok := headers[h]
				if !ok || j >= len(row) {
					return ""
				}
				return strings.TrimSpace(row[j])
			}
			name, id := get("项目名称"), get("项目ID")
			entry := ImportRow{Sheet: sheet, Row: i + 2, Fields: map[string]string{}, Errors: []string{}, Warnings: []string{}}
			if check, ok := ledgerChecks[i+2]; ok {
				entry.SourceSheet = check.Sheet
				entry.Errors = append(entry.Errors, check.Errors...)
				entry.Warnings = append(entry.Warnings, check.Warnings...)
			}
			var p Project
			if id != "" {
				p, e = projectByID(s.db, id)
				if e == sql.ErrNoRows {
					entry.Errors = append(entry.Errors, "项目ID不存在")
				} else if e != nil {
					internal(w, e)
					return
				} else if name != "" && name != p.ProjectName {
					entry.Errors = append(entry.Errors, "项目ID与名称不一致")
				}
				entry.Exists = e == nil
			} else if cached, ok := staged[name]; ok {
				p = cached
				entry.Exists = p.Version > 0
			} else {
				p, e = s.getProject(name)
				if e == sql.ErrNoRows {
					p = Project{ID: "p-" + token(), ProjectName: name, ProjectStatus: "申报中"}
					staged[name] = p
				} else if e != nil {
					internal(w, e)
					return
				} else {
					entry.Exists = true
				}
			}
			if name == "" {
				entry.Errors = append(entry.Errors, "项目名称必填")
			}
			if entry.Exists {
				version := get("项目版本")
				if version == "" {
					entry.Warnings = append(entry.Warnings, "采用预检时项目版本")
				} else if version != strconv.FormatInt(p.Version, 10) {
					entry.Errors = append(entry.Errors, "项目版本已变化，请重新导出")
				}
			}
			for _, field := range fields {
				if _, ok := headers[field.Label]; ok {
					entry.Fields[field.Key] = get(field.Label)
				}
			}
			if sheet != "基本信息" && sheet != "时间信息" && sheet != "项目台账" && get("记录ID") == "" {
				hasContent := false
				for _, v := range entry.Fields {
					if v != "" {
						hasContent = true
						break
					}
				}
				if !hasContent {
					continue
				}
			}
			entry.Project = p
			if sheet == "基本信息" || sheet == "时间信息" || sheet == "项目台账" {
				next, err := applyProjectFields(p, entry.Fields)
				if err != nil {
					entry.Errors = append(entry.Errors, err.Error())
				} else if err = s.validateProjectStatus(next.ProjectStatus); err != nil {
					entry.Errors = append(entry.Errors, err.Error())
				}
				if !entry.Exists {
					entry.Project = next
					staged[name] = next
				}
			} else if sheet == "问题清单" {
				v := ProjectIssue{ProjectID: p.ID, Status: "未解决"}
				if id, _ := strconv.ParseInt(get("记录ID"), 10, 64); id > 0 {
					tx, err := s.db.Begin()
					if err != nil {
						internal(w, err)
						return
					}
					old, err := activityIssue(tx, p.ID, id)
					tx.Rollback()
					if err != nil {
						entry.Errors = append(entry.Errors, "问题记录不存在")
					} else {
						v = old
					}
				}
				_ = applyImportValues(&v, entry.Fields)
				v.ID, _ = strconv.ParseInt(get("记录ID"), 10, 64)
				v.Version, _ = strconv.ParseInt(get("记录版本"), 10, 64)
				v.TopicID = get("课题ID")
				if n, _ := strconv.ParseInt(get("节点ID"), 10, 64); n > 0 {
					v.NodeID = &n
				}
				entry.Issue = &v
			} else if sheet == "跟进记录" {
				v := ProgressRecord{ProjectID: p.ID}
				if id, _ := strconv.ParseInt(get("记录ID"), 10, 64); id > 0 {
					records, err := fetchProgress(s.db, p.ID)
					if err != nil {
						internal(w, err)
						return
					}
					found := false
					for _, old := range records {
						if old.ID == id {
							v = old
							found = true
						}
					}
					if !found {
						entry.Errors = append(entry.Errors, "跟进记录不存在")
					}
				}
				_ = applyImportValues(&v, entry.Fields)
				v.ID, _ = strconv.ParseInt(get("记录ID"), 10, 64)
				v.Version, _ = strconv.ParseInt(get("记录版本"), 10, 64)
				if n, _ := strconv.ParseInt(get("节点ID"), 10, 64); n > 0 {
					v.NodeID = &n
				}
				if n, _ := strconv.ParseInt(get("问题ID"), 10, 64); n > 0 {
					v.IssueID = &n
				}
				if validDate(v.RecordedAt, true) {
					v.RecordedAt += "T09:00:00+08:00"
				}
				if err := validProgress(&v); err != nil {
					entry.Errors = append(entry.Errors, err.Error())
				}
				entry.Progress = &v
			} else {
				kind := map[string]string{"本单位课题": "topic", "资金要求与使用": "funding", "成果要求与进展": "outcome"}[sheet]
				v := ModuleRecord{Kind: kind, ID: get("记录ID"), TopicID: get("课题ID")}
				if v.ID != "" {
					records, err := fetchModuleRecords(s.db, p.ID)
					if err != nil {
						internal(w, err)
						return
					}
					found := false
					for _, old := range records {
						if old.ID == v.ID && (!found || old.Version > v.Version) {
							v = old
							found = true
						}
					}
					if !found {
						entry.Errors = append(entry.Errors, "明细ID不存在")
					}
				}
				v.Version, _ = strconv.ParseInt(get("记录版本"), 10, 64)
				_ = applyImportValues(&v, entry.Fields)
				if kind == "topic" {
					if v.ID == "" {
						existing, err := fetchModuleRecords(s.db, p.ID)
						if err != nil {
							internal(w, err)
							return
						}
						for _, old := range currentModuleRecords(existing, time.Now().In(exportZone).Format("2006-01-02")) {
							if old.Kind == "topic" && old.Name == v.Name && old.Number == v.Number {
								v = old
								break
							}
						}
						if v.ID == "" {
							v.ID = "r-" + token()
						}
					}
					topicNames[p.ID+"/"+v.Name] = v.ID
				} else if v.TopicID == "" {
					v.TopicID = topicNames[p.ID+"/"+get("课题名称")]
					if v.TopicID == "" && get("课题名称") != "本单位总体" && get("课题名称") != "" {
						existing, err := fetchModuleRecords(s.db, p.ID)
						if err != nil {
							internal(w, err)
							return
						}
						for _, t := range currentModuleRecords(existing, time.Now().In(exportZone).Format("2006-01-02")) {
							if t.Kind == "topic" && t.Name == get("课题名称") {
								if v.TopicID != "" && v.TopicID != t.ID {
									v.TopicID = ""
									break
								}
								v.TopicID = t.ID
							}
						}
						if v.TopicID == "" {
							entry.Errors = append(entry.Errors, "课题名称不存在或不唯一，请提供课题ID")
						}
					}
				}
				if err := validateModuleRecord(v); err != nil {
					entry.Errors = append(entry.Errors, err.Error())
				}
				if v.ID == "" {
					v.ID = "r-" + token()
				}
				entry.Record = &v
			}
			out = append(out, entry)
			if len(out) > 5000 {
				badRequest(w, "最多导入5000条记录")
				return
			}
		}
	}
	if len(out) == 0 {
		badRequest(w, "没有识别到可导入模块或项目数据")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	_, err = s.applyImport(tx, out, "preview")
	tx.Rollback()
	if err != nil {
		if rowErr, ok := err.(*importRowError); ok {
			for i := range out {
				if out[i].Sheet == rowErr.Sheet && out[i].Row == rowErr.Row {
					out[i].Errors = append(out[i].Errors, rowErr.Message)
				}
			}
		} else {
			badRequest(w, err.Error())
			return
		}
	}
	jsonOut(w, 200, out)
}
func (s *Server) importTemplate(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireImport(w, r); !ok {
		return
	}
	data, e := buildProjectWorkbook(nil, false, true)
	if e != nil {
		internal(w, e)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=collection.xlsx")
	w.Write(data)
}

type importRowError struct {
	Sheet   string
	Row     int
	Message string
}

func (e *importRowError) Error() string {
	return fmt.Sprintf("%s第%d行：%s", e.Sheet, e.Row, e.Message)
}
func rowImportError(item ImportRow, err error) error {
	return &importRowError{item.Sheet, item.Row, err.Error()}
}
func applyImportValues(target any, fields map[string]string) error {
	m := objectMap(target)
	for k, v := range fields {
		if v != "" {
			m[k] = v
		}
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}
func sameImportFields(a, b any, fields []exportField) bool {
	ma, mb := objectMap(a), objectMap(b)
	for _, f := range fields {
		if fmt.Sprint(ma[f.Key]) != fmt.Sprint(mb[f.Key]) {
			return false
		}
	}
	return true
}
func (s *Server) commitImport(w http.ResponseWriter, r *http.Request) {
	u, ok := s.requireImport(w, r)
	if !ok {
		return
	}
	var in struct {
		Items []ImportRow `json:"items"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 12<<20)
	if decode(r, &in) != nil || len(in.Items) == 0 || len(in.Items) > 5000 {
		badRequest(w, "导入数量须为1至5000条")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	result, err := s.applyImport(tx, in.Items, u.ID)
	if err != nil {
		if strings.Contains(err.Error(), "已更新") || strings.Contains(err.Error(), "版本") {
			conflict(w, err.Error())
		} else {
			badRequest(w, err.Error())
		}
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, result)
}
func (s *Server) applyImport(tx *sql.Tx, items []ImportRow, operator string) (map[string]int, error) {
	result := map[string]int{"imported": 0, "created": 0, "unchanged": 0}
	originals := map[string]Project{}
	changedProjects := map[string]bool{}
	now := nowRFC()
	for _, item := range items {
		fail := func(message string) (map[string]int, error) {
			return result, rowImportError(item, fmt.Errorf("%s", message))
		}
		if len(item.Errors) > 0 {
			return fail("预检存在错误，不能写入")
		}
		fields := importFields(item.Sheet)
		if fields == nil {
			return fail("导入模块无效")
		}
		allowed := map[string]bool{}
		for _, f := range fields {
			allowed[f.Key] = true
		}
		for k := range item.Fields {
			if !allowed[k] {
				return fail("导入字段无效：" + k)
			}
		}
		kind := map[string]string{"本单位课题": "topic", "资金要求与使用": "funding", "成果要求与进展": "outcome"}[item.Sheet]
		if kind != "" && (item.Record == nil || item.Record.Kind != kind || item.Issue != nil || item.Progress != nil) {
			return fail("模块内容不匹配")
		}
		if item.Sheet == "问题清单" && (item.Issue == nil || item.Record != nil || item.Progress != nil) {
			return fail("问题内容无效")
		}
		if item.Sheet == "跟进记录" && (item.Progress == nil || item.Record != nil || item.Issue != nil) {
			return fail("跟进内容无效")
		}
		if (item.Sheet == "基本信息" || item.Sheet == "时间信息" || item.Sheet == "项目台账") && (item.Record != nil || item.Issue != nil || item.Progress != nil) {
			return fail("项目内容无效")
		}
		id := item.Project.ID
		if id == "" {
			return fail("项目ID缺失，请重新预检")
		}
		if old, ok := originals[id]; ok {
			if item.Project.Version != old.Version {
				return fail("同一项目版本不一致")
			}
			continue
		}
		p, err := projectByID(tx, id)
		if err == sql.ErrNoRows {
			if item.Exists || item.Project.Version != 0 {
				return fail("项目已删除")
			}
			p = Project{ID: id, ProjectName: item.Project.ProjectName, ProjectStatus: "申报中"}
			for _, other := range items {
				if other.Project.ID == id && (other.Sheet == "基本信息" || other.Sheet == "时间信息" || other.Sheet == "项目台账") {
					p, err = applyProjectFields(p, other.Fields)
					if err != nil {
						return result, rowImportError(other, err)
					}
				}
			}
			if err = validateProject(&p); err != nil {
				return result, rowImportError(item, err)
			}
			if err = s.validateProjectStatus(p.ProjectStatus); err != nil {
				return result, rowImportError(item, err)
			}
			p.ManagerID, err = s.resolveManager("")
			if err != nil {
				return result, err
			}
			p.Version = 1
			p.CreatedBy = operator
			p.UpdatedBy = operator
			p.CreatedAt = now
			p.UpdatedAt = now
			if _, err = insertProjectRecord(tx, p); err != nil {
				return result, rowImportError(item, err)
			}
			if _, err = tx.Exec("INSERT INTO project_workflow_initializations(project_id) VALUES(?)", id); err != nil {
				return result, err
			}
			if err = writeStatusHistory(tx, p, p.ProjectStatus, todayBusiness(), "导入建档", operator); err != nil {
				return result, err
			}
			if err = insertAudit(tx, p.ProjectName, "project", id, "import", operator, nil, p); err != nil {
				return result, err
			}
			result["created"]++
			originals[id] = item.Project
		} else if err != nil {
			return result, err
		} else {
			if p.Version != item.Project.Version {
				return fail("预检后项目已更新，请重新预检")
			}
			originals[id] = p
		}
	}
	// Dependency order is explicit: projects, topics, issues, then linked progress.
	ordered := []ImportRow{}
	for _, sheet := range []string{"项目台账", "基本信息", "时间信息", "本单位课题", "资金要求与使用", "成果要求与进展", "问题清单", "跟进记录"} {
		for _, item := range items {
			if item.Sheet == sheet {
				ordered = append(ordered, item)
			}
		}
	}
	for _, item := range ordered {
		p, err := projectByID(tx, item.Project.ID)
		if err != nil {
			return result, err
		}
		changedRow := true
		if item.Record != nil {
			v := *item.Record
			all, readErr := fetchModuleRecords(tx, p.ID)
			err = readErr
			if err != nil {
				return result, err
			}
			var old *ModuleRecord
			for _, candidate := range all {
				if candidate.ID == v.ID && (old == nil || candidate.Version > old.Version) {
					copy := candidate
					old = &copy
				}
			}
			if old != nil {
				if old.Kind != v.Kind || old.Version != v.Version || old.TopicID != v.TopicID {
					return result, rowImportError(item, fmt.Errorf("明细已更新或关联被修改"))
				}
				v = *old
			} else {
				if v.Version != 0 {
					return result, rowImportError(item, fmt.Errorf("明细不存在"))
				}
				v = ModuleRecord{ID: v.ID, Kind: v.Kind, TopicID: v.TopicID}
			}
			err = applyImportValues(&v, item.Fields)
			if err == nil {
				err = validateModuleRecord(v)
			}
			if err != nil {
				return result, rowImportError(item, err)
			}
			if old != nil && sameImportFields(*old, v, importFields(item.Sheet)) {
				changedRow = false
			} else {
				// An exact duplicate without a stable ID is an unchanged row, never another snapshot.
				if old == nil {
					for _, candidate := range currentModuleRecords(all, todayBusiness()) {
						if candidate.Kind == v.Kind && candidate.TopicID == v.TopicID && sameImportFields(candidate, v, importFields(item.Sheet)) {
							changedRow = false
							break
						}
					}
				}
				if changedRow {
					_, err = saveModule(tx, p, v, operator)
				}
			}
		} else if item.Issue != nil {
			input := *item.Issue
			v := ProjectIssue{ProjectID: p.ID, Status: "未解决", NodeID: input.NodeID, TopicID: input.TopicID}
			var old *ProjectIssue
			if input.ID != 0 {
				previous, e := activityIssue(tx, p.ID, input.ID)
				if e != nil {
					return result, rowImportError(item, e)
				}
				if previous.Version != input.Version {
					return result, rowImportError(item, fmt.Errorf("问题已更新"))
				}
				old = &previous
				v = previous
				if input.NodeID != nil {
					v.NodeID = input.NodeID
				}
				if input.TopicID != "" {
					v.TopicID = input.TopicID
				}
			}
			err = applyImportValues(&v, item.Fields)
			if err == nil {
				err = validateIssue(tx, v)
			}
			if err == nil && v.Status == "已解决" && (old == nil || old.Status != v.Status || old.Resolution != v.Resolution || old.ActualResolveDate != v.ActualResolveDate) {
				err = fmt.Errorf("请通过问题跟进记录解决问题")
			}
			if err == nil && old != nil && sameImportFields(*old, v, issueFields) && jsonString(old.NodeID) == jsonString(v.NodeID) && old.TopicID == v.TopicID {
				changedRow = false
			}
			if err == nil && old == nil {
				activity, e := fetchActivity(tx, p.ID)
				if e != nil {
					return result, e
				}
				for _, candidate := range activity.Issues {
					if sameImportFields(candidate, v, issueFields) && jsonString(candidate.NodeID) == jsonString(v.NodeID) && candidate.TopicID == v.TopicID {
						changedRow = false
						break
					}
				}
			}
			if err == nil && changedRow {
				v.UpdatedBy = operator
				v.UpdatedAt = now
				expected := int64(0)
				if old != nil {
					expected = old.Version
					v.Version++
				} else {
					v.Version = 1
					v.CreatedBy = operator
					v.CreatedAt = now
				}
				err = storeIssue(tx, &v, expected)
				if err == nil {
					err = insertAudit(tx, p.ProjectName, "issue", strconv.FormatInt(v.ID, 10), "import", operator, old, v)
				}
			}
		} else if item.Progress != nil {
			input := *item.Progress
			v := ProgressRecord{ProjectID: p.ID, NodeID: input.NodeID, IssueID: input.IssueID}
			if input.ID != 0 {
				all, e := fetchProgress(tx, p.ID)
				if e != nil {
					return result, e
				}
				found := false
				for _, old := range all {
					if old.ID == input.ID {
						if old.Version != input.Version {
							return result, rowImportError(item, fmt.Errorf("跟进记录已更新"))
						}
						v = old
						found = true
					}
				}
				if !found {
					return result, rowImportError(item, fmt.Errorf("跟进记录不存在"))
				}
				if input.NodeID != nil {
					v.NodeID = input.NodeID
				}
				if input.IssueID != nil {
					v.IssueID = input.IssueID
				}
			}
			old := v
			err = applyImportValues(&v, item.Fields)
			if validDate(v.RecordedAt, true) {
				v.RecordedAt += "T09:00:00+08:00"
			}
			if err == nil {
				err = validProgress(&v)
			}
			if err == nil && strings.TrimSpace(v.CurrentSituation) == "" {
				err = fmt.Errorf("进展内容必填")
			}
			if err == nil && input.ID != 0 && sameImportFields(old, v, progressFields) && jsonString(old.NodeID) == jsonString(v.NodeID) && jsonString(old.IssueID) == jsonString(v.IssueID) {
				changedRow = false
			}
			if err == nil && input.ID == 0 {
				records, e := fetchProgress(tx, p.ID)
				if e != nil {
					return result, e
				}
				for _, candidate := range records {
					if sameImportFields(candidate, v, progressFields) && jsonString(candidate.NodeID) == jsonString(v.NodeID) && jsonString(candidate.IssueID) == jsonString(v.IssueID) {
						changedRow = false
						break
					}
				}
			}
			if err == nil && changedRow {
				err = importProgress(tx, p, v, operator, now)
			}
		} else {
			old := p
			p, err = applyProjectFields(p, item.Fields)
			if err == nil {
				err = s.validateProjectStatus(p.ProjectStatus)
			}
			if err == nil && item.Fields["tags"] != "" {
				before, e := readProjectTags(tx, p.ID)
				if e != nil {
					return result, e
				}
				names := strings.FieldsFunc(item.Fields["tags"], func(r rune) bool { return r == ';' || r == '；' || r == ',' || r == '，' || r == '\n' })
				err = replaceTags(tx, p.ID, names)
				after, e := readProjectTags(tx, p.ID)
				if e != nil {
					return result, e
				}
				changedRow = jsonString(before) != jsonString(after)
			} else {
				changedRow = false
			}
			changedRow = changedRow || !sameImportFields(old, p, importFields(item.Sheet))
			if err == nil && changedRow {
				if p.ProjectStatus != old.ProjectStatus {
					err = writeStatusHistory(tx, p, p.ProjectStatus, todayBusiness(), "导入更新", operator)
				}
				if err == nil {
					err = syncStandardPlanDates(tx, p, operator, now)
				}
				if err == nil {
					_, err = updateProjectRecord(tx, p, p.Version)
				}
				if err == nil {
					err = insertAudit(tx, p.ProjectName, "project", p.ID, "import", operator, old, p)
				}
			}
		}
		if err != nil {
			return result, rowImportError(item, err)
		}
		if changedRow {
			changedProjects[p.ID] = true
			result["imported"]++
		} else {
			result["unchanged"]++
		}
	}
	for id := range changedProjects {
		if _, err := tx.Exec("UPDATE projects SET version=version+1,updated_by=?,updated_at=? WHERE project_id=?", operator, now, id); err != nil {
			return result, err
		}
	}
	for id := range originals {
		p, err := projectByID(tx, id)
		if err != nil {
			return result, err
		}
		if err = autoInitializeAcceptedProject(tx, p, operator, now); err != nil {
			return result, err
		}
	}
	return result, nil
}
func importProgress(tx *sql.Tx, p Project, v ProgressRecord, operator, now string) error {
	if strings.TrimSpace(v.CurrentSituation) == "" {
		return fmt.Errorf("进展内容必填")
	}
	if e := validProgress(&v); e != nil {
		return e
	}
	if e := activityNode(tx, p.ID, v.NodeID); e != nil {
		return e
	}
	if v.IssueID != nil {
		issue, e := activityIssue(tx, p.ID, *v.IssueID)
		if e != nil {
			return e
		}
		if v.RecordedAt[:10] < issue.RaisedDate {
			return fmt.Errorf("跟进日期不能早于问题提出日期")
		}
	}
	v.ProjectID = p.ID
	v.UpdatedBy = operator
	v.UpdatedAt = now
	if v.ID == 0 {
		v.Version = 1
		v.CreatedBy = operator
		v.CreatedAt = now
		res, e := tx.Exec("INSERT INTO project_progress_records(project_id,recorded_at,current_situation,action_taken,action_result,next_plan,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,1)", p.ID, v.RecordedAt, v.CurrentSituation, v.ActionTaken, v.ActionResult, v.NextPlan, operator, now, operator, now)
		if e != nil {
			return e
		}
		v.ID, e = res.LastInsertId()
		if e != nil {
			return e
		}
	} else {
		old, e := scanProgress(tx.QueryRow("SELECT "+progressCols+" FROM project_progress_records WHERE id=? AND project_id=?", v.ID, p.ID))
		if e != nil {
			return e
		}
		if old.Version != v.Version {
			return fmt.Errorf("跟进记录已更新")
		}
		var originalIssue *int64
		e = tx.QueryRow("SELECT issue_id FROM progress_links WHERE record_id=?", v.ID).Scan(&originalIssue)
		if e != nil && e != sql.ErrNoRows {
			return e
		}
		if originalIssue != nil && (v.IssueID == nil || *v.IssueID != *originalIssue) {
			return fmt.Errorf("不能更换已有问题关联")
		}
		if _, e = tx.Exec("UPDATE project_progress_records SET recorded_at=?,current_situation=?,action_taken=?,action_result=?,next_plan=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?", v.RecordedAt, v.CurrentSituation, v.ActionTaken, v.ActionResult, v.NextPlan, operator, now, v.ID, v.Version); e != nil {
			return e
		}
		v.Version++
		v.CreatedBy = old.CreatedBy
		v.CreatedAt = old.CreatedAt
		if v.IssueID != nil {
			issue, err := activityIssue(tx, p.ID, *v.IssueID)
			if err != nil {
				return err
			}
			if issue.Status == "已解决" && issue.ResolutionRecordID == v.ID {
				if v.RecordedAt[:10] > issue.ActualResolveDate {
					return fmt.Errorf("解决记录的业务日期不能晚于实际解决日期")
				}
				before := issue
				issue.Resolution = v.ActionResult
				issue.Version++
				issue.UpdatedBy = operator
				issue.UpdatedAt = now
				if err = validateIssue(tx, issue); err != nil {
					return err
				}
				if err = storeIssue(tx, &issue, before.Version); err != nil {
					return err
				}
				if err = insertAudit(tx, p.ProjectName, "issue", strconv.FormatInt(issue.ID, 10), "import", operator, before, issue); err != nil {
					return err
				}
			}
		}
	}
	if _, e := tx.Exec("INSERT INTO progress_links(record_id,node_id,issue_id) VALUES(?,?,?) ON CONFLICT(record_id) DO UPDATE SET node_id=excluded.node_id,issue_id=excluded.issue_id", v.ID, v.NodeID, v.IssueID); e != nil {
		return e
	}
	return insertAudit(tx, p.ProjectName, "progress", strconv.FormatInt(v.ID, 10), "import", operator, nil, v)
}
