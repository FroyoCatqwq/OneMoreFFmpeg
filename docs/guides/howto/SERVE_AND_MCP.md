# 上手教程：远程服务（Serve / Client）与 AI 代理接入（MCP）

> **所属系列**：[零基础教程总览（HOWTO）](../HOWTO.md) · **适用版本**：`v1.4.13`

除了在终端里敲命令，OneMoreFFmpeg 还支持两种高频集成模式：

1. **Connect-RPC v2 服务（`serve` / `client`，`[EXPERIMENTAL]`）**：常驻服务，免去重复拉起子进程开销，统一规范前缀为 **`https://`**（TLS 1.3 HTTP/3 → HTTP/2）、**`quic://`**（严格 QUIC HTTP/3）与 **`http://`**（默认 `h2c` + RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动升级，纯 HTTP/1.1 保留但已弃用 `OMF-W1009`；旧别名 `h3://`/`h2://`/`h2c://` 自动归一化并提示 `OMF-W1010`）。
2. **只读 MCP 服务（`mcp serve`）**：支持本机 **stdio**（默认）与 **纯只读 Streamable HTTP**（传入 `--listen` 时开启，不暴露 Connect-RPC），让 Claude Desktop、Cursor、Gemini CLI 或通过 `ngrok`/`frp` 接入的远程 AI 客户端直接调用 14 个只读 FFmpeg 诊断工具与 3 个只读资源。

---

## 1. 快速体验本机 IPC 服务（Windows / Linux）

> **平台说明**：`serve` 服务端支持 Windows 与 Linux（含 WSL2）；macOS 仅作为 `client` 连接远端服务端。

### 启动服务端

```bash
# 默认监听本机 IPC（Linux: Unix Domain Socket 0600；Windows: Named Pipe），优先走 h2c，不占用 TCP 端口
one-more-ffmpeg serve
```

### 在另一个终端用 `client` 调用

```bash
# 探活与查看协商协议
one-more-ffmpeg client ping

# 查询远端/本机服务发现的 FFmpeg、版本与硬件画像
one-more-ffmpeg --output-format json client exec -- version
one-more-ffmpeg --output-format json client exec -- detect
one-more-ffmpeg --output-format json client exec -- hardware

# 使用 NDJSON 或 CBOR 线编码实时流式查询编码器（过滤请写入 RPC 请求体 "where"）
one-more-ffmpeg --output-format ndjson --detail standard --limit 5 \
  client --rpc-codec ndjson exec --stream -- capabilities encoders
```

---

## 2. 跨机器加密通信（TLS 1.3 + QUIC HTTP/3 自动回退）

以「Windows 启动服务端、Linux/WSL2 或 macOS 作为客户端」为例：

### 服务端（一键生成自签证书并导出 CA）

```powershell
# 跨机请绑定具体局域网 IP（使自签证书 SAN 包含该 IP），可加 --disable-http1 禁用已弃用的 HTTP/1.1
one-more-ffmpeg serve `
  --listen https://<server-ip>:8443 `
  --tls-self-signed `
  --tls-ca-out .\omf-ca.pem `
  --disable-http1
```

### 客户端（指定 CA 与服务端地址）

```bash
# 客户端会自动先探测 HTTP/3 (QUIC)，若网络屏蔽 UDP 则在 1.5s 内无感回退 HTTP/2
# 也可用 quic://<server-ip>:8443 强制严格 QUIC/HTTP/3（旧别名 h3:// 自动归一化为 quic://）
one-more-ffmpeg --output-format json client \
  --endpoint https://<server-ip>:8443 \
  --tls-ca ./omf-ca.pem \
  --rpc-codec cbor \
  exec -- hardware
```

> 若仅在受信内网调试明文 `http://`（默认优先 `h2c`，并自动升级 HTTP/1.1 `Upgrade: h2c` 请求；加 `--disable-http1` 可锁定纯 `h2c`），**服务端**须显式传 `--insecure-http`（并触发 `OMF-W1008` 告警；客户端无需该标志）。

---

## 3. 接入 AI 代理（MCP Stdio & Streamable HTTP：`mcp serve`）

`one-more-ffmpeg mcp serve` 暴露 **14 个严格只读工具** 与 **3 个只读 MCP 资源（Resources）**，绝不修改本机文件或 PATH，且**绝不暴露 Connect-RPC（`/omf.v2.Service/*`）**：

- **默认 stdio 模式**（不传 `--listen`）：供本机 AI 客户端以子进程方式拉起，stdout 仅输出 JSON-RPC 2.0 NDJSON 帧。
- **纯只读 Streamable HTTP 模式**（传入 `--listen`）：基于官方 `modelcontextprotocol/go-sdk` 的 `StreamableHTTPHandler`，默认 Stateful（`Mcp-Session-Id`，30 分钟空闲回收）+ SSE 保活（`--stream-keepalive 15s`）+ 断连取消传播，可选 `--stateless` 与 `--response-format json`；支持与 `ngrok`、`frp`、Cloudflare Tunnel 等用户自建隧道软件无缝对接。

**14 个只读工具**：

