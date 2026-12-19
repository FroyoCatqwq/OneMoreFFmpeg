# 预览版变更日志（1.4.x）

> 本文件记录 `v1.4.x` 系列的所有预览版（`pre*`）。稳定版见 [`../../stable/1.3/CHANGELOG.md`](../../stable/1.3/CHANGELOG.md)。
>
> **重大变更提醒（v1.3 用户必读）**：`v1.4` 属于架构与数据契约大版本升级，包含不兼容变更。**所有 `v1.3.x` 用户在升级到 `v1.4` 预览版或正式版时，均需要重新安装/更新可执行文件与本地缓存**；`jq` 与 `ripgrep` (`rg`) 保持为可选外部工具，如需使用请由用户自行安装并配置到系统 `PATH`。

## [1.4.0-pre5] - 2026-12-19

### 改进（Changed）
- **强化 `--where` 报错提示与数组字段引导（`internal/core/contractv2/filter_meta.go`）**：`FormatWhereHint` 自动识别命令 Schema 中的字符串数组字段（如 `encoders`、`media_types`、`channels`、`flags`、`sources` 等），在编译错误 `cause` 中直接追加 `; list fields (<fields>) use 'val' in field`，并将 `preflight` 示例与自动补全候选升级为 `format == 'avi' && 'libx264' in encoders`，帮助用户第一时间避开 `encoders == ['libx264']` 整表精确相等或未加引号标识符（`[libx264]`）的常见误区。

### 文档（Docs）
- **全面重写中文版 [`docs/reference/WHERE_EXPRESSIONS.md`](../../../reference/WHERE_EXPRESSIONS.md)**：系统整理 `expr-lang` 常用语法速查（重点说明数组成员判断 `'val' in field` 与整数组相等 `== ['val']` 的区别、`not ('val' in field)`、`len`/`any`/`all`/`count`、字符串 `contains`/`startsWith`/`endsWith`/`matches`/`in [...]`、布尔/整型/可空 `nil` 与逻辑优先级）、PowerShell/Bash 引号规范、9 个支持命令的完整字段表与多组实战示例、不支持命令清单以及 8 类高频报错对照排查表。
- **全仓文档审计与版本对齐**：同步更新 `README.md`、`docs/README.md`、`docs/guides/USAGE.md`（清理已废弃的 `--output-format text --where` 过时示例，补齐 `preflight` 格式探测字段）、`docs/guides/HOWTO.md`、`docs/guides/INSTALL.md`、`docs/guides/MIGRATION.md`、`docs/guides/INTEGRATION.md`（新增 v1.4 契约 v2 章节）、`docs/releases/CHANGELOG.md` 与 `docs/development/DEVLOG_AND_RANTS.md`，全面消除残留的 `v1.3.4` / `v1.4.0-pre2` / `pre3` / `pre4` 过时描述。

### 测试（Tests）
- 扩充 Go 单元测试 `internal/cli/v2_human_and_completion_test.go` 与 Python 3.15 E2E 测试 `test/e2e/test_contract_v2_human_and_completion_e2e.py`，覆盖 `list fields (...) use 'val' in field` 动态提示、`preflight` `'libx264' in encoders` 补全候选以及数组表达式误写报错校验。

### 升级说明（Upgrade Notes）
- 本版本为 `v1.4.0` 第五个预览版（仅发布在 `master` 分支与 GitHub Pre-Release，`stable` 分支仍保持在 `v1.3.5`）。
- 已有 `v1.3.x` 或 `v1.4.0-pre1/pre2/pre3/pre4` 用户可重新下载对应平台产物或执行 `one-more-ffmpeg update --prerelease --apply` 更新。

## [1.4.0-pre4] - 2026-12-18

