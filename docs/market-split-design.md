# 插件市场信任域拆分设计（Official / Community）

> 本文是 WIN7 Harness 插件市场双信任域（官方 / 社区）的**单一事实来源**。
> 本仓库（官方插件仓库）已完成工具与流程改造；社区仓库内容以本仓库孤儿分支 `community-bootstrap` 准备（维护者手动建 GitHub 仓库后推送为 `main`）；主客户端多源实施见 [`client-multi-source-contract.md`](client-multi-source-contract.md)。

## 1. 背景与目标

- 现状：官方插件市场只有一个信任根——官方索引私钥（`key_id=official`）。官方索引、内置公钥与 `schema_version=1` 均固定在主客户端。
- 目标：为日后进一步开放官方插件市场保留可能——个人作者上传插件**不依赖官方私钥签名**，官方只做安全性与兼容性检查；同时 official / community 两个信任域互不越权。
- 非目标（本次不做，列为演进路径）：主客户端多源代码实现（只交付契约文档）、社区索引自动签名、GitHub Releases 托管 ZIP、review 记录签名、TUF 式根委派。

### 已确认的关键决策

| 决策 | 选择 |
| --- | --- |
| 实施范围 | 本仓库（官方插件仓库）完整落地；客户端多源只交付契约文档，另开会话实施 |
| 社区仓库建立 | 在本仓库开孤儿分支 `community-bootstrap`（根目录即社区仓库内容），用户手动建 GitHub 仓库后推送该分支为 `main` |
| 社区索引签名 | 维护者本地离线签名（`registryadmin publish`），community 私钥不进 CI |
| ZIP 托管 | 提交进社区仓库 git，raw 直链作 `download` |

## 2. 双仓库布局与信任链

### 2.1 official（本仓库，不变）

- 位置：本仓库 `registry/`；`key_id=official`；离线根密钥 `keys/registry-index.key`（不入库）。
- 只承载官方第一方插件（`plugins/` 源码与维护者发布的 ZIP）。
- 官方索引、信任根（`registry/trust/`）与 `schema_version=1` 一律不动，拆分对旧客户端零影响。

### 2.2 community（独立仓库）

独立仓库（预期名 `zarakane1337-arch/WIN7Harness-Community-Plugins`，内容见孤儿分支 `community-bootstrap`）：

```text
README.md                       # 仓库定位 + 提交流程摘要 + 链接
docs/submission-guide.md        # 作者流程
docs/review-policy.md           # 审核人流程、review schema、yank/晋级
submissions/README.md           # 待审提交目录约定
reviews/README.md               # 审核记录约定 + 示例 JSON
registry/
  index.json                    # schema v1，空索引 {"schema_version":1,"plugins":[]}
  index.sig.json                # key_id=community
  trust/index.pub               # community 公钥
  trust/index.keys              # community=<base64>
  plugins/<id>-<version>.zip    # 已审核发布包（raw 直链作 download）
.github/workflows/ci.yml        # PR 检查，无任何 secret
```

- `index.json` 与官方索引同构（`schema_version=1`），可直接被主客户端与 `plugincheck` 解析。
- `index.sig.json` 由 `key_id=community` 的独立 Ed25519 密钥签名。
- 社区包继续**强制作者自签** `plugin.sig.json`（作者自己的密钥，本就不依赖官方私钥）。

### 2.3 信任链

- 官方根密钥永不签社区内容；社区密钥只签社区索引。
- 两个索引结构相同，但 `key_id` 与公钥相互独立；客户端内置源表 `official` + `community`（见[客户端契约](client-multi-source-contract.md)）。
- 索引签名只证明「索引内容由对应私钥签发」，不证明插件代码安全。整包 SHA256 由索引固定，作者签名覆盖 `harness-plugin.json`；`permissions` 仅用于告知，不是沙箱。

## 3. 密钥表与轮换

| 密钥 | key_id | 保管 | 用途 |
| --- | --- | --- | --- |
| 官方索引私钥 | `official` | 离线安全备份，不进 CI、不入库（本地 `keys/registry-index.key`） | 签官方 `registry/index.sig.json` |
| 社区索引私钥 | `community` | 维护者本地离线（`keys/community-index.key`，`.gitignore` 忽略，绝不提交、不进 CI） | 签社区 `index.sig.json`（`registryadmin publish`） |
| 作者私钥 | —（作者自持） | 作者本机 | 签插件清单 `plugin.sig.json` |

