package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

func recordID(r *http.Request) (int64, error) { return strconv.ParseInt(r.PathValue("id"), 10, 64) }
func nowRFC() string                          { return time.Now().UTC().Format(time.RFC3339Nano) }
func validMilestone(x *Milestone) error {
	x.ProjectName = strings.TrimSpace(x.ProjectName)
	if !validSuccessDate(x.SuccessDate) {
		return fmt.Errorf("必须提供申报成功日期（YYYY-MM-DD）")
	}
	x.Name = strings.TrimSpace(x.Name)
	if x.ProjectName == "" || x.Name == "" || !validDate(x.PlannedDate, false) {
		return fmt.Errorf("项目名称、里程碑名称不能为空，计划日期须为 YYYY-MM-DD 或留空待补充")
	}
	allowed := map[string]bool{"未开始": true, "进行中": true, "已完成": true, "已延期": true, "已取消": true}
	if !allowed[x.Status] {
		return fmt.Errorf("里程碑状态无效")
	}
	if isLifecycleNode(x.Name) && x.Status == "已取消" {
		return fmt.Errorf("中期、结题和验收为必经节点，不能取消")
	}
	if x.Name == "验收" && x.PlannedDate != "" {
		return fmt.Errorf("验收时间为实际通过日期，不维护计划验收日期")
	}
	if x.ActualCompletionDate != "" && !validDate(x.ActualCompletionDate, false) {
		return fmt.Errorf("实际完成日期格式必须为 YYYY-MM-DD")
	}
	if x.ActualCompletionDate > time.Now().Format("2006-01-02") {
		return fmt.Errorf("实际完成日期不能晚于当前日期")
	}
	if x.Status == "已完成" && x.ActualCompletionDate == "" {
		return fmt.Errorf("已完成节点必须填写实际完成日期")
	}
	if x.Status != "已完成" && x.ActualCompletionDate != "" {
		return fmt.Errorf("填写实际完成日期时，节点状态须为已完成")
	}
	if x.WeightBasisPoints != nil && (*x.WeightBasisPoints < 0 || *x.WeightBasisPoints > 10000) {
		return fmt.Errorf("权重必须在 0 到 10000 基点之间")
	}
	return nil
}
func scanMilestone(row scanner) (Milestone, error) {
	var x Milestone
	err := row.Scan(&x.ID, &x.ProjectName, &x.SuccessDate, &x.Name, &x.PlannedDate, &x.ActualCompletionDate, &x.Status, &x.SortOrder, &x.WeightBasisPoints, &x.Description, &x.CreatedBy, &x.CreatedAt, &x.UpdatedBy, &x.UpdatedAt, &x.Version)
	return x, err
}

const milestoneCols = `id,project_name,project_success_date,name,planned_date,actual_completion_date,status,sort_order,weight_basis_points,description,created_by,created_at,updated_by,updated_at,version`

