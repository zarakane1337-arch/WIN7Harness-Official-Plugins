# 官方插件索引

这个目录是 WIN7 Harness 官方插件市场的静态索引和信任根。客户端只接受签名索引；索引签名使用 `key_id=official` 的 Ed25519 公钥，公钥内置在客户端源码的 `pkg/plugin.OfficialIndexPubkey`。

## 目录

```text
registry/
├─ index.json                 # 官方索引（提交）
├─ index.sig.json             # 索引签名，key_id=official（提交）
├─ trust/
│  ├─ index.pub               # 官方索引公钥（提交）
│  ├─ index.keys              # official=BASE64，供 plugincheck 使用（提交）
│  ├─ example-author.pub      # 示例插件作者公钥（提交）
│  └─ official-author.pub     # 官方插件作者公钥（提交）
├─ reviews/                   # 审核记录（<id>/<version>.json，见 reviews/README.md）
├─ submissions/               # 社区插件提交队列（<id>/<version>/<zip>，见 submissions/README.md）
└─ plugins/
   ├─ example-echo-1.0.0.zip  # 示例插件包（提交；含 amd64+386 双架构和 run.cmd，已 yank）
   ├─ csv-tools-0.1.0.zip     # 官方 CSV 工具插件
   ├─ excel-tools-0.1.0.zip   # 官方 Excel 工具插件
   ├─ hash-verify-0.1.0.zip   # 官方 SHA256 清单插件
   ├─ image-tools-0.1.0.zip   # 官方图片处理插件
   ├─ json-tools-0.1.0.zip    # 官方 JSON 工具插件
   ├─ log-analyzer-0.1.0.zip  # 官方日志分析插件
   ├─ pdf-tools-0.2.0.zip     # 官方 PDF 工具插件
   └─ text-encode-0.1.0.zip   # 官方文本编码插件
```

## 源码与发布状态

> 以 [`registry/index.json`](index.json) 为单一事实来源；可用 `go run ./cmd/registryadmin list` 查看当前索引中的实时版本与 yank 状态。

| 插件 ID | 源码位置 | 索引版本 | 状态 | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| `csv-tools` | `plugins/csv-tools/` | `0.1.0` | 已发布（active） | CSV 统计、转换与清洗 |
| `excel-tools` | `plugins/excel-tools/` | `0.1.0` | 已发布（active） | Excel `.xlsx`/`.xlsm` 读写与排版 |
| `hash-verify` | `plugins/hash-verify/` | `0.1.0` | 已发布（active） | SHA256 清单生成与校验 |
| `image-tools` | `plugins/image-tools/` | `0.1.0` | 已发布（active） | 图片信息、转换、缩放与压缩 |
| `json-tools` | `plugins/json-tools/` | `0.1.0` | 已发布（active） | JSON 格式化、路径取值与对比 |
| `log-analyzer` | `plugins/log-analyzer/` | `0.1.0` | 已发布（active） | 日志聚合摘要与正则检索 |
| `pdf-tools` | `plugins/pdf-tools/` | `0.2.0` | 已发布（active） | PDF 合并/拆分/压缩/读取 |
| `text-encode` | `plugins/text-encode/` | `0.1.0` | 已发布（active） | 文本编码检测与转换 |
| `example-echo` | `docs/examples/plugin-src/` | `1.0.0` | 已撤销（yanked） | 市场链路冒烟示例，不在市场展示 |
| `asr-cloud` | `plugins/asr-cloud/` | 未入索引 | 仅源码（未发布） | 云端语音转写服务插件 |
| `asr-vosk` | `plugins/asr-vosk/` | 未入索引 | 仅源码（未发布） | 本地离线 Vosk 语音转写插件（386） |

私钥只放在仓库外或被 `.gitignore` 忽略的 `keys/` 目录：

```text
keys/
├─ registry-index.key          # 官方索引签名私钥，绝不提交
├─ registry-example-author.key # 示例作者私钥，绝不提交
└─ registry-official-author.key # 官方插件作者私钥，绝不提交
```

> 本目录里的 `example-echo` 只是市场链路冒烟用例，不是生产插件（已 yank，不再在市场中展示）。它用 `cmd.exe` 选择 amd64/386 两个内置 MCP 服务，所以同一个 ZIP 可在两种架构上安装。
>
> 当前公钥指纹（2026-12-21 轮换）：官方索引 `fdd9c6766200e762`，示例作者 `e59b3a3068cdfee7`，官方作者 `b6e9e654c3b21974`。