- 社区公钥固定在社区仓库 `registry/trust/index.pub` 与 `registry/trust/index.keys`（`community=<base64>`）。
- **公钥同步义务**：主客户端内置的社区公钥必须与社区仓库 `registry/trust/index.pub` 完全一致，测试强制一致（与 official 同规）。
- **轮换**：与 official 同规——生成新钥 → 更新社区仓库 `trust/` → 用新钥重新 `publish`（重签索引）→ 发布内置新公钥的新版客户端。旧客户端不会接受新索引，这是 Ed25519 信任根的预期行为。
- **定稿时点**：在任何客户端固定该公钥之前必须定稿密钥（现在重新生成是安全的）；定稿后轮换需要发新版客户端。
- 私钥不得贴到聊天、日志、Issue、PR 或命令行历史；快照/备份需离线保存。

## 4. Review 记录 schema（审核记录）

社区仓库 `reviews/<id>/<version>.json`，也是 `submissioncheck -reviews` 与 `registryadmin publish` 读取的结构：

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

| 字段 | 说明 |
| --- | --- |
| `schema_version` | 固定为 `1` |
| `id` / `version` | 与被审 ZIP 的清单及路径 `reviews/<id>/<version>.json` 一致 |
| `sha256` | ZIP 完整 SHA256（小写十六进制）。review 记录绑定精确工件；`publish` 复核当前 ZIP 哈希与记录一致，**审核后换包会被拒绝** |
| `author_pubkey` | base64 32 字节 Ed25519 公钥，与 ZIP 内 `plugin.sig.json` 的作者公钥一致 |
| `decision` | `approved` \| `rejected`（`rejected` 也留档） |
| `yanked` | `true` 时 `publish` 跳过该版本（下架）；改回 `false` 可重新上架 |
| `checks` | 六项检查结果，`pass` / `fail` 等；证据来源见下表 |
| `notes` | 权限说明、测试命令、证据摘要、例外与确认记录 |
| `reviewers` | 审核人 GitHub 登录名列表 |
| `reviewed_at` | RFC3339 时间 |

### 4.1 checks 证据来源（machine / human）

| 检查项 | 证据来源 | 说明 |
| --- | --- | --- |
| `zip_safety` | machine | ZIP 条目安全（路径穿越、符号链接、重复条目）与数量/大小/压缩比限额（`ValidateArchive`） |
| `manifest` | machine | 清单严格解析、`mcp` 路径与权限白名单（`ValidateArchive`） |
| `author_signature` | machine | `plugin.sig.json` 验签、作者公钥指纹（`ValidateArchive`） |
| `permissions` | machine + human | 机器比对清单声明；人工确认每项权限对应真实行为 |
| `behavior_security` | human | 人工审查行为：不自动更新、不远程下载执行、不混淆、不越权读写、不泄露数据 |
| `win7_compat` | human 实测声明 | CI runner 是 windows-2022，无法真实运行 Win7。机器检查覆盖 `min_app_version`、`runtime` 声明、依赖闭包与 ZIP 安全校验；Win7 兼容性 = 机器检查 + 人工实测声明（注明版本/架构/生命周期步骤） |

> `submissioncheck -reviews` 对每个待审提交匹配 `reviews/<id>/<version>.json`，校验 `id` / `version` / `sha256` / `author_pubkey` / `decision` 一致，不一致报错；记录缺失仅提示（审核发生在提交之后）。

## 5. 发布流程

### 5.1 官方（不变）

构建插件 → 官方作者私钥签清单 → 打 ZIP 到 `registry/plugins/` → `registryadmin add` 写索引并签名（`key_id=official`）→ `plugincheck -offline` 自检 → 提 PR 审核合并。

### 5.2 社区

1. **作者**：按 [`plugin-development.md`](plugin-development.md) 实现并打包签名，向社区仓库提 PR，新增 `submissions/<id>/<version>/<id>-<version>.zip`（目录内恰好一个 ZIP，ID/版本与清单一致）。
2. **CI（无任何 secret）**：双 checkout（社区仓库 + 官方插件仓库固定 ref，顶部变量 `OFFICIAL_REF`，默认 `main`，后续改为 tag 固定），在官方仓库工具目录运行：
   - `submissioncheck -submissions submissions -index registry/index.json -extra-index <官方>/registry/index.json -keys registry/trust/index.keys -reviews reviews -json submission-report.json`（`-extra-index` 只读解析、不验签，用于跨通道 ID/版本冲突检查）
   - `plugincheck -index registry/index.json -packages registry/plugins -keys registry/trust/index.keys -offline`
   - 上传 `submission-report.json` 工件。
