package app

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/shopspring/decimal"
)

// Amounts are stored as decimal text in 万元, never as a scaled currency integer.
func decimalText(v float64) string { return decimal.NewFromFloat(v).String() }
func decimalAdd(a, b float64) float64 {
	v, _ := decimal.NewFromFloat(a).Add(decimal.NewFromFloat(b)).Float64()
	return v
}
func validateFundingSource(code string, source *string) error {
	if code != "funding" {
		if *source != "" {
			return fmt.Errorf("成果记录不能设置经费来源")
		}
		return nil
	}
	if *source != "national" && *source != "self" && *source != "matching" {
		return fmt.Errorf("请选择经费来源：国拨、自筹或国网配套")
	}
	return nil
}
func validMetricNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= 0 && v <= 99999999 && decimal.NewFromFloat(v).Exponent() >= -6
}

func validateLedger(p *Project) error {
	for _, v := range []*string{&p.TotalFunding, &p.CompanyTotalFunding, &p.NationalFunding, &p.SelfFunding, &p.MatchingFunding, &p.CompanyNationalFunding, &p.CompanySelfFunding, &p.CompanyMatchingFunding} {
		*v = strings.TrimSpace(*v)
		if *v == "" {
			continue
		}
		d, err := decimal.NewFromString(*v)
		if err != nil || d.IsNegative() || d.Exponent() < -6 || d.GreaterThan(decimal.NewFromInt(99999999)) {
			return fmt.Errorf("经费须为非负万元金额，最多六位小数且不超过 99999999 万元")
		}
		*v = d.String()
	}
	if p.HealthStatus == "" {
		p.HealthStatus = "正常"
	}
	if p.HealthStatus != "正常" && p.HealthStatus != "有风险" && p.HealthStatus != "有问题" {
		return fmt.Errorf("健康状态必须为正常、有风险或有问题")
	}
	if p.HealthStatus != "正常" && strings.TrimSpace(p.HealthReason) == "" {
		return fmt.Errorf("有风险或有问题时须填写状态说明")
	}
	if p.HasMatching != "" && p.HasMatching != "是" && p.HasMatching != "否" {
		return fmt.Errorf("是否有国网配套须为是或否")
	}
	if p.HasMatching == "否" && p.CompanyMatchingFunding != "" && p.CompanyMatchingFunding != "0" {
		return fmt.Errorf("无国网配套时，我司国网配套金额不能大于零")
	}
	for _, total := range []struct {
		label   string
		value   *string
		sources []string
	}{
		{"项目总经费", &p.TotalFunding, []string{p.NationalFunding, p.SelfFunding}},
		{"我司总经费", &p.CompanyTotalFunding, []string{p.CompanyNationalFunding, p.CompanySelfFunding, p.CompanyMatchingFunding}},
	} {
		sum, complete := decimal.Zero, true
		for _, source := range total.sources {
			if source == "" {
				complete = false
				break
			}
			d, _ := decimal.NewFromString(source)
			sum = sum.Add(d)
		}
		if complete {
			if *total.value != "" && *total.value != sum.String() {
				return fmt.Errorf("%s须等于各经费来源之和（%s万元）", total.label, sum.String())
			}
			*total.value = sum.String()
		}
	}
	for _, v := range []string{p.ApplicationDate, p.SuccessDate} {
		if !validDate(v, false) {
			return fmt.Errorf("申报日期须为 YYYY-MM-DD")
		}
	}
	if !validDate(p.AcceptanceDate, false) {
		return fmt.Errorf("验收时间格式须为 YYYY-MM-DD")
	}
	if p.AcceptanceDate > time.Now().Format("2006-01-02") {
		return fmt.Errorf("验收时间不能晚于当前日期")
	}
	return nil
}

type HealthAssessment struct {
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
}

type FundingSummary struct {
	UpdatedOn string   `json:"updatedOn"`
	Source    string   `json:"source"`
	Label     string   `json:"label"`
	Budget    string   `json:"budget"`
	Actual    string   `json:"actual"`
	Remaining string   `json:"remaining"`
	Rate      *float64 `json:"rate"`
}

