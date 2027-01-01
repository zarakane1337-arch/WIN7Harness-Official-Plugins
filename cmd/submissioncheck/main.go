// Command submissioncheck 校验 registry/submissions 下的插件提交。
//
// 约定：每个提交位于 registry/submissions/<id>/<version>/，目录内恰好一个插件 ZIP。
// -reviews 指定审核记录目录（<id>/<version>.json）时，同时校验提交与审核记录一致。
// 输出人类可读摘要；-json 可另存机器可读报告，供插件市场控制台消费。
package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"win7harness/pkg/plugin"
)

const reportSchemaVersion = 1

// Report 是机器可读的校验报告。
type Report struct {
	SchemaVersion int          `json:"schema_version"`
	GeneratedAt   string       `json:"generated_at"`
	OK            bool         `json:"ok"`
	IndexChecked  bool         `json:"index_checked"`
	IndexKeyID    string       `json:"index_key_id,omitempty"`
	ReviewsDir    string       `json:"reviews_dir,omitempty"`
	Submissions   []Submission `json:"submissions"`
}

// Submission 是单个提交目录的校验结果。
type Submission struct {
	Dir               string   `json:"dir"`
	File              string   `json:"file,omitempty"`
	Status            string   `json:"status"` // ok / warning / error
	Errors            []string `json:"errors,omitempty"`
	Warnings          []string `json:"warnings,omitempty"`
	ID                string   `json:"id,omitempty"`
	Name              string   `json:"name,omitempty"`
	Version           string   `json:"version,omitempty"`
	Author            string   `json:"author,omitempty"`
	MinAppVersion     string   `json:"min_app_version,omitempty"`
	Permissions       []string `json:"permissions,omitempty"`
	Dependencies      []string `json:"dependencies,omitempty"`
	SHA256            string   `json:"sha256,omitempty"`
	Size              int64    `json:"size,omitempty"`
	Verified          bool     `json:"verified"`
	PubkeyFingerprint string   `json:"pubkey_fingerprint,omitempty"`
	PublisherChanged  bool     `json:"publisher_changed,omitempty"`
	AlreadyPublished  bool     `json:"already_published,omitempty"`
	ReviewFound       bool     `json:"review_found,omitempty"`
	ReviewDecision    string   `json:"review_decision,omitempty"`
}

func main() {
	subsDir := flag.String("submissions", "registry/submissions", "插件提交根目录")
	indexPath := flag.String("index", "registry/index.json", "已上架索引")
	keysPath := flag.String("keys", "", "可信索引公钥文件（key_id=BASE64，每行一个）；提供时校验索引签名")
	reviewsDir := flag.String("reviews", "", "审核记录目录（<id>/<version>.json）；提供时校验提交与审核记录一致")
	jsonOut := flag.String("json", "", "机器可读报告输出路径")
	flag.Parse()

	rep, err := checkWithOptions(checkOptions{
		subsDir:    *subsDir,
		indexPath:  *indexPath,
		keysPath:   *keysPath,
		reviewsDir: *reviewsDir,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "提交校验失败：%v\n", err)
		os.Exit(2)
	}
	printReport(rep)
	if *jsonOut != "" {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "生成报告失败：%v\n", err)
			os.Exit(2)
		}
		if err := os.WriteFile(*jsonOut, append(b, '\n'), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "写报告失败：%v\n", err)
			os.Exit(2)
		}
	}
	if !rep.OK {
		os.Exit(1)
	}
}

type checkOptions struct {
	subsDir    string
	indexPath  string
	keysPath   string
	reviewsDir string
}

func check(subsDir, indexPath, keysPath string) (*Report, error) {
	return checkWithOptions(checkOptions{subsDir: subsDir, indexPath: indexPath, keysPath: keysPath})
}

