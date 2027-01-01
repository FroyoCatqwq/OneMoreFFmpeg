# 零基础上手：MCP Streamable HTTP 与远程隧道（ngrok / frp）实战指南

> **所属系列**：[零基础教程总览（HOWTO）](../HOWTO.md) · **适用版本**：`v1.4.13`
> **前置阅读**：如果还没安装好 OneMoreFFmpeg 与 FFmpeg，请先看 [1. 安装、镜像测速、环境与排错](INSTALL_AND_ENV.md)。

本指南面向**第一次接触 MCP（Model Context Protocol）的新手**，手把手教你把电脑上的 FFmpeg 诊断与能力探测工具（14 个只读工具 + 3 个只读资源）安全地接入本机或远程 AI 客户端，并给出 **`ngrok`、`frp`、局域网 TLS 1.3 与 MCP Inspector** 的可直接复制配置。

---

## 1. 先花 30 秒搞懂：Stdio 模式 vs Streamable HTTP 模式

`one-more-ffmpeg mcp serve` 支持两种运行方式，**两者都严格只读、绝不修改本机文件或 PATH、且绝不暴露 Connect-RPC（`/omf.v2.Service/*`）**：

| 对比维度 | Stdio 模式（默认） | Streamable HTTP 模式（加 `--listen`） |
|---|---|---|
| **启动命令** | `one-more-ffmpeg mcp serve` | `one-more-ffmpeg mcp serve --listen ...` |
| **是否开端口** | **不开端口**（AI 客户端直接拉起子进程） | **开放纯只读 MCP HTTP/HTTPS 端口**（默认路径 `/mcp`） |
| **适用场景** | 本机 Claude Desktop、Cursor、Antigravity、Gemini CLI | 跨机器/局域网访问、手机/云端 AI 平台、配合 **`ngrok` / `frp` / Cloudflare Tunnel** 远程调用、MCP Inspector 调试 |
| **安全隔离** | 仅本机进程可调用 | 支持 Bearer Token（`--auth-token` / `OMF_MCP_TOKEN`）、`--allowed-hosts` 白名单、Go `CrossOriginProtection` 防跨站与并发限流 |

```mermaid
flowchart LR
  subgraph Local["你的电脑 / 服务器（运行 OneMoreFFmpeg）"]
    OMF["one-more-ffmpeg mcp serve --listen http://127.0.0.1:8080"]
    FF["本机 FFmpeg 与 GPU/CPU 探测（严格只读）"]
    OMF --> FF
  end
  subgraph Tunnel["可选：你自行启动的隧道 / 反代"]
    NG["ngrok / frp / Cloudflare Tunnel / Nginx"]
  end
  AI["远程 AI 客户端（Claude / Cursor / Dify / MCP Inspector）"]
  AI -->|"HTTPS POST/GET/DELETE /mcp + Bearer Token"| NG
  NG -->|"转发至 127.0.0.1:8080/mcp"| OMF
```

> **重要说明**：OneMoreFFmpeg 本身只负责提供标准的 **MCP Streamable HTTP** 服务端，**不内置也不捆绑任何第三方内网穿透软件**；`ngrok`、`frp`、Cloudflare Tunnel、Tailscale Funnel 等由你按需自行对接。

---

## 2. 5 秒前置检查

在终端执行下面两条命令，确认 OneMoreFFmpeg 版本 `>= v1.4.5` 且本机 FFmpeg 健康：

```bash
one-more-ffmpeg version
one-more-ffmpeg doctor
```

如果 `doctor` 提示未发现 FFmpeg，先执行一键安装并重开终端：

```bash
one-more-ffmpeg one-install --speed-test
```

---

## 3. 场景一：本机 AI 客户端免开端口（Stdio 模式）

如果你的 AI 客户端和 FFmpeg 在**同一台电脑**上，不需要开任何网络端口，直接把下面的 JSON 填进客户端的 MCP 配置文件（Claude Desktop / Cursor / Windsurf / Cherry Studio / Antigravity 等）：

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

> 如果客户端找不到 `one-more-ffmpeg`，把 `"command"` 改成绝对路径即可（Windows 如 `C:\\Users\\你的用户名\\AppData\\Local\\OneMoreFFmpeg\\bin\\one-more-ffmpeg.exe`，Linux/macOS 如 `/home/你的用户名/.local/bin/one-more-ffmpeg`）。

---

## 4. 场景二：本机开启纯只读 MCP Streamable HTTP 端口（零基础演练）

### 第 1 步：生成一个高强度随机 Token 并启动服务端

=== "Linux / macOS / WSL2（bash / zsh）"

    ```bash
    # 生成 24 字节随机 Token（请妥善保存）
    export OMF_MCP_TOKEN="$(openssl rand -hex 24)"
    echo "你的 Token: $OMF_MCP_TOKEN"

    # 启动纯只读 MCP Streamable HTTP（仅监听本机 127.0.0.1:8080）
    one-more-ffmpeg mcp serve \
      --listen http://127.0.0.1:8080 \
      --insecure-http
    ```

