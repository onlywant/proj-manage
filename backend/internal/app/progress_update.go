package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
)

type ProgressUpdate struct {
	Funding    []FundingEntry `json:"funding"`
	Version    int64          `json:"version"`
	Milestones []Milestone    `json:"milestones"`
	Actuals    []Actual       `json:"actuals"`
	Status     *StatusRecord  `json:"status"`
}

func (s *Server) updateProgress(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r)
	if !ok {
		return
	}
	var update ProgressUpdate
	if decode(r, &update) != nil || len(update.Milestones) > 100 || len(update.Actuals) > 200 || len(update.Funding) > 200 {
		badRequest(w, "进展更新内容无效")
		return
	}
	p, err := s.getProject(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if err != nil {
		notFound(w, "项目不存在")
		return
	}
	if len(update.Milestones) == 0 && len(update.Actuals) == 0 && len(update.Funding) == 0 && update.Status == nil {
		badRequest(w, "没有需要保存的更新")
		return
	}
	seen := map[int64]bool{}
	for i := range update.Funding {
		f := &update.Funding[i]
		f.ProjectName = p.ProjectName
		if err = validateFunding(f); err != nil {
			badRequest(w, err.Error())
			return
		}
	}
	for i := range update.Milestones {
		m := &update.Milestones[i]
		m.ProjectName, m.SuccessDate = p.ProjectName, p.SuccessDate
		if m.ID <= 0 || seen[m.ID] {
			badRequest(w, "节点编号无效或重复")
			return
		}
		seen[m.ID] = true
		if err = validMilestone(m); err != nil {
			badRequest(w, err.Error())
			return
		}
	}
	indicators := map[string]bool{}
	for i := range update.Actuals {
		a := &update.Actuals[i]
		a.ProjectName, a.SuccessDate = p.ProjectName, p.SuccessDate
		if err = s.validActual(a); err != nil {
			badRequest(w, err.Error())
			return
		}
		key := fmt.Sprintf("%q/%q/%q/%q/%q", a.MetricCode, a.FundingSource, a.OutcomeCategory, a.OutcomeName, a.Unit)
		if indicators[key] {
			badRequest(w, "同一次更新中指标重复")
			return
		}
		indicators[key] = true
	}
	if update.Status != nil {
		update.Status.ProjectName, update.Status.SuccessDate = p.ProjectName, p.SuccessDate
		if err = validStatus(update.Status); err != nil {
			badRequest(w, err.Error())
			return
		}
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	var version int64
	if err = tx.QueryRow("SELECT version FROM projects WHERE project_id=?", p.ID).Scan(&version); err != nil {
		internal(w, err)
		return
	}
	if version != update.Version {
		conflict(w, "项目已更新，请刷新后重试")
		return
	}
	now := nowRFC()
	next := p
	for _, m := range update.Milestones {
		if m.Name == "中期" {
			next.PlannedMidtermDate = m.PlannedDate
			next.ActualMidtermDate = m.ActualCompletionDate
		}
		if m.Name == "结题" {
			next.ActualEndDate = m.ActualCompletionDate
			next.PlannedEndDate = m.PlannedDate
		}
		if m.Name == "验收" {
			next.AcceptanceDate = m.ActualCompletionDate
		}
	}
	if err = validateProject(&next); err != nil {
		badRequest(w, err.Error())
		return
	}
	for _, m := range update.Milestones {
		old, err := scanMilestone(tx.QueryRow("SELECT "+milestoneCols+" FROM project_milestones WHERE id=?", m.ID))
		if err != nil || old.ProjectName != p.ProjectName {
			badRequest(w, "节点不属于该项目")
			return
		}
		if old.Version != m.Version {
			conflict(w, "节点已更新，请刷新后重试")
			return
		}
		if old.Name != m.Name {
			badRequest(w, "进展更新不能修改节点名称")
			return
		}
		m.CreatedBy, m.CreatedAt, m.UpdatedBy, m.UpdatedAt = old.CreatedBy, old.CreatedAt, u.ID, now
		m.SortOrder, m.WeightBasisPoints = old.SortOrder, old.WeightBasisPoints
		m.Version++
		if _, err = tx.Exec("UPDATE project_milestones SET planned_date=?,actual_completion_date=?,status=?,description=?,updated_by=?,updated_at=?,version=version+1 WHERE id=?", m.PlannedDate, m.ActualCompletionDate, m.Status, m.Description, u.ID, now, m.ID); err != nil {
			internal(w, err)
			return
		}
		if err = insertAudit(tx, p.ProjectName, "milestone", strconv.FormatInt(m.ID, 10), "update", u.ID, old, m); err != nil {
			internal(w, err)
			return
		}
	}
	for _, a := range update.Actuals {
		if err = insertProgressActual(tx, a, u.ID, now); err != nil {
			internal(w, err)
			return
		}
	}
	if update.Status != nil {
		if err = insertProgressStatus(tx, *update.Status, u.ID, now); err != nil {
			internal(w, err)
			return
		}
	}
	if err = saveProjectExtras(tx, next); err != nil {
		internal(w, err)
		return
	}
	for _, f := range update.Funding {
		if err = insertFunding(tx, f, u.ID, now); err != nil {
			internal(w, err)
			return
		}
	}
	next.UpdatedBy, next.UpdatedAt, next.Version = u.ID, now, p.Version+1
	if _, err = tx.Exec("UPDATE projects SET planned_end_date=?,acceptance_date=?,updated_by=?,updated_at=?,version=version+1 WHERE project_id=?", next.PlannedEndDate, next.AcceptanceDate, u.ID, now, p.ID); err != nil {
		internal(w, err)
		return
	}
	if err = insertAudit(tx, p.ProjectName, "project", p.ID, "progress_update", u.ID, p, next); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, map[string]string{"status": "updated"})
}

