# PR: 修复运维脚本防覆盖保护、`asr-vosk` vet 告警、补齐 `cmd/plugine2e` 与全仓文档一致性

## 背景与目标

对官方插件仓库进行全面审查后，发现以下工程与文档隐患：

1. **高危运维脚本风险**：`scripts/build-registry.ps1` 会直接以仅含 `example-echo` 的内容重写 `registry/index.json`，且文档中仍引导用于重签与新增插件，存在误清空全部 8 个已发布官方插件的风险。
2. **静态检查失败**：`plugins/asr-vosk/vosk_windows.go` 在 `go vet ./...` 中存在 `possible misuse of unsafe.Pointer` 告警。
3. **文档引用的验证工具缺失**：`registry/README.md` 要求运行 `go run ./cmd/plugine2e`，但 `cmd/plugine2e` 在仓库中不存在。
4. **文档断链与状态漂移**：`docs/plugin-spec.md` 存在断链（`requirements.md` / `decisions.md`）与主仓库遗留命令（`internal/webchat` / UI 脚本）；已发布插件数量（漏列 `excel-tools`）与 `registry/index.json` 不一致；`registryserve` 示例未区分本地开发 token 与生产安全边界；部分插件清单 `homepage` 仍指向旧仓库且 `asr-cloud` 缺少 `README.md`。

本次 PR 聚焦以上问题的修复与可复现验证，**不改动已发布插件包、官方索引 `registry/index.json` 及其签名文件**。

---

## 主要变更

### 1. 运维脚本防误覆盖保护
- **`scripts/build-registry.ps1`**：新增 `-ForceReset` 参数；当 `registry/index.json` 已存在且未显式传入 `-ForceReset` 时直接中止并提示改用 `cmd/registryadmin`（`add` / `yank` / `sign`）。
- **`registry/README.md` & `README.md`**：将日常新增、撤销与重新签名统一指向 `cmd/registryadmin`，明确 `scripts/build-registry.ps1` 仅用于从零初始化或显式重置示例索引。

### 2. 修复 `plugins/asr-vosk` 的 `go vet` 告警
- **`plugins/asr-vosk/vosk_windows.go`**：将 `cString` 参数调整为 `uintptr`，通过间接解引用转换为 `unsafe.Pointer` 读取 `libvosk.dll` 返回的 NUL 结尾 C 字符串，消除 `possible misuse of unsafe.Pointer` 告警。
- **`plugins/asr-vosk/vosk_windows_test.go`**：新增 `TestCString` 单元测试，覆盖零指针、空串与 UTF-8 JSON 字符串。

### 3. 新增本地生命周期端到端校验工具 `cmd/plugine2e`
- **`cmd/plugine2e/main.go`**：在隔离的 `WIN7HARNESS_HOME`（`-home` 或自动临时目录）中对本地插件 ZIP 执行完整生命周期：`install → enable → MCP stdio（initialize / notifications/initialized / tools/list / tools/call）→ disable → uninstall`。
  - 全程离线运行，不读取官方索引、不改动仓库 `registry/` 文件。
  - 按阶段输出结构化状态，任一阶段失败返回非零退出码并始终尝试禁用与卸载清理。
- **`cmd/plugine2e/main_test.go`**：新增 4 个单测，覆盖正常生命周期、未知工具失败自动清理、ID 不匹配失败自动清理及非法参数校验。

### 4. 文档一致性、安全部署边界与清单清理
- **`docs/plugin-spec.md`**：
  - 修复指向不存在文件 `requirements.md` / `decisions.md` 的断链，改为指向仓库内开发指南与审核清单并注明历史文档归属主仓库。
  - 将已发布插件数量与清单同步为 `registry/index.json` 的 8 个在架官方插件（补齐 `excel-tools`）+ 1 个 yanked 示例（`example-echo`）。
  - 替换主仓库遗留的 `internal/webchat` / 前端探针命令为本仓库实际可运行的验证命令。
- **`registry/README.md`**：
  - 目录树补齐 `excel-tools-0.1.0.zip`。
  - 新增「源码与发布状态」表，以 `registry/index.json` 为单一事实来源，明确区分 `active`（8 个）、`yanked`（1 个）与仅源码未发布（`asr-cloud`、`asr-vosk`）。
  - 区分本仓库当前可复现验证、历史 Win7 VM 记录与未完成外部验证。
  - 在「Registry 服务（MVP）」中拆分本地开发示例（`-admin-token dev-token` 仅限本机）与生产安全要求（OAuth/高熵凭据、HTTPS 反向代理、限流、扫描钩子、定期备份与离线签名）。
