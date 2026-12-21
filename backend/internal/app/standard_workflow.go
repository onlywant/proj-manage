package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Standard workflows and periodic followups share the current project model.
type StandardWorkflow struct {
	Status            string             `json:"status"`
	ApplicationResult string             `json:"applicationResult"`
	ExecutionChoice   string             `json:"executionChoice"`
	FollowupMonths    int                `json:"followupMonths"`
	FollowupStart     string             `json:"followupStart"`
	FollowupStop      string             `json:"followupStop"`
	Version           int64              `json:"version"`
	Followups         []WorkflowFollowup `json:"followups"`
}

type WorkflowFollowup struct {
	ID          int64  `json:"id"`
	PlanID      int64  `json:"planId"`
	PlannedDate string `json:"plannedDate"`
	ActualDate  string `json:"actualDate"`
	Status      string `json:"status"`
	Result      string `json:"result"`
	Version     int64  `json:"version"`
}

type standardNodeSpec struct {
	code, phase, name string
	actions           []string
}

var applicationNodes = []standardNodeSpec{
	{"reporting", "申报", "申报报备", []string{"准备报备材料", "提交报备", "记录报备结果"}},
	{"duplication_check", "申报", "查重", []string{"准备查重材料", "开展查重", "记录查重结果"}},
	{"decision", "申报", "申报决策", []string{"准备决策材料", "开展决策", "记录决策结论"}},
	{"submission", "申报", "正式提交", []string{"准备申报材料", "正式提交申报", "留存提交依据"}},
	{"application_result", "申报", "申报结果", []string{"跟踪申报结果", "记录结果及依据"}},
}
var executionNodes = []standardNodeSpec{
	{"confidentiality", "申报成功", "签署保密协议书", []string{"确认协议内容", "完成签署", "留存协议"}},
	{"establishment", "申报成功", "建项", []string{"准备建项资料", "完成建项", "记录建项编号"}},
	{"midterm", "申报成功", "中期", []string{"收集中期材料", "核对项目进展", "记录中期检查结果"}},
	{"closing", "申报成功", "结题", []string{"收集结题材料", "核对资金及成果", "提交结题资料"}},
	{"acceptance", "验收", "验收", []string{"准备验收资料", "记录验收结论"}},
}
var evaluationNode = standardNodeSpec{"evaluation", "验收", "评价", []string{"收集评价材料", "记录评价结果"}}

