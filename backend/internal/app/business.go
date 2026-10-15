package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type businessReader interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func (s *Server) businessConfig() (Dictionary, error) {
	var raw string
	var d Dictionary
	err := s.db.QueryRow("SELECT payload FROM config WHERE id=1").Scan(&raw)
	if err == nil {
		err = json.Unmarshal([]byte(raw), &d)
	}
	d.ProjectStatuses = projectStatuses()
	return d, err
}
func (s *Server) requireImport(w http.ResponseWriter, r *http.Request) (User, bool) {
	u, ok := s.require(w, r)
	if !ok {
		return u, false
	}
	d, err := s.businessConfig()
	if err != nil {
		internal(w, err)
		return u, false
	}
	if len(d.ImportRoles) == 0 {
		badRequest(w, "导入角色范围尚未确认，请管理员维护导入权限配置")
		return u, false
	}
	for _, role := range d.ImportRoles {
		if role == u.Role {
			return u, true
		}
	}
	fail(w, 403, "forbidden", "当前角色无导入权限", nil)
	return u, false
}
func readProjectTags(db businessReader, id string) ([]Tag, error) {
	out := []Tag{}
	rows, e := db.Query("SELECT t.id,t.name FROM tags t JOIN project_tags p ON p.tag_id=t.id WHERE p.project_id=? ORDER BY t.name", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var t Tag
		if e = rows.Scan(&t.ID, &t.Name); e != nil {
			return nil, e
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
func (s *Server) listTags(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	rows, e := s.db.Query("SELECT id,name FROM tags ORDER BY name")
	if e != nil {
		internal(w, e)
		return
	}
	defer rows.Close()
	out := []Tag{}
	for rows.Next() {
		var t Tag
		if e = rows.Scan(&t.ID, &t.Name); e != nil {
			internal(w, e)
			return
		}
		out = append(out, t)
	}
	if e = rows.Err(); e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, out)
}
func replaceTags(tx *sql.Tx, id string, names []string) error {
	if _, e := tx.Exec("DELETE FROM project_tags WHERE project_id=?", id); e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" || len([]rune(name)) > 100 {
			return fmt.Errorf("标签不能为空且最多100字")
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		if _, e := tx.Exec("INSERT INTO tags(name) VALUES(?) ON CONFLICT(name) DO NOTHING", name); e != nil {
			return e
		}
		if _, e := tx.Exec("INSERT INTO project_tags(project_id,tag_id) SELECT ?,id FROM tags WHERE name=?", id, name); e != nil {
			return e
		}
	}
	return nil
}
func (s *Server) assignTags(w http.ResponseWriter, r *http.Request) {
	u, _ := s.auth(r)
	p, e := projectByID(s.db, r.URL.Query().Get("projectId"))
	if e != nil {
		notFound(w, "项目不存在")
		return
	}
	var in struct {
		Version int64    `json:"version"`
		Names   []string `json:"names"`
	}
	if decode(r, &in) != nil {
		badRequest(w, "标签内容无效")
		return
	}
	tx, e := s.db.Begin()
	if e != nil {
		internal(w, e)
		return
	}
	defer tx.Rollback()
	res, e := tx.Exec("UPDATE projects SET version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND version=?", u.ID, nowRFC(), p.ID, in.Version)
	if e != nil {
		internal(w, e)
		return
	}
	if !changed(res) {
		conflict(w, "项目已更新")
		return
	}
	old, e := readProjectTags(tx, p.ID)
	if e != nil {
		internal(w, e)
		return
	}
	if e = replaceTags(tx, p.ID, in.Names); e != nil {
		badRequest(w, e.Error())
		return
	}
	if e = insertAudit(tx, p.ProjectName, "tags", p.ID, "update", u.ID, old, in.Names); e == nil {
		e = tx.Commit()
	}
	if e != nil {
		internal(w, e)
		return
	}
	jsonOut(w, 200, map[string]string{"status": "updated"})
}
