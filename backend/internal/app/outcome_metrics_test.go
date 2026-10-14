package app

import "testing"

func TestNamedOutcomeEvaluationAndUnitValidation(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "不同成果指标")
	for _, name := range []string{"能耗", "时延"} {
		r := Requirement{ProjectName: p.ProjectName, SuccessDate: p.SuccessDate, MetricCode: "outcome", OutcomeCategory: "技术", OutcomeName: name, Unit: "毫秒", TargetDate: "2026-10-01", TargetValue: 1.5, TargetMode: "cumulative", Comparison: "lte"}
		if w := call(t, s, "POST", "/api/requirements", token, r); w.Code != 201 {
			t.Fatal(w.Body.String())
		}
	}
	a := Actual{ProjectName: p.ProjectName, SuccessDate: p.SuccessDate, MetricCode: "outcome", OutcomeCategory: "技术", OutcomeName: "时延", Unit: "毫秒", OccurredDate: "2026-10-01", Value: 1.2}
	w := call(t, s, "POST", "/api/actuals", token, a)
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	a.Unit = "秒"
	if w = call(t, s, "POST", "/api/actuals", token, a); w.Code != 201 {
		t.Fatal("independent outcome units rejected")
	}
	evals, err := s.calculate(p.ProjectName, "2026-10-01", p.SuccessDate)
	if err != nil || len(evals) != 3 {
		t.Fatal(evals, err)
	}
	for _, e := range evals {
		if e.OutcomeName == "时延" && e.Unit == "毫秒" {
			if e.Met == nil || !*e.Met || e.ActualValue != 1.2 {
				t.Fatal(e)
			}
		} else if e.OutcomeName == "能耗" && (e.HasActual || e.Met != nil) {
			t.Fatal("different metric reused actual", e)
		}
	}
}
