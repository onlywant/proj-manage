package app

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/shopspring/decimal"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Each revision is immutable; monetary values remain exact decimal strings.
type DetailRecord struct {
	ID                  string `json:"id"`
	Kind                string `json:"kind"`
	TopicID             string `json:"topicId"`
	Name                string `json:"name"`
	Number              string `json:"number"`
	Category            string `json:"category"`
	Requirement         string `json:"requirement"`
	Progress            string `json:"progress"`
	ProgressPercent     string `json:"progressPercent"`
	Date                string `json:"date"`
	Deadline            string `json:"deadline"`
	Reference           string `json:"reference"`
	NationalBudget      string `json:"nationalBudget"`
	SelfBudget          string `json:"selfBudget"`
	MatchingBudget      string `json:"matchingBudget"`
	NationalActual      string `json:"nationalActual"`
	SelfActual          string `json:"selfActual"`
	MatchingActual      string `json:"matchingActual"`
	LegacyRequirementID int64  `json:"legacyRequirementId"`
	Version             int64  `json:"version"`
	UpdatedBy           string `json:"updatedBy"`
	UpdatedAt           string `json:"updatedAt"`
}

func (s *Server) installDetailSchema() error {
	_, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS detail_record_revisions (
 project_id TEXT NOT NULL,
 record_id TEXT NOT NULL, version INTEGER NOT NULL, kind TEXT NOT NULL,
 payload TEXT NOT NULL CHECK(json_valid(payload)), PRIMARY KEY(project_id,record_id,version));
 CREATE TRIGGER IF NOT EXISTS delete_detail_records AFTER DELETE ON projects BEGIN DELETE FROM detail_record_revisions WHERE project_id=OLD.project_id; END;`)
	return err
}

type detailQuerier interface {
	Query(string, ...any) (*sql.Rows, error)
}

func fetchDetailRecords(db detailQuerier, id string) ([]DetailRecord, error) {
	rows, err := db.Query(`SELECT payload FROM detail_record_revisions WHERE project_id=? ORDER BY version,record_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []DetailRecord{}
	for rows.Next() {
		var raw string
		var v DetailRecord
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, err
		}
		result = append(result, v)
	}
	return result, rows.Err()
}

var detailAmount = regexp.MustCompile(`^\d{1,15}(\.\d{1,6})?$`)

func validateDetailRecord(v DetailRecord) error {
	if v.Kind != "topic" && v.Kind != "funding" && v.Kind != "outcome" {
		return fmt.Errorf("记录类型无效")
	}
	if v.Kind == "topic" && strings.TrimSpace(v.Name) == "" {
		return fmt.Errorf("请填写课题名称")
	}
	if v.Kind == "outcome" && strings.TrimSpace(v.Requirement) == "" {
		return fmt.Errorf("请填写成果要求内容")
	}
	if !validDate(v.Date, false) || !validDate(v.Deadline, false) {
		return fmt.Errorf("日期格式须为 YYYY-MM-DD")
	}
	if v.Kind != "topic" && (v.Date == "" || v.Date > time.Now().Format("2006-01-02")) {
		return fmt.Errorf("请填写不晚于今天的数据截至日期")
	}
	for _, amount := range []string{v.NationalBudget, v.SelfBudget, v.MatchingBudget, v.NationalActual, v.SelfActual, v.MatchingActual} {
		if amount != "" && !detailAmount.MatchString(amount) {
			return fmt.Errorf("金额须为非负数，整数最多15位、小数最多6位；未知可留空")
		}
	}
	for _, text := range []string{v.Name, v.Number, v.Category, v.Requirement, v.Progress, v.Reference} {
		if len([]rune(text)) > 10000 {
			return fmt.Errorf("单项文字不能超过10000字")
		}
	}
	if v.ProgressPercent != "" {
		n, err := decimal.NewFromString(v.ProgressPercent)
		if err != nil || n.LessThan(decimal.Zero) || n.GreaterThan(decimal.NewFromInt(100)) || !n.Equal(n.Round(0)) {
			return fmt.Errorf("完成百分比须为0至100的整数")
		}
	}
	return nil
}

// Accept numeric percentages from older clients while keeping the stored JSON shape stable.
func decodeDetailRecordPayload(raw json.RawMessage) (DetailRecord, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return DetailRecord{}, err
	}
	if value, ok := fields["progressPercent"]; ok && len(value) > 0 && value[0] != '"' && string(value) != "null" {
		var number json.Number
		if err := json.Unmarshal(value, &number); err != nil {
			return DetailRecord{}, err
		}
		converted, err := json.Marshal(number.String())
		if err != nil {
			return DetailRecord{}, err
		}
		fields["progressPercent"] = converted
	}
	normalized, err := json.Marshal(fields)
	if err != nil {
		return DetailRecord{}, err
	}
	var record DetailRecord
	if err := json.Unmarshal(normalized, &record); err != nil {
		return DetailRecord{}, err
	}
	return record, nil
}

