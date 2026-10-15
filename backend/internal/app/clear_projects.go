package app

import "net/http"

const clearProjectsConfirmation = "清空全部项目数据"

func (s *Server) clearProjects(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r, "admin")
	if !ok {
		return
	}
	var in struct {
		Confirmation string `json:"confirmation"`
		ProjectCount *int   `json:"projectCount"`
	}
	if decode(r, &in) != nil || in.Confirmation != clearProjectsConfirmation || in.ProjectCount == nil || *in.ProjectCount < 0 {
		badRequest(w, "请输入“清空全部项目数据”并确认项目数量")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT " + projectColumns + " FROM projects ORDER BY project_id")
	if err != nil {
		internal(w, err)
		return
	}
	projects := []Project{}
	for rows.Next() {
		p, e := scanProject(rows)
		if e != nil {
			rows.Close()
			internal(w, e)
			return
		}
		projects = append(projects, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		internal(w, err)
		return
	}
	if len(projects) != *in.ProjectCount {
		conflict(w, "项目数量已变化，请取消后重新打开清空确认")
		return
	}
	// Keep deletion snapshots and the system audit in the same transaction as
	// the cascade, so a failure cannot leave a partially cleared ledger.
	for _, p := range projects {
		if err = insertAudit(tx, p.ProjectName, "project", p.ID, "delete", u.ID, p, nil); err != nil {
			internal(w, err)
			return
		}
	}
	if _, err = tx.Exec("DELETE FROM projects"); err != nil {
		internal(w, err)
		return
	}
	result := map[string]int{"deleted": len(projects)}
	if err = insertAudit(tx, "", "projects", "all", "clear", u.ID, result, nil); err != nil {
		internal(w, err)
		return
	}
	if err = tx.Commit(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, http.StatusOK, result)
}
