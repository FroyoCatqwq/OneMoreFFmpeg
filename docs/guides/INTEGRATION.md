# 外部集成指南

下游程序调用 OneMoreFFmpeg CLI 与实验性 Connect-RPC v2 服务的契约速查。

- **适用版本**：`v1.4.13`（契约 v2，21 个一级命令 / 58 个可见命令）
- **详细规范**：[`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md) · [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md) · [`ERROR_CODES.md`](../reference/ERROR_CODES.md) · [`RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md)

下游项目应通过 **CLI 可执行文件**、**Connect-RPC v2 网络接口（`[EXPERIMENTAL]`）**、**只读 MCP 服务（`one-more-ffmpeg mcp serve`，支持 stdio 与 `--listen` 纯只读 Streamable HTTP，`[EXPERIMENTAL]`）** 或公开 Go 客户端包 **`pkg/rpcclient`（`[EXPERIMENTAL]`）** 集成，不要直接 import `internal/*`。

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
- **实验性过滤（`--where`）**：适用于所有 v2 命令的 `json` / `ndjson` / `cbor` / `cbor-seq` 与全部三档 `--detail`。
  按实际输出 JSON 字段树动态匹配，支持嵌套字段、非布尔真值与 `expr-lang` 扩展语法。
  完整示例见 [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)。
- **落盘与终端保护**：`--output-file <path>` 原子写文件（仅限本机命令）；向 TTY 直接输出 `cbor` / `cbor-seq` 会返回 `OMF-E1001`。
- **强类型定义**：JSON Schema 位于 `internal/core/contractv2/schema/`，CDDL 位于 `internal/core/contractv2/cddl/contract_v2.cddl`。

## 4. Connect-RPC v2 服务与客户端（`[EXPERIMENTAL]`，`omf.rpc/v2`）

`one-more-ffmpeg serve`、`one-more-ffmpeg client` 与公开 Go 包 `pkg/rpcclient` 提供实验性常驻 Connect-RPC v2 能力，适合外部程序、跨用户服务或跨机器客户端调用（完整规范见 [`RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md)）：

- **传输方式与自动回退**：
  - **本地 IPC（默认）**：Windows Named Pipe（跨用户可读写）/ Linux Unix Domain Socket（文件 `0o600`、目录 `0o700`），默认优先协商 `h2c`。
  - **TLS 1.3 `https://` 与严格 `quic://`（`[EXPERIMENTAL]`）**：支持 `--tls-cert/--tls-key` 或开发自签 `--tls-self-signed --tls-ca-out`，默认开放 UDP/QUIC（HTTP/3）与 TCP HTTP/2，客户端自动执行 **HTTP/3 → HTTP/2** 回退；严格 QUIC 统一使用 `quic://host:port`（`--ready-file` / `Ping` 额外提供 Postman/浏览器友好的 `http_url: "https://..."`）。
  - **明文 `http://`（默认 `h2c` + 自动升级）**：须在服务端显式传 `--insecure-http` 才能开启（触发 `OMF-W1008` 安全告警）；默认优先协商 `h2c`，原生支持 **RFC 7540 HTTP/1.1 `Upgrade: h2c`** 自动原地升级（如 `curl --http2 http://...`），加 `--disable-http1` 可锁定纯 `h2c`。
  - **弃用告警（`OMF-W1009` / `OMF-W1010`）**：HTTP/1.1 传输继续保留但已标记弃用（`OMF-W1009`，返回 `Deprecation: true`、`Warning`、`X-OMF-Deprecated-Protocol: http/1.1` 与 `Upgrade: h2c` 提示）；旧前缀别名 `h3://`/`h2://`/`h2c://` 会自动归一化为 `quic://`/`https://`/`http://` 并输出 `OMF-W1010`。
- **线编码、原始 NDJSON 流与容错**：
  - 原生支持 `json`（默认）、`cbor`（`--rpc-codec cbor`）与 `ndjson`（`--rpc-codec ndjson`）三种 Connect-RPC v2 线编码，支持 `gzip` 压缩与 `failsafe-go` 幂等重试；
  - 对非 Connect 流式 POST 请求携带 `Accept: application/x-ndjson` 可直接接收逐行刷盘的原始 `omf.stream/v2` NDJSON 流（支持 `Content-Encoding: gzip` 与 `Connect-Timeout-Ms`）。
- **鉴权、追踪与安全提醒**：
  - 支持通过 `--auth-token` / `OMF_RPC_TOKEN` 开启常量时间 Bearer Token 鉴权与 `X-Request-Id` 请求追踪，并开启 Connect 标准 CORS 头；
  - 跨不可信网络部署请务必启用 TLS 1.3 + Bearer Token 或前置反向代理，**切勿将未鉴权或明文端口直接暴露在公网上**。
- **平台边界**：
  - `serve` 仅支持 Windows 与 Linux；macOS 仅作为 `client` 使用（在 macOS 执行 `serve` 返回 `OMF-E1001`）。
- **核心端点与 SDK**：
  - `GET /healthz`：免鉴权健康检查、协议清单、`auth_required` 与 `default_target_configured`/`default_target_kind` 状态。
  - `POST /omf.v2.Service/*`：19 个 Connect-RPC v2 Procedure（17 个 Unary：`Ping`/`Methods`/`Version`/`Hardware`/`Detect`[`DetectParams`]/`Doctor`/`Validate`/`CapabilitiesList`/`CapabilitiesTopic`/`CapabilitiesOptions`/`CapabilitiesProfile`/`CapabilitiesCommonArgs`/`CapabilitiesInspect`/`CapabilitiesBatch`/`CapabilitiesCheckArgs`[单命令上限 `4096 B`，支持 `probe_subtitle`]/`Preflight`/`Exec`；2 个 Server-Streaming：`ExecStream`/`PreflightStream`），全路径支持每请求 `X-OMF-Default-*` Header 目标覆写（`rpc-header-target`，优先级：请求体显式字段 > 请求头 > 服务端 `--default-*`）。
  - 公开 Go 客户端包 `pkg/rpcclient`（零 `internal/` 依赖）内置 `TypedCaller` 解耦接口、`DefaultTarget` / `WithDefaultTarget` / `WithRequestID` 与 `HeaderDefault*` 常量、全部 17 项 Unary JSON+CBOR `Call`/`CallRaw`、自定义 `ConnectTransport` 非变异上下文隔离、`WaitReadyFile` / `NewFromReadyFile`（自动识别纯 MCP ready-file 并返回 `ErrMCPOnlyEndpoint` + `ReadyInfo.MCPURL`）、`Client.Healthz` / `ProbeHealthz`（支持同时探测 `omf.rpc/v2` 与纯只读 `omf.mcp/streamable-http` 的 `/healthz`）、`DiscoverCapabilities` / `SupportsMethod` / `SupportsFeature` / `SupportsMCP` 动态版本适配、`ExpectedTLSFingerprint` SHA-256 证书指纹固定、泛型 `DecodeData[T]` / `DecodeDataWithMeta[T]` / `DecodeEnvelope[T]` / `DecodeStreamFrame`、`StreamRawNDJSON`、`AuthToken`、`OnDeprecation`（`OMF-W1009`）与 `OnDeprecatedPrefix`（`OMF-W1010`）回调。