func checkWithOptions(opts checkOptions) (*Report, error) {
	rep := &Report{
		SchemaVersion: reportSchemaVersion,
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		OK:            true,
		Submissions:   []Submission{},
	}
	reviewsDir := strings.TrimSpace(opts.reviewsDir)
	if reviewsDir != "" {
		info, err := os.Stat(reviewsDir)
		if err != nil {
			return nil, fmt.Errorf("审核记录目录不可用：%w", err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("审核记录路径不是目录：%s", reviewsDir)
		}
		rep.ReviewsDir = filepath.ToSlash(reviewsDir)
	}

	idx, err := loadIndex(opts.indexPath, opts.keysPath, rep)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(opts.subsDir)
	if errors.Is(err, os.ErrNotExist) {
		return rep, nil
	}
	if err != nil {
		return nil, err
	}

	seen := map[string]string{}
	for _, idEntry := range entries {
		if !idEntry.IsDir() || strings.HasPrefix(idEntry.Name(), ".") {
			continue
		}
		idDir := filepath.Join(opts.subsDir, idEntry.Name())
		versionEntries, err := os.ReadDir(idDir)
		if err != nil {
			return nil, err
		}
		for _, vEntry := range versionEntries {
			if !vEntry.IsDir() || strings.HasPrefix(vEntry.Name(), ".") {
				continue
			}
			dir := filepath.Join(idDir, vEntry.Name())
			sub := checkOne(dir, idEntry.Name(), vEntry.Name(), idx, reviewsDir)
			if sub.ID != "" && sub.Version != "" {
				key := sub.ID + "@" + sub.Version
				if prev, dup := seen[key]; dup {
					sub.Errors = append(sub.Errors, fmt.Sprintf("重复提交：%s 已在 %s", key, prev))
				} else {
					seen[key] = filepath.ToSlash(dir)
				}
			}
			finalize(&sub)
			if sub.Status == "error" {
				rep.OK = false
			}
			rep.Submissions = append(rep.Submissions, sub)
		}
	}
	sort.Slice(rep.Submissions, func(i, j int) bool { return rep.Submissions[i].Dir < rep.Submissions[j].Dir })
	return rep, nil
}

func loadIndex(indexPath, keysPath string, rep *Report) (*plugin.Index, error) {
	if indexPath == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(indexPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	idx, _, err := plugin.ParseIndex(raw)
	if err != nil {
		return nil, fmt.Errorf("索引无效：%w", err)
	}
	if keysPath == "" {
		return idx, nil
	}
	keys, err := loadKeys(keysPath)
	if err != nil {
		return nil, err
	}
	sigRaw, err := os.ReadFile(filepath.Join(filepath.Dir(indexPath), plugin.IndexSignatureFile))
	if err != nil {
		return nil, fmt.Errorf("读取索引签名失败：%w", err)
	}
	sig, err := plugin.ParseIndexSignature(sigRaw)
	if err != nil {
		return nil, fmt.Errorf("索引签名无效：%w", err)
	}
	keyID, err := plugin.VerifyIndexSignature(raw, sig, keys)
	if err != nil {
		return nil, fmt.Errorf("索引验签失败：%w", err)
	}
	rep.IndexChecked = true
	rep.IndexKeyID = keyID
	return idx, nil
}

func loadKeys(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取公钥文件失败：%w", err)
	}
	keys := map[string]string{}
	for i, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		id, pub, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("公钥文件第 %d 行格式应为 key_id=BASE64：%s", i+1, line)
		}
		id, pub = strings.TrimSpace(id), strings.TrimSpace(pub)
		raw, err := base64.StdEncoding.DecodeString(pub)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("公钥 %s 必须是 base64 的 32 字节 Ed25519 公钥", id)
		}
		keys[id] = pub
	}
	return keys, nil
}

