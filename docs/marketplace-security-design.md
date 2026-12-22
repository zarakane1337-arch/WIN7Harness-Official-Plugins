# 插件市场安全设计：单一信任根与官方审核记录

> 状态：已采纳（2026-12-22）
> 适用范围：`zarakane1337-arch/WIN7Harness-Official-Plugins` 与客户端 `pkg/plugin` 的插件索引信任链
> 相关：[`registry/reviews/README.md`](../registry/reviews/README.md)、[`docs/plugin-review-checklist.md`](plugin-review-checklist.md)、[`registry/submissions/README.md`](../registry/submissions/README.md)

## 1. 决策

WIN7 Harness 插件市场采用**单一信任根**：

- 社区/第三方插件**不禁止**发布，但**必须经官方审核**；审核通过后由**官方索引私钥**（`key_id=official`）签名并入官方索引 `registry/index.json` 发布。
- 审核结论落为仓库内的**结构化审核记录** `registry/reviews/<id>/<version>.json`，绑定 ZIP 整包 `sha256` 与作者公钥 `author_pubkey`。
- 发布时 `registryadmin add -review` 复核审核记录与当前 ZIP 一致，防止「审核通过后换包」。
- **客户端零改动**：客户端仍只信任内置的官方 Ed25519 公钥 `pkg/plugin.OfficialIndexPubkey`，索引结构 `schema_version=1` 不变，也不引入新的 `key_id` 或独立社区索引。

结论：安全性优先。与其增加信任源，不如把社区插件纳入同一条已经过客户端验签的信任链，并用结构化审核记录 + 发布时绑定校验把「审核了哪份包」固定下来。

## 2. 为什么选单一信任根

1. **信任面最小**：客户端只需要信任一把内置公钥（`official`）。任何新增信任根（独立社区密钥、独立索引源）都会扩大客户端的信任决策与配置面——这与用户「更高安全性」的诉求方向相反。
2. **审核责任不外包**：独立社区仓库会把审核与签名责任从官方剥离，审核强度难以保证；而用户的要求是社区插件**必须**经官方审核才能进入市场。
3. **审核结果可验证、不可抵赖**：审核记录、插件包、索引、签名同仓同 PR，谁在何时基于哪份证据批准了哪个 SHA256 的包，都在 git 历史与 CI 中有据可查；`add -review` 在写入索引前再次复核记录与 ZIP，堵住「审核后换包」。
4. **迁移成本最低**：现有客户端验签链、索引 schema、安装链路完全不变；作者自签 `plugin.sig.json` 的机制保留，作者身份与发布者公钥变更规则照旧。

## 3. 完整信任链

```text
作者自签 plugin.sig.json（作者自己的密钥，不依赖官方）
  → 提交 ZIP 到 registry/submissions/<id>/<version>/
  → CI submissioncheck（-reviews registry/reviews）
      · ZIP 条目安全与数量/大小/压缩比限额
      · 清单严格解析、`mcp` 命令/参数/路径静态校验与权限白名单
      · 作者签名验签、公钥指纹
      · 对照官方索引：同版本不得重复上架；发布者公钥变化报错
      · 审核记录校验：存在则必须与包一致且 decision=approved；缺失仅警告
  → 人工审核（安全性 + Win7 兼容性，按 docs/plugin-review-checklist.md）
      → 写入结构化审核记录 registry/reviews/<id>/<version>.json
  → 维护者 registryadmin add -review（发布时复核记录与 ZIP 一致，防审核后换包）
      → 写入官方索引 registry/index.json 并用官方索引私钥签 registry/index.sig.json（key_id=official）
  → 客户端按现有验签链拉取索引、校验整包 SHA256 与作者公钥后安装
```

单一信任根的含义：作者签名只证明「这份清单出自该作者」，不决定市场是否接纳；市场接纳只由官方索引私钥签发。因此客户端不需要理解「社区」或「官方」两套信任域。

## 4. 审核记录 schema 与证据区分

审核记录位于 `registry/reviews/<id>/<version>.json`，严格解析（`DisallowUnknownFields`、单一 JSON 对象、未知字段/尾随内容拒绝），由 `pkg/plugin.ParseReview` 校验：

| 字段 | 约束 |
| --- | --- |
| `schema_version` | `1` |
| `id` / `version` | 与提交/插件包一致；`id` 匹配 `^[a-z0-9][a-z0-9_-]{0,47}$`；`version` 按 `pkg/plugin` SemVer 规则校验且不含路径分隔符或 `..` |
| `sha256` | ZIP 整包 SHA256，64 位十六进制（规范化为小写） |
| `author_pubkey` | ZIP 内作者签名公钥，base64 32 字节 Ed25519 公钥 |
| `decision` | `approved` 或 `rejected`；`rejected` 同样留档 |
| `yanked` | 可选布尔；已撤下版本置 `true` |
| `checks` | 六个固定键，取值 `pass`/`fail`；`approved` 时必须全部 `pass` |
| `reviewers` | 至少 1 个审核人（GitHub 登录名），每项 1–64 字符 |
| `reviewed_at` | RFC3339 时间 |
| `notes` | 可选说明（≤2000 字符） |

