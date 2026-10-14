package app

import "github.com/shopspring/decimal"

// A total is known only when every topic has reported that amount.
func topicFundingTotal(records []DetailRecord, asOf string) (DetailRecord, bool) {
	topics := map[string]bool{}
	funds := map[string]DetailRecord{}
	for _, r := range records {
		if r.Kind == "topic" {
			topics[r.ID] = true
		}
		if r.Kind == "funding" && r.TopicID != "" && r.Date <= asOf {
			old, ok := funds[r.TopicID]
			if !ok || r.Date > old.Date || r.Date == old.Date && (r.UpdatedAt > old.UpdatedAt || r.UpdatedAt == old.UpdatedAt && r.Version > old.Version) {
				funds[r.TopicID] = r
			}
		}
	}
	if len(topics) == 0 {
		return DetailRecord{}, false
	}
	total := DetailRecord{Kind: "funding", Progress: "各课题自动汇总（各课题截至日期分别列明）"}
	sum := func(get func(DetailRecord) string) string {
		n := decimal.Zero
		for id := range topics {
			raw := get(funds[id])
			if raw == "" {
				return ""
			}
			v, err := decimal.NewFromString(raw)
			if err != nil {
				return ""
			}
			n = n.Add(v)
		}
		return n.String()
	}
	total.NationalBudget = sum(func(r DetailRecord) string { return r.NationalBudget })
	total.SelfBudget = sum(func(r DetailRecord) string { return r.SelfBudget })
	total.MatchingBudget = sum(func(r DetailRecord) string { return r.MatchingBudget })
	total.NationalActual = sum(func(r DetailRecord) string { return r.NationalActual })
	total.SelfActual = sum(func(r DetailRecord) string { return r.SelfActual })
	total.MatchingActual = sum(func(r DetailRecord) string { return r.MatchingActual })
	for id := range topics {
		if funds[id].Date > total.Date {
			total.Date = funds[id].Date
		}
	}
	return total, true
}
func syncTopicFundingProject(p *Project, records []DetailRecord, asOf string) {
	total, ok := topicFundingTotal(records, asOf)
	if !ok {
		return
	}
	p.CompanyNationalFunding = total.NationalBudget
	p.CompanySelfFunding = total.SelfBudget
	p.CompanyMatchingFunding = total.MatchingBudget
	p.CompanyTotalFunding = ""
	if total.NationalBudget != "" && total.SelfBudget != "" && total.MatchingBudget != "" {
		n, _ := decimal.NewFromString(total.NationalBudget)
		s, _ := decimal.NewFromString(total.SelfBudget)
		m, _ := decimal.NewFromString(total.MatchingBudget)
		p.CompanyTotalFunding = n.Add(s).Add(m).String()
	}
}
