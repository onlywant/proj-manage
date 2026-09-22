package app

import (
	"database/sql"
	"net/http"
	"sort"
	"time"
)

type metricKey struct{ Code, Category string }

func (s *Server) calculate(projectName, asOf string) ([]Evaluation, error) {
	if !validDate(asOf, true) {
		return nil, &validationError{"统计日期格式必须为 YYYY-MM-DD"}
	}
	if _, e := s.getProject(projectName); e != nil {
		return nil, e
	}
	reqs, e := s.fetchRequirements(projectName)
	if e != nil {
		return nil, e
	}
	actuals, e := s.fetchActuals(projectName)
	if e != nil {
		return nil, e
	}
	reqGroups := map[metricKey][]Requirement{}
	actualSums := map[metricKey]int64{}
	keys := map[metricKey]bool{}
	for _, r := range reqs {
		if r.TargetDate <= asOf {
			k := metricKey{r.MetricCode, r.OutcomeCategory}
			reqGroups[k] = append(reqGroups[k], r)
			keys[k] = true
		}
	}
	for _, a := range actuals {
		if a.OccurredDate <= asOf {
			k := metricKey{a.MetricCode, a.OutcomeCategory}
			actualSums[k] += a.Value
			keys[k] = true
		}
	}
	out := make([]Evaluation, 0, len(keys))
	for k := range keys {
		ev := Evaluation{MetricCode: k.Code, OutcomeCategory: k.Category, ActualValue: actualSums[k]}
		group := reqGroups[k]
		if len(group) > 0 {
			sort.SliceStable(group, func(i, j int) bool { return group[i].TargetDate < group[j].TargetDate })
			var cumulative *Requirement
			var periodSum int64
			var periodDate string
			var periodComparison string
			for i := range group {
				r := group[i]
				if r.TargetMode == "cumulative" {
					copy := r
					cumulative = &copy
				} else {
					periodSum += r.TargetValue
					periodDate = r.TargetDate
					periodComparison = r.Comparison
				}
			}
			var required int64
			if cumulative != nil {
				required = cumulative.TargetValue
				ev.TargetDate = cumulative.TargetDate
				ev.CalculationStrategy = "LATEST_CUMULATIVE_TARGET"
				ev.Comparison = cumulative.Comparison
			} else {
				required = periodSum
				ev.TargetDate = periodDate
				ev.CalculationStrategy = "SUM_PERIOD_TARGETS"
				ev.Comparison = periodComparison
			}
			ev.RequiredValue = &required
			diff := ev.ActualValue - required
			ev.Difference = &diff
			if required > 0 {
				rate := float64(ev.ActualValue) / float64(required)
				ev.CompletionRate = &rate
			}
			met := compare(ev.ActualValue, required, ev.Comparison)
			ev.Met = &met
		}
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MetricCode != out[j].MetricCode {
			return out[i].MetricCode == "funding"
		}
		return out[i].OutcomeCategory < out[j].OutcomeCategory
	})
	return out, nil
}
func compare(actual, target int64, op string) bool {
	switch op {
	case "lte":
		return actual <= target
	case "eq":
		return actual == target
	default:
		return actual >= target
	}
}

type validationError struct{ message string }

func (e *validationError) Error() string { return e.message }
func (s *Server) evaluations(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r); !ok {
		return
	}
	name := r.URL.Query().Get("projectName")
	if name == "" {
		badRequest(w, "projectName 不能为空")
		return
	}
	asOf := r.URL.Query().Get("asOfDate")
	if asOf == "" {
		asOf = time.Now().Format("2006-01-02")
	}
	xs, e := s.calculate(name, asOf)
	if e != nil {
		if _, ok := e.(*validationError); ok {
			badRequest(w, e.Error())
		} else if e == sql.ErrNoRows {
			notFound(w, "项目不存在")
		} else {
			internal(w, e)
		}
		return
	}
	jsonOut(w, 200, map[string]any{"projectName": name, "asOfDate": asOf, "items": xs})
}
