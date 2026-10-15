package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

func (s *Server) projectAudits(w http.ResponseWriter, r *http.Request) {
	p, err := projectByID(s.db, r.URL.Query().Get("projectId"))
	if err != nil {
		notFound(w, "项目不存在")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 200 {
		limit = 50
	}
	before, _ := strconv.ParseInt(r.URL.Query().Get("beforeId"), 10, 64)
	rows, err := s.db.Query(`SELECT a.id,a.object_type,a.record_key,a.action,COALESCE(u.username,a.operator),COALESCE(u.name,a.operator),a.operated_at,a.before_json,a.after_json FROM audit_logs a LEFT JOIN users u ON u.id=a.operator WHERE a.project_id=? AND (?=0 OR a.id<?) ORDER BY a.id DESC LIMIT ?`, p.ID, before, before, limit)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	items := []AuditEntry{}
	for rows.Next() {
		var item AuditEntry
		var previous, next *string
		if err = rows.Scan(&item.ID, &item.ObjectType, &item.RecordKey, &item.Action, &item.Operator, &item.OperatorName, &item.OperatedAt, &previous, &next); err != nil {
			internal(w, err)
			return
		}
		if previous != nil {
			item.Before = json.RawMessage(*previous)
		}
		if next != nil {
			item.After = json.RawMessage(*next)
		}
		item.Changes = auditChanges(item.ObjectType, item.Before, item.After)
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, items)
}

type AuditChange struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

func auditChanges(kind string, before, after json.RawMessage) []AuditChange {
	models := map[string]any{"project": Project{}, "progress": ProgressRecord{}, "topic": ModuleRecord{}, "funding": ModuleRecord{}, "outcome": ModuleRecord{}}
	t := reflect.TypeOf(models[kind])
	labels := map[string]string{}
	if t != nil {
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			labels[strings.Split(f.Tag.Get("json"), ",")[0]] = exportLabels[f.Name]
		}
	}
	if kind == "issue" {
		labels = map[string]string{"description": "问题描述", "raisedDate": "提出日期", "topicId": "关联课题", "nodeId": "发现节点", "impact": "影响", "owner": "责任人", "plannedResolveDate": "计划解决日期", "measures": "解决措施", "status": "问题状态", "actualResolveDate": "实际解决日期", "resolution": "解决结果"}
	}
	if kind == "progress" {
		labels["nodeId"], labels["issueId"] = "关联节点", "关联问题"
	}
	previous, next := map[string]any{}, map[string]any{}
	_ = json.Unmarshal(before, &previous)
	_ = json.Unmarshal(after, &next)
	keys := map[string]bool{}
	for key := range previous {
		keys[key] = true
	}
	for key := range next {
		keys[key] = true
	}
	names := []string{}
	for key := range keys {
		if labels[key] != "" && key != "projectId" && key != "id" && key != "version" && key != "createdBy" && key != "createdAt" && key != "updatedBy" && key != "updatedAt" {
			names = append(names, key)
		}
	}
	sort.Strings(names)
	changes := []AuditChange{}
	for _, key := range names {
		if !reflect.DeepEqual(previous[key], next[key]) {
			changes = append(changes, AuditChange{labels[key], auditFieldDisplay(key, previous[key]), auditFieldDisplay(key, next[key])})
		}
	}
	return changes
}

func auditFieldDisplay(key string, value any) string { return auditDisplay(value) }

func auditDisplay(value any) string {
	if value == nil || value == "" {
		return "未填写"
	}
	if b, ok := value.(bool); ok {
		if b {
			return "是"
		}
		return "否"
	}
	return fmt.Sprint(value)
}
