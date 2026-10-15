package app

import (
	"database/sql"
	"fmt"
	"net/http"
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
func projectByID(db businessReader, id string) (Project, error) {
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
	err = s.db.QueryRow("SELECT id,project_id,template_name FROM project_plans WHERE project_id=?", id).Scan(&plan.ID, &plan.ProjectID, &plan.TemplateName)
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
func (s *Server) createProjectPlan(w http.ResponseWriter, r *http.Request) {
	s.initializeStandardPlan(w, r)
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
	if decode(r, &in) != nil || in.ProjectID == "" || strings.TrimSpace(in.Name) == "" {
		badRequest(w, "节点信息无效")
		return
	}
	if !validDate(in.PlannedEndDate, false) {
		badRequest(w, "计划日期无效")
		return
	}
	var id int64
	if e := s.db.QueryRow("SELECT id FROM project_plans WHERE project_id=?", in.ProjectID).Scan(&id); e != nil {
		notFound(w, "项目流程不存在")
		return
	}
	s.insertWorkflowEvent(w, r, in, id)
}
func (s *Server) updatePlanNode(w http.ResponseWriter, r *http.Request) {
	id, e := recordID(r)
	if e != nil || id < 1 {
		badRequest(w, "节点编号无效")
		return
	}
	s.updateWorkflowNode(w, r, id)
}