func installWorkflowSchema(db schemaDatabase) error {
	for _, field := range []struct{ table, name, definition string }{
		{"plan_nodes", "standard_code", "TEXT NOT NULL DEFAULT ''"},
		{"plan_nodes", "event_reason", "TEXT NOT NULL DEFAULT ''"},
		{"plan_nodes", "skipped", "INTEGER NOT NULL DEFAULT 0"},
		{"plan_actions", "standard", "INTEGER NOT NULL DEFAULT 0"},
	} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?", field.table, field.name).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			if _, err := db.Exec("ALTER TABLE " + field.table + " ADD COLUMN " + field.name + " " + field.definition); err != nil {
				return err
			}
		}
	}
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS standard_workflows(
 plan_id INTEGER PRIMARY KEY REFERENCES project_plans(id) ON DELETE CASCADE,
 status TEXT NOT NULL DEFAULT '申报中', application_result TEXT NOT NULL DEFAULT '', execution_choice TEXT NOT NULL DEFAULT '',
 followup_months INTEGER NOT NULL DEFAULT 3, followup_start TEXT NOT NULL DEFAULT '', followup_stop TEXT NOT NULL DEFAULT '', followup_floor TEXT NOT NULL DEFAULT '', version INTEGER NOT NULL DEFAULT 1);
 CREATE TABLE IF NOT EXISTS workflow_followups(
 id INTEGER PRIMARY KEY AUTOINCREMENT, plan_id INTEGER NOT NULL REFERENCES standard_workflows(plan_id) ON DELETE CASCADE,
 planned_date TEXT NOT NULL, actual_date TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT '未完成', result TEXT NOT NULL DEFAULT '',
 created_by TEXT NOT NULL, created_at TEXT NOT NULL, updated_by TEXT NOT NULL, updated_at TEXT NOT NULL, version INTEGER NOT NULL DEFAULT 1, UNIQUE(plan_id,planned_date));
 CREATE UNIQUE INDEX IF NOT EXISTS idx_standard_node_code ON plan_nodes(plan_id,standard_code) WHERE standard_code<>'';
 CREATE TRIGGER IF NOT EXISTS delete_project_workflow AFTER DELETE ON projects BEGIN DELETE FROM project_plans WHERE project_id=OLD.project_id; END;`)
	if err != nil {
		return err
	}
	if err = installWorkflowInitializationSchema(db); err != nil {
		return err
	}
	return installDuplicationCheckNodes(db)
}

// Extend existing application workflows once. Projects already beyond reporting
// retain their recorded progress; the added historical step has no invented date.
func installDuplicationCheckNodes(db schemaDatabase) error {
	rows, err := db.Query(`SELECT n.plan_id,n.sort_order,n.created_by,
 EXISTS(SELECT 1 FROM plan_nodes later WHERE later.plan_id=n.plan_id AND later.sort_order>n.sort_order AND later.standard_code IN ('decision','submission','application_result') AND later.status<>'未开始')
 FROM plan_nodes n JOIN standard_workflows w ON w.plan_id=n.plan_id
 WHERE n.standard_code='reporting' AND w.status='申报中'
 AND NOT EXISTS(SELECT 1 FROM plan_nodes c WHERE c.plan_id=n.plan_id AND c.standard_code='duplication_check')`)
	if err != nil {
		return err
	}
	type candidate struct {
		planID   int64
		order    int
		account  string
		advanced bool
	}
	var candidates []candidate
	for rows.Next() {
		var c candidate
		if err = rows.Scan(&c.planID, &c.order, &c.account, &c.advanced); err != nil {
			rows.Close()
			return err
		}
		candidates = append(candidates, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, c := range candidates {
		now := nowPlan()
		if _, err = db.Exec("UPDATE plan_nodes SET sort_order=sort_order+1,version=version+1 WHERE plan_id=? AND sort_order>?", c.planID, c.order); err != nil {
			return err
		}
		if err = insertStandardNodes(db, c.planID, applicationNodes[1:2], c.order+1, c.account, now); err != nil {
			return err
		}
		if c.advanced {
			reason := "新增查重节点前已推进至申报决策或后续节点，保留历史进度"
			if _, err = db.Exec("UPDATE plan_nodes SET status='已取消',skipped=1,cancelled_reason=? WHERE plan_id=? AND standard_code='duplication_check'", reason, c.planID); err != nil {
				return err
			}
			if _, err = db.Exec("UPDATE plan_actions SET status='已跳过',result=? WHERE node_id IN (SELECT id FROM plan_nodes WHERE plan_id=? AND standard_code='duplication_check')", reason, c.planID); err != nil {
				return err
			}
		}
		if _, err = db.Exec("UPDATE standard_workflows SET version=version+1 WHERE plan_id=?", c.planID); err != nil {
			return err
		}
	}
	return nil
}

func insertStandardNodes(db projectExecer, planID int64, specs []standardNodeSpec, order int, account, now string) error {
	for i, spec := range specs {
		res, err := db.Exec(`INSERT INTO plan_nodes(plan_id,phase,name,sort_order,standard_code,created_by,created_at,updated_by,updated_at,status) VALUES(?,?,?,?,?,?,?,?,?,'未开始')`, planID, spec.phase, spec.name, order+i, spec.code, account, now, account, now)
		if err != nil {
			return err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, action := range spec.actions {
			if _, err = db.Exec(`INSERT INTO plan_actions(node_id,name,planned_end_date,standard,created_by,created_at,updated_by,updated_at) VALUES(?,?,'',1,?,?,?,?)`, id, action, account, now, account, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func initializeWorkflow(db projectExecer, p Project) error {
	if acceptedProject(p) {
		return initializeAcceptedPlan(db, p)
	}
	res, err := db.Exec(`INSERT INTO project_plans(project_id,template_name,created_by,created_at,updated_by,updated_at) VALUES(?,'标准项目流程',?,?,?,?)`, p.ID, p.CreatedBy, p.CreatedAt, p.CreatedBy, p.CreatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = db.Exec("INSERT INTO standard_workflows(plan_id,followup_months) VALUES(?,3)", id); err != nil {
		return err
	}
	if err = insertStandardNodes(db, id, applicationNodes, 1, p.CreatedBy, p.CreatedAt); err != nil {
		return err
	}
	// Creating a record is not proof of an actual business start date.
	_, err = db.Exec("UPDATE plan_nodes SET status='进行中' WHERE plan_id=? AND sort_order=1", id)
	return err
}

func (s *Server) initializeStandardPlan(w http.ResponseWriter, r *http.Request) {
	s.initializeWorkflowFromStage(w, r)
}

func (s *Server) readWorkflow(planID int64) (*StandardWorkflow, error) {
	v := &StandardWorkflow{Followups: []WorkflowFollowup{}}
	err := s.db.QueryRow("SELECT status,application_result,execution_choice,followup_months,followup_start,followup_stop,version FROM standard_workflows WHERE plan_id=?", planID).Scan(&v.Status, &v.ApplicationResult, &v.ExecutionChoice, &v.FollowupMonths, &v.FollowupStart, &v.FollowupStop, &v.Version)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	v.Followups, err = readWorkflowFollowups(s.db, planID)
	return v, err
}

func readWorkflowFollowups(db businessReader, planID int64) ([]WorkflowFollowup, error) {
	out := []WorkflowFollowup{}
	rows, err := db.Query("SELECT id,plan_id,planned_date,actual_date,status,result,version FROM workflow_followups WHERE plan_id=? ORDER BY planned_date,id", planID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f WorkflowFollowup
		if err = rows.Scan(&f.ID, &f.PlanID, &f.PlannedDate, &f.ActualDate, &f.Status, &f.Result, &f.Version); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

const workflowNodeColumns = `id,plan_id,phase,name,sort_order,planned_end_date,actual_start_date,actual_end_date,status,completion_result,completion_evidence,blocked_reason,cancelled_reason,version,standard_code,event_reason,skipped`

func scanWorkflowNode(row scanner) (PlanNode, error) {
	var n PlanNode
	err := row.Scan(&n.ID, &n.PlanID, &n.Phase, &n.Name, &n.SortOrder, &n.PlannedEndDate, &n.ActualStartDate, &n.ActualEndDate, &n.Status, &n.CompletionResult, &n.CompletionEvidence, &n.BlockedReason, &n.CancelledReason, &n.Version, &n.StandardCode, &n.EventReason, &n.Skipped)
	n.FollowupID = followupNodeID(n.StandardCode)
	if n.Skipped {
		n.Status = "已跳过"
	}
	return n, err
}

func endedNode(status string) bool {
	return status == "已完成" || status == "已跳过" || status == "已取消"
}

func (s *Server) updateWorkflowNode(w http.ResponseWriter, r *http.Request, id int64) {
	var input struct {
		PlanNode
		ActualStartDate *string `json:"actualStartDate"`
	}
	if decode(r, &input) != nil {
		badRequest(w, "节点数据无效")
		return
	}
	in := input.PlanNode
	u, _ := s.auth(r)
	now := nowPlan()
	today := time.Now().Format("2006-01-02")
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	old, err := scanWorkflowNode(tx.QueryRow("SELECT "+workflowNodeColumns+" FROM plan_nodes WHERE id=?", id))
	if err != nil {
		notFound(w, "节点不存在")
		return
	}
	if old.Version != in.Version {
		conflict(w, "节点已被其他用户修改")
		return
	}
	if old.FollowupID != 0 {
		badRequest(w, "周期跟进节点请通过跟进维护入口更新")
		return
	}
	in.ID, in.PlanID, in.StandardCode, in.EventReason, in.ActualStartDate = old.ID, old.PlanID, old.StandardCode, old.EventReason, old.ActualStartDate
	if input.ActualStartDate != nil {
		in.ActualStartDate = *input.ActualStartDate
	}
	if in.Name == "" {
		in.Name = old.Name
	}
	if old.StandardCode == "application_result" && in.Name == "申报成功" {
		in.Name = old.Name
	}
	if in.Phase == "" {
		in.Phase = old.Phase
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		badRequest(w, "节点名称不能为空")
		return
	}
	if (old.StandardCode != "" && in.Name != old.Name) || in.Phase != old.Phase || (in.SortOrder != 0 && in.SortOrder != old.SortOrder) {
		badRequest(w, "节点阶段和顺序固定，标准节点不能改名")
		return
	}
	in.SortOrder = old.SortOrder
	if !map[string]bool{"未开始": true, "进行中": true, "已阻塞": true, "已完成": true, "已跳过": true}[in.Status] {
		badRequest(w, "节点状态无效")
		return
	}
	if (endedNode(old.Status) && in.Status != old.Status) || (old.Status != "未开始" && in.Status == "未开始") {
		badRequest(w, "主节点必须按顺序推进，已结束节点不能重新推进")
		return
	}
	if old.Status == "未开始" && in.Status != old.Status {
		var pendingBefore int
		if err = tx.QueryRow("SELECT COUNT(*) FROM plan_nodes WHERE plan_id=? AND sort_order<? AND standard_code NOT LIKE 'followup_%' AND status NOT IN ('已完成','已跳过','已取消')", old.PlanID, old.SortOrder).Scan(&pendingBefore); err != nil {
			internal(w, err)
			return
		}
		if pendingBefore > 0 {
			badRequest(w, "主节点必须按顺序推进")
			return
		}
		if in.Status != "进行中" && in.Status != "已完成" && in.Status != "已跳过" {
			badRequest(w, "未开始节点只能开始、确认完成或明确跳过")
			return
		}
		if in.Status == "进行中" && (input.ActualStartDate == nil || in.ActualStartDate == "") {
			badRequest(w, "开始节点前请填写实际开始日期")
			return
		}
	}
	if in.Status == "已阻塞" && strings.TrimSpace(in.BlockedReason) == "" {
		badRequest(w, "请填写阻塞原因")
		return
	}
	if in.Status == "已跳过" && (old.StandardCode == "application_result" || old.StandardCode == "acceptance" || old.StandardCode == "evaluation") {
		badRequest(w, "申报结果、验收及评价必须明确确认结果，不能跳过")
		return
	}
	if in.Status == "已跳过" && strings.TrimSpace(in.CancelledReason) == "" {
		badRequest(w, "请填写跳过原因")
		return
	}
	if in.Status == "已跳过" && in.ActualEndDate != "" {
		badRequest(w, "跳过节点不填写实际完成日期")
		return
	}
	if in.Status == "已完成" && (strings.TrimSpace(in.CompletionResult) == "" || ((old.Status != "已完成" || old.ActualEndDate != "") && in.ActualEndDate == "")) {
		badRequest(w, "请填写实际完成日期和完成结果")
		return
	}
	if !validDate(in.ActualStartDate, false) || in.ActualStartDate > today {
		badRequest(w, "实际开始日期无效或晚于今天")
		return
	}
	if in.Status == "未开始" && in.ActualStartDate != "" {
		badRequest(w, "未开始节点不能填写实际开始日期")
		return
	}
	if !validDate(in.PlannedEndDate, false) || !validDate(in.ActualEndDate, false) || in.ActualEndDate > today || (in.ActualEndDate != "" && in.ActualStartDate != "" && in.ActualEndDate < in.ActualStartDate) {
		badRequest(w, "节点日期无效，实际完成日期不能早于开始或晚于今天")
		return
	}
	if !endedNode(in.Status) && in.ActualEndDate != "" {
		badRequest(w, "未结束节点不能填写实际完成日期")
		return
	}
	var projectID, projectName, wfStatus, appResult, choice string
	if err = tx.QueryRow(`SELECT p.project_id,j.project_name,f.status,f.application_result,f.execution_choice FROM project_plans p JOIN projects j ON j.project_id=p.project_id JOIN standard_workflows f ON f.plan_id=p.id WHERE p.id=?`, old.PlanID).Scan(&projectID, &projectName, &wfStatus, &appResult, &choice); err != nil {
		internal(w, err)
		return
	}
	originalChoice := choice
	newlyEnded := endedNode(in.Status) && !endedNode(old.Status)
	completionDateChanged := in.Status == "已完成" && (newlyEnded || in.ActualEndDate != old.ActualEndDate)
	if newlyEnded {
		var pending int
		if err = tx.QueryRow("SELECT COUNT(*) FROM plan_actions WHERE node_id=? AND status NOT IN ('已完成','已跳过','已取消')", id).Scan(&pending); err != nil {
			internal(w, err)
			return
		}
		if in.Status == "已完成" && pending > 0 {
			badRequest(w, "请先完成或明确跳过该节点的全部计划")
			return
		}
		if in.Status == "已跳过" {
			if _, err = tx.Exec("UPDATE plan_actions SET status='已跳过',result=?,updated_by=?,updated_at=?,version=version+1 WHERE node_id=? AND status NOT IN ('已完成','已跳过','已取消')", in.CancelledReason, u.ID, now, id); err != nil {
				internal(w, err)
				return
			}
		}
	}
	// The execution branch is always an explicit user choice, including a later decision.
	if old.StandardCode == "application_result" && in.Status == "已完成" {
		if in.ApplicationResult == "" {
			in.ApplicationResult = appResult
		}
		if in.ExecutionChoice == "" {
			in.ExecutionChoice = choice
			if in.ExecutionChoice == "" {
				in.ExecutionChoice = "待确认"
			}
		}
		if in.ApplicationResult != "成功" && in.ApplicationResult != "失败" {
			badRequest(w, "请明确选择申报成功或失败")
			return
		}
		if in.ApplicationResult == "失败" {
			in.ExecutionChoice = ""
		}
		if in.ApplicationResult == "成功" && in.ExecutionChoice != "待确认" && in.ExecutionChoice != "需要执行" && in.ExecutionChoice != "无需执行" {
			badRequest(w, "请选择是否需要后续执行")
			return
		}
		if !newlyEnded && (in.ApplicationResult != appResult || (choice != "待确认" && in.ExecutionChoice != choice)) {
			badRequest(w, "已确认的申报结果及执行分支不能改写")
			return
		}
		if in.ApplicationResult == "失败" {
			in.ExecutionChoice = ""
			wfStatus = "申报失败，已终止"
		} else {
			switch in.ExecutionChoice {
			case "待确认":
				wfStatus = "申报成功，待确认是否执行"
			case "无需执行":
				wfStatus = "已完成"
			case "需要执行":
				if newlyEnded || choice == "待确认" {
					wfStatus = "执行中"
				}
			}
		}
		if in.ExecutionChoice == "需要执行" && choice != "需要执行" {
			var count, order int
			if err = tx.QueryRow("SELECT COUNT(*) FROM plan_nodes WHERE plan_id=? AND standard_code='acceptance'", old.PlanID).Scan(&count); err != nil {
				internal(w, err)
				return
			}
			if count == 0 {
				if err = tx.QueryRow("SELECT COALESCE(MAX(sort_order),0)+1 FROM plan_nodes WHERE plan_id=? AND standard_code NOT LIKE 'followup_%'", old.PlanID).Scan(&order); err == nil {
					err = insertStandardNodes(tx, old.PlanID, executionNodes, order, u.ID, now)
				}
				if err != nil {
					internal(w, err)
					return
				}
				project, e := scanProject(tx.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_id=?", projectID))
				if e == nil {
					e = syncStandardPlanDates(tx, project, u.ID, now)
				}
				if e != nil {
					internal(w, e)
					return
				}
			}
		}
		appResult, choice = in.ApplicationResult, in.ExecutionChoice
	}
	if completionDateChanged && old.StandardCode == "acceptance" {
		var late int
		if err = tx.QueryRow("SELECT COUNT(*) FROM workflow_followups WHERE plan_id=? AND actual_date>?", old.PlanID, in.ActualEndDate).Scan(&late); err != nil {
			internal(w, err)
			return
		}
		if late > 0 {
			badRequest(w, "已有实际跟进日期晚于验收日期，请先核对")
			return
		}
	}
	if newlyEnded && old.StandardCode == "acceptance" {
		var order int
		if err = tx.QueryRow("SELECT COALESCE(MAX(sort_order),0)+1 FROM plan_nodes WHERE plan_id=? AND standard_code NOT LIKE 'followup_%'", old.PlanID).Scan(&order); err == nil {
			err = insertStandardNodes(tx, old.PlanID, []standardNodeSpec{evaluationNode}, order, u.ID, now)
		}
		if err != nil {
			internal(w, err)
			return
		}
		wfStatus = "已验收，待评价"
	}
	if newlyEnded && old.StandardCode == "closing" && in.Status == "已完成" {
		wfStatus = "已结题，待验收"
	}
	if newlyEnded && old.StandardCode == "evaluation" {
		wfStatus = "已完成"
	}
	dbStatus := in.Status
	if dbStatus == "已跳过" {
		dbStatus = "已取消"
	}
	res, err := tx.Exec(`UPDATE plan_nodes SET phase=?,name=?,planned_end_date=?,actual_start_date=?,actual_end_date=?,status=?,completion_result=?,completion_evidence=?,blocked_reason=?,cancelled_reason=?,skipped=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, in.Phase, in.Name, in.PlannedEndDate, in.ActualStartDate, in.ActualEndDate, dbStatus, in.CompletionResult, in.CompletionEvidence, in.BlockedReason, in.CancelledReason, in.Status == "已跳过", u.ID, now, id, in.Version)
	if err != nil {
		internal(w, err)
		return
	}
	if !changed(res) {
		conflict(w, "节点已被其他用户修改")
		return
	}
	if _, err = tx.Exec("UPDATE standard_workflows SET status=?,application_result=?,execution_choice=?,version=version+1 WHERE plan_id=?", wfStatus, appResult, choice, old.PlanID); err != nil {
		internal(w, err)
		return
	}
	// Completing a node does not start the next node. The next node remains
	// 未开始 until a user explicitly begins it.
	if completionDateChanged && old.StandardCode == "establishment" {
		start := old.ActualEndDate
		if newlyEnded {
			start = ""
		}
		updated, e := tx.Exec("UPDATE standard_workflows SET followup_start=? WHERE plan_id=? AND followup_start=? AND followup_start<>?", in.ActualEndDate, old.PlanID, start, in.ActualEndDate)
		if e != nil {
			internal(w, e)
			return
		}
		if !newlyEnded && changed(updated) && (wfStatus == "执行中" || wfStatus == "已结题，待验收") {
			if err = deleteWorkflowFollowups(tx, old.PlanID, "status='未完成'"); err != nil {
				internal(w, err)
				return
			}
		}
	}
	if completionDateChanged && old.StandardCode == "acceptance" && wfStatus != "已终止" {
		if _, err = tx.Exec("UPDATE standard_workflows SET followup_stop=? WHERE plan_id=?", in.ActualEndDate, old.PlanID); err != nil {
			internal(w, err)
			return
		}
		if !newlyEnded {
			if _, err = tx.Exec("UPDATE workflow_followups SET status='未完成',result='',updated_by=?,updated_at=?,version=version+1 WHERE plan_id=? AND planned_date<=? AND status='已取消' AND result='验收通过，停止后续跟进'", u.ID, now, old.PlanID, in.ActualEndDate); err != nil {
				internal(w, err)
				return
			}
		}
		if _, err = tx.Exec("UPDATE workflow_followups SET status='已取消',result='验收通过，停止后续跟进',updated_by=?,updated_at=?,version=version+1 WHERE plan_id=? AND planned_date>? AND status='未完成'", u.ID, now, old.PlanID, in.ActualEndDate); err != nil {
			internal(w, err)
			return
		}
	}
	if err = generateWorkflowFollowups(tx, old.PlanID, u.ID, now); err != nil {
		internal(w, err)
		return
	}
	if err = syncStandardNodeDates(tx, projectID, old, in, u.ID, now); err != nil {
		internal(w, err)
		return
	}
	projectStatus := ""
	if old.StandardCode == "application_result" && (newlyEnded || originalChoice != choice) {
		if appResult == "失败" {
			projectStatus = "申报失败"
		} else if appResult == "成功" {
			projectStatus = "申报成功"
			if choice == "需要执行" {
				projectStatus = "执行中"
			} else if choice == "无需执行" {
				projectStatus = "已完成"
			}
		}
	}
	if newlyEnded && in.Status == "已完成" {
		switch old.StandardCode {
		case "closing":
			projectStatus = "已结题"
		case "acceptance":
			projectStatus = "已验收"
		}
	}
	if projectStatus != "" {
		effective := in.ActualEndDate
		if !newlyEnded || effective == "" {
			effective = today
		}
		if err = confirmProjectStatus(tx, projectID, projectStatus, effective, u.ID); err != nil {
			internal(w, err)
			return
		}
	}
	if err = insertAudit(tx, projectName, "plan_node", strconv.FormatInt(id, 10), "update", u.ID, old, in); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, projectID)
}