func checkOne(dir, dirID, dirVersion string, idx *plugin.Index, reviewsDir string) Submission {
	sub := Submission{Dir: filepath.ToSlash(dir)}
	zips, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	if err != nil {
		sub.Errors = append(sub.Errors, err.Error())
		return sub
	}
	if len(zips) != 1 {
		sub.Errors = append(sub.Errors, fmt.Sprintf("提交目录必须恰好包含一个 .zip（当前 %d 个）", len(zips)))
		return sub
	}
	sub.File = filepath.ToSlash(zips[0])

	info, err := plugin.ValidateArchive(zips[0])
	if err != nil {
		sub.Errors = append(sub.Errors, err.Error())
		return sub
	}
	m := info.Manifest
	sub.ID, sub.Name, sub.Version, sub.Author = m.ID, m.Name, m.Version, m.Author
	sub.MinAppVersion = m.MinAppVersion
	sub.Permissions = m.Permissions
	for _, d := range m.Dependencies {
		sub.Dependencies = append(sub.Dependencies, d.ID+" "+d.Version)
	}
	sub.SHA256 = info.SHA256
	sub.Size = info.Size
	sub.Verified = info.Verified
	sub.PubkeyFingerprint = info.PubkeyFingerprint

	if dirID != m.ID {
		sub.Errors = append(sub.Errors, fmt.Sprintf("目录 ID %q 与清单 ID %q 不一致", dirID, m.ID))
	}
	if dirVersion != m.Version {
		sub.Errors = append(sub.Errors, fmt.Sprintf("目录版本 %q 与清单版本 %q 不一致", dirVersion, m.Version))
	}
	if !info.Verified {
		sub.Errors = append(sub.Errors, "清单未签名：市场提交必须带 plugin.sig.json")
	}
	if idx != nil {
		checkAgainstIndex(&sub, info, idx)
	}
	if reviewsDir != "" {
		checkReviewRecord(&sub, info, reviewsDir)
	}
	return sub
}

func checkAgainstIndex(sub *Submission, info *plugin.ArchiveInfo, idx *plugin.Index) {
	id := info.Manifest.ID
	if _, _, found := plugin.FindIndexVersion(idx, id, info.Manifest.Version); found {
		sub.AlreadyPublished = true
		sub.Errors = append(sub.Errors, fmt.Sprintf("版本 %s 已在官方索引中，不能重复上架", info.Manifest.Version))
	}
	p, ok := plugin.FindIndexPlugin(idx, id)
	if !ok || len(p.Versions) == 0 {
		return
	}
	latest := p.Versions[0]
	for _, v := range p.Versions[1:] {
		if plugin.CompareVersions(v.Version, latest.Version) > 0 {
			latest = v
		}
	}
	if latest.AuthorPubkey != "" && info.PubkeyFingerprint != "" {
		raw, err := base64.StdEncoding.DecodeString(latest.AuthorPubkey)
		if err != nil {
			sub.Warnings = append(sub.Warnings, "索引里的作者公钥不是合法 base64，无法比对发布者")
		} else if fp := plugin.PublicKeyFingerprint(raw); fp != info.PubkeyFingerprint {
			sub.PublisherChanged = true
			sub.Errors = append(sub.Errors, fmt.Sprintf("发布者公钥变化：已上架 %s，本次 %s；需维护者显式确认", fp, info.PubkeyFingerprint))
		}
	}
	if plugin.CompareVersions(info.Manifest.Version, latest.Version) <= 0 {
		sub.Warnings = append(sub.Warnings, fmt.Sprintf("版本不高于已上架最新版 %s", latest.Version))
	}
}

