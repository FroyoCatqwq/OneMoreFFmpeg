# 外部集成指南

> **文档定位**：下游程序调用 OneMoreFFmpeg CLI 的契约速查 · **契约版本**：`/v1`（23 命令 / 24 Schema）与 `v1.4` `/v2`（`--output-format json|ndjson|cbor|cbor-seq`） · **详细规范**：[`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md) · [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md) · [`ERROR_CODES.md`](../reference/ERROR_CODES.md)

下游项目（如 **LiveArchiveEncoder / LiveArchiveEncoder-VideoDamage**）应通过**调用 CLI 可执行文件**集成 OneMoreFFmpeg，而非 import Go 内部包。

完整可运行示例见 [`examples/external-caller/`](../../examples/external-caller/)（[`call_omf.py`](../../examples/external-caller/call_omf.py) / [`call_omf.ps1`](../../examples/external-caller/call_omf.ps1)）：

```bash
OMF_BINARY=/path/to/one-more-ffmpeg python examples/external-caller/call_omf.py
```

## 1. 必须遵守的契约要点

1. **始终传 `--output-format json`（需要完整字段时加 `--detail full`）**：
   - stdout 仅输出单个 JSON 信封——成功为 `omf.<domain>/v2`（`{schema, ok:true, command, detail, data:{...}}`），
     失败为 `omf.error/v2`（`{schema, ok:false, command, error:{code, message, details, cause?}}`）；
   - 日志与进度条仅写 stderr（结构化输出下默认不渲染动画，不污染 stdout）。
2. **按退出码与 `code` 分支**：`0` 成功 / `2` 用法与契约错误 / `1` 运行期错误 / `130` 取消；切勿解析人类可读文本。
3. **只读与写入语义**：
   - **严格只读**：
     - `version`、`detect`、`validate`、`provider list`、`resolve`、`doctor`、`env status`、`journal list`、`hardware`、`update`（默认检查）；
     - `capabilities` 与 `preflight` 传 `--no-cache` 时严格只读。
   - **默认 dry-run（需 `--apply`）**：`install`、`uninstall`、`env set|unset|rollback`、`journal rollback`、`provider add`、`update`（另提供 `--recover`）。
   - **直接生效（支持 `--dry-run`）**：`upgrade`（支持 `--check`/`--save-old`）、`one-install` / `one-uninstall`；`download` 直接写下载缓存。
   - **纯文本命令**：`completion` 不支持结构化输出（传入返回 `OMF-E1001`）。
4. **`doctor` 退出码**：默认即便 `data.healthy=false` 也返回 `0`；需健康状态驱动退出码时加 `--strict`。
5. **自更新协作**：`update --output-format json --detail full` 返回 `omf.update/v2`（含 `update_available`、`latest_version`、`changelog_url`、`release_url`），下游可据此提示用户，是否执行 `update --apply` 交由用户决定。

## 2. 推荐调用序列

```text
version --output-format json                                                # 1. 确认二进制可用与版本
doctor --output-format json --detail full                                                 # 2. 检查 data.healthy；异常时提示用户安装或修复环境
detect --output-format json --detail full                                                 # 3. 获取 installation.root_dir
capabilities --dir <root> --only encoders --no-cache --output-format json   # 4. 读取编码器等能力用于决策
update --output-format json --detail full                                                 # 5. 可选：检查 CLI 更新
```

下游无需了解 `<data-root>` 布局、`current` 指针或 journal 细节；CI 通过 `internal/core/contracts/freeze_test.go` 持续守护命令集、Schema 与退出码冻结。

## 3. v1.4 契约 v2（推荐新集成与 AI/Agent 使用）

从 `v1.4.0-pre4` 起，历史 `--json`（`/v1`）与 `--lae-compat` 已正式移除，全面采用面向自动化脚本、管道与 Agent 的 **契约 v2 输出管线**：

- **编码格式**：`--output-format json|ndjson|cbor|cbor-seq`；单包信封顶层为 `omf.<domain>/v2`（错误为 `omf.error/v2`），内层移除冗余 `data.schema`；流式帧按 `meta` / `item` / `end` / `error`（`seq >= 1`）输出。
- **投影、实验性过滤与分页**：配合 `--detail compact|standard|full` 控制字段密度，`--limit` + `--cursor` 分页；**`[EXPERIMENTAL]` `--where "<expr>"`** 适用于所有 v2 命令的 `--output-format json|ndjson` 与全部三档 `--detail`（默认 `compact`），按实际输出的 JSON 字段树动态匹配，支持嵌套子字段、非布尔真值与 `expr-lang` 扩展语法（例如 `preflight --format avi --codecs h263p+libmp3lame --output-format json --detail full --where "verify_commands"`、`hardware --output-format json --detail full --where "any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends"`；完整语法见 [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)）。
- **原子落盘与二进制防护**：使用 `--output <path>` 原子写入文件；直接向交互式终端（TTY）输出 `cbor` / `cbor-seq` 会返回 `OMF-E1001`。
- **强类型规范**：JSON Schema Draft 2020-12 位于 `internal/core/contractv2/schema/`，RFC 8610 CDDL 位于 `internal/core/contractv2/cddl/contract_v2.cddl`。
