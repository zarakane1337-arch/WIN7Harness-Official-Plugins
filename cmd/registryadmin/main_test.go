package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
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

	if err := addPlugin(indexPath, zipPath, download, "", keyPath, "test", false); err != nil {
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

	if err := addPlugin(indexPath, zipPath, download, "", keyPath, "test", false); err == nil {
		t.Fatal("duplicate version should fail without -force")
	}
	if err := addPlugin(indexPath, zipPath, download, "", keyPath, "test", true); err != nil {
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

func testKeyPair(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func testManifestJSON(id, version string) []byte {
	return []byte(fmt.Sprintf(`{
  "schema_version": 1,
  "id": %q,
  "name": "社区测试插件",
  "version": %q,
  "description": "registryadmin publish 测试插件",
  "author": "tester",
  "homepage": "https://example.com/plugin",
  "license": "MIT",
  "api_version": 1,
  "min_app_version": "1.0.0",
  "permissions": ["process.exec", "fs.read"],
  "mcp": {"command": ".\\server.exe", "args": [], "env": [], "cwd": "."},
  "tags": ["test"]
}`, id, version))
}

func testSignatureJSON(t *testing.T, manifest []byte, priv ed25519.PrivateKey) []byte {
	t.Helper()
	sum := sha256.Sum256(manifest)
	b, err := json.Marshal(map[string]interface{}{
		"schema_version":  1,
		"algo":            "ed25519",
		"manifest_sha256": hex.EncodeToString(sum[:]),
		"pubkey":          base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey)),
		"signature":       base64.StdEncoding.EncodeToString(ed25519.Sign(priv, manifest)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// writePluginZip 在 path 生成带作者签名的插件 ZIP；payload 不同则整包字节不同。
func writePluginZip(t *testing.T, path, id, version string, priv ed25519.PrivateKey, payload string) {
	t.Helper()
	manifest := testManifestJSON(id, version)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	add := func(name string, body []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	add(plugin.ManifestFile, manifest)
	add(plugin.SignatureFile, testSignatureJSON(t, manifest, priv))
	add("server.exe", []byte("MZ"+payload))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func placeZip(t *testing.T, packagesDir, id, version string, priv ed25519.PrivateKey, payload string) (zipPath, sha, pubB64 string) {
	t.Helper()
	zipPath = filepath.Join(packagesDir, id+"-"+version+".zip")
	writePluginZip(t, zipPath, id, version, priv, payload)
	sum, err := plugin.ComputeFileSHA256(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	return zipPath, sum, base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
}

func reviewRecord(id, version, sha, pub, decision string, yanked bool) map[string]interface{} {
	return map[string]interface{}{
		"schema_version": 1,
		"id":             id,
		"version":        version,
		"sha256":         sha,
		"author_pubkey":  pub,
		"decision":       decision,
		"yanked":         yanked,
		"checks": map[string]string{
			"zip_safety":        "pass",
			"manifest":          "pass",
			"author_signature":  "pass",
			"permissions":       "pass",
			"behavior_security": "pass",
			"win7_compat":       "pass",
		},
		"notes":       "reviewed in test",
		"reviewers":   []string{"reviewer"},
		"reviewed_at": "2026-12-22T00:00:00Z",
	}
}

func writeReviewRecord(t *testing.T, reviewsDir, id, version string, rec map[string]interface{}) {
	t.Helper()
	dir := filepath.Join(reviewsDir, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, version+".json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

type publishFixture struct {
	dir         string
	reviewsDir  string
	packagesDir string
	indexPath   string
	keyPath     string
	baseURL     string
	indexPub    ed25519.PublicKey
}

func newPublishFixture(t *testing.T) *publishFixture {
	t.Helper()
	dir := t.TempDir()
	reviewsDir := filepath.Join(dir, "reviews")
	packagesDir := filepath.Join(dir, "registry", "plugins")
	for _, d := range []string{reviewsDir, packagesDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	pub, priv := testKeyPair(t)
	keyPath := filepath.Join(dir, "community-index.key")
	if err := os.WriteFile(keyPath, []byte(base64.StdEncoding.EncodeToString(priv)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &publishFixture{
		dir:         dir,
		reviewsDir:  reviewsDir,
		packagesDir: packagesDir,
		indexPath:   filepath.Join(dir, "registry", "index.json"),
		keyPath:     keyPath,
		baseURL:     "https://raw.githubusercontent.com/example/WIN7Harness-Community-Plugins/main/registry/plugins",
		indexPub:    pub,
	}
}

func (f *publishFixture) publish(keyID string) error {
	return publishIndex(f.indexPath, f.reviewsDir, f.packagesDir, f.baseURL, f.keyPath, keyID)
}

func (f *publishFixture) loadVerifiedIndex(t *testing.T) *plugin.Index {
	t.Helper()
	raw, err := os.ReadFile(f.indexPath)
	if err != nil {
		t.Fatal(err)
	}
	sigRaw, err := os.ReadFile(filepath.Join(filepath.Dir(f.indexPath), plugin.IndexSignatureFile))
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.ParseIndexSignature(sigRaw)
	if err != nil {
		t.Fatal(err)
	}
	if sig.KeyID != plugin.CommunityIndexKeyID {
		t.Fatalf("key_id=%q，期望 %q", sig.KeyID, plugin.CommunityIndexKeyID)
	}
	keys := map[string]string{plugin.CommunityIndexKeyID: base64.StdEncoding.EncodeToString(f.indexPub)}
	if _, err := plugin.VerifyIndexSignature(raw, sig, keys); err != nil {
		t.Fatalf("community 公钥验签失败：%v", err)
	}
	idx, warnings, err := plugin.ParseIndex(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("索引存在警告：%v", warnings)
	}
	return idx
}

func TestRegistryAdminPublish(t *testing.T) {
	f := newPublishFixture(t)
	_, authorPriv := testKeyPair(t)

	// 旧索引里的残留条目在整体重建后不应保留。
	if err := os.WriteFile(f.indexPath, []byte(`{"schema_version":1,"plugins":[{"id":"stale-plugin","name":"Stale","versions":[]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}

	_, sha100, pub100 := placeZip(t, f.packagesDir, "demo-plugin", "1.0.0", authorPriv, "v1")
	_, sha110, pub110 := placeZip(t, f.packagesDir, "demo-plugin", "1.1.0", authorPriv, "v2")
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "1.0.0", reviewRecord("demo-plugin", "1.0.0", sha100, pub100, "approved", false))
	rec110 := reviewRecord("demo-plugin", "1.1.0", sha110, pub110, "approved", false)
	rec110["reviewed_at"] = "2026-12-23T00:00:00Z"
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "1.1.0", rec110)
	// rejected 与 yanked 记录跳过，且不要求对应 ZIP 存在。
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "1.2.0", reviewRecord("demo-plugin", "1.2.0", strings.Repeat("b", 64), pub110, "rejected", false))
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "0.9.0", reviewRecord("demo-plugin", "0.9.0", strings.Repeat("c", 64), pub110, "approved", true))
	// 仅 rejected 的插件不进入索引。
	writeReviewRecord(t, f.reviewsDir, "rejected-plugin", "1.0.0", reviewRecord("rejected-plugin", "1.0.0", strings.Repeat("d", 64), pub110, "rejected", false))

	if err := f.publish(""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	idx := f.loadVerifiedIndex(t)
	if len(idx.Plugins) != 1 || idx.Plugins[0].ID != "demo-plugin" {
		t.Fatalf("index plugins=%+v", idx.Plugins)
	}
	p := idx.Plugins[0]
	if p.Name != "社区测试插件" || p.Summary == "" || p.Author != "tester" || p.Homepage != "https://example.com/plugin" || len(p.Tags) != 1 {
		t.Fatalf("plugin metadata=%+v", p)
	}
	if len(p.Versions) != 2 || p.Versions[0].Version != "1.1.0" || p.Versions[1].Version != "1.0.0" {
		t.Fatalf("versions=%+v", p.Versions)
	}
	v := p.Versions[0]
	if v.Download != f.baseURL+"/demo-plugin-1.1.0.zip" || v.SHA256 != sha110 || v.AuthorPubkey != pub110 {
		t.Fatalf("version=%+v", v)
	}
	if v.PublishedAt != "2026-12-23T00:00:00Z" || v.MinAppVersion != "1.0.0" || len(v.Permissions) != 2 || v.Yanked {
		t.Fatalf("version fields=%+v", v)
	}
	if p.Versions[1].Download != f.baseURL+"/demo-plugin-1.0.0.zip" || p.Versions[1].SHA256 != sha100 {
		t.Fatalf("v1.0.0=%+v", p.Versions[1])
	}

	// 整体重建：把 1.1.0 标 yanked 后重新 publish（显式 community key_id），索引只保留 1.0.0。
	rec110["yanked"] = true
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "1.1.0", rec110)
	if err := f.publish(plugin.CommunityIndexKeyID); err != nil {
		t.Fatalf("republish: %v", err)
	}
	idx = f.loadVerifiedIndex(t)
	if len(idx.Plugins) != 1 || len(idx.Plugins[0].Versions) != 1 || idx.Plugins[0].Versions[0].Version != "1.0.0" {
		t.Fatalf("yanked 后重建结果=%+v", idx.Plugins)
	}
}

func TestRegistryAdminPublishRejectsTamperedPackage(t *testing.T) {
	f := newPublishFixture(t)
	_, authorPriv := testKeyPair(t)
	zipPath, sha, pub := placeZip(t, f.packagesDir, "demo-plugin", "1.0.0", authorPriv, "original")
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "1.0.0", reviewRecord("demo-plugin", "1.0.0", sha, pub, "approved", false))

	// 审核后换包：同 ID/版本但内容不同 → sha256 不一致，publish 必须拒绝且不写索引。
	writePluginZip(t, zipPath, "demo-plugin", "1.0.0", authorPriv, "tampered")
	if err := f.publish(""); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("审核后换包应被拒绝，err=%v", err)
	}
	if _, err := os.Stat(f.indexPath); !os.IsNotExist(err) {
		t.Fatalf("失败时不应写入索引：%v", err)
	}
}

func TestRegistryAdminPublishRejectsAuthorPubkeyMismatch(t *testing.T) {
	f := newPublishFixture(t)
	_, authorPriv := testKeyPair(t)
	otherPub, _ := testKeyPair(t)
	_, sha, _ := placeZip(t, f.packagesDir, "demo-plugin", "1.0.0", authorPriv, "v1")
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "1.0.0", reviewRecord("demo-plugin", "1.0.0", sha, base64.StdEncoding.EncodeToString(otherPub), "approved", false))
	if err := f.publish(""); err == nil || !strings.Contains(err.Error(), "author_pubkey") {
		t.Fatalf("author_pubkey 不一致应被拒绝，err=%v", err)
	}
}

func TestRegistryAdminPublishSkipsUnapprovedAndYanked(t *testing.T) {
	f := newPublishFixture(t)
	_, priv := testKeyPair(t)
	pub := base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
	writeReviewRecord(t, f.reviewsDir, "a-plugin", "1.0.0", reviewRecord("a-plugin", "1.0.0", strings.Repeat("a", 64), pub, "rejected", false))
	writeReviewRecord(t, f.reviewsDir, "b-plugin", "1.0.0", reviewRecord("b-plugin", "1.0.0", strings.Repeat("b", 64), pub, "approved", true))
	if err := f.publish(""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	idx := f.loadVerifiedIndex(t)
	if len(idx.Plugins) != 0 {
		t.Fatalf("未批准/yanked 记录不应进入索引：%+v", idx.Plugins)
	}
	raw, err := os.ReadFile(f.indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"plugins": []`) {
		t.Fatalf("空索引应为 plugins: []：%s", raw)
	}
}

func TestRegistryAdminPublishRequiresPackage(t *testing.T) {
	f := newPublishFixture(t)
	_, priv := testKeyPair(t)
	pub := base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "1.0.0", reviewRecord("demo-plugin", "1.0.0", strings.Repeat("a", 64), pub, "approved", false))
	if err := f.publish(""); err == nil || !strings.Contains(err.Error(), "校验失败") {
		t.Fatalf("缺少 ZIP 应被拒绝，err=%v", err)
	}
}

func TestRegistryAdminPublishRejectsPathMismatch(t *testing.T) {
	f := newPublishFixture(t)
	_, priv := testKeyPair(t)
	pub := base64.StdEncoding.EncodeToString(priv.Public().(ed25519.PublicKey))
	// 记录写在 reviews/demo-plugin/1.0.0.json，但内容 id 是 other-plugin。
	writeReviewRecord(t, f.reviewsDir, "demo-plugin", "1.0.0", reviewRecord("other-plugin", "1.0.0", strings.Repeat("a", 64), pub, "approved", false))
	if err := f.publish(""); err == nil || !strings.Contains(err.Error(), "路径不一致") {
		t.Fatalf("记录与路径不一致应被拒绝，err=%v", err)
	}
}
