package app

import (
	"database/sql"
	"github.com/shopspring/decimal"
	"net/http"
	"sort"
	"time"
)

type metricKey struct{ Code, Category, FundingSource, Name, Unit string }

func (s *Server) calculate(projectName, asOf string, dates ...string) ([]Evaluation, error) {
	if !validDate(asOf, true) {
		return nil, &validationError{"统计日期格式必须为 YYYY-MM-DD"}
	}
	if _, e := s.getProject(projectName, dates...); e != nil {
		return nil, e
	}
	reqs, e := s.fetchRequirements(projectName, dates...)
	if e != nil {
		return nil, e
	}
	actuals, e := s.fetchActuals(projectName, dates...)
	if e != nil {
		return nil, e
	}
	return calculateRecords(reqs, actuals, asOf), nil
}

func calculateRecords(reqs []Requirement, actuals []Actual, asOf string) []Evaluation {
	reqGroups := map[metricKey][]Requirement{}
	actualSums := map[metricKey]decimal.Decimal{}
	latestFunding := map[metricKey]Actual{}
	hasActual := map[metricKey]bool{}
	keys := map[metricKey]bool{}
	for _, r := range reqs {
		if r.TargetDate <= asOf {
			k := metricKey{r.MetricCode, r.OutcomeCategory, r.FundingSource, r.OutcomeName, r.Unit}
			reqGroups[k] = append(reqGroups[k], r)
			keys[k] = true
		}
	}
	for _, a := range actuals {
		if a.OccurredDate <= asOf {
			k := metricKey{a.MetricCode, a.OutcomeCategory, a.FundingSource, a.OutcomeName, a.Unit}
			if a.MetricCode == "funding" {
				old, exists := latestFunding[k]
				if !exists || newerActual(a, &old) {
					latestFunding[k] = a
					actualSums[k] = decimal.NewFromFloat(a.Value)
				}
			} else {
				actualSums[k] = actualSums[k].Add(decimal.NewFromFloat(a.Value))
			}
			hasActual[k] = true
			keys[k] = true
		}
	}
	out := make([]Evaluation, 0, len(keys))
	for k := range keys {
		actual, _ := actualSums[k].Float64()
		ev := Evaluation{MetricCode: k.Code, OutcomeCategory: k.Category, FundingSource: k.FundingSource, OutcomeName: k.Name, Unit: k.Unit, ActualValue: actual, HasActual: hasActual[k]}
		group := reqGroups[k]
		if len(group) > 0 {
			sort.SliceStable(group, func(i, j int) bool { return group[i].TargetDate < group[j].TargetDate })
			var cumulative *Requirement
			periodSum := decimal.Zero
			var periodDate string
			var periodComparison string
			for i := range group {
				r := group[i]
				if r.TargetMode == "cumulative" {
					copy := r
					cumulative = &copy
				} else {
					periodSum = periodSum.Add(decimal.NewFromFloat(r.TargetValue))
					periodDate = r.TargetDate
					periodComparison = r.Comparison
				}
			}
			var required float64
			requiredDecimal := periodSum
			if cumulative != nil {
				required = cumulative.TargetValue
				requiredDecimal = decimal.NewFromFloat(required)
				ev.TargetDate = cumulative.TargetDate
				ev.CalculationStrategy = "LATEST_CUMULATIVE_TARGET"
				ev.Comparison = cumulative.Comparison
			} else {
				required, _ = periodSum.Float64()
				ev.TargetDate = periodDate
				ev.CalculationStrategy = "SUM_PERIOD_TARGETS"
				ev.Comparison = periodComparison
			}
			ev.RequiredValue = &required
			if !ev.HasActual {
				out = append(out, ev)
				continue
			}
			diff, _ := actualSums[k].Sub(requiredDecimal).Float64()
			ev.Difference = &diff
			if required > 0 {
				rate := float64(ev.ActualValue) / float64(required)
				ev.CompletionRate = &rate
			}
			cmp := actualSums[k].Cmp(requiredDecimal)
			met := cmp >= 0
			if ev.Comparison == "lte" {
				met = cmp <= 0
			}
			if ev.Comparison == "eq" {
				met = cmp == 0
			}
			ev.Met = &met
		}
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MetricCode != out[j].MetricCode {
			return out[i].MetricCode == "funding"
		}
		if out[i].FundingSource != out[j].FundingSource {
			return out[i].FundingSource < out[j].FundingSource
		}
		if out[i].OutcomeCategory != out[j].OutcomeCategory {
			return out[i].OutcomeCategory < out[j].OutcomeCategory
		}
		return out[i].OutcomeName < out[j].OutcomeName
	})
	return out
}
func compare(actual, target float64, op string) bool {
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
	xs, e := s.calculate(name, asOf, requestProjectDate(r))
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
