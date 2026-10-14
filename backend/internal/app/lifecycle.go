package app

import (
	"database/sql"
	"fmt"
	"strconv"
	"time"
)

// Import dates seed the plan; milestones own subsequent plan and completion updates.
func lifecycleMilestones(p Project) []Milestone {
	return []Milestone{
		{ProjectName: p.ProjectName, SuccessDate: p.SuccessDate, Name: "中期", PlannedDate: p.PlannedMidtermDate, ActualCompletionDate: p.ActualMidtermDate, Status: acceptanceNodeStatus(p.ActualMidtermDate), SortOrder: 1},
		{ProjectName: p.ProjectName, SuccessDate: p.SuccessDate, Name: "结题", PlannedDate: p.PlannedEndDate, ActualCompletionDate: p.ActualEndDate, Status: acceptanceNodeStatus(p.ActualEndDate), SortOrder: 2},
		{ProjectName: p.ProjectName, SuccessDate: p.SuccessDate, Name: "验收", ActualCompletionDate: p.AcceptanceDate, Status: acceptanceNodeStatus(p.AcceptanceDate), SortOrder: 3},
	}
}

func isLifecycleNode(name string) bool {
	return name == "中期" || name == "结题" || name == "验收"
}

func acceptanceNodeStatus(date string) string {
	if date != "" {
		return "已完成"
	}
	return "未开始"
}

// Only confirmed stages are inferred; the earlier node mapping is still pending.
func calculatedProjectStatus(p Project, nodes []Milestone, asOf string) string {
	valid := func(date string) bool {
		return date != "" && validDate(date, true) && date <= asOf && date <= time.Now().Format("2006-01-02")
	}
	if valid(p.AcceptanceDate) {
		return "已验收"
	}
	completed := map[string]bool{}
	for _, m := range nodes {
		if valid(m.ActualCompletionDate) {
			completed[m.Name] = true
		}
	}
	if completed["验收"] {
		return "已验收"
	}
	if completed["结题"] || valid(p.ActualEndDate) {
		return "待验收"
	}
	if completed["中期"] || valid(p.ActualMidtermDate) {
		return "待结题"
	}
	return "待申报决策"
}

