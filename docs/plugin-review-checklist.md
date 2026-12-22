# 插件上架审核清单

> 用于官方插件仓库 `zarakane1337-arch/WIN7Harness-Official-Plugins` 的 registry PR / 市场条目审核，也作为社区仓库 `zarakane1337-arch/WIN7Harness-Community-Plugins` 的审核项清单（社区审核结果落盘为 review 记录，见 §8）。
> 每项勾选并附证据（命令输出、截图、文件路径）。包格式与字段见 [`plugin-spec.md`](plugin-spec.md)，信任域拆分与 review schema 见 [`market-split-design.md`](market-split-design.md)。

## 1. 身份与版本

- [ ] `id` 合法、全局唯一；包名/作者/主页无冒充。
- [ ] `version` 比上一版高（升级场景），`min_app_version` 合理。
- [ ] `api_version=1`、`schema_version=1`；ZIP 根目录只有一个 `harness-plugin.json`。
- [ ] 许可证明确且允许分发；源码/主页可访问。

## 2. 完整性与签名

- [ ] `plugin.sig.json` 验签通过；`author_pubkey` 与索引一致。
- [ ] ZIP SHA256 / size 与索引一致。
- [ ] 发布者公钥变更已显式确认（升级场景）。
- [ ] 索引 `index.sig.json` 用受信任的 `key_id` 验签通过。
- [ ] 私钥、Token、证书未出现在 ZIP/日志/PR。

## 3. 权限一致性

- [ ] `permissions` 覆盖真实行为：exec / fs.read / fs.write / net.http / env.read。
- [ ] 没有声明 `fs.read` 却读取工作区、声明 `net.http` 却偷偷联网之类的少报。
- [ ] 权限说明能让普通用户理解；没有“安全/沙箱”误导表述。
- [ ] 不请求与功能无关的权限。

## 4. 依赖与运行时

- [ ] `dependencies` 与实际一致；ID/版本范围可解，无环。
- [ ] 依赖者范围在升级/回滚后仍满足。
- [ ] `runtime` 声明完整；没有未声明的 Node/Python/.NET 依赖。
- [ ] 不自动下载/安装运行时，不修改 PATH/系统环境。

## 5. 行为与安全

- [ ] MCP 工具职责单一；默认只读；写操作有明确说明。
- [ ] 不包含自动更新器、远程下载执行、混淆/打包载荷。
- [ ] 不读取与本插件无关的用户数据；不上传安装列表/会话/密钥。
- [ ] 网络域名与用途列明；敏感值走设置/环境变量，不硬编码。
- [ ] 子进程/文件路径在插件目录内；无路径逃逸。
- [ ] 崩溃/超时/断网时不破坏客户端或已安装版本。

## 6. Win7 兼容

- [ ] amd64/386 至少一个架构实测；另一个说明限制。
- [ ] 只使用 Win7 SP1 存在的 API；不依赖新版 WebView2/Node/Python。
- [ ] 启动、工具调用、禁用、卸载、升级、回滚各跑一遍。
- [ ] 无杀软误报/无法启动说明；必要时附隔离 VM 结果。

## 7. 审核记录

| 项 | 结果 | 证据 |
| :--- | :--- | :--- |
| 作者/许可证 |  |  |
| 签名/哈希 |  |  |
| 权限一致性 |  |  |
| 依赖/运行时 |  |  |
| 行为安全 |  |  |
| Win7 验证 |  |  |
| 审核人/日期 |  |  |

## 8. 社区审核记录

社区仓库（`zarakane1337-arch/WIN7Harness-Community-Plugins`）的审核结果落盘为 `reviews/<id>/<version>.json`，与上方清单逐项对应；社区索引由 `registryadmin publish` 依据全部 `decision=approved` 且未 `yanked` 的记录整体重建。完整 schema 与发布流程见 [`market-split-design.md`](market-split-design.md) 与社区仓库 `docs/review-policy.md`。

### 8.1 记录格式

```json
{
  "schema_version": 1,
  "id": "my-plugin",
  "version": "1.0.0",
  "sha256": "<ZIP 完整 SHA256，小写十六进制 64 位>",
  "author_pubkey": "<base64 32 字节 Ed25519 公钥>",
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
  "notes": "…",
  "reviewers": ["github-login"],
  "reviewed_at": "2026-12-22T00:00:00Z"
}
```

- `id` / `version` / `sha256` / `author_pubkey` 必须与被审 ZIP 完全一致；发布时复核当前 ZIP 哈希与作者公钥，**审核后换包（sha256 不一致）会被 `publish` 拒绝**。
- `decision`：`approved` 或 `rejected`（拒绝也留档）；`yanked`：`true` 时 `publish` 跳过该版本（下架）。
- `reviewers` 填 GitHub 登录名；`reviewed_at` 用 RFC3339；`notes` 记录权限说明、测试命令、证据摘要与例外确认。
- `submissioncheck -reviews` 会校验待审提交与已有记录的 `id` / `version` / `sha256` / `author_pubkey` / `decision` 一致，不一致报错；记录缺失仅提示（审核发生在提交之后）。

### 8.2 machine / human 证据区分

| 检查项 | 证据来源 | 说明 |
| --- | --- | --- |
| `zip_safety` | machine | ZIP 条目安全（路径穿越、符号链接、重复条目）与数量/大小/压缩比限额 |
| `manifest` | machine | 清单严格解析、`mcp` 路径与权限白名单 |
| `author_signature` | machine | `plugin.sig.json` 验签与作者公钥指纹 |
| `permissions` | machine + human | 机器比对清单声明；人工确认每项权限对应真实行为 |
| `behavior_security` | human | 人工审查行为：不自动更新、不远程下载执行、不混淆、不越权读写、不泄露数据 |
| `win7_compat` | human 实测声明 | CI runner 是 windows-2022，无法真实运行 Win7；机器检查覆盖 `min_app_version`、`runtime` 声明、依赖闭包与 ZIP 安全校验，Win7 兼容性以人工实测声明为准（注明版本/架构/生命周期步骤） |

### 8.3 发布者公钥变更确认

- 社区内同一 `id` 升级必须沿用同一作者密钥；`submissioncheck` 与已上架索引比对时发现发布者公钥变化会报错。
- 确属换钥时，审核人须与作者确认，并在 review 记录 `notes` 与 PR 中写明确认方式及旧/新公钥指纹；确认后才可把 ZIP 移入 `registry/plugins/` 并 `publish`。未获确认则记录 `decision=rejected`。

### 8.4 yank 与晋级

- **yank（下架）**：编辑 `reviews/<id>/<version>.json` 加 `"yanked": true`，重新运行 `registryadmin publish` 重建并签名社区索引；索引不再提供该版本，ZIP 留在 `registry/plugins/` 备查。
- **晋级（社区 → 官方）**：显式流程——向官方仓库提出申请 → 官方按本清单复核 → 官方团队迁入官方源码 `plugins/<id>/`、用官方作者私钥重签并由 `registryadmin add` 发布到官方索引 → 社区把该插件全部 review 记录标 `yanked: true` 并重新 `publish`，确保同一 ID 不同时存在于两个信任域。
- 同一 ID 跨源冲突时客户端 official 优先（见 [`client-multi-source-contract.md`](client-multi-source-contract.md)）。