func (s *Server) insertWorkflowEvent(w http.ResponseWriter, r *http.Request, in appendPlanNodeInput, planID int64) {
	if in.AfterNodeID < 1 || in.BeforeNodeID < 1 || strings.TrimSpace(in.EventReason) == "" {
		badRequest(w, "请选择两个相邻节点，并填写事件原因")
		return
	}
	u, _ := s.auth(r)
	now := nowPlan()
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var wfVersion int64
	var status, appResult string
	if err = tx.QueryRow("SELECT version,status,application_result FROM standard_workflows WHERE plan_id=?", planID).Scan(&wfVersion, &status, &appResult); err != nil {
		internal(w, err)
		return
	}
	if wfVersion != in.Version {
		conflict(w, "流程已变化，请刷新后选择插入位置")
		return
	}
	if status == "已完成" || status == "已终止" || appResult == "失败" {
		badRequest(w, "已完成或终止的项目不能增加推进节点")
		return
	}
	a, err := scanWorkflowNode(tx.QueryRow("SELECT "+workflowNodeColumns+" FROM plan_nodes WHERE id=? AND plan_id=?", in.AfterNodeID, planID))
	if err != nil {
		badRequest(w, "前节点不属于当前项目")
		return
	}
	b, err := scanWorkflowNode(tx.QueryRow("SELECT "+workflowNodeColumns+" FROM plan_nodes WHERE id=? AND plan_id=?", in.BeforeNodeID, planID))
	if err != nil {
		badRequest(w, "后节点不属于当前项目")
		return
	}
	if a.FollowupID != 0 || b.FollowupID != 0 {
		badRequest(w, "事件区间请选择相邻主节点")
		return
	}
	if b.SortOrder != a.SortOrder+1 {
		badRequest(w, "事件节点必须插在两个相邻节点之间")
		return
	}
	// Historical events use progress records so inserting a node cannot reverse active work.
	if _, err = tx.Exec("UPDATE plan_nodes SET sort_order=sort_order+1,updated_by=?,updated_at=?,version=version+1 WHERE plan_id=? AND sort_order>=?", u.ID, now, planID, b.SortOrder); err != nil {
		internal(w, err)
		return
	}
	// Inserting an event never starts it automatically. This also permits
	// inserting a not-yet-occurred event between a completed node and the
	// following current node.
	nodeStatus, start := "未开始", ""
	res, err := tx.Exec(`INSERT INTO plan_nodes(plan_id,phase,name,sort_order,planned_end_date,status,actual_start_date,event_reason,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, planID, b.Phase, strings.TrimSpace(in.Name), b.SortOrder, in.PlannedEndDate, nodeStatus, start, strings.TrimSpace(in.EventReason), u.ID, now, u.ID, now)
	if err != nil {
		internal(w, err)
		return
	}
	id, _ := res.LastInsertId()
	if _, err = tx.Exec("UPDATE standard_workflows SET version=version+1 WHERE plan_id=? AND version=?", planID, in.Version); err != nil {
		internal(w, err)
		return
	}
	var name string
	if err = tx.QueryRow("SELECT project_name FROM projects WHERE project_id=?", in.ProjectID).Scan(&name); err == nil {
		err = insertAudit(tx, name, "plan_node", strconv.FormatInt(id, 10), "insert_event", u.ID, nil, in)
	}
	if err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, in.ProjectID)
}

type cancelPlanNodeInput struct {
	Version int64  `json:"version"`
	Reason  string `json:"reason"`
}

// cancelPlanNode keeps the node and its history while removing it from the
// active route. Standard nodes are immutable; custom events and followups can
// be revoked with an explicit reason.
func (s *Server) cancelPlanNode(w http.ResponseWriter, r *http.Request) {
	id, err := recordID(r)
	if err != nil || id < 1 {
		badRequest(w, "节点编号无效")
		return
	}
	var in cancelPlanNodeInput
	if decode(r, &in) != nil || strings.TrimSpace(in.Reason) == "" {
		badRequest(w, "请填写撤销原因")
		return
	}
	u, _ := s.auth(r)
	now := nowPlan()
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var planID int64
	var projectID, projectName, code, status string
	var version int64
	err = tx.QueryRow(`SELECT n.plan_id,p.project_id,j.project_name,n.standard_code,n.status,n.version
FROM plan_nodes n JOIN project_plans p ON p.id=n.plan_id JOIN projects j ON j.project_id=p.project_id WHERE n.id=?`, id).
		Scan(&planID, &projectID, &projectName, &code, &status, &version)
	if err != nil {
		notFound(w, "节点不存在")
		return
	}
	if code != "" && !strings.HasPrefix(code, "followup_") {
		badRequest(w, "标准节点不能撤销作废")
		return
	}
	if version != in.Version {
		conflict(w, "节点已被其他用户修改")
		return
	}
	if status == "已完成" || status == "已取消" || status == "已跳过" {
		badRequest(w, "已结束节点不能撤销作废")
		return
	}
	if strings.HasPrefix(code, "followup_") {
		followupID := followupNodeID(code)
		if followupID < 1 {
			badRequest(w, "周期跟进节点无效")
			return
		}
		if _, err = tx.Exec(`UPDATE workflow_followups SET status='已跳过',result=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, strings.TrimSpace(in.Reason), u.ID, now, followupID, in.Version); err != nil {
			internal(w, err)
			return
		}
		if err = syncFollowupNodes(tx, planID, u.ID, now); err != nil {
			internal(w, err)
			return
		}
	} else {
		if _, err = tx.Exec(`UPDATE plan_nodes SET status='已取消',cancelled_reason=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, strings.TrimSpace(in.Reason), u.ID, now, id, in.Version); err != nil {
			internal(w, err)
			return
		}
		if _, err = tx.Exec(`UPDATE plan_actions SET status='已取消',result=?,updated_by=?,updated_at=?,version=version+1 WHERE node_id=? AND status NOT IN ('已完成','已跳过','已取消')`, strings.TrimSpace(in.Reason), id, u.ID, now); err != nil {
			internal(w, err)
			return
		}
	}
	if err = insertAudit(tx, projectName, "plan_node", strconv.FormatInt(id, 10), "cancel", u.ID, map[string]any{"status": status, "version": version}, map[string]any{"status": "已取消", "reason": strings.TrimSpace(in.Reason)}); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, projectID)
}

// Month arithmetic is anchored to the original day and clamps month ends, avoiding drift.
func workflowMonthDate(anchor time.Time, months int) time.Time {
	first := time.Date(anchor.Year(), anchor.Month()+time.Month(months), 1, 0, 0, 0, 0, anchor.Location())
	last := first.AddDate(0, 1, -1).Day()
	day := anchor.Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, anchor.Location())
}

func generateWorkflowFollowups(tx *sql.Tx, planID int64, account, now string) error {
	// Clean up cancellations left by the earlier schedule-edit behavior.
	if err := deleteWorkflowFollowups(tx, planID, "status='已取消' AND result IN ('跟进周期或起算日期调整','结题日期调整，停止后续跟进')"); err != nil {
		return err
	}
	var months int
	var start, stop, choice, status, floor string
	if err := tx.QueryRow("SELECT followup_months,followup_start,followup_stop,execution_choice,status,followup_floor FROM standard_workflows WHERE plan_id=?", planID).Scan(&months, &start, &stop, &choice, &status, &floor); err != nil {
		return err
	}
	if months == 0 || start == "" || choice != "需要执行" || status == "已完成" || status == "已终止" || status == "已验收，待评价" {
		return syncFollowupNodes(tx, planID, account, now)
	}
	anchor, err := time.Parse("2006-01-02", start)
	if err != nil {
		return err
	}
	today := time.Now().Format("2006-01-02")
	var closing, closingStatus, actualClosing string
	err = tx.QueryRow(`SELECT status, actual_end_date, CASE WHEN status='已完成' AND actual_end_date<>'' THEN actual_end_date ELSE planned_end_date END
 FROM plan_nodes WHERE plan_id=? AND standard_code='closing'`, planID).Scan(&closingStatus, &actualClosing, &closing)
	if err == sql.ErrNoRows {
		// Histories initialized at acceptance have no execution interval to schedule.
		return syncFollowupNodes(tx, planID, account, now)
	}
	if err != nil {
		return err
	}
	// Completed closing leaves no future execution work, even if its date is unknown.
	if closingStatus == "已完成" && actualClosing == "" {
		return syncFollowupNodes(tx, planID, account, now)
	}
	if closing != "" {
		// A shortened plan removes future periods that have not started.
		if err = deleteWorkflowFollowups(tx, planID, "planned_date>=? AND planned_date>? AND status='未完成'", closing, today); err != nil {
			return err
		}
	}
	// Generate every interval strictly before closing. Without a closing date,
	// materialize due periods and the next period until the horizon is known.
	for i := 1; ; i++ {
		date := workflowMonthDate(anchor, i*months).Format("2006-01-02")
		if (closing != "" && date >= closing) || (stop != "" && date > stop) {
			break
		}
		if floor != "" && date <= floor {
			continue
		}
		if _, err = tx.Exec(`INSERT INTO workflow_followups(plan_id,planned_date,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?)
 ON CONFLICT(plan_id,planned_date) DO NOTHING`, planID, date, account, now, account, now); err != nil {
			return err
		}
		if closing == "" && date > today {
			break
		}
	}
	return syncFollowupNodes(tx, planID, account, now)
}

func (s *Server) configureWorkflowFollowups(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProjectID string `json:"projectId"`
		Version   int64  `json:"version"`
		Months    int    `json:"months"`
		Start     string `json:"start"`
	}
	if decode(r, &in) != nil || in.Months < 1 || in.Months > 120 || !validDate(in.Start, false) || in.Start > time.Now().Format("2006-01-02") {
		badRequest(w, "跟进周期须为1至120个月，起算日期须为真实日期且不晚于今天")
		return
	}
	u, _ := s.auth(r)
	now := nowPlan()
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var planID, version int64
	var months int
	var start, status, name string
	err = tx.QueryRow(`SELECT f.plan_id,f.version,f.followup_months,f.followup_start,f.status,j.project_name FROM standard_workflows f JOIN project_plans p ON p.id=f.plan_id JOIN projects j ON j.project_id=p.project_id WHERE p.project_id=?`, in.ProjectID).Scan(&planID, &version, &months, &start, &status, &name)
	if err != nil {
		notFound(w, "标准项目流程不存在")
		return
	}
	if version != in.Version {
		conflict(w, "跟进安排已更新，请刷新后重试")
		return
	}
	if status == "已完成" || status == "已终止" || status == "申报失败，已终止" || status == "已验收，待评价" {
		badRequest(w, "项目已结束执行，不能调整后续跟进安排")
		return
	}
	previousFollowups, e := readWorkflowFollowups(tx, planID)
	if e != nil {
		internal(w, e)
		return
	}
	if months != in.Months || start != in.Start {
		// Correcting settings replaces unstarted arrangements directly.
		if err = deleteWorkflowFollowups(tx, planID, "status='未完成'"); err != nil {
			internal(w, err)
			return
		}
	}
	res, err := tx.Exec("UPDATE standard_workflows SET followup_months=?,followup_start=?,version=version+1 WHERE plan_id=? AND version=?", in.Months, in.Start, planID, in.Version)
	if err != nil {
		internal(w, err)
		return
	}
	if !changed(res) {
		conflict(w, "跟进安排已更新")
		return
	}
	if err = generateWorkflowFollowups(tx, planID, u.ID, now); err == nil {
		err = insertAudit(tx, name, "project_plan", strconv.FormatInt(planID, 10), "configure_followups", u.ID, map[string]any{"months": months, "start": start, "followups": previousFollowups}, in)
	}
	if err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, in.ProjectID)
}

func (s *Server) updateWorkflowFollowup(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in WorkflowFollowup
	if decode(r, &in) != nil || id < 1 || !map[string]bool{"未完成": true, "进行中": true, "已完成": true, "已跳过": true}[in.Status] {
		badRequest(w, "跟进数据无效")
		return
	}
	if (in.Status == "已完成" && (in.ActualDate == "" || strings.TrimSpace(in.Result) == "")) || (in.Status == "已跳过" && strings.TrimSpace(in.Result) == "") {
		badRequest(w, "完成跟进须填写实际日期和结果，跳过须填写原因")
		return
	}
	if !validDate(in.ActualDate, false) || in.ActualDate > time.Now().Format("2006-01-02") || (!endedNode(in.Status) && in.ActualDate != "") {
		badRequest(w, "实际跟进日期无效")
		return
	}
	u, _ := s.auth(r)
	now := nowPlan()
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var old WorkflowFollowup
	var projectID, name, stop string
	err = tx.QueryRow(`SELECT f.id,f.plan_id,f.planned_date,f.actual_date,f.status,f.result,f.version,p.project_id,j.project_name,s.followup_stop FROM workflow_followups f JOIN project_plans p ON p.id=f.plan_id JOIN projects j ON j.project_id=p.project_id JOIN standard_workflows s ON s.plan_id=p.id WHERE f.id=?`, id).Scan(&old.ID, &old.PlanID, &old.PlannedDate, &old.ActualDate, &old.Status, &old.Result, &old.Version, &projectID, &name, &stop)
	if err != nil {
		notFound(w, "跟进计划不存在")
		return
	}
	if old.Version != in.Version {
		conflict(w, "跟进记录已更新")
		return
	}
	if old.Status == "已取消" || (endedNode(old.Status) && in.Status != old.Status) {
		badRequest(w, "已结束的跟进不能重新开展")
		return
	}
	if old.Status == "进行中" && in.Status == "未完成" {
		badRequest(w, "已开展的跟进不能退回未完成")
		return
	}
	if in.Status == "已完成" {
		var pending int
		if err = tx.QueryRow(`SELECT COUNT(*) FROM plan_actions a JOIN plan_nodes n ON n.id=a.node_id WHERE n.plan_id=? AND n.standard_code=? AND a.status NOT IN ('已完成','已跳过','已取消')`, old.PlanID, fmt.Sprintf("followup_%d", old.ID)).Scan(&pending); err != nil {
			internal(w, err)
			return
		}
		if pending > 0 {
			badRequest(w, "请先完成或明确跳过该节点的全部计划")
			return
		}
	}
	if stop != "" && in.ActualDate > stop {
		badRequest(w, "实际跟进日期不能晚于验收通过日期")
		return
	}
	in.ID, in.PlanID, in.PlannedDate = old.ID, old.PlanID, old.PlannedDate
	res, err := tx.Exec("UPDATE workflow_followups SET actual_date=?,status=?,result=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?", in.ActualDate, in.Status, in.Result, u.ID, now, id, in.Version)
	if err != nil {
		internal(w, err)
		return
	}
	if !changed(res) {
		conflict(w, "跟进记录已更新")
		return
	}
	if err = generateWorkflowFollowups(tx, old.PlanID, u.ID, now); err == nil {
		err = insertAudit(tx, name, "workflow_followup", strconv.FormatInt(id, 10), "update", u.ID, old, in)
	}
	if err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, projectID)
}

func (s *Server) saveWorkflowAction(w http.ResponseWriter, r *http.Request, create bool) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var in PlanAction
	if decode(r, &in) != nil || id < 1 || strings.TrimSpace(in.Name) == "" {
		badRequest(w, "计划名称不能为空")
		return
	}
	u, _ := s.auth(r)
	now := nowPlan()
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var old PlanAction
	if create {
		in.NodeID = id
		in.Standard = false
	} else {
		err = tx.QueryRow(`SELECT id,node_id,name,planned_end_date,actual_end_date,status,result,next_plan,reference,created_by,created_at,updated_by,updated_at,version,standard FROM plan_actions WHERE id=?`, id).Scan(&old.ID, &old.NodeID, &old.Name, &old.PlannedEndDate, &old.ActualEndDate, &old.Status, &old.Result, &old.NextPlan, &old.Reference, &old.CreatedBy, &old.CreatedAt, &old.UpdatedBy, &old.UpdatedAt, &old.Version, &old.Standard)
		if err != nil {
			notFound(w, "计划不存在")
			return
		}
		if old.Version != in.Version {
			conflict(w, "计划已被其他用户修改")
			return
		}
		in.NodeID, in.ID, in.Standard = old.NodeID, old.ID, old.Standard
		if old.Standard && in.Name != old.Name {
			badRequest(w, "标准计划的工作内容固定")
			return
		}
	}
	var name, nodeStatus string
	var standardFlow bool
	err = tx.QueryRow(`SELECT j.project_name,n.status,EXISTS(SELECT 1 FROM standard_workflows f WHERE f.plan_id=p.id) FROM plan_nodes n JOIN project_plans p ON p.id=n.plan_id JOIN projects j ON j.project_id=p.project_id WHERE n.id=?`, in.NodeID).Scan(&name, &nodeStatus, &standardFlow)
	if err != nil {
		notFound(w, "节点不存在")
		return
	}
	if standardFlow && endedNode(nodeStatus) && (create || !endedNode(in.Status)) {
		badRequest(w, "节点已结束，不能增加未完成计划或重新开展计划")
		return
	}
	if standardFlow && in.Status == "已取消" {
		badRequest(w, "不适用的计划请选择已跳过并填写原因")
		return
	}
	if standardFlow && in.Status != "已完成" && in.ActualEndDate != "" {
		badRequest(w, "未完成或已跳过的计划不填写实际完成日期")
		return
	}
	if in.Status == "已跳过" && strings.TrimSpace(in.Result) == "" {
		badRequest(w, "请填写跳过计划的原因")
		return
	}
	if err = validatePlanAction(&in); err != nil {
		badRequest(w, err.Error())
		return
	}
	if create {
		res, e := tx.Exec(`INSERT INTO plan_actions(node_id,name,planned_end_date,actual_end_date,status,result,next_plan,reference,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, in.NodeID, in.Name, in.PlannedEndDate, in.ActualEndDate, in.Status, in.Result, in.NextPlan, in.Reference, u.ID, now, u.ID, now)
		if e != nil {
			internal(w, e)
			return
		}
		in.ID, _ = res.LastInsertId()
		in.CreatedBy, in.CreatedAt, in.Version = u.ID, now, 1
	} else {
		res, e := tx.Exec(`UPDATE plan_actions SET name=?,planned_end_date=?,actual_end_date=?,status=?,result=?,next_plan=?,reference=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, in.Name, in.PlannedEndDate, in.ActualEndDate, in.Status, in.Result, in.NextPlan, in.Reference, u.ID, now, id, in.Version)
		if e != nil {
			internal(w, e)
			return
		}
		if !changed(res) {
			conflict(w, "计划已被其他用户修改")
			return
		}
		in.CreatedBy, in.CreatedAt, in.Version = old.CreatedBy, old.CreatedAt, old.Version+1
	}
	in.UpdatedBy, in.UpdatedAt = u.ID, now
	action := "update"
	if create {
		action = "create"
	}
	if err = insertAudit(tx, name, "plan_action", strconv.FormatInt(in.ID, 10), action, u.ID, old, in); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	code := 200
	if create {
		code = 201
	}
	jsonOut(w, code, in)
}

func syncStandardNodeDates(tx *sql.Tx, projectID string, old, in PlanNode, account, now string) error {
	p, err := scanProject(tx.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_id=?", projectID))
	if err != nil {
		return err
	}
	next := p
	if in.Status == "已完成" && (old.Status != "已完成" || in.ActualEndDate != old.ActualEndDate) {
		switch old.StandardCode {
		case "reporting":
			next.ReportingDate = in.ActualEndDate
		case "decision":
			next.DecisionDate = in.ActualEndDate
		case "submission":
			next.ApplicationDate = in.ActualEndDate
		case "application_result":
			if in.ApplicationResult == "成功" {
				next.SuccessDate = in.ActualEndDate
			}
		case "confidentiality":
			next.ConfidentialityDate = in.ActualEndDate
		case "establishment":
			next.EstablishmentDate = in.ActualEndDate
		case "midterm":
			next.ActualMidtermDate = in.ActualEndDate
		case "closing":
			next.ActualEndDate = in.ActualEndDate
		case "acceptance":
			next.AcceptanceDate = in.ActualEndDate
		}
	}
	if old.StandardCode == "midterm" {
		next.PlannedMidtermDate = in.PlannedEndDate
	}
	if old.StandardCode == "closing" {
		next.PlannedEndDate = in.PlannedEndDate
	}
	if jsonString(p) == jsonString(next) {
		return nil
	}
	next.UpdatedBy, next.UpdatedAt, next.Version = account, now, p.Version+1
	if _, err = updateProjectRecord(tx, next, p.Version); err != nil {
		return err
	}
	return insertAudit(tx, p.ProjectName, "project", projectID, "sync_standard_node", account, p, next)
}

// Time maintenance may change a plan date, but cannot complete a workflow node.
func syncStandardPlanDates(tx *sql.Tx, p Project, account, now string) error {
	for _, field := range []struct{ code, date string }{{"midterm", p.PlannedMidtermDate}, {"closing", p.PlannedEndDate}} {
		old, err := scanWorkflowNode(tx.QueryRow("SELECT "+workflowNodeColumns+" FROM plan_nodes WHERE plan_id=(SELECT id FROM project_plans WHERE project_id=?) AND standard_code=?", p.ID, field.code))
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		if old.PlannedEndDate == field.date {
			continue
		}
		if _, err = tx.Exec("UPDATE plan_nodes SET planned_end_date=?,updated_by=?,updated_at=?,version=version+1 WHERE id=?", field.date, account, now, old.ID); err != nil {
			return err
		}
		next := old
		next.PlannedEndDate, next.Version = field.date, old.Version+1
		if err = insertAudit(tx, p.ProjectName, "plan_node", strconv.FormatInt(old.ID, 10), "sync_plan_date", account, old, next); err != nil {
			return err
		}
	}
	var planID int64
	err := tx.QueryRow(`SELECT f.plan_id FROM standard_workflows f JOIN project_plans p ON p.id=f.plan_id WHERE p.project_id=?`, p.ID).Scan(&planID)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if p.EstablishmentDate != "" {
		if _, err = tx.Exec("UPDATE standard_workflows SET followup_start=?,version=version+1 WHERE plan_id=? AND followup_start=''", p.EstablishmentDate, planID); err != nil {
			return err
		}
	}
	return generateWorkflowFollowups(tx, planID, account, now)
}

func terminateStandardWorkflow(tx *sql.Tx, p Project, account, now, reason string) error {
	var planID int64
	err := tx.QueryRow("SELECT f.plan_id FROM standard_workflows f JOIN project_plans p ON p.id=f.plan_id WHERE p.project_id=?", p.ID).Scan(&planID)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE plan_nodes SET status='已取消',cancelled_reason=?,updated_by=?,updated_at=?,version=version+1 WHERE plan_id=? AND status IN ('未开始','进行中','已阻塞')", reason, account, now, planID); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE plan_actions SET status='已取消',result=?,updated_by=?,updated_at=?,version=version+1 WHERE node_id IN (SELECT id FROM plan_nodes WHERE plan_id=? AND status='已取消') AND status IN ('未完成','进行中')", reason, account, now, planID); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE workflow_followups SET status='已取消',result=?,updated_by=?,updated_at=?,version=version+1 WHERE plan_id=? AND status='未完成' AND planned_date>?", reason, account, now, planID, now[:10]); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE standard_workflows SET status='已终止',followup_stop=?,version=version+1 WHERE plan_id=?", now[:10], planID); err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE workflow_followups SET status='已取消',result=?,updated_by=?,updated_at=?,version=version+1 WHERE plan_id=? AND status IN ('未完成','进行中')", reason, account, now, planID); err != nil {
		return err
	}
	if err = syncFollowupNodes(tx, planID, account, now); err != nil {
		return err
	}
	return insertAudit(tx, p.ProjectName, "workflow_status", p.ID, "stop", account, nil, map[string]any{"status": "已终止", "effectiveDate": now[:10], "reason": reason})
}
