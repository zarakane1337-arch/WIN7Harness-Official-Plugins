# WIN7 Harness 官方插件仓库

本仓库是 WIN7 Harness 的官方插件市场，承载插件生态的完整发布链路：

- **插件源码**：`plugins/`（每个插件独立 Go module，含 `_template` 模板与官方插件源码）
- **签名索引**：`registry/`（`index.json`、`index.sig.json`、信任根 `trust/` 与已发布 ZIP）
- **发布工具**：`cmd/pluginsign`、`cmd/registryadmin`、`cmd/plugincheck`、`cmd/submissioncheck`、`cmd/registryserve`
- **插件 SDK 与文档**：`pkg/plugin/`、`docs/plugin-development.md`、`docs/plugin-spec.md`、`docs/plugin-review-checklist.md`
- **信任域**：本仓库只承载 official（官方第一方）信任域；社区插件由独立社区仓库 `zarakane1337-arch/WIN7Harness-Community-Plugins` 承载（拆分设计见 [docs/market-split-design.md](docs/market-split-design.md)，客户端多源契约见 [docs/client-multi-source-contract.md](docs/client-multi-source-contract.md)）

主程序客户端从本仓库拉取官方签名索引，只接受由官方 Ed25519 公钥验证通过的索引（`schema_version=1`）；社区通道由独立社区仓库提供（`key_id=community`），对旧客户端零影响。

## 客户端默认索引地址

```text
https://raw.githubusercontent.com/zarakane1337-arch/WIN7Harness-Official-Plugins/main/registry/index.json
```

- 客户端只接受 Ed25519 签名索引；`registry/index.sig.json` 的签名 `key_id=official`。
- 插件包的 `download` 地址必须是可公开访问的 HTTPS URL。
- 客户端内置的 `pkg/plugin.OfficialIndexPubkey` 必须与 `registry/trust/index.pub` 完全一致；两边任意一侧变更都必须同步另一边，并由主仓库发版客户端。

## 目录结构

```text
.
├─ .github/workflows/ci.yml      # CI：vet / test / 索引校验
├─ .gitattributes                # JSON 索引与脚本换行约定
├─ .gitignore                    # 忽略 keys/、构建产物与本地数据
├─ go.mod / go.sum               # 发布工具与 pkg/plugin 的 Go module
├─ cmd/
│  ├─ pluginsign/                # 生成 Ed25519 密钥、签插件清单/索引
│  ├─ registryadmin/             # add / yank / sign / publish / list 索引（离线签名）
│  ├─ plugincheck/               # 校验索引签名、ZIP 哈希、作者签名、依赖
│  ├─ submissioncheck/           # 校验插件提交目录（社区仓库 CI 复用）
│  └─ registryserve/             # 可选的上传/审核/审计后端 MVP（不持有索引私钥）
├─ internal/
│  ├─ core/                      # pkg/plugin 复用的配置/路径/原子写等基础能力
│  └─ registryservice/           # registryserve 的业务实现
├─ pkg/plugin/                   # 插件运行时与客户端安装/验签 SDK
├─ plugins/
│  ├─ README.md                  # 插件目录约定
│  ├─ _template/                 # 新插件模板
│  ├─ asr-cloud/ asr-vosk/ ...   # 官方插件源码（各自独立 go.mod）
│  └─ ...                        # 每个插件含 harness-plugin.json、build.ps1、main.go
├─ registry/
│  ├─ index.json                 # 官方签名索引（提交）
│  ├─ index.sig.json             # 索引签名，key_id=official（提交）
│  ├─ trust/
│  │  ├─ index.pub               # 官方索引公钥，客户端信任根（提交）
│  │  ├─ index.keys              # official=BASE64，供 plugincheck 使用（提交）
│  │  ├─ official-author.pub     # 官方插件作者公钥（提交）
│  │  └─ example-author.pub      # 示例插件作者公钥（提交）
│  └─ plugins/                   # 已发布插件 ZIP（提交，索引固定整包 SHA256）
├─ scripts/
│  └─ build-registry.ps1         # 本地一键重建示例索引/签名/信任根
├─ docs/
│  ├─ plugin-development.md      # 插件开发指南
│  ├─ plugin-spec.md             # 插件规范
│  ├─ plugin-review-checklist.md # 插件审核清单
│  ├─ market-split-design.md     # 官方/社区信任域拆分设计
│  ├─ client-multi-source-contract.md # 主客户端多源接口契约
│  └─ examples/                  # 完整示例索引与示例插件包
└─ keys/                         # 本地私钥目录（.gitignore 忽略，绝不入库）
```

