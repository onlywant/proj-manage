package app

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

type ReportDetail struct {
	Project  Project         `json:"project"`
	Progress []StatusRecord  `json:"progress"`
	Outcomes []Actual        `json:"outcomes"`
	Funding  []FundingEntry  `json:"funding"`
	Totals   []FundingTotals `json:"totals"`
	Nodes    []Milestone     `json:"nodes"`
	Events   []ReportEvent   `json:"events"`
}
type ReportEvent struct {
	Name string `json:"name"`
	Date string `json:"date"`
}
type BusinessGroup struct {
	Name         string   `json:"name"`
	Count        int      `json:"count"`
	ProjectNames []string `json:"projectNames"`
}
type BusinessReport struct {
	Mode        string            `json:"mode"`
	AsOfDate    string            `json:"asOfDate"`
	From        string            `json:"from"`
	To          string            `json:"to"`
	Basis       string            `json:"basis"`
	GeneratedAt string            `json:"generatedAt"`
	Filters     map[string]string `json:"filters"`
	Total       int               `json:"total"`
	Groups      []BusinessGroup   `json:"groups"`
	Details     []ReportDetail    `json:"details"`
}

func (s *Server) businessReport(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	q := r.URL.Query()
	mode := q.Get("mode")
	if mode == "" {
		mode = "counts"
	}
	if !map[string]bool{"counts": true, "events": true, "progress": true, "plans": true}[mode] {
		badRequest(w, "报告类型无效")
		return
	}
	asOf := q.Get("asOfDate")
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	from, to := q.Get("from"), q.Get("to")
	if !validDate(asOf, true) || (mode != "counts" && (!validDate(from, true) || !validDate(to, true) || from > to)) {
		badRequest(w, "请填写有效截至日期或起止日期")
		return
	}
	if mode != "counts" {
		asOf = to
	}
	where, args := projectFilterSQL(q)
	rows, err := s.db.Query("SELECT "+projectColumns+" FROM projects WHERE "+strings.Join(where, " AND ")+" ORDER BY project_name", args...)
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
	report := BusinessReport{Mode: mode, AsOfDate: asOf, From: from, To: to, Basis: "当前档案按业务日期重算；截至日状态取有效实际节点和中止事件。期间资金依据各类明细，未记录不代表无进展。", GeneratedAt: nowRFC(), Filters: map[string]string{}, Groups: []BusinessGroup{}, Details: []ReportDetail{}}
	for k, v := range q {
		if len(v) > 0 {
			report.Filters[k] = v[0]
		}
	}
	groups := map[string]*BusinessGroup{}
	inPeriod := func(d string) bool { return d != "" && d >= from && d <= to }
	for _, p := range projects {
		item := s.enrichProject(p, asOf)
		p = item.Project
		if !s.matchesBusiness(p, q) || !matchesDerived(item, q) {
			continue
		}
		d := ReportDetail{Project: p, Progress: []StatusRecord{}, Outcomes: []Actual{}, Funding: []FundingEntry{}, Nodes: []Milestone{}, Events: []ReportEvent{}}
		nodes, e := s.fetchMilestones(p.ProjectName)
		if e != nil {
			internal(w, e)
			return
		}
		statuses, e := s.fetchStatuses(p.ProjectName)
		if e != nil {
			internal(w, e)
			return
		}
		actuals, e := s.fetchActuals(p.ProjectName)
		if e != nil {
			internal(w, e)
			return
		}
		funds, e := s.fetchFunding(p.ProjectName)
		if e != nil {
			internal(w, e)
			return
		}
		d.Totals = fundingTotals(p, funds, asOf, from)
		for _, v := range statuses {
			if len(v.RecordedAt) >= 10 && inPeriod(v.RecordedAt[:10]) {
				d.Progress = append(d.Progress, v)
			}
		}
		for _, v := range actuals {
			if v.MetricCode == "outcome" && inPeriod(v.OccurredDate) {
				d.Outcomes = append(d.Outcomes, v)
			}
		}
		for _, v := range funds {
			if inPeriod(v.Date) {
				d.Funding = append(d.Funding, v)
			}
		}
		for _, v := range nodes {
			if mode == "counts" || inPeriod(v.PlannedDate) {
				d.Nodes = append(d.Nodes, v)
			}
			if inPeriod(v.ActualCompletionDate) {
				d.Events = append(d.Events, ReportEvent{v.Name, v.ActualCompletionDate})
			}
		}
		if inPeriod(p.SuccessDate) {
			d.Events = append(d.Events, ReportEvent{"申报成功", p.SuccessDate})
		}
		if p.Stop != nil && inPeriod(p.Stop.OperatedAt[:10]) {
			d.Events = append(d.Events, ReportEvent{"中止", p.Stop.OperatedAt[:10]})
		}
		if mode == "events" {
			event := q.Get("event")
			if event != "" {
				filtered := []ReportEvent{}
				for _, v := range d.Events {
					if v.Name == event {
						filtered = append(filtered, v)
					}
				}
				d.Events = filtered
			}
			if len(d.Events) == 0 {
				continue
			}
		}
		if mode == "plans" && len(d.Nodes) == 0 {
			continue
		}
		report.Details = append(report.Details, d)
		report.Total++
		names := []string{reportGroupName(p, q.Get("groupBy"))}
		switch q.Get("groupBy") {
		case "tags":
			names = []string{}
			for _, t := range p.Tags {
				names = append(names, t.Category+" / "+t.Name)
			}
			if len(names) == 0 {
				names = []string{"未设置标签"}
			}
		case "department_status":
			names = []string{fallback(p.ResponsibleDepartment) + " × " + p.ProjectStatus}
		case "department_role":
			names = []string{fallback(p.ResponsibleDepartment) + " × " + fallback(p.Role)}
		case "leadership":
			name := "非牵头"
			if strings.Contains(p.Role, "牵头") {
				name = "牵头"
			}
			if p.Role == "" {
				name = "未设置"
			}
			names = []string{name}
		}
		for _, name := range names {
			if groups[name] == nil {
				groups[name] = &BusinessGroup{Name: name, ProjectNames: []string{}}
			}
			g := groups[name]
			g.ProjectNames = append(g.ProjectNames, p.ProjectName)
			if mode == "events" {
				g.Count += len(d.Events)
			} else {
				g.Count++
			}
		}
	}
	keys := []string{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		report.Groups = append(report.Groups, *groups[k])
	}
	jsonOut(w, 200, report)
}
func fallback(v string) string {
	if v == "" {
		return "未设置"
	}
	return v
}