=== "Windows（PowerShell 5.1 / PowerShell 7+）"

    ```powershell
    # 生成随机 Token 并写入当前会话环境变量（避免进入命令历史）
    $bytes = New-Object byte[] 24
    [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    $env:OMF_MCP_TOKEN = -join ($bytes | ForEach-Object { $_.ToString("x2") })
    Write-Host "你的 Token: $env:OMF_MCP_TOKEN"

    # 启动纯只读 MCP Streamable HTTP（仅监听本机 127.0.0.1:8080）
    one-more-ffmpeg mcp serve `
      --listen http://127.0.0.1:8080 `
      --insecure-http
    ```

启动成功后，终端会输出一行清晰的状态摘要（注意 `protocol=omf.mcp/streamable-http`、`mode=stateful`、`auth=bearer`）：

```text
one-more-ffmpeg mcp serve ready: endpoint=http://127.0.0.1:8080 mcp_url=http://127.0.0.1:8080/mcp path=/mcp transport=http protocol=omf.mcp/streamable-http http=h2c,http/1.1 mode=stateful response=sse auth=bearer
```

### 第 2 步：在另一个终端验证端口已就绪

```bash
# 1. 健康检查（免鉴权，返回 mcp_url、mcp_mode、features 等元数据）
curl -s http://127.0.0.1:8080/healthz

# 2. 验证未带 Token 会被 401 拦截（安全校验生效）
curl -i -X POST http://127.0.0.1:8080/mcp \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"1.0"}}}'

# 3. 携带 Bearer Token 完成 MCP 握手（成功返回 200 及 Mcp-Session-Id 响应头）
curl -i -X POST http://127.0.0.1:8080/mcp \
  -H "Authorization: Bearer <替换为你的Token>" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"1.0"}}}'
```

> 此时若尝试请求 `POST http://127.0.0.1:8080/omf.v2.Service/Ping`，会稳定返回 **`404 Not Found`**——确认 Connect-RPC 端口完全关闭，对外仅暴露只读 MCP。

### 第 3 步（可选）：用官方 MCP Inspector 可视化调试

如果你要用浏览器打开 `@modelcontextprotocol/inspector`（默认地址 `http://localhost:6274`）点点鼠标测试 14 个工具，启动服务端时多加一个 `--trusted-origins` 放行它的浏览器源即可：

```bash
OMF_MCP_TOKEN="你的强Token" one-more-ffmpeg mcp serve \
  --listen http://127.0.0.1:8080 \
  --insecure-http \
  --trusted-origins "http://localhost:6274"
```

然后在 MCP Inspector 里：

1. Transport Type 选择 **Streamable HTTP**；
2. URL 填写 `http://127.0.0.1:8080/mcp`；
3. 在 Custom Headers 中添加 `Authorization: Bearer 你的强Token`，点击 **Connect** 即可在界面里列出并试用全部 14 个工具和 3 个资源。

---

## 5. 场景三：配合 `ngrok` 暴露公网远程调用（保姆级 3 步）

> **为什么直接用 `ngrok http 8080` 可能会看到 `403 Forbidden`？**
> MCP 官方安全规范默认开启 **Localhost DNS Rebinding 防护**：当流量落到本地 `127.0.0.1:8080`，但请求里的 `Host` 头是 `xxxx.ngrok-free.app`（非 localhost）时，服务端会出于安全默认拒绝。OneMoreFFmpeg 提供了 **两种零痛点解法**，任选其一即可：

### 做法 A（推荐）：服务端配置 `--allowed-hosts` 白名单

1. **启动 OneMoreFFmpeg**（务必设置 `OMF_MCP_TOKEN`）：

    ```bash
    OMF_MCP_TOKEN="你的强Token" one-more-ffmpeg mcp serve \
      --listen http://127.0.0.1:8080 \
      --insecure-http \
      --allowed-hosts "*.ngrok-free.app,*.ngrok-free.dev,*.ngrok.io"
    ```

2. **在另一个终端启动 `ngrok`**：

    ```bash
    ngrok http 8080
    ```

    复制 ngrok 输出的 `Forwarding` 公网 HTTPS 地址（例如 `https://abcd-1234.ngrok-free.app`）。

3. **在远程 AI 客户端配置**：
    - **MCP URL**：`https://abcd-1234.ngrok-free.app/mcp`（**别忘了末尾的 `/mcp`**！）
    - **HTTP Header**：`Authorization: Bearer 你的强Token`
    - 若使用免费版 ngrok 遇到浏览器拦截页，部分客户端可额外附加请求头：`ngrok-skip-browser-warning: true`

