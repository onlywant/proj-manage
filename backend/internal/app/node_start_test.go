package app

import (
	"fmt"
	"testing"
	"time"
)

func TestPendingNodeCanStartAfterPreviousCompletion(t *testing.T) {
	s, token, _, plan := standardFixture(t)
	next := plan.Nodes[1]
	next.Status = "进行中"
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", next.ID), token, next); w.Code != 400 {
		t.Fatal("started a node before its predecessor ended")
	}

	first := plan.Nodes[0]
	standardSkipPlans(t, s, token, first)
	first.Status = "已完成"
	first.ActualEndDate = time.Now().Format("2006-01-02")
	first.CompletionResult = "前序节点已完成"
	plan = standardUpdate(t, s, token, first)
	if plan.Nodes[1].Status != "未开始" {
		t.Fatal("completion should leave the next node awaiting an explicit start")
	}

	next = plan.Nodes[1]
	next.Status = "进行中"
	plan = standardUpdate(t, s, token, next)
	if plan.Nodes[1].Status != "进行中" || plan.Nodes[1].ActualEndDate != "" || plan.Nodes[1].ActualStartDate != "" {
		t.Fatal("explicit start failed or fabricated an actual date")
	}
	if plan.Nodes[2].Status != "未开始" {
		t.Fatal("starting one node advanced a later node")
	}

	next = plan.Nodes[1]
	next.Status = "未开始"
	if w := call(t, s, "PUT", fmt.Sprintf("/api/project/plan/nodes/%d", next.ID), token, next); w.Code != 400 {
		t.Fatal("a started node reverted to pending")
	}
}
