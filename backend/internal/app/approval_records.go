package app

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
)

func installApprovalRecordsSchema(db schemaDatabase) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS node_approval_records (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id TEXT NOT NULL REFERENCES projects(project_id) ON DELETE CASCADE,
	node_id INTEGER REFERENCES plan_nodes(id) ON DELETE SET NULL,
	node_name TEXT NOT NULL,
	approval_date TEXT NOT NULL,
	platform TEXT NOT NULL CHECK (platform IN ('芯+', '业务协同平台', '经法')),
	approval_number TEXT NOT NULL,
	subject TEXT NOT NULL,
	submitter TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_node_approvals_project_date ON node_approval_records(project_id, approval_date DESC, id DESC);
CREATE INDEX IF NOT EXISTS idx_node_approvals_node ON node_approval_records(node_id);
`)
	return err
}

type approvalRecord struct {
	ID             int64  `json:"id"`
	NodeID         *int64 `json:"nodeId"`
	NodeName       string `json:"nodeName"`
	ApprovalDate   string `json:"approvalDate"`
	Platform       string `json:"platform"`
	ApprovalNumber string `json:"approvalNumber"`
	Subject        string `json:"subject"`
	Submitter      string `json:"submitter"`
	Version        int64  `json:"version"`
}

const approvalRecordColumns = "id,node_id,node_name,approval_date,platform,approval_number,subject,submitter,version"

func scanApprovalRecord(row scanner) (approvalRecord, error) {
	var record approvalRecord
	err := row.Scan(&record.ID, &record.NodeID, &record.NodeName, &record.ApprovalDate, &record.Platform, &record.ApprovalNumber, &record.Subject, &record.Submitter, &record.Version)
	return record, err
}

func (s *Server) listApprovalRecords(w http.ResponseWriter, r *http.Request) {
	projectID := r.URL.Query().Get("projectId")
	rows, err := s.db.QueryContext(r.Context(), "SELECT "+approvalRecordColumns+" FROM node_approval_records WHERE project_id=? ORDER BY approval_date DESC,id DESC", projectID)
	if err != nil {
		internal(w, err)
		return
	}
	defer rows.Close()
	records := []approvalRecord{}
	for rows.Next() {
		record, err := scanApprovalRecord(rows)
		if err != nil {
			internal(w, err)
			return
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, http.StatusOK, records)
}

func (s *Server) createApprovalRecord(w http.ResponseWriter, r *http.Request) {
	s.saveApprovalRecord(w, r, 0)
}

func (s *Server) updateApprovalRecord(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		notFound(w, "审批记录不存在")
		return
	}
	s.saveApprovalRecord(w, r, id)
}

func (s *Server) saveApprovalRecord(w http.ResponseWriter, r *http.Request, id int64) {
	var in struct {
		approvalRecord
		ProjectID string `json:"projectId"`
	}
	if err := decode(r, &in); err != nil {
		badRequest(w, "审批记录格式有误")
		return
	}
	in.ApprovalNumber = strings.TrimSpace(in.ApprovalNumber)
	in.Subject = strings.TrimSpace(in.Subject)
	in.Submitter = strings.TrimSpace(in.Submitter)
	if in.ProjectID == "" || in.NodeID == nil || *in.NodeID <= 0 {
		badRequest(w, "请选择项目节点")
		return
	}
	if !validDate(in.ApprovalDate, true) {
		badRequest(w, "请填写有效的审批时间")
		return
	}
	switch in.Platform {
	case "芯+", "业务协同平台", "经法":
	default:
		badRequest(w, "请选择审批平台")
		return
	}
	if in.ApprovalNumber == "" || in.Subject == "" || in.Submitter == "" {
		badRequest(w, "请填写审批单号、审批事项和提流程部门及人员")
		return
	}
	const targetNode = " FROM plan_nodes AS n JOIN project_plans AS p ON p.id=n.plan_id WHERE n.id=? AND p.project_id=?"
	var row *sql.Row
	status := http.StatusCreated
	if id == 0 {
		row = s.db.QueryRowContext(r.Context(), `
INSERT INTO node_approval_records(project_id,node_id,node_name,approval_date,platform,approval_number,subject,submitter)
SELECT p.project_id,n.id,n.name,?,?,?,?,?`+targetNode+" RETURNING "+approvalRecordColumns,
			in.ApprovalDate, in.Platform, in.ApprovalNumber, in.Subject, in.Submitter, *in.NodeID, in.ProjectID)
	} else {
		status = http.StatusOK
		row = s.db.QueryRowContext(r.Context(), `
WITH target AS (SELECT n.id,n.name`+targetNode+`)
UPDATE node_approval_records SET node_id=(SELECT id FROM target),node_name=(SELECT name FROM target),
	approval_date=?,platform=?,approval_number=?,subject=?,submitter=?,version=version+1
WHERE id=? AND project_id=? AND version=? AND (node_id=? OR node_id IS NULL)
	AND EXISTS (SELECT 1 FROM target)
RETURNING `+approvalRecordColumns,
			*in.NodeID, in.ProjectID, in.ApprovalDate, in.Platform, in.ApprovalNumber, in.Subject, in.Submitter,
			id, in.ProjectID, in.Version, *in.NodeID)
	}
	record, err := scanApprovalRecord(row)
	if err == sql.ErrNoRows {
		if id == 0 {
			notFound(w, "当前项目节点不存在")
		} else {
			conflict(w, "审批记录或所属节点已变更，请刷新后重试")
		}
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, status, record)
}