func fundingSummary(p Project, actuals []Actual, asOf string) []FundingSummary {
	rows := []FundingSummary{{Source: "national", Label: "国拨", Budget: p.CompanyNationalFunding}, {Source: "self", Label: "自筹", Budget: p.CompanySelfFunding}, {Source: "matching", Label: "国网配套", Budget: p.CompanyMatchingFunding}}
	for i := range rows {
		var latest *Actual
		for _, a := range actuals {
			if a.MetricCode == "funding" && a.FundingSource == rows[i].Source && a.OccurredDate <= asOf && newerActual(a, latest) {
				copy := a
				latest = &copy
			}
		}
		if latest == nil {
			continue
		}
		sum := decimal.NewFromFloat(latest.Value)
		rows[i].UpdatedOn = latest.OccurredDate
		rows[i].Actual = sum.String()
		if budget, err := decimal.NewFromString(rows[i].Budget); err == nil {
			rows[i].Remaining = budget.Sub(sum).String()
			if budget.IsPositive() {
				rate, _ := sum.Div(budget).Float64()
				rows[i].Rate = &rate
			}
		}
	}
	return rows
}

func newerActual(a Actual, b *Actual) bool {
	return b == nil || a.OccurredDate > b.OccurredDate || a.OccurredDate == b.OccurredDate && (a.UpdatedAt > b.UpdatedAt || a.UpdatedAt == b.UpdatedAt && a.ID > b.ID)
}

func assessHealth(p Project, milestones []Milestone, statuses []StatusRecord, evaluations []Evaluation, asOf string, actualSets ...[]Actual) HealthAssessment {
	h := HealthAssessment{Status: "正常", Reasons: []string{}}
	rank := map[string]int{"正常": 0, "有风险": 1, "有问题": 2}
	add := func(status, reason string) {
		if rank[status] > rank[h.Status] {
			h.Status = status
		}
		h.Reasons = append(h.Reasons, reason)
	}
	if p.HealthStatus == "有风险" || p.HealthStatus == "有问题" {
		add(p.HealthStatus, "人工标记："+p.HealthReason)
	}
	var latest *StatusRecord
	for i := range statuses {
		v := &statuses[i]
		if len(v.RecordedAt) >= 10 && v.RecordedAt[:10] <= asOf && (latest == nil || v.RecordedAt > latest.RecordedAt) {
			latest = v
		}
	}
	for _, v := range statuses {
		if len(v.RecordedAt) < 10 || v.RecordedAt[:10] > asOf {
			continue
		}
		if (v.RiskLevel != "" && v.RiskLevel != "无风险" || v.NeedsAttention) && (v.RiskClosedDate == "" || v.RiskClosedDate > asOf) {
			reason := "未解决风险"
			if v.RiskDescription != "" {
				reason += "：" + v.RiskDescription
			}
			add("有风险", reason)
		}
	}
	for _, m := range milestones {
		if milestoneOverdue(m, asOf) {
			add("有问题", "节点延期："+m.Name)
		}
	}
	for _, e := range evaluations {
		if e.Met != nil && !*e.Met {
			label := e.OutcomeCategory
			if e.OutcomeName != "" {
				label = e.OutcomeName
			}
			if e.MetricCode == "funding" {
				label = map[string]string{"national": "国拨", "self": "自筹", "matching": "国网配套"}[e.FundingSource] + "经费"
			}
			add("有问题", "到期目标未达标："+label)
		}
	}
	if len(actualSets) > 0 {
		for _, f := range fundingSummary(p, actualSets[0], asOf) {
			if remaining, err := decimal.NewFromString(f.Remaining); err == nil && remaining.IsNegative() {
				add("有问题", f.Label+"执行金额超出全周期预算")
			}
		}
	}
	stage := calculatedProjectStatus(p, milestones, asOf)
	if p.PlannedEndDate != "" && p.PlannedEndDate < asOf && stage != "已验收" && stage != "已完成" && stage != "已结题" && stage != "终止" && !p.Archived {
		add("有问题", "已超过结题时间，项目尚未完成")
	}
	return h
}

func milestoneOverdue(m Milestone, asOf string) bool {
	return m.Status != "已取消" && m.PlannedDate != "" && m.PlannedDate < asOf && (m.ActualCompletionDate == "" || m.ActualCompletionDate > asOf)
}
