package app

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"unicode"
)

const currentSchemaVersion = 100

func columnName(name string) string {
	if name == "ID" {
		return "project_id"
	}
	if name == "ManagerID" {
		return "manager_id"
	}
	if name == "WBS" {
		return "wbs"
	}
	var b strings.Builder
	for i, c := range name {
		if unicode.IsUpper(c) && i > 0 {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(c))
	}
	return b.String()
}

var projectFields, projectColumnNames = projectStorageFields()
var projectColumns = strings.Join(projectColumnNames, ",")

func projectStorageFields() ([]int, []string) {
	t := reflect.TypeOf(Project{})
	idx := []int{}
	names := []string{}
	for i := 0; i < t.NumField(); i++ {
		if t.Field(i).Name == "Tags" {
			continue
		}
		idx = append(idx, i)
		names = append(names, columnName(t.Field(i).Name))
	}
	return idx, names
}

type schemaDatabase interface {
	businessReader
	projectExecer
}

func (s *Server) init() error {
	ctx := context.Background()
	conn, e := s.db.Conn(ctx)
	if e != nil {
		return e
	}
	defer conn.Close()
	if _, e = conn.ExecContext(ctx, "PRAGMA busy_timeout=5000;PRAGMA journal_mode=WAL"); e != nil {
		return e
	}
	var version int
	if e = conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); e != nil {
		return e
	}
	if version > currentSchemaVersion {
		return fmt.Errorf("数据库版本%d高于当前程序支持的版本%d", version, currentSchemaVersion)
	}
	if version < currentSchemaVersion {
		if _, e = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); e != nil {
			return e
		}
	}
	defer conn.ExecContext(ctx, "PRAGMA foreign_keys=ON")
	tx, e := conn.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if version < currentSchemaVersion {
		rows, err := tx.Query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name NOT IN ('users','config')")
		if err != nil {
			return err
		}
		names := []string{}
		for rows.Next() {
			var name string
			if err = rows.Scan(&name); err != nil {
				rows.Close()
				return err
			}
			names = append(names, name)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
		for _, name := range names {
			if _, e = tx.Exec("DROP TABLE \"" + strings.ReplaceAll(name, "\"", "\"\"") + "\""); e != nil {
				return e
			}
		}
		if _, e = tx.Exec("DELETE FROM config"); e != nil && !strings.Contains(e.Error(), "no such table") {
			return e
		}
	}
	defs := []string{}
	t := reflect.TypeOf(Project{})
	for j, i := range projectFields {
		kind := t.Field(i).Type.Kind()
		def := "TEXT NOT NULL DEFAULT ''"
		if kind == reflect.Int || kind == reflect.Int64 {
			def = "INTEGER NOT NULL DEFAULT 0"
		}
		if projectColumnNames[j] == "project_id" {
			def = "TEXT PRIMARY KEY"
		}
		if projectColumnNames[j] == "project_name" {
			def = "TEXT NOT NULL UNIQUE"
		}
		defs = append(defs, projectColumnNames[j]+" "+def)
	}
	schema := "CREATE TABLE IF NOT EXISTS projects(" + strings.Join(defs, ",") + ");" + currentSchema
	if _, e = tx.Exec(schema); e != nil {
		return e
	}
	if e = installModuleSchema(tx); e != nil {
		return e
	}
	if e = installActivitySchema(tx); e != nil {
		return e
	}
	if e = installWorkflowSchema(tx); e != nil {
		return e
	}
	// Install this additive change without entering the version-based rebuild.
	if e = installApprovalRecordsSchema(tx); e != nil {
		return e
	}
	if e = seedSystemData(tx); e != nil {
		return e
	}
	if e = autoInitializeAcceptedProjects(tx); e != nil {
		return e
	}
	if _, e = tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", currentSchemaVersion)); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	return nil
}

const currentSchema = `
CREATE TABLE IF NOT EXISTS users(id TEXT PRIMARY KEY,username TEXT UNIQUE NOT NULL,password TEXT NOT NULL,name TEXT NOT NULL,role TEXT NOT NULL CHECK(role IN ('admin','user')),status TEXT NOT NULL CHECK(status IN ('启用','停用')));
CREATE TABLE IF NOT EXISTS config(id INTEGER PRIMARY KEY CHECK(id=1),payload TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS audit_logs(id INTEGER PRIMARY KEY AUTOINCREMENT,project_id TEXT NOT NULL DEFAULT '',project_name TEXT NOT NULL DEFAULT '',object_type TEXT NOT NULL,record_key TEXT NOT NULL,action TEXT NOT NULL,operator TEXT NOT NULL,operated_at TEXT NOT NULL,before_json TEXT,after_json TEXT);
CREATE INDEX IF NOT EXISTS idx_audit_project ON audit_logs(project_id,id);
CREATE TABLE IF NOT EXISTS project_status_history(id INTEGER PRIMARY KEY AUTOINCREMENT,project_id TEXT NOT NULL REFERENCES projects(project_id) ON DELETE CASCADE,status TEXT NOT NULL,effective_date TEXT NOT NULL,reason TEXT NOT NULL DEFAULT '',operator TEXT NOT NULL,recorded_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS tags(id INTEGER PRIMARY KEY AUTOINCREMENT,name TEXT NOT NULL UNIQUE);
CREATE TABLE IF NOT EXISTS project_tags(project_id TEXT NOT NULL REFERENCES projects(project_id) ON DELETE CASCADE,tag_id INTEGER NOT NULL REFERENCES tags(id),PRIMARY KEY(project_id,tag_id));
CREATE TABLE IF NOT EXISTS project_plans(id INTEGER PRIMARY KEY AUTOINCREMENT,project_id TEXT NOT NULL UNIQUE REFERENCES projects(project_id) ON DELETE CASCADE,template_name TEXT NOT NULL DEFAULT '标准项目流程',created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS plan_nodes(id INTEGER PRIMARY KEY AUTOINCREMENT,plan_id INTEGER NOT NULL REFERENCES project_plans(id) ON DELETE CASCADE,phase TEXT NOT NULL DEFAULT '',name TEXT NOT NULL,sort_order INTEGER NOT NULL,planned_end_date TEXT NOT NULL DEFAULT '',actual_start_date TEXT NOT NULL DEFAULT '',actual_end_date TEXT NOT NULL DEFAULT '',status TEXT NOT NULL DEFAULT '未开始',completion_result TEXT NOT NULL DEFAULT '',completion_evidence TEXT NOT NULL DEFAULT '',blocked_reason TEXT NOT NULL DEFAULT '',cancelled_reason TEXT NOT NULL DEFAULT '',created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1);
CREATE TABLE IF NOT EXISTS plan_actions(id INTEGER PRIMARY KEY AUTOINCREMENT,node_id INTEGER NOT NULL REFERENCES plan_nodes(id) ON DELETE CASCADE,name TEXT NOT NULL,planned_end_date TEXT NOT NULL DEFAULT '',actual_end_date TEXT NOT NULL DEFAULT '',status TEXT NOT NULL DEFAULT '未完成',result TEXT NOT NULL DEFAULT '',next_plan TEXT NOT NULL DEFAULT '',reference TEXT NOT NULL DEFAULT '',created_by TEXT NOT NULL,created_at TEXT NOT NULL,updated_by TEXT NOT NULL,updated_at TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1);
`
