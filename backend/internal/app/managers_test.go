package app

import (
	"strings"
	"testing"
)

func TestManagerAccountIsDistinctFromOwner(t *testing.T) {
	s := newTestServer(t)
	token := loginToken(t, s, "liujingwen", "liujingwen")
	w := call(t, s, "GET", "/api/project-managers", token, nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), "password") {
		t.Fatalf("directory: %s", w.Body.String())
	}
	p := Project{ProjectName: "管理人测试", SuccessDate: "2026-10-08", ProjectYear: 2026, ManagerID: "liujingwen", Owner: "公司负责人"}
	w = call(t, s, "POST", "/api/projects", token, p)
	if w.Code != 201 {
		t.Fatal(w.Body.String())
	}
	envelope(t, w, &p)
	stored, err := s.getProject(p.ProjectName, p.SuccessDate)
	if err != nil || stored.ManagerID != "u-liujingwen" || stored.Owner != "公司负责人" {
		t.Fatal(stored, err)
	}
	if _, err = s.db.Exec("UPDATE users SET status='停用' WHERE username='liujingwen'"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.resolveManager("liujingwen"); err == nil {
		t.Fatal("disabled account accepted")
	}
	if _, err = s.resolveManager("not-an-account"); err == nil {
		t.Fatal("unknown account accepted")
	}
}