## 默认地址

客户端默认索引地址：

```text
https://raw.githubusercontent.com/zarakane1337-arch/WIN7Harness-Official-Plugins/main/registry/index.json
```

国内镜像暂缓，新 Gitee 镜像仓库建立后恢复（客户端当前已关闭镜像回退）。

索引里的插件下载地址也必须使用可公开访问的 HTTPS 地址；当前示例指向：

```text
https://raw.githubusercontent.com/zarakane1337-arch/WIN7Harness-Official-Plugins/main/registry/plugins/example-echo-1.0.0.zip
```

## 重新签名与初始化示例索引

日常维护（新增插件版本、撤销版本或仅重新签名）请使用 `cmd/registryadmin`（见下方「维护工具」），**不要**直接运行 `scripts/build-registry.ps1`：

```powershell
# 仅使用当前官方索引私钥重新签名 registry/index.json
go run ./cmd/registryadmin sign -key keys\registry-index.key
```

`scripts/build-registry.ps1` 仅用于从零初始化或重置**仅含 `example-echo` 的示例索引**（需要 Go 1.20.14）。当 `registry/index.json` 已存在时，脚本默认拒绝执行以防止误删已发布插件；仅在确认要清空并重置索引时才显式传 `-ForceReset`：

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File scripts\build-registry.ps1 `
  -Go C:\go1.20.14\bin\go.exe -ForceReset
```

脚本会：

1. 检查 `registry/index.json` 是否已存在（存在且未传 `-ForceReset` 时直接中止）；
2. 读取 `keys/registry-index.key` 与 `keys/registry-example-author.key`（缺失时默认失败；只有显式 `-GenKeys` 才生成新密钥，**会导致旧客户端无法验证新索引**）；
3. 构建 amd64/386 示例 MCP 服务；
4. 生成 `harness-plugin.json`、作者签名、双架构 ZIP；
5. 重写仅含 `example-echo` 的 `registry/index.json`，用 `key_id=official` 签名；
6. 用 `cmd/plugincheck -offline` 自检索引、整包 SHA256、作者公钥和依赖。

发布前必须确认：

```powershell
go run ./cmd/plugincheck -index registry\index.json `
  -packages registry\plugins -keys registry\trust\index.keys -offline
```

## 本地验证

`plugincheck` 只校验索引/签名/哈希；还要确认插件真的能启动并调用工具（使用 `cmd/plugine2e` 在隔离的 `WIN7HARNESS_HOME` 中跑 `install → enable → MCP stdio → disable → uninstall`，不联网、不修改仓库索引）：

```powershell
go run ./cmd/plugine2e `
  -zip registry\plugins\example-echo-1.0.0.zip `
  -id example-echo -tool echo -text hi

# 也可显式指定隔离目录 -home，或用 -args 传任意 JSON 对象参数：
go run ./cmd/plugine2e `
  -zip docs\examples\example-echo-1.0.0.zip `
  -id example-echo -tool echo -text hi `
  -home C:\win7h-go\w7h-e2e-official
```

Win7 上可分别用 amd64/386 构建的 `plugine2e.exe` 复测；`registry/plugins/example-echo-1.0.0.zip` 内的 `run.cmd` 会按架构选择对应 MCP 服务。

## 当前验证状态

- **本仓库当前可复现验证（Windows 宿主机，Go 1.20.14）**：
  - `go vet ./...`、`go test ./... -count=1` 全量通过。
  - `cmd/plugincheck` 离线校验 `registry/index.json`（8 个 active + 1 个 yanked）与 `docs/examples/index.json` 均通过；`cmd/submissioncheck` 通过。
  - `cmd/plugine2e` 对 `docs/examples/example-echo-1.0.0.zip` 与 `registry/plugins/example-echo-1.0.0.zip` 均跑通 `install → enable → echo:hi → disable → uninstall`。
