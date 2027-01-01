package plugin

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseReview(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	valid := fmt.Sprintf(`{
  "schema_version": 1,
  "id": "demo-plugin",
  "version": "1.0.0",
  "sha256": %q,
  "author_pubkey": %q,
  "decision": "approved",
  "yanked": false,
  "checks": {
    "zip_safety": "pass",
    "manifest": "pass",
    "author_signature": "pass",
    "permissions": "pass",
    "behavior_security": "pass",
    "win7_compat": "pass"
  },
  "notes": "ok",
  "reviewers": ["alice"],
  "reviewed_at": "2026-12-22T00:00:00Z"
}`, strings.Repeat("A", 64), pubB64)

	rec, err := ParseReview([]byte(valid))
	if err != nil {
		t.Fatalf("valid review: %v", err)
	}
	if rec.ID != "demo-plugin" || rec.Version != "1.0.0" || rec.Decision != ReviewDecisionApproved {
		t.Fatalf("rec=%+v", rec)
	}
	if rec.SHA256 != strings.Repeat("a", 64) {
		t.Fatalf("sha256 未规范化为小写：%s", rec.SHA256)
	}
	if rec.Checks.ZipSafety != ReviewCheckPass || rec.Checks.Win7Compat != ReviewCheckPass {
		t.Fatalf("checks=%+v", rec.Checks)
	}
	if rec.Yanked || len(rec.Reviewers) != 1 || rec.Reviewers[0] != "alice" {
		t.Fatalf("rec=%+v", rec)
	}

	// rejected 记录是合法的留档记录，允许存在 fail 项。
	rejected := strings.Replace(valid, `"decision": "approved"`, `"decision": "rejected"`, 1)
	rejected = strings.Replace(rejected, `"behavior_security": "pass"`, `"behavior_security": "fail"`, 1)
	rec, err = ParseReview([]byte(rejected))
	if err != nil || rec.Decision != ReviewDecisionRejected || rec.Checks.BehaviorSecurity != ReviewCheckFail {
		t.Fatalf("rejected review: rec=%+v err=%v", rec, err)
	}

	// yanked 与省略可选字段（yanked/notes）都应可解析。
	withoutOptional := strings.Replace(valid, `  "yanked": false,`+"\n", "", 1)
	withoutOptional = strings.Replace(withoutOptional, `  "notes": "ok",`+"\n", "", 1)
	rec, err = ParseReview([]byte(withoutOptional))
	if err != nil || rec.Yanked || rec.Notes != "" {
		t.Fatalf("optional fields: rec=%+v err=%v", rec, err)
	}
	yanked := strings.Replace(valid, `"yanked": false`, `"yanked": true`, 1)
	rec, err = ParseReview([]byte(yanked))
	if err != nil || !rec.Yanked {
		t.Fatalf("yanked review: rec=%+v err=%v", rec, err)
	}

	bad := []struct {
		name string
		json string
	}{
		{"empty", ``},
		{"unknown-field", strings.Replace(valid, `"notes": "ok",`, `"notes": "ok", "extra": 1,`, 1)},
		{"unknown-check-key", strings.Replace(valid, `"win7_compat": "pass"`, `"win7_compat": "pass", "extra_check": "pass"`, 1)},
		{"bad-check-value", strings.Replace(valid, `"win7_compat": "pass"`, `"win7_compat": "n/a"`, 1)},
		{"approved-with-fail", strings.Replace(valid, `"behavior_security": "pass"`, `"behavior_security": "fail"`, 1)},
		{"bad-decision", strings.Replace(valid, `"decision": "approved"`, `"decision": "maybe"`, 1)},
		{"bad-sha-short", strings.Replace(valid, strings.Repeat("A", 64), "xyz", 1)},
		{"bad-sha-hex", strings.Replace(valid, strings.Repeat("A", 64), strings.Repeat("z", 64), 1)},
		{"bad-pubkey", strings.Replace(valid, pubB64, "bm90LWEta2V5", 1)},
		{"bad-time", strings.Replace(valid, "2026-12-22T00:00:00Z", "yesterday", 1)},
		{"bad-id", strings.Replace(valid, `"id": "demo-plugin"`, `"id": "Demo.Plugin"`, 1)},
		{"bad-version", strings.Replace(valid, `"version": "1.0.0"`, `"version": "latest"`, 1)},
		{"path-version", strings.Replace(valid, `"version": "1.0.0"`, `"version": "1.0.0-../../x"`, 1)},
		{"missing-schema", strings.Replace(valid, `"schema_version": 1,`+"\n", "", 1)},
		{"bad-schema", strings.Replace(valid, `"schema_version": 1`, `"schema_version": 2`, 1)},
		{"no-reviewers", strings.Replace(valid, `"reviewers": ["alice"]`, `"reviewers": []`, 1)},
		{"blank-reviewer", strings.Replace(valid, `"reviewers": ["alice"]`, `"reviewers": ["  "]`, 1)},
		{"trailing", valid + `{}`},
		{"not-object", `[]`},
	}
	for _, tc := range bad {
		if _, err := ParseReview([]byte(tc.json)); err == nil {
			t.Errorf("%s: 应解析失败", tc.name)
		}
	}

	// 缺键用例必须是合法 JSON，确保命中 checks 校验而不是 JSON 语法错误。
	missingKey := strings.Replace(valid,
		"    \"behavior_security\": \"pass\",\n    \"win7_compat\": \"pass\"\n",
		"    \"behavior_security\": \"pass\"\n", 1)
	if !json.Valid([]byte(missingKey)) {
		t.Fatalf("missingKey 夹具应为合法 JSON：%s", missingKey)
	}
	if _, err := ParseReview([]byte(missingKey)); err == nil || !strings.Contains(err.Error(), "checks.win7_compat") {
		t.Fatalf("缺少 checks.win7_compat 应命中校验错误：%v", err)
	}
}

func TestReadReviewFile(t *testing.T) {
	dir := t.TempDir()
	small := filepath.Join(dir, "small.json")
	if err := os.WriteFile(small, []byte(`{"schema_version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := ReadReviewFile(small)
	if err != nil || string(raw) != `{"schema_version":1}` {
		t.Fatalf("ReadReviewFile small: raw=%q err=%v", raw, err)
	}
	if _, err := ReadReviewFile(filepath.Join(dir, "missing.json")); !os.IsNotExist(err) {
		t.Fatalf("缺失文件应返回 os.ErrNotExist：%v", err)
	}
	big := filepath.Join(dir, "big.json")
	if err := os.WriteFile(big, []byte(strings.Repeat(" ", int(MaxReviewBytes)+1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReviewFile(big); err == nil || !strings.Contains(err.Error(), "超过") {
		t.Fatalf("超大审核记录应被拒绝：%v", err)
	}
}