func (s *Server) saveDetailRecord(w http.ResponseWriter, r *http.Request) {
	u, ok := s.require(w, r)
	if !ok {
		return
	}
	var input struct {
		Version int64           `json:"version"`
		Record  json.RawMessage `json:"record"`
	}
	if decode(r, &input) != nil {
		badRequest(w, "记录内容无效")
		return
	}
	v, err := decodeDetailRecordPayload(input.Record)
	if err != nil {
		badRequest(w, "记录内容无效")
		return
	}
	if err := validateDetailRecord(v); err != nil {
		badRequest(w, err.Error())
		return
	}
	p, err := s.getProject(r.URL.Query().Get("projectName"), requestProjectDate(r))
	if err != nil {
		notFound(w, "项目不存在")
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		internal(w, err)
		return
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE projects SET version=version+1,updated_by=?,updated_at=? WHERE project_id=? AND version=?`, u.ID, nowRFC(), p.ID, input.Version)
	if err != nil {
		internal(w, err)
		return
	}
	n, _ := result.RowsAffected()
	if n != 1 {
		conflict(w, "项目已更新，请刷新后重试")
		return
	}
	var old *DetailRecord
	if v.ID != "" {
		var raw string
		err = tx.QueryRow(`SELECT payload FROM detail_record_revisions WHERE project_id=? AND record_id=? ORDER BY version DESC LIMIT 1`, p.ID, v.ID).Scan(&raw)
		if err != nil {
			notFound(w, "记录不存在")
			return
		}
		old = &DetailRecord{}
		if err = json.Unmarshal([]byte(raw), old); err != nil {
			internal(w, err)
			return
		}
		if old.Version != v.Version || old.Kind != v.Kind || old.TopicID != v.TopicID || old.LegacyRequirementID != v.LegacyRequirementID {
			conflict(w, "记录已更新或关联被修改，请刷新后重试")
			return
		}
	} else {
		b := make([]byte, 16)
		if _, err = rand.Read(b); err != nil {
			internal(w, err)
			return
		}
		v.ID = hex.EncodeToString(b)
		v.Version = 0
	}
	if v.TopicID != "" {
		var count int
		err = tx.QueryRow(`SELECT count(*) FROM detail_record_revisions WHERE project_id=? AND record_id=? AND kind='topic'`, p.ID, v.TopicID).Scan(&count)
		if err != nil {
			internal(w, err)
			return
		}
		if count == 0 {
			badRequest(w, "课题不属于当前项目")
			return
		}
	}
	if v.Kind == "outcome" && v.TopicID == "" && v.LegacyRequirementID == 0 {
		badRequest(w, "请选择本单位承担的课题")
		return
	}
	if v.LegacyRequirementID != 0 {
		var count int
		err = tx.QueryRow(`SELECT count(*) FROM project_requirements WHERE id=? AND project_name=? AND metric_code='outcome'`, v.LegacyRequirementID, p.ProjectName).Scan(&count)
		if err != nil {
			internal(w, err)
			return
		}
		if count == 0 {
			badRequest(w, "成果要求不属于当前项目")
			return
		}
		if old == nil {
			err = tx.QueryRow(`SELECT count(*) FROM detail_record_revisions WHERE project_id=? AND json_extract(payload,'$.legacyRequirementId')=?`, p.ID, v.LegacyRequirementID).Scan(&count)
			if err != nil {
				internal(w, err)
				return
			}
			if count > 0 {
				conflict(w, "该要求已有进度，请刷新后编辑")
				return
			}
		}
	}
	v.Version++
	v.UpdatedBy = u.ID
	v.UpdatedAt = nowRFC()
	_, err = tx.Exec(`INSERT INTO detail_record_revisions(project_id,record_id,version,kind,payload) VALUES(?,?,?,?,?)`, p.ID, v.ID, v.Version, v.Kind, jsonString(v))
	if err == nil {
		err = insertAudit(tx, p.ProjectName, "detail_"+v.Kind, v.ID, "save", u.ID, old, v, p.SuccessDate)
	}
	if err == nil && (v.Kind == "funding" || v.Kind == "topic") {
		var records []DetailRecord
		records, err = fetchDetailRecords(tx, p.ID)
		if err == nil {
			next := p
			syncTopicFundingProject(&next, records, time.Now().Format("2006-01-02"))
			_, err = tx.Exec(`UPDATE projects SET company_national_funding=?,company_self_funding=?,company_matching_funding=?,company_total_funding=? WHERE project_id=?`, next.CompanyNationalFunding, next.CompanySelfFunding, next.CompanyMatchingFunding, next.CompanyTotalFunding, p.ID)
			if err == nil {
				err = insertAudit(tx, p.ProjectName, "project", p.ID, "funding_rollup", u.ID, p, next, p.SuccessDate)
			}
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		internal(w, err)
		return
	}
	jsonOut(w, 200, v)
}
