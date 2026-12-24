# 插件提交目录

这里接收社区提交到官方插件市场的插件包。维护者在插件市场控制台（WIN7Harness-PluginConsole）审核，审核结论留档在 [`registry/reviews/`](../reviews/README.md)；审核通过后由维护者写入审核记录并用官方索引私钥签名并入官方索引发布（单一信任根设计见 [`docs/marketplace-security-design.md`](../../docs/marketplace-security-design.md)）。

## 目录约定

```text
registry/submissions/
└─ <plugin-id>/
   └─ <version>/
      └─ <plugin-id>-<version>.zip    # 恰好一个 ZIP
```

- `<plugin-id>` / `<version>` 必须与 ZIP 根清单 `harness-plugin.json` 的 `id` / `version` 完全一致。
- ZIP 根目录必须包含清单和作者签名 `plugin.sig.json`（市场提交必须签名）。
- 不要在提交里放私钥、`keys/`、构建产物以外的临时文件。
- 审核记录不在本目录，而在 [`registry/reviews/`](../reviews/README.md)（`reviews/<id>/<version>.json`）：社区作者不写审核记录。

## 提交前自检

```powershell
go run ./cmd/submissioncheck `
  -submissions registry/submissions `
  -index registry/index.json `
  -keys registry/trust/index.keys `
  -reviews registry/reviews
```

工具只做只读检查，不会安装或运行插件：

- ZIP 条目安全（路径穿越、符号链接、重复条目）与数量/大小/压缩比限额
- 清单严格解析、`mcp` 路径与权限白名单
- 清单 Ed25519 验签，输出作者公钥指纹
- 目录 ID/版本与清单一致性、跨目录重复提交
- 与已上架索引比对：同版本不得重复上架；同 ID 发布者公钥变化会被拒绝，需要维护者显式确认
- `-reviews` 提供时校验审核记录（`registry/reviews/<id>/<version>.json`）：存在则必须与包的 `id`/`version`/`sha256`/`author_pubkey` 一致且 `decision=approved`，否则报错；记录缺失只警告（审核发生在提交之后）；记录 JSON 无效报错
- `-keys` 提供时校验官方索引签名

CI 会对每个 PR 运行同一工具（带 `-reviews registry/reviews`），并产出 `submission-report.json` 工件。

## 审核与发布

1. 维护者在待审队列查看检查结果、权限声明、发布者指纹与版本差异，按 [`docs/plugin-review-checklist.md`](../../docs/plugin-review-checklist.md) 审核。
2. 通过：在发布 PR 中写入审核记录 `registry/reviews/<id>/<version>.json`（`decision=approved`，格式见 [`registry/reviews/README.md`](../reviews/README.md)），把 ZIP 从本目录归位到 `registry/plugins/<id>-<version>.zip` 并移除本目录对应提交（同版本进入索引后提交目录会触发「不能重复上架」），随后用 `registryadmin add -review registry/reviews/<id>/<version>.json ...` 更新并签名 `index.json`（`key_id=official`）；`-review` 会复核记录与 ZIP 一致，防止审核后换包。
3. 拒绝或要求修改：不合并 PR，维护者在 PR 留下模板化评论；最终拒绝时把 `decision=rejected` 的审核记录留档到 [`registry/reviews/`](../reviews/README.md)（附 `notes` 说明理由）。记录留档后该版本号即关闭，作者修订后需递增版本号重新提交。
4. 撤下（yank）：沿用 `registryadmin yank` 规则，并把对应审核记录的 `yanked` 置为 `true`；发布者公钥变更按现有规则由维护者显式确认。

发布者变更、yank 与下架都由维护者在控制台记录到审计日志。
