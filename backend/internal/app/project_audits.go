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

func (s *Server) ensureProjectIdentityColumns() error {
	for _, table := range []string{"projects", "audit_logs"} {
		var exists int
		if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name='project_id'", table).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			if _, err := s.db.Exec("ALTER TABLE " + table + " ADD COLUMN project_id TEXT NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
	}
	_, err := s.db.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_projects_id ON projects(project_id) WHERE project_id<>''")
	return err
}

type AuditEntry struct {
	Changes      []AuditChange   `json:"changes"`
	ID           int64           `json:"id"`
	ObjectType   string          `json:"objectType"`
	RecordKey    string          `json:"recordKey"`
	Action       string          `json:"action"`
	Operator     string          `json:"operator"`
	OperatorName string          `json:"operatorName"`
	OperatedAt   string          `json:"operatedAt"`
	Before       json.RawMessage `json:"before"`
	After        json.RawMessage `json:"after"`
}

func (s *Server) projectAudits(w http.ResponseWriter, r *http.Request) {
	p, err := s.getProject(r.URL.Query().Get("projectName"), requestProjectDate(r))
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
	models := map[string]any{"project": Project{}, "milestone": Milestone{}, "requirement": Requirement{}, "actual": Actual{}, "status": StatusRecord{}}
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
	if kind == "status" {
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

func auditFieldDisplay(key string, value any) string {
	if raw, ok := value.(string); ok {
		translations := map[string]map[string]string{
			"metricCode":          {"funding": "经费", "outcome": "成果"},
			"fundingSource":       {"national": "国拨", "self": "自筹", "matching": "国网配套"},
			"targetMode":          {"cumulative": "累计目标", "period": "区间增量"},
			"comparison":          {"gte": "大于等于", "lte": "小于等于", "eq": "等于"},
			"calculationStrategy": {"LATEST_CUMULATIVE_TARGET": "最新累计目标", "SUM_PERIOD_TARGETS": "区间目标求和"},
		}
		if label := translations[key][raw]; label != "" {
			return label
		}
	}
	return auditDisplay(value)
}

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