3. **审核**：维护者按 [`plugin-review-checklist.md`](plugin-review-checklist.md) 与社区仓库 `docs/review-policy.md` 逐项检查，写入 `reviews/<id>/<version>.json`，把 ZIP 从 `submissions/` 移到 `registry/plugins/<id>-<version>.zip`。
4. **发布（维护者本地离线签名）**：

   ```powershell
   go run ./cmd/registryadmin publish `
     -index registry\index.json -reviews reviews `
     -packages registry\plugins `
     -base-url https://raw.githubusercontent.com/<owner>/WIN7Harness-Community-Plugins/main/registry/plugins `
     -key keys\community-index.key -key-id community
   ```

   `publish` 行为：读全部 `decision=approved` 且未 `yanked` 的 review 记录 → 要求对应 ZIP 在 `-packages`（`<id>-<version>.zip`）且 sha256 与记录一致 → 验清单与作者签名且 `author_pubkey` 与记录一致 → **整体重建** `index.json`（索引 ≡ 审核记录集合，确定性重建，按 ID 与 SemVer 排序）→ 沿用 `signIndex` 签名 `index.sig.json`。`-key-id` 省略时默认 `community`。
5. 提交更新后的 `index.json`、`index.sig.json`、ZIP 与 review 记录，CI 通过后合并；合并后确认 raw 下载地址可访问。
6. **yank**：编辑 `reviews/<id>/<version>.json` 加 `"yanked": true`，重新 `publish` 即可（索引重建后不含该版本）。

## 6. ID 冲突与晋级规则

- **ID 全局唯一**：同一插件 ID 在 official 与 community 两个信任域中只能属于一个来源。
- **社区拒绝与官方同 ID**：`submissioncheck -extra-index <官方索引>` 在提交 ID 出现在官方索引时**报错**；同 ID+版本已在官方索引时同样报错。
- **社区内同一 ID 升级**：版本递增、沿用同一作者密钥；发布者公钥变更必须维护者显式确认（`submissioncheck` 对已上架索引比对时报告「发布者公钥变化」错误，审核人在 review 记录 `notes` 写明确认依据与旧/新指纹）。
- **同 ID 跨源冲突（客户端）**：official 优先；客户端不展示、不解析社区源中与 official 同 ID 的条目（见[客户端契约](client-multi-source-contract.md)）。
- **晋级（社区 → 官方）**：显式流程——
  1. 作者或维护者向官方仓库提出晋级申请；
  2. 官方按[审核清单](plugin-review-checklist.md)复核源码、许可证与 Win7 实测；
  3. 官方团队把源码迁入官方仓库 `plugins/<id>/`，用官方作者私钥重签，`registryadmin add` 发布到官方索引（`key_id=official`）；
  4. 社区仓库把该插件全部 review 记录标 `yanked: true` 并重新 `publish`，社区索引不再含该 ID；
  5. 之后的版本直接走官方仓库第一方流程。
- **拒绝与下架**：`decision=rejected` 留档；下架用 `yanked: true` 重新 `publish`。

## 7. registryserve 定位

- **PR 提交流程为 MVP 正典**：官方与社区都以 PR 审核为准，审核记录落盘在仓库内，可审计。
- `cmd/registryserve` 保留为**可选**的上传/审核/审计后端（MVP），不持有索引私钥，也不承担社区发布。
- 社区索引签名与发布只走维护者本地离线 `registryadmin publish`；签名私钥不进 CI。

## 8. 未来开放路径（本次均不实施）

- **Actions 受保护环境自动签名**：在受保护环境/人工审批后由 workflow 使用托管密钥签社区索引（当前决策为维护者离线签名）。
- **GitHub Releases 托管 ZIP**：把 ZIP 从 git 移到 Releases，降低仓库体积（当前决策 ZIP 入库 + raw 直链）。
- **review 记录审核密钥签名**：审核人用各自密钥签 review 记录，防止记录被篡改。
- **官方根密钥委派清单（TUF 式）**：官方根委托社区密钥，客户端验证委派链并支持密钥轮换。
- **主客户端多源**：按 [`client-multi-source-contract.md`](client-multi-source-contract.md) 另开会话实施。
