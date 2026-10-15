package app

import (
	"database/sql"
)

func readProjectPlan(db businessReader, id string) (ProjectPlan, error) {
	p := ProjectPlan{ProjectID: id, Nodes: []PlanNode{}}
	e := db.QueryRow("SELECT id,template_name FROM project_plans WHERE project_id=?", id).Scan(&p.ID, &p.TemplateName)
	if e == sql.ErrNoRows {
		p.InitializationRequired = true
		return p, nil
	}
	if e != nil {
		return p, e
	}
	var pending int
	e = db.QueryRow("SELECT count(*) FROM project_workflow_initializations WHERE project_id=? AND initialized=0", id).Scan(&pending)
	if e != nil {
		return p, e
	}
	p.InitializationRequired = pending > 0
	rows, e := db.Query("SELECT "+workflowNodeColumns+" FROM plan_nodes WHERE plan_id=? ORDER BY sort_order,id", p.ID)
	if e != nil {
		return p, e
	}
	for rows.Next() {
		n, err := scanWorkflowNode(rows)
		if err != nil {
			rows.Close()
			return p, err
		}
		p.Nodes = append(p.Nodes, n)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return p, e
	}
	for i := range p.Nodes {
		actions, err := db.Query("SELECT id,node_id,name,planned_end_date,actual_end_date,status,result,next_plan,reference,created_by,created_at,updated_by,updated_at,version,standard FROM plan_actions WHERE node_id=? ORDER BY id", p.Nodes[i].ID)
		if err != nil {
			return p, err
		}
		p.Nodes[i].Actions = []PlanAction{}
		for actions.Next() {
			var a PlanAction
			if e = actions.Scan(&a.ID, &a.NodeID, &a.Name, &a.PlannedEndDate, &a.ActualEndDate, &a.Status, &a.Result, &a.NextPlan, &a.Reference, &a.CreatedBy, &a.CreatedAt, &a.UpdatedBy, &a.UpdatedAt, &a.Version, &a.Standard); e != nil {
				actions.Close()
				return p, e
			}
			p.Nodes[i].Actions = append(p.Nodes[i].Actions, a)
		}
		e = actions.Err()
		actions.Close()
		if e != nil {
			return p, e
		}
	}
	wf := &StandardWorkflow{}
	e = db.QueryRow("SELECT status,application_result,execution_choice,followup_months,followup_start,followup_stop,version FROM standard_workflows WHERE plan_id=?", p.ID).Scan(&wf.Status, &wf.ApplicationResult, &wf.ExecutionChoice, &wf.FollowupMonths, &wf.FollowupStart, &wf.FollowupStop, &wf.Version)
	if e != nil {
		return p, e
	}
	wf.Followups, e = readWorkflowFollowups(db, p.ID)
	if e != nil {
		return p, e
	}
	p.Workflow = wf
	for i := range p.Nodes {
		if p.Nodes[i].StandardCode == "application_result" {
			p.Nodes[i].ApplicationResult = wf.ApplicationResult
			p.Nodes[i].ExecutionChoice = wf.ExecutionChoice
			if wf.ApplicationResult == "成功" {
				p.Nodes[i].Name = "申报成功"
			}
		}
	}
	return p, nil
}
func confirmProjectStatus(tx *sql.Tx, id, status, date, operator string) error {
	if err := validateProjectStatus(status); err != nil {
		return err
	}
	p, e := scanProject(tx.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_id=?", id))
	if e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE projects SET project_status=?,version=version+1,updated_by=?,updated_at=? WHERE project_id=?", status, operator, nowRFC(), id); e != nil {
		return e
	}
	if e = writeStatusHistory(tx, p, status, date, "用户确认流程结果", operator); e != nil {
		return e
	}
	return insertAudit(tx, p.ProjectName, "workflow_status", id, "confirm", operator, nil, map[string]string{"status": status, "effectiveDate": date})
}
