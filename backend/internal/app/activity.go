package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Progress uses the existing status record, with optional node and issue links.
type ProgressRecord struct {
	StatusRecord
	NodeID  *int64 `json:"nodeId"`
	IssueID *int64 `json:"issueId"`
}

type ProjectIssue struct {
	ID                 int64  `json:"id"`
	ProjectID          string `json:"projectId"`
	NodeID             *int64 `json:"nodeId"`
	TopicID            string `json:"topicId"`
	Description        string `json:"description"`
	RaisedDate         string `json:"raisedDate"`
	Impact             string `json:"impact"`
	Owner              string `json:"owner"`
	PlannedResolveDate string `json:"plannedResolveDate"`
	Measures           string `json:"measures"`
	Status             string `json:"status"`
	ActualResolveDate  string `json:"actualResolveDate"`
	Resolution         string `json:"resolution"`
	ResolutionRecordID int64  `json:"resolutionRecordId"`
	CreatedBy          string `json:"createdBy"`
	CreatedAt          string `json:"createdAt"`
	UpdatedBy          string `json:"updatedBy"`
	UpdatedAt          string `json:"updatedAt"`
	Version            int64  `json:"version"`
}

func (s *Server) installActivitySchema() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS project_issues(
 id INTEGER PRIMARY KEY AUTOINCREMENT, project_id TEXT NOT NULL,
 payload TEXT NOT NULL CHECK(json_valid(payload)), version INTEGER NOT NULL DEFAULT 1);
 CREATE INDEX IF NOT EXISTS idx_issues_project ON project_issues(project_id);
 CREATE TABLE IF NOT EXISTS progress_links(
 status_id INTEGER PRIMARY KEY REFERENCES project_status_records(id) ON DELETE CASCADE,
 node_id INTEGER REFERENCES plan_nodes(id) ON DELETE SET NULL,
 issue_id INTEGER REFERENCES project_issues(id));
 CREATE INDEX IF NOT EXISTS idx_progress_links_node ON progress_links(node_id);
 CREATE INDEX IF NOT EXISTS idx_progress_links_issue ON progress_links(issue_id);
 CREATE TRIGGER IF NOT EXISTS delete_project_issues AFTER DELETE ON projects BEGIN
 DELETE FROM progress_links WHERE issue_id IN (SELECT id FROM project_issues WHERE project_id=OLD.project_id);
 DELETE FROM project_issues WHERE project_id=OLD.project_id; END;`)
	return err
}

func (s *Server) activityRoutes() {
	s.mux.HandleFunc("GET /api/project/activity", s.requireProjectDate(s.projectActivity))
	s.mux.HandleFunc("POST /api/project/activity", s.requireProjectDate(s.saveProgressRecord))
	s.mux.HandleFunc("PUT /api/project/issues/{id}", s.requireProjectDate(s.updateProjectIssue))
}

func (s *Server) projectActivity(w http.ResponseWriter, r *http.Request) {
	p, err := s.getProject(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if err != nil {
		notFound(w, "项目不存在")
		return
	}
	statuses, err := s.fetchStatuses(p.ProjectName, p.SuccessDate)
	if err != nil {
		internal(w, err)
		return
	}
	rows, err := s.db.Query(`SELECT l.status_id,l.node_id,l.issue_id FROM progress_links l JOIN project_status_records s ON s.id=l.status_id WHERE s.project_name=?`, p.ProjectName)
	if err != nil {
		internal(w, err)
		return
	}
	links := map[int64]ProgressRecord{}
	for rows.Next() {
		var id int64
		var v ProgressRecord
		if err = rows.Scan(&id, &v.NodeID, &v.IssueID); err != nil {
			rows.Close()
			internal(w, err)
			return
		}
		links[id] = v
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		internal(w, err)
		return
	}
	records := make([]ProgressRecord, 0, len(statuses))
	for _, v := range statuses {
		linked := links[v.ID]
		linked.StatusRecord = v
		records = append(records, linked)
	}
	issues := []ProjectIssue{}
	rows, err = s.db.Query("SELECT id,payload,version FROM project_issues WHERE project_id=? ORDER BY id DESC", p.ID)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var v ProjectIssue
		var raw string
		var id, version int64
		if err = rows.Scan(&id, &raw, &version); err != nil {
			internal(w, err)
			return
		}
		if err = json.Unmarshal([]byte(raw), &v); err != nil {
			internal(w, err)
			return
		}
		v.ID, v.Version = id, version
		issues = append(issues, v)
	}
	if err = rows.Err(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, map[string]any{"records": records, "issues": issues})
}

func activityNode(tx *sql.Tx, projectID string, id *int64) error {
	if id == nil {
		return nil
	}
	var found int
	if *id < 1 || tx.QueryRow(`SELECT 1 FROM plan_nodes n JOIN project_plans p ON p.id=n.plan_id WHERE n.id=? AND p.project_id=?`, *id, projectID).Scan(&found) != nil {
		return fmt.Errorf("关联节点不属于当前项目")
	}
	return nil
}

func activityIssue(tx *sql.Tx, projectID string, id int64) (ProjectIssue, error) {
	var v ProjectIssue
	var raw string
	err := tx.QueryRow("SELECT payload,version FROM project_issues WHERE id=? AND project_id=?", id, projectID).Scan(&raw, &v.Version)
	if err != nil {
		return v, fmt.Errorf("关联问题不属于当前项目")
	}
	version := v.Version
	err = json.Unmarshal([]byte(raw), &v)
	v.ID, v.Version = id, version
	return v, err
}

func validateIssue(tx *sql.Tx, v ProjectIssue) error {
	if strings.TrimSpace(v.Description) == "" {
		return fmt.Errorf("请填写问题描述")
	}
	if !validDate(v.RaisedDate, true) || v.RaisedDate > time.Now().Format("2006-01-02") || !validDate(v.PlannedResolveDate, false) {
		return fmt.Errorf("问题日期无效，提出日期不能晚于今天")
	}
	if v.PlannedResolveDate != "" && v.PlannedResolveDate < v.RaisedDate {
		return fmt.Errorf("计划解决日期不能早于提出日期")
	}
	if v.Status != "未解决" && v.Status != "处理中" && v.Status != "已解决" {
		return fmt.Errorf("问题状态无效")
	}
	if v.Status == "已解决" && (!validDate(v.ActualResolveDate, true) || v.ActualResolveDate < v.RaisedDate || v.ActualResolveDate > time.Now().Format("2006-01-02") || strings.TrimSpace(v.Resolution) == "") {
		return fmt.Errorf("解决问题须填写处理结果和不早于提出日期、不晚于今天的实际解决日期")
	}
	if err := activityNode(tx, v.ProjectID, v.NodeID); err != nil {
		return err
	}
	if v.TopicID != "" {
		var found int
		err := tx.QueryRow(`SELECT 1 FROM detail_record_revisions WHERE project_id=? AND record_id=? AND kind='topic' LIMIT 1`, v.ProjectID, v.TopicID).Scan(&found)
		if err != nil {
			return fmt.Errorf("关联课题不属于当前项目")
		}
	}
	return nil
}

func storeIssue(tx *sql.Tx, v *ProjectIssue, expected int64) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if v.ID == 0 {
		res, e := tx.Exec("INSERT INTO project_issues(project_id,payload,version) VALUES(?,?,1)", v.ProjectID, string(raw))
		if e != nil {
			return e
		}
		v.ID, err = res.LastInsertId()
		return err
	}
	res, err := tx.Exec("UPDATE project_issues SET payload=?,version=version+1 WHERE id=? AND version=?", string(raw), v.ID, expected)
	if err == nil && !changed(res) {
		return fmt.Errorf("问题已被其他用户修改，请刷新后重试")
	}
	return err
}

func (s *Server) saveProgressRecord(w http.ResponseWriter, r *http.Request) {
	u, _ := s.auth(r)
	p, err := s.getProject(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if err != nil {
		notFound(w, "项目不存在")
		return
	}
	var in struct {
		Record            ProgressRecord `json:"record"`
		NewIssue          *ProjectIssue  `json:"newIssue"`
		ResolveIssue      bool           `json:"resolveIssue"`
		ActualResolveDate string         `json:"actualResolveDate"`
		IssueVersion      int64          `json:"issueVersion"`
	}
	if decode(r, &in) != nil {
		badRequest(w, "进展数据无效")
		return
	}
	v := in.Record
	v.ProjectName, v.SuccessDate = p.ProjectName, p.SuccessDate
	if strings.TrimSpace(v.CurrentSituation) == "" {
		badRequest(w, "请填写本次进展")
		return
	}
	if err = validStatus(&v.StatusRecord); err != nil {
		badRequest(w, err.Error())
		return
	}
	if v.RecordedAt[:10] > time.Now().Format("2006-01-02") {
		badRequest(w, "业务日期不能晚于今天")
		return
	}
	if in.NewIssue != nil && v.IssueID != nil {
		badRequest(w, "新问题和已有问题不能同时关联")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	if err = activityNode(tx, p.ID, v.NodeID); err != nil {
		badRequest(w, err.Error())
		return
	}
	now := nowRFC()
	var issue *ProjectIssue
	var beforeIssue *ProjectIssue
	issueChanged := false
	if in.NewIssue != nil {
		n := *in.NewIssue
		n.ID = 0
		n.ProjectID = p.ID
		n.NodeID = v.NodeID
		n.Status = "未解决"
		n.RaisedDate = v.RecordedAt[:10]
		n.ActualResolveDate = ""
		n.Resolution = ""
		n.CreatedBy, n.UpdatedBy, n.CreatedAt, n.UpdatedAt, n.Version = u.ID, u.ID, now, now, 1
		if err = validateIssue(tx, n); err != nil {
			badRequest(w, err.Error())
			return
		}
		if err = storeIssue(tx, &n, 0); err != nil {
			internal(w, err)
			return
		}
		issue = &n
		v.IssueID = &n.ID
	} else if v.IssueID != nil {
		n, e := activityIssue(tx, p.ID, *v.IssueID)
		if e != nil {
			badRequest(w, e.Error())
			return
		}
		issue = &n
		copy := n
		beforeIssue = &copy
	}
	if issue != nil && beforeIssue != nil && in.IssueVersion != issue.Version {
		conflict(w, "问题已被其他用户修改，请刷新后重试")
		return
	}
	if in.ResolveIssue {
		if issue == nil || in.NewIssue != nil {
			badRequest(w, "请选择需要解决的已有问题")
			return
		}
		if issue.Version != in.IssueVersion {
			conflict(w, "问题已被其他用户修改，请刷新后重试")
			return
		}
		if issue.Status == "已解决" {
			badRequest(w, "问题已经解决")
			return
		}
		issue.Status = "已解决"
		issue.Resolution = v.ActionResult
		issue.ActualResolveDate = in.ActualResolveDate
		issue.UpdatedBy = u.ID
		issue.UpdatedAt = now
		issue.Version++
		if v.RecordedAt[:10] < issue.RaisedDate || issue.ActualResolveDate < v.RecordedAt[:10] {
			badRequest(w, "解决日期不能早于本次跟进日期")
			return
		}
		if err = validateIssue(tx, *issue); err != nil {
			badRequest(w, err.Error())
			return
		}
		issueChanged = true
	}
	if issue != nil && v.RecordedAt[:10] < issue.RaisedDate {
		badRequest(w, "跟进日期不能早于问题提出日期")
		return
	}
	v.UpdatedBy, v.UpdatedAt = u.ID, now
	var before *ProgressRecord
	if v.ID == 0 {
		v.CreatedBy, v.CreatedAt, v.Version = u.ID, now, 1
		res, e := tx.Exec(`INSERT INTO project_status_records(project_name,project_success_date,recorded_at,stage,risk_level,needs_attention,current_situation,risk_description,action_taken,action_result,next_plan,risk_closed_date,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, v.ProjectName, v.SuccessDate, v.RecordedAt, v.Stage, v.RiskLevel, v.NeedsAttention, v.CurrentSituation, v.RiskDescription, v.ActionTaken, v.ActionResult, v.NextPlan, v.RiskClosedDate, u.ID, now, u.ID, now)
		if e != nil {
			internal(w, e)
			return
		}
		v.ID, err = res.LastInsertId()
	} else {
		old, e := scanStatus(tx.QueryRow("SELECT "+statusCols+" FROM project_status_records WHERE id=? AND project_name=?", v.ID, p.ProjectName))
		if e != nil {
			notFound(w, "进展记录不存在")
			return
		}
		oldRecord := ProgressRecord{StatusRecord: old}
		e = tx.QueryRow("SELECT node_id,issue_id FROM progress_links WHERE status_id=?", v.ID).Scan(&oldRecord.NodeID, &oldRecord.IssueID)
		if e != nil && e != sql.ErrNoRows {
			internal(w, e)
			return
		}
		before = &oldRecord
		if oldRecord.IssueID != nil && (v.IssueID == nil || *oldRecord.IssueID != *v.IssueID) {
			badRequest(w, "已关联问题的跟进不能移除或更换问题")
			return
		}
		v.CreatedBy, v.CreatedAt = old.CreatedBy, old.CreatedAt
		v.Stage, v.RiskLevel, v.NeedsAttention, v.RiskDescription, v.RiskClosedDate = old.Stage, old.RiskLevel, old.NeedsAttention, old.RiskDescription, old.RiskClosedDate
		if in.ResolveIssue {
			badRequest(w, "请通过新增跟进解决问题，保留原有历史")
			return
		}
		if issue != nil && issue.Status == "已解决" && issue.ResolutionRecordID == v.ID {
			issue.Resolution = v.ActionResult
			issue.UpdatedBy = u.ID
			issue.UpdatedAt = now
			issue.Version++
			if v.RecordedAt[:10] > issue.ActualResolveDate {
				badRequest(w, "解决记录的业务日期不能晚于实际解决日期")
				return
			}
			if err = validateIssue(tx, *issue); err != nil {
				badRequest(w, err.Error())
				return
			}
			issueChanged = true
		}
		res, e := tx.Exec(`UPDATE project_status_records SET recorded_at=?,current_situation=?,action_taken=?,action_result=?,next_plan=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, v.RecordedAt, v.CurrentSituation, v.ActionTaken, v.ActionResult, v.NextPlan, u.ID, now, v.ID, v.Version)
		if e != nil {
			internal(w, e)
			return
		}
		if !changed(res) {
			conflict(w, "进展已被其他用户修改，请刷新后重试")
			return
		}
		v.Version++
	}
	if err != nil {
		internal(w, err)
		return
	}
	if issueChanged {
		if in.ResolveIssue {
			issue.ResolutionRecordID = v.ID
		}
		if err = storeIssue(tx, issue, in.IssueVersion); err != nil {
			internal(w, err)
			return
		}
	}
	if _, err = tx.Exec(`INSERT INTO progress_links(status_id,node_id,issue_id) VALUES(?,?,?) ON CONFLICT(status_id) DO UPDATE SET node_id=excluded.node_id,issue_id=excluded.issue_id`, v.ID, v.NodeID, v.IssueID); err != nil {
		internal(w, err)
		return
	}
	action := "create"
	if before != nil {
		action = "update"
	}
	if err = insertAudit(tx, p.ProjectName, "status", strconv.FormatInt(v.ID, 10), action, u.ID, before, v); err != nil {
		internal(w, err)
		return
	}
	if issue != nil && (in.NewIssue != nil || issueChanged) {
		action = "create"
		if beforeIssue != nil {
			action = "update"
		}
		if err = insertAudit(tx, p.ProjectName, "issue", strconv.FormatInt(issue.ID, 10), action, u.ID, beforeIssue, issue); err != nil {
			internal(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, v)
}

func (s *Server) updateProjectIssue(w http.ResponseWriter, r *http.Request) {
	u, _ := s.auth(r)
	p, err := s.getProject(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if err != nil {
		notFound(w, "项目不存在")
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var v ProjectIssue
	if decode(r, &v) != nil {
		badRequest(w, "问题数据无效")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	old, err := activityIssue(tx, p.ID, id)
	if err != nil {
		notFound(w, "问题不存在")
		return
	}
	if v.Version != old.Version {
		conflict(w, "问题已被其他用户修改，请刷新后重试")
		return
	}
	// Resolution is recorded through progress so the issue always has its supporting history.
	if v.Status == "已解决" && old.Status != "已解决" {
		badRequest(w, "请通过追加跟进填写解决结果")
		return
	}
	v.ID, v.ProjectID, v.NodeID, v.RaisedDate, v.CreatedBy, v.CreatedAt = id, p.ID, old.NodeID, old.RaisedDate, old.CreatedBy, old.CreatedAt
	v.ResolutionRecordID = old.ResolutionRecordID
	if old.Status == "已解决" {
		v.Status, v.Resolution, v.ActualResolveDate = old.Status, old.Resolution, old.ActualResolveDate
	}
	v.UpdatedBy, v.UpdatedAt, v.Version = u.ID, nowRFC(), old.Version+1
	if err = validateIssue(tx, v); err != nil {
		badRequest(w, err.Error())
		return
	}
	if err = storeIssue(tx, &v, old.Version); err != nil {
		internal(w, err)
		return
	}
	if err = insertAudit(tx, p.ProjectName, "issue", strconv.FormatInt(id, 10), "update", u.ID, old, v); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, v)
}
