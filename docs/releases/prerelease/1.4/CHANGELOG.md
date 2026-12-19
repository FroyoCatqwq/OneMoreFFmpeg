# 预览版变更日志（1.4.x）

> 本文件记录 `v1.4.x` 系列的所有预览版（`pre*`）。稳定版见 [`../../stable/1.3/CHANGELOG.md`](../../stable/1.3/CHANGELOG.md)。
>
> **重大变更提醒（v1.3 用户必读）**：`v1.4` 属于架构与数据契约大版本升级，包含不兼容变更。**所有 `v1.3.x` 用户在升级到 `v1.4` 预览版或正式版时，均需要重新安装/更新可执行文件与本地缓存**；`jq` 与 `ripgrep` (`rg`) 保持为可选外部工具，如需使用请由用户自行安装并配置到系统 `PATH`。

## [1.4.0-pre3] - 2026-12-19

### 新增（Added）
- **实验性 `--where`（`expr-lang`）全面升级（`internal/core/contractv2/filter_dynamic.go`、`filter_meta.go`）**：
  - **正式标记为 `[EXPERIMENTAL]`**：在 `--help`、`--usage` / `--in-detail-usage`、Shell 动态补全、man 手册与文档中统一标注为实验性功能，经过充分测试后再转正。
  - **全面支持 `compact` / `standard` / `full` 三档 `--detail`**：`--where` 现可在 `--output-format json` 与 `--output-format ndjson` 下搭配全部三档 `--detail`（省略 `--detail` 时默认为 `compact`），并严格依据当前 `--detail` 实际投影出的 JSON 字段树动态匹配；在 `text` / `cbor` / `cbor-seq` / 已弃用 `--json` 下仍显式拒绝并返回 `OMF-E1001`。
  - **彻底移除命令白名单（全命令动态过滤）**：所有支持 v2 `json`/`ndjson` 的命令（含 `version`、`detect`、`validate`、`hardware`、`preflight`、`doctor`、`capabilities` 及全部子命令、`provider list/add`、`env status/set/unset/rollback`、`journal list`、`update` 等）均可直接对输出 JSON/NDJSON 执行 `--where` 过滤，且报错提示由 `BuildDynamicWhereHint` 动态生成并做长度封顶（`<= 420` 字节）避免触发错误对象校验异常。
  - **支持子字段与非布尔 Truthy 表达式**：移除强制 `expr.AsBool()` 限制，支持任意标量/数组/对象真值判断（如 `--where "verify_commands"`、`--where "verify_commands[0].tool == 'ffmpeg'"`、`--where "any(verify_commands, .phase == 'decode')"`、`--where "any(checks, .status == 'supported')"`）。
  - **全面开放 `expr-lang` 扩展语法**：支持管道 `|`、可选链 `?.`、空值合并 `??`、`let` 局部绑定、三元 `?:`、负索引/切片（`[-1]`、`[0:2]`）、集合函数（`all`/`any`/`one`/`none`/`filter`/`map`/`find`/`count`/`first`/`last`/`uniq`/`sort`/`keys`/`values`/`len`/`sum`/`min`/`max`）及字符串内置函数（`lower`/`upper`/`trim`/`split`/`join`/`replace`/`contains`/`startsWith`/`endsWith`/`matches`）。
- **专用 `--where` 测试套件与权威测试依赖**：
  - Go 侧引入 `pgregory.net/rapid`（属性测试）与 `github.com/google/go-cmp/cmp`（结构化差异断言），新增 `internal/core/contractv2/filter_where_comprehensive_test.go`。
  - Python 3.15 E2E 侧引入 `deepdiff` 与 `jsonschema`（配合既有 `hypothesis` / `orjson`），新增 `test/e2e/test_where_experimental_e2e.py`，端到端覆盖 `compact|standard|full`、`json|ndjson`、truthy 子字段、扩展 `expr-lang` 语法、动态报错提示与真实 FFmpeg `preflight --where "verify_commands"`。

### 弃用（Deprecated）
- **历史 v1 契约与遗留参数标记为 `[DEPRECATED]`**：
  - `--json`（`onemoreffmpeg.result/v1` 单一信封）标记为 `[DEPRECATED]`，计划在 `v1.4.x` 演进周期中逐步移除；请迁移至 `--output-format json|ndjson|cbor|cbor-seq`（`omf.*/v2`）。
  - `--lae-compat`（在 `install` / `one-install` / `upgrade` / `env set` 中）标记为 `[DEPRECATED]`，当前继续保留向后兼容，后续版本将逐步退场。

### 文档（Docs）
- 全面更新 [`docs/reference/WHERE_EXPRESSIONS.md`](../../../reference/WHERE_EXPRESSIONS.md) 及 `README.md`、`docs/README.md`、`USAGE.md`、`HOWTO.md`、`INSTALL.md`、`MIGRATION.md`、`INTEGRATION.md`、`CLI_SCHEMA.md`、`DEVLOG_AND_RANTS.md`、`one-more-ffmpeg.1`、`test/README.md`、`docs/development/adr/0002-dependencies.md`，对齐 `v1.4.0-pre3` 实验性 `--where` 能力、弃用清单与新增测试依赖。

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
