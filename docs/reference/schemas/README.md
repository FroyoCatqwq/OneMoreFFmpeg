# CLI Schema 与黄金示例（v1.4 契约 v2 现行 / v1 归档）

- **适用版本**：`v1.4.0-pre10`
- **相关规范**：[`CLI_SCHEMA.md`](../CLI_SCHEMA.md) · [`ERROR_CODES.md`](../ERROR_CODES.md) · [`WHERE_EXPRESSIONS.md`](../WHERE_EXPRESSIONS.md)

## 1. v1.4 现行契约 v2（`omf.*/v2`）

自 `v1.4.0-pre4` 起，CLI 已全面切换为 **Data Contract v2**（`--output-format json|ndjson|cbor|cbor-seq`）。

源码真源位于 `internal/core/contractv2/{schema,cddl,testdata}/`，本目录 `v2/` 为文档站同步镜像：

| 文件 | 格式 | 说明 |
|---|---|---|
| [`v2/envelope_v2.schema.json`](v2/envelope_v2.schema.json) | JSON Schema Draft 2020-12 | 单对象信封规范（`omf.<domain>/v2` 与 `omf.error/v2`） |
| [`v2/stream_frame_v2.schema.json`](v2/stream_frame_v2.schema.json) | JSON Schema Draft 2020-12 | 流式帧规范（`omf.stream/v2`：`meta` / `item` / `end` / `error`） |
| [`v2/contract_v2.cddl`](v2/contract_v2.cddl) | RFC 8610 CDDL | 确定性 CBOR / CBOR-Seq 二进制线协议定义 |
| [`v2/vectors_v2.json`](v2/vectors_v2.json) | 跨语言黄金向量 | Go 与 Python 共享的 v2 信封、错误与流式帧校验向量 |

## 2. 历史 v1 契约归档（`v1.3.x`）

旧版 `--json`（`onemoreffmpeg.result/v1`）已在 `v1.4.0-pre4` 移除。

以下内容仅作 `v1.3.x` 历史兼容查阅保留：

- JSON Schema：[`contract.schema.json`](contract.schema.json)
- 字段说明：[`CONTRACT_SCHEMA.md`](CONTRACT_SCHEMA.md) · [`archive/CLI_SCHEMA_V1.md`](../archive/CLI_SCHEMA_V1.md)
- 全部 29 份 v1 黄金示例：直接浏览目录 [`examples/`](examples/)（不再逐个枚举文件）。