记录文件不超过 64 KiB（`pkg/plugin.MaxReviewBytes`），读取时即限长。`decision=approved` 时六个检查项必须全部为 `pass`；`rejected` 记录允许 `fail` 项。

`checks` 明确区分机器证据与人工证据，避免把「机器验过」误当成「人审过」：

| 键 | 来源 | 证据 |
| --- | --- | --- |
| `zip_safety` | machine | `submissioncheck` 的 ZIP 条目安全与限额检查 |
| `manifest` | machine | 清单严格解析、`mcp` 命令/参数/路径静态校验与权限白名单（相对路径逃逸另在安装时校验） |
| `author_signature` | machine | 清单 Ed25519 验签与作者公钥指纹 |
| `permissions` | machine + human | 机器比对清单与索引一致；人工确认权限声明与真实行为相符 |
| `behavior_security` | human | 行为与安全审查（审核清单 §5） |
| `win7_compat` | human | Win7 SP1 实测声明（审核清单 §6） |

写入时机与目录约定见 [`registry/reviews/README.md`](../registry/reviews/README.md)：审核通过时与「ZIP 归位」（`registry/submissions/` → `registry/plugins/`，自托管 ZIP 直接更新索引）同 PR 写入；最终拒绝的提交不合并，`decision=rejected` 记录也留档，且该 `<id>/<version>` 随即关闭，重新提交需递增版本号。

## 5. 放弃的方向：双密钥 / 双仓库

此前一版方案（已关闭的 PR #3）尝试把社区插件拆到独立社区仓库、使用独立社区密钥签名（`key_id=community`），并在客户端引入 `CommunityIndexKeyID` 与多源契约。该方向已放弃并回退到单一信任根，理由：

- 增加一个信任根就多一套客户端信任决策与配置面；对用户「更高安全性」的诉求，增加信任源是反方向的。
- 独立社区仓库把审核与签名责任从官方剥离，无法满足「社区插件必须经官方审核」的要求。
- 客户端改动、双索引冲突处理与迁移成本高，收益却只是形式上的「隔离」，并非实质性安全提升。
- 已清理残留：相关分支与 PR 已关闭/删除，本仓库不引入 `CommunityIndexKeyID`、独立社区索引或社区密钥。

## 6. 发布者公钥变更与 yank（沿用现有规则）

不新增机制，继续使用现有工具与规则：

- **发布者公钥变更**：`submissioncheck` 对照官方索引最新版本，同 ID 发布者公钥变化直接报错，需维护者显式确认；`plugincheck` 校验索引 `author_pubkey` 与包内作者签名公钥一致。`add -review` 额外要求审核记录 `author_pubkey` 与包内作者签名公钥一致。
- **yank**：`registryadmin yank` 在索引条目上置 `yanked=true` 并重签索引；审核记录可同时把 `yanked` 置 `true` 留档，`registryadmin add -review` 会拒绝 yanked 记录再次发布。
- **拒绝留档**：`decision=rejected` 的审核记录保留在 `registry/reviews/`，不删除历史；被拒绝的 `<id>/<version>` 不再复用，作者修订后递增版本重新提交。
- 索引密钥轮换、客户端 `OfficialIndexPubkey` 与 `registry/trust/` 的同步义务见 [`README.md`](../README.md)「密钥管理」。

## 7. 运维建议（配置，不改代码）

以下均为 GitHub/部署侧配置建议，不需要改动本仓库代码：

- **GitHub branch protection**：`main` 要求至少一位维护者批准（建议 ≥2 位审核者），CODEOWNERS 覆盖 `registry/`、`registry/reviews/`、`registry/trust/`；禁止对受保护分支强推与跳过审核。
- **多审核者阈值**：使用 branch protection 的必需批准人数，或 `cmd/registryserve -required-approvals N`（默认 1）配置多审核者。
- **可选扫描钩子**：`registryserve -scanner-exe/-scanner-args` 可接入 ClamAV 等外部扫描器拒绝上传；也可在 CI 侧增加扫描步骤。均为配置变更。
- **审计留存**：审核记录与 ZIP 归位同 PR 合并；rejected 记录也入库留档；不删除或改写历史记录，后续变更以新版本记录或 `yanked` 标记表达。

### 7.1 已知边界

- 发布时的审核记录绑定由维护者执行 `registryadmin add -review` 完成；`-review` 按计划保持可选（官方插件流程不带它）。合并后的 CI 目前只对 `registry/submissions/` 下的待审提交运行 `submissioncheck -reviews`，不反向核对 `registry/plugins/` 已发布包与 `registry/reviews/` 记录。发布 PR 必须按审核清单显式使用 `-review`；后续如需机械兜底，可在 `plugincheck`/CI 增加已发布包与审核记录的交叉核对（仍无需客户端改动）。
- `submissioncheck` 复用 `pkg/plugin` 的清单解析，相对 `mcp` 路径逃逸在安装时校验，不在提交校验阶段重复检查。

## 8. 未来若要更多信任级别

若将来需要区分信任级别（例如官方第一方与社区审核的展示差异，或独立的社区源），**必须先由客户端支持相应契约并发布**（新的 schema、新的 `key_id` 或多源 UI/配置/冲突策略），再另立方案与设计文档；不并入本次单一信任根加固，也不在本仓库预留未启用的字段或密钥标识。
