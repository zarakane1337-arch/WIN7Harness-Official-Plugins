package plugin

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// ReviewSchemaVersion 是社区审核记录 reviews/<id>/<version>.json 的结构版本。
const ReviewSchemaVersion = 1

// 审核决定（review 记录的 decision 字段）。
const (
	ReviewDecisionApproved = "approved"
	ReviewDecisionRejected = "rejected"
)

// ReviewRecord 是社区审核记录（reviews/<id>/<version>.json）。
// 记录绑定精确工件：ZIP sha256、author_pubkey 与 version；
// 发布时复核当前 ZIP 哈希与记录一致，防止审核后换包。
type ReviewRecord struct {
	SchemaVersion int          `json:"schema_version"`
	ID            string       `json:"id"`
	Version       string       `json:"version"`
	SHA256        string       `json:"sha256"`
	AuthorPubkey  string       `json:"author_pubkey"`
	Decision      string       `json:"decision"`
	Yanked        bool         `json:"yanked"`
	Checks        ReviewChecks `json:"checks"`
	Notes         string       `json:"notes,omitempty"`
	Reviewers     []string     `json:"reviewers,omitempty"`
	ReviewedAt    string       `json:"reviewed_at"`
}

// ReviewChecks 是审核检查结果。证据来源见 docs/market-split-design.md：
// zip_safety / manifest / author_signature 为机器检查，permissions 为机器+人工，
// behavior_security / win7_compat 为人工证据（win7_compat 为人工实测声明）。
type ReviewChecks struct {
	ZipSafety        string `json:"zip_safety,omitempty"`
	Manifest         string `json:"manifest,omitempty"`
	AuthorSignature  string `json:"author_signature,omitempty"`
	Permissions      string `json:"permissions,omitempty"`
	BehaviorSecurity string `json:"behavior_security,omitempty"`
	Win7Compat       string `json:"win7_compat,omitempty"`
}

// ParseReview 严格解析审核记录并校验字段格式。
func ParseReview(data []byte) (*ReviewRecord, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("审核记录为空")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var rec ReviewRecord
	if err := dec.Decode(&rec); err != nil {
		return nil, fmt.Errorf("审核记录解析失败：%w", err)
	}
	var extra interface{}
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("审核记录存在多余内容")
	}
	if rec.SchemaVersion != ReviewSchemaVersion {
		return nil, fmt.Errorf("审核记录 schema_version=%d 不受支持（期望 %d）", rec.SchemaVersion, ReviewSchemaVersion)
	}
	rec.ID = strings.TrimSpace(rec.ID)
	if !idPattern.MatchString(rec.ID) {
		return nil, fmt.Errorf("审核记录 id 不合法：%q", rec.ID)
	}
	rec.Version = strings.TrimSpace(rec.Version)
	if _, err := parseSemver(rec.Version); err != nil {
		return nil, fmt.Errorf("审核记录 version 不合法：%q", rec.Version)
	}
	rec.SHA256 = strings.ToLower(strings.TrimSpace(rec.SHA256))
	if len(rec.SHA256) != 64 {
		return nil, fmt.Errorf("审核记录 sha256 长度不对")
	}
	if _, err := hex.DecodeString(rec.SHA256); err != nil {
		return nil, fmt.Errorf("审核记录 sha256 不是十六进制")
	}
	rec.AuthorPubkey = strings.TrimSpace(rec.AuthorPubkey)
	if raw, err := base64.StdEncoding.DecodeString(rec.AuthorPubkey); err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("审核记录 author_pubkey 必须是 base64 的 32 字节 Ed25519 公钥")
	}
	rec.Decision = strings.ToLower(strings.TrimSpace(rec.Decision))
	if rec.Decision != ReviewDecisionApproved && rec.Decision != ReviewDecisionRejected {
		return nil, fmt.Errorf("审核记录 decision 必须是 %s 或 %s：%q", ReviewDecisionApproved, ReviewDecisionRejected, rec.Decision)
	}
	rec.ReviewedAt = strings.TrimSpace(rec.ReviewedAt)
	if _, err := time.Parse(time.RFC3339, rec.ReviewedAt); err != nil {
		return nil, fmt.Errorf("审核记录 reviewed_at 必须是 RFC3339 时间：%q", rec.ReviewedAt)
	}
	return &rec, nil
}

// SamePubkey 判断两个 base64 Ed25519 公钥是否相同（忽略首尾空白）。
func SamePubkey(a, b string) bool {
	ra, errA := base64.StdEncoding.DecodeString(strings.TrimSpace(a))
	rb, errB := base64.StdEncoding.DecodeString(strings.TrimSpace(b))
	return errA == nil && errB == nil && bytes.Equal(ra, rb)
}
