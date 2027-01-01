// Command plugine2e runs a local end-to-end lifecycle check for a plugin ZIP:
// install -> enable -> MCP stdio (initialize / tools/list / tools/call) -> disable -> uninstall.
//
// It operates inside an isolated WIN7HARNESS_HOME directory, never accesses the
// network, and never modifies repository registry files.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"win7harness/internal/core"
	"win7harness/pkg/plugin"
)

type options struct {
	ZipPath  string
	PluginID string
	Tool     string
	Text     string
	ArgsJSON string
	HomeDir  string
	Timeout  time.Duration
}

type rpcRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      interface{} `json:"id,omitempty"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func main() {
	var opts options
	flag.StringVar(&opts.ZipPath, "zip", "", "本地插件 ZIP 路径（必填）")
	flag.StringVar(&opts.PluginID, "id", "", "期望的插件 ID（可选；填写时与清单 ID 校验一致）")
	flag.StringVar(&opts.Tool, "tool", "", "要调用的 MCP 工具名（必填）")
	flag.StringVar(&opts.Text, "text", "", "传给工具的 text 参数（-args 未指定时组装为 {\"text\": ...}）")
	flag.StringVar(&opts.ArgsJSON, "args", "", "传给工具的 JSON 对象参数（优先于 -text）")
	flag.StringVar(&opts.HomeDir, "home", "", "隔离的数据目录（WIN7HARNESS_HOME）；留空则使用临时目录并自动清理")
	flag.DurationVar(&opts.Timeout, "timeout", 15*time.Second, "MCP 协议与工具调用超时")
	flag.Parse()

	os.Exit(run(opts, os.Stdout, os.Stderr))
}

func run(opts options, out, errOut io.Writer) int {
	opts.ZipPath = strings.TrimSpace(opts.ZipPath)
	opts.PluginID = strings.TrimSpace(opts.PluginID)
	opts.Tool = strings.TrimSpace(opts.Tool)
	opts.HomeDir = strings.TrimSpace(opts.HomeDir)
	if opts.Timeout <= 0 {
		opts.Timeout = 15 * time.Second
	}

	if opts.ZipPath == "" {
		logStage(errOut, "args", opts.PluginID, "", "FAIL", "缺少 -zip 参数")
		return 2
	}
	if opts.Tool == "" {
		logStage(errOut, "args", opts.PluginID, "", "FAIL", "缺少 -tool 参数")
		return 2
	}
	callArgs, err := parseToolArgs(opts.ArgsJSON, opts.Text)
	if err != nil {
		logStage(errOut, "args", opts.PluginID, "", "FAIL", err.Error())
		return 2
	}

	absZip, err := filepath.Abs(opts.ZipPath)
	if err != nil {
		logStage(errOut, "args", opts.PluginID, "", "FAIL", fmt.Sprintf("解析 ZIP 路径失败：%v", err))
		return 2
	}
	if _, err := os.Stat(absZip); err != nil {
		logStage(errOut, "args", opts.PluginID, "", "FAIL", fmt.Sprintf("ZIP 不存在：%v", err))
		return 2
	}

	autoHome := false
	home := opts.HomeDir
	if home == "" {
		tmp, err := os.MkdirTemp("", "win7h-plugine2e-*")
		if err != nil {
			logStage(errOut, "init", opts.PluginID, "", "FAIL", fmt.Sprintf("创建临时目录失败：%v", err))
			return 1
		}
		home = tmp
		autoHome = true
	} else {
		absHome, err := filepath.Abs(home)
		if err != nil {
			logStage(errOut, "init", opts.PluginID, "", "FAIL", fmt.Sprintf("解析 home 路径失败：%v", err))
			return 1
		}
		home = absHome
		if err := os.MkdirAll(home, 0o755); err != nil {
			logStage(errOut, "init", opts.PluginID, "", "FAIL", fmt.Sprintf("创建 home 目录失败：%v", err))
			return 1
		}
	}
	if autoHome {
		defer os.RemoveAll(home)
	}

	oldHome, hadHome := os.LookupEnv("WIN7HARNESS_HOME")
	if err := os.Setenv("WIN7HARNESS_HOME", home); err != nil {
		logStage(errOut, "init", opts.PluginID, "", "FAIL", fmt.Sprintf("设置 WIN7HARNESS_HOME 失败：%v", err))
		return 1
	}
	defer func() {
		if hadHome {
			_ = os.Setenv("WIN7HARNESS_HOME", oldHome)
		} else {
			_ = os.Unsetenv("WIN7HARNESS_HOME")
		}
	}()

	cfg := &core.Config{Version: core.Version}
	if err := core.EnsureDirs(cfg); err != nil {
		logStage(errOut, "init", opts.PluginID, "", "FAIL", fmt.Sprintf("初始化数据目录失败：%v", err))
		return 1
	}
	save := func(c *core.Config) error { return c.Save() }

	var (
		installedID      string
		installedVersion string
		installed        bool
		enabled          bool
		runFailed        bool
	)

	cleanup := func() bool {
		cleanupOK := true
		if enabled {
			if err := plugin.SetEnabled(cfg, installedID, false, save); err != nil {
				logStage(errOut, "disable", installedID, installedVersion, "FAIL", err.Error())
				cleanupOK = false
			} else {
				logStage(out, "disable", installedID, installedVersion, "OK", "已禁用")
				enabled = false
			}
		}
		if installed {
			if err := plugin.Uninstall(cfg, installedID, save); err != nil {
				logStage(errOut, "uninstall", installedID, installedVersion, "FAIL", err.Error())
				cleanupOK = false
			} else {
				logStage(out, "uninstall", installedID, installedVersion, "OK", "已卸载")
				installed = false
			}
		}
		return cleanupOK
	}

	inst, err := plugin.InstallLocalWithOptions(absZip, plugin.InstallOptions{Source: "local"}, cfg, save)
	if err != nil {
		logStage(errOut, "install", opts.PluginID, "", "FAIL", err.Error())
		return 1
	}
	installedID = inst.Manifest.ID
	installedVersion = inst.Manifest.Version
	installed = true
	logStage(out, "install", installedID, installedVersion, "OK", fmt.Sprintf("verified=%v", inst.Verified))

	if opts.PluginID != "" && installedID != opts.PluginID {
		logStage(errOut, "verify-id", installedID, installedVersion, "FAIL",
			fmt.Sprintf("清单 ID %q 与期望 -id %q 不一致", installedID, opts.PluginID))
		cleanup()
		return 1
	}

	if err := plugin.SetEnabled(cfg, installedID, true, save); err != nil {
		logStage(errOut, "enable", installedID, installedVersion, "FAIL", err.Error())
		cleanup()
		return 1
	}
	enabled = true
	logStage(out, "enable", installedID, installedVersion, "OK", "已启用")

	rec, ok := plugin.Find(cfg, installedID)
	if !ok {
		logStage(errOut, "mcp", installedID, installedVersion, "FAIL", "配置中未找到已启用插件")
		cleanup()
		return 1
	}

	spec, err := plugin.MCPSpec(rec)
	if err != nil {
		logStage(errOut, "mcp-spec", installedID, installedVersion, "FAIL", err.Error())
		cleanup()
		return 1
	}

	toolText, err := runMCPLifecycle(spec, opts.Tool, callArgs, opts.Timeout)
	if err != nil {
		logStage(errOut, "mcp-call", installedID, installedVersion, "FAIL", err.Error())
		runFailed = true
	} else {
		logStage(out, "mcp-call", installedID, installedVersion, "OK",
			fmt.Sprintf("tool=%s result=%s", opts.Tool, truncate(toolText, 200)))
	}

	if !cleanup() || runFailed {
		return 1
	}
	logStage(out, "done", installedID, installedVersion, "PASS", "生命周期验证通过")
	return 0
}

func parseToolArgs(argsJSON, text string) (map[string]interface{}, error) {
	argsJSON = strings.TrimSpace(argsJSON)
	if argsJSON != "" {
		var m map[string]interface{}
		if err := json.Unmarshal([]byte(argsJSON), &m); err != nil {
			return nil, fmt.Errorf("-args 不是合法 JSON 对象：%w", err)
		}
		if m == nil {
			return nil, fmt.Errorf("-args 必须是 JSON 对象")
		}
		return m, nil
	}
	if text != "" {
		return map[string]interface{}{"text": text}, nil
	}
	return map[string]interface{}{}, nil
}

func runMCPLifecycle(spec core.MCPServer, tool string, args map[string]interface{}, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, spec.Command, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = append(os.Environ(), spec.Env...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("创建 stdin 管道失败：%w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("创建 stdout 管道失败：%w", err)
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("启动插件进程失败：%w", err)
	}

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	stopProc := func() {
		_ = stdin.Close()
		select {
		case <-waitDone:
		case <-time.After(3 * time.Second):
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
			select {
			case <-waitDone:
			case <-time.After(2 * time.Second):
			}
		}
	}
	defer stopProc()

	reader := bufio.NewReader(stdout)
	send := func(req rpcRequest) error {
		b, err := json.Marshal(req)
		if err != nil {
			return err
		}
		if _, err := stdin.Write(append(b, '\n')); err != nil {
			return fmt.Errorf("写入请求 %s 失败：%w", req.Method, err)
		}
		return nil
	}
	readResp := func(expectID string) (*rpcResponse, error) {
		type readRes struct {
			resp *rpcResponse
			err  error
		}
		ch := make(chan readRes, 1)
		go func() {
			for {
				line, err := reader.ReadString('\n')
				if err != nil && len(line) == 0 {
					ch <- readRes{err: err}
					return
				}
				line = strings.TrimSpace(line)
				if line == "" {
					if err != nil {
						ch <- readRes{err: err}
						return
					}
					continue
				}
				var r rpcResponse
				if jerr := json.Unmarshal([]byte(line), &r); jerr != nil {
					if err != nil {
						ch <- readRes{err: fmt.Errorf("非 JSON 输出 %q：%w", truncate(line, 120), jerr)}
						return
					}
					continue
				}
				if strings.TrimSpace(string(r.ID)) == expectID {
					ch <- readRes{resp: &r}
					return
				}
			}
		}()

		select {
		case res := <-ch:
			if res.err != nil {
				return nil, withStderr(res.err, stderrBuf.String())
			}
			if res.resp.Error != nil {
				return nil, fmt.Errorf("RPC 错误 %d：%s", res.resp.Error.Code, res.resp.Error.Message)
			}
			return res.resp, nil
		case <-ctx.Done():
			return nil, withStderr(fmt.Errorf("等待响应超时（%s）", timeout), stderrBuf.String())
		}
	}

	// 1. initialize
	if err := send(rpcRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]interface{}{},
			"clientInfo":      map[string]string{"name": "plugine2e", "version": "1.0.0"},
		},
	}); err != nil {
		return "", withStderr(err, stderrBuf.String())
	}
	if _, err := readResp("1"); err != nil {
		return "", fmt.Errorf("initialize 失败：%w", err)
	}

	// 2. notifications/initialized
	if err := send(rpcRequest{
		JSONRPC: "2.0",
		Method:  "notifications/initialized",
	}); err != nil {
		return "", withStderr(err, stderrBuf.String())
	}

	// 3. tools/list
	if err := send(rpcRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/list",
	}); err != nil {
		return "", withStderr(err, stderrBuf.String())
	}
	listResp, err := readResp("2")
	if err != nil {
		return "", fmt.Errorf("tools/list 失败：%w", err)
	}
	var listResult struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(listResp.Result, &listResult); err != nil {
		return "", fmt.Errorf("解析 tools/list 结果失败：%w", err)
	}
	foundTool := false
	for _, t := range listResult.Tools {
		if t.Name == tool {
			foundTool = true
			break
		}
	}
	if !foundTool {
		return "", fmt.Errorf("tools/list 未包含目标工具 %q", tool)
	}

	// 4. tools/call
	if err := send(rpcRequest{
		JSONRPC: "2.0",
		ID:      3,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      tool,
			"arguments": args,
		},
	}); err != nil {
		return "", withStderr(err, stderrBuf.String())
	}
	callResp, err := readResp("3")
	if err != nil {
		return "", fmt.Errorf("tools/call %s 失败：%w", tool, err)
	}
	var callResult struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(callResp.Result, &callResult); err != nil {
		return "", fmt.Errorf("解析 tools/call 结果失败：%w", err)
	}
	var parts []string
	for _, c := range callResult.Content {
		if s := strings.TrimSpace(c.Text); s != "" {
			parts = append(parts, s)
		}
	}
	joined := strings.Join(parts, "\n")
	if callResult.IsError {
		if joined == "" {
			joined = "工具返回 isError=true"
		}
		return "", errors.New(joined)
	}
	if joined == "" {
		return "", fmt.Errorf("tools/call %s 返回空内容", tool)
	}
	return joined, nil
}

func withStderr(err error, stderr string) error {
	stderr = strings.TrimSpace(stderr)
	if stderr == "" {
		return err
	}
	return fmt.Errorf("%w（stderr: %s）", err, truncate(stderr, 400))
}

func truncate(s string, max int) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", " "), "\n", " ")
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}

func logStage(w io.Writer, stage, id, version, status, detail string) {
	fmt.Fprintf(w, "[%s] status=%s id=%s version=%s %s\n", stage, status, id, version, detail)
}
