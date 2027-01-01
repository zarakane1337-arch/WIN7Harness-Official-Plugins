package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// cmd/plugine2e -> repo root
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func TestRunExampleEchoLifecycle(t *testing.T) {
	zipPath := filepath.Join(repoRoot(t), "docs", "examples", "example-echo-1.0.0.zip")
	if _, err := os.Stat(zipPath); err != nil {
		t.Fatalf("示例插件包缺失：%v", err)
	}
	home := t.TempDir()
	var out, errOut bytes.Buffer
	code := run(options{
		ZipPath:  zipPath,
		PluginID: "example-echo",
		Tool:     "echo",
		Text:     "hi",
		HomeDir:  home,
		Timeout:  15 * time.Second,
	}, &out, &errOut)
	if code != 0 {
		t.Fatalf("期望退出码 0，实际 %d\nstdout:\n%s\nstderr:\n%s", code, out.String(), errOut.String())
	}
	got := out.String()
	for _, want := range []string{"[install] status=OK", "[enable] status=OK", "[mcp-call] status=OK", "echo:hi", "[disable] status=OK", "[uninstall] status=OK", "[done] status=PASS"} {
		if !strings.Contains(got, want) {
			t.Errorf("输出缺少 %q：\n%s", want, got)
		}
	}
	// 验证卸载已清理插件目录
	if _, err := os.Stat(filepath.Join(home, "plugins", "example-echo")); !os.IsNotExist(err) {
		t.Errorf("卸载后插件目录仍存在：%v", err)
	}
}

func TestRunUnknownToolFailsAndCleansUp(t *testing.T) {
	zipPath := filepath.Join(repoRoot(t), "docs", "examples", "example-echo-1.0.0.zip")
	home := t.TempDir()
	var out, errOut bytes.Buffer
	code := run(options{
		ZipPath:  zipPath,
		PluginID: "example-echo",
		Tool:     "nonexistent_tool",
		Text:     "hi",
		HomeDir:  home,
		Timeout:  15 * time.Second,
	}, &out, &errOut)
	if code == 0 {
		t.Fatalf("未知工具应返回非零退出码\nstdout:\n%s", out.String())
	}
	if !strings.Contains(errOut.String(), "[mcp-call] status=FAIL") {
		t.Errorf("stderr 应包含 mcp-call 失败：%s", errOut.String())
	}
	if !strings.Contains(out.String(), "[uninstall] status=OK") {
		t.Errorf("失败后应自动执行卸载清理：%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(home, "plugins", "example-echo")); !os.IsNotExist(err) {
		t.Errorf("失败清理后插件目录仍存在：%v", err)
	}
}

func TestRunMismatchedIDFailsAndCleansUp(t *testing.T) {
	zipPath := filepath.Join(repoRoot(t), "docs", "examples", "example-echo-1.0.0.zip")
	home := t.TempDir()
	var out, errOut bytes.Buffer
	code := run(options{
		ZipPath:  zipPath,
		PluginID: "wrong-id",
		Tool:     "echo",
		Text:     "hi",
		HomeDir:  home,
		Timeout:  15 * time.Second,
	}, &out, &errOut)
	if code == 0 {
		t.Fatalf("ID 不匹配应返回非零退出码")
	}
	if !strings.Contains(errOut.String(), "[verify-id] status=FAIL") {
		t.Errorf("stderr 应报告 verify-id 失败：%s", errOut.String())
	}
	if _, err := os.Stat(filepath.Join(home, "plugins", "example-echo")); !os.IsNotExist(err) {
		t.Errorf("ID 不匹配清理后插件目录仍存在：%v", err)
	}
}

func TestRunMissingArgs(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(options{}, &out, &errOut); code == 0 {
		t.Fatalf("缺少参数应返回非零退出码")
	}
	errOut.Reset()
	if code := run(options{ZipPath: "missing.zip", Tool: "echo", ArgsJSON: "not-json"}, &out, &errOut); code == 0 {
		t.Fatalf("非法 -args 应返回非零退出码")
	}
}
