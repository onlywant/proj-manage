package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Existing imports, including projects with maintained plans, get one explicit reset.
// The marker survives restarts to prevent automatic replacement of confirmed plans.
func (s *Server) installWorkflowInitializationSchema() error {
	return installWorkflowInitializationSchema(s.db)
}
func installWorkflowInitializationSchema(db schemaDatabase) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS project_workflow_initializations(
 project_id TEXT PRIMARY KEY,
 initialized INTEGER NOT NULL DEFAULT 0);
 CREATE TRIGGER IF NOT EXISTS delete_project_workflow_initialization AFTER DELETE ON projects BEGIN
 DELETE FROM project_workflow_initializations WHERE project_id=OLD.project_id; END;
 INSERT OR IGNORE INTO project_workflow_initializations(project_id)
 SELECT DISTINCT p.project_id FROM projects p JOIN audit_logs a
 ON a.project_id=p.project_id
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
	ProjectID           string `json:"projectId"`
	Stage               string `json:"stage"`
	ExecutionChoice     string `json:"executionChoice"`
	LastCompletedCode   string `json:"lastCompletedCode"`
	EvaluationCompleted bool   `json:"evaluationCompleted"`
	ApplicationFailed   bool   `json:"applicationFailed"`
	Terminated          bool   `json:"terminated"`
	ActualDate          string `json:"actualDate"`
	Result              string `json:"result"`
	Evidence            string `json:"evidence"`
	Version             int64  `json:"version"`
	ConfirmReset        bool   `json:"confirmReset"`
	Reinitialize        bool   `json:"reinitialize,omitempty"`
}

type historicalWorkflowDefinition struct {
	specs                                                   []standardNodeSpec
	status, appResult, choice, completedCode, projectStatus string
}

// Retain the latest confirmed milestone and the work still ahead. Historical
// milestones have no work plans, and unknown dates must remain unknown.
func historicalWorkflowStart(in workflowInitializationInput) (historicalWorkflowDefinition, error) {
	if !in.Terminated && ((in.EvaluationCompleted && in.Stage != "accepted") || (in.ApplicationFailed && in.Stage != "application") || (in.LastCompletedCode != "" && in.Stage != "application" && in.Stage != "application_success")) {
		return historicalWorkflowDefinition{}, fmt.Errorf("历史进度与所选起点不一致")
	}
	d := historicalWorkflowDefinition{specs: append([]standardNodeSpec(nil), applicationNodes...), status: "申报中", projectStatus: "申报中"}
	if in.Terminated {
		d.specs = []standardNodeSpec{{code: "termination", phase: "结束", name: "项目终止"}}
		d.status, d.completedCode, d.projectStatus = "已终止", "termination", "已终止"
		return d, nil
	}
	switch in.Stage {
	case "accepted":
		d.appResult, d.choice, d.projectStatus = "成功", "需要执行", "已验收"
		d.specs, d.status, d.completedCode = []standardNodeSpec{executionNodes[len(executionNodes)-1], evaluationNode}, "已验收，待评价", "acceptance"
		if in.EvaluationCompleted {
			d.specs, d.status, d.completedCode = []standardNodeSpec{evaluationNode}, "已完成", "evaluation"
		}
	case "closed":
		d.specs = append([]standardNodeSpec(nil), executionNodes[len(executionNodes)-2:]...)
		d.status, d.appResult, d.choice, d.completedCode, d.projectStatus = "已结题，待验收", "成功", "需要执行", "closing", "已结题"
	case "application_success":
		if !map[string]bool{"待确认": true, "需要执行": true, "无需执行": true}[in.ExecutionChoice] {
			return d, fmt.Errorf("请选择是否需要后续执行")
		}
		d.appResult, d.choice, d.completedCode, d.projectStatus = "成功", in.ExecutionChoice, "application_result", "申报成功"
		d.specs, d.status = []standardNodeSpec{applicationNodes[len(applicationNodes)-1]}, "申报成功，待确认是否执行"
		if d.choice == "无需执行" {
			d.status, d.projectStatus = "已完成", "已完成"
		} else if d.choice == "需要执行" {
			d.status, d.projectStatus = "执行中", "执行中"
			d.specs = append(d.specs, executionNodes...)
			if in.LastCompletedCode != "" && in.LastCompletedCode != "application_result" {
				index := -1
				for i, n := range executionNodes[:3] {
					if n.code == in.LastCompletedCode {
						index = i
					}
				}
				if index < 0 {
					return d, fmt.Errorf("请选择已完成的执行节点；已结题或已验收请使用对应起点")
				}
				d.specs, d.completedCode = append([]standardNodeSpec(nil), executionNodes[index:]...), in.LastCompletedCode
			}
		} else if in.LastCompletedCode != "" {
			return d, fmt.Errorf("尚未确认执行，不能确认执行进度")
		}
	case "application":
		if in.ApplicationFailed {
			d.specs = []standardNodeSpec{applicationNodes[len(applicationNodes)-1]}
			d.status, d.appResult, d.completedCode, d.projectStatus = "申报失败，已终止", "失败", "application_result", "申报失败"
		} else if in.LastCompletedCode != "" {
			index := -1
			for i, n := range applicationNodes[:len(applicationNodes)-1] {
				if n.code == in.LastCompletedCode {
					index = i
				}
			}
			if index < 0 {
				return d, fmt.Errorf("请选择已完成的申报节点")
			}
			d.specs, d.completedCode = append([]standardNodeSpec(nil), applicationNodes[index:]...), in.LastCompletedCode
		}
	default:
		return d, fmt.Errorf("请选择项目当前进度")
	}
	for i := range d.specs {
		if d.specs[i].code == d.completedCode {
			d.specs[i].actions = nil
		}
	}
	return d, nil
}

