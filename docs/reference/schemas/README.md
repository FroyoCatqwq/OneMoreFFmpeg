# CLI Schema 与黄金示例（v1.4 契约 v2 现行 / v1 归档）

> **文档定位**：v1.4 契约 v2（`omf.*/v2`）机器可读规范与历史 v1（`v1.3.x`）29 份黄金示例归档索引 · **现行版本**：`v1.4.0-pre4` · **权威规范**：[`CLI_SCHEMA.md`](../CLI_SCHEMA.md) · [`ERROR_CODES.md`](../ERROR_CODES.md) · [`WHERE_EXPRESSIONS.md`](../WHERE_EXPRESSIONS.md)

## 1. v1.4 现行契约 v2（`omf.*/v2`）规范与黄金向量

自 `v1.4.0-pre4` 起，CLI 已全面切换为 **Data Contract v2**（`--output-format json|ndjson|cbor|cbor-seq`，`--detail compact|standard|full`），由 `internal/core/contractv2`（`jsonschema/v6`）与 Python `test_contract_v2_vectors.py` 在 CI 中持续守护：

| 文件 | 格式 | 说明 |
|---|---|---|
| [`v2/envelope_v2.schema.json`](v2/envelope_v2.schema.json) | JSON Schema Draft 2020-12 | 单对象信封规范（`omf.<domain>/v2` 成功信封与 `omf.error/v2` 错误信封，启用 `additionalProperties: false`） |
| [`v2/stream_frame_v2.schema.json`](v2/stream_frame_v2.schema.json) | JSON Schema Draft 2020-12 | 流式帧规范（`omf.stream/v2`：`meta` / `item` / `end` / `error`，单调 `seq >= 1`） |
| [`v2/contract_v2.cddl`](v2/contract_v2.cddl) | RFC 8610 CDDL | 确定性 CBOR / CBOR-Seq 二进制线协议定义（对应 `fxamacker/cbor/v2` 与 Python `cbor2`） |
| [`v2/vectors_v2.json`](v2/vectors_v2.json) | 跨语言黄金向量 | Go 与 Python 共享的 v2 信封、错误与流式帧一致性校验向量 |

源码权威真源位于 `internal/core/contractv2/{schema,cddl,testdata}/`，`docs/reference/schemas/v2/` 为文档站同步镜像。

---

## 2. 历史 v1 契约归档（`v1.3.x`，归档保留）

> **归档说明**：旧版 `--json`（`onemoreffmpeg.result/v1` / `onemoreffmpeg.error/v1`）已在 `v1.4.0-pre4` 正式移除。以下保留 `v1.3.x` 冻结契约的 JSON Schema（[`contract.schema.json`](contract.schema.json)）、字段说明（[`CONTRACT_SCHEMA.md`](CONTRACT_SCHEMA.md)、[`archive/CLI_SCHEMA_V1.md`](../archive/CLI_SCHEMA_V1.md)）及全部 29 份黄金示例，供历史版本集成查阅并由 `internal/core/contracts` 回归守护。

- 全部 **23 个冻结命令** 与 **24 个 `data.schema`**（均为 `/v1`）均有对应归档样例，字段语义归档见 [`archive/CLI_SCHEMA_V1.md`](../archive/CLI_SCHEMA_V1.md)，错误码以 [`ERROR_CODES.md`](../ERROR_CODES.md) 为准；
- `provider-resolve.example.json` 展示自定义 direct 模式的完整 pin 形状（SHA-256 为示例占位值）；所有样例均通过字段级校验（HTTPS、SHA-256、RFC 3339、枚举与 nonfree 不可再分发约束）。

### 历史 v1 黄金示例清单（共 29 份）

| 分组 | 示例文件 |
|---|---|
| **基础与自更新** | [`version.example.json`](examples/version.example.json) · [`update.example.json`](examples/update.example.json) · [`doctor.example.json`](examples/doctor.example.json) · [`error.example.json`](examples/error.example.json) |
| **探测、验证与预检** | [`detect.example.json`](examples/detect.example.json) · [`validate.example.json`](examples/validate.example.json) · [`hardware.example.json`](examples/hardware.example.json) · [`preflight.example.json`](examples/preflight.example.json) |
| **能力查询（6 份）** | [`capabilities.example.json`](examples/capabilities.example.json) · [`capability-list.example.json`](examples/capability-list.example.json) · [`capability-help.example.json`](examples/capability-help.example.json) · [`capabilities-inspect.example.json`](examples/capabilities-inspect.example.json) · [`capabilities-batch.example.json`](examples/capabilities-batch.example.json) · [`capabilities-check-args.example.json`](examples/capabilities-check-args.example.json) |
| **渠道、下载与安装** | [`provider-list.example.json`](examples/provider-list.example.json) · [`provider-add.example.json`](examples/provider-add.example.json) · [`provider-resolve.example.json`](examples/provider-resolve.example.json) · [`artifact.example.json`](examples/artifact.example.json) · [`install.example.json`](examples/install.example.json) · [`uninstall.example.json`](examples/uninstall.example.json) · [`upgrade.example.json`](examples/upgrade.example.json) · [`one-key-install-ffmpeg.example.json`](examples/one-key-install-ffmpeg.example.json) · [`one-key-uninstall-ffmpeg.example.json`](examples/one-key-uninstall-ffmpeg.example.json) |
| **环境与事务日志** | [`env-status.example.json`](examples/env-status.example.json) · [`env-set.example.json`](examples/env-set.example.json) · [`env-unset.example.json`](examples/env-unset.example.json) · [`env-rollback.example.json`](examples/env-rollback.example.json) · [`journal-list.example.json`](examples/journal-list.example.json) · [`journal-action.example.json`](examples/journal-action.example.json) |