## 发布流程

以发布插件 `<id>` 新版本为例：

1. **构建插件**：在 `plugins/<id>/` 下运行 `build.ps1`（参考 `plugins/_template/build.ps1`），生成可执行文件并打包。
2. **签插件清单**：用官方作者私钥签 `harness-plugin.json`：

   ```powershell
   go run ./cmd/pluginsign -kind plugin `
     -key keys\registry-official-author.key `
     -in <插件目录>\harness-plugin.json -out <插件目录>\plugin.sig.json
   ```

3. **打 ZIP**：将 `harness-plugin.json`、`plugin.sig.json` 与可执行文件等打入 `registry/plugins/<id>-<version>.zip`（插件清单与作者签名必须位于 ZIP 根目录）。
4. **写索引并重签**：用索引私钥把新版本加入 `registry/index.json` 并重签 `registry/index.sig.json`：

   ```powershell
   go run ./cmd/registryadmin add `
     -zip registry\plugins\<id>-<version>.zip `
     -base-url https://raw.githubusercontent.com/zarakane1337-arch/WIN7Harness-Official-Plugins/main/registry/plugins `
     -key keys\registry-index.key
   ```

   也可显式指定 `-download`；撤销版本用 `registryadmin yank`，仅重签用 `registryadmin sign`。
5. **自检**：

   ```powershell
   go run ./cmd/plugincheck `
     -index registry\index.json -packages registry\plugins `
     -keys registry\trust\index.keys -offline
   ```

6. **提 PR**：提交 `registry/` 下的索引、签名、ZIP（以及必要时的 `plugins/` 源码）与审核清单要求的证据；合并后确认 raw 地址可访问。

非官方（社区/第三方）插件不再提交到本仓库，见下方「[社区插件发布流程](#社区插件发布流程)」。

## 社区插件发布流程

非官方（社区/第三方）插件不再上架到官方索引，也不再由官方索引私钥签名。社区插件走独立的社区仓库 `zarakane1337-arch/WIN7Harness-Community-Plugins`（社区仓库内容在本仓库孤儿分支 `community-bootstrap` 中准备，由维护者手动建仓后推送为 `main`）：

- **信任域**：社区索引 `key_id=community`，使用独立的社区 Ed25519 密钥签名（维护者本地离线签名，私钥不进 CI）；官方根密钥永不签社区内容。拆分设计见 [docs/market-split-design.md](docs/market-split-design.md)，客户端多源契约见 [docs/client-multi-source-contract.md](docs/client-multi-source-contract.md)。
- **作者自签**：插件包仍必须由作者本人用 Ed25519 私钥签名（`plugin.sig.json` 位于 ZIP 根目录），不依赖官方私钥。
- **提交流程**：Fork 社区仓库并新建分支，提交 `submissions/<id>/<version>/<id>-<version>.zip`（目录内恰好一个 ZIP，目录 ID/版本与清单完全一致；不要带入 `keys/`、私钥或构建临时文件）→ 提 PR 并附变更说明、权限说明、测试方式、许可证与 Win7 测试结果。
- **CI**：社区 CI（无任何 secret）检出官方插件仓库固定 ref 的工具，运行 `submissioncheck -submissions submissions -index registry/index.json -extra-index <官方>/registry/index.json -keys registry/trust/index.keys -reviews reviews -json submission-report.json` 与 `plugincheck -offline`，并上传 `submission-report.json` 工件。提交 ID 与官方索引同 ID 会被 `-extra-index` 拒绝（社区拒绝与官方同 ID 的提交；同 ID+版本已在官方索引同样报错）。
- **审核与发布**：维护者按 [插件上架审核清单](docs/plugin-review-checklist.md)（含「社区审核记录」节）在 PR 中审核；通过后写审核记录 `reviews/<id>/<version>.json`（绑定 ZIP sha256 + `author_pubkey` + version），把 ZIP 归档到 `registry/plugins/<id>-<version>.zip`，并在本地离线运行 `registryadmin publish`（`-key-id community`）整体重建并签名社区索引。审核后换包（sha256 与记录不一致）会被 `publish` 拒绝。
- **yank 与晋级**：yank（下架）= 修改 review 记录加 `"yanked": true` 后重新 `publish`；社区 → 官方的晋级走显式流程（官方复核 → 迁入官方源码并重签发布 → 社区 yank 该 ID 全部版本），详见 [docs/market-split-design.md](docs/market-split-design.md)。
- **作者详细步骤**见 [docs/plugin-development.md](docs/plugin-development.md) §9；社区仓库内另有 `submissions/README.md`、`reviews/README.md`、`docs/submission-guide.md`、`docs/review-policy.md`。

需要私有分发时，作者可按 [registry/README.md](registry/README.md) 与 `cmd/pluginsign -kind index` 自建索引并自行签名，客户端通过 `plugin_index_url` / `plugin_index_keys` 配置信任该索引。

> 说明：索引签名只证明索引内容由对应私钥签发，不证明插件代码安全；插件以当前用户权限运行，`permissions` 仅用于告知，不是沙箱。CI 会执行 `go vet`、`go test`、官方索引 `plugincheck` 与示例索引 `plugincheck`。

## 密钥管理

| 密钥 | 本地路径（不入库） | 用途 |
| --- | --- | --- |
| 官方索引私钥 | `keys/registry-index.key` | 签 `registry/index.sig.json`（`key_id=official`），是插件市场信任根 |
| 官方作者私钥 | `keys/registry-official-author.key` | 签官方插件 `harness-plugin.json` |
| 示例作者私钥 | `keys/registry-example-author.key` | 签 `example-echo` 示例插件 |
| 社区索引私钥 | `keys/community-index.key`（维护者本地离线保管） | 签社区仓库 `index.sig.json`（`key_id=community`）；不属于本仓库信任根，绝不提交、不进 CI |

约定：

- `keys/` 不入库（见 `.gitignore`），私钥只保存在离线安全备份/密钥库中，禁止贴到聊天、日志或命令行历史。
- `scripts/build-registry.ps1` 在缺少密钥时会直接失败；只有显式传 `-GenKeys` 才会生成新密钥（会使旧客户端无法验证新索引）。
- `registry/trust/index.pub` 必须与主仓库客户端 `pkg/plugin` 的 `OfficialIndexPubkey` **完全一致**。这是跨仓库同步义务：轮换官方索引密钥或修改任一侧后，必须同步另一侧并发布新版客户端，旧客户端不会接受新索引。
- 社区仓库 `registry/trust/index.pub` 必须与主客户端内置的社区公钥完全一致，规则与 official 相同；在任何客户端固定该公钥之前必须定稿社区密钥，定稿后轮换需发新版客户端。
- `registry/trust/index.keys` 是 `plugincheck`/`submissioncheck` 使用的公钥表（`official=<base64>`），同样必须与 `index.pub` 保持一致。
- 索引结构 `schema_version=1` 已冻结；任何结构变更必须两仓协同发布，先由客户端支持新版本，再切换索引。

## 本地验证

需要 Go 1.20.14（与主仓库客户端 CI 对齐）：

```powershell
go mod tidy
go build ./...
go vet ./...
go test ./...
go run ./cmd/plugincheck -index registry/index.json -packages registry/plugins -keys registry/trust/index.keys -offline
go run ./cmd/plugincheck -index docs/examples/index.json -packages docs/examples -keys docs/examples/keys/index.keys -offline
```

`cmd/submissioncheck`（`-extra-index` / `-reviews`）由社区仓库 CI 复用，用法与截图见社区仓库 `docs/review-policy.md` 与 [docs/market-split-design.md](docs/market-split-design.md)。

`plugins/` 下每个插件是独立 Go module，不会被根目录 `go vet ./...` / `go test ./...` 覆盖；修改插件源码后需进入对应目录运行 `go test ./...` 与 `build.ps1`。

更多细节见 `docs/plugin-development.md`、`docs/plugin-spec.md`、`docs/plugin-review-checklist.md`、`docs/market-split-design.md` 与 `docs/client-multi-source-contract.md`。