func deletePlanPreservingActivity(tx *sql.Tx, projectID string) error {
	// Progress links are cleared by ON DELETE SET NULL. Issues store their link in JSON.
	if _, err := tx.Exec(`UPDATE project_issues SET payload=json_set(payload,'$.nodeId',NULL) WHERE project_id=? AND json_extract(payload,'$.nodeId') IN (SELECT n.id FROM plan_nodes n JOIN project_plans p ON p.id=n.plan_id WHERE p.project_id=?)`, projectID, projectID); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM project_plans WHERE project_id=?", projectID)
	return err
}

// Restore only dates changed by the preceding manual initialization. The
// existing before/after audit also covers projects initialized before resets.
func restoreInitializationDates(tx *sql.Tx, p Project, operator, now string) error {
	var beforeJSON, afterJSON string
	err := tx.QueryRow(`WITH last_init AS (
		SELECT id, action, operator, after_json FROM audit_logs
		WHERE project_id=? AND object_type='project_plan'
		AND action IN ('initialize_standard','reinitialize_standard','auto_initialize_accepted')
		ORDER BY id DESC LIMIT 1
	)
	SELECT a.before_json, a.after_json FROM last_init i
	JOIN audit_logs a ON a.project_id=? AND a.id<i.id AND a.operator=i.operator
	JOIN project_plans pl ON pl.project_id=a.project_id
	WHERE i.action<>'auto_initialize_accepted' AND json_extract(i.after_json,'$.actualDate')<>''
	AND a.object_type='project' AND a.action='sync_standard_node'
	AND json_extract(a.before_json,'$.version')=json_extract(i.after_json,'$.version')
	AND json_extract(a.after_json,'$.updatedAt')=pl.created_at
	ORDER BY a.id DESC LIMIT 1`, p.ID, p.ID).Scan(&beforeJSON, &afterJSON)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	var before, after Project
	if err = json.Unmarshal([]byte(beforeJSON), &before); err != nil {
		return err
	}
	if err = json.Unmarshal([]byte(afterJSON), &after); err != nil {
		return err
	}
	next := p
	for _, date := range []struct {
		current       *string
		before, after string
	}{
		{&next.ReportingDate, before.ReportingDate, after.ReportingDate},
		{&next.DecisionDate, before.DecisionDate, after.DecisionDate},
		{&next.ApplicationDate, before.ApplicationDate, after.ApplicationDate},
		{&next.SuccessDate, before.SuccessDate, after.SuccessDate},
		{&next.ConfidentialityDate, before.ConfidentialityDate, after.ConfidentialityDate},
		{&next.EstablishmentDate, before.EstablishmentDate, after.EstablishmentDate},
		{&next.ActualMidtermDate, before.ActualMidtermDate, after.ActualMidtermDate},
		{&next.PlannedMidtermDate, before.PlannedMidtermDate, after.PlannedMidtermDate},
		{&next.ActualEndDate, before.ActualEndDate, after.ActualEndDate},
		{&next.PlannedEndDate, before.PlannedEndDate, after.PlannedEndDate},
		{&next.AcceptanceDate, before.AcceptanceDate, after.AcceptanceDate},
	} {
		if date.before != date.after && *date.current == date.after {
			*date.current = date.before
		}
	}
	if jsonString(p) == jsonString(next) {
		return nil
	}
	next.UpdatedBy, next.UpdatedAt, next.Version = operator, now, p.Version+1
	if _, err = updateProjectRecord(tx, next, p.Version); err != nil {
		return err
	}
	return insertAudit(tx, p.ProjectName, "project", p.ID, "restore_initialization_dates", operator, p, next)
}