### 修复（Fixed）
- **修复交互式终端（TTY）直接输出 `cbor` / `cbor-seq` 原始二进制乱码 Bug（`internal/infra/output/pipe.go`、`internal/cli/v2_output.go`）**：此前 `root.go` 将 stdout 包装为 `*output.PipeSafeWriter` 导致 `isTerminalWriter` 直接类型断言 `*os.File` 永远返回 `false`。现新增 `output.IsTerminalOutput` 穿透解包并用 `go-isatty` 检测真实 TTY；同时在 `writeResultV2` 与 `writeFailureV2` 双路径加护，交互式终端直接请求 `cbor` / `cbor-seq` 会安全地在 stderr 输出 `OMF-E1001` 提示（要求传 `--output <file>` 或管道重定向），绝不再向终端吐二进制乱码。
- **修复 `preflight --format` 场景下 `--where` 返回空 `checks: []` 的缺陷（`internal/core/contractv2/projectors.go`、`filter_meta.go`、`v2_output.go`、`v2_human.go`）**：为 `PreflightView` 新增 `PreflightFormatProbeView` 与 `format_probes` 投影，并同时暴露共享字段（`kind`/`name`/`backend`/`declared`/`verified`/`status`/`failure_reason`）与格式探测字段（`format`/`encoders`/`media_types`/`codec_key`）；`one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --where "verified == true"` 等命令现在可正确返回匹配后的 `format_probes`，且同时支持 `ndjson` / `cbor-seq` 流式输出与人类视图 `--detail`/`--limit` 渲染。
- **明确 `--where` 仅限结构化输出，人类文本模式专注 `--match` / `--flags` / `--status`（`internal/cli/v2_human.go`、`json.go`、`root.go`、`completion_values.go`）**：在默认人类 `text` 模式或传统 `--json` 模式下传入 `--where` 显式返回 `OMF-E1001` 并提示改用 `--match`/`--flags`/`--status` 或切换 `--output-format json|ndjson|cbor|cbor-seq`，消除静默忽略或行为歧义。
- **收紧 `--where` 命令白名单至 9 个列表命令（`internal/core/contractv2/filter_meta.go`、`v2_output.go`）**：精确允许 `capabilities <15种列表>`、`capabilities check-args`、`preflight`、`detect`、`hardware`、`provider list`、`journal list`、`validate`、`doctor`；对 `capabilities all|topic|options|common-args|inspect|batch`、`provider add`、`journal rollback`、`version`、`resolve`、`download`、`install`、`uninstall`、`upgrade`、`update`、`env *` 等非列表命令统一返回 `OMF-E1001`。

### 文档（Docs）
- 新增专门的 `--where`（`expr-lang`）表达式参考文档 [`docs/reference/WHERE_EXPRESSIONS.md`](../../../reference/WHERE_EXPRESSIONS.md)，完整覆盖 Shell 引号规范、严格类型与运算符、9 个支持命令的全部字段表与示例、不支持命令清单以及常见报错排查。
- 同步更新 `USAGE.md`、`HOWTO.md`、`MIGRATION.md`、`DEVLOG_AND_RANTS.md` 与 `CHANGELOG.md`。

### 测试（Tests）
- 扩充 Go 单元测试 `internal/cli/v2_human_and_completion_test.go`（覆盖文本模式拒收 `--where`、传统 `--json` 拒收 `--where`、`preflight --format` `format_probes` 单包与流式过滤、9 命令白名单与非列表 `capabilities` 拒绝、`PipeSafeWriter` TTY 检测）。
- 扩充模块化 Python 3.15 E2E 测试 `test/e2e/test_contract_v2_human_and_completion_e2e.py`（Contract v2 E2E 65/65 全部通过）。

### 升级说明（Upgrade Notes）
- 本版本为 `v1.4.0` 第四个预览版（仅发布在 `master` 分支与 GitHub Pre-Release，`stable` 分支仍保持在 `v1.3.5`）。
- 已有 `v1.3.x` 或 `v1.4.0-pre1/pre2/pre3` 用户可重新下载对应平台产物或执行 `one-more-ffmpeg update --prerelease --apply` 更新。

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