### 做法 B（不改服务端白名单）：让 `ngrok` 重写 Host 头

```bash
# 终端 1：不加 --allowed-hosts，保持最严格的本机 Host 防护
OMF_MCP_TOKEN="你的强Token" one-more-ffmpeg mcp serve \
  --listen http://127.0.0.1:8080 \
  --insecure-http

# 终端 2：由 ngrok 将 Host 头改写为 localhost:8080
ngrok http 8080 --host-header=localhost:8080
```

---

## 6. 场景四：配合 `frp` 与 Nginx 反向代理（自建公网服务器）

如果你有自己的云服务器（ECS / VPS），用 `frp` 把内网算力机上的 FFmpeg 诊断能力映射到自己的域名（如 `mcp.example.com`）：

### 第 1 步：在内网机器启动 OneMoreFFmpeg

```bash
OMF_MCP_TOKEN="你的强Token" one-more-ffmpeg mcp serve \
  --listen http://127.0.0.1:8080 \
  --insecure-http \
  --allowed-hosts "mcp.example.com" \
  --stream-keepalive 15s
```

### 第 2 步：配置 `frpc.toml`

```toml
serverAddr = "你的公网服务器IP"
serverPort = 7000

[[proxies]]
name = "omf-mcp-http"
type = "http"
localIP = "127.0.0.1"
localPort = 8080
customDomains = ["mcp.example.com"]
```

### 第 3 步（若云服务器前挂 Nginx / Caddy 终结 HTTPS）

OneMoreFFmpeg 已经在 `/mcp` 响应头中自带 **`X-Accel-Buffering: no`** 与 **`Cache-Control: no-cache, no-transform`**，并每隔 15 秒发送 SSE 心跳注释防止超时断开；在 Nginx 中建议再确认关闭代理缓冲并拉长读超时（供 `ffmpeg_preflight` 等较慢探测完成）：

```nginx
location /mcp {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Connection "";
    proxy_buffering off;
    proxy_cache off;
    proxy_read_timeout 300s;
}
```

---

## 7. 场景五：局域网直连 TLS 1.3 与每请求 `X-OMF-Default-*` 目标覆写（不经过第三方隧道）

同一局域网内两台电脑（例如 Windows 开发机连 Linux 转码服务器），不需要 `ngrok`/`frp`，直接用 OneMoreFFmpeg 内置的 **自签 TLS 1.3（同时支持 HTTP/3 QUIC + HTTP/2 + HTTP/1.1）**：

```bash
# 服务端：绑定具体局域网 IP（例如 192.168.1.115）时自动将该 IP 纳入 Host 白名单，
# 同时继续拒绝其他伪造 Host（403），且自签证书 SAN 自动包含该 IP
OMF_MCP_TOKEN="你的强Token" one-more-ffmpeg mcp serve \
  --listen https://192.168.1.115:8443 \
  --tls-self-signed \
  --tls-ca-out ./omf-ca.pem
```

> 若绑定通配地址 `0.0.0.0` 或 `::`，默认仍维持本机回环 Host 防护并打印提示，远程访问时需显式传入 `--allowed-hosts` 或改绑具体局域网 IP。
>
> **每请求默认 FFmpeg 目标覆写（`mcp-header-target`）**：远程 MCP Streamable HTTP 客户端可通过互斥请求头 `X-OMF-Default-FFmpeg`、`X-OMF-Default-Dir` 或 `X-OMF-Default-Installation-Id` 为单次调用覆盖目标（优先级：**工具显式参数 > HTTP 请求头 > 服务端 `--default-*`/`OMF_DEFAULT_*`**；冲突或重复异值头返回 `OMF-E7001`，UNC/远程协议路径返回 `OMF-E1001`）。`/healthz`、`--ready-file` 与 `omf://server/info` 均暴露 `default_target_configured` 与 `default_target_kind`，且 `omf://server/info` 同步返回 `resource_count`（`3`）与 `header_target_headers` 列表（同组请求头自 `v1.4.13` 起亦同步支持 `one-more-ffmpeg serve` Connect-RPC v2，特性标签 `rpc-header-target`）。

把生成的 `omf-ca.pem` 拷到客户端机器后，即可用官方 MCP SDK / `curl --cacert ./omf-ca.pem` 直连 `https://192.168.1.115:8443/mcp`（证书已自动写入宿主机所有局域网网卡 IP 的 SAN，且带 `-24h` 时钟偏差宽容）。

---

## 8. 常用进阶参数速查（什么时候用它们？）

