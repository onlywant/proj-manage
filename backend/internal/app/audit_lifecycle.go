package app

import "database/sql"

func transactionRecords[T any](tx *sql.Tx, table, columns, name, date string, scan func(scanner) (T, error)) ([]T, error) {
	rows, err := tx.Query("SELECT "+columns+" FROM "+table+" WHERE project_name=? AND ? IS NOT NULL", name, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []T{}
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func auditProjectDeletion(tx *sql.Tx, name, date, account, action string) error {
	p, err := scanProject(tx.QueryRow("SELECT "+projectColumns+" FROM projects WHERE project_name=? AND ? IS NOT NULL", name, date))
	if err != nil {
		return err
	}
	d := ProjectDetail{Project: p}
	if d.Milestones, err = transactionRecords(tx, "project_milestones", milestoneCols, name, date, scanMilestone); err != nil {
		return err
	}
	if d.Requirements, err = transactionRecords(tx, "project_requirements", requirementCols, name, date, scanRequirement); err != nil {
		return err
	}
	if d.Actuals, err = transactionRecords(tx, "project_actuals", actualCols, name, date, scanActual); err != nil {
		return err
	}
	if d.Statuses, err = transactionRecords(tx, "project_status_records", statusCols, name, date, scanStatus); err != nil {
		return err
	}
	if d.FundingEntries, err = transactionRecords(tx, "funding_entries", fundingCols, name, date, scanFunding); err != nil {
		return err
	}
	rows, e := tx.Query("SELECT id,project_name,previous_status,reason,operator,operated_at FROM project_stops WHERE project_name=?", name)
	if e != nil {
		return e
	}
	for rows.Next() {
		var v StopEvent
		if e = rows.Scan(&v.ID, &v.ProjectName, &v.PreviousStatus, &v.Reason, &v.Operator, &v.OperatedAt); e != nil {
			rows.Close()
			return e
		}
		d.Stops = append(d.Stops, v)
	}
	rows.Close()
	rows, e = tx.Query("SELECT t.id,t.category,t.name,t.aliases,t.version FROM tags t JOIN project_tags p ON p.tag_id=t.id WHERE p.project_name=?", name)
	if e != nil {
		return e
	}
	for rows.Next() {
		var v Tag
		var aliases string
		if e = rows.Scan(&v.ID, &v.Category, &v.Name, &aliases, &v.Version); e != nil {
			rows.Close()
			return e
		}
		d.Tags = append(d.Tags, v)
	}
	rows.Close()
	return insertAudit(tx, name, "project", name, action, account, d, nil, date)
}

func auditAllProjectDeletions(tx *sql.Tx, account, action string) error {
	rows, err := tx.Query("SELECT project_name,success_date FROM projects")
	if err != nil {
		return err
	}
	keys := []ProjectIdentity{}
	for rows.Next() {
		var key ProjectIdentity
		if err = rows.Scan(&key.ProjectName, &key.SuccessDate); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, key)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, key := range keys {
		if err = auditProjectDeletion(tx, key.ProjectName, key.SuccessDate, account, action); err != nil {
			return err
		}
	}
	return nil
}