// safeReviewFileSegment 判断清单字段能否安全用作审核记录路径段：
// 不允许路径分隔符、"." 或 ".."（清单的 version 校验允许任意后缀，不能直接拼进路径）。
func safeReviewFileSegment(s string) bool {
	if s == "" || strings.ContainsAny(s, `/\`) || s == "." || s == ".." {
		return false
	}
	return !strings.Contains(s, "..")
}

// checkReviewRecord 匹配 reviews/<id>/<version>.json 并校验审核记录与提交工件一致。
// 审核发生在提交之后，记录缺失仅提示（warning）；记录存在但无效、未获批准或与包不一致则报错。
func checkReviewRecord(sub *Submission, info *plugin.ArchiveInfo, reviewsDir string) {
	m := info.Manifest
	if !safeReviewFileSegment(m.ID) || !safeReviewFileSegment(m.Version) {
		sub.Errors = append(sub.Errors, fmt.Sprintf("清单 id/version 含路径分隔符或 ..，无法匹配审核记录（id=%q, version=%q）", m.ID, m.Version))
		return
	}
	p := filepath.Join(reviewsDir, m.ID, m.Version+".json")
	display := filepath.ToSlash(p)
	raw, err := plugin.ReadReviewFile(p)
	if errors.Is(err, os.ErrNotExist) {
		sub.Warnings = append(sub.Warnings, fmt.Sprintf("尚无审核记录 %s（审核发生在提交之后）", display))
		return
	}
	if err != nil {
		sub.Errors = append(sub.Errors, fmt.Sprintf("读取审核记录 %s 失败：%v", display, err))
		return
	}
	rec, err := plugin.ParseReview(raw)
	if err != nil {
		sub.Errors = append(sub.Errors, fmt.Sprintf("审核记录 %s 无效：%v", display, err))
		return
	}
	sub.ReviewFound = true
	sub.ReviewDecision = rec.Decision
	if rec.ID != m.ID {
		sub.Errors = append(sub.Errors, fmt.Sprintf("审核记录 %s 的 id %q 与提交 %q 不一致", display, rec.ID, m.ID))
	}
	if rec.Version != m.Version {
		sub.Errors = append(sub.Errors, fmt.Sprintf("审核记录 %s 的 version %q 与提交 %q 不一致", display, rec.Version, m.Version))
	}
	if !strings.EqualFold(rec.SHA256, info.SHA256) {
		sub.Errors = append(sub.Errors, fmt.Sprintf("审核记录 %s 的 sha256 与提交包不一致（审核后换包？记录 %s，实际 %s）", display, rec.SHA256, info.SHA256))
	}
	if info.Verified {
		want, werr := base64.StdEncoding.DecodeString(rec.AuthorPubkey)
		if werr != nil || len(want) != ed25519.PublicKeySize {
			sub.Errors = append(sub.Errors, fmt.Sprintf("审核记录 %s 的 author_pubkey 格式非法", display))
		} else if plugin.PublicKeyFingerprint(want) != info.PubkeyFingerprint {
			sub.Errors = append(sub.Errors, fmt.Sprintf("审核记录 %s 的 author_pubkey 与提交包作者签名公钥不一致（记录指纹 %s，包 %s）", display, plugin.PublicKeyFingerprint(want), info.PubkeyFingerprint))
		}
	}
	if rec.Decision != plugin.ReviewDecisionApproved {
		sub.Errors = append(sub.Errors, fmt.Sprintf("审核记录 %s 的 decision=%s：该版本未获批准，不能上架", display, rec.Decision))
	}
	if rec.Yanked {
		sub.Warnings = append(sub.Warnings, fmt.Sprintf("审核记录 %s 已标记 yanked", display))
	}
}

func finalize(sub *Submission) {
	switch {
	case len(sub.Errors) > 0:
		sub.Status = "error"
	case len(sub.Warnings) > 0:
		sub.Status = "warning"
	default:
		sub.Status = "ok"
	}
}

func printReport(rep *Report) {
	fmt.Printf("提交校验：%d 个提交\n", len(rep.Submissions))
	if rep.ReviewsDir != "" {
		fmt.Printf("审核记录目录：%s\n", rep.ReviewsDir)
	}
	if rep.IndexChecked {
		fmt.Printf("索引验签：通过（key_id=%s）\n", rep.IndexKeyID)
	}
	for _, s := range rep.Submissions {
		line := fmt.Sprintf("  [%s] %s %s", strings.ToUpper(s.Status), s.ID, s.Version)
		if s.Dir != "" {
			line += "  " + s.Dir
		}
		fmt.Println(line)
		for _, e := range s.Errors {
			fmt.Printf("     错误：%s\n", e)
		}
		for _, w := range s.Warnings {
			fmt.Printf("     警告：%s\n", w)
		}
	}
	if rep.OK {
		fmt.Println("结果：通过")
	} else {
		fmt.Println("结果：存在错误")
	}
}