| 参数 | 默认值 | 什么时候需要调整？ |
|---|---|---|
| `--default-ffmpeg` / `--default-dir` / `--default-installation-id` / `--default-from-env` | 空 | 宿主机装有多份 FFmpeg（如受管版 + PATH / FOIP 内置版）时配置默认目标（也可用 `OMF_DEFAULT_*` 环境变量），避免无状态 AI 客户端未传目标参数触发 `OMF-E7001`；stdio 与 Streamable HTTP 模式均生效，单次调用显式传目标仍优先覆盖 |
| `--mcp-path` | `/mcp` | 想挂载在自定义子路径（如 `/ai/ffmpeg/mcp`）时修改 |
| `--stateless` | 关闭（Stateful） | 客户端不支持 `Mcp-Session-Id`、挂在多实例负载均衡后、或隧道频繁断线不想重走 `initialize` 时开启 |
| `--response-format` | `sse` | 某些老旧代理或工具（如简单 HTTP 脚本）不兼容 `text/event-stream` 时改为 `--response-format json` |
| `--session-timeout` | `30m` | 有状态会话的空闲回收时间；客户端长时间挂机可调大（如 `2h`） |
| `--stream-keepalive` | `15s` | 遇到极严格网关（如 10s 无字节即断流）时调小为 `5s` |
| `--max-concurrent` | `16` | 机器 CPU 核心较少时调小（如 `4`），防止多人并发调用 `ffmpeg_preflight` 占满算力 |
| `--ready-file` | 空 | 供脚本或父进程原子读取真实监听端口、`mcp_url`、`mcp_mode` 与 `tls_sha256` |

---

## 9. 安全检查清单与常见报错排查

### 上线前 3 条安全建议

1. **公网/隧道务必配置强 Token**：若在非回环地址监听或配置了 `--allowed-hosts` 但未设 `--auth-token` / `OMF_MCP_TOKEN`，服务端会输出 **`SECURITY WARNING [OMF-W1011]`** 并允许启动；虽然 14 个工具均严格只读，但暴露无鉴权端口仍可能泄露本机硬件/路径信息并被刷爆 `ffmpeg_preflight` CPU/GPU 探测。
2. **优先环境变量传 Token**：使用 `OMF_MCP_TOKEN`（或 `OMF_RPC_TOKEN`）代替命令行 `--auth-token`，避免密码写入 Shell 历史记录。
3. **Host 白名单尽量精确**：生产环境优先写具体域名（如 `--allowed-hosts "mcp.example.com"`），仅临时调试时才用通配符。

### 常见报错速查表

| 现象 / 状态码 | 原因 | 解决方法 |
|---|---|---|
| **`401 Unauthorized`** | 缺少或填错了 Bearer Token | 在客户端请求头补上 `Authorization: Bearer <你的Token>` |
| **`403 Forbidden: invalid Host header`** | 用了 `ngrok`/`frp` 但未放行隧道域名 | 服务端加 `--allowed-hosts "*.ngrok-free.app"`，或给 ngrok 加 `--host-header=localhost:8080` |
| **`403 Forbidden`（带 `Origin` 头）** | 浏览器页面跨域请求被 `CrossOriginProtection` 拦截 | 仅对信任的本地调试工具（如 MCP Inspector）加 `--trusted-origins "http://localhost:6274"` |
| **`404 Not Found`（请求 `/omf.v2.Service/*`）** | `mcp serve` 设计上**绝不暴露 Connect-RPC** | 这是预期安全隔离行为；若需要 Connect-RPC 请单独启动 `one-more-ffmpeg serve` |
| **`405 Method Not Allowed`（请求 `GET /mcp`）** | 开启了 `--stateless` 无状态模式 | 无状态模式按 MCP 规范仅接受 `POST`；如需独立 SSE 推送流请去掉 `--stateless` |
| **Stateful SSE 长连接频繁断线** | Go `StreamableClientTransport` / 自定义 HTTP 客户端设置了较短的全局 `http.Client.Timeout` | 保持底层 `http.Client.Timeout = 0`（改用单次请求的 `context.WithTimeout` 控制单工具调用超时），防止常驻 `GET /mcp` SSE 流被强行截断 |
| **`OMF-E7001: multiple FFmpeg installations found`** | 宿主机存在多个 FFmpeg 且 AI 客户端未传 `ffmpeg`/`dir`/`installation_id` | 启动 `mcp serve` 时传入 `--default-from-env` 或 `--default-dir <路径>` / `--default-ffmpeg <路径>`（或设 `OMF_DEFAULT_*`） |
| **`OMF-E7001: --xxx requires --listen`** | 在默认 stdio 模式下误传了 HTTP 专属参数 | 加上 `--listen http://127.0.0.1:8080 --insecure-http`（或去掉 HTTP 参数走 stdio） |
| **Windows 访问局域网 VM 超时 / 502** | Windows 系统代理（如 `127.0.0.1:10808`）截胡了 `192.168.x.x` 流量 | 在客户端关闭系统代理（如 `curl --noproxy '*'`、`httpx.AsyncClient(trust_env=False)`）或将局域网网段加入代理例外 |
