package app

import (
	"fmt"
	"strings"
)

func (s *Server) ensureRiskColumn() error {
	var exists int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('project_status_records') WHERE name='risk_closed_date'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		_, err := s.db.Exec("ALTER TABLE project_status_records ADD COLUMN risk_closed_date TEXT NOT NULL DEFAULT ''")
		return err
	}
	return nil
}

func (s *Server) ensureOutcomeColumns() error {
	for _, table := range []string{"project_requirements", "project_actuals"} {
		for _, col := range []string{"outcome_name", "unit"} {
			var exists int
			if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?", table, col).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				if _, err := s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + col + " TEXT NOT NULL DEFAULT ''"); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (s *Server) normalizeOutcome(project, date, code, category string, name, unit *string) error {
	if code == "funding" {
		*name = ""
		*unit = "万元"
		return nil
	}
	*name = strings.TrimSpace(*name)
	*unit = strings.TrimSpace(*unit)
	if *name == "" {
		*name = category
	}
	if *unit == "" {
		*unit = "项"
	}
	if len([]rune(*name)) > 120 || len([]rune(*unit)) > 16 {
		return fmt.Errorf("指标名称最多120字，单位最多16字")
	}

	return nil
}
