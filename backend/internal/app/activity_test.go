package app

import (
	"fmt"
	"testing"
	"time"
)

type activityResponse struct {
	Records []ProgressRecord `json:"records"`
	Issues  []ProjectIssue   `json:"issues"`
}

func activityFixture(t *testing.T) (*Server, string, Project, ProjectPlan) {
	t.Helper()
	s := newTestServer(t)
	token := loginToken(t, s, "admin", "admin123")
	p := createProjectForTest(t, s, token, "推进关联项目")
	plan := standardRead(t, s, token, p.ID)
	return s, token, p, plan
}

func activityGet(t *testing.T, s *Server, token string, p Project) activityResponse {
	t.Helper()
	var v activityResponse
	envelope(t, call(t, s, "GET", "/api/project/activity?projectId="+p.ID, token, nil), &v)
	return v
}

func activitySave(t *testing.T, s *Server, token string, p Project, record ProgressRecord, extra map[string]any) ProgressRecord {
	t.Helper()
	if extra == nil {
		extra = map[string]any{}
	}
	extra["record"] = record
	var out ProgressRecord
	envelope(t, call(t, s, "POST", "/api/project/activity?projectId="+p.ID, token, extra), &out)
	return out
}

func TestActivitySharedIssueHistoryAndResolution(t *testing.T) {
	s, token, p, plan := activityFixture(t)
	first := activitySave(t, s, token, p, ProgressRecord{NodeID: &plan.Nodes[0].ID, RecordedAt: "2026-03-01T09:00:00+08:00", CurrentSituation: "提交材料后发现预算附件缺失"}, map[string]any{"newIssue": ProjectIssue{Description: "预算附件缺失", Impact: "影响审批", Owner: "张三"}})
	data := activityGet(t, s, token, p)
	if len(data.Records) != 1 || len(data.Issues) != 1 || first.IssueID == nil || data.Issues[0].NodeID == nil || *data.Issues[0].NodeID != plan.Nodes[0].ID {
		t.Fatalf("missing shared association: %+v", data)
	}
	issue := data.Issues[0]
	second := activitySave(t, s, token, p, ProgressRecord{NodeID: &plan.Nodes[1].ID, IssueID: &issue.ID, RecordedAt: "2026-03-02T09:00:00+08:00", CurrentSituation: "联系财务补充附件", ActionTaken: "核对预算口径"}, map[string]any{"issueVersion": issue.Version})
	if second.ID == first.ID {
		t.Fatal("followup overwrote the first record")
	}
	resolved := activitySave(t, s, token, p, ProgressRecord{NodeID: &plan.Nodes[1].ID, IssueID: &issue.ID, RecordedAt: "2026-03-03T09:00:00+08:00", CurrentSituation: "补齐并重新提交", ActionResult: "附件已补齐，审批继续"}, map[string]any{"resolveIssue": true, "actualResolveDate": "2026-03-03", "issueVersion": issue.Version})
	data = activityGet(t, s, token, p)
	if len(data.Records) != 3 || data.Issues[0].Status != "已解决" || data.Issues[0].ResolutionRecordID != resolved.ID || *data.Issues[0].NodeID != plan.Nodes[0].ID {
		t.Fatalf("history or discovery node lost: %+v", data)
	}
	for _, record := range data.Records {
		if record.IssueID == nil || *record.IssueID != issue.ID {
			t.Fatal("records should reference the same issue")
		}
	}
	// Correcting the resolution record updates the issue's displayed result too.
	resolved.ActionResult = "财务确认附件完整，审批继续"
	activitySave(t, s, token, p, resolved, map[string]any{"issueVersion": data.Issues[0].Version})
	data = activityGet(t, s, token, p)
	if data.Issues[0].Resolution != resolved.ActionResult || data.Records[0].ActionResult != resolved.ActionResult {
		t.Fatal("resolution correction did not synchronize")
	}
	var audits []AuditEntry
	envelope(t, call(t, s, "GET", "/api/project/audits?projectId="+p.ID, token, nil), &audits)
	found := false
	for _, entry := range audits {
		if entry.ObjectType == "issue" && len(entry.Changes) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatal("issue audit must display its changed fields")
	}
	var nodeStatus string
	_ = s.db.QueryRow("SELECT status FROM plan_nodes WHERE id=?", plan.Nodes[0].ID).Scan(&nodeStatus)
	if nodeStatus != "进行中" {
		t.Fatal("progress or issue resolution must not complete a node")
	}
	summary, err := fetchProgress(s.db, p.ID)
	if err != nil || len(summary) == 0 || summary[0].CurrentSituation != "补齐并重新提交" {
		t.Fatal("latest progress differs")
	}
	// Backfilling an old ordinary update must not replace the latest summary.
	activitySave(t, s, token, p, ProgressRecord{RecordedAt: "2026-02-01T09:00:00+08:00", CurrentSituation: "补录旧进展"}, nil)
	latest, err := fetchProgress(s.db, p.ID)
	if err != nil || latest[0].ID != resolved.ID {
		t.Fatal("backfill replaced latest progress")
	}
}

