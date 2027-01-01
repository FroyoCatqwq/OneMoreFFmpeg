# 使用手册：契约 v2、动态过滤（`--where`）、RPC 与 MCP

> **所属系列**：[完整使用手册总览（USAGE）](../USAGE.md) · **适用版本**：`v1.4.13`

本篇详述面向脚本、桌面端、后端服务与 AI 代理的全部机器集成能力：契约 v2 多格式输出、动态 `--where` 表达式过滤、Connect-RPC v2（`serve`/`client`）与 MCP Stdio（`mcp serve`）。

---

## 1. 契约 v2 与多格式输出

生产代码 100% 采用 Go 1.27 `encoding/json/v2` 与 `fxamacker/cbor/v2`，支持 4 种结构化输出格式：

| 格式 | 参数值 | 适用场景 |
|---|---|---|
| JSON | `--output-format json` | 单行紧凑单文档/列表标准结构化输出（`omf.*/v2` 信封），直接对接 **`jq`、`jid`、`fx`** 与脚本 |
| NDJSON | `--output-format ndjson` | 按行流式输出，适合 **`jq -c`、`jid`** 管道与超大能力列表 |
| CBOR | `--output-format cbor` | 二进制同构契约，体积更小（TTY 下默认防刷屏保护） |
| CBOR Sequence | `--output-format cbor-seq` | 二进制流式帧序列 |

> **注意区分 `--output-format` 与 `--compact`**：
> - 对接 **`jq`、`jid`、`fx`** 等 JSON 工具时，应使用 `--output-format json` 或 `--output-format ndjson`（输出本身已是单行紧凑 JSON，**不需要**也不受 `--compact` 影响）；
> - `--compact` **仅作用于默认的 `text` 人类模式**，用于去除空白行与多余缩进，专供 **`rg`、`grep`、`awk`、`cut`、`head`、`less`** 等面向行文本的外部工具；
> - `--detail compact|standard|full` 则控制**返回字段的丰富程度**，与 `--compact` 完全正交。

常用输出控制全局参数：

- `--detail compact|standard|full`：控制返回字段粒度；
- `--limit <N>` / `--cursor <token>`：分页裁剪；
- `--output-file <path>`：将结构化结果直接写入文件（仅本机命令）；
- `--log-level info|debug|trace`：将结构化日志与完整可复现 FFmpeg 命令输出到 stderr，绝不污染 stdout。

```bash
one-more-ffmpeg capabilities --only encoders --output-format json --detail compact --limit 10
one-more-ffmpeg capabilities --only filters --output-format ndjson --limit 20
one-more-ffmpeg hardware --output-format cbor --output-file hardware.cbor
```

---

## 2. 动态 `--where` 表达式过滤（`[EXPERIMENTAL]`）

基于 `expr-lang/expr`，可直接对 `compact` / `standard` / `full` 输出字段做布尔代数与管道过滤（支持 `json` / `ndjson` / `cbor` / `cbor-seq`，不支持 `text`）：

```bash
# 过滤所有包含 h264 且为视频类型的编码器
one-more-ffmpeg capabilities --only encoders \
  --output-format json \
  --where "media_type == 'video' && (name contains 'h264' || name contains '264')"

# 结合管道函数 len() / lower() 与列表成员判断
one-more-ffmpeg capabilities --only formats \
  --output-format ndjson \
  --where "muxing == true && (name | lower()) startsWith 'mp'"
```

> 任何非法 `--where` 表达式都会稳定返回 `OMF-E1001` 并提示当前命令可用字段。完整语法见 [`WHERE_EXPRESSIONS.md`](../../reference/WHERE_EXPRESSIONS.md)。

---

## 3. Connect-RPC v2 服务与客户端（`serve` / `client`，`[EXPERIMENTAL]`）

