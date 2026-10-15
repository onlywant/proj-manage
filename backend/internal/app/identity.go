package app

import (
	"database/sql"
	"net/http"
	"strings"
)

func (s *Server) requireProject(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			if _, ok := s.require(w, r, "admin"); !ok {
				return
			}
		}
		if _, ok := s.require(w, r); !ok {
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("projectId"))
		if id == "" {
			badRequest(w, "必须提供项目ID")
			return
		}
		_, err := projectByID(s.db, id)
		if err != nil {
			if err == sql.ErrNoRows {
				notFound(w, "项目不存在")
			} else {
				internal(w, err)
			}
			return
		}
		next(w, r)
	}
}