- **历史验证记录（2026-12，主程序客户端与 Win7 VM）**：
  - 2026-12-10：`plugincheck` 对 `index.json` + `index.sig.json` + ZIP 通过（`key_id=official`）；Windows 11 宿主机 amd64/386（WOW64）生命周期与客户端默认 raw URL 拉取验签通过。
  - 2026-12-11：Win7 SP1 x64 VM 上 amd64 与 386（WOW64）生命周期全步通过；通过 NAT 宿主地址 `10.0.2.2` 本地镜像完成在线拉取与断网缓存验证。
  - 2026-12-21：轮换索引/作者密钥（三把新钥），重签并重建所有已发布插件 ZIP 与索引；`example-echo` 保持 `yanked=true`；新增 `excel-tools 0.1.0`。
- **尚未完成的外部验证**：
  - Win7 SP1 真机/VM 上对默认 GitHub 公网 raw URL 的直连可达性（此前受 VM DNS/网络限制，非验签失败）以及当前 `cmd/plugine2e` 在 Win7 真机的复测。

## 维护工具

`cmd/registryadmin` 直接改索引并重新签名（不会上传）：

```powershell
go run ./cmd/registryadmin add `
  -zip registry\plugins\example-echo-1.0.0.zip `
  -download https://raw.githubusercontent.com/zarakane1337-arch/WIN7Harness-Official-Plugins/main/registry/plugins/example-echo-1.0.0.zip `
  -key keys\registry-index.key

go run ./cmd/registryadmin yank -id example-echo -version 1.0.0 -key keys\registry-index.key
go run ./cmd/registryadmin sign -key keys\registry-index.key
go run ./cmd/registryadmin list
```

`add` 会从 ZIP 读取清单与作者签名，校验作者签名，计算整包 SHA256/size，再写 `index.json` 和 `index.sig.json`。`-key-id` 默认 `official`；使用官方 key_id 时会校验私钥指纹与内置公钥一致。

社区插件发布必须带 `-review registry/reviews/<id>/<version>.json`：写索引前复核审核记录为 `decision=approved` 且未 `yanked`，记录 `sha256` 与 ZIP 实际哈希一致、`author_pubkey` 与包内作者签名公钥一致，任一不符拒绝写入索引（防审核后换包）。官方插件从 `plugins/` 源码构建发布时沿用不带 `-review` 的现有流程。

## 审核记录（reviews/）

`reviews/<id>/<version>.json` 留档每个社区插件版本的审核结论（`approved` / `rejected`），绑定 ZIP `sha256` 与作者公钥 `author_pubkey`；审核通过后由维护者写入，并与 ZIP 归位到 `plugins/`、索引更新同 PR 提交。目录约定、字段约束与写入时机见 [reviews/README.md](reviews/README.md)，安全设计见 [docs/marketplace-security-design.md](../docs/marketplace-security-design.md)。

## Registry 服务（MVP）

`cmd/registryserve` 提供上传/审核/审计的最小后端；它不持有索引私钥。

### 本地开发启动示例（仅限本机测试）

```powershell
# 警告：-admin-token dev-token 仅用于本机开发/自动化测试，严禁用于生产环境！
go run ./cmd/registryserve `
  -addr 127.0.0.1:8092 `
  -data registry-data `
  -public registry `
  -public-url https://your.host/registry `
  -admin-token dev-token `
  -maintainers your-github-login
```

### 生产部署安全要求

- **凭据与认证**：禁止使用 `dev-token` 或弱口令；生产环境优先使用 GitHub OAuth，通过环境变量 `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET` 注入（避免密钥进入命令行历史或进程列表），若启用 `-admin-token` 必须使用高熵随机密钥并妥善保管。
- **传输安全与网络隔离**：`registryserve` 本身仅监听明文 HTTP，生产必须仅绑定 `127.0.0.1` 并置于启用 HTTPS/TLS 的反向代理（如 Nginx/Caddy）之后，`-base-url` 与 `-public-url` 必须使用 `https://`。
- **防滥用与内容检查**：保持每 IP 限流（`-rate-limit`，默认 `120`）开启，建议配置 `-scanner-exe` 接入病毒/内容扫描，并根据团队规模设置 `-required-approvals` 与 `-review-sla`。
- **数据备份与离线签名**：定期停服执行 `-backup` 备份 `registry-data` 与公开目录并异地保存；官方索引私钥始终离线保存，由 `cmd/registryadmin` 单独签发，绝不部署在 `registryserve` 宿主机上。

