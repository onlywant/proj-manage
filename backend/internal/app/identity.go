package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type ProjectIdentity struct {
	ProjectName string `json:"projectName"`
	SuccessDate string `json:"successDate"`
}

func validSuccessDate(date string) bool {
	if len(date) == 4 {
		year, err := strconv.Atoi(date)
		return err == nil && year >= 1900 && year <= 2200
	}
	return validDate(date, true)
}
func requestProjectDate(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("successDate"))
}
func (s *Server) requireProjectDate(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.require(w, r); !ok {
			return
		}
		if !validSuccessDate(requestProjectDate(r)) {
			badRequest(w, "必须提供申报成功日期 successDate（YYYY 或 YYYY-MM-DD）")
			return
		}
		next(w, r)
	}
}
func (s *Server) resolveProjectDate(name string, dates ...string) (string, error) {
	if len(dates) > 0 {
		return dates[0], nil
	}
	rows, err := s.db.Query("SELECT success_date FROM projects WHERE project_name=? LIMIT 2", name)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	count, date := 0, ""
	for rows.Next() {
		if err = rows.Scan(&date); err != nil {
			return "", err
		}
		count++
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	if count == 0 {
		return "", sql.ErrNoRows
	}
	if count > 1 {
		return "", fmt.Errorf("同名项目有多个申报成功日期，必须指定日期")
	}
	return date, nil
}
func auditProjectDate(before, after any, dates ...string) string {
	if len(dates) > 0 {
		return dates[0]
	}
	for _, v := range []any{after, before} {
		b, _ := json.Marshal(v)
		var key ProjectIdentity
		if json.Unmarshal(b, &key) == nil && key.SuccessDate != "" {
			return key.SuccessDate
		}
	}
	return ""
}
func (s *Server) installCompositeSchema(schema string) error {
	var old int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('projects') WHERE name='success_date' AND pk=0").Scan(&old); err != nil {
		return err
	}
	if old == 0 {
		_, err := s.db.Exec(schema)
		return err
	}
	if _, err := s.db.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer s.db.Exec("PRAGMA foreign_keys=ON")
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tables := []string{"projects", "project_milestones", "project_requirements", "project_actuals", "project_status_records", "audit_logs"}
	for _, table := range tables {
		if _, err = tx.Exec("ALTER TABLE " + table + " RENAME TO " + table + "_v2"); err != nil {
			return err
		}
	}
	for _, index := range []string{"idx_projects_filters", "idx_milestones_project_date", "idx_requirements_project_date", "idx_actuals_project_date", "idx_status_project_date"} {
		if _, err = tx.Exec("DROP INDEX IF EXISTS " + index); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(schema); err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO projects(" + projectColumns + ") SELECT " + projectColumns + " FROM projects_v2"); err != nil {
		return err
	}
	children := map[string]string{"project_milestones": milestoneCols, "project_requirements": requirementCols, "project_actuals": actualCols, "project_status_records": statusCols}
	for table, columns := range children {
		fields := strings.Split(columns, ",")
		expressions := make([]string, len(fields))
		for i, field := range fields {
			if field == "project_success_date" {
				expressions[i] = "(SELECT p.success_date FROM projects_v2 p WHERE p.project_name=c.project_name)"
			} else {
				expressions[i] = "c." + field
			}
		}
		if _, err = tx.Exec("INSERT INTO " + table + "(" + columns + ") SELECT " + strings.Join(expressions, ",") + " FROM " + table + "_v2 c"); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(`INSERT INTO audit_logs(id,project_name,project_success_date,object_type,record_key,action,operator,operated_at,before_json,after_json) SELECT id,project_name,COALESCE((SELECT p.success_date FROM projects_v2 p WHERE p.project_name=a.project_name),''),object_type,record_key,action,operator,operated_at,before_json,after_json FROM audit_logs_v2 a`); err != nil {
		return err
	}
	for i := len(tables) - 1; i >= 0; i-- {
		if _, err = tx.Exec("DROP TABLE " + tables[i] + "_v2"); err != nil {
			return err
		}
	}
	check, err := tx.Query("PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	invalid := check.Next()
	err = check.Err()
	check.Close()
	if err != nil {
		return err
	}
	if invalid {
		return fmt.Errorf("复合主键升级关联校验失败")
	}
	return tx.Commit()
}
