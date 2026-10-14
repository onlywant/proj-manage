package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Seed a pre-standardization plan to retain regression coverage for existing data.
// New project creation is exercised separately by standard_workflow_test.go.
func legacyPlanFixture(t *testing.T, s *Server, bearer string, in createPlanInput) *httptest.ResponseRecorder {
	t.Helper()
	if _, err := s.db.Exec("DELETE FROM project_plans WHERE project_id=?", in.ProjectID); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(in)
	r := httptest.NewRequest("POST", "/api/project/plan", bytes.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+bearer)
	w := httptest.NewRecorder()
	s.requireProjectPlan(func(wr http.ResponseWriter, req *http.Request) { s.createProjectPlanWithReplacement(wr, req, false) })(w, r)
	return w
}
