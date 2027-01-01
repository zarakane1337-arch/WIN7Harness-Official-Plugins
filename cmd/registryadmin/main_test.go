package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"win7harness/pkg/plugin"
)

func TestRegistryAdminAddYankAndSign(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index.json")
	keyPath := filepath.Join(dir, "index.key")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(priv)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	zipPath := filepath.Join("..", "..", "registry", "plugins", "example-echo-1.0.0.zip")
	download := "https://example.com/example-echo-1.0.0.zip"

	if err := addPlugin(indexPath, zipPath, download, "", "", keyPath, "test", false); err != nil {
		t.Fatalf("add: %v", err)
	}
	verify := func() *plugin.Index {
		raw, err := os.ReadFile(indexPath)
		if err != nil {
			t.Fatal(err)
		}
		sigRaw, err := os.ReadFile(filepath.Join(dir, plugin.IndexSignatureFile))
		if err != nil {
			t.Fatal(err)
		}
		sig, err := plugin.ParseIndexSignature(sigRaw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := plugin.VerifyIndexSignature(raw, sig, map[string]string{"test": base64.StdEncoding.EncodeToString(pub)}); err != nil {
			t.Fatalf("verify: %v", err)
		}
		idx, _, err := plugin.ParseIndex(raw)
		if err != nil {
			t.Fatal(err)
		}
		return idx
	}
	idx := verify()
	if len(idx.Plugins) != 1 || idx.Plugins[0].ID != "example-echo" {
		t.Fatalf("index=%+v", idx)
	}
	if got := idx.Plugins[0].Versions[0]; got.Version != "1.0.0" || got.Download != download || got.AuthorPubkey == "" {
		t.Fatalf("version=%+v", got)
	}

	if err := addPlugin(indexPath, zipPath, download, "", "", keyPath, "test", false); err == nil {
		t.Fatal("duplicate version should fail without -force")
	}
	if err := addPlugin(indexPath, zipPath, download, "", "", keyPath, "test", true); err != nil {
		t.Fatalf("force add: %v", err)
	}
	if err := yankPlugin(indexPath, "example-echo", "1.0.0", keyPath, "test"); err != nil {
		t.Fatalf("yank: %v", err)
	}
	idx = verify()
	if !idx.Plugins[0].Versions[0].Yanked {
		t.Fatalf("not yanked: %+v", idx.Plugins[0].Versions[0])
	}
}

func TestRegistryAdminAddWithReview(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join("..", "..", "registry", "plugins", "example-echo-1.0.0.zip")
	info, err := plugin.ValidateArchive(zipPath)
	if err != nil {
		t.Fatalf("读取 fixture ZIP 失败：%v", err)
	}
	if !info.Verified || info.Pubkey == "" {
		t.Fatalf("fixture ZIP 缺少作者签名：%+v", info)
	}
	_, indexPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	indexPub := indexPriv.Public().(ed25519.PublicKey)
	indexKeyPath := filepath.Join(dir, "index.key")
	if err := os.WriteFile(indexKeyPath, []byte(base64.StdEncoding.EncodeToString(indexPriv)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	download := "https://example.com/" + info.Manifest.ID + "-" + info.Manifest.Version + ".zip"
	const keyID = "test"

	writeReview := func(name string, mutate func(map[string]interface{})) string {
		t.Helper()
		rec := map[string]interface{}{
			"schema_version": 1,
			"id":             info.Manifest.ID,
			"version":        info.Manifest.Version,
			"sha256":         info.SHA256,
			"author_pubkey":  info.Pubkey,
			"decision":       "approved",
			"yanked":         false,
			"checks": map[string]string{
				"zip_safety":        "pass",
				"manifest":          "pass",
				"author_signature":  "pass",
				"permissions":       "pass",
				"behavior_security": "pass",
				"win7_compat":       "pass",
			},
			"reviewers":   []string{"maintainer"},
			"reviewed_at": "2026-12-22T00:00:00Z",
		}
		if mutate != nil {
			mutate(rec)
		}
		b, err := json.MarshalIndent(rec, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name+".json")
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// 正常路径：记录与包一致 → 写入并签名索引。
	indexPath := filepath.Join(dir, "index.json")
	if err := addPlugin(indexPath, zipPath, download, "", writeReview("ok", nil), indexKeyPath, keyID, false); err != nil {
		t.Fatalf("add with matching review: %v", err)
	}
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	sigRaw, err := os.ReadFile(filepath.Join(dir, plugin.IndexSignatureFile))
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.ParseIndexSignature(sigRaw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plugin.VerifyIndexSignature(raw, sig, map[string]string{keyID: base64.StdEncoding.EncodeToString(indexPub)}); err != nil {
		t.Fatalf("verify generated index: %v", err)
	}
	idx, _, err := plugin.ParseIndex(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Plugins) != 1 || idx.Plugins[0].ID != info.Manifest.ID || len(idx.Plugins[0].Versions) != 1 {
		t.Fatalf("index=%+v", idx)
	}
	got := idx.Plugins[0].Versions[0]
	if got.Version != info.Manifest.Version || got.SHA256 != info.SHA256 || got.AuthorPubkey != info.Pubkey {
		t.Fatalf("version=%+v", got)
	}

	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		mutate func(map[string]interface{})
		want   string
	}{
		{"sha-mismatch", func(rec map[string]interface{}) { rec["sha256"] = strings.Repeat("0", 64) }, "sha256"},
		{"pubkey-mismatch", func(rec map[string]interface{}) { rec["author_pubkey"] = base64.StdEncoding.EncodeToString(otherPub) }, "author_pubkey"},
		{"rejected", func(rec map[string]interface{}) { rec["decision"] = "rejected" }, "decision"},
		{"yanked", func(rec map[string]interface{}) { rec["yanked"] = true }, "yanked"},
		{"id-mismatch", func(rec map[string]interface{}) { rec["id"] = "other-plugin" }, "id"},
		{"version-mismatch", func(rec map[string]interface{}) { rec["version"] = "9.9.9" }, "version"},
		{"unknown-field", func(rec map[string]interface{}) { rec["extra"] = true }, "审核记录无效"},
	}
	for _, tc := range cases {
		review := writeReview(tc.name, tc.mutate)
		out := filepath.Join(dir, "index-"+tc.name+".json")
		err := addPlugin(out, zipPath, download, "", review, indexKeyPath, keyID, false)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: 应拒绝并包含 %q，实际 err=%v", tc.name, tc.want, err)
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Errorf("%s: 拒绝时不应写入索引", tc.name)
		}
	}

	// 不带 -review 行为不变（官方插件流程）：直接发布成功。
	if err := addPlugin(filepath.Join(dir, "index-no-review.json"), zipPath, download, "", "", indexKeyPath, keyID, false); err != nil {
		t.Fatalf("add without review: %v", err)
	}
}
