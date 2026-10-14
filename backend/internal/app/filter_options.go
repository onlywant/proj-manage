package app

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Options cover the entire ledger, not just the current page or configured dictionaries.
func (s *Server) projectFilterOptions(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	rows, err := s.db.Query("SELECT " + projectColumns + " FROM projects")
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
	keys := []string{"projectClassification", "projectType", "supervisingUnit", "projectSource", "projectStatus", "responsibleDepartment", "projectManager", "projectYear", "undertakingRole", "undertakingCompany", "technicalDirection", "hasMatching", "healthStatus"}
	sets := map[string]map[string]bool{}
	for _, key := range keys {
		sets[key] = map[string]bool{}
	}
	for _, p := range projects {
		values := map[string]string{"projectClassification": p.ProjectClassification, "projectType": p.Type, "supervisingUnit": p.SupervisingUnit, "projectSource": p.Source, "projectStatus": p.ProjectStatus, "responsibleDepartment": p.ResponsibleDepartment, "projectManager": p.Owner, "undertakingRole": p.Role, "undertakingCompany": p.UndertakingCompany, "technicalDirection": p.TechnicalDirection, "hasMatching": p.HasMatching}
		if p.ProjectYear > 0 {
			values["projectYear"] = strconv.Itoa(p.ProjectYear)
		}
		item := s.enrichProject(p, time.Now().Format("2006-01-02"))
		values["healthStatus"] = item.Health.Status
		values["projectStatus"] = item.Project.ProjectStatus
		for key, value := range values {
			if strings.TrimSpace(value) != "" {
				sets[key][value] = true
			}
		}
	}
	result := map[string][]string{}
	for _, key := range keys {
		result[key] = []string{}
		for value := range sets[key] {
			result[key] = append(result[key], value)
		}
		sort.Strings(result[key])
	}
	jsonOut(w, 200, result)
}
