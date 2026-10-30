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
	query := `SELECT a.id,a.object_type,a.record_key,a.action,COALESCE(u.username,a.operator),COALESCE(u.name,a.operator),a.operated_at,a.before_json,a.after_json FROM audit_logs a LEFT JOIN users u ON u.id=a.operator WHERE a.project_id=? AND (?=0 OR a.id<?)`
	args := []any{p.ID, before, before}
	for _, filter := range []struct{ key, clause string }{
		{"objectType", "a.object_type=?"}, {"action", "a.action=?"},
		{"operator", "(instr(COALESCE(u.username,a.operator),?)>0 OR instr(COALESCE(u.name,a.operator),?)>0)"},
		{"from", "substr(a.operated_at,1,10)>=?"}, {"to", "substr(a.operated_at,1,10)<=?"},
	} {
		if value := strings.TrimSpace(r.URL.Query().Get(filter.key)); value != "" {
			if (filter.key == "from" || filter.key == "to") && !validDate(value, true) {
				badRequest(w, "筛选日期无效")
				return
			}
			query += " AND " + filter.clause
			args = append(args, value)
			if filter.key == "operator" {
				args = append(args, value)
			}
		}
	}
	args = append(args, limit)
	rows, err := s.db.Query(query+" ORDER BY a.id DESC LIMIT ?", args...)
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
	if kind == "tags" {
		previous, next := auditDisplayJSON(before), auditDisplayJSON(after)
		if previous == next {
			return []AuditChange{}
		}
		return []AuditChange{{"项目标签", previous, next}}
	}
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
	if kind == "project" {
		for key, label := range map[string]string{"serialNo": "序号", "managerId": "负责人账号", "region": "区域", "chokePoint": "卡点", "broadImpact": "总体影响", "externalSupportDepartment": "外部支持部门", "undertakingCompany": "承担公司", "technicalDirection": "技术方向", "matchingFunding": "配套资金"} {
			labels[key] = label
		}
	}
	if kind == "plan_node" || kind == "plan_action" || kind == "workflow_followup" || kind == "workflow_status" || kind == "project_plan" {
		labels = map[string]string{
			"name": "名称", "phase": "阶段", "sortOrder": "顺序", "plannedEndDate": "计划完成日期", "actualStartDate": "实际开始日期", "actualEndDate": "实际完成日期", "status": "状态", "completionResult": "完成结果", "completionEvidence": "完成依据", "blockedReason": "阻塞原因", "cancelledReason": "跳过原因", "eventReason": "新增原因", "applicationResult": "申报结果", "executionChoice": "执行选择", "reason": "原因", "result": "结果", "nextPlan": "下一步计划", "reference": "依据引用", "plannedDate": "计划跟进日期", "actualDate": "实际日期", "effectiveDate": "生效日期", "months": "跟进周期（月）", "start": "跟进开始日期", "followups": "周期跟进安排", "acceptanceDate": "验收日期", "evaluation": "评价状态", "stage": "初始化阶段", "lastCompletedCode": "最近完成节点", "evaluationCompleted": "已完成评价", "applicationFailed": "申报失败", "terminated": "已终止", "evidence": "依据", "confirmReset": "确认重置流程",
		}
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

func auditDisplayJSON(raw json.RawMessage) string {
	var value any
	_ = json.Unmarshal(raw, &value)
	return auditDisplay(value)
}

func auditDisplay(value any) string {
	if value == nil {
		return "未填写"
	}
	if values, ok := value.([]any); ok {
		parts := []string{}
		for _, item := range values {
			if tag, ok := item.(map[string]any); ok && tag["name"] != nil {
				item = tag["name"]
			}
			parts = append(parts, auditDisplay(item))
		}
		if len(parts) == 0 {
			return "未填写"
		}
		return strings.Join(parts, "；")
	}
	if _, ok := value.(map[string]any); ok {
		raw, _ := json.MarshalIndent(value, "", "  ")
		return string(raw)
	}
	if value == "" {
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