func (s *Server) fetchMilestones(name string, dates ...string) ([]Milestone, error) {
	date, resolveErr := s.resolveProjectDate(name, dates...)
	if resolveErr != nil {
		return nil, resolveErr
	}
	rows, err := s.db.Query("SELECT "+milestoneCols+" FROM project_milestones WHERE project_name=? AND ? IS NOT NULL ORDER BY planned_date='',planned_date,sort_order,id", name, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Milestone{}
	for rows.Next() {
		x, e := scanMilestone(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (s *Server) milestoneByID(id int64) (Milestone, error) {
	return scanMilestone(s.db.QueryRow("SELECT "+milestoneCols+" FROM project_milestones WHERE id=?", id))
}
func (s *Server) listMilestones(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	xs, err := s.fetchMilestones(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, xs)
}
func (s *Server) getMilestone(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	x, e := s.milestoneByID(id)
	writeRecord(w, x, e)
}
func (s *Server) createMilestone(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	var x Milestone
	if decode(r, &x) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	if e := validMilestone(&x); e != nil {
		badRequest(w, e.Error())
		return
	}
	if isLifecycleNode(x.Name) {
		badRequest(w, "中期、结题、验收节点已自动建立，请编辑已有节点")
		return
	}
	now := nowRFC()
	x.CreatedBy = u.ID
	x.CreatedAt = now
	x.UpdatedBy = u.ID
	x.UpdatedAt = now
	x.Version = 1
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`INSERT INTO project_milestones(project_name,project_success_date,name,planned_date,actual_completion_date,status,sort_order,weight_basis_points,description,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, x.ProjectName, x.SuccessDate, x.Name, x.PlannedDate, x.ActualCompletionDate, x.Status, x.SortOrder, x.WeightBasisPoints, x.Description, x.CreatedBy, x.CreatedAt, x.UpdatedBy, x.UpdatedAt)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	x.ID, _ = res.LastInsertId()
	if e = insertAudit(tx, x.ProjectName, "milestone", strconv.FormatInt(x.ID, 10), "create", u.ID, nil, x); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 201, x)
}
func (s *Server) updateMilestone(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	old, e := s.milestoneByID(id)
	if e == sql.ErrNoRows {
		notFound(w, "里程碑不存在")
		return
	}
	if e != nil {
		internal(w, e)
		return
	}
	var x Milestone
	if decode(r, &x) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	x.ID = id
	if x.ProjectName != old.ProjectName || x.SuccessDate != old.SuccessDate {
		badRequest(w, "不能将记录移动到另一个项目或申报成功日期")
		return
	}
	if e = validMilestone(&x); e != nil {
		badRequest(w, e.Error())
		return
	}
	if (isLifecycleNode(old.Name) || isLifecycleNode(x.Name)) && x.Name != old.Name {
		badRequest(w, "中期、结题、验收节点名称不能更改")
		return
	}
	x.UpdatedAt = nowRFC()
	x.UpdatedBy = u.ID
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`UPDATE project_milestones SET project_name=?,project_success_date=?,name=?,planned_date=?,actual_completion_date=?,status=?,sort_order=?,weight_basis_points=?,description=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, x.ProjectName, x.SuccessDate, x.Name, x.PlannedDate, x.ActualCompletionDate, x.Status, x.SortOrder, x.WeightBasisPoints, x.Description, x.UpdatedBy, x.UpdatedAt, id, x.Version)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	if !changed(res) {
		conflict(w, "记录已被其他用户修改，请刷新后重试")
		return
	}
	x.CreatedBy = old.CreatedBy
	x.CreatedAt = old.CreatedAt
	x.Version++
	if e = syncProjectPlan(tx, x, u.ID); e != nil {
		badRequest(w, e.Error())
		return
	}
	if e = insertAudit(tx, x.ProjectName, "milestone", strconv.FormatInt(id, 10), "update", u.ID, old, x); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, x)
}
func (s *Server) deleteMilestone(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, "admin", "user"); !ok {
		return
	}
	if id, err := recordID(r); err == nil {
		if m, err := s.milestoneByID(id); err == nil && isLifecycleNode(m.Name) {
			badRequest(w, "中期、结题、验收节点不能删除；不适用时可标记为已取消并填写说明")
			return
		}
	}
	s.deleteRecord(w, r, "milestone", "project_milestones")
}

func (s *Server) metricCategory(code string) (string, error) {
	var c string
	err := s.db.QueryRow("SELECT category FROM metric_definitions WHERE code=? AND enabled=1", code).Scan(&c)
	return c, err
}
func (s *Server) validMetric(code, category string, value float64) error {
	if !validMetricNumber(value) {
		return fmt.Errorf("数值须为非负数，最多六位小数")
	}
	kind, e := s.metricCategory(code)
	if e != nil {
		return fmt.Errorf("指标编码无效")
	}
	if kind == "funding" && category != "" {
		return fmt.Errorf("经费指标不能设置成果类别")
	}
	if kind == "outcome" && strings.TrimSpace(category) == "" {
		return fmt.Errorf("成果指标必须设置成果类别")
	}
	return nil
}
func (s *Server) validRequirement(x *Requirement) error {
	x.ProjectName = strings.TrimSpace(x.ProjectName)
	if !validSuccessDate(x.SuccessDate) {
		return fmt.Errorf("必须提供申报成功日期（YYYY-MM-DD）")
	}
	if x.ProjectName == "" {
		return fmt.Errorf("项目名称不能为空")
	}
	if x.MilestoneID != nil {
		var project, plannedDate string
		var date string
		if e := s.db.QueryRow("SELECT project_name,project_success_date,planned_date FROM project_milestones WHERE id=?", *x.MilestoneID).Scan(&project, &date, &plannedDate); e != nil || project != x.ProjectName || date != x.SuccessDate {
			return fmt.Errorf("关联里程碑不属于该项目")
		}
		if x.TargetDate == "" {
			x.TargetDate = plannedDate
		}
	}
	if !validDate(x.TargetDate, true) {
		return fmt.Errorf("项目名称和有效目标日期不能为空")
	}
	if err := validateFundingSource(x.MetricCode, &x.FundingSource); err != nil {
		return err
	}
	if e := s.validMetric(x.MetricCode, x.OutcomeCategory, x.TargetValue); e != nil {
		return e
	}
	if e := s.normalizeOutcome(x.ProjectName, x.SuccessDate, x.MetricCode, x.OutcomeCategory, &x.OutcomeName, &x.Unit); e != nil {
		return e
	}
	if x.TargetMode != "cumulative" && x.TargetMode != "period" {
		return fmt.Errorf("目标模式无效")
	}
	if x.Comparison != "gte" && x.Comparison != "lte" && x.Comparison != "eq" {
		return fmt.Errorf("比较方式无效")
	}
	expected := "LATEST_CUMULATIVE_TARGET"
	if x.TargetMode == "period" {
		expected = "SUM_PERIOD_TARGETS"
	}
	if x.CalculationStrategy == "" {
		x.CalculationStrategy = expected
	}
	if x.CalculationStrategy != expected {
		return fmt.Errorf("计算策略与目标模式不匹配")
	}
	var existingMode, existingComparison string
	err := s.db.QueryRow("SELECT target_mode,comparison FROM project_requirements WHERE project_name=? AND ? IS NOT NULL AND metric_code=? AND outcome_category=? AND funding_source=? AND outcome_name=? AND unit=? AND id<>? LIMIT 1", x.ProjectName, x.SuccessDate, x.MetricCode, x.OutcomeCategory, x.FundingSource, x.OutcomeName, x.Unit, x.ID).Scan(&existingMode, &existingComparison)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("读取现有要求失败")
	}
	if err == nil && (existingMode != x.TargetMode || existingComparison != x.Comparison) {
		return fmt.Errorf("同一项目、指标和成果类别的目标模式与比较方式必须一致")
	}
	return nil
}

