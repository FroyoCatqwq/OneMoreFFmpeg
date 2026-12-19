# 预览版变更日志（1.4.x）

> 本文件记录 `v1.4.x` 系列的所有预览版（`pre*`）。稳定版见 [`../../stable/1.3/CHANGELOG.md`](../../stable/1.3/CHANGELOG.md)。
>
> **重大变更提醒（v1.3 用户必读）**：`v1.4` 属于架构与数据契约大版本升级，包含不兼容变更。**所有 `v1.3.x` 用户在升级到 `v1.4` 预览版或正式版时，均需要重新安装/更新可执行文件与本地缓存**；`jq` 与 `ripgrep` (`rg`) 保持为可选外部工具，如需使用请由用户自行安装并配置到系统 `PATH`。

## [1.4.0-pre2] - 2026-12-19

### 新增（Added）
- **动态全量 JSON `--where` 过滤引擎（`internal/core/contractv2/filter_dynamic.go`、`filter_meta.go`）**：
  - `--where` 现直接绑定到命令实际序列化的完整 JSON（`--detail full`）字段树，并对数字做统一 `int64` 归一化。
  - **严格格式与详细度边界**：`--where` 仅支持 `--output-format json` 与 `--output-format ndjson`；未指定 `--detail` 时自动默认提升为 `--detail full`，显式传入 `--detail compact|standard` 或在 `text`/`cbor`/`cbor-seq`/传统 `--json` 下使用 `--where` 均明确返回 `OMF-E1001` 并给出引导（人类 `text` 模式请改用 `--match`/`--flags`/`--status`）。
  - **复合文档 + 列表简写双模匹配**：`hardware` 等复合命令同时支持完整 JSON 文档路径表达式（如 `any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends`、`cpu.physical_cores >= 8 && 'AVX2' in cpu.simd`、`any(runtimes, .name == 'cuda' && .state == 'supported')`；不匹配时 JSON 返回显式 `"data": null`、NDJSON 返回 0 条 `item`）与 GPU 单条简写（如 `dedicated_vram_mib == 485`）。
  - **数组与字段强提示**：`FormatWhereHint` 自动提取字符串数组字段并提示 `list fields (<fields>) use 'val' in field`，精准覆盖 9 个支持 `--where` 的列表/复合命令，拒绝非过滤命令。
- **扩展 v2 投影器与正式契约规范**：
  - 补齐 `validate`、`provider list/add`、`env status/set/unset/rollback`、`journal list`、`capabilities check-args`、`update` 的 `compact|standard|full` 三档投影，彻底移除内层冗余 `data.schema`；`preflight` 新增 `PreflightFormatProbeView` 完整投影与过滤 `format_probes`。
  - 新增 Draft 2020-12 JSON Schema（`internal/core/contractv2/schema/{envelope_v2,stream_frame_v2}.schema.json`）、RFC 8610 CDDL（`internal/core/contractv2/cddl/contract_v2.cddl`）、Go `go:embed` 运行时校验器及跨语言黄金测试向量（`testdata/vectors_v2.json`）。
- **全命令 v2 动态 Shell 补全（`internal/cli/completion_values.go`）**：为 `--output-format`、`--detail`、`--limit` 以及按子命令自适应的 `--where` 字段与动态示例注册全套动态补全（支持 `bash`/`zsh`/`fish`/`pwsh`/`powershell`）。

### 修复与重构（Fixed & Refactored）
- **修复交互式终端（TTY）直接输出 CBOR 乱码 Bug（`internal/infra/output/pipe.go`、`internal/cli/v2_output.go`）**：新增 `output.IsTerminalOutput` 穿透 `PipeSafeWriter` 并结合 `go-isatty` 在成功与失败双路径拦截 TTY 二进制 CBOR 输出，安全改写人类可读 `OMF-E1001` 到 stderr。
- **人类可读 `text` 视图接入分页与投影（`internal/cli/v2_human.go`）**：`--output-format text` 支持 `--detail`、`--limit`、`--cursor`、`--output` 并与 `--match`、`--flags`、`--compact` 无缝叠加。
- **修复 `capabilities` 媒体类型推断（`internal/core/contractv2/projectors_capabilities.go`）**：修复 `demuxers` 被首字母 `'D'` 误判为 `data` 以及 `codecs` 媒体类型识别缺失。
- **模块化代码拆分**：将 `contractv2/projectors.go` 拆分为 `projectors_core.go`、`projectors_capabilities.go`、`projectors_preflight.go`；将 `cli/v2_output.go` 拆分为 `v2_output.go`、`v2_project_single.go`、`v2_project_stream.go`。

### 文档（Docs）
- 新增简体中文 [`docs/reference/WHERE_EXPRESSIONS.md`](../../../reference/WHERE_EXPRESSIONS.md)，完整覆盖动态全量 JSON `--where` 规则、`expr` 语法（数组 `'val' in field`、`any`/`all`/`len`、字符串、空值与 Shell 引号）、9 命令字段表与常见报错排查。
- 全面更新内置 `--usage` / `--in-detail-usage`、`--help`、Linux man 页（`docs/reference/man/one-more-ffmpeg.1`）、`README.md`、`docs/README.md`、`USAGE.md`、`HOWTO.md`、`INSTALL.md`、`MIGRATION.md`、`INTEGRATION.md`、`DEVLOG_AND_RANTS.md`、`test/README.md` 与 `examples/external-caller/README.md`。

### 测试（Tests）
- 拆分单体 E2E 测试为 6 个聚焦 Python 3.15 模块（`v2_helpers.py` + `test_contract_v2_{unit,vectors,core,capabilities,lifecycle,human_and_completion}_e2e.py`，65/65 全部通过），新增 Go 单元测试 `filter_dynamic_test.go`、`v2_where_dynamic_test.go`、`v2_human_and_completion_test.go`；并在 Windows 与 WSL2 Arch Linux（`bash` + `fish`）双环境完成实机验证。

### 升级说明（Upgrade Notes）
- 本版本为 `v1.4.0` 第二个预览版（仅发布在 `master` 分支与 GitHub Pre-Release，`stable` 分支仍保持在 `v1.3.5`）。
- 已有 `v1.3.x` 或 `v1.4.0-pre1` 用户请重新下载对应平台产物或执行 `one-more-ffmpeg update --prerelease --apply` 更新，并建议运行 `one-more-ffmpeg doctor` 与 `one-more-ffmpeg capabilities --refresh`。

## [1.4.0-pre1] - 2026-12-18

### 新增（Added）
- **数据契约 v2 基础层（`internal/core/contractv2`）**：引入 `omf.*/v2` 统一信封、CBOR 解码加固（`DupMapKeyEnforcedAPF` + `16 MiB` 输入上限）、核心只读投影器（`version` / `detect` / `hardware` / `capabilities` / `preflight` / `doctor`）以及 `FilterAndPaginate` 过滤分页器。
- **CLI v2 输出管线**：新增 `--output-format json|ndjson|cbor|cbor-seq`、`--detail compact|standard|full`、`--where`、`--limit`、`--cursor`、`--output`、`--no-cache`，支持 TTY 二进制 CBOR 保护、原子文件写入与结构化错误信封/流错误帧。
- **全命令随机化测试基线**：新增 Go 1.27 模糊测试与随机投影矩阵测试，以及覆盖全部 19 个顶层命令与 38 个子命令的 Python 3.15 动态随机 E2E 测试套件。