func (s *Server) initializeWorkflowFromStage(w http.ResponseWriter, r *http.Request) {
	var in workflowInitializationInput
	if decode(r, &in) != nil || in.ProjectID == "" {
		badRequest(w, "请选择项目")
		return
	}
	u, _ := s.auth(r)
	if in.Reinitialize && u.Role != "admin" {
		fail(w, http.StatusForbidden, "forbidden", "只有管理员可以重新初始化项目节点", nil)
		return
	}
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
	if in.Reinitialize {
		var standard bool
		err = tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM standard_workflows f JOIN project_plans pl ON pl.id=f.plan_id WHERE pl.project_id=?)`, p.ID).Scan(&standard)
		if err != nil {
			internal(w, err)
			return
		}
		if !standard || pending {
			conflict(w, "项目尚未初始化，请先初始化项目节点")
			return
		}
	} else if exists && !pending {
		conflict(w, "项目已初始化，不能重复生成流程")
		return
	}
	if (pending || in.Reinitialize) && (in.Stage == "" || !in.ConfirmReset) {
		badRequest(w, "请确认历史起点及清除旧流程记录")
		return
	}
	if (pending || in.Reinitialize) && in.Version != p.Version {
		conflict(w, "项目已修改，请刷新后重新确认初始化")
		return
	}
	if in.Stage == "" {
		in.Stage = "application"
	}
	if !map[string]bool{"accepted": true, "closed": true, "application_success": true, "application": true}[in.Stage] {
		badRequest(w, "请选择项目当前进度")
		return
	}
	definition, err := historicalWorkflowStart(in)
	if err != nil {
		badRequest(w, err.Error())
		return
	}
	if !validDate(in.ActualDate, false) || in.ActualDate > time.Now().Format("2006-01-02") {
		badRequest(w, "实际日期无效或晚于今天")
		return
	}
	in.Result, in.Evidence = strings.TrimSpace(in.Result), strings.TrimSpace(in.Evidence)
	if definition.completedCode == "" && in.ActualDate != "" {
		badRequest(w, "尚未确认完成节点，不能填写历史完成日期")
		return
	}
	if definition.completedCode != "" && in.Result == "" {
		badRequest(w, "请填写已确认的历史结果")
		return
	}
	now := nowPlan()
	auditAction := "initialize_standard"
	if in.Reinitialize {
		auditAction = "reinitialize_standard"
		if err = restoreInitializationDates(tx, p, u.ID, now); err != nil {
			internal(w, err)
			return
		}
		if err = deletePlanPreservingActivity(tx, p.ID); err != nil {
			internal(w, err)
			return
		}
		p, err = projectByID(tx, p.ID)
		if err != nil {
			internal(w, err)
			return
		}
	} else if pending {
		// User explicitly requested removal of previous workflow and business records.
		for _, q := range []string{
			`DELETE FROM progress_links WHERE record_id IN (SELECT id FROM project_progress_records WHERE project_id=(SELECT project_id FROM projects WHERE project_name=?)) OR issue_id IN (SELECT id FROM project_issues WHERE project_id=(SELECT project_id FROM projects WHERE project_name=?))`,
			`DELETE FROM project_progress_records WHERE project_id=(SELECT project_id FROM projects WHERE project_name=?)`,
			`DELETE FROM project_issues WHERE project_id=(SELECT project_id FROM projects WHERE project_name=?)`,
			`DELETE FROM project_plans WHERE project_id=(SELECT project_id FROM projects WHERE project_name=?)`,
		} {
			args := []any{p.ProjectName}
			if strings.Contains(q, "OR issue_id") {
				args = append(args, p.ProjectName)
			}
			if _, err = tx.Exec(q, args...); err != nil {
				internal(w, err)
				return
			}
		}
	}
	in.Version = p.Version // Record the exact version used for the date synchronization audit.
	specs, status, appResult, choice, completedCode := definition.specs, definition.status, definition.appResult, definition.choice, definition.completedCode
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
	if in.Stage == "accepted" || in.Terminated || in.Stage == "closed" {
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
			switch completedCode {
			case "midterm":
				next.PlannedEndDate = p.PlannedMidtermDate
			case "closing":
				next.PlannedEndDate = p.PlannedEndDate
			}
			if err = syncStandardNodeDates(tx, p.ID, old, next, u.ID, now); err != nil {
				internal(w, err)
				return
			}
		}
	}
	// Initialization records the confirmed historical node only. The next
	// node remains 未开始 until a user explicitly starts or completes it.
	p, err = projectByID(tx, p.ID)
	if err != nil {
		internal(w, err)
		return
	}
	if err = syncStandardPlanDates(tx, p, u.ID, now); err != nil {
		internal(w, err)
		return
	}
	if _, err = tx.Exec(`INSERT INTO project_workflow_initializations(project_id,initialized) VALUES(?,1) ON CONFLICT(project_id) DO UPDATE SET initialized=1`, p.ID); err != nil {
		internal(w, err)
		return
	}
	if err = insertAudit(tx, p.ProjectName, "project_plan", p.ID, auditAction, u.ID, nil, in); err != nil {
		internal(w, err)
		return
	}
	if err = confirmProjectStatus(tx, p.ID, definition.projectStatus, now[:10], u.ID); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, p.ID)
}