const requirementCols = `id,project_name,project_success_date,milestone_id,target_date,metric_code,outcome_category,funding_source,target_value,target_mode,comparison,calculation_strategy,description,created_by,created_at,updated_by,updated_at,version,outcome_name,unit`

func scanRequirement(row scanner) (Requirement, error) {
	var x Requirement
	err := row.Scan(&x.ID, &x.ProjectName, &x.SuccessDate, &x.MilestoneID, &x.TargetDate, &x.MetricCode, &x.OutcomeCategory, &x.FundingSource, &x.TargetValue, &x.TargetMode, &x.Comparison, &x.CalculationStrategy, &x.Description, &x.CreatedBy, &x.CreatedAt, &x.UpdatedBy, &x.UpdatedAt, &x.Version, &x.OutcomeName, &x.Unit)
	return x, err
}
func (s *Server) fetchRequirements(name string, dates ...string) ([]Requirement, error) {
	date, resolveErr := s.resolveProjectDate(name, dates...)
	if resolveErr != nil {
		return nil, resolveErr
	}
	rows, e := s.db.Query("SELECT "+requirementCols+" FROM project_requirements WHERE project_name=? AND ? IS NOT NULL ORDER BY target_date,id", name, date)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Requirement{}
	for rows.Next() {
		x, e := scanRequirement(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (s *Server) requirementByID(id int64) (Requirement, error) {
	return scanRequirement(s.db.QueryRow("SELECT "+requirementCols+" FROM project_requirements WHERE id=?", id))
}
func (s *Server) listRequirements(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	xs, e := s.fetchRequirements(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, xs)
}
func (s *Server) getRequirement(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	x, e := s.requirementByID(id)
	writeRecord(w, x, e)
}
func (s *Server) createRequirement(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	var x Requirement
	if decode(r, &x) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	if e := s.validRequirement(&x); e != nil {
		badRequest(w, e.Error())
		return
	}
	now := nowRFC()
	x.CreatedBy = u.ID
	x.CreatedAt = now
	x.UpdatedBy = u.ID
	x.UpdatedAt = now
	x.Version = 1
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`INSERT INTO project_requirements(outcome_name,unit,project_name,project_success_date,milestone_id,target_date,metric_code,outcome_category,funding_source,target_value,target_mode,comparison,calculation_strategy,description,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, x.OutcomeName, x.Unit, x.ProjectName, x.SuccessDate, x.MilestoneID, x.TargetDate, x.MetricCode, x.OutcomeCategory, x.FundingSource, decimalText(x.TargetValue), x.TargetMode, x.Comparison, x.CalculationStrategy, x.Description, x.CreatedBy, x.CreatedAt, x.UpdatedBy, x.UpdatedAt)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	x.ID, _ = res.LastInsertId()
	if e = insertAudit(tx, x.ProjectName, "requirement", strconv.FormatInt(x.ID, 10), "create", u.ID, nil, x); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 201, x)
}
func (s *Server) updateRequirement(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	old, e := s.requirementByID(id)
	if e == sql.ErrNoRows {
		notFound(w, "要求不存在")
		return
	}
	if e != nil {
		internal(w, e)
		return
	}
	var x Requirement
	if decode(r, &x) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	x.ID = id
	if x.ProjectName != old.ProjectName || x.SuccessDate != old.SuccessDate {
		badRequest(w, "不能将记录移动到另一个项目或申报成功日期")
		return
	}
	if e = s.validRequirement(&x); e != nil {
		badRequest(w, e.Error())
		return
	}
	x.UpdatedAt = nowRFC()
	x.UpdatedBy = u.ID
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`UPDATE project_requirements SET outcome_name=?,unit=?,project_name=?,project_success_date=?,milestone_id=?,target_date=?,metric_code=?,outcome_category=?,funding_source=?,target_value=?,target_mode=?,comparison=?,calculation_strategy=?,description=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, x.OutcomeName, x.Unit, x.ProjectName, x.SuccessDate, x.MilestoneID, x.TargetDate, x.MetricCode, x.OutcomeCategory, x.FundingSource, decimalText(x.TargetValue), x.TargetMode, x.Comparison, x.CalculationStrategy, x.Description, x.UpdatedBy, x.UpdatedAt, id, x.Version)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	if !changed(res) {
		conflict(w, "记录已被其他用户修改，请刷新后重试")
		return
	}
	x.CreatedBy = old.CreatedBy
	x.CreatedAt = old.CreatedAt
	x.Version++
	if e = insertAudit(tx, x.ProjectName, "requirement", strconv.FormatInt(id, 10), "update", u.ID, old, x); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, x)
}
func (s *Server) deleteRequirement(w http.ResponseWriter, r *http.Request) {
	s.deleteRecord(w, r, "requirement", "project_requirements")
}

func (s *Server) validActual(x *Actual) error {
	x.ProjectName = strings.TrimSpace(x.ProjectName)
	if !validSuccessDate(x.SuccessDate) {
		return fmt.Errorf("必须提供申报成功日期（YYYY-MM-DD）")
	}
	if x.ProjectName == "" || !validDate(x.OccurredDate, true) {
		return fmt.Errorf("项目名称和有效发生日期不能为空")
	}
	if err := validateFundingSource(x.MetricCode, &x.FundingSource); err != nil {
		return err
	}
	if e := s.normalizeOutcome(x.ProjectName, x.SuccessDate, x.MetricCode, x.OutcomeCategory, &x.OutcomeName, &x.Unit); e != nil {
		return e
	}
	return s.validMetric(x.MetricCode, x.OutcomeCategory, x.Value)
}

const actualCols = `id,project_name,project_success_date,occurred_date,metric_code,outcome_category,funding_source,value,description,source,reference,created_by,created_at,updated_by,updated_at,version,outcome_name,unit`

func scanActual(row scanner) (Actual, error) {
	var x Actual
	e := row.Scan(&x.ID, &x.ProjectName, &x.SuccessDate, &x.OccurredDate, &x.MetricCode, &x.OutcomeCategory, &x.FundingSource, &x.Value, &x.Description, &x.Source, &x.Reference, &x.CreatedBy, &x.CreatedAt, &x.UpdatedBy, &x.UpdatedAt, &x.Version, &x.OutcomeName, &x.Unit)
	return x, e
}
func (s *Server) fetchActuals(name string, dates ...string) ([]Actual, error) {
	date, resolveErr := s.resolveProjectDate(name, dates...)
	if resolveErr != nil {
		return nil, resolveErr
	}
	rows, e := s.db.Query("SELECT "+actualCols+" FROM project_actuals WHERE project_name=? AND ? IS NOT NULL ORDER BY occurred_date,id", name, date)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Actual{}
	for rows.Next() {
		x, e := scanActual(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
func (s *Server) actualByID(id int64) (Actual, error) {
	return scanActual(s.db.QueryRow("SELECT "+actualCols+" FROM project_actuals WHERE id=?", id))
}
func (s *Server) listActuals(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	xs, e := s.fetchActuals(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, xs)
}
func (s *Server) getActual(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	x, e := s.actualByID(id)
	writeRecord(w, x, e)
}
func (s *Server) createActual(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	var x Actual
	if decode(r, &x) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	if e := s.validActual(&x); e != nil {
		badRequest(w, e.Error())
		return
	}
	now := nowRFC()
	x.CreatedBy = u.ID
	x.CreatedAt = now
	x.UpdatedBy = u.ID
	x.UpdatedAt = now
	x.Version = 1
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`INSERT INTO project_actuals(outcome_name,unit,project_name,project_success_date,occurred_date,metric_code,outcome_category,funding_source,value,description,source,reference,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, x.OutcomeName, x.Unit, x.ProjectName, x.SuccessDate, x.OccurredDate, x.MetricCode, x.OutcomeCategory, x.FundingSource, decimalText(x.Value), x.Description, x.Source, x.Reference, x.CreatedBy, x.CreatedAt, x.UpdatedBy, x.UpdatedAt)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	x.ID, _ = res.LastInsertId()
	if e = insertAudit(tx, x.ProjectName, "actual", strconv.FormatInt(x.ID, 10), "create", u.ID, nil, x); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 201, x)
}
func (s *Server) updateActual(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	old, e := s.actualByID(id)
	if e == sql.ErrNoRows {
		notFound(w, "实际记录不存在")
		return
	}
	if e != nil {
		internal(w, e)
		return
	}
	var x Actual
	if decode(r, &x) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	x.ID = id
	if x.ProjectName != old.ProjectName || x.SuccessDate != old.SuccessDate {
		badRequest(w, "不能将记录移动到另一个项目或申报成功日期")
		return
	}
	if e = s.validActual(&x); e != nil {
		badRequest(w, e.Error())
		return
	}
	x.UpdatedAt = nowRFC()
	x.UpdatedBy = u.ID
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`UPDATE project_actuals SET outcome_name=?,unit=?,project_name=?,project_success_date=?,occurred_date=?,metric_code=?,outcome_category=?,funding_source=?,value=?,description=?,source=?,reference=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, x.OutcomeName, x.Unit, x.ProjectName, x.SuccessDate, x.OccurredDate, x.MetricCode, x.OutcomeCategory, x.FundingSource, decimalText(x.Value), x.Description, x.Source, x.Reference, x.UpdatedBy, x.UpdatedAt, id, x.Version)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	if !changed(res) {
		conflict(w, "记录已被其他用户修改，请刷新后重试")
		return
	}
	x.CreatedBy = old.CreatedBy
	x.CreatedAt = old.CreatedAt
	x.Version++
	if e = insertAudit(tx, x.ProjectName, "actual", strconv.FormatInt(id, 10), "update", u.ID, old, x); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, x)
}
func (s *Server) deleteActual(w http.ResponseWriter, r *http.Request) {
	s.deleteRecord(w, r, "actual", "project_actuals")
}

func validStatus(x *StatusRecord) error {
	x.Stage = ""
	if x.RiskLevel == "" {
		x.RiskLevel = "无风险"
	}
	x.ProjectName = strings.TrimSpace(x.ProjectName)
	if !validSuccessDate(x.SuccessDate) {
		return fmt.Errorf("必须提供申报成功日期（YYYY-MM-DD）")
	}
	if x.ProjectName == "" {
		return fmt.Errorf("项目名称不能为空")
	}
	if x.RecordedAt == "" {
		x.RecordedAt = nowRFC()
	}
	recordedAt, e := time.Parse(time.RFC3339Nano, x.RecordedAt)
	if e != nil {
		return fmt.Errorf("记录时间必须为 RFC3339 格式")
	}
	x.RecordedAt = recordedAt.Format(time.RFC3339Nano)
	if !map[string]bool{"无风险": true, "低": true, "中": true, "高": true}[x.RiskLevel] {
		return fmt.Errorf("风险等级无效")
	}
	if !validDate(x.RiskClosedDate, false) {
		return fmt.Errorf("风险解决日期必须为YYYY-MM-DD")
	}
	if x.RiskClosedDate != "" && (x.RiskClosedDate < x.RecordedAt[:10] || strings.TrimSpace(x.ActionResult) == "") {
		return fmt.Errorf("解决日期不能早于记录日期，且必须填写处理结果")
	}
	return nil
}

const statusCols = `id,project_name,project_success_date,recorded_at,stage,risk_level,needs_attention,current_situation,risk_description,action_taken,action_result,next_plan,created_by,created_at,updated_by,updated_at,version,risk_closed_date`

func scanStatus(row scanner) (StatusRecord, error) {
	var x StatusRecord
	e := row.Scan(&x.ID, &x.ProjectName, &x.SuccessDate, &x.RecordedAt, &x.Stage, &x.RiskLevel, &x.NeedsAttention, &x.CurrentSituation, &x.RiskDescription, &x.ActionTaken, &x.ActionResult, &x.NextPlan, &x.CreatedBy, &x.CreatedAt, &x.UpdatedBy, &x.UpdatedAt, &x.Version, &x.RiskClosedDate)
	return x, e
}
func (s *Server) fetchStatuses(name string, dates ...string) ([]StatusRecord, error) {
	date, resolveErr := s.resolveProjectDate(name, dates...)
	if resolveErr != nil {
		return nil, resolveErr
	}
	rows, e := s.db.Query("SELECT "+statusCols+" FROM project_status_records WHERE project_name=? AND ? IS NOT NULL ORDER BY recorded_at DESC,id DESC", name, date)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []StatusRecord{}
	for rows.Next() {
		x, e := scanStatus(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sortStatusRecords(out)
	return out, nil
}

// Retain offsets for business dates and compare instants when selecting summaries.
func sortStatusRecords(records []StatusRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		a, ea := time.Parse(time.RFC3339Nano, records[i].RecordedAt)
		b, eb := time.Parse(time.RFC3339Nano, records[j].RecordedAt)
		if ea != nil || eb != nil {
			return records[i].RecordedAt > records[j].RecordedAt
		}
		if a.Equal(b) {
			return records[i].ID > records[j].ID
		}
		return a.After(b)
	})
}
func (s *Server) statusByID(id int64) (StatusRecord, error) {
	return scanStatus(s.db.QueryRow("SELECT "+statusCols+" FROM project_status_records WHERE id=?", id))
}
func (s *Server) listStatuses(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	xs, e := s.fetchStatuses(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, xs)
}
func (s *Server) getStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	x, e := s.statusByID(id)
	writeRecord(w, x, e)
}
func (s *Server) createStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	var x StatusRecord
	if decode(r, &x) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	if e := validStatus(&x); e != nil {
		badRequest(w, e.Error())
		return
	}
	now := nowRFC()
	x.CreatedBy = u.ID
	x.CreatedAt = now
	x.UpdatedBy = u.ID
	x.UpdatedAt = now
	x.Version = 1
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`INSERT INTO project_status_records(risk_closed_date,project_name,project_success_date,recorded_at,stage,risk_level,needs_attention,current_situation,risk_description,action_taken,action_result,next_plan,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1)`, x.RiskClosedDate, x.ProjectName, x.SuccessDate, x.RecordedAt, x.Stage, x.RiskLevel, x.NeedsAttention, x.CurrentSituation, x.RiskDescription, x.ActionTaken, x.ActionResult, x.NextPlan, x.CreatedBy, x.CreatedAt, x.UpdatedBy, x.UpdatedAt)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	x.ID, _ = res.LastInsertId()
	if e = insertAudit(tx, x.ProjectName, "status", strconv.FormatInt(x.ID, 10), "create", u.ID, nil, x); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 201, x)
}
func (s *Server) updateStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	old, e := s.statusByID(id)
	if e == sql.ErrNoRows {
		notFound(w, "状态记录不存在")
		return
	}
	if e != nil {
		internal(w, e)
		return
	}
	var x StatusRecord
	if decode(r, &x) != nil {
		badRequest(w, "请求格式错误")
		return
	}
	x.ID = id
	if x.ProjectName != old.ProjectName || x.SuccessDate != old.SuccessDate {
		badRequest(w, "不能将记录移动到另一个项目或申报成功日期")
		return
	}
	if e = validStatus(&x); e != nil {
		badRequest(w, e.Error())
		return
	}
	x.UpdatedAt = nowRFC()
	x.UpdatedBy = u.ID
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec(`UPDATE project_status_records SET risk_closed_date=?,project_name=?,project_success_date=?,recorded_at=?,stage=?,risk_level=?,needs_attention=?,current_situation=?,risk_description=?,action_taken=?,action_result=?,next_plan=?,updated_by=?,updated_at=?,version=version+1 WHERE id=? AND version=?`, x.RiskClosedDate, x.ProjectName, x.SuccessDate, x.RecordedAt, x.Stage, x.RiskLevel, x.NeedsAttention, x.CurrentSituation, x.RiskDescription, x.ActionTaken, x.ActionResult, x.NextPlan, x.UpdatedBy, x.UpdatedAt, id, x.Version)
	if e != nil {
		writeConstraint(w, e)
		return
	}
	if !changed(res) {
		conflict(w, "记录已被其他用户修改，请刷新后重试")
		return
	}
	x.CreatedBy = old.CreatedBy
	x.CreatedAt = old.CreatedAt
	x.Version++
	if e = insertAudit(tx, x.ProjectName, "status", strconv.FormatInt(id, 10), "update", u.ID, old, x); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, x)
}
func (s *Server) deleteStatus(w http.ResponseWriter, r *http.Request) {
	s.deleteRecord(w, r, "status", "project_status_records")
}

