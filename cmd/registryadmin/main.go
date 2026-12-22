// Command registryadmin maintains the plugin index:
// add a signed plugin version, yank a version, re-sign, publish a community
// index from review records, or list entries.
// It never uploads anything; publishing remains a git/PR operation.
package main

import (
	"archive/zip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"win7harness/pkg/plugin"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	indexPath := fs.String("index", filepath.Join("registry", "index.json"), "索引路径")
	keyPath := fs.String("key", "", "索引私钥（base64 64 字节）")
	keyID := fs.String("key-id", plugin.OfficialIndexKeyID, "签名 key_id（publish 默认 community）")
	zipPath := fs.String("zip", "", "插件 ZIP")
	download := fs.String("download", "", "插件下载 URL")
	baseURL := fs.String("base-url", "", "下载根地址（与 ZIP 文件名拼出 download）")
	id := fs.String("id", "", "插件 ID")
	version := fs.String("version", "", "插件版本")
	force := fs.Bool("force", false, "覆盖已存在的同版本")
	reviewsDir := fs.String("reviews", "", "审核记录目录（reviews/<id>/<version>.json），仅 publish")
	packagesDir := fs.String("packages", "", "插件 ZIP 目录（<id>-<version>.zip），仅 publish")
	_ = fs.Parse(os.Args[2:])
	keyIDSet := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "key-id" {
			keyIDSet = true
		}
	})

	var err error
	switch cmd {
	case "add":
		err = addPlugin(*indexPath, *zipPath, *download, *baseURL, *keyPath, *keyID, *force)
	case "yank":
		err = yankPlugin(*indexPath, *id, *version, *keyPath, *keyID)
	case "sign":
		err = signIndex(*indexPath, *keyPath, *keyID)
	case "publish":
		signKeyID := *keyID
		if !keyIDSet {
			signKeyID = plugin.CommunityIndexKeyID
		}
		err = publishIndex(*indexPath, *reviewsDir, *packagesDir, *baseURL, *keyPath, signKeyID)
	case "list":
		err = listIndex(*indexPath)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "FAIL:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `用法：registryadmin <命令> [参数]

  add     -zip p.zip -download https://…/p.zip -key index.key [-index registry/index.json] [-force]
  yank    -id example -version 1.0.0 -key index.key
  sign    -key index.key [-index registry/index.json] [-key-id official]
  publish -reviews reviews -packages registry/plugins -base-url https://…/registry/plugins -key community-index.key [-index registry/index.json] [-key-id community]
  list    [-index registry/index.json]

publish 依据 reviews/<id>/<version>.json 中 decision=approved 且未 yanked 的记录整体重建并签名索引（社区仓库用）。
私钥只从本机文件读取，不上传、不打印。`)
}

func loadIndex(indexPath string) (*plugin.Index, []byte, error) {
	raw, err := os.ReadFile(indexPath)
	if os.IsNotExist(err) {
		return &plugin.Index{SchemaVersion: plugin.IndexSchemaVersion}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	idx, warnings, err := plugin.ParseIndex(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("索引解析失败：%w", err)
	}
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, "WARN:", w)
	}
	return idx, raw, nil
}

func writeIndex(indexPath string, idx *plugin.Index) error {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(indexPath, data, 0o644)
}

func readPrivateKey(path string) (ed25519.PrivateKey, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("缺少 -key")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取私钥失败：%w", err)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("私钥必须是 base64 的 %d 字节 Ed25519 私钥", ed25519.PrivateKeySize)
	}
	return ed25519.PrivateKey(raw), nil
}

func signIndex(indexPath, keyPath, keyID string) error {
	raw, err := os.ReadFile(indexPath)
	if err != nil {
		return err
	}
	priv, err := readPrivateKey(keyPath)
	if err != nil {
		return err
	}
	pub := priv.Public().(ed25519.PublicKey)
	if strings.EqualFold(keyID, plugin.OfficialIndexKeyID) && plugin.OfficialIndexPubkey != "" {
		if got, want := plugin.PublicKeyFingerprint(pub), plugin.PublicKeyFingerprint(mustPub(plugin.OfficialIndexPubkey)); got != want {
			return fmt.Errorf("私钥指纹 %s 与内置官方公钥 %s 不一致，拒绝签名", got, want)
		}
	}
	sum := sha256.Sum256(raw)
	obj := map[string]interface{}{
		"schema_version": plugin.IndexSignatureSchemaVersion,
		"key_id":         keyID,
		"index_sha256":   hex.EncodeToString(sum[:]),
		"signature":      base64.StdEncoding.EncodeToString(ed25519.Sign(priv, raw)),
	}
	data, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	out := filepath.Join(filepath.Dir(indexPath), plugin.IndexSignatureFile)
	if err := writeFileAtomic(out, data, 0o644); err != nil {
		return err
	}
	fmt.Printf("signed %s key_id=%s fingerprint=%s\n", out, keyID, plugin.PublicKeyFingerprint(pub))
	return nil
}

func mustPub(s string) ed25519.PublicKey {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return ed25519.PublicKey(make([]byte, ed25519.PublicKeySize))
	}
	return ed25519.PublicKey(raw)
}

func readPackage(zipPath string) (*plugin.Manifest, string, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, "", fmt.Errorf("打开 ZIP 失败：%w", err)
	}
	defer zr.Close()
	var manifestData, sigData []byte
	for _, f := range zr.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if name != plugin.ManifestFile && name != plugin.SignatureFile {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, "", err
		}
		data, err := io.ReadAll(io.LimitReader(rc, plugin.MaxManifestBytes+1))
		rc.Close()
		if err != nil {
			return nil, "", err
		}
		if name == plugin.ManifestFile {
			manifestData = data
		} else {
			sigData = data
		}
	}
	if len(manifestData) == 0 {
		return nil, "", fmt.Errorf("ZIP 根目录缺少 %s", plugin.ManifestFile)
	}
	m, err := plugin.ParseManifest(manifestData)
	if err != nil {
		return nil, "", err
	}
	if len(sigData) == 0 {
		return nil, "", fmt.Errorf("官方索引要求作者签名（%s）", plugin.SignatureFile)
	}
	sig, err := plugin.ParseSignature(sigData)
	if err != nil {
		return nil, "", err
	}
	if _, _, err := plugin.VerifyManifestSignature(manifestData, sig, ""); err != nil {
		return nil, "", fmt.Errorf("作者签名校验失败：%w", err)
	}
	return m, sig.Pubkey, nil
}

// buildIndexVersion 由清单、作者公钥与整包事实构建索引版本条目（add 与 publish 共用）。
func buildIndexVersion(m *plugin.Manifest, authorPub, download, sha256Hex string, size int64, publishedAt string) plugin.IndexVersion {
	return plugin.IndexVersion{
		Version:       m.Version,
		MinAppVersion: m.MinAppVersion,
		Download:      download,
		SHA256:        sha256Hex,
		Size:          size,
		Permissions:   append([]string(nil), m.Permissions...),
		Dependencies:  append([]plugin.Dependency(nil), m.Dependencies...),
		AuthorPubkey:  authorPub,
		PublishedAt:   publishedAt,
	}
}

func checkHTTPSDownload(download string) error {
	u, err := url.Parse(download)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("下载地址必须是 https URL：%s", download)
	}
	return nil
}

func addPlugin(indexPath, zipPath, download, baseURL, keyPath, keyID string, force bool) error {
	if strings.TrimSpace(zipPath) == "" {
		return fmt.Errorf("缺少 -zip")
	}
	m, authorPub, err := readPackage(zipPath)
	if err != nil {
		return err
	}
	download = strings.TrimSpace(download)
	if download == "" && strings.TrimSpace(baseURL) != "" {
		download = strings.TrimRight(strings.TrimSpace(baseURL), "/") + "/" + filepath.Base(zipPath)
	}
	if download == "" {
		return fmt.Errorf("缺少 -download 或 -base-url")
	}
	if err := checkHTTPSDownload(download); err != nil {
		return err
	}
	data, err := os.ReadFile(zipPath)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)

	idx, _, err := loadIndex(indexPath)
	if err != nil {
		return err
	}
	pi := -1
	for i := range idx.Plugins {
		if idx.Plugins[i].ID == m.ID {
			pi = i
			break
		}
	}
	if pi < 0 {
		idx.Plugins = append(idx.Plugins, plugin.IndexPlugin{ID: m.ID})
		pi = len(idx.Plugins) - 1
	}
	p := &idx.Plugins[pi]
	p.Name = m.Name
	p.Summary = m.Description
	p.Author = m.Author
	p.Homepage = m.Homepage
	p.Tags = append([]string(nil), m.Tags...)

	version := buildIndexVersion(m, authorPub, download, hex.EncodeToString(sum[:]), int64(len(data)), time.Now().UTC().Format(time.RFC3339))
	replaced := false
	for i := range p.Versions {
		if p.Versions[i].Version == version.Version {
			if !force {
				return fmt.Errorf("%s %s 已存在；覆盖请加 -force", m.ID, version.Version)
			}
			p.Versions[i] = version
			replaced = true
			break
		}
	}
	if !replaced {
		p.Versions = append(p.Versions, version)
	}
	sort.SliceStable(p.Versions, func(i, j int) bool {
		return plugin.CompareVersions(p.Versions[i].Version, p.Versions[j].Version) > 0
	})
	sort.SliceStable(idx.Plugins, func(i, j int) bool { return idx.Plugins[i].ID < idx.Plugins[j].ID })
	idx.GeneratedAt = time.Now().UTC().Format(time.RFC3339)

	if err := writeIndex(indexPath, idx); err != nil {
		return err
	}
	if err := signIndex(indexPath, keyPath, keyID); err != nil {
		return err
	}
	fmt.Printf("added %s %s sha256=%s size=%d\n", m.ID, m.Version, version.SHA256[:16], version.Size)
	return nil
}

func yankPlugin(indexPath, id, version, keyPath, keyID string) error {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(version) == "" {
		return fmt.Errorf("缺少 -id 或 -version")
	}
	idx, _, err := loadIndex(indexPath)
	if err != nil {
		return err
	}
	for i := range idx.Plugins {
		if idx.Plugins[i].ID != id {
			continue
		}
		for j := range idx.Plugins[i].Versions {
			if idx.Plugins[i].Versions[j].Version == version {
				idx.Plugins[i].Versions[j].Yanked = true
				idx.GeneratedAt = time.Now().UTC().Format(time.RFC3339)
				if err := writeIndex(indexPath, idx); err != nil {
					return err
				}
				if err := signIndex(indexPath, keyPath, keyID); err != nil {
					return err
				}
				fmt.Printf("yanked %s %s\n", id, version)
				return nil
			}
		}
	}
	return fmt.Errorf("索引中没有 %s %s", id, version)
}

type reviewFile struct {
	path   string
	record *plugin.ReviewRecord
}

// loadReviewRecords 读取 reviews/<id>/<version>.json 下全部审核记录，并校验记录与路径一致。
func loadReviewRecords(reviewsDir string) ([]reviewFile, error) {
	entries, err := os.ReadDir(reviewsDir)
	if err != nil {
		return nil, fmt.Errorf("读取审核记录目录失败：%w", err)
	}
	out := make([]reviewFile, 0)
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		idDir := filepath.Join(reviewsDir, e.Name())
		files, err := os.ReadDir(idDir)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			if f.IsDir() || strings.HasPrefix(f.Name(), ".") {
				continue
			}
			p := filepath.Join(idDir, f.Name())
			display := filepath.ToSlash(p)
			if !strings.HasSuffix(strings.ToLower(f.Name()), ".json") {
				return nil, fmt.Errorf("审核记录目录只允许 <id>/<version>.json：%s", display)
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			rec, err := plugin.ParseReview(raw)
			if err != nil {
				return nil, fmt.Errorf("审核记录 %s 无效：%w", display, err)
			}
			version := strings.TrimSuffix(f.Name(), ".json")
			if rec.ID != e.Name() || rec.Version != version {
				return nil, fmt.Errorf("审核记录 %s 的 id/version（%s %s）与路径不一致", display, rec.ID, rec.Version)
			}
			out = append(out, reviewFile{path: display, record: rec})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].record.ID != out[j].record.ID {
			return out[i].record.ID < out[j].record.ID
		}
		if c := plugin.CompareVersions(out[i].record.Version, out[j].record.Version); c != 0 {
			return c < 0
		}
		return out[i].path < out[j].path
	})
	return out, nil
}

// publishIndex 依据 reviews/<id>/<version>.json 整体重建并签名索引（社区仓库用）。
// 索引 ≡ 审核记录集合：读全部 decision=approved 且未 yanked 的记录，要求对应
// <packages>/<id>-<version>.zip 存在且 sha256、清单、作者签名与 author_pubkey 均与记录一致，
// 每次从全部记录重算（不保留旧索引条目），按 ID 与 SemVer 确定性排序。
func publishIndex(indexPath, reviewsDir, packagesDir, baseURL, keyPath, keyID string) error {
	if strings.TrimSpace(reviewsDir) == "" {
		return fmt.Errorf("缺少 -reviews")
	}
	if strings.TrimSpace(packagesDir) == "" {
		return fmt.Errorf("缺少 -packages")
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return fmt.Errorf("缺少 -base-url")
	}
	if err := checkHTTPSDownload(base); err != nil {
		return err
	}
	if strings.TrimSpace(keyID) == "" {
		keyID = plugin.CommunityIndexKeyID
	}
	records, err := loadReviewRecords(reviewsDir)
	if err != nil {
		return err
	}

	idx := &plugin.Index{SchemaVersion: plugin.IndexSchemaVersion, Plugins: []plugin.IndexPlugin{}}
	byID := map[string]int{}
	published, skipped := 0, 0
	for _, rf := range records {
		rec := rf.record
		if rec.Decision != plugin.ReviewDecisionApproved || rec.Yanked {
			skipped++
			continue
		}
		fileName := rec.ID + "-" + rec.Version + ".zip"
		zipPath := filepath.Join(packagesDir, fileName)
		info, verr := plugin.ValidateArchive(zipPath)
		if verr != nil {
			return fmt.Errorf("%s：插件包 %s 校验失败：%w", rf.path, filepath.ToSlash(zipPath), verr)
		}
		if !strings.EqualFold(info.SHA256, rec.SHA256) {
			return fmt.Errorf("%s：审核记录 sha256 与当前 ZIP 不一致（审核后换包？记录 %s，实际 %s）", rf.path, rec.SHA256, info.SHA256)
		}
		if !info.Verified {
			return fmt.Errorf("%s：插件包缺少作者签名（%s）", rf.path, plugin.SignatureFile)
		}
		if !plugin.SamePubkey(info.Pubkey, rec.AuthorPubkey) {
			return fmt.Errorf("%s：审核记录 author_pubkey 与插件包作者签名不一致", rf.path)
		}
		m := info.Manifest
		if m.ID != rec.ID || m.Version != rec.Version {
			return fmt.Errorf("%s：审核记录 %s %s 与 ZIP 清单 %s %s 不一致", rf.path, rec.ID, rec.Version, m.ID, m.Version)
		}

		pi, ok := byID[m.ID]
		if !ok {
			byID[m.ID] = len(idx.Plugins)
			idx.Plugins = append(idx.Plugins, plugin.IndexPlugin{ID: m.ID})
			pi = len(idx.Plugins) - 1
		}
		p := &idx.Plugins[pi]
		p.Name = m.Name
		p.Summary = m.Description
		p.Author = m.Author
		p.Homepage = m.Homepage
		p.Tags = append([]string(nil), m.Tags...)
		download := base + "/" + fileName
		p.Versions = append(p.Versions, buildIndexVersion(m, rec.AuthorPubkey, download, info.SHA256, info.Size, rec.ReviewedAt))
		published++
	}
	for i := range idx.Plugins {
		versions := idx.Plugins[i].Versions
		sort.SliceStable(versions, func(a, b int) bool {
			return plugin.CompareVersions(versions[a].Version, versions[b].Version) > 0
		})
	}
	sort.SliceStable(idx.Plugins, func(i, j int) bool { return idx.Plugins[i].ID < idx.Plugins[j].ID })
	idx.GeneratedAt = time.Now().UTC().Format(time.RFC3339)

	if err := writeIndex(indexPath, idx); err != nil {
		return err
	}
	if err := signIndex(indexPath, keyPath, keyID); err != nil {
		return err
	}
	fmt.Printf("published %d versions from %d review records (%d skipped)\n", published, len(records), skipped)
	return nil
}

func listIndex(indexPath string) error {
	idx, _, err := loadIndex(indexPath)
	if err != nil {
		return err
	}
	for _, p := range idx.Plugins {
		fmt.Printf("%s  %s\n", p.ID, p.Name)
		for _, v := range p.Versions {
			state := ""
			if v.Yanked {
				state = "  [yanked]"
			}
			fmt.Printf("  %s  %s%s\n", v.Version, v.SHA256[:16], state)
		}
	}
	return nil
}