func TestActivityValidationAndRollback(t *testing.T) {
	s, token, p, plan := activityFixture(t)
	other := createProjectForTest(t, s, token, "其他项目")
	record := ProgressRecord{NodeID: &plan.Nodes[0].ID, RecordedAt: "2026-03-01T09:00:00+08:00", CurrentSituation: "遇到问题"}
	first := activitySave(t, s, token, p, record, map[string]any{"newIssue": ProjectIssue{Description: "待确认问题"}})
	issue := activityGet(t, s, token, p).Issues[0]
	cases := []struct {
		name    string
		project Project
		body    map[string]any
		code    int
	}{
		{"foreign node", other, map[string]any{"record": record}, 400},
		{"foreign issue", other, map[string]any{"record": ProgressRecord{IssueID: first.IssueID, RecordedAt: record.RecordedAt, CurrentSituation: record.CurrentSituation}, "issueVersion": issue.Version}, 400},
		{"create and resolve", p, map[string]any{"record": record, "newIssue": ProjectIssue{Description: "不能同时解决"}, "resolveIssue": true}, 400},
		{"missing result", p, map[string]any{"record": ProgressRecord{IssueID: first.IssueID, RecordedAt: record.RecordedAt, CurrentSituation: record.CurrentSituation}, "resolveIssue": true, "actualResolveDate": "2026-03-02", "issueVersion": issue.Version}, 400},
		{"stale issue", p, map[string]any{"record": ProgressRecord{IssueID: first.IssueID, RecordedAt: record.RecordedAt, CurrentSituation: record.CurrentSituation}, "resolveIssue": true, "actualResolveDate": "2026-03-02", "issueVersion": 99}, 409},
		{"future date", p, map[string]any{"record": ProgressRecord{RecordedAt: time.Now().AddDate(0, 0, 1).Format("2006-01-02") + "T09:00:00+08:00", CurrentSituation: "未来"}}, 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := call(t, s, "POST", "/api/project/activity?projectId="+tc.project.ID, token, tc.body)
			if w.Code != tc.code {
				t.Fatalf("%d %s", w.Code, w.Body.String())
			}
		})
	}
	data := activityGet(t, s, token, p)
	if len(data.Records) != 1 || len(data.Issues) != 1 || data.Issues[0].Status == "已解决" {
		t.Fatal("failed transaction partially saved")
	}
	for _, method := range []string{"GET", "POST"} {
		if w := call(t, s, method, "/api/project/activity?projectId="+p.ID, "", nil); w.Code != 401 {
			t.Fatal("unauthenticated activity access")
		}
	}
	// Deleting the project cleans up issue and association data.
	w := call(t, s, "DELETE", fmt.Sprintf("/api/project?projectId=%s&version=%d", p.ID, p.Version), token, nil)
	if w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	var count int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM project_issues WHERE project_id=?", p.ID).Scan(&count)
	if count != 0 {
		t.Fatal("orphan issue after deletion")
	}
}
