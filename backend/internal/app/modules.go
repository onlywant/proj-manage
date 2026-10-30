package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/shopspring/decimal"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ModuleRecord is the editable projection of typed module entities, never a persistence payload.
type ModuleRecord struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"`
	TopicID         string `json:"topicId"`
	Name            string `json:"name"`
	Number          string `json:"number"`
	Category        string `json:"category"`
	Requirement     string `json:"requirement"`
	Progress        string `json:"progress"`
	ProgressPercent string `json:"progressPercent"`
	Date            string `json:"date"`
	Deadline        string `json:"deadline"`
	Reference       string `json:"reference"`
	NationalBudget  string `json:"nationalBudget"`
	SelfBudget      string `json:"selfBudget"`
	MatchingBudget  string `json:"matchingBudget"`
	NationalActual  string `json:"nationalActual"`
	SelfActual      string `json:"selfActual"`
	MatchingActual  string `json:"matchingActual"`
	Version         int64  `json:"version"`
	UpdatedBy       string `json:"updatedBy"`
	UpdatedAt       string `json:"updatedAt"`
}
type ModuleMeta struct {
	ID        string `json:"id"`
	TopicID   string `json:"topicId"`
	Date      string `json:"date"`
	Version   int64  `json:"version"`
	UpdatedBy string `json:"updatedBy"`
	UpdatedAt string `json:"updatedAt"`
}
type Topic struct {
	ModuleMeta
	Name   string `json:"name"`
	Number string `json:"number"`
}
type FundingRequirement struct {
	ModuleMeta
	National  string `json:"national"`
	Self      string `json:"self"`
	Matching  string `json:"matching"`
	Reference string `json:"reference"`
}
type FundingSnapshot struct {
	ModuleMeta
	National string `json:"national"`
	Self     string `json:"self"`
	Matching string `json:"matching"`
	Progress string `json:"progress"`
}
type OutcomeRequirement struct {
	ModuleMeta
	Category    string `json:"category"`
	Requirement string `json:"requirement"`
	Deadline    string `json:"deadline"`
}
type OutcomeProgress struct {
	ModuleMeta
	RequirementID string `json:"requirementId"`
	Progress      string `json:"progress"`
	Percent       string `json:"percent"`
	Reference     string `json:"reference"`
}

var moduleTables = []string{"project_topics", "funding_requirements", "funding_usage_snapshots", "outcome_requirements", "outcome_progress_records"}

