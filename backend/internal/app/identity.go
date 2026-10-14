package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type ProjectIdentity struct {
	ProjectName string `json:"projectName"`
	SuccessDate string `json:"successDate"`
}

func validSuccessDate(date string) bool {
	return validDate(date, false)
}
func requestProjectDate(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("successDate"))
}
func (s *Server) requireProjectDate(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" && r.URL.Path == "/api/project" {
			if _, ok := s.require(w, r, "admin"); !ok {
				return
			}
		}
		if _, ok := s.require(w, r); !ok {
			return
		}
		if id := r.URL.Query().Get("projectId"); id != "" {
			var name, date string
			if err := s.db.QueryRow("SELECT project_name,success_date FROM projects WHERE project_id=?", id).Scan(&name, &date); err != nil {
				if err == sql.ErrNoRows {
					notFound(w, "项目不存在")
				} else {
					internal(w, err)
				}
				return
			}
			q := r.URL.Query()
			q.Set("projectName", name)
			q.Set("successDate", date)
			r.URL.RawQuery = q.Encode()
		}
		if !validSuccessDate(requestProjectDate(r)) {
			badRequest(w, "申报成功日期 successDate 格式须为 YYYY-MM-DD 或留空")
			return
		}
		{
			date, err := s.resolveProjectDate(r.URL.Query().Get("projectName"))
			if err != nil {
				if err == sql.ErrNoRows {
					notFound(w, "项目不存在")
				} else {
					badRequest(w, err.Error())
				}
				return
			}
			q := r.URL.Query()
			q.Set("successDate", date)
			r.URL.RawQuery = q.Encode()
		}
		next(w, r)
	}
}
func (s *Server) resolveProjectDate(name string, dates ...string) (string, error) {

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
func (s *Server) installNameSchema(schema string) error {
	var columns, keys int
	if err := s.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(pk>0),0) FROM pragma_table_info('projects')").Scan(&columns, &keys); err != nil {
		return err
	}
	if columns > 0 && keys != 1 {
		return fmt.Errorf("数据库仍使用旧项目复合主键，已保留数据并停止初始化；请独立备份迁移，或指定新数据库路径")
	}
	_, err := s.db.Exec(schema)
	return err
}
