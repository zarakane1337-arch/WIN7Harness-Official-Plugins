package plugin

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// ReviewSchemaVersion 是审核记录 registry/reviews/<id>/<version>.json 的结构版本。
	ReviewSchemaVersion = 1
	// MaxReviewBytes 防止解析超大审核记录。
	MaxReviewBytes int64 = 64 << 10
)

// 审核决定（审核记录 decision 字段）。
const (
	ReviewDecisionApproved = "approved"
	ReviewDecisionRejected = "rejected"
)

// 审核检查结果取值（审核记录 checks 各固定键）。
const (
	ReviewCheckPass = "pass"
	ReviewCheckFail = "fail"
)

// ReviewRecord 是社区插件审核记录（registry/reviews/<id>/<version>.json）。
//
// 审核记录与插件包、官方索引位于同一仓库、同一信任根：维护者审核通过后写入本记录，
// 发布时 registryadmin add -review 复核记录与 ZIP 一致，再由官方索引私钥统一签名。
// 记录绑定精确工件（ZIP sha256、author_pubkey、version），防止审核后换包。
type ReviewRecord struct {
	SchemaVersion int          `json:"schema_version"`
	ID            string       `json:"id"`
	Version       string       `json:"version"`
	SHA256        string       `json:"sha256"`
	AuthorPubkey  string       `json:"author_pubkey"`
	Decision      string       `json:"decision"`
	Yanked        bool         `json:"yanked,omitempty"`
	Checks        ReviewChecks `json:"checks"`
	Notes         string       `json:"notes,omitempty"`
	Reviewers     []string     `json:"reviewers"`
	ReviewedAt    string       `json:"reviewed_at"`
}

// ReviewChecks 是六项固定检查结果：
// zip_safety / manifest / author_signature 为机器检查，permissions 为机器+人工，
// behavior_security / win7_compat 为人工证据（win7_compat 为人工实测声明）。
// 每个键的取值只能是 pass 或 fail。
type ReviewChecks struct {
	ZipSafety        string `json:"zip_safety"`
	Manifest         string `json:"manifest"`
	AuthorSignature  string `json:"author_signature"`
	Permissions      string `json:"permissions"`
	BehaviorSecurity string `json:"behavior_security"`
	Win7Compat       string `json:"win7_compat"`
}

// ParseReview 严格解析审核记录并校验字段格式。
// 拒绝未知字段、尾随内容与类型错误；sha256 规范化为小写。
func ParseReview(data []byte) (*ReviewRecord, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("审核记录为空")
	}
	if int64(len(data)) > MaxReviewBytes {
		return nil, fmt.Errorf("审核记录超过 %d 字节", MaxReviewBytes)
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
		return nil, fmt.Errorf("审核记录 version：%w", err)
	}
	if strings.ContainsAny(rec.Version, `/\`) || strings.Contains(rec.Version, "..") {
		return nil, fmt.Errorf("审核记录 version 含路径字符：%q", rec.Version)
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
		return nil, fmt.Errorf("审核记录 author_pubkey 必须是 base64 的 %d 字节 Ed25519 公钥", ed25519.PublicKeySize)
	}
	rec.Decision = strings.ToLower(strings.TrimSpace(rec.Decision))
	if rec.Decision != ReviewDecisionApproved && rec.Decision != ReviewDecisionRejected {
		return nil, fmt.Errorf("审核记录 decision 必须是 %s 或 %s：%q", ReviewDecisionApproved, ReviewDecisionRejected, rec.Decision)
	}
	if err := rec.Checks.validate(); err != nil {
		return nil, err
	}
	if rec.Decision == ReviewDecisionApproved && !rec.Checks.allPass() {
		return nil, fmt.Errorf("审核记录 decision=approved 但 checks 存在非 %s 项", ReviewCheckPass)
	}
	if len(rec.Reviewers) == 0 {
		return nil, fmt.Errorf("审核记录 reviewers 至少需要 1 人")
	}
	for i, r := range rec.Reviewers {
		r = strings.TrimSpace(r)
		if r == "" || utf8.RuneCountInString(r) > 64 || strings.ContainsAny(r, "\x00\r\n") {
			return nil, fmt.Errorf("审核记录 reviewers[%d] 不合法：%q", i, rec.Reviewers[i])
		}
		rec.Reviewers[i] = r
	}
	rec.ReviewedAt = strings.TrimSpace(rec.ReviewedAt)
	if _, err := time.Parse(time.RFC3339, rec.ReviewedAt); err != nil {
		return nil, fmt.Errorf("审核记录 reviewed_at 必须是 RFC3339 时间：%q", rec.ReviewedAt)
	}
	if rec.Notes != "" && (utf8.RuneCountInString(rec.Notes) > 2000 || strings.ContainsRune(rec.Notes, 0)) {
		return nil, fmt.Errorf("审核记录 notes 不合法（不超过 2000 字符且不含 NUL）")
	}
	return &rec, nil
}

// ReadReviewFile 读取审核记录文件，读取时就按 MaxReviewBytes 限长，
// 避免超大记录在解析前被整份读入内存。文件不存在时返回的错误满足 errors.Is(err, os.ErrNotExist)。
func ReadReviewFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxReviewBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > MaxReviewBytes {
		return nil, fmt.Errorf("审核记录超过 %d 字节", MaxReviewBytes)
	}
	return data, nil
}

// validate 校验六个固定检查键都存在且取值合法，并把取值规范化为小写。
func (c *ReviewChecks) validate() error {
	items := []struct {
		key string
		val *string
	}{
		{"zip_safety", &c.ZipSafety},
		{"manifest", &c.Manifest},
		{"author_signature", &c.AuthorSignature},
		{"permissions", &c.Permissions},
		{"behavior_security", &c.BehaviorSecurity},
		{"win7_compat", &c.Win7Compat},
	}
	for _, it := range items {
		v := strings.ToLower(strings.TrimSpace(*it.val))
		if v != ReviewCheckPass && v != ReviewCheckFail {
			return fmt.Errorf("审核记录 checks.%s 必须是 %s 或 %s：%q", it.key, ReviewCheckPass, ReviewCheckFail, *it.val)
		}
		*it.val = v
	}
	return nil
}

// allPass 判断六项检查是否全部为 pass。
func (c ReviewChecks) allPass() bool {
	return c.ZipSafety == ReviewCheckPass &&
		c.Manifest == ReviewCheckPass &&
		c.AuthorSignature == ReviewCheckPass &&
		c.Permissions == ReviewCheckPass &&
		c.BehaviorSecurity == ReviewCheckPass &&
		c.Win7Compat == ReviewCheckPass
}
