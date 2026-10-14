package app

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
)

// Existing imports, including projects with maintained plans, get one explicit reset.
// The marker survives restarts so confirmed projects are never initialized twice.
func (s *Server) installWorkflowInitializationSchema() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS project_workflow_initializations(
 project_id TEXT PRIMARY KEY,
 initialized INTEGER NOT NULL DEFAULT 0);
 CREATE TRIGGER IF NOT EXISTS delete_project_workflow_initialization AFTER DELETE ON projects BEGIN
 DELETE FROM project_workflow_initializations WHERE project_id=OLD.project_id; END;
 INSERT OR IGNORE INTO project_workflow_initializations(project_id)
 SELECT DISTINCT p.project_id FROM projects p JOIN audit_logs a
 ON a.project_id=p.project_id OR (a.project_id='' AND a.project_name=p.project_name)
 WHERE a.object_type='project' AND a.action='import' AND a.before_json IS NULL;`)
	return err
}

func workflowInitializationRequired(db businessReader, projectID string) (bool, error) {
	var required bool
	err := db.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM project_plans WHERE project_id=?)
 OR EXISTS(SELECT 1 FROM project_workflow_initializations WHERE project_id=? AND initialized=0)`, projectID, projectID).Scan(&required)
	return required, err
}

type workflowInitializationInput struct {
	ProjectID       string `json:"projectId"`
	Stage           string `json:"stage"`
	ExecutionChoice string `json:"executionChoice"`
	ActualDate      string `json:"actualDate"`
	Result          string `json:"result"`
	Evidence        string `json:"evidence"`
	Version         int64  `json:"version"`
	ConfirmReset    bool   `json:"confirmReset"`
}