func insertProgressActual(tx *sql.Tx, a Actual, account, now string) error {
	a.CreatedBy, a.UpdatedBy, a.CreatedAt, a.UpdatedAt, a.Version = account, account, now, now, 1
	res, err := tx.Exec(`INSERT INTO project_actuals(project_name,project_success_date,occurred_date,metric_code,outcome_category,outcome_name,unit,funding_source,value,description,source,reference,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, a.ProjectName, a.SuccessDate, a.OccurredDate, a.MetricCode, a.OutcomeCategory, a.OutcomeName, a.Unit, a.FundingSource, decimalText(a.Value), a.Description, a.Source, a.Reference, account, now, account, now)
	if err != nil {
		return err
	}
	a.ID, err = res.LastInsertId()
	if err != nil {
		return err
	}
	return insertAudit(tx, a.ProjectName, "actual", strconv.FormatInt(a.ID, 10), "create", account, nil, a)
}
func insertProgressStatus(tx *sql.Tx, a StatusRecord, account, now string) error {
	a.CreatedBy, a.UpdatedBy, a.CreatedAt, a.UpdatedAt, a.Version = account, account, now, now, 1
	res, err := tx.Exec(`INSERT INTO project_status_records(project_name,project_success_date,recorded_at,stage,risk_level,needs_attention,current_situation,risk_description,action_taken,action_result,next_plan,risk_closed_date,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, a.ProjectName, a.SuccessDate, a.RecordedAt, a.Stage, a.RiskLevel, a.NeedsAttention, a.CurrentSituation, a.RiskDescription, a.ActionTaken, a.ActionResult, a.NextPlan, a.RiskClosedDate, account, now, account, now)
	if err != nil {
		return err
	}
	a.ID, err = res.LastInsertId()
	if err != nil {
		return err
	}
	return insertAudit(tx, a.ProjectName, "status", strconv.FormatInt(a.ID, 10), "create", account, nil, a)
}
