# 预览版变更日志（1.4.x）

> 本文件记录 `v1.4.x` 系列的所有预览版（`pre*`）。稳定版见 [`../../stable/1.3/CHANGELOG.md`](../../stable/1.3/CHANGELOG.md)。
>
> **重大变更提醒（v1.3 用户必读）**：`v1.4` 属于架构与数据契约大版本升级，包含不兼容变更。**所有 `v1.3.x` 用户在升级到 `v1.4` 预览版或正式版时，均需要重新安装/更新可执行文件与本地缓存**；`jq` 与 `ripgrep` (`rg`) 保持为可选外部工具，如需使用请由用户自行安装并配置到系统 `PATH`。

## [1.4.0-pre3] - 2026-12-18

### 修复（Fixed）
- **人类可读文本视图全面接入 v2 过滤与分页管线（`internal/cli/v2_human.go`、`internal/cli/json.go`）**：修复 `--output-format text`（及默认文本输出）忽略 `--where`、`--limit`、`--cursor`、`--detail compact|standard|full` 与 `--output <path>` 的问题；现在 `capabilities`、`provider list`、`detect`、`hardware`、`preflight`、`validate`、`doctor`、`journal list`、`capabilities check-args` 在人类可读文本视图下均可正常过滤、分页（含 `cursor: <next>` 翻页提示）与原子写文件，并能与 `--match`、`--flags`、`--compact` 无缝组合。
- **修复 `compact` 投影与 `--where` 顺序倒置 Bug（`internal/core/contractv2/projection.go`）**：修复 `ProjectSlice` 先按 `--detail compact` 裁剪字段再执行 `--where` 导致 `media_type` / `channels` / `description` / `flags` 为空而静默返回 0 条的缺陷；现在统一先基于完整记录（`DetailFull`）评估 `--where`，再按目标 `--detail` 级别投影输出。
- **修复 `capabilities` 媒体类型推断错误（`internal/core/contractv2/projectors.go`）**：修复 `inferCapabilityMediaType` 仅凭首字母 `'D'` 将所有 `demuxers`（`"Demuxing supported"`）误判为 `media_type="data"`、以及 `codecs`（`"Decoding supported, ..., Video codec"`）无法识别 `video`/`audio`/`subtitle` 的问题。
- **严格 `--where` 字段校验与可用字段提示（`internal/core/contractv2/filter_meta.go`、`codec.go`、`v2_output.go`）**：新增 `CompileFilterForCommand` 按命令白名单 Schema 严格校验 `--where` 表达式字段名，输入未知字段（如 `provider list --where "flag == 'x'"`）立即返回 `OMF-E1001` 并附带该命令全部可用字段与 `expr` 示例；对不支持列表过滤的命令（如 `version`、`provider add`、`env`、`update`）显式拒绝 `--where`（返回 `OMF-E1001`）。
- **全命令补齐 v2 全局标志动态 Shell 补全（`internal/cli/completion_values.go`）**：为 `--output-format`（`text|json|ndjson|cbor|cbor-seq`）、`--detail`（`compact|standard|full`）、`--limit` 以及按当前子命令动态生成的 `--where` 字段与 `expr` 示例补齐动态自动补全（修复 `one-more-ffmpeg provider list --output-format` 等子命令无法 Tab 补全的问题）。

### 测试（Tests）
- 新增 Go 单元测试 `internal/cli/v2_human_and_completion_test.go`（覆盖文本视图过滤/分页/原子输出、`compact`+`--where`、未知字段提示与非过滤命令拦截、子命令动态补全）。
- 新增模块化 Python 3.15 E2E 测试 `test/e2e/test_contract_v2_human_and_completion_e2e.py`（12 项新增用例，Contract v2 E2E 总计 64/64 通过）。

