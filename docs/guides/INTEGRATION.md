# 外部集成指南

下游程序调用 OneMoreFFmpeg CLI 与 JSON-RPC 2.0 服务的契约速查。

- **适用版本**：`v1.4.0-pre5`（契约 v2，25 个一级命令）
- **详细规范**：[`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md) · [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md) · [`ERROR_CODES.md`](../reference/ERROR_CODES.md)

下游项目应通过 **CLI 可执行文件** 或 **JSON-RPC 2.0 接口** 集成 OneMoreFFmpeg，不要直接 import `internal/*` Go 包。

可运行示例见 [`examples/external-caller/`](../../examples/external-caller/)：

```bash
OMF_BINARY=/path/to/one-more-ffmpeg python examples/external-caller/call_omf.py
```

## 1. CLI 契约要点

1. **始终显式指定 `--output-format json`**（需要完整字段时加 `--detail full`）：
   - 成功输出 `omf.<domain>/v2` 信封：`{schema, ok:true, command, detail, data:{...}}`。
   - 失败输出 `omf.error/v2` 信封：`{schema, ok:false, command, error:{code, message, details, cause?}}`。
   - 日志与进度仅写 stderr，不污染 stdout。
2. **按退出码与错误码分支**：
   - `0` 成功 / `1` 运行期错误 / `2` 用法或契约错误 / `130` 取消。
   - 不要解析人类可读文本。
3. **只读与写入语义**：
   - **严格只读**：`version`、`detect`、`validate`、`provider list`、`resolve`、`doctor`、`env status`、`journal list`、`hardware`、`update`（默认检查）；`capabilities` 与 `preflight` 传 `--no-cache` 时也严格只读。
   - **默认 dry-run（需 `--apply`）**：`install`、`uninstall`、`env set|unset|rollback`、`journal rollback`、`provider add`、`update`。
   - **直接生效（支持 `--dry-run`）**：`upgrade`、`one-install`、`one-uninstall`；`download` 直接写下载缓存。
   - **纯文本命令**：`completion` 不支持结构化输出（传入返回 `OMF-E1001`）。
4. **`doctor` 退出码**：
   - 默认即便 `data.healthy=false` 也返回 `0`；需要健康状态驱动退出码时加 `--strict`。
5. **自更新协作**：
   - `update --output-format json --detail full` 返回 `update_available`、`latest_version`、`changelog_url` 与 `release_url`。
   - 下游可据此提示用户，是否执行 `update --apply` 交由用户决定。

## 2. 推荐 CLI 调用序列

```text
version --output-format json                                                # 1. 确认二进制与版本
doctor --output-format json --detail full                                   # 2. 检查 data.healthy
detect --output-format json --detail full                                   # 3. 获取 installation.root_dir
capabilities --dir <root> --only encoders --no-cache --output-format json   # 4. 读取编码器能力
update --output-format json --detail full                                   # 5. 可选：检查 CLI 更新
```

下游无需关心 `<data-root>` 内部布局、`current` 指针或 journal 细节。

## 3. 契约 v2 输出管线

从 `v1.4.0-pre4` 起，历史 `--json`（v1）与 `--lae-compat` 已移除，全面使用契约 v2：

- **编码格式**：支持 `json`、`ndjson`、`cbor`、`cbor-seq`。
  流式帧按 `meta` → `item*` → `end` / `error`（`seq >= 1`）输出。
- **投影与分页**：通过 `--detail compact|standard|full` 控制字段密度，`--limit` + `--cursor` 分页。
- **实验性过滤（`--where`）**：适用于所有 v2 命令的 `json` / `ndjson` 与全部三档 `--detail`。
  按实际输出 JSON 字段树动态匹配，支持嵌套字段、非布尔真值与 `expr-lang` 扩展语法。
  完整示例见 [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)。
- **落盘与终端保护**：`--output <path>` 原子写文件；向 TTY 直接输出 `cbor` / `cbor-seq` 会返回 `OMF-E1001`。
- **强类型定义**：JSON Schema 位于 `internal/core/contractv2/schema/`，CDDL 位于 `internal/core/contractv2/cddl/contract_v2.cddl`。

## 4. JSON-RPC 2.0 服务与客户端（`[EXPERIMENTAL]`，`v1.4.0-pre5+`）

`one-more-ffmpeg serve` 与 `one-more-ffmpeg client` 提供实验性常驻 RPC 能力，适合外部程序、跨用户服务或跨机器客户端调用（完整规范见 [`RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md)）：

- **传输方式**：
  - **本地 IPC（默认）**：Windows Named Pipe（跨用户可读写）/ Linux Unix Domain Socket（`0o666`）。
  - **明文 HTTP/1.1+h2c**：需显式传 `--insecure-http` 才能开启（触发 `OMF-W1008` 安全告警）。
- **开放访问与安全提醒**：
  - 当前版本**无鉴权**，并开启 CORS（`Access-Control-Allow-Origin: *`），允许任意外部客户端或跨机器访问。
  - **切勿将明文 HTTP 端口直接暴露在公网上**（TLS 1.3 / HTTP/3 与鉴权将在后续版本提供）。
- **平台边界**：
  - `serve` 仅支持 Windows 与 Linux；macOS 仅作为 `client` 使用（在 macOS 执行 `serve` 返回 `OMF-E1001`）。
- **核心端点**：
  - `GET /healthz`：健康检查。
  - `POST /rpc`：标准 JSON-RPC 2.0 请求与 Batch 调用（方法：`omf.ping`、`omf.methods`、`omf.exec` 及 6 个便捷查询方法）。
  - `POST /stream`：NDJSON 流式执行结果。
