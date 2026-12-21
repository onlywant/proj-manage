package app

import (
	"fmt"
	"testing"
	"time"
)

func TestPendingNodeCanStartAfterPreviousCompletion(t *testing.T) {
	s, token, _, plan := standardFixture(t)
	today := time.Now()
	next := plan.Nodes[1]
	nodePath := fmt.Sprintf("/api/project/plan/nodes/%d", next.ID)
	next.Status = "进行中"
	next.ActualStartDate = today.Format("2006-01-02")
	if w := call(t, s, "PUT", nodePath, token, next); w.Code != 400 {
		t.Fatal("started a node before its predecessor ended")
	}

	first := plan.Nodes[0]
	standardSkipPlans(t, s, token, first)
	first.Status = "已完成"
	first.ActualEndDate = today.Format("2006-01-02")
	first.CompletionResult = "前序节点已完成"
	plan = standardUpdate(t, s, token, first)
	if plan.Nodes[1].Status != "未开始" {
		t.Fatal("completion should leave the next node awaiting an explicit start")
	}

	next = plan.Nodes[1]
	next.Status = "进行中"
	for _, date := range []string{"", "2026-02-30", today.AddDate(0, 0, 1).Format("2006-01-02")} {
		next.ActualStartDate = date
		if w := call(t, s, "PUT", nodePath, token, next); w.Code != 400 {
			t.Fatalf("started with invalid actual start date %q: %d %s", date, w.Code, w.Body)
		}
	}
	next.ActualStartDate = today.Format("2006-01-02")
	plan = standardUpdate(t, s, token, next)
	if plan.Nodes[1].Status != "进行中" || plan.Nodes[1].ActualEndDate != "" || plan.Nodes[1].ActualStartDate != next.ActualStartDate {
		t.Fatal("explicit start failed to save the supplied date")
	}
	if plan.Nodes[2].Status != "未开始" {
		t.Fatal("starting one node advanced a later node")
	}

	next = plan.Nodes[1]
	next.Status = "未开始"
	if w := call(t, s, "PUT", nodePath, token, next); w.Code != 400 {
		t.Fatal("a started node reverted to pending")
	}
}

func TestActualStartDateCanBeBackfilled(t *testing.T) {
	s, token, _, plan := standardFixture(t)
	first := plan.Nodes[0]
	if first.Status != "进行中" || first.ActualStartDate != "" {
		t.Fatal("expected the automatically started first node to have an unknown start date")
	}
	nodePath := fmt.Sprintf("/api/project/plan/nodes/%d", first.ID)
	today := time.Now()
	yesterday := today.AddDate(0, 0, -1).Format("2006-01-02")

	first.ActualStartDate = yesterday
	plan = standardUpdate(t, s, token, first)
	first = plan.Nodes[0]
	if first.ActualStartDate != yesterday {
		t.Fatal("did not backfill the date on an in-progress node")
	}

	standardSkipPlans(t, s, token, first)
	w := call(t, s, "PUT", nodePath, token, map[string]any{
		"version": first.Version, "status": "已完成",
		"actualEndDate": yesterday, "completionResult": "已完成",
	})
	if w.Code != 200 {
		t.Fatalf("completion without an actualStartDate field failed: %d %s", w.Code, w.Body)
	}
	envelope(t, w, &plan)
	first = plan.Nodes[0]
	if first.ActualStartDate != yesterday {
		t.Fatal("omitting the start date cleared the stored value")
	}

	first.ActualStartDate = today.Format("2006-01-02")
	if w := call(t, s, "PUT", nodePath, token, first); w.Code != 400 {
		t.Fatalf("accepted a start date after completion: %d %s", w.Code, w.Body)
	}
	first.ActualStartDate = today.AddDate(0, 0, -2).Format("2006-01-02")
	plan = standardUpdate(t, s, token, first)
	if plan.Nodes[0].ActualStartDate != first.ActualStartDate {
		t.Fatal("did not correct the start date on a completed node")
	}
}
