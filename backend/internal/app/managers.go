package app

import (
	"fmt"
	"net/http"
)

func (s *Server) projectManagers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	rows, err := s.db.Query("SELECT id,username,name FROM users WHERE status='启用' ORDER BY name,username")
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		var u User
		if err = rows.Scan(&u.ID, &u.Username, &u.Name); err != nil {
			internal(w, err)
			return
		}
		users = append(users, u)
	}
	if err = rows.Err(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, users)
}

func (s *Server) resolveManager(value string) (string, error) {
	if value == "" {
		return "", nil
	}
	var id string
	if err := s.db.QueryRow("SELECT id FROM users WHERE (id=? OR username=?) AND status='启用'", value, value).Scan(&id); err != nil {
		return "", fmt.Errorf("项目管理人账号不存在或已停用：%s", value)
	}
	return id, nil
}

func (s *Server) ensureManagerColumn() error {
	var exists int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('projects') WHERE name='manager_id'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		_, err := s.db.Exec("ALTER TABLE projects ADD COLUMN manager_id TEXT NOT NULL DEFAULT ''")
		return err
	}
	return nil
}