func syncProjectPlan(tx *sql.Tx, m Milestone, account string) error {
	column := map[string]string{"中期": "planned_midterm_date", "结题": "planned_end_date", "验收": "acceptance_date"}[m.Name]
	if column == "" {
		return nil
	}
	old, err := scanProject(tx.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_name=? AND ? IS NOT NULL", m.ProjectName, m.SuccessDate))
	if err != nil {
		return err
	}
	next := old
	if m.Name == "结题" {
		next.PlannedEndDate = m.PlannedDate
	} else if m.Name == "验收" {
		next.AcceptanceDate = m.ActualCompletionDate
	}
	if m.Name == "中期" {
		next.PlannedMidtermDate = m.PlannedDate
		next.ActualMidtermDate = m.ActualCompletionDate
	}
	if m.Name == "结题" {
		next.ActualEndDate = m.ActualCompletionDate
	}
	if next.PlannedEndDate == old.PlannedEndDate && next.AcceptanceDate == old.AcceptanceDate && next.PlannedMidtermDate == old.PlannedMidtermDate && next.ActualMidtermDate == old.ActualMidtermDate && next.ActualEndDate == old.ActualEndDate {
		return nil
	}
	if err = validateProject(&next); err != nil {
		return err
	}
	next.UpdatedBy, next.UpdatedAt, next.Version = account, m.UpdatedAt, old.Version+1
	date := m.PlannedDate
	if m.Name == "验收" {
		date = m.ActualCompletionDate
	}
	if _, err = tx.Exec("UPDATE projects SET "+column+"=?,updated_by=?,updated_at=?,version=version+1 WHERE project_name=? AND ? IS NOT NULL", date, account, m.UpdatedAt, m.ProjectName, m.SuccessDate); err != nil {
		return err
	}
	if err = saveProjectExtras(tx, next); err != nil {
		return err
	}
	return insertAudit(tx, m.ProjectName, "project", m.ProjectName, "sync_plan", account, old, next)
}

func syncLifecyclePlan(tx *sql.Tx, p Project, account, now string) error {
	for _, entry := range []struct{ name, date string }{{"中期", p.PlannedMidtermDate}, {"结题", p.PlannedEndDate}, {"验收", p.AcceptanceDate}} {
		old, err := scanMilestone(tx.QueryRow("SELECT "+milestoneCols+" FROM project_milestones WHERE project_name=? AND ? IS NOT NULL AND name=?", p.ProjectName, p.SuccessDate, entry.name))
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		date := old.PlannedDate
		if entry.name == "验收" {
			date = old.ActualCompletionDate
		}
		actual := old.ActualCompletionDate
		if entry.name == "中期" {
			actual = p.ActualMidtermDate
		}
		if entry.name == "结题" {
			actual = p.ActualEndDate
		}
		if date == entry.date && old.ActualCompletionDate == actual {
			continue
		}
		next := old
		next.ActualCompletionDate = actual
		next.Status = acceptanceNodeStatus(actual)
		next.PlannedDate, next.UpdatedBy, next.UpdatedAt, next.Version = entry.date, account, now, old.Version+1
		if entry.name == "验收" {
			next.PlannedDate = ""
			next.ActualCompletionDate = entry.date
			next.Status = acceptanceNodeStatus(entry.date)
		}
		if _, err = tx.Exec("UPDATE project_milestones SET planned_date=?,actual_completion_date=?,status=?,updated_by=?,updated_at=?,version=version+1 WHERE id=?", next.PlannedDate, next.ActualCompletionDate, next.Status, account, now, old.ID); err != nil {
			return err
		}
		if err = insertAudit(tx, p.ProjectName, "milestone", strconv.FormatInt(old.ID, 10), "sync_plan", account, old, next); err != nil {
			return err
		}
	}
	return syncStandardPlanDates(tx, p, account, now)
}

func validateLifecycle(p Project, nodes []Milestone) error {
	if len(nodes) != 3 {
		return fmt.Errorf("必须建立中期、结题、验收三个节点")
	}
	for i, name := range []string{"中期", "结题", "验收"} {
		m := &nodes[i]
		if m.Name != name {
			return fmt.Errorf("第%d个节点必须为%s", i+1, name)
		}
		m.ProjectName, m.SuccessDate, m.SortOrder = p.ProjectName, p.SuccessDate, i+1
		if err := validMilestone(m); err != nil {
			return fmt.Errorf("%s节点：%w", name, err)
		}
	}
	if nodes[1].PlannedDate != p.PlannedEndDate || nodes[2].ActualCompletionDate != p.AcceptanceDate {
		return fmt.Errorf("结题计划、验收实际日期必须与导入项目一致")
	}
	return nil
}

func insertLifecycle(tx *sql.Tx, p Project, nodes []Milestone, account, now string) error {
	for _, m := range nodes {
		m.ProjectName, m.SuccessDate = p.ProjectName, p.SuccessDate
		m.CreatedBy, m.UpdatedBy, m.CreatedAt, m.UpdatedAt, m.Version = account, account, now, now, 1
		res, err := tx.Exec(`INSERT INTO project_milestones(project_name,project_success_date,name,planned_date,actual_completion_date,status,sort_order,description,created_by,created_at,updated_by,updated_at,version) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,1)`, m.ProjectName, m.SuccessDate, m.Name, m.PlannedDate, m.ActualCompletionDate, m.Status, m.SortOrder, m.Description, account, now, account, now)
		if err != nil {
			return err
		}
		m.ID, err = res.LastInsertId()
		if err != nil {
			return err
		}
		if err = insertAudit(tx, p.ProjectName, "milestone", strconv.FormatInt(m.ID, 10), "create", account, nil, m); err != nil {
			return err
		}
	}
	return nil
}
