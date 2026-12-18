# CLI JSON Schema 与黄金示例

> **文档定位**：`/v1` JSON 契约基准与 29 份黄金示例索引 · **契约版本**：`v1.3.4`（23 个冻结命令 / 24 个 `/v1` schema） · **权威规范**：[`CLI_SCHEMA.md`](../CLI_SCHEMA.md) · [`ERROR_CODES.md`](../ERROR_CODES.md) · [`contract.schema.json`](contract.schema.json)

本目录存放 CLI stdout JSON 的 `/v1` 黄金示例与机器可读的 JSON Schema Draft 2020-12 定义，
由 `internal/core/contracts`（`freeze_test.go`、`audit_contract_test.go`、`TestValidateExamples`、`TestGoldenExamplesCoverEveryFrozenCommand`、`TestAuditP1_SchemasReadmeMatchesFrozenCounts` 与 `TestGoldenExamplesValidateAgainstJSONSchema`）在 CI 中持续守护。

## 说明

- 全部 **23 个冻结命令** 与 **24 个 `data.schema`**（均为 `/v1`）均有对应样例，字段语义以 [`CLI_SCHEMA.md`](../CLI_SCHEMA.md) 为准，错误码以 [`ERROR_CODES.md`](../ERROR_CODES.md) 为准；
- `provider-resolve.example.json` 展示自定义 direct 模式的完整 pin 形状（SHA-256 为示例占位值）；

  所有样例均通过字段级校验（HTTPS、SHA-256、RFC 3339、枚举与 nonfree 不可再分发约束）。

## 黄金示例清单（共 29 份）

| 分组 | 示例文件 |
|---|---|
| **基础与自更新** | [`version.example.json`](examples/version.example.json) · [`update.example.json`](examples/update.example.json) · [`doctor.example.json`](examples/doctor.example.json) · [`error.example.json`](examples/error.example.json) |
| **探测、验证与预检** | [`detect.example.json`](examples/detect.example.json) · [`validate.example.json`](examples/validate.example.json) · [`hardware.example.json`](examples/hardware.example.json) · [`preflight.example.json`](examples/preflight.example.json) |
| **能力查询（6 份）** | [`capabilities.example.json`](examples/capabilities.example.json) · [`capability-list.example.json`](examples/capability-list.example.json) · [`capability-help.example.json`](examples/capability-help.example.json) · [`capabilities-inspect.example.json`](examples/capabilities-inspect.example.json) · [`capabilities-batch.example.json`](examples/capabilities-batch.example.json) · [`capabilities-check-args.example.json`](examples/capabilities-check-args.example.json) |
| **渠道、下载与安装** | [`provider-list.example.json`](examples/provider-list.example.json) · [`provider-add.example.json`](examples/provider-add.example.json) · [`provider-resolve.example.json`](examples/provider-resolve.example.json) · [`artifact.example.json`](examples/artifact.example.json) · [`install.example.json`](examples/install.example.json) · [`uninstall.example.json`](examples/uninstall.example.json) · [`upgrade.example.json`](examples/upgrade.example.json) · [`one-key-install-ffmpeg.example.json`](examples/one-key-install-ffmpeg.example.json) · [`one-key-uninstall-ffmpeg.example.json`](examples/one-key-uninstall-ffmpeg.example.json) |
| **环境与事务日志** | [`env-status.example.json`](examples/env-status.example.json) · [`env-set.example.json`](examples/env-set.example.json) · [`env-unset.example.json`](examples/env-unset.example.json) · [`env-rollback.example.json`](examples/env-rollback.example.json) · [`journal-list.example.json`](examples/journal-list.example.json) · [`journal-action.example.json`](examples/journal-action.example.json) |