- **`README.md`**：在工具列表、目录树与本地验证章节补入 `cmd/plugine2e`。
- **`plugins/README.md`**：修正 `go.mod` 模块命名示例，与现有插件实际命名保持一致。
- **`plugins/asr-cloud/README.md`**：补齐缺失的插件说明文档。
- **`plugins/asr-cloud/harness-plugin.json`、`plugins/asr-vosk/harness-plugin.json`、`plugins/_template/harness-plugin.json`**：将 `homepage` 统一更新为当前官方插件仓库地址 `https://github.com/zarakane1337-arch/WIN7Harness-Official-Plugins`。

---

## 变更文件清单

### 修改
- `README.md`
- `docs/plugin-spec.md`
- `plugins/README.md`
- `plugins/_template/harness-plugin.json`
- `plugins/asr-cloud/harness-plugin.json`
- `plugins/asr-vosk/harness-plugin.json`
- `plugins/asr-vosk/vosk_windows.go`
- `registry/README.md`
- `scripts/build-registry.ps1`

### 新增
- `cmd/plugine2e/main.go`
- `cmd/plugine2e/main_test.go`
- `plugins/asr-cloud/README.md`
- `plugins/asr-vosk/vosk_windows_test.go`

---

## 验证记录

测试环境：`go1.20.14 windows/amd64`

| 检查项 | 命令 | 结果 |
| :--- | :--- | :--- |
| 根模块静态检查 | `go vet ./...` | 通过（`exit=0`） |
| 根模块单元测试 | `go test ./... -count=1` | 全部通过（含 `cmd/plugine2e` 4 个用例，`exit=0`） |
| `asr-vosk` 双架构检查 | `go vet ./...` & `go test -v ./... -count=1`（`amd64` / `386`） | 双架构均通过（`exit=0`） |
| 运维脚本防覆盖保护 | `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build-registry.ps1` | 检测到已有 `registry/index.json` 后安全中止（`exit=1`），`registry/` 未被修改 |
| 官方索引离线校验 | `go run ./cmd/plugincheck -index registry/index.json -packages registry/plugins -keys registry/trust/index.keys -offline` | 通过（9 个插件包均 OK，`key_id=official`） |
| 提交目录校验 | `go run ./cmd/submissioncheck -submissions registry/submissions -index registry/index.json -keys registry/trust/index.keys` | 通过（`exit=0`） |
| 示例索引离线校验 | `go run ./cmd/plugincheck -index docs/examples/index.json -packages docs/examples -keys docs/examples/keys/index.keys -offline` | 通过（`key_id=demo-index`） |
| `plugine2e` 示例包实测 | `go run ./cmd/plugine2e -zip docs/examples/example-echo-1.0.0.zip -id example-echo -tool echo -text hi` | `[done] status=PASS`（`echo:hi`，`exit=0`） |
| `plugine2e` 官方冒烟包实测 | `go run ./cmd/plugine2e -zip registry/plugins/example-echo-1.0.0.zip -id example-echo -tool echo -text hi` | `[done] status=PASS`（`echo:hi`，`exit=0`） |
| 全仓 Markdown 相对链接扫描 | 扫描除 `.git` / `.claude` 外全部 `.md` 文件 | `BROKEN_LINKS=0` |

---

## 风险与兼容性

- **低风险 / 零破坏性变更**：未修改任何已发布 ZIP、`registry/index.json`、`registry/index.sig.json` 或 `registry/trust/*` 公钥文件，不影响现有客户端索引拉取与验签。
- **`scripts/build-registry.ps1` 行为变化**：若自动化脚本依赖无参数覆盖已存在的 `registry/index.json`，现在需显式传入 `-ForceReset`（预期内的安全保护）。

## 后续工作（不在本次 PR 范围）

- 扩展 `.github/workflows/ci.yml` 以覆盖 `plugins/*` 独立 Go module 的 `go vet` / `go test`。
- 为 `plugins/pdf-tools` 补充单元测试。
- 在 Win7 SP1 真机/VM 上对 `cmd/plugine2e`（amd64/386）与公网 GitHub raw URL 进行复测。