func (s *Server) initializeWorkflowFromStage(w http.ResponseWriter, r *http.Request) {
	var in workflowInitializationInput
	if decode(r, &in) != nil || in.ProjectID == "" {
		badRequest(w, "请选择项目")
		return
	}
	u, _ := s.auth(r)
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	p, err := scanProject(tx.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_id=?", in.ProjectID))
	if err == sql.ErrNoRows {
		notFound(w, "项目不存在")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	var pending bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM project_workflow_initializations WHERE project_id=? AND initialized=0)", p.ID).Scan(&pending); err != nil {
		internal(w, err)
		return
	}
	var exists bool
	if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM project_plans WHERE project_id=?)", p.ID).Scan(&exists); err != nil {
		internal(w, err)
		return
	}
	if exists && !pending {
		conflict(w, "项目已初始化，不能重复生成流程")
		return
	}
	if pending && (in.Stage == "" || !in.ConfirmReset) {
		badRequest(w, "请确认历史起点及清除旧流程记录")
		return
	}
	if pending && in.Version != p.Version {
		conflict(w, "项目已修改，请刷新后重新确认初始化")
		return
	}
	if in.Stage == "" {
		in.Stage = "application"
	}
	if !map[string]bool{"accepted": true, "acceptance": true, "execution": true, "application_success": true, "application": true}[in.Stage] {
		badRequest(w, "请选择项目当前进度")
		return
	}
	if in.Stage == "application_success" && !map[string]bool{"待确认": true, "需要执行": true, "无需执行": true}[in.ExecutionChoice] {
		badRequest(w, "请选择是否需要后续执行")
		return
	}
	if !validDate(in.ActualDate, false) || in.ActualDate > time.Now().Format("2006-01-02") {
		badRequest(w, "实际日期无效或晚于今天")
		return
	}
	in.Result, in.Evidence = strings.TrimSpace(in.Result), strings.TrimSpace(in.Evidence)
	if (in.Stage == "accepted" || in.Stage == "application_success") && in.Result == "" {
		badRequest(w, "请填写已确认的历史结果")
		return
	}
	if pending {
		// User explicitly requested removal of previous workflow and business records.
		for _, q := range []string{
			`DELETE FROM progress_links WHERE status_id IN (SELECT id FROM project_status_records WHERE project_name=?) OR issue_id IN (SELECT id FROM project_issues WHERE project_id=(SELECT project_id FROM projects WHERE project_name=?))`,
			`DELETE FROM project_status_records WHERE project_name=?`,
			`DELETE FROM project_issues WHERE project_id=(SELECT project_id FROM projects WHERE project_name=?)`,
			`DELETE FROM project_plans WHERE project_id=(SELECT project_id FROM projects WHERE project_name=?)`,
			`DELETE FROM audit_logs WHERE (project_id=(SELECT project_id FROM projects WHERE project_name=?) OR (project_id='' AND project_name=?)) AND object_type IN ('project_plan','plan_node','plan_action','workflow_status','workflow_followup','issue','status')`,
		} {
			args := []any{p.ProjectName}
			if strings.Contains(q, "OR issue_id") || strings.Contains(q, "DELETE FROM audit_logs") {
				args = append(args, p.ProjectName)
			}
			if _, err = tx.Exec(q, args...); err != nil {
				internal(w, err)
				return
			}
		}
	}
	now := nowPlan()
	specs := applicationNodes
	status, appResult, choice := "申报中", "", ""
	completedCode := ""
	switch in.Stage {
	case "execution":
		specs, status, appResult, choice = executionNodes, "执行中", "成功", "需要执行"
	case "acceptance":
		specs, status, appResult, choice = executionNodes[len(executionNodes)-1:], "执行中", "成功", "需要执行"
	case "accepted":
		acceptance := executionNodes[len(executionNodes)-1]
		acceptance.actions = nil // Do not invent historical work plans for completed work.
		specs = []standardNodeSpec{acceptance, evaluationNode}
		status, appResult, choice, completedCode = "已验收，待评价", "成功", "需要执行", "acceptance"
	case "application_success":
		if in.ExecutionChoice == "需要执行" {
			specs, status = executionNodes, "执行中"
		} else {
			result := applicationNodes[len(applicationNodes)-1]
			result.actions = nil
			specs, completedCode = []standardNodeSpec{result}, "application_result"
			status = "申报成功，待确认是否执行"
			if in.ExecutionChoice == "无需执行" {
				status = "已完成"
			}
		}
		appResult, choice = "成功", in.ExecutionChoice
	}
	res, err := tx.Exec(`INSERT INTO project_plans(project_id,template_name,created_by,created_at,updated_by,updated_at) VALUES(?,'标准项目流程',?,?,?,?)`, p.ID, u.ID, now, u.ID, now)
	if err != nil {
		internal(w, err)
		return
	}
	planID, err := res.LastInsertId()
	if err != nil {
		internal(w, err)
		return
	}
	stop := ""
	if in.Stage == "accepted" {
		stop = in.ActualDate
	}
	if _, err = tx.Exec(`INSERT INTO standard_workflows(plan_id,status,application_result,execution_choice,followup_start,followup_stop,followup_floor,followup_months) VALUES(?,?,?,?,?,?,?,3)`, planID, status, appResult, choice, p.EstablishmentDate, stop, now[:10]); err != nil {
		internal(w, err)
		return
	}
	if err = insertStandardNodes(tx, planID, specs, 1, u.ID, now); err != nil {
		internal(w, err)
		return
	}
	if completedCode != "" {
		if _, err = tx.Exec(`UPDATE plan_nodes SET status='已完成',actual_end_date=?,completion_result=?,completion_evidence=? WHERE plan_id=? AND standard_code=?`, in.ActualDate, in.Result, in.Evidence, planID, completedCode); err != nil {
			internal(w, err)
			return
		}
		if in.ActualDate != "" {
			old := PlanNode{StandardCode: completedCode}
			next := PlanNode{Status: "已完成", ActualEndDate: in.ActualDate, ApplicationResult: appResult}
			if err = syncStandardNodeDates(tx, p.ID, old, next, u.ID, now); err != nil {
				internal(w, err)
				return
			}
		}
	}
	if status != "已完成" && choice != "待确认" {
		start := ""
		if in.Stage == "accepted" {
			start = in.ActualDate
		}
		if _, err = tx.Exec(`UPDATE plan_nodes SET status='进行中',actual_start_date=? WHERE id=(SELECT id FROM plan_nodes WHERE plan_id=? AND status='未开始' ORDER BY sort_order LIMIT 1)`, start, planID); err != nil {
			internal(w, err)
			return
		}
	}
	if err = syncStandardPlanDates(tx, p, u.ID, now); err != nil {
		internal(w, err)
		return
	}
	if _, err = tx.Exec(`INSERT INTO project_workflow_initializations(project_id,initialized) VALUES(?,1) ON CONFLICT(project_id) DO UPDATE SET initialized=1`, p.ID); err != nil {
		internal(w, err)
		return
	}
	if err = insertAudit(tx, p.ProjectName, "project_plan", p.ID, "initialize_standard", u.ID, nil, in); err != nil {
		internal(w, err)
		return
	}
	if err = insertAudit(tx, p.ProjectName, "workflow_status", p.ID, "confirm", u.ID, nil, map[string]any{"status": status, "effectiveDate": now[:10]}); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, p.ID)
}