### 升级说明（Upgrade Notes）
- 本版本为 `v1.4.0` 第三个预览版（仅发布在 `master` 分支与 GitHub Pre-Release，`stable` 分支仍保持在 `v1.3.5`）。
- 已有 `v1.3.x` 或 `v1.4.0-pre1/pre2` 用户可通过重新下载对应平台产物或执行 `one-more-ffmpeg update --prerelease --apply` 更新。

## [1.4.0-pre2] - 2026-12-18

### 新增（Added）
- **扩展 v2 投影器与流式帧支持（`internal/core/contractv2/projectors_extended.go`）**：为 `validate`、`provider list`、`provider add`、`env status`、`env set/unset/rollback`、`journal list`、`capabilities check-args`、`update` 补齐 `compact|standard|full` 三档投影，彻底移除冗余内层 `data.schema` 字段；`capabilities check-args` 在 `full` 档位下对 `raw_probe_stderr` 施加 `MaxFullRawStderrBytes` 截断上限，同时支持 `provider list`、`journal list`、`capabilities check-args` 的 `ndjson` / `cbor-seq` 流式输出。
- **v2 正式契约规范与运行时校验器**：
  - 新增 JSON Schema Draft 2020-12 规范：`internal/core/contractv2/schema/envelope_v2.schema.json` 与 `stream_frame_v2.schema.json`。
  - 新增 RFC 8610 CDDL 规范：`internal/core/contractv2/cddl/contract_v2.cddl`。
  - 新增基于 `go:embed` + `github.com/santhosh-tekuri/jsonschema/v6` 的 Go 运行时校验入口 `ValidateEnvelopeJSON` / `ValidateStreamFrameJSON`。
- **跨语言黄金测试向量与模块化 E2E 测试拆分**：
  - 将原单体 `test/e2e/test_contract_v2_e2e.py` 拆分为 5 个小而可维护的 Python 3.15 模块：`v2_helpers.py`、`test_contract_v2_core_e2e.py`、`test_contract_v2_capabilities_e2e.py`、`test_contract_v2_lifecycle_e2e.py`、`test_contract_v2_vectors.py`。
  - 新增跨语言黄金测试向量 `internal/core/contractv2/testdata/vectors_v2.json`、Go Schema/CBOR 校验测试 `validator_test.go` 以及 8 个扩展投影器的真随机测试 `projectors_extended_test.go`。

### 变更（Changed）
- **CLI v2 路由接线（`internal/cli/v2_output.go`）**：单包与流式输出路由均已全面接入 8 个扩展投影器，`provider list`、`env status`、`journal list`、`capabilities check-args` 等命令在 `--output-format json|ndjson|cbor|cbor-seq` 下输出严格符合 `omf.*/v2` 规范。

### 升级说明（Upgrade Notes）
- 本版本为 `v1.4.0` 第二个预览版（仅发布在 `master` 分支与 GitHub Pre-Release，`stable` 分支仍保持在 `v1.3.5`）。
- 已有 `v1.3.x` 用户请通过重新下载对应平台压缩包或执行 `one-more-ffmpeg update --prerelease` 重新安装/更新。

## [1.4.0-pre1] - 2026-12-18

### 新增（Added）
- **数据契约 v2 基础层（`internal/core/contractv2`）**：引入 `omf.*/v2` 统一信封、CBOR 解码加固（`DupMapKeyEnforcedAPF` + `16 MiB` 输入上限）、核心只读投影器（`version` / `detect` / `hardware` / `capabilities` / `preflight` / `doctor`）以及 `FilterAndPaginate` 过滤分页器。
- **CLI v2 输出管线**：新增 `--output-format json|ndjson|cbor|cbor-seq`、`--detail compact|standard|full`、`--where`、`--limit`、`--cursor`、`--output`、`--no-cache`，支持 TTY 二进制 CBOR 保护、原子文件写入与结构化错误信封/流错误帧。
- **全命令随机化测试基线**：新增 Go 1.27 模糊测试与随机投影矩阵测试，以及覆盖全部 19 个顶层命令与 38 个子命令的 Python 3.15 动态随机 E2E 测试套件。