- `ffmpeg_version`（OneMoreFFmpeg 版本与运行平台信息）
- `ffmpeg_detect`（发现本机 FFmpeg，支持 `no_cache` 实时探测，返回 `usable`）
- `ffmpeg_validate`（实时校验 FFmpeg/ffprobe/ffplay 三件套完整性与版本一致性，返回 `usable`）
- `ffmpeg_hardware_profile`（主机硬件画像）
- `ffmpeg_doctor`（健康体检）
- `ffmpeg_capabilities_list`（15 类能力列表）
- `ffmpeg_capabilities_topic`（单编码器/滤镜/复用器帮助）
- `ffmpeg_capabilities_options`（`basic`/`long`/`full` 通用 CLI 选项）
- `ffmpeg_capabilities_profile`（单次聚合 15 类能力计数、指纹与硬件可用性画像）
- `ffmpeg_capabilities_common_args`（精确查询 FFmpeg 常用参数定义、裸组件名自动消歧与全量范围参数）
- `ffmpeg_capabilities_inspect`（深度剖析复合参数与滤镜链）
- `ffmpeg_capabilities_batch`（单次并发批量查询最多 32 项能力，支持 `count_only`）
- `ffmpeg_capabilities_check_args`（FFmpeg 命令行静态 + 短链 + 可选 `verify_decode` 诊断）
- `ffmpeg_preflight`（短链实测预检，零参数默认 `scope="auto"`）

**3 个只读资源（Resources）**：

- `omf://server/info`（服务端版本、Go 工具链、`simd_baseline`、`tool_count`/`resource_count` 与 `header_target_headers` 元数据）
- `omf://hardware/profile`（主机 CPU/SIMD、GPU 与加速运行时紧凑画像）
- `omf://doctor/status`（环境与安装健康诊断快照）

### 在 Claude Desktop / Cursor / MCP 客户端中配置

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

配置完成后，你就可以直接问 AI：“帮我检查这台电脑的 FFmpeg 能不能用 NVENC 压 AV1，顺便校验一下我这条转码命令有没有参数错误。”

### 远程接入：纯只读 MCP Streamable HTTP（配合 `ngrok` / `frp`）

```bash
# 1. 启动纯只读 MCP Streamable HTTP（默认绑定 /mcp，不暴露 Connect-RPC；强烈建议配置 OMF_MCP_TOKEN）
OMF_MCP_TOKEN="replace-with-strong-secret" \
one-more-ffmpeg mcp serve \
  --listen http://127.0.0.1:8080 \
  --insecure-http \
  --allowed-hosts "*.ngrok-free.app,mcp.example.com"

# 2. 由用户自行使用 ngrok / frp 对外映射（两种方式均可）：
ngrok http 8080
# 或者不传 --allowed-hosts，直接让 ngrok 重写 Host 头：
# ngrok http 8080 --host-header=localhost:8080
```

- **局域网/直连 TLS 1.3**：推荐绑定具体局域网 IP（如 `--listen https://192.168.1.115:8443 --tls-self-signed --tls-ca-out ./omf-ca.pem --auth-token ...`），服务端会自动放行该绑定 IP 的 `Host` 头（无需手写 `--allowed-hosts`，同时继续拦截伪造 Host）；若绑定 `0.0.0.0`/`::` 则仍需显式传 `--allowed-hosts`。
- **服务端默认目标与每请求 Header 覆写**：启动时可配 `--default-ffmpeg`/`--default-dir`/`--default-installation-id`/`--default-from-env`（或 `OMF_DEFAULT_*`）；远程 MCP Streamable HTTP（`mcp-header-target`）与 Connect-RPC v2（`rpc-header-target`）均支持互斥请求头 `X-OMF-Default-FFmpeg` / `X-OMF-Default-Dir` / `X-OMF-Default-Installation-Id` 按 **显式参数 > 请求头 > 服务端默认目标** 三层解析（Go 客户端可直接用 `rpcclient.DefaultTarget` / `WithDefaultTarget`）。
- **无状态与 JSON 响应**：对不支持长连接 SSE 或多实例网关的场景，可加 `--stateless --response-format json`；需要放行 MCP Inspector 等浏览器客户端时加 `--trusted-origins http://localhost:6274`。
- **安全护栏（`OMF-W1011`）**：若在非回环地址或配置了 `--allowed-hosts` 时未设置 `--auth-token` / `OMF_MCP_TOKEN`，服务会输出 `SECURITY WARNING [OMF-W1011]` 提醒并允许启动；生产或公网隧道场景请务必配置强 Bearer Token。
- **新手完整实操**：想看带图解、Windows PowerShell / Linux bash 双平台命令、`ngrok` 两种避坑做法、`frpc.toml` / Nginx 配置、MCP Inspector 调试和 401/403 报错速查表，请看专门的零基础指南：[MCP Streamable HTTP 与 ngrok/frp 实战指南](MCP_STREAMABLE_HTTP_GUIDE.md)。

> 想直接用 **Hurl、oha、Restish、Resterm、Postman** 等第三方 HTTP 工具调用 RPC、查看 19 个接口参数示例与 Wireshark 抓包？请看专门的入门实操篇：[用第三方 HTTP 工具调用 Connect-RPC v2](RPC_CLIENT_TOOLS.md)。
>
> 完整协议与排错指南见：[契约、过滤、RPC 与 MCP 手册](../usage/CONTRACT_WHERE_RPC_MCP.md) · [网络通信与 Connect-RPC v2 权威参考](../../reference/RPC_AND_NETWORKING.md)