func installModuleSchema(db schemaDatabase) error {
	for _, table := range moduleTables {
		_, e := db.Exec("CREATE TABLE IF NOT EXISTS " + table + "(project_id TEXT NOT NULL REFERENCES projects(project_id) ON DELETE CASCADE,record_id TEXT NOT NULL,version INTEGER NOT NULL,payload TEXT NOT NULL CHECK(json_valid(payload)),PRIMARY KEY(project_id,record_id,version))")
		if e != nil {
			return e
		}
	}
	return nil
}
func readModulePayloads(db businessReader, table, id string) ([]json.RawMessage, error) {
	rows, e := db.Query("SELECT payload FROM "+table+" WHERE project_id=? ORDER BY version,record_id", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []json.RawMessage{}
	for rows.Next() {
		var raw string
		if e = rows.Scan(&raw); e != nil {
			return nil, e
		}
		out = append(out, json.RawMessage(raw))
	}
	return out, rows.Err()
}
func fetchModuleRecords(db businessReader, id string) ([]ModuleRecord, error) {
	out := []ModuleRecord{}
	byKey := map[string]int{}
	for _, table := range moduleTables {
		raws, e := readModulePayloads(db, table, id)
		if e != nil {
			return nil, e
		}
		for _, raw := range raws {
			var meta ModuleMeta
			if e = json.Unmarshal(raw, &meta); e != nil {
				return nil, e
			}
			key := fmt.Sprintf("%s/%d", meta.ID, meta.Version)
			idx, ok := byKey[key]
			if !ok {
				idx = len(out)
				byKey[key] = idx
				out = append(out, ModuleRecord{ID: meta.ID, TopicID: meta.TopicID, Date: meta.Date, Version: meta.Version, UpdatedBy: meta.UpdatedBy, UpdatedAt: meta.UpdatedAt})
			}
			v := &out[idx]
			switch table {
			case "project_topics":
				var t Topic
				if e = json.Unmarshal(raw, &t); e != nil {
					return nil, e
				}
				v.Kind = "topic"
				v.Name = t.Name
				v.Number = t.Number
			case "funding_requirements":
				var f FundingRequirement
				if e = json.Unmarshal(raw, &f); e != nil {
					return nil, e
				}
				v.Kind = "funding"
				v.NationalBudget = f.National
				v.SelfBudget = f.Self
				v.MatchingBudget = f.Matching
				v.Reference = f.Reference
			case "funding_usage_snapshots":
				var f FundingSnapshot
				if e = json.Unmarshal(raw, &f); e != nil {
					return nil, e
				}
				v.Kind = "funding"
				v.NationalActual = f.National
				v.SelfActual = f.Self
				v.MatchingActual = f.Matching
				v.Progress = f.Progress
			case "outcome_requirements":
				var f OutcomeRequirement
				if e = json.Unmarshal(raw, &f); e != nil {
					return nil, e
				}
				v.Kind = "outcome"
				v.Category = f.Category
				v.Requirement = f.Requirement
				v.Deadline = f.Deadline
			case "outcome_progress_records":
				var f OutcomeProgress
				if e = json.Unmarshal(raw, &f); e != nil {
					return nil, e
				}
				v.Kind = "outcome"
				v.Progress = f.Progress
				v.ProgressPercent = f.Percent
				v.Reference = f.Reference
			}
		}
	}
	return out, nil
}

var moduleAmount = regexp.MustCompile(`^\d{1,15}(\.\d{1,6})?$`)

func validateModuleRecord(v ModuleRecord) error {
	if v.Kind != "topic" && v.Kind != "funding" && v.Kind != "outcome" {
		return fmt.Errorf("模块类型无效")
	}
	if v.Kind == "topic" && strings.TrimSpace(v.Name) == "" {
		return fmt.Errorf("课题名称必填")
	}
	if v.Kind == "outcome" && v.TopicID == "" {
		return fmt.Errorf("请选择本单位承担的课题")
	}
	if v.Kind == "outcome" && strings.TrimSpace(v.Requirement) == "" {
		return fmt.Errorf("成果要求内容必填")
	}
	if !validDate(v.Date, v.Kind != "topic") || !validDate(v.Deadline, false) || v.Date > time.Now().In(exportZone).Format("2006-01-02") {
		return fmt.Errorf("数据截至日期无效或晚于今天")
	}
	for _, n := range []string{v.NationalBudget, v.SelfBudget, v.MatchingBudget, v.NationalActual, v.SelfActual, v.MatchingActual} {
		if n != "" && !moduleAmount.MatchString(n) {
			return fmt.Errorf("金额须为非负数，最多15位整数、6位小数；未知留空")
		}
	}
	for _, s := range []string{v.Name, v.Number, v.Category, v.Requirement, v.Progress, v.Reference} {
		if len([]rune(s)) > 10000 {
			return fmt.Errorf("单项文字最多10000字")
		}
	}
	if v.ProgressPercent != "" {
		d, e := decimal.NewFromString(v.ProgressPercent)
		if e != nil || d.IsNegative() || d.GreaterThan(decimal.NewFromInt(100)) {
			return fmt.Errorf("完成百分比须在0至100之间")
		}
	}
	return nil
}
func insertModule(tx *sql.Tx, id string, v ModuleRecord) error {
	m := ModuleMeta{v.ID, v.TopicID, v.Date, v.Version, v.UpdatedBy, v.UpdatedAt}
	payloads := map[string]any{}
	switch v.Kind {
	case "topic":
		payloads["project_topics"] = Topic{m, v.Name, v.Number}
	case "funding":
		payloads["funding_requirements"] = FundingRequirement{m, v.NationalBudget, v.SelfBudget, v.MatchingBudget, v.Reference}
		payloads["funding_usage_snapshots"] = FundingSnapshot{m, v.NationalActual, v.SelfActual, v.MatchingActual, v.Progress}
	case "outcome":
		payloads["outcome_requirements"] = OutcomeRequirement{m, v.Category, v.Requirement, v.Deadline}
		payloads["outcome_progress_records"] = OutcomeProgress{m, v.ID, v.Progress, v.ProgressPercent, v.Reference}
	}
	for _, table := range moduleTables {
		value, ok := payloads[table]
		if !ok {
			continue
		}
		if _, e := tx.Exec("INSERT INTO "+table+"(project_id,record_id,version,payload) VALUES(?,?,?,?)", id, v.ID, v.Version, jsonString(value)); e != nil {
			return e
		}
	}
	return nil
}
func saveModule(tx *sql.Tx, p Project, v ModuleRecord, operator string) (ModuleRecord, error) {
	if v.Kind == "funding" && v.TopicID == "" {
		// Overall usage is derived from topics, including for API and import writes.
		v.NationalActual, v.SelfActual, v.MatchingActual = "", "", ""
	}
	if e := validateModuleRecord(v); e != nil {
		return v, e
	}
	var old *ModuleRecord
	all, e := fetchModuleRecords(tx, p.ID)
	if e != nil {
		return v, e
	}
	if v.ID != "" {
		for _, r := range all {
			if r.ID == v.ID && (old == nil || r.Version > old.Version) {
				copy := r
				old = &copy
			}
		}
		if old == nil && v.Version != 0 {
			return v, fmt.Errorf("明细不存在")
		}
		if old != nil && (old.Version != v.Version || old.Kind != v.Kind || old.TopicID != v.TopicID) {
			return v, fmt.Errorf("明细已更新或关联被修改")
		}
	} else {
		v.ID = "r-" + token()
		v.Version = 0
	}
	if v.TopicID != "" {
		found := false
		for _, r := range all {
			if r.Kind == "topic" && r.ID == v.TopicID {
				found = true
			}
		}
		if !found {
			return v, fmt.Errorf("课题不属于当前项目")
		}
	}
	v.Version++
	v.UpdatedBy = operator
	v.UpdatedAt = nowRFC()
	if e = insertModule(tx, p.ID, v); e == nil {
		e = insertAudit(tx, p.ProjectName, v.Kind, v.ID, "save", operator, old, v)
	}
	return v, e
}
func (s *Server) saveModuleRecord(w http.ResponseWriter, r *http.Request) {
	u, _ := s.auth(r)
	p, e := projectByID(s.db, r.URL.Query().Get("projectId"))
	if e != nil {
		notFound(w, "项目不存在")
		return
	}
	var in struct {
		Version int64        `json:"version"`
		Record  ModuleRecord `json:"record"`
	}
	if decode(r, &in) != nil {
		badRequest(w, "模块内容无效")
		return
	}
	kind := map[string]string{"topics": "topic", "funding": "funding", "outcomes": "outcome"}[r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]]
	if kind != in.Record.Kind {
		badRequest(w, "模块类型不匹配")
		return
	}
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec("UPDATE projects SET version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND version=?", u.ID, nowRFC(), p.ID, in.Version)
	if e != nil {
		internal(w, e)
		return
	}
	if !changed(res) {
		conflict(w, "项目已更新，请刷新后重试")
		return
	}
	v, e := saveModule(tx, p, in.Record, u.ID)
	if e != nil {
		if strings.Contains(e.Error(), "已更新") {
			conflict(w, e.Error())
		} else {
			badRequest(w, e.Error())
		}
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, v)
}
func currentModuleRecords(all []ModuleRecord, asOf string) []ModuleRecord {
	latest := map[string]ModuleRecord{}
	for _, v := range all {
		if v.Date != "" && v.Date > asOf {
			continue
		}
		old, ok := latest[v.ID]
		if !ok || v.Date > old.Date || v.Date == old.Date && v.Version > old.Version {
			latest[v.ID] = v
		}
	}
	out := []ModuleRecord{}
	for _, v := range latest {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
func currentFunding(all []ModuleRecord, asOf string) []ModuleRecord {
	byTopic := map[string]ModuleRecord{}
	for _, v := range currentModuleRecords(all, asOf) {
		if v.Kind != "funding" {
			continue
		}
		old, ok := byTopic[v.TopicID]
		if !ok || v.Date > old.Date || v.Date == old.Date && (v.UpdatedAt > old.UpdatedAt || v.UpdatedAt == old.UpdatedAt && v.Version > old.Version) {
			byTopic[v.TopicID] = v
		}
	}
	out := []ModuleRecord{}
	for _, v := range byTopic {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TopicID < out[j].TopicID })
	return out
}

// overallFunding retains the unit's requirements and derives usage from each
// topic's latest snapshot. Missing amounts remain unknown rather than zero.
func overallFunding(all []ModuleRecord, asOf string) ModuleRecord {
	result := ModuleRecord{Kind: "funding"}
	byTopic := map[string]ModuleRecord{}
	for _, record := range currentFunding(all, asOf) {
		if record.TopicID == "" {
			result = record
		} else {
			byTopic[record.TopicID] = record
		}
	}
	topics := []ModuleRecord{}
	for _, record := range currentModuleRecords(all, asOf) {
		if record.Kind == "topic" {
			topics = append(topics, byTopic[record.ID])
		}
	}
	sum := func(amount func(ModuleRecord) string) string {
		if len(topics) == 0 {
			return ""
		}
		total := decimal.Zero
		for _, record := range topics {
			value, err := decimal.NewFromString(amount(record))
			if err != nil {
				return ""
			}
			total = total.Add(value)
		}
		return total.String()
	}
	result.NationalActual = sum(func(r ModuleRecord) string { return r.NationalActual })
	result.SelfActual = sum(func(r ModuleRecord) string { return r.SelfActual })
	result.MatchingActual = sum(func(r ModuleRecord) string { return r.MatchingActual })
	result.Date = asOf
	return result
}
