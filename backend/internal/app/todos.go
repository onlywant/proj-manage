package app

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

type TodoItem struct {
	Project     Project   `json:"project"`
	Milestone   Milestone `json:"milestone"`
	DueDate     string    `json:"dueDate"`
	OverdueDays int       `json:"overdueDays"`
}

func (s *Server) listTodos(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	query := r.URL.Query()
	where, args := []string{"1=1"}, []any{}
	if name := strings.TrimSpace(query.Get("projectName")); name != "" {
		where = append(where, "project_name LIKE ?")
		args = append(args, "%"+name+"%")
	}
	for _, filter := range []struct{ key, column string }{{"responsibleDepartment", "responsible_department"}, {"managerId", "manager_id"}} {
		if value := query.Get(filter.key); value != "" {
			where = append(where, filter.column+"=?")
			args = append(args, value)
		}
	}
	rows, err := s.db.Query("SELECT "+projectColumns+" FROM projects WHERE "+strings.Join(where, " AND "), args...)
	if err != nil {
		internal(w, err)
		return
	}
	projects := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			rows.Close()
			internal(w, err)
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
	today := time.Now().Format("2006-01-02")
	day, _ := time.Parse("2006-01-02", today)
	items := []TodoItem{}
	for _, p := range projects {
		nodes, err := s.fetchMilestones(p.ProjectName, p.SuccessDate)
		if err != nil {
			internal(w, err)
			return
		}
		p = s.businessProject(p, nodes, today)
		if p.ProjectStatus == "已验收" || p.ProjectStatus == "中止" {
			continue
		}
		for _, m := range nodes {
			if m.Name != "中期" && m.Name != "结题" {
				continue
			}
			planned, err := time.Parse("2006-01-02", m.PlannedDate)
			if err != nil || m.PlannedDate > today {
				continue
			}
			if validDate(m.ActualCompletionDate, true) && m.ActualCompletionDate <= today {
				continue
			}
			items = append(items, TodoItem{Project: p, Milestone: m, DueDate: m.PlannedDate, OverdueDays: int(day.Sub(planned).Hours() / 24)})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].DueDate != items[j].DueDate {
			return items[i].DueDate < items[j].DueDate
		}
		if items[i].Project.ProjectName != items[j].Project.ProjectName {
			return items[i].Project.ProjectName < items[j].Project.ProjectName
		}
		return items[i].Milestone.ID < items[j].Milestone.ID
	})
	page, pageSize := positiveInt(query.Get("page"), 1), positiveInt(query.Get("pageSize"), 20)
	if pageSize > 200 {
		pageSize = 200
	}
	total, start := len(items), len(items)
	if page <= total/pageSize+1 {
		start = (page - 1) * pageSize
	}
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	jsonOut(w, 200, map[string]any{"items": items[start:end], "total": total, "page": page, "pageSize": pageSize, "asOfDate": today})
}
