package plugin

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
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
	if rec.Checks.ZipSafety != "pass" || rec.Checks.Win7Compat != "pass" {
		t.Fatalf("checks=%+v", rec.Checks)
	}

	bad := []struct {
		name string
		json string
	}{
		{"unknown-field", strings.Replace(valid, `"notes": "ok",`, `"notes": "ok", "extra": 1,`, 1)},
		{"bad-decision", strings.Replace(valid, `"decision": "approved"`, `"decision": "maybe"`, 1)},
		{"bad-sha", strings.Replace(valid, strings.Repeat("A", 64), "xyz", 1)},
		{"bad-pubkey", strings.Replace(valid, pubB64, "bm90LWEta2V5", 1)},
		{"bad-time", strings.Replace(valid, "2026-12-22T00:00:00Z", "yesterday", 1)},
		{"bad-id", strings.Replace(valid, `"id": "demo-plugin"`, `"id": "Demo.Plugin"`, 1)},
		{"bad-version", strings.Replace(valid, `"version": "1.0.0"`, `"version": "latest"`, 1)},
		{"missing-schema", strings.Replace(valid, `"schema_version": 1,`, "", 1)},
		{"trailing", valid + `{}`},
	}
	for _, tc := range bad {
		if _, err := ParseReview([]byte(tc.json)); err == nil {
			t.Errorf("%s: 应解析失败", tc.name)
		}
	}

	// 拒绝决定是合法的留档记录。
	rejected := strings.Replace(valid, `"decision": "approved"`, `"decision": "rejected"`, 1)
	rec, err = ParseReview([]byte(rejected))
	if err != nil || rec.Decision != ReviewDecisionRejected {
		t.Fatalf("rejected review: rec=%+v err=%v", rec, err)
	}
}

func TestSamePubkey(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := base64.StdEncoding.EncodeToString(pub)
	b := base64.StdEncoding.EncodeToString(other)
	if !SamePubkey(a, " "+a+"\n") {
		t.Fatal("同一公钥应相等")
	}
	if SamePubkey(a, b) {
		t.Fatal("不同公钥不应相等")
	}
	if SamePubkey(a, "not-base64!") {
		t.Fatal("非法公钥不应相等")
	}
}