func changed(r sql.Result) bool { n, e := r.RowsAffected(); return e == nil && n > 0 }
func writeRecord(w http.ResponseWriter, v any, e error) {
	if e == sql.ErrNoRows {
		notFound(w, "记录不存在")
		return
	}
	if e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, v)
}
func writeConstraint(w http.ResponseWriter, e error) {
	msg := e.Error()
	if strings.Contains(msg, "FOREIGN KEY") {
		badRequest(w, "关联的项目、里程碑或指标不存在")
		return
	}
	if strings.Contains(msg, "CHECK constraint") {
		badRequest(w, "字段值不符合约束")
		return
	}
	if strings.Contains(msg, "UNIQUE") {
		conflict(w, "记录已存在")
		return
	}
	internal(w, e)
}
func (s *Server) deleteRecord(w http.ResponseWriter, r *http.Request, kind, table string) {
	u, ok := s.require(w, r, "admin", "user")
	if !ok {
		return
	}
	id, e := recordID(r)
	if e != nil {
		badRequest(w, "记录 ID 无效")
		return
	}
	var project string
	var date string
	e = s.db.QueryRow("SELECT project_name,project_success_date FROM "+table+" WHERE id=?", id).Scan(&project, &date)
	if e == sql.ErrNoRows {
		notFound(w, "记录不存在")
		return
	}
	if e != nil {
		internal(w, e)
		return
	}
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	var before any
	switch kind {
	case "milestone":
		before, e = scanMilestone(tx.QueryRow("SELECT "+milestoneCols+" FROM "+table+" WHERE id=?", id))
	case "requirement":
		before, e = scanRequirement(tx.QueryRow("SELECT "+requirementCols+" FROM "+table+" WHERE id=?", id))
	case "actual":
		before, e = scanActual(tx.QueryRow("SELECT "+actualCols+" FROM "+table+" WHERE id=?", id))
	case "status":
		before, e = scanStatus(tx.QueryRow("SELECT "+statusCols+" FROM "+table+" WHERE id=?", id))
	}
	if e != nil {
		internal(w, e)
		return
	}
	res, e := tx.Exec("DELETE FROM "+table+" WHERE id=?", id)
	if e != nil {
		internal(w, e)
		return
	}
	if !changed(res) {
		notFound(w, "记录不存在")
		return
	}
	if e = insertAudit(tx, project, kind, strconv.FormatInt(id, 10), "delete", u.ID, before, nil, date); e != nil {
		internal(w, e)
		return
	}
	if e = tx.Commit(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, map[string]string{"status": "deleted"})
}
