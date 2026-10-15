package app

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func nowRFC() string                          { return time.Now().UTC().Format(time.RFC3339Nano) }
func todayBusiness() string                   { return time.Now().In(exportZone).Format("2006-01-02") }
func recordID(r *http.Request) (int64, error) { return strconv.ParseInt(r.PathValue("id"), 10, 64) }
func changed(r sql.Result) bool               { n, e := r.RowsAffected(); return e == nil && n > 0 }
func writeConstraint(w http.ResponseWriter, e error) {
	msg := e.Error()
	if strings.Contains(msg, "FOREIGN KEY") {
		badRequest(w, "关联的项目、节点或记录不存在")
		return
	}
	if strings.Contains(msg, "CHECK constraint") {
		badRequest(w, "字段值不符合约束")
		return
	}
	if strings.Contains(msg, "UNIQUE") {
		conflict(w, "记录已存在")
		return
	}
	internal(w, e)
}
