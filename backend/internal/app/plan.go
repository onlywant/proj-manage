package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func nowPlan() string { return time.Now().Format(time.RFC3339) }

func (s *Server) requireProjectPlan(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.require(w, r); !ok {
			return
		}
		handler(w, r)
	}
}

func projectByID(db *sql.DB, id string) (Project, error) {
	if strings.TrimSpace(id) == "" {
		return Project{}, fmt.Errorf("项目ID不能为空")
	}
	return scanProject(db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_id=?", id))
}

func (s *Server) projectPlan(w http.ResponseWriter, r *http.Request) {
	s.writeProjectPlan(w, r.URL.Query().Get("projectId"))
}

func (s *Server) writeProjectPlan(w http.ResponseWriter, id string) {
	if _, err := projectByID(s.db, id); err != nil {
		notFound(w, "项目不存在")
		return
	}
	var plan ProjectPlan
	var err error
	plan.InitializationRequired, err = workflowInitializationRequired(s.db, id)
	if err != nil {
		internal(w, err)
		return
	}
	err = s.db.QueryRow("SELECT id,project_id,template_id,template_name FROM project_plans WHERE project_id=?", id).Scan(&plan.ID, &plan.ProjectID, &plan.TemplateID, &plan.TemplateName)
	if err == sql.ErrNoRows {
		jsonOut(w, 200, ProjectPlan{ProjectID: id, Nodes: []PlanNode{}, InitializationRequired: true})
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	plan.Nodes, err = s.planNodes(plan.ID)
	if err != nil {
		internal(w, err)
		return
	}
	plan.Workflow, err = s.readWorkflow(plan.ID)
	if err != nil {
		internal(w, err)
		return
	}
	if plan.Workflow != nil {
		for i := range plan.Nodes {
			if plan.Nodes[i].StandardCode == "application_result" {
				plan.Nodes[i].ApplicationResult = plan.Workflow.ApplicationResult
				plan.Nodes[i].ExecutionChoice = plan.Workflow.ExecutionChoice
				if plan.Workflow.ApplicationResult == "成功" {
					plan.Nodes[i].Name = "申报成功"
				}
			}
		}
	}
	jsonOut(w, 200, plan)
}

func (s *Server) planNodes(planID int64) ([]PlanNode, error) {
	rows, err := s.db.Query("SELECT "+workflowNodeColumns+" FROM plan_nodes WHERE plan_id=? ORDER BY sort_order,id", planID)
	if err != nil {
		return nil, err
	}
	out := make([]PlanNode, 0)
	for rows.Next() {
		n, scanErr := scanWorkflowNode(rows)
		if scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		out = append(out, n)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Actions, err = s.planActions(out[i].ID)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Server) planActions(nodeID int64) ([]PlanAction, error) {
	rows, err := s.db.Query(`SELECT id,node_id,name,planned_end_date,actual_end_date,status,result,next_plan,reference,created_by,created_at,updated_by,updated_at,version,standard FROM plan_actions WHERE node_id=? ORDER BY id`, nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]PlanAction, 0)
	for rows.Next() {
		var a PlanAction
		if err = rows.Scan(&a.ID, &a.NodeID, &a.Name, &a.PlannedEndDate, &a.ActualEndDate, &a.Status, &a.Result, &a.NextPlan, &a.Reference, &a.CreatedBy, &a.CreatedAt, &a.UpdatedBy, &a.UpdatedAt, &a.Version, &a.Standard); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

type planNodeInput struct {
	Phase, Name, Description, PlannedEndDate string
	SortOrder                                int
}
type createPlanInput struct {
	ProjectID    string          `json:"projectId"`
	TemplateID   *int64          `json:"templateId"`
	TemplateName string          `json:"templateName"`
	Nodes        []planNodeInput `json:"nodes"`
}

func (s *Server) createProjectPlan(w http.ResponseWriter, r *http.Request) {
	s.initializeStandardPlan(w, r)
}

func (s *Server) createProjectPlanWithReplacement(w http.ResponseWriter, r *http.Request, allowReplacement bool) {
	var in createPlanInput
	if decode(r, &in) != nil || strings.TrimSpace(in.ProjectID) == "" || len(in.Nodes) == 0 {
		badRequest(w, "请至少添加一个推进节点")
		return
	}
	if _, err := projectByID(s.db, in.ProjectID); err != nil {
		notFound(w, "项目不存在")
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
	var existing int
	if err = tx.QueryRow("SELECT COUNT(*) FROM project_plans WHERE project_id=?", in.ProjectID).Scan(&existing); err != nil {
		internal(w, err)
		return
	}
	if existing > 0 {
		var standard int
		if err = tx.QueryRow("SELECT COUNT(*) FROM standard_workflows f JOIN project_plans p ON p.id=f.plan_id WHERE p.project_id=?", in.ProjectID).Scan(&standard); err != nil {
			internal(w, err)
			return
		}
		if standard > 0 {
			conflict(w, "标准项目流程不能被自定义模板替换")
			return
		}
		if !allowReplacement {
			conflict(w, "项目已有推进计划，请维护现有节点")
			return
		}
		var evidence int
		err = tx.QueryRow(`SELECT COUNT(*) FROM plan_nodes n JOIN project_plans p ON p.id=n.plan_id WHERE p.project_id=? AND
		(n.status NOT IN ('未开始','进行中') OR n.actual_end_date<>'' OR n.completion_result<>'' OR n.completion_evidence<>'' OR n.blocked_reason<>'' OR n.cancelled_reason<>''
		OR EXISTS(SELECT 1 FROM plan_actions a WHERE a.node_id=n.id) OR EXISTS(SELECT 1 FROM progress_links l WHERE l.node_id=n.id))`, in.ProjectID).Scan(&evidence)
		if err != nil {
			internal(w, err)
			return
		}
		if evidence > 0 {
			conflict(w, "已有节点进展、动作或完成记录，不能替换推进计划；请维护现有节点")
			return
		}
		if _, err = tx.Exec("DELETE FROM project_plans WHERE project_id=?", in.ProjectID); err != nil {
			internal(w, err)
			return
		}
	}
	if existing == 0 && allowReplacement {
		badRequest(w, "尚无推进计划，请建立标准申报流程")
		return
	}
	res, err := tx.Exec("INSERT INTO project_plans(project_id,template_id,template_name,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?)", in.ProjectID, in.TemplateID, in.TemplateName, u.ID, now, u.ID, now)
	if err != nil {
		internal(w, err)
		return
	}
	pid, _ := res.LastInsertId()
	for i, n := range in.Nodes {
		name := strings.TrimSpace(n.Name)
		if name == "" {
			badRequest(w, "节点名称不能为空")
			return
		}
		if !validDate(n.PlannedEndDate, false) {
			badRequest(w, "节点计划完成日期无效")
			return
		}
		status := "未开始"
		if i == 0 {
			status = "进行中"
		}
		start := ""
		if i == 0 {
			start = now[:10]
		}
		if _, err = tx.Exec("INSERT INTO plan_nodes(plan_id,phase,name,sort_order,planned_end_date,actual_start_date,status,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)", pid, strings.TrimSpace(n.Phase), name, i+1, strings.TrimSpace(n.PlannedEndDate), start, status, u.ID, now, u.ID, now); err != nil {
			internal(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, in.ProjectID)
}

type appendPlanNodeInput struct {
	ProjectID      string `json:"projectId"`
	Phase          string `json:"phase"`
	Name           string `json:"name"`
	PlannedEndDate string `json:"plannedEndDate"`
	AfterNodeID    int64  `json:"afterNodeId"`
	BeforeNodeID   int64  `json:"beforeNodeId"`
	EventReason    string `json:"eventReason"`
	Version        int64  `json:"version"`
}

func (s *Server) appendPlanNode(w http.ResponseWriter, r *http.Request) {
	var in appendPlanNodeInput
	if decode(r, &in) != nil || strings.TrimSpace(in.ProjectID) == "" || strings.TrimSpace(in.Name) == "" {
		badRequest(w, "节点名称不能为空")
		return
	}
	if !validDate(in.PlannedEndDate, false) {
		badRequest(w, "节点计划完成日期无效")
		return
	}
	var standardPlanID int64
	if err := s.db.QueryRow("SELECT p.id FROM project_plans p JOIN standard_workflows f ON f.plan_id=p.id WHERE p.project_id=?", in.ProjectID).Scan(&standardPlanID); err == nil {
		s.insertWorkflowEvent(w, r, in, standardPlanID)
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
	if err = tx.QueryRow("SELECT id FROM project_plans WHERE project_id=?", in.ProjectID).Scan(&planID); err != nil {
		notFound(w, "项目推进计划不存在")
		return
	}
	var order int
	_ = tx.QueryRow("SELECT COALESCE(MAX(sort_order),0)+1 FROM plan_nodes WHERE plan_id=?", planID).Scan(&order)
	var unfinished int
	if err = tx.QueryRow("SELECT COUNT(*) FROM plan_nodes WHERE plan_id=? AND status NOT IN ('已完成','已取消')", planID).Scan(&unfinished); err != nil {
		internal(w, err)
		return
	}
	status, start := "未开始", ""
	if unfinished == 0 {
		status, start = "进行中", now[:10]
	}
	_, err = tx.Exec("INSERT INTO plan_nodes(plan_id,phase,name,sort_order,planned_end_date,actual_start_date,status,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)", planID, strings.TrimSpace(in.Phase), strings.TrimSpace(in.Name), order, strings.TrimSpace(in.PlannedEndDate), start, status, u.ID, now, u.ID, now)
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

type templateInput struct {
	Name        string          `json:"name"`
	ProjectType string          `json:"projectType"`
	Description string          `json:"description"`
	Nodes       []planNodeInput `json:"nodes"`
}

func (s *Server) savePlanTemplate(w http.ResponseWriter, r *http.Request) {
	var in templateInput
	if decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.ProjectType) == "" || len(in.Nodes) == 0 {
		badRequest(w, "模板名称、项目类型和节点不能为空")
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
	in.Name, in.ProjectType = strings.TrimSpace(in.Name), strings.TrimSpace(in.ProjectType)
	res, err := tx.Exec("INSERT INTO plan_templates(name,project_type,description,created_by,created_at,updated_by,updated_at) VALUES(?,?,?,?,?,?,?)", in.Name, in.ProjectType, in.Description, u.ID, now, u.ID, now)
	if err != nil {
		writeConstraint(w, err)
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		internal(w, err)
		return
	}
	for i, n := range in.Nodes {
		if strings.TrimSpace(n.Name) == "" {
			badRequest(w, "节点名称不能为空")
			return
		}
		if _, err = tx.Exec("INSERT INTO plan_template_nodes(template_id,phase,name,sort_order,description) VALUES(?,?,?,?,?)", id, strings.TrimSpace(n.Phase), strings.TrimSpace(n.Name), i+1, n.Description); err != nil {
			internal(w, err)
			return
		}
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writePlanTemplates(w, in.ProjectType)
}

func (s *Server) listPlanTemplates(w http.ResponseWriter, r *http.Request) {
	s.writePlanTemplates(w, r.URL.Query().Get("projectType"))
}

func (s *Server) writePlanTemplates(w http.ResponseWriter, typ string) {
	rows, err := s.db.Query("SELECT id,name,project_type,description,version,created_by,created_at,updated_by,updated_at FROM plan_templates WHERE (?='' OR project_type=?) ORDER BY updated_at DESC,id DESC", typ, typ)
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]PlanTemplate, 0)
	for rows.Next() {
		var t PlanTemplate
		if err = rows.Scan(&t.ID, &t.Name, &t.ProjectType, &t.Description, &t.Version, &t.CreatedBy, &t.CreatedAt, &t.UpdatedBy, &t.UpdatedAt); err != nil {
			rows.Close()
			internal(w, err)
			return
		}
		out = append(out, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		internal(w, err)
		return
	}
	for i := range out {
		out[i].Nodes, err = s.templateNodes(out[i].ID)
		if err != nil {
			internal(w, err)
			return
		}
	}
	jsonOut(w, 200, out)
}
func (s *Server) templateNodes(id int64) ([]PlanTemplateNode, error) {
	rows, e := s.db.Query("SELECT id,template_id,phase,name,sort_order,description FROM plan_template_nodes WHERE template_id=? ORDER BY sort_order,id", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := make([]PlanTemplateNode, 0)
	for rows.Next() {
		var n PlanTemplateNode
		if e = rows.Scan(&n.ID, &n.TemplateID, &n.Phase, &n.Name, &n.SortOrder, &n.Description); e != nil {
			return nil, e
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func (s *Server) applyProjectPlanTemplate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ProjectID  string `json:"projectId"`
		TemplateID int64  `json:"templateId"`
	}
	if decode(r, &in) != nil || in.TemplateID < 1 || in.ProjectID == "" {
		badRequest(w, "请选择项目和模板")
		return
	}
	var t PlanTemplate
	if err := s.db.QueryRow("SELECT id,name,project_type,description FROM plan_templates WHERE id=?", in.TemplateID).Scan(&t.ID, &t.Name, &t.ProjectType, &t.Description); err != nil {
		notFound(w, "模板不存在")
		return
	}
	var err error
	t.Nodes, err = s.templateNodes(t.ID)
	if err != nil {
		internal(w, err)
		return
	}
	nodes := make([]planNodeInput, len(t.Nodes))
	for i, n := range t.Nodes {
		nodes[i] = planNodeInput{Phase: n.Phase, Name: n.Name, SortOrder: i + 1, Description: n.Description}
	}
	body := createPlanInput{ProjectID: in.ProjectID, TemplateID: &t.ID, TemplateName: t.Name, Nodes: nodes}
	b, _ := json.Marshal(body)
	r.Body = io.NopCloser(bytes.NewReader(b))
	s.createProjectPlanWithReplacement(w, r, true)
}

type httpReadCloser interface {
	Read([]byte) (int, error)
	Close() error
}

func (s *Server) updatePlanNode(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var standardPlanID int64
	if err := s.db.QueryRow("SELECT n.plan_id FROM plan_nodes n JOIN standard_workflows f ON f.plan_id=n.plan_id WHERE n.id=?", id).Scan(&standardPlanID); err == nil {
		s.updateWorkflowNode(w, r, id)
		return
	}
	var in PlanNode
	if decode(r, &in) != nil || id < 1 {
		badRequest(w, "节点数据无效")
		return
	}
	u, _ := s.auth(r)
	now := nowPlan()
	old := PlanNode{}
	err := s.db.QueryRow("SELECT id,plan_id,phase,name,sort_order,planned_end_date,actual_start_date,actual_end_date,status,completion_result,completion_evidence,blocked_reason,cancelled_reason,version FROM plan_nodes WHERE id=?", id).Scan(&old.ID, &old.PlanID, &old.Phase, &old.Name, &old.SortOrder, &old.PlannedEndDate, &old.ActualStartDate, &old.ActualEndDate, &old.Status, &old.CompletionResult, &old.CompletionEvidence, &old.BlockedReason, &old.CancelledReason, &old.Version)
	if err != nil {
		notFound(w, "节点不存在")
		return
	}
	if in.Status == "已完成" && strings.TrimSpace(in.CompletionResult) == "" {
		badRequest(w, "完成节点时必须填写完成结果")
		return
	}
	if in.Status == "已阻塞" && strings.TrimSpace(in.BlockedReason) == "" {
		badRequest(w, "阻塞节点时必须填写阻塞原因")
		return
	}
	if in.Status == "已取消" && strings.TrimSpace(in.CancelledReason) == "" {
		badRequest(w, "取消节点时必须填写取消原因")
		return
	}
	if !map[string]bool{"未开始": true, "进行中": true, "已完成": true, "已阻塞": true, "已取消": true}[in.Status] {
		badRequest(w, "节点状态无效")
		return
	}
	if old.Status == "未开始" && in.Status != "未开始" {
		badRequest(w, "后续节点必须等待前置节点结束")
		return
	}
	if (old.Status == "已完成" || old.Status == "已取消") && in.Status != old.Status {
		badRequest(w, "已结束节点不能重新推进")
		return
	}
	if in.Status == "未开始" && old.Status != "未开始" {
		badRequest(w, "已开始节点不能退回未开始")
		return
	}
	if in.Status == "进行中" && old.Status != "进行中" && old.Status != "已阻塞" {
		badRequest(w, "节点必须按顺序自动进入进行中，不能手工跳过前置节点")
		return
	}
	if in.Status == "已完成" && old.Status != "进行中" && old.Status != "已阻塞" && old.Status != "已完成" {
		badRequest(w, "只有进行中的节点可以完成")
		return
	}
	if !validDate(in.PlannedEndDate, false) {
		badRequest(w, "计划完成日期无效")
		return
	}
	start := old.ActualStartDate
	if start == "" && in.Status == "进行中" {
		start = now[:10]
	}
	end := in.ActualEndDate
	if end != "" {
		if _, err := time.Parse("2006-01-02", end); err != nil {
			badRequest(w, "实际完成日期格式必须为 YYYY-MM-DD")
			return
		}
	}
	if in.Status == "已完成" && end == "" {
		end = now[:10]
	}
	if end != "" && (end > now[:10] || (start != "" && end < start)) {
		badRequest(w, "实际完成日期不能早于开始日期或晚于今天")
		return
	}
	if in.Name == "" {
		in.Name = old.Name
	}
	if strings.TrimSpace(in.Name) == "" {
		badRequest(w, "节点名称不能为空")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var projectID string
	if err = tx.QueryRow("SELECT project_id FROM project_plans WHERE id=?", old.PlanID).Scan(&projectID); err != nil {
		notFound(w, "项目推进计划不存在")
		return
	}
	res, err := tx.Exec("UPDATE plan_nodes SET phase=?,name=?,planned_end_date=?,actual_start_date=?,actual_end_date=?,status=?,completion_result=?,completion_evidence=?,blocked_reason=?,cancelled_reason=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?", in.Phase, in.Name, in.PlannedEndDate, start, end, in.Status, in.CompletionResult, in.CompletionEvidence, in.BlockedReason, in.CancelledReason, u.ID, now, id, in.Version)
	if err != nil {
		internal(w, err)
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		conflict(w, "节点已被其他用户修改")
		return
	}
	if (in.Status == "已完成" || in.Status == "已取消") && old.Status != in.Status {
		nextStart := end
		if nextStart == "" {
			nextStart = now[:10]
		}
		var nextID int64
		err = tx.QueryRow("SELECT id FROM plan_nodes WHERE plan_id=? AND sort_order>? ORDER BY sort_order,id LIMIT 1", old.PlanID, old.SortOrder).Scan(&nextID)
		if err == nil {
			_, err = tx.Exec("UPDATE plan_nodes SET status='进行中',actual_start_date=CASE WHEN actual_start_date='' THEN ? ELSE actual_start_date END,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND status='未开始'", nextStart, u.ID, now, nextID)
		}
	}
	if err != nil && err != sql.ErrNoRows {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	s.writeProjectPlan(w, projectID)
}

func (s *Server) createPlanAction(w http.ResponseWriter, r *http.Request) {
	s.saveWorkflowAction(w, r, true)
}
func (s *Server) updatePlanAction(w http.ResponseWriter, r *http.Request) {
	s.saveWorkflowAction(w, r, false)
}

func validatePlanAction(a *PlanAction) error {
	a.Name = strings.TrimSpace(a.Name)
	if !validDate(a.PlannedEndDate, !a.Standard) {
		return fmt.Errorf("请填写真实的计划完成日期")
	}
	if a.Status == "" {
		a.Status = "未完成"
	}
	if !map[string]bool{"未完成": true, "进行中": true, "已完成": true, "已取消": true, "已跳过": true}[a.Status] {
		return fmt.Errorf("动作状态无效")
	}
	if a.Status == "已完成" && a.ActualEndDate == "" {
		a.ActualEndDate = time.Now().Format("2006-01-02")
	}
	if !validDate(a.ActualEndDate, false) || a.ActualEndDate > time.Now().Format("2006-01-02") {
		return fmt.Errorf("实际完成日期无效或晚于今天")
	}
	return nil
}
