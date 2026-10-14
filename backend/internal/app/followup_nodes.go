package app

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

func followupNodeID(code string) int64 {
	if !strings.HasPrefix(code, "followup_") {
		return 0
	}
	id, _ := strconv.ParseInt(strings.TrimPrefix(code, "followup_"), 10, 64)
	return id
}

// Remove superseded arrangements, including their timeline nodes and planned actions.
// Recorded project activity remains available without the deleted node association.
func deleteWorkflowFollowups(tx *sql.Tx, planID int64, condition string, args ...any) error {
	params := append([]any{planID}, args...)
	rows, err := tx.Query("SELECT id FROM workflow_followups WHERE plan_id=? AND ("+condition+")", params...)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		code := fmt.Sprintf("followup_%d", id)
		if _, err = tx.Exec(`UPDATE project_issues SET payload=json_remove(payload,'$.nodeId'),version=version+1
 WHERE json_extract(payload,'$.nodeId')=(SELECT id FROM plan_nodes WHERE plan_id=? AND standard_code=?)`, planID, code); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM plan_nodes WHERE plan_id=? AND standard_code=?", planID, code); err != nil {
			return err
		}
		if _, err = tx.Exec("DELETE FROM workflow_followups WHERE id=?", id); err != nil {
			return err
		}
	}
	return nil
}

// Followups are real nodes so progress, issues and plans can link to them.
// Their order is independent of the serial main workflow; the map places them by date.
func syncFollowupNodes(tx *sql.Tx, planID int64, account, now string) error {
	followups, err := readWorkflowFollowups(tx, planID)
	if err != nil {
		return err
	}
	for _, f := range followups {
		code := fmt.Sprintf("followup_%d", f.ID)
		status := f.Status
		if status == "未完成" {
			status = "未开始"
		}
		skipped := status == "已跳过"
		if skipped {
			status = "已取消"
		}
		result, reason := "", ""
		if status == "已完成" {
			result = f.Result
		}
		if status == "已取消" {
			reason = f.Result
		}
		_, err = tx.Exec(`INSERT INTO plan_nodes(plan_id,phase,name,sort_order,standard_code,planned_end_date,actual_end_date,status,completion_result,cancelled_reason,skipped,created_by,created_at,updated_by,updated_at)
 VALUES(?,'执行','周期进度跟进',?,?,?,?,?,?,?,?,?,?,?,?)
 ON CONFLICT(plan_id,standard_code) WHERE standard_code<>'' DO UPDATE SET
 planned_end_date=excluded.planned_end_date,actual_end_date=excluded.actual_end_date,status=excluded.status,
 completion_result=excluded.completion_result,cancelled_reason=excluded.cancelled_reason,skipped=excluded.skipped,
 updated_by=excluded.updated_by,updated_at=excluded.updated_at,version=plan_nodes.version+1
 WHERE plan_nodes.planned_end_date<>excluded.planned_end_date OR plan_nodes.actual_end_date<>excluded.actual_end_date
 OR plan_nodes.status<>excluded.status OR plan_nodes.completion_result<>excluded.completion_result
 OR plan_nodes.cancelled_reason<>excluded.cancelled_reason OR plan_nodes.skipped<>excluded.skipped`,
			planID, 1000000000+f.ID, code, f.PlannedDate, f.ActualDate, status, result, reason, skipped, account, now, account, now)
		if err != nil {
			return err
		}
		if status == "已取消" {
			actionStatus := "已取消"
			if skipped {
				actionStatus = "已跳过"
			}
			if _, err = tx.Exec(`UPDATE plan_actions SET status=?,result=?,updated_by=?,updated_at=?,version=version+1
 WHERE node_id=(SELECT id FROM plan_nodes WHERE plan_id=? AND standard_code=?) AND status IN ('未完成','进行中')`, actionStatus, reason, account, now, planID, code); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Server) installFollowupNodes() error {
	rows, err := s.db.Query("SELECT plan_id FROM standard_workflows")
	if err != nil {
		return err
	}
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(`UPDATE standard_workflows SET followup_months=3,version=version+1 WHERE followup_months=0`); err != nil {
		return err
	}
	for _, id := range ids {
		if err = generateWorkflowFollowups(tx, id, "system", nowPlan()); err != nil {
			return err
		}
	}
	return tx.Commit()
}
