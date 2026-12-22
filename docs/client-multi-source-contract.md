# 主客户端多源接口契约（Official / Community）

> 面向主客户端仓库（WIN7Harness）的实施契约。官方插件仓库只负责交付本契约与社区侧配套（社区仓库脚手架、`submissioncheck -extra-index/-reviews`、`registryadmin publish`）；客户端代码变更在主仓库另开会话按本文实施。
> 信任域定义、密钥表与 review schema 见 [`market-split-design.md`](market-split-design.md)。

## 1. 内置源表

| source_id | 索引 URL | 内置公钥 | key_id | 默认状态 |
| --- | --- | --- | --- | --- |
| `official` | `https://raw.githubusercontent.com/zarakane1337-arch/WIN7Harness-Official-Plugins/main/registry/index.json`（现有 `DefaultIndexURL`，不变） | `pkg/plugin.OfficialIndexPubkey`（现有，不变） | `official` | 默认启用 |
| `community` | `https://raw.githubusercontent.com/zarakane1337-arch/WIN7Harness-Community-Plugins/main/registry/index.json`（社区仓库建仓后生效） | 社区仓库 `registry/trust/index.pub`（`key_id=community`） | `community` | 初始 **opt-in**（用户显式开启前不拉取、不展示） |

- 官方索引 URL、内置公钥与 `schema_version=1` 全部不动；拆分对旧客户端零影响。
- 社区 URL/公钥在最终发版前以社区仓库实际内容为准；公钥一旦随客户端发布即固定，轮换需发新版客户端（与 official 同规）。

## 2. 按源隔离缓存

- 索引缓存目录：`plugins/.index/<source_id>/`（每个源独立保存 `index.json`、`index.sig.json`、`meta.json`）。现有单源缓存迁移或映射为 `plugins/.index/official/`。
- 每个源独立验签、独立记录 `key_id` / `verified` / ETag / Last-Modified；一个源失败（离线、验签失败、HTTP 错误）不得影响另一个源。
- 某源的缓存只能由其内置公钥验签；不得跨源复用缓存或签名。
- 缓存回退规则与现有官方源一致：只有已验签缓存可用于离线/失败回退。

## 3. key_id 保留与禁止覆盖

- 保留 key_id：`official`、`community`，禁止通过用户配置 `plugin_index_keys` 或任何运行时选项（`IndexOptions.Keys` 等）覆盖。
- 现有 `TrustedIndexKeys` 已忽略 `official` 配置项（大小写不敏感）；需同样忽略 `community`，并保持大小写不敏感判断。
- 索引验签只接受内置源表里的 `source_id` / key_id 与其对应公钥；未知 key_id 一律拒绝。
- 开发模式 `allow_unsigned` 不得用于社区源的默认路径。

## 4. 同 ID 跨源冲突：official 优先

- 合并多源视图时，同一插件 ID 同时出现在 `official` 与 `community`：只展示、解析、安装 `official` 条目；社区条目被忽略并记录诊断信息。
- 依赖解析（主仓库 SPEC-009 已支持跨索引源检查，验证即可）：在多源合并视图下优先在 `official` 解析；同一 ID 不得从 `community` 取得与 `official` 冲突的版本；需补多源视图的跨源依赖测试。

## 5. UI 来源标签

- 市场列表、详情与安装确认必须标注来源：**官方**（official）与**已审核社区**（community）。
- 来源标签不得暗示社区插件经过官方签名：社区索引由 community 密钥签名，插件包由作者自签。
- 关闭 community 源（opt-in 未开启）时不展示任何社区条目，也不发起社区索引请求。

## 6. 公钥同步义务

- 社区仓库 `registry/trust/index.pub` ↔ 主客户端内置社区公钥必须完全一致；与 official 同规，在主客户端测试中强制一致（对应现有 `TestOfficialTrustFilesMatch` 模式）。
- 社区仓库 `registry/trust/index.keys`（`community=<base64>`）与 `index.pub` 必须一致；由社区仓库 CI 与维护者检查保证。
- 客户端内置源表测试：official/community 的 URL、公钥、key_id 与默认启用状态（community 为 opt-in）。

## 7. 发布顺序

1. 先发版客户端：内置 official + community 源表、按源隔离缓存、official 优先、来源标签；community 默认 opt-in。
2. 再创建 GitHub 社区仓库、推送 `community-bootstrap` 分支为 `main`，随后对用户开放社区通道。
3. 旧客户端不受影响（继续只读官方源）。

## 8. 验收清单（主客户端）

- [ ] 内置源表与 §1 一致，community 默认 opt-in
- [ ] `plugins/.index/<source_id>/` 按源隔离缓存与验签，互不影响
- [ ] `official` / `community` 均不可被配置覆盖
- [ ] 同 ID 跨源冲突 official 优先并记录诊断
- [ ] 跨源依赖解析在多源视图下正确（SPEC-009 能力验证）
- [ ] UI 来源标签区分「官方 / 已审核社区」
- [ ] 社区公钥与社区仓库 `registry/trust/index.pub` 的同步测试强制一致
