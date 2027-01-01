# 官方插件仓库文档改进计划

目标是让插件作者和维护者能够从仓库文档得到可运行、可核验且与当前索引一致的发布说明。第一阶段聚焦文档一致性与本地 ZIP 生命周期验证，不修改插件业务功能。

## In scope

- 修复仓库内 Markdown 断链、失效命令和过时的发布数量/状态说明。
- 增加一份由实际 `registry/index.json` 生成或校验的插件状态说明，区分源码插件、已发布插件、示例插件和 yanked 版本。
- 在 `registry/README.md` 与相关示例中补充 `registryserve` 的生产安全边界：开发 token 只用于本地、生产必须替换凭据、使用 HTTPS/反向代理并落实数据备份。
- 新增 `cmd/plugine2e`，第一版只验证本地 ZIP 的 `install → enable → MCP 工具调用 → disable → uninstall` 生命周期。
- 清理或改写 `docs/plugin-spec.md` 中指向本仓库不存在的 `requirements.md`、`decisions.md`、`internal/webchat` 测试和 UI 验证脚本的引用，区分当前可验证状态与历史记录。

## 已确认的范围

- 第一阶段先聚焦文档一致性和可运行示例，不扩展为 CI、多插件测试矩阵、索引下载/缓存验签或发布后台改造。
- `plugine2e` 作为本仓库缺失能力补回，不按外部工具处理。
- `plugine2e` 第一版只覆盖本地 ZIP 生命周期；索引下载、断网缓存、市场验签和架构矩阵作为后续工作。

## 证据与问题

- `docs/plugin-spec.md` 顶部链接到 `requirements.md` 与 `decisions.md`，但仓库中未找到这两个文件。
- `registry/README.md` 要求运行 `go run ./cmd/plugine2e`，但当前 `cmd/` 目录没有该命令。
- `docs/plugin-spec.md` 还引用当前不存在的 `internal/webchat/plugin_e2e_test.go`、`internal/webchat` 测试包和 `internal/webchat/web/verify_ui.js`。
- `registry/index.json` 当前有 9 个插件条目，其中 `example-echo` 的 1.0.0 版本标记为 `yanked=true`，实际有 8 个未撤销版本；文档仍写“已发布 7 个插件”，且 `registry/README.md` 的 ZIP 清单漏列 `excel-tools`。
- `registryserve` 示例使用 `-admin-token dev-token`，没有把开发配置与生产部署的安全要求分开说明。
- 根 CI 只覆盖根 Go module、索引校验和提交校验；插件独立 module 的全量测试明确留在后续范围。

## 设计提案

### `cmd/plugine2e`

- 输入：`-zip`、`-id`、`-tool`、`-text`、`-home`，沿用 `registry/README.md` 现有示例参数；缺失或不一致的插件 ID、工具名和参数返回非零退出码。
- 环境：使用隔离的 `-home` 作为 Harness 本地数据目录，避免污染用户配置；不联网，不读取官方索引，不改变仓库中的 registry 文件。
- 生命周期：调用现有 `pkg/plugin` 安装/启用/禁用/卸载能力；启用后读取已解析的 MCP 启动定义，启动子进程，通过 stdio 发送最小 JSON-RPC `initialize`、`notifications/initialized`、`tools/list`、`tools/call`，验证目标工具返回成功内容；无论成功失败都尝试禁用和清理。
- 结果：每个阶段输出结构化的阶段名、插件 ID/版本和错误摘要；成功退出 0，参数/安装/启动/协议/工具调用/清理任一阶段失败退出非零。不得把界面文字或“进程启动”当作工具调用成功。
- 安全：只运行用户明确传入的本地 ZIP；测试目录和子进程退出必须可清理；敏感环境变量和 token 不写入输出。

### 文档状态治理

- 用当前 `registry/index.json` 作为发布状态单一来源，在 `registry/README.md` 增加“源码与发布状态”表或明确的生成/校验命令，列出 active、yanked、示例和仅源码插件。
- 把规范文档开头的不可解析引用改为仓库内存在的链接，或明确标为外部历史资料；删除/迁移无法在本仓库验证的 `internal/webchat` 和 UI 命令，保留实际可运行命令及证据日期。
- 所有数量、插件清单和验证状态以索引/文件实际内容为准，避免手工维护多个易漂移的数字。

## 实施顺序与验证

1. 先建立文档事实表：从 `registry/index.json`、`plugins/*/harness-plugin.json`、`cmd/` 目录和现有 workflow 生成差异清单；逐项决定修复链接、改写说明或移除历史引用。
2. 设计并实现 `cmd/plugine2e` 的命令行参数、隔离 home、MCP stdio 客户端和阶段化退出码；为成功路径、错误路径和清理失败添加 Go 测试。
3. 用 `docs/examples/example-echo-1.0.0.zip` 在当前 Windows 环境运行一次真实生命周期，记录完整命令、输出和退出状态；若未在 Win7 真机运行，文档明确标为未验证。
4. 更新 `registry/README.md`、`docs/plugin-spec.md`、根 README 及示例文档，修正链接、命令、插件数量、状态表和 registryserve 安全说明。
5. 重新检查所有 Markdown 相对链接；运行根 Go 测试、`go vet`、`plugincheck`、`submissioncheck`，并运行 `go run ./cmd/plugine2e` 的示例命令。CI 扩展到 `plugins/*` 留作后续独立计划。

## 完成标准

- 仓库内 Markdown 不再链接到不存在的本地文件；所有示例命令都对应当前仓库中的可执行入口，或明确标注外部来源。
- 文档中的插件数量、active/yanked 状态和 ZIP 清单与 `registry/index.json` 一致。
- `plugine2e` 能在隔离 home 中完成示例 ZIP 的完整生命周期，并在 MCP 工具调用失败时返回可诊断的非零退出码。
- 文档明确区分本地可验证结果、历史记录和未完成的 Win7/公网验证。

## Open questions

- 无。下一步只需决定是否按上述计划开始实施。