- **协议与传输**：基于 `connectrpc.com/connect/v2`（19 个 `/omf.v2.Service/*` Procedure，支持 Unary + Server-Streaming、`json` / 原生 CBOR `RawPayload` / `ndjson` 三线编码、`Accept: application/x-ndjson` 原始流式响应、`--default-*` 默认目标、每请求 `X-OMF-Default-*` Header 覆写 `rpc-header-target`、`CapabilitiesCheckArgs` 4096 B 单命令行上限，以及可选 `--auth-token`/`OMF_RPC_TOKEN` Bearer 鉴权与 `X-Request-Id`）。
- **本机 IPC**：Windows 使用 Named Pipe，Linux 使用 Unix Domain Socket（`0600` 权限，默认监听零端口占用，优先走 `h2c`）。
- **跨机器 HTTPS / QUIC / HTTP（`h2c`）**：强制 TLS 1.3，统一规范前缀为 `https://`（HTTP/3 → HTTP/2 自动回退）、`quic://`（纯 UDP QUIC HTTP/3）与明文 `http://`（默认 `h2c` + 自动 RFC 7540 HTTP/1.1 `Upgrade: h2c` 升级，须配合服务端 `--insecure-http`；旧别名 `h3://`/`h2://`/`h2c://` 自动归一化并提示 `OMF-W1010`）。HTTP/1.1 传输保留兼容但已弃用（`OMF-W1009`），可用 `--disable-http1` 立即关闭。
- **平台边界**：Windows / Linux（含 WSL2）支持完整服务端与客户端；macOS 仅支持客户端。

```bash
# 1) 启动本机 IPC 服务（h2c）
one-more-ffmpeg serve

# 2) 启动跨机器 TLS 1.3 服务（绑定局域网 IP + 自签证书导出 CA + 关闭已弃用的 HTTP/1.1）
one-more-ffmpeg serve --listen https://192.168.1.10:8443 --tls-self-signed --tls-ca-out ./omf-ca.pem --disable-http1

# 3) 客户端调用（支持 json / cbor / ndjson 线编码与流式 exec --stream）
one-more-ffmpeg client --endpoint https://192.168.1.10:8443 --tls-ca ./omf-ca.pem --rpc-codec ndjson ping
one-more-ffmpeg --output-format json client --endpoint https://192.168.1.10:8443 --tls-ca ./omf-ca.pem --rpc-codec cbor exec -- hardware
```

外部 Go 程序可直接导入零 `internal/` 依赖的公开客户端包 `github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient`（支持 `DiscoverCapabilities` 动态能力发现、`TypedCaller`、`DefaultTarget` / `WithDefaultTarget` / `WithRequestID`、17 项 Unary JSON+CBOR `CallRaw`、`ExpectedTLSFingerprint` SHA-256 指纹固定与 `NewFromReadyFile`）。详见 [`RPC_AND_NETWORKING.md`](../../reference/RPC_AND_NETWORKING.md)。

---

## 4. AI 代理集成：MCP Stdio 与 Streamable HTTP（`mcp serve`）

`one-more-ffmpeg mcp serve` 基于官方 `modelcontextprotocol/go-sdk`，暴露 **14 个严格只读工具** 与 **3 个只读 MCP 资源（Resources）**（共享 `internal/engine.Service` 与 L1/L2 Zstd 缓存；**绝不暴露 Connect-RPC 端点**，`serve` 命令默认也关闭 MCP）：

- **Stdio 模式（默认）**：不传 `--listen` 时运行于标准输入输出。
- **纯只读 Streamable HTTP 模式（`--listen`）**：监听 `http://`（需 `--insecure-http`）、`https://`（TLS 1.3 H3/H2）、`quic://` 或本机 IPC；默认 Stateful（`Mcp-Session-Id`，`--session-timeout 30m`）+ SSE 保活（`--stream-keepalive 15s`）+ 代理防缓冲响应头（`X-Accel-Buffering: no`）+ Go 1.27 `http.CrossOriginProtection`；支持 `--stateless`、`--response-format sse|json`、`--mcp-path /mcp`、显式绑定局域网 IP 自动放行与 `--allowed-hosts`（适配 `ngrok`/`frp` 等隧道域名）、`--trusted-origins`、`--default-*`（服务端默认目标）与每请求 `X-OMF-Default-*` Header 覆写（`mcp-header-target`）、`--auth-token`（或 `OMF_MCP_TOKEN`/`OMF_RPC_TOKEN`）与 `--ready-file`（输出 `mcp_url` / `mcp_mode` / `default_target_configured` / `default_target_kind`）。未设 Token 且对非回环或 `--allowed-hosts` 开放时会输出安全警告 `OMF-W1011` 并允许启动。

