package app

import "testing"

func TestOverallUsageUsesLatestTopicSnapshots(t *testing.T) {
	records := []ModuleRecord{
		{ID: "a", Kind: "topic"}, {ID: "b", Kind: "topic"},
		{ID: "overall", Kind: "funding", Date: "2026-01-01", NationalBudget: "100", NationalActual: "999"},
		{ID: "old", Kind: "funding", TopicID: "a", Date: "2026-01-01", NationalActual: "10"},
		{ID: "new", Kind: "funding", TopicID: "a", Date: "2026-02-01", NationalActual: "0.1", MatchingActual: "0", Version: 1},
		{ID: "new", Kind: "funding", TopicID: "a", Date: "2026-02-01", NationalActual: "0.100001", MatchingActual: "0", Version: 2},
		{ID: "future", Kind: "funding", TopicID: "a", Date: "2026-03-01", NationalActual: "888"},
		{ID: "bf", Kind: "funding", TopicID: "b", Date: "2026-01-01", NationalActual: "0.2", SelfActual: "1", MatchingActual: "0"},
	}
	got := overallFunding(records, "2026-02-01")
	if got.NationalActual != "0.300001" || got.SelfActual != "" || got.MatchingActual != "0" || got.NationalBudget != "100" {
		t.Fatalf("unexpected summary: %+v", got)
	}
	records = append(records, ModuleRecord{ID: "missing", Kind: "topic"})
	if got := overallFunding(records, "2026-02-01"); got.NationalActual != "" || got.MatchingActual != "" {
		t.Fatalf("missing topic snapshot must remain unknown: %+v", got)
	}
	if got := overallFunding(records[2:3], "2026-02-01"); got.NationalActual != "" {
		t.Fatalf("legacy overall usage must not be reused: %+v", got)
	}
}
