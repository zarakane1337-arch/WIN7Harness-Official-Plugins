# 插件审核记录目录

这里留档社区/第三方插件的**结构化审核记录**，是「社区插件必须经官方审核，审核通过后由官方索引私钥签名并入官方索引发布」流程的审计凭据。每个已审核版本对应一个 `<id>/<version>.json`，记录与插件包、官方索引位于同一仓库、同一信任根（`key_id=official`）。

> 决策与完整信任链见 [`docs/marketplace-security-design.md`](../../docs/marketplace-security-design.md)；审核步骤见 [`docs/plugin-review-checklist.md`](../../docs/plugin-review-checklist.md)。

## 目录约定

```text
registry/reviews/
└─ <plugin-id>/
   └─ <version>.json    # 每个已审核版本一个记录
```

- `<plugin-id>` / `<version>` 必须与 ZIP 根清单 `harness-plugin.json` 的 `id` / `version` 一致；来自提交目录的插件在提交阶段还必须与 `registry/submissions/<id>/<version>/` 一致。
- 审核记录由维护者在人工审核完成时写入，社区作者不修改本目录。
- 记录是只追加的审计档案：`approved` 与 `rejected` 决定都保留，不要删除或改写历史记录。一个 `<id>/<version>` 只有一条记录；被拒绝（`rejected`）的版本号不再复用，作者修改后需递增版本号重新提交。需要标记撤下时把 `yanked` 置为 `true`。
- 审核通过后，提交目录会在同一发布 PR 中移除（ZIP 归位到 `registry/plugins/<id>-<version>.zip`），审核记录则长期保留。

## 记录格式（`schema_version=1`）

```json
{
  "schema_version": 1,
  "id": "my-plugin",
  "version": "1.0.0",
  "sha256": "<ZIP 完整 SHA256，小写 64 位十六进制>",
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
  "notes": "可选的审核说明",
  "reviewers": ["github-login"],
  "reviewed_at": "2026-12-22T00:00:00Z"
}
```

字段约束由 `pkg/plugin.ParseReview` 严格校验（拒绝未知字段、尾随内容与类型错误）：

| 字段 | 约束 |
| --- | --- |
| `schema_version` | 必须为 `1` |
| `id` / `version` | 与提交/插件包一致；`id` 匹配 `^[a-z0-9][a-z0-9_-]{0,47}$`（小写字母或数字开头，最长 48）；`version` 按 `pkg/plugin` 的 SemVer 规则校验且不含路径分隔符或 `..` |
| `sha256` | ZIP 整包 SHA256，64 位十六进制（规范化为小写） |
| `author_pubkey` | ZIP 内 `plugin.sig.json` 的作者公钥，base64 32 字节 Ed25519 公钥 |
| `decision` | `approved` 或 `rejected`；`rejected` 记录同样留档 |
| `yanked` | 可选，默认 `false`；已撤下版本置 `true`，`registryadmin add -review` 拒绝 yanked 记录 |
| `checks` | 六个固定键都必须存在：`zip_safety`、`manifest`、`author_signature`、`permissions`、`behavior_security`、`win7_compat`；取值只能是 `pass` 或 `fail`；`decision=approved` 时必须全部为 `pass` |
| `notes` | 可选，审核说明，不超过 2000 字符 |
| `reviewers` | 至少 1 个审核人（GitHub 登录名），每项 1–64 字符且不含换行/NUL |
| `reviewed_at` | RFC3339 时间 |

记录文件不超过 64 KiB（`pkg/plugin.MaxReviewBytes`），读取时即限长。

### 检查项与证据来源（machine / human）

| 键 | 来源 | 说明 |
| --- | --- | --- |
| `zip_safety` | 机器 | `submissioncheck` 的 ZIP 条目安全与数量/大小/压缩比限额检查 |
| `manifest` | 机器 | 清单严格解析、`mcp` 命令/参数/路径静态校验（拒绝绝对路径等）与权限白名单；相对路径逃逸另在安装时校验 |
| `author_signature` | 机器 | 清单 Ed25519 验签与作者公钥指纹 |
| `permissions` | 机器 + 人工 | 权限声明与清单一致，并人工确认与真实行为相符 |
| `behavior_security` | 人工 | 行为与安全审查（见审核清单 §5） |
| `win7_compat` | 人工 | Win7 SP1 实测声明（见审核清单 §6） |

## 写入时机

- **审核通过**：维护者在发布 PR 中写入 `registry/reviews/<id>/<version>.json`（`decision=approved`），与「ZIP 归位」到 `registry/plugins/<id>-<version>.zip`（同时移除 `registry/submissions/` 对应提交目录）、`registryadmin add -review` 更新官方索引属于同一个 PR。自托管 ZIP（[`README.md`](../../README.md)「上架方式二」）没有提交目录，但同样在审核通过、更新索引的 PR 中写入本记录。
- **审核拒绝**：不合并提交 PR；最终拒绝时维护者把 `decision=rejected` 的记录提交到本目录留档（可在单独的维护者 PR 中提交），并在 `notes` 说明理由。审阅中「要求修改」在最终拒绝前不必写记录；记录一经留档，该 `<id>/<version>` 即视为最终拒绝，作者修改后需递增版本号重新提交（新版本对应新记录）。
- **撤下（yank）**：沿用 `registryadmin yank` 规则；同时把对应记录的 `yanked` 置为 `true` 留档。

## 工具如何使用

- `cmd/submissioncheck -reviews registry/reviews`（CI 已启用）：对每个提交匹配 `<id>/<version>.json`。记录存在则校验 `id`/`version`/`sha256`/`author_pubkey` 与 ZIP 一致且 `decision=approved`，任一不符报错；记录缺失仅警告（审核发生在提交之后）；记录 JSON 无效报错。
- `cmd/registryadmin add -review registry/reviews/<id>/<version>.json -zip ...`：发布时复核记录与当前 ZIP 一致（`decision=approved`、未 `yanked`、`sha256` 与 ZIP 实际哈希一致、`author_pubkey` 与包内作者签名公钥一致），防止审核后换包；任一不符拒绝写入索引。