- 上传：`POST /api/v1/submissions`（multipart `zip`，Authorization: Bearer）；同版本默认拒绝，维护者可用 `replace=1`、`replace_reason`、`expected_sha256` 显式替换
- 列表/详情：`GET /api/v1/submissions`
- 审核：`POST /api/v1/submissions/{id}/review`，JSON `{"decision":"approve","reason":"..."}`
- 审计：`GET /api/v1/audit`
- SLA 队列/指标：`GET /api/v1/queue`、`GET /api/v1/metrics`（配置 `-review-sla 168h`）
- 审核通过只把包放进 `plugins/` 并写 `pending.json`；之后由维护者写入审核记录（`registry/reviews/<id>/<version>.json`）并用 `registryadmin add -review` 更新并签名索引。
- GitHub OAuth 需配置 `-github-client-id` / `-github-client-secret` / `-base-url`，或设置 `GITHUB_CLIENT_ID` / `GITHUB_CLIENT_SECRET`（推荐，避免密钥进命令行历史）；当前 MVP 也支持 Bearer token 做本地与自动化。
- 已带每 IP 限流、上传大小限制、可配置扫描钩子（`-scanner-exe` / `-scanner-args`）和备份/恢复：

  ```powershell
  # 停服务后备份 / 恢复
  go run ./cmd/registryserve -backup D:\backup\registry-20261211.zip
  go run ./cmd/registryserve -restore D:\backup\registry-20261211.zip
  ```

- 病毒/内容扫描钩子：`-scanner-exe` 指定外部扫描程序、`-scanner-args` 传参（`%FILE%` 替换为待检 ZIP 的绝对路径；未写 `%FILE%` 时自动把路径追加到参数末尾）。扫描程序非零退出码即拒绝上传，单次超时 2 分钟；不配置则不做内容扫描。例如接入 ClamAV：

  ```powershell
  go run ./cmd/registryserve -scanner-exe "C:\Program Files\ClamAV\clamscan.exe" -scanner-args "--no-summary --stdout %FILE%"
  ```

- 多审核者用 `-required-approvals N` 配置（默认 1）；GitHub OAuth 已于 2026-12-12 用真实账号联调成功。
- 显式替换同样要过多审核者；审核通过时旧包归档到 `replaced/`，`pending.json` 会记录旧/新 SHA256 和原因。

## 新增插件

1. 按 [插件开发指南](../docs/plugin-development.md) 打包并签名；作者私钥不能入库。
2. 把 ZIP 放到 `registry/plugins/`（或你自己的 HTTPS 托管），记下 SHA256 和 size。
3. 运行 `go run ./cmd/registryadmin add -zip registry\plugins\<id>-<version>.zip -download <HTTPS地址> -key keys\registry-index.key` 写入索引并重签 `index.sig.json`（若手动编辑了 `registry/index.json`，可用 `go run ./cmd/registryadmin sign -key keys\registry-index.key` 重新签名）。
4. 跑 `plugincheck`，提 PR 并附 [审核清单](../docs/plugin-review-checklist.md) 要求的证据。
5. 合并后确认新仓库 GitHub raw 地址可访问（国内镜像暂缓，新 Gitee 镜像仓库建立后恢复；客户端当前已关闭镜像回退）；客户端只缓存**已验签**索引。

## 密钥管理

- 官方索引私钥是插件市场的信任根：泄露后可签发恶意索引。必须离线备份，最好放 CI secret 或硬件密钥库。
- `registry/trust/index.pub` 与 `pkg/plugin/index.go` 的 `OfficialIndexPubkey` 必须完全一致；`go test ./pkg/plugin -run TestOfficial` 会检查。
- `plugincheck` 的 `-keys`/`-key` 不能用不同值覆盖内置 `official` 公钥：`official` 只接受与 `pkg/plugin.OfficialIndexPubkey` 相同的值，其余 `key_id` 照旧。
- 轮换索引密钥需要发布新版客户端内置新公钥；旧客户端无法验证新索引，这是 Ed25519 信任根的预期行为。
- 作者私钥泄漏只影响该插件发布者，轮换后同 ID 升级会要求用户显式确认发布者变更。

## 安全边界

索引签名只证明“索引内容由官方私钥签发”，不证明插件代码安全。插件仍以当前用户权限运行，`permissions` 只是告知；市场审核、整包 SHA256 和作者签名共同构成供应链信任链，但不是沙箱。
