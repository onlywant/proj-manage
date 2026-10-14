package app

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestPlanWriteResponsesAndSerialProgress(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "推进接口回归")
	var plan ProjectPlan
	envelope(t, legacyPlanFixture(t, s, token, createPlanInput{ProjectID: p.ID, Nodes: []planNodeInput{{Name: "提交申报"}, {Name: "申报成功"}}}), &plan)
	if plan.ProjectID != p.ID || len(plan.Nodes) != 2 || plan.Nodes[0].Status != "进行中" || plan.Nodes[1].Status != "未开始" {
		t.Fatalf("unexpected created plan: %+v", plan)
	}
	envelope(t, call(t, s, "POST", "/api/project/plan/nodes", token, appendPlanNodeInput{ProjectID: p.ID, Name: "项目验收"}), &plan)
	if len(plan.Nodes) != 3 {
		t.Fatal("append did not return the project plan")
	}
	node := plan.Nodes[0]
	node.Status, node.CompletionResult, node.ActualEndDate = "已完成", "已提交", "x"
	path := fmt.Sprintf("/api/project/plan/nodes/%d", node.ID)
	if w := call(t, s, "PUT", path, token, node); w.Code != 400 {
		t.Fatalf("invalid date: %d %s", w.Code, w.Body.String())
	}
	node.ActualEndDate = time.Now().Format("2006-01-02")
	envelope(t, call(t, s, "PUT", path, token, node), &plan)
	if plan.ProjectID != p.ID || plan.Nodes[0].Status != "已完成" || plan.Nodes[1].Status != "进行中" || plan.Nodes[2].Status != "未开始" {
		t.Fatalf("unexpected completion response: %+v", plan)
	}
	if w := call(t, s, "PUT", path, token, node); w.Code != 409 {
		t.Fatalf("stale node version: %d", w.Code)
	}
	var action PlanAction
	envelope(t, call(t, s, "POST", path+"/actions", token, PlanAction{Name: "核实结果", PlannedEndDate: "2026-10-15"}), &action)
	if action.Version != 1 || action.NodeID != node.ID {
		t.Fatalf("invalid created action: %+v", action)
	}
	actionPath := fmt.Sprintf("/api/project/plan/actions/%d", action.ID)
	action.Result = "第一次维护"
	envelope(t, call(t, s, "PUT", actionPath, token, action), &action)
	if action.Version != 2 {
		t.Fatal("update did not return new version")
	}
	action.Result = "第二次维护"
	envelope(t, call(t, s, "PUT", actionPath, token, action), &action)
	if action.Version != 3 {
		t.Fatal("second update did not return new version")
	}
	// A single connection deliberately detects nested queries retaining their rows.
	s.db.SetMaxOpenConns(1)
	assertPlanReadFinishes(t, s, token, "/api/project/plan?projectId="+q(p.ID))
}

func assertPlanReadFinishes(t *testing.T, s *Server, token, path string) {
	t.Helper()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- call(t, s, "GET", path, token, nil) }()
	select {
	case w := <-done:
		envelope(t, w, nil)
	case <-time.After(3 * time.Second):
		// Release a regressed nested query before test cleanup closes the DB.
		s.db.SetMaxOpenConns(8)
		t.Fatal("read blocked while holding a database connection: " + path)
	}
}

func TestPlanTemplatesTypeAndApplyResponses(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "模板接口回归")
	var templates []PlanTemplate
	for _, typ := range []string{"其他类型", p.Type} {
		envelope(t, call(t, s, "POST", "/api/project/plan/templates", token, templateInput{Name: "申报流程", ProjectType: typ, Nodes: []planNodeInput{{Name: "评审", PlannedEndDate: "2026-10-15"}}}), &templates)
		if len(templates) != 1 || templates[0].ProjectType != typ || len(templates[0].Nodes) != 1 {
			t.Fatalf("save returned templates of another type: %+v", templates)
		}
	}
	s.db.SetMaxOpenConns(1)
	assertPlanReadFinishes(t, s, token, "/api/project/plan/templates?projectType="+q(p.Type))
	var plan ProjectPlan
	envelope(t, legacyPlanFixture(t, s, token, createPlanInput{ProjectID: p.ID, Nodes: []planNodeInput{{Name: "历史节点"}}}), nil)
	envelope(t, call(t, s, "POST", "/api/project/plan/apply", token, map[string]any{"projectId": p.ID, "templateId": templates[0].ID}), &plan)
	if plan.ProjectID != p.ID || len(plan.Nodes) != 1 || plan.Nodes[0].PlannedEndDate != "" || plan.Nodes[0].Status != "进行中" {
		t.Fatalf("invalid applied plan: %+v", plan)
	}
	var empty []PlanTemplate
	envelope(t, call(t, s, "GET", "/api/project/plan/templates?projectType=absent", token, nil), &empty)
	if empty == nil || len(empty) != 0 {
		t.Fatal("empty templates must be [], not null")
	}
}

func TestPlanRoutesRequireAuthentication(t *testing.T) {
	s := newTestServer(t)
	for _, route := range []struct{ method, path string }{
		{"GET", "/api/project/plan/templates"}, {"POST", "/api/project/plan/templates"},
		{"PUT", "/api/project/plan/nodes/1"}, {"POST", "/api/project/plan/nodes/1/actions"},
		{"PUT", "/api/project/plan/actions/1"},
	} {
		if w := call(t, s, route.method, route.path, "", nil); w.Code != 401 {
			t.Fatalf("%s %s: %d", route.method, route.path, w.Code)
		}
	}
}

func TestPlanConcurrentReadersAndPoolConfiguration(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "并发读取")
	envelope(t, legacyPlanFixture(t, s, token, createPlanInput{ProjectID: p.ID, Nodes: []planNodeInput{{Name: "审核"}}}), nil)
	envelope(t, call(t, s, "POST", "/api/project/plan/templates", token, templateInput{Name: "流程", ProjectType: p.Type, Nodes: []planNodeInput{{Name: "审核"}}}), nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var conns []*sql.Conn
	for i := 0; i < 8; i++ {
		conn, err := s.db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
		defer conn.Close()
		var fk, timeout int
		if err = conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil {
			t.Fatal(err)
		}
		if err = conn.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&timeout); err != nil {
			t.Fatal(err)
		}
		if fk != 1 || timeout != 5000 {
			t.Fatalf("connection %d: foreign_keys=%d busy_timeout=%d", i, fk, timeout)
		}
	}
	for _, conn := range conns {
		conn.Close()
	}
	server := httptest.NewServer(s.mux)
	defer server.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	var wg sync.WaitGroup
	errors := make(chan error, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			path := "/api/project/plan?projectId=" + q(p.ID)
			if i%2 == 0 {
				path = "/api/project/plan/templates"
			}
			r, _ := http.NewRequest("GET", server.URL+path, nil)
			r.Header.Set("Authorization", "Bearer "+token)
			res, err := client.Do(r)
			if err != nil {
				errors <- err
				return
			}
			defer res.Body.Close()
			if res.StatusCode != 200 {
				errors <- fmt.Errorf("read status %d", res.StatusCode)
			}
		}(i)
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
}
