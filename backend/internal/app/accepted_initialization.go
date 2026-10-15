package app

import (
	"database/sql"
	"fmt"
)

func acceptedProject(p Project) bool {
	return p.ProjectStatus != "已终止" && p.ProjectStatus != "申报失败" && (p.AcceptanceDate != "" || p.ProjectStatus == "已验收")
}

// Acceptance is a confirmed historical milestone; evaluation defaults to pending.
func initializeAcceptedPlan(db projectExecer, p Project) error {
	if p.UpdatedAt == "" {
		p.UpdatedAt = nowRFC()
	}
	res, err := db.Exec(`INSERT INTO project_plans(project_id,template_name,created_by,created_at,updated_by,updated_at) VALUES(?,'标准项目流程',?,?,?,?)`, p.ID, p.UpdatedBy, p.UpdatedAt, p.UpdatedBy, p.UpdatedAt)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = db.Exec(`INSERT INTO standard_workflows(plan_id,status,application_result,execution_choice,followup_stop,followup_floor,followup_months) VALUES(?,'已验收，待评价','成功','需要执行',?,?,3)`, id, p.AcceptanceDate, p.UpdatedAt[:10]); err != nil {
		return err
	}
	acceptance := executionNodes[len(executionNodes)-1]
	acceptance.actions = nil
	if err = insertStandardNodes(db, id, []standardNodeSpec{acceptance, evaluationNode}, 1, p.UpdatedBy, p.UpdatedAt); err != nil {
		return err
	}
	if _, err = db.Exec(`UPDATE plan_nodes SET status='已完成',actual_end_date=?,completion_result='依据项目验收资料自动初始化：验收通过' WHERE plan_id=? AND standard_code='acceptance'`, p.AcceptanceDate, id); err != nil {
		return err
	}
	if _, err = db.Exec(`UPDATE plan_nodes SET status='进行中',actual_start_date=? WHERE plan_id=? AND standard_code='evaluation'`, p.AcceptanceDate, id); err != nil {
		return err
	}
	_, err = db.Exec(`INSERT INTO project_workflow_initializations(project_id,initialized) VALUES(?,1) ON CONFLICT(project_id) DO UPDATE SET initialized=1`, p.ID)
	return err
}

func autoInitializeAcceptedProject(tx *sql.Tx, p Project, operator, now string) error {
	if !acceptedProject(p) {
		return nil
	}
	if !validDate(p.AcceptanceDate, false) || p.AcceptanceDate > todayBusiness() {
		return fmt.Errorf("项目%s验收日期无效", p.ProjectName)
	}
	required, err := workflowInitializationRequired(tx, p.ID)
	if err != nil || !required {
		return err
	}
	// A previous confirmed evaluation must never be reset to pending.
	var evaluations int
	if err = tx.QueryRow(`SELECT COUNT(*) FROM plan_nodes n JOIN project_plans p ON p.id=n.plan_id WHERE p.project_id=? AND n.standard_code='evaluation'`, p.ID).Scan(&evaluations); err != nil {
		return err
	}
	if evaluations > 0 {
		_, err = tx.Exec(`UPDATE project_workflow_initializations SET initialized=1 WHERE project_id=?`, p.ID)
		return err
	}
	// Deleting obsolete nodes unlinks progress via ON DELETE SET NULL;
	// project progress, issues, and their history remain available.
	if _, err = tx.Exec(`UPDATE project_issues SET payload=json_set(payload,'$.nodeId',NULL) WHERE project_id=? AND json_extract(payload,'$.nodeId') IN (SELECT n.id FROM plan_nodes n JOIN project_plans p ON p.id=n.plan_id WHERE p.project_id=?)`, p.ID, p.ID); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM project_plans WHERE project_id=?", p.ID); err != nil {
		return err
	}
	p.UpdatedBy, p.UpdatedAt = operator, now
	if err = initializeAcceptedPlan(tx, p); err != nil {
		return err
	}
	if p.ProjectStatus != "已验收" {
		date := p.AcceptanceDate
		if date == "" {
			date = todayBusiness()
		}
		if err = confirmProjectStatus(tx, p.ID, "已验收", date, operator); err != nil {
			return err
		}
	}
	return insertAudit(tx, p.ProjectName, "project_plan", p.ID, "auto_initialize_accepted", operator, nil, map[string]string{"acceptanceDate": p.AcceptanceDate, "evaluation": "进行中"})
}

func autoInitializeAcceptedProjects(tx *sql.Tx) error {
	rows, err := tx.Query("SELECT " + projectColumns + " FROM projects WHERE acceptance_date<>'' OR project_status='已验收'")
	if err != nil {
		return err
	}
	projects := []Project{}
	for rows.Next() {
		p, e := scanProject(rows)
		if e != nil {
			rows.Close()
			return e
		}
		projects = append(projects, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range projects {
		if err = autoInitializeAcceptedProject(tx, p, "u-admin", nowRFC()); err != nil {
			return err
		}
	}
	return nil
}