| 工具名 | 能力说明 |
|---|---|
| `ffmpeg_version` | 查询 OneMoreFFmpeg 版本、Go 工具链与运行平台元数据 |
| `ffmpeg_detect` | 发现并校验本机 FFmpeg 三件套（支持 `dir`/`no_path`/`no_env`/`no_common`/`no_managed`/`isolated`/`no_cache`，返回 `usable`） |
| `ffmpeg_validate` | 实时校验指定或自动发现的 FFmpeg 三件套健康度（返回 `usable`） |
| `ffmpeg_hardware_profile` | 获取零 CGO 本机 CPU/GPU 硬件画像 |
| `ffmpeg_doctor` | 运行本机 FFmpeg 与数据目录健康检查 |
| `ffmpeg_capabilities_list` | 查询 15 类能力列表（支持关键字、`Hardware`/`Software`/`Input`/`Output` 标志与分页过滤） |
| `ffmpeg_capabilities_topic` | 查询指定编码器/滤镜/复用器/协议帮助 |
| `ffmpeg_capabilities_options` | 查询 `basic`/`long`/`full` 通用 FFmpeg CLI 选项 |
| `ffmpeg_capabilities_profile` | 单次聚合返回 FFmpeg 版本、指纹、15 类计数与硬件加速存在性画像 |
| `ffmpeg_capabilities_common_args` | 查询 FFmpeg 常用参数定义、流限定符与别名（支持裸组件名消歧与空 `arg` 查全量作用域） |
| `ffmpeg_capabilities_inspect` | 解析复合 FFmpeg 参数与滤镜链表达式 |
| `ffmpeg_capabilities_batch` | 单次并发批量查询最多 32 项能力（支持 `count_only`） |
| `ffmpeg_capabilities_check_args` | 静态 + 1:1 多轨合成短链 + 可选 `verify_decode` / `probe_subtitle` 诊断 FFmpeg 命令行（输出 `probe_input_mode`） |
| `ffmpeg_preflight` | 执行短链实测预检并验证输出可播性（默认 `scope="auto"`） |

**只读 MCP 资源（Resources）**：

| 资源 URI | 内容说明 |
|---|---|
| `omf://server/info` | 服务端版本、Go 工具链、`simd_baseline`、`tool_count`/`resource_count` 与 `header_target_headers` 元数据 JSON |
| `omf://hardware/profile` | 本机 CPU/SIMD、GPU 与加速运行时紧凑画像 JSON |
| `omf://doctor/status` | 环境与安装健康检查诊断 JSON |

在任意支持 MCP Stdio 的客户端配置中填入：

```json
{
  "mcpServers": {
    "one-more-ffmpeg": {
      "command": "one-more-ffmpeg",
      "args": ["mcp", "serve"]
    }
  }
}
```

或在需要远程/隧道接入（`ngrok` / `frp` / Cloudflare Tunnel）时以纯只读 Streamable HTTP 模式启动：

```bash
OMF_MCP_TOKEN="your-secret" one-more-ffmpeg mcp serve \
  --listen http://127.0.0.1:8080 --insecure-http \
  --allowed-hosts "*.ngrok-free.app,mcp.example.com" \
  --trusted-origins "http://localhost:6274"
```

> 外部程序集成规范见 [`INTEGRATION.md`](../INTEGRATION.md) · 契约 Schema 见 [`CLI_SCHEMA.md`](../../reference/CLI_SCHEMA.md) · 错误码见 [`ERROR_CODES.md`](../../reference/ERROR_CODES.md)
