# 网络通信与 Connect-RPC v2 详细指南（实验性）

> **状态：`[EXPERIMENTAL]` 实验性功能**（协议标识 `omf.rpc/v2`，适用版本 `v1.4.0-pre7+`，当前文档对齐 **`v1.4.13`**）。
> Connect-RPC v2 协议、TLS 1.3（`https://` HTTP/3 → HTTP/2 自动回退，严格 `quic://`）、明文 `http://`（默认 `h2c` + 自动 RFC 7540 `Upgrade: h2c` 升级）、JSON/CBOR/NDJSON 三线编码、原始 `Accept: application/x-ndjson` 直出流以及 Go 客户端包 `pkg/rpcclient` 当前均处于**实验性**阶段。
> **弃用通知（`OMF-W1009`）**：自 `v1.4.2` 起，**HTTP/1.1 RPC 传输已正式标记为弃用并将在未来版本中移除**；请迁移至 HTTP/3（QUIC）、HTTP/2 或 `h2c`（可用 `--disable-http1` 立即关闭 HTTP/1.1）。
> **安全提示**：支持通过 `--auth-token` 或环境变量 `OMF_RPC_TOKEN` 开启常量时间 Bearer Token 鉴权（跨机/内网暴露时强烈建议同时开启 TLS 1.3 + Bearer Token；切勿直接将明文或未鉴权端口暴露至公网）。

> **想更快上手？** 如果你想直接看通俗版的「用 Hurl / oha / Restish / Resterm / Postman 调接口 + 全部 19 个接口参数与返回示例 + Wireshark 抓包」，推荐先看入门篇：[用第三方 HTTP 工具调用 Connect-RPC v2](../guides/howto/RPC_CLIENT_TOOLS.md)。

本文提供 OneMoreFFmpeg 网络通信的完整实操手册，涵盖**架构与协议协商、5 种连接拓扑、服务端启动与配置、Connect-RPC v2 底层报文与流式封包、19 个 Procedure 完整接口契约、6 种语言/工具调用实战、鉴权/限流安全边界与常见排错方案**。

---

## 1. 总体架构与传输协议栈

OneMoreFFmpeg 已将核心探测、校验与预检逻辑抽离至独立的 `internal/engine.Service`，并通过 **Connect-RPC v2（`connectrpc.com/connect/v2`）** 统一承载**本机 IPC** 与**跨主机网络调用**：

```mermaid
flowchart LR
    subgraph Clients["调用方（Windows / Linux / macOS）"]
        C1["one-more-ffmpeg client"]
        C2["Go SDK: pkg/rpcclient"]
        C3["curl / Python httpx / Node / Browser"]
    end

    subgraph Transport["传输层选择与自动回退"]
        T1["本机 IPC (h2c 优先): Named Pipe / Unix Socket 0600"]
        T2["HTTPS TLS 1.3: 1.5s GET /healthz QUIC 探活"]
        T3["HTTP/3 (UDP QUIC) / 严格 quic://"]
        T4["TCP HTTP/2 (ALPN h2) -> HTTP/1.1 [已弃用 OMF-W1009]"]
        T5["明文 (--insecure-http): http:// h2c 优先 / --disable-http1 纯 h2c"]
        T2 -->|"UDP 可达"| T3
        T2 -->|"UDP 黑洞/禁 H3"| T4
    end

    subgraph Server["one-more-ffmpeg serve（Windows / Linux）"]
        H["HTTP/Connect 路由 + CORS + 4MiB 限流 + 信号量"]
        E1["只读 Procedure -> internal/engine.Service 直调"]
        E2["Exec / ExecStream -> 进程内 CLI 契约 v2 管线"]
        H --> E1
        H --> E2
    end

    C1 --> T1
    C1 --> T2
    C2 --> T1
    C2 --> T2
    C3 --> T4
    C3 --> T5
    T1 --> H
    T3 --> H
    T4 --> H
    T5 --> H
```

核心设计特点：

- **纯 Go 泛型 Connect-RPC v2**：路径规范为 `/omf.v2.Service/<Method>`，无 Protobuf 代码生成依赖，原生支持 **Unary（一元）** 与 **Server-Streaming（服务端流式）**，并保留 `GET /healthz` 轻量健康检查。
- **三线编码（Codec）+ 原始 NDJSON 直出流 + Gzip 压缩**：
    - `json`（默认，Go `encoding/json/v2`）：任何 HTTP 客户端与 `curl` 零门槛直调。
    - `cbor`（`fxamacker/cbor/v2` Core Deterministic CBOR + `RawPayload` 原生映射/数组/64 位整型编码，告别 `bstr` 二次 JSON 解析）：紧凑二进制编码，适合高频结构化调用。
    - `ndjson`（`--rpc-codec ndjson`，`application/ndjson` / `application/connect+ndjson`）：换行分隔 JSON 线编码；此外对非 Connect 流式 POST 请求携带 `Accept: application/x-ndjson` 可直接接收逐行刷盘的原始 `omf.stream/v2` NDJSON 流（支持 `Content-Encoding: gzip` 与 `Connect-Timeout-Ms`）。
- **QUIC / HTTP/3、HTTP/2 与 `h2c` 优先（HTTP/1.1 弃用 `OMF-W1009`）**：
    - `https://` 强制 TLS 1.3，服务端双栈监听 UDP/QUIC（HTTP/3，`KeepAlivePeriod: 15s` / `MaxIdleTimeout: 45s` / `MaxIncomingStreams: 256`）与 TCP HTTP/2 并下发 `Alt-Svc` 响应头；`quic://` 直接启动严格 UDP-only QUIC/HTTP/3（旧别名 `h3://` 自动归一化并提示 `OMF-W1010`）。
    - 明文 `http://` 与本机 IPC（Named Pipe / UDS）均默认优先协商 **`h2c`**（明文 HTTP/2），并原生支持 **RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动协议升级**（如 `curl --http2 http://...` 自动回 `101 Switching Protocols` 切至 `h2c`）；
    - 纯 HTTP/1.1 请求（无 Upgrade 头，如 Postman / `curl --http1.1`）继续保留支持，返回标准弃用头 `Deprecation: true`、`Warning: 299 - "OMF-W1009: ..."`、`X-OMF-Deprecated-Protocol: http/1.1` 以及 `Upgrade: h2c` / `X-OMF-H2C-Upgrade: supported` 提示头，服务端与 CLI 客户端向 `stderr` 输出 `OMF-W1009` 告警。
- **内置 CORS 支持**：服务端对所有 HTTP 端点返回标准 CORS 头（含 `Connect-Protocol-Version`、`Connect-Timeout-Ms`、`Content-Encoding`、`Alt-Svc`），浏览器前端与本地 Web 工具可直接跨域调用。

---

## 2. 平台支持矩阵与端点地址规范

### 2.1 平台支持矩阵

| 平台 | `serve`（服务端） | `client`（CLI 客户端） | `pkg/rpcclient`（Go 包） | 本机默认 IPC（`local`） |
|---|---|---|---|---|
| **Windows x64** | 支持 | 支持 | 支持 | Named Pipe（`\\.\pipe\one-more-ffmpeg-<16hex>`） |
| **Linux x64 / ARM64** | 支持 | 支持 | 支持 | Unix Domain Socket（`<data-root>/omf.sock`） |
| **macOS ARM64 (14+)** | **不支持（仅客户端）** | 支持 | 支持 | 仅连接远端 `https://` / `http://` 或已有 `unix://` |

> **为什么 macOS 不提供 `serve`？**
> macOS Sequoia+ 的本地网络隐私弹窗、未签名 CLI 触发应用防火墙拦截、104 字节的 UDS `sun_path` 长度限制以及跨用户本地 IPC 隔离，会导致服务端体验不可控。
> 在 macOS 上执行 `one-more-ffmpeg serve` 会立即返回 `OMF-E1001`，请将服务端部署在 Linux 或 Windows 主机，再从 macOS 通过 `client` 或 `pkg/rpcclient` 连接。

### 2.2 端点地址解析规则（`--listen` / `--endpoint`）

服务端 `--listen`、客户端 `--endpoint`（环境变量 `OMF_RPC_ENDPOINT`）及 `rpcclient.ParseEndpoint` 共用同一套解析器：

| 端点写法 | 解析后的 `transport` | 典型场景与说明 |
|---|---|---|
| `local` 或留空 | `pipe`（Win）/ `unix`（Linux） | 按当前 `ONE_MORE_FFMPEG_HOME` 数据目录派生唯一路径，多实例天然隔离 |
| `pipe://my-omf` 或 `\\.\pipe\my-omf` | `pipe` | Windows 自定义 Named Pipe（自动补齐 `\\.\pipe\` 前缀） |
| `unix:///tmp/omf.sock` | `unix` | Linux 自定义 Unix Domain Socket（启动时自动清理残留失效 socket 文件） |
| `https://127.0.0.1:9455` | `https` | 环回 TLS 1.3 + HTTP/3 + HTTP/2 + HTTP/1.1 |
| `https://192.168.1.20:9455` / `https://0.0.0.0:9455` | `https` | 局域网 / 全网卡 TLS 1.3（跨机建议显式绑定局域网 IP 或配齐 SAN 证书） |
| `https://127.0.0.1:0` | `https` | 随机空闲端口（推荐配合 `--ready-file`；Windows 自动采用 UDP-first 绑定避开 Hyper-V 排除端口） |
| `quic://127.0.0.1:9455` | `https` | 严格 TLS 1.3 QUIC/HTTP/3 规范前缀（服务端纯 UDP 监听，客户端不回退 TCP/HTTP/1.1；`--ready-file` 输出 `endpoint: "quic://..."` 与 Postman/浏览器友好 `http_url: "https://..."`） |
| `http://127.0.0.1:9455` 或 `127.0.0.1:9455` | `http` | 规范明文前缀：默认优先 `h2c` + 自动升级 HTTP/1.1 `Upgrade: h2c`（纯 HTTP/1.1 保留兼容但已弃用 `OMF-W1009`；服务端须传 `--insecure-http` 或设 `OMF_INSECURE_HTTP=1`；加 `--disable-http1` 可锁定严格 `h2c`） |
| `http://0.0.0.0:9455` | `http` | 明文全网卡监听（必须传 `--insecure-http`，启动打印 `OMF-W1008` 安全告警） |
| `h3://` / `h2://` / `h2c://`（**弃用输入别名**） | `https` / `http` | `v1.4.4` 起分别自动归一化为 `quic://`、`https://`、`http://`（`h2c://` 仍保持严格禁用 HTTP/1.1）并输出 `OMF-W1010` 迁移告警 |

### 2.3 本机默认 IPC 路径与跨用户权限

- **Windows Named Pipe**：对规范化小写后的 `DataRoot` 计算 SHA-256，取前 8 字节十六进制构成 `\\.\pipe\one-more-ffmpeg-<16hex>`；管道安全描述符 SDDL 为 `D:P(A;;GA;;;OW)(A;;GA;;;SY)(A;;GRGW;;;AU)`，允许同机已认证用户读写连接，默认优先使用 `h2c`。
- **Linux UDS**：默认落在 `<DataRoot>/omf.sock`，socket 文件权限为 **`0600`**、父目录权限为 **`0700`**（仅限当前用户进程访问），默认优先使用 `h2c`；如需自定义路径，请显式传 `unix:///path/to/omf.sock`。

---

## 3. 五种典型连接与部署拓扑（一步步实操）

### 场景 A：同机零端口集成（推荐，Windows / Linux）

无需开放防火墙端口、无需配置 TLS 证书，直接走操作系统原生 IPC：

```bash
# 终端 1：启动默认本机 IPC 服务
one-more-ffmpeg serve

# 终端 2：直接连通测试（--endpoint 默认就是 local）
one-more-ffmpeg client ping
one-more-ffmpeg client exec -- version
```

使用自定义跨用户路径：

```powershell
# Windows 自定义 Named Pipe
one-more-ffmpeg serve --listen pipe://codec-pilot-omf
one-more-ffmpeg client --endpoint pipe://codec-pilot-omf ping
```

```bash
# Linux 自定义 Unix Socket
one-more-ffmpeg serve --listen unix:///tmp/omf-shared.sock
one-more-ffmpeg client --endpoint unix:///tmp/omf-shared.sock ping
```

### 场景 B：本机或测试环境 TLS 1.3 + HTTP/3 快速联调（自签证书）

`--tls-self-signed` 会在内存中生成有效期 **7 天**（`NotBefore` 向前宽容 `-24h` 以容忍跨机/虚拟机时钟偏差）的 ECDSA P-256 自签 CA/服务端证书（同时写入 `BasicConstraintsValid=true`、`IsCA=true`），其 SAN（Subject Alternative Name）自动包含：

- DNS：`localhost`（以及监听地址中的非 IP 主机名；通配绑定 `0.0.0.0` / `::` 时同步写入宿主机 `os.Hostname()`）
- IP：`127.0.0.1`、`::1`（以及监听地址中指定的具体非 `0.0.0.0` / `::` IP；通配绑定 `0.0.0.0` / `::` 时自动枚举宿主机网卡有效局域网 IP 写入 SAN）

```bash
# 终端 1：启动 TLS 1.3 服务，并导出证书供客户端信任
one-more-ffmpeg serve \
  --listen https://127.0.0.1:9455 \
  --tls-self-signed \
  --tls-ca-out ./omf-ca.pem

# 终端 2：携带 --tls-ca 校验并自动协商 HTTP/3 -> HTTP/2（HTTP/1.1 已弃用）
one-more-ffmpeg client \
  --endpoint https://127.0.0.1:9455 \
  --tls-ca ./omf-ca.pem \
  ping

# 使用严格 QUIC/HTTP/3 端点与 NDJSON 线编码查询硬件画像
one-more-ffmpeg client \
  --endpoint quic://127.0.0.1:9455 \
  --tls-ca ./omf-ca.pem \
  --rpc-codec ndjson \
  call Hardware --params '{"detail":"standard"}'
```

> **跨机使用 `--tls-self-signed` 的提示**：
> 监听 `https://0.0.0.0:9455` 时，服务端会自动枚举宿主机所有有效网卡 IP 与主机名写入证书 SAN，并将 `NotBefore` 设在当前时间 `-24h` 以抵消跨机 RTC 时差；在多网卡或需配合 `mcp serve` 自动放行 Host 白名单场景下，仍建议优先绑定具体局域网 IP（如 `--listen https://192.168.1.20:9455 --tls-self-signed --tls-ca-out ./omf-ca.pem`），并将 `omf-ca.pem` 拷贝给客户端使用 `--tls-ca`（或固定 `--ready-file` 中的 `tls_sha256`）。

### 场景 C：跨机局域网 / 生产内网 TLS 1.3（自定义 PEM 证书）

使用 OpenSSL 快速签发同时支持域名与局域网 IP 的 ECDSA P-256 证书（或使用 `mkcert` / 企业内网 CA）：

```bash
# 1. 生成含 IP 与 DNS SAN 的自建证书（示例 IP: 192.168.1.20，域名: omf.lan）
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 \
  -keyout omf-server.key -out omf-server.crt -sha256 -days 365 -nodes \
  -subj "/CN=omf.lan" \
  -addext "subjectAltName=DNS:omf.lan,DNS:localhost,IP:192.168.1.20,IP:127.0.0.1"

# 2. 在 Linux / Windows 服务端启动（同时开启 TCP 9455 与 UDP 9455）
one-more-ffmpeg serve \
  --listen https://0.0.0.0:9455 \
  --tls-cert ./omf-server.crt \
  --tls-key ./omf-server.key
```

防火墙放行要求：

- **必开 TCP 端口**（如 `9455/tcp`）：承载 TLS 1.3 HTTP/2（若使用严格 `quic://` 则无需 TCP 端口；HTTP/1.1 已弃用，建议加 `--disable-http1` 关闭）。
- **可选开 UDP 端口**（如 `9455/udp`）：承载 QUIC HTTP/3；若内网策略仅允许 TCP，客户端将在 `1.5s` 探活后自动无感降级到 TCP HTTP/2，也可直接在服务端/客户端传 `--disable-http3` 跳过探活。

### 场景 D：macOS 客户端连接远端 Linux / Windows 服务端

```bash
# 在 macOS Apple Silicon 上配置默认远端端点，避免每次重复写 --endpoint
export OMF_RPC_ENDPOINT="https://192.168.1.20:9455"

# 1) 测试连通与协议协商结果（可看到 http: h3 或 http: h2）
one-more-ffmpeg client --tls-ca ./omf-server.crt ping

# 2) 查看远端机器硬件与已装 FFmpeg
one-more-ffmpeg client --tls-ca ./omf-server.crt call omf.hardware --params '{"detail":"standard"}'
one-more-ffmpeg client --tls-ca ./omf-server.crt call omf.detect

# 3) 对远端 FFmpeg 执行流式能力拉取（需要过滤时请调用 CapabilitiesList 并传入 RPC 请求体 "where"）
one-more-ffmpeg --detail standard --limit 10 \
  client --tls-ca ./omf-server.crt exec --stream -- capabilities encoders
```

### 场景 E：受信任测试网明文 HTTP（开发调试）

明文 `http://` 默认被拒绝（返回 `OMF-E1001`），必须显式传入 `--insecure-http` 或设置 `OMF_INSECURE_HTTP=1`：

```bash
# 服务端（默认优先 h2c + 自动升级 HTTP/1.1 Upgrade: h2c；启动打印 OMF-W1008；加 --disable-http1 锁定纯 h2c）
one-more-ffmpeg serve --listen http://127.0.0.1:18080 --insecure-http --disable-http1

# 客户端调用（自动走 h2c）
one-more-ffmpeg client --endpoint http://127.0.0.1:18080 ping
```

---

## 4. 服务端全量配置与运维（`one-more-ffmpeg serve`）

### 4.1 参数全表

| 参数 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `--listen` | string | `local` | 监听端点：`local`、`unix:///path`、`pipe://name`、`https://host:port`、`quic://host:port`、`http://host:port`（旧别名 `h3://`/`h2://`/`h2c://` 自动归一化并提示 `OMF-W1010`） |
| `--insecure-http` | bool | `false` | 显式允许明文 HTTP/h2c 监听（等价环境变量 `OMF_INSECURE_HTTP=1`） |
| `--tls-cert` | string | 空 | `https://` PEM 证书文件路径（必须与 `--tls-key` 成对提供） |
| `--tls-key` | string | 空 | `https://` PEM 私钥文件路径（必须与 `--tls-cert` 成对提供） |
| `--tls-self-signed` | bool | `false` | 自动生成 7 天有效（`-24h` 时钟宽容）内存自签 ECDSA P-256 TLS 1.3 证书 |
| `--tls-ca-out` | string | 空 | 搭配 `--tls-self-signed` 将自签证书原子写入文件，供客户端 `--tls-ca` 信任 |
| `--disable-http3` | bool | `false` | 关闭 `https://` 上的 UDP/QUIC HTTP/3 监听（等价环境变量 `OMF_DISABLE_HTTP3=1`） |
| `--disable-http1` | bool | `false` | 立即禁用已弃用的 HTTP/1.1 监听（仅开放 HTTP/3 + HTTP/2 或 `h2c`） |
| `--disable-http2` | bool | `false` | `[DEPRECATED]` 关闭 HTTP/2（及 `h2c`），强制仅保留已弃用的 HTTP/1.1（将在未来版本移除） |
| `--auth-token` | string | 空 | 开启 Bearer Token 鉴权（保护 `/omf.v2.Service/*`，推荐改用环境变量 `OMF_RPC_TOKEN` 避免命令历史泄露；`/healthz` 免鉴权） |
| `--default-ffmpeg` / `--default-dir` / `--default-installation-id` / `--default-from-env` | string / bool | 空 | 服务端默认 FFmpeg 目标选择器（等价环境变量 `OMF_DEFAULT_*`，四者互斥；单请求显式参数优先覆盖） |
| `--max-concurrent` | int | `16` | 最大并发请求数（信号量限流，超出后排队直至获得槽位或上下文取消） |
| `--request-timeout` | duration | `60s` | 服务端单次请求执行超时上限（Go duration，如 `30s`、`2m`） |
| `--idle-timeout` | duration | 空（禁用） | 空闲无活动自动优雅退出时长（如 `5m`），适合按需拉起的桌面端伴随进程 |
| `--ready-file` | string | 空 | 端口/IPC 绑定成功后原子写入就绪 JSON 文件，服务退出时自动删除 |

### 4.2 `--ready-file` 就绪契约与动态端口绑定

推荐外部进程管理器（如桌面端 CodecPilot、CI 脚本或测试框架）使用 `:0` 随机端口 + `--ready-file` 轮询启动状态，避免硬编码端口冲突：

```bash
one-more-ffmpeg serve \
  --listen https://127.0.0.1:0 \
  --tls-self-signed \
  --tls-ca-out /tmp/omf-ca.pem \
  --ready-file /tmp/omf-ready.json \
  --idle-timeout 10m
```

绑定成功后，`/tmp/omf-ready.json` 被原子写入（注意指纹字段名为 **`tls_sha256`**，为 64 位小写 SHA-256 十六进制）：

```json
{
  "protocol": "omf.rpc/v2",
  "version": "1.4.13",
  "transport": "https",
  "endpoint": "https://127.0.0.1:54321",
  "http_url": "https://127.0.0.1:54321",
  "protocols": ["h3", "h2", "http/1.1"],
  "deprecated_protocols": ["http/1.1"],
  "h2c_upgrade": false,
  "codecs": ["json", "cbor", "ndjson"],
  "features": ["typed-rpc-v2", "raw-ndjson", "unified-prefixes", "cbor-raw", "ndjson-codec", "rpc-header-target", "bearer-auth", "simd-baseline", "http3"],
  "simd_baseline": "x86-64-v2+avx",
  "auth_required": false,
  "default_target_configured": false,
  "tls_sha256": "a1b2c3d4e5f6...",
  "pid": 12345,
  "started_at": "2026-12-25T08:00:00Z"
}
```

- **Windows `:0` 双栈避让**：Windows 上 Hyper-V / WSL2 常保留大段 UDP 排除端口。当 `--listen https://...:0` 首次选中的 TCP 端口对应的 UDP 不可用时，服务端自动切换为 **UDP-first** 策略（先绑定 UDP `:0`，再在同端口绑定 TCP，最多重试 16 次），确保 HTTP/3 与 HTTP/2 共用同一端口。
- **优雅退出**：收到 `SIGINT` / `SIGTERM` 或触发 `--idle-timeout` 时，停止接受新连接，给予在途请求最多 `5s` 优雅收尾窗口，随后关闭 HTTP/3 与 TCP 监听并清理 UDS 文件与 `--ready-file`。

---

## 5. 底层网络协议、线编码与自动回退细节

本节面向需要用任意语言（Python / TypeScript / Rust / C# / curl）直接对接 OneMoreFFmpeg 服务端而不依赖 Go SDK 的开发者。

### 5.1 HTTP 端点与 CORS 契约

| 路径 | HTTP 方法 | Content-Type | 用途 |
|---|---|---|---|
| `/healthz` | `GET` / `HEAD` | 响应 `application/json` | 轻量健康检查、返回服务元信息、协议列表（含 `deprecated_protocols`）与当前 `http_protocol`；也是客户端 QUIC / h2c 探活目标 |
| `/omf.v2.Service/<Unary>` | `POST` | 请求/响应 `application/json`、`application/cbor` 或 `application/ndjson` | Connect-RPC v2 一元调用（支持 `Content-Encoding: gzip`） |
| `/omf.v2.Service/<Stream>` | `POST` | 请求/响应 `application/connect+json`、`application/connect+cbor` 或 `application/connect+ndjson` | Connect-RPC v2 服务端流式帧推送 |
| `/omf.v2.Service/<Query\|Stream>` | `POST` | 请求 `application/json` + `Accept: application/x-ndjson` | 原始 NDJSON 逐帧刷盘直出（无需 5 字节 Connect 二进制封包，支持 `Content-Encoding: gzip` 与 `Connect-Timeout-Ms`） |
| 任意路径 | `OPTIONS` | `204 No Content` | CORS 预检响应 |

默认 CORS 响应头：

- `Access-Control-Allow-Origin: *`
- `Access-Control-Allow-Methods: GET, POST, DELETE, OPTIONS`
- `Access-Control-Allow-Headers: Authorization, Content-Type, Accept, Connect-Protocol-Version, Connect-Timeout-Ms, Content-Encoding, Accept-Encoding, X-Request-Id, Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID, X-OMF-Default-FFmpeg, X-OMF-Default-Dir, X-OMF-Default-Installation-Id`
- `Access-Control-Expose-Headers: Connect-Protocol-Version, Content-Encoding, Alt-Svc, Deprecation, Warning, X-OMF-Deprecated-Protocol, X-OMF-H2C-Upgrade, X-OMF-Protocol-Version, X-OMF-Server-Version, Upgrade, X-Request-Id, Mcp-Session-Id, MCP-Protocol-Version`

### 5.2 Connect Unary 报文规范

向任一一元 Procedure 发送标准 HTTP `POST` 即可（无需额外 JSON-RPC 包装层）：

- **必需请求头**：
    - `Content-Type: application/json`（或 `application/cbor`）
    - `Connect-Protocol-Version: 1`
- **可选请求头**：
    - `Connect-Timeout-Ms: 15000`（请求级毫秒超时，服务端将其转换为 `ctx` deadline）
    - `Content-Encoding: gzip` / `Accept-Encoding: gzip`
    - `X-Request-Id: <trace-id>`（调用方自定义请求追踪 ID，响应头原样回传）
    - **`X-OMF-Default-FFmpeg` / `X-OMF-Default-Dir` / `X-OMF-Default-Installation-Id`**（特性标签 `rpc-header-target`，三者互斥）：按单次请求覆盖默认 FFmpeg 目标（同时支持 Connect Unary、Connect Server-Streaming 与原始 `Accept: application/x-ndjson`；三层优先级：**请求体显式目标字段 > HTTP 请求头 > 服务端 `--default-*`/`OMF_DEFAULT_*`**；校验严格位于 Bearer `withAuth` 之后——未授权先返回 `401`——且早于并发槽位占用；重复异值、多头冲突、控制字符、UNC/混合斜杠路径、远程协议 scheme、`--` 或帮助/补全标志均返回 `invalid_argument` / `400`）
- **成功响应**：HTTP `200 OK`，Body 直接是响应 DTO 的 JSON（或 CBOR）对象。
- **错误响应**：HTTP `4xx`/`5xx`，Body 为标准 Connect 错误 JSON：

```json
{
  "code": "invalid_argument",
  "message": "command \"serve\" cannot be invoked recursively over RPC"
}
```

常见 Connect 错误码与 HTTP 状态码映射：

| Connect `code` | HTTP 状态码 | 触发场景 |
|---|---|---|
| `invalid_argument` | `400` | 空 `args`、非法 `output_format`、试图递归调用 `serve`/`client`、传入禁止的 `--output-file`/`--output`/`--cache-dir`/`--proxy`/`--scan` 或危险 `input` URL |
| `permission_denied` | `403` | `Exec` / `ExecStream` 尝试调用非只读白名单命令（如 `install`、`uninstall`、`env`、`download`、`provider`、`update`） |
| `canceled` | `499` / `408` | 客户端断开、等待并发信号量期间取消 |
| `deadline_exceeded` | `408` / `504` | 超过 `Connect-Timeout-Ms` 或服务端 `--request-timeout` |
| `resource_exhausted` | `429` / `413` | 请求体超过 `4 MiB` 上限 |
| `unimplemented` | `404` / `501` | 调用不存在的 Procedure 路径 |
| `unavailable` | `503` | 传输层瞬断或服务不可达（`pkg/rpcclient` 在配置 `MaxRetries > 0` 时仅对此类瞬时错误重试） |

### 5.3 Connect Server-Streaming 帧封包规范（5 字节包头）

`/omf.v2.Service/ExecStream` 与 `/omf.v2.Service/PreflightStream` 遵循 Connect Streaming 协议，**请求体与响应体均由一条或多条 5 字节包头的二进制帧组成**：

```text
+------------------+-----------------------------------+---------------------------+
| Flags (1 byte)   | Payload Length (4 bytes, Big-End) | Payload Bytes (N bytes)   |
+------------------+-----------------------------------+---------------------------+
```

- **请求头**：
    - `Content-Type: application/connect+json`、`application/connect+cbor` 或 `application/connect+ndjson`
    - `Connect-Protocol-Version: 1`
- **请求体**：发送 **1 帧**，其中 `Flags = 0x00`（不压缩）或 `0x01`（gzip 压缩），`Length` 为请求 JSON/CBOR/NDJSON 字节长度，`Payload` 为 `ExecParams` 或 `PreflightParams`。
- **响应体**：服务端连续推送多帧：
    - **数据帧（`Flags = 0x00` 或 `0x01`）**：解压后为 `StreamFrameMessage` 对象 `{"frame": <契约 v2 StreamFrame>}`，其中 `frame` 即为标准的 `omf.stream/v2` 帧（`type` 为 `meta` / `item` / `end` / `error`）。
    - **结束帧（`Flags = 0x02` 或 `0x03`，EndStreamResponse）**：标志流正常或异常结束。成功时载荷为 `{}`；异常时载荷为 `{"error": {"code": "...", "message": "..."}}`。

### 5.4 JSON、CBOR 与 NDJSON 编解码安全上限

- **JSON**：Go `encoding/json/v2`，空输入视为空对象。
- **NDJSON**：`CodecNDJSON`（`application/ndjson` / `application/connect+ndjson`）基于 `encoding/json/v2` 输出换行结尾 JSON；原始 `Accept: application/x-ndjson` 响应逐帧调用 `json.MarshalWrite` + `http.Flusher` 即时刷盘，支持受限 `Content-Encoding: gzip` 解压（超过 `MaxBodyBytes` 返回 `413 resource_exhausted`）与 `Connect-Timeout-Ms` 超时夹紧。
- **CBOR**：`fxamacker/cbor/v2` Core Deterministic 编码；解码端强制启用：
    - 拒绝重复键（`DupMapKeyEnforcedAPF`）
    - 最大嵌套层级：`32`
    - 单数组最大元素数：`65,536`
    - 单 Map 最大键值对数：`65,536`
    - 客户端编解码器读缓冲硬上限：`32 MiB`（服务端单请求体硬上限：`4 MiB`）

### 5.5 协议协商与自动回退状态机（HTTP/3 · HTTP/2 · h2c · 弃用 HTTP/1.1）

`pkg/rpcclient.FallbackRoundTripper` 保证高可用且绝不破坏幂等性：

1. **规范前缀与严格端点**：加密标准端点统一用 `https://`（支持 H3/H2/弃用 HTTP/1.1），严格 QUIC 统一用 `quic://`（直接锁定 QUIC HTTP/3 不回退 TCP），明文统一用 `http://`（默认优先 `h2c` 并支持 RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动升级；加 `--disable-http1` 锁定纯 `h2c`）；旧别名 `h3://` / `h2://` / `h2c://` 自动归一化并提示 `OMF-W1010`。
2. **首次连接幂等探活（`sync.Once`）**：
    - 对 `https://` 端点，若未传 `--disable-http3` 且未设 `OMF_DISABLE_HTTP3=1`，发起 `1.5s` 超时的 `GET /healthz`（QUIC，`KeepAlivePeriod: 15s`、`MaxIdleTimeout: 45s`）；
    - 对明文 `http://` 与本机 IPC（Named Pipe / UDS），首次探活优先协商 **`h2c`**（明文 HTTP/2）。
3. **自动降级与 HTTP/1.1 弃用告警（`OMF-W1009`）**：
    - `https://` 遇 UDP 黑洞或服务端未开 HTTP/3 时，在 `1.5s` 内切换至 TCP TLS 1.3 HTTP/2（`h2`）；
    - 仅在服务端未启用 HTTP/2/`h2c` 或客户端显式传 `--disable-http2`（且未传 `--disable-http1`）时才降级至已弃用的 `http/1.1`，并触发 `Deprecation: true` / `Warning: 299 - "OMF-W1009: ..."` / `X-OMF-Deprecated-Protocol: http/1.1` 与客户端 `stderr` 告警。
4. **绝不重放非幂等 POST**：若运行中途 QUIC 或 `h2c` 断连，客户端只会将传输层降级（供后续请求使用），仅对幂等 `GET`/`HEAD` 自动重试，**绝不**静默重放正在传输中的 `POST` 请求体。
5. **抑制 QUIC 缓冲区告警**：客户端包初始化时若未显式设置 `QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING`，默认设为 `"true"`，避免容器/默认 Linux 内核参数下 stderr 刷屏。

---

## 6. 19 个 Connect-RPC v2 Procedure 全量契约

客户端（`one-more-ffmpeg client call` 与 `rpcclient.ResolveSpec`）对每个 Procedure 同时接受 **完整路径**、**短名**（大小写不敏感的简写）与 **点分别名**。

### 6.1 Procedure 总览表

| 点分别名 | 短名 | 完整 Connect Procedure 路径 | 类型 | 只读 | 执行路径 |
|---|---|---|---|---|---|
| `omf.ping` | `Ping` | `/omf.v2.Service/Ping` | Unary | 是 | 服务端直出元信息（含 `auth_required`） |
| `omf.methods` | `Methods` | `/omf.v2.Service/Methods` | Unary | 是 | 返回全部 19 个方法目录 |
| `omf.version` | `Version` | `/omf.v2.Service/Version` | Unary | 是 | 直调 `internal/engine` |
| `omf.hardware` | `Hardware` | `/omf.v2.Service/Hardware` | Unary | 是 | 直调 `internal/engine`（支持 `include_virtual` / `skip_runtime_probe`） |
| `omf.detect` | `Detect` | `/omf.v2.Service/Detect` | Unary | 是 | 直调 `internal/engine`（独立 `DetectParams`，支持 `dir`/`no_path`/`no_env`/`no_common`/`no_managed`/`isolated`/`no_validate`，返回 `usable`） |
| `omf.doctor` | `Doctor` | `/omf.v2.Service/Doctor` | Unary | 是 | 直调 `internal/engine`（支持 `strict`） |
| `omf.validate` | `Validate` | `/omf.v2.Service/Validate` | Unary | 是 | 直调 `internal/engine` 实时三件套校验（返回 `usable`） |
| `omf.capabilities.list` | `CapabilitiesList` | `/omf.v2.Service/CapabilitiesList` | Unary | 是 | 直调 `internal/engine`（支持 `match` / `flags` / `refresh` / 分页双写 `next_cursor`） |
| `omf.capabilities.topic` | `CapabilitiesTopic` | `/omf.v2.Service/CapabilitiesTopic` | Unary | 是 | 直调 `internal/engine`（查询编码器/滤镜/复用器帮助主题） |
| `omf.capabilities.options` | `CapabilitiesOptions` | `/omf.v2.Service/CapabilitiesOptions` | Unary | 是 | 直调 `internal/engine`（查询 `basic`/`long`/`full` 通用 CLI 选项） |
| `omf.capabilities.profile` | `CapabilitiesProfile` | `/omf.v2.Service/CapabilitiesProfile` | Unary | 是 | 直调 `internal/engine`（单次聚合 15 类计数、指纹、硬件可用性与样例） |
| `omf.capabilities.common_args` | `CapabilitiesCommonArgs` | `/omf.v2.Service/CapabilitiesCommonArgs` | Unary | 是 | 直调 `internal/engine`（支持裸组件名自动消歧、双命名空间合并与空 `arg` 全量范围查询） |
| `omf.capabilities.inspect` | `CapabilitiesInspect` | `/omf.v2.Service/CapabilitiesInspect` | Unary | 是 | 直调 `internal/engine`（解析复合参数与滤镜链） |
| `omf.capabilities.batch` | `CapabilitiesBatch` | `/omf.v2.Service/CapabilitiesBatch` | Unary | 是 | 直调 `internal/engine`（单请求并发批量查询多项能力，支持 `count_only`） |
| `omf.capabilities.check_args` | `CapabilitiesCheckArgs` | `/omf.v2.Service/CapabilitiesCheckArgs` | Unary | 是 | 直调 `internal/engine`（静态/1:1 合成短链/可选 `verify_decode` 与 `probe_subtitle` 命令诊断，输出 `probe_input_mode`） |
| `omf.preflight` | `Preflight` | `/omf.v2.Service/Preflight` | Unary | 是 | 直调 `internal/engine`（支持 `codecs` 数组/逗号字符串双兼容及全量过滤） |
| `omf.preflight.stream` | `PreflightStream` | `/omf.v2.Service/PreflightStream` | Server Stream | 是 | 直调 `internal/engine` 流式推帧 |
| `omf.exec` | `Exec` | `/omf.v2.Service/Exec` | Unary | 否 | 引擎直调或进程内 CLI 管线 |
| `omf.exec.stream` | `ExecStream` | `/omf.v2.Service/ExecStream` | Server Stream | 否 | 进程内 CLI NDJSON 逐帧推送 |

### 6.2 `Ping` 与 `GET /healthz`

- **请求**：`{}`（空 JSON 对象）
- **响应（`PingResult`）**：

```json
{
  "ok": true,
  "status": "ready",
  "protocol": "omf.rpc/v2",
  "version": "1.4.13",
  "transport": "https",
  "endpoint": "https://127.0.0.1:9455",
  "http_url": "https://127.0.0.1:9455",
  "protocols": ["h3", "h2", "http/1.1"],
  "deprecated_protocols": ["http/1.1"],
  "h2c_upgrade": false,
  "codecs": ["json", "cbor", "ndjson"],
  "features": ["typed-rpc-v2", "raw-ndjson", "unified-prefixes", "cbor-raw", "ndjson-codec", "rpc-header-target", "bearer-auth", "simd-baseline", "http3"],
  "simd_baseline": "x86-64-v2+avx",
  "default_target_configured": false,
  "http_protocol": "h3",
  "server_time": "2027-01-01T08:05:12Z"
}
```

### 6.3 `Methods`

- **请求**：`{}`
- **响应（`MethodsResult`）**：

```json
{
  "protocol": "omf.rpc/v2",
  "methods": [
    {
      "name": "omf.ping",
      "procedure": "/omf.v2.Service/Ping",
      "description": "Health and server metadata check",
      "read_only": true
    },
    {
      "name": "omf.exec.stream",
      "procedure": "/omf.v2.Service/ExecStream",
      "description": "Server-stream live NDJSON frames for a OneMoreFFmpeg command",
      "read_only": false,
      "streaming": true
    }
  ]
}
```

### 6.4 通用返回值 `ExecResult`（全部 15 个一元命令 Procedure 共用）

所有命令型 Unary Procedure 均返回统一的 `ExecResult` 信封：

| 字段 | 类型 | 说明 |
|---|---|---|
| `exit_code` | int | CLI 等价退出码（`0` 成功，`1` 运行期错误，`2` 参数/用法错误，`130` 取消） |
| `format` | string | 实际返回格式：`json` / `ndjson` / `text` |
| `payload` | JSON object | `format == "json"` 时的完整契约 v2 文档（`omf.<domain>/v2` 或 `omf.error/v2`） |
| `frames` | JSON array | `format == "ndjson"` 时的契约 v2 帧列表 |
| `text` | string | `format == "text"` 或非 JSON 输出时的纯文本 |
| `stderr` | string | 捕获的诊断/日志输出（硬上限 **16 KiB**，超出截断并附 `\n...(truncated)`） |
| `duration_ms` | int64 | 服务端实际执行耗时（毫秒） |

### 6.5 `Version` / `Hardware` / `Doctor`（`SimpleQueryParams`）与 `Detect`（`DetectParams`）

- **`Version` / `Hardware` / `Doctor`（`SimpleQueryParams`）**：

```json
{
  "output_format": "json",
  "detail": "standard",
  "where": "vendor == 'nvidia'",
  "no_cache": false
}
```

- **`Detect`（`DetectParams`）**：独立强类型参数，支持 `dir`（拒绝 UNC 与远程协议 scheme 防 NTLM 外泄）、`no_path`、`no_env`、`no_common`、`no_managed`、`isolated`、`no_validate`、`no_cache`、`output_format`、`detail`、`where`、`limit`、`cursor`（`CapabilitiesCheckArgsParams` 同步支持 `probe_subtitle: "auto"|"none"|"text"|"bitmap"`；全量 RPC `dir`/`ffmpeg` 参数均统一阻断 UNC 与远程协议 scheme）。
- `PingResult`、`ReadyInfo` 与 `rpcclient.ServerCapabilities` 同步暴露 `default_target_configured` 与 `default_target_kind`（不泄露宿主机路径）。
- `output_format`（可选，`[EXPERIMENTAL]`）：`json`（默认）或 `ndjson`（实验性：返回 `format: "ndjson"` 与 `frames` 数组）
- `detail`（可选）：`compact`（默认）/ `standard` / `full`
- `where`（可选，`[EXPERIMENTAL]`）：动态过滤表达式（语法见 [`WHERE_EXPRESSIONS.md`](WHERE_EXPRESSIONS.md)；远程调用统一使用该 RPC 字段，不要传 CLI 根级 `--where`）
- `no_cache`（可选）：跳过探测缓存强制实时采集

### 6.6 `CapabilitiesList`（`CapabilitiesListParams`）

```json
{
  "kind": "encoders",
  "installation_id": "",
  "dir": "",
  "ffmpeg": "",
  "output_format": "json",
  "detail": "standard",
  "where": "media_type == 'video' && name contains '264'",
  "limit": 20,
  "cursor": "",
  "no_cache": false
}
```

- `kind`：留空返回全部 19 项能力总览；指定种类支持 `formats` / `encoders` / `decoders` / `codecs` / `filters` / `hwaccels` / `protocols` / `bsfs` / `muxers` / `demuxers` / `devices` / `pix_fmts` / `layouts` / `sample_fmts` / `buildconf`。
- `installation_id` / `dir` / `ffmpeg`：可选指定目标 FFmpeg 安装 ID、目录或可执行文件路径（最多三选一；多安装主机推荐传 `installation_id`）；留空自动发现。
- `output_format`（可选，`[EXPERIMENTAL]`）：`json`（默认）或 `ndjson`。
- `limit` / `cursor`：分页拉取大量能力条目（响应体 `data` 与信封顶层双写 `next_cursor`）。

#### 6.6.1 `CapabilitiesOptions`、`CapabilitiesProfile`、`CapabilitiesCommonArgs` 与 `CapabilitiesBatch`

- **`CapabilitiesOptions`（`CapabilitiesOptionsParams`）**：`scope`（`"basic"` / `"long"` / `"full"`，默认 `"long"`）、`match` 及通用目标/缓存参数（`installation_id`/`dir`/`ffmpeg`/`detail`/`where`/`refresh`/`no_cache`）。
- **`CapabilitiesProfile`（`CapabilitiesProfileParams`）**：无需业务必填参数，单次聚合返回 FFmpeg `installation_id`、`fingerprint`、版本、15 类能力计数、`hwaccels`、硬件可用标记与样例（`compact` 档位亦保留 `installation_id` 与 `fingerprint`）。
- **`CapabilitiesCommonArgs`（`CapabilitiesCommonArgsParams`）**：`arg` 与 `scope_topic`（可选）；`scope_topic` 支持 6 命名空间裸名消歧（`encoder` / `decoder` / `filter` / `muxer` / `demuxer` / `protocol`）与双命名空间自动合并（如 `mp4` 合并 `muxer+demuxer`），传 `scope_topic` 时可留空 `arg` 列出该作用域全部参数，且零全局 `-h full` 噪声泄漏，结构化返回 `scope_topic` 与 `matched_scopes`。
- **`CapabilitiesBatch`（`CapabilitiesBatchParams`）**：单次最多并发执行 32 项查询（`queries`/`lists`/`topics`/`options`/`common_args`/`inspect`/`all`），支持 `count_only: true` 使列表项仅返回计数而不展开明细行。
- **`CapabilitiesCheckArgs`（`CapabilitiesCheckArgsParams`）**：`commands`（1–16 条完整或部分 FFmpeg 命令行，单条上限 **`4096 B`**，与 MCP 对齐）、`static_only`、`verify_decode`、`probe_subtitle`（`auto`/`none`/`text`/`bitmap`）与 `concurrency`（1–8）；合成探针自动附加 BT.709 色彩元数据并在色彩空间转换失败时输出专用诊断 `colorspace_mismatch`。

### 6.7 `Preflight` 与 `PreflightStream`（`PreflightParams`）

```json
{
  "scope": "auto",
  "all": false,
  "format": "mp4",
  "codecs": "libx264+aac,libx265+aac",
  "input": "",
  "installation_id": "",
  "dir": "",
  "ffmpeg": "",
  "output_format": "json",
  "detail": "standard",
  "where": "status == 'supported'",
  "no_cache": false
}
```

- `Preflight`（Unary）：全部探针完成后一次性返回 `ExecResult`（支持 `output_format: "json"` 或实验性 `"ndjson"`）。自 `v1.4.1` 起，空参数调用（`{}`）默认以 `scope: "auto"` 执行（探测本机硬件目标 + 常用软件编码基线），也支持显式传入 `scope: "auto" | "hardware" | "all"` 或 `all: true`；仅传 `format` 而不传 `codec`/`codecs`/`all` 仍返回 `OMF-E7001`。
- `PreflightStream`（Server Stream）：调用 `internal/engine` 执行预检后，按 `omf.stream/v2` 契约逐帧下发 `meta` / `item*` / `end`（Connect 流式为 `{"frame": <omf.stream/v2 帧>}`，带 `Accept: application/x-ndjson` 时直出原始 NDJSON 行）。
- `input` 安全限制：禁止传入 `http://`、`https://`、`file://`、`pipe:`、`concat:` 等网络或嵌套协议（防范 SSRF）。

### 6.8 `Exec` 与 `ExecStream`（`ExecParams`）

```json
{
  "args": ["capabilities", "check-args", "--static-only", "-c:v libx264 -crf 23 -c:a aac"],
  "output_format": "json",
  "detail": "standard",
  "where": "",
  "limit": 50,
  "cursor": "",
  "no_cache": false,
  "timeout_ms": 15000
}
```

关键安全约束：

- **严格只读白名单**：`args[0]` 必须为允许的只读查询命令（`version`、`detect`、`validate`、`capabilities`、`hardware`、`preflight`、`doctor`），禁止前导标志绕过（如 `["--quiet", "serve"]`）及任何修改/安装/卸载/递归命令（返回 `permission_denied` / `invalid_argument`）。
- **禁止危险标志**：禁止 `--output-file` / `-output-file` / `--output` / `-output`、`--cache-dir`、`--proxy`、`--github-mirror`、`--scan`/`--roots`/`--recursive`、`--help`/`--usage`/`--generate-shell-completion` 及含控制字符（NUL/CR/LF）的参数。
- `output_format` 仅支持 `json`（默认）、`ndjson`（实验性）、`text`；`ExecStream` 自动强制 `ndjson` 流式推送。
- `timeout_ms` 仅能**收紧**服务端 `--request-timeout`，无法突破服务端全局超时上限。

---

## 7. 多语言与多工具调用实战

> **强烈推荐优先使用专业 API 工具进行联调测试**：
> Connect-RPC v2 Unary 接口本质上是标准 `HTTP POST` + `Content-Type: application/json` + `Connect-Protocol-Version: 1`。
> 日常调试建议优先使用 **Postman**、**resterm**、**Bruno**、**Hoppscotch** 或 **VS Code REST Client（`.http`）**，比在命令行（尤其是 Windows PowerShell）手工转义 JSON 省心且不易出错。

### 7.0 推荐：Postman / resterm / `.http` 文件直接调试

将以下片段保存为 `omf-rpc.http`，即可直接用 **resterm** 或 **VS Code REST Client** 一键发送（在 **Postman** 中按相同 URL、Header 和 Raw JSON Body 配置即可）：

```http
@base = http://192.168.1.7:9998

### 1. 健康检查
GET {{base}}/healthz

### 2. Doctor（紧凑 JSON）
POST {{base}}/omf.v2.Service/Doctor
Content-Type: application/json
Connect-Protocol-Version: 1

{
  "detail": "compact"
}

### 3. Doctor（实验性 NDJSON 帧数组）
POST {{base}}/omf.v2.Service/Doctor
Content-Type: application/json
Connect-Protocol-Version: 1

{
  "detail": "compact",
  "output_format": "ndjson"
}

### 4. CapabilitiesList（使用 RPC where 过滤 + installation_id + 分页）
POST {{base}}/omf.v2.Service/CapabilitiesList
Content-Type: application/json
Connect-Protocol-Version: 1

{
  "kind": "encoders",
  "installation_id": "inst-64b59c0ab02d57c2",
  "detail": "standard",
  "where": "name contains '264'",
  "limit": 5
}
```

### 7.1 内置 CLI 客户端（`one-more-ffmpeg client`）

`client` 命令全部专用参数：

| 参数 | 默认值 | 说明 |
|---|---|---|
| `--endpoint` | `local` | 服务端端点（未显式传参时回退读取 `OMF_RPC_ENDPOINT`） |
| `--timeout` | `30s` | 客户端总请求超时（Go duration） |
| `--rpc-codec` | `json` | Connect-RPC v2 线编码：`json`（默认）、`cbor` 或 `ndjson`（已与 `preflight --codec` 彻底隔离） |
| `--auth-token` | 空 | Bearer Token（回退读取 `OMF_RPC_TOKEN`，推荐通过环境变量传递） |
| `--tls-ca` | 空 | 信任的自定义/自签 PEM CA 证书路径 |
| `--tls-insecure-skip-verify` | `false` | 跳过证书校验（仅限本地临时自签调试） |
| `--disable-http3` | `false` | 禁用 QUIC HTTP/3，直接走 TCP HTTP/2 |
| `--disable-http1` | `false` | 禁用已弃用的 HTTP/1.1 回退（强制要求 HTTP/3、HTTP/2 或 `h2c`） |
| `--disable-http2` | `false` | `[DEPRECATED]` 禁用 HTTP/2 / `h2c`（强制回退至已弃用的 HTTP/1.1，触发 `OMF-W1009`） |
| `--params`（`call` 子命令） | 空 | 内联 JSON 请求体，或传 `-` 从 stdin 管道读取 JSON |
| `--params-file`（`call` 子命令） | 空 | 从 UTF-8 JSON 文件读取请求体（自动剥离 PowerShell UTF-8 BOM） |

> **参数位置与本机限制规则**：
>
> - `--output-format`、`--detail`、`--limit`、`--cursor`、`--no-cache` 属于**根命令全局参数**，必须放在 `client` **之前**；`client` 的连接参数放在 `client` 与子命令之间；远端命令参数放在 `exec --` 之后。
> - **`--where` 与 `--output-file` 仅限本机命令使用**：在 `serve` 或 `client` 上传入 CLI 级 `--where` / `--output-file` 会被直接拒绝（`OMF-E7001`）。
> 远程过滤请把 `"where"` 放进 RPC 请求体（例如 `client call /omf.v2.Service/CapabilitiesList --params-file req.json`）。

```bash
# 1) 健康检查（人类文本 / 结构化 JSON）
one-more-ffmpeg client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem ping
one-more-ffmpeg --output-format json client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem ping

# 2) 列出服务端全部 19 个 Procedure
one-more-ffmpeg client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem methods

# 3) 使用 CBOR 线编码直接调用强类型 Procedure（支持短名、点分别名、完整路径；支持实验性 ndjson）
one-more-ffmpeg client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem --rpc-codec cbor \
  call /omf.v2.Service/CapabilitiesList \
  --params '{"kind":"encoders","detail":"standard","where":"media_type == '\''video'\''","limit":5}'

# 4) 通过文件或 stdin 传递 JSON 请求体（跨 Shell 零转义）
printf '{"detail":"compact","output_format":"ndjson"}' | \
  one-more-ffmpeg client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem call /omf.v2.Service/Doctor --params -

# 5) 实时服务端流式拉取 NDJSON 帧（走 /omf.v2.Service/ExecStream）
one-more-ffmpeg --detail standard --limit 5 \
  client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem \
  exec --stream -- capabilities encoders
```

> **Windows PowerShell 5.1 / PowerShell 7 特别注意（引号剥离陷阱）**：
> 在 Windows PowerShell 5.1（以及 `$PSNativeCommandArgumentPassing = 'Legacy'` 下的 pwsh）中，直接把单引号包裹的 JSON 传给原生 `.exe`（如 `--params '{"detail":"compact"}'`）时，PowerShell 会在拼接 Windows 命令行时**静默剥离内部双引号 `"`**，导致程序收到非法 JSON（`OMF-E7005`）或带多余单引号的畸形值（`OMF-E1001`）。
>
> **PowerShell 推荐做法（按推荐程度排序）**：
>
> 1. **最推荐：使用 `--params-file` 或 stdin 管道（`--params -`）**，完全绕开 PowerShell 引号转义：
>
>    ```powershell
>    # 方式 A：通过管道传给 --params -（PowerShell 5.1 / 7 通用，零转义）
>    @{ detail = "compact"; output_format = "ndjson" } | ConvertTo-Json -Compress |
>      one-more-ffmpeg client --endpoint http://192.168.1.7:9998 --rpc-codec cbor call /omf.v2.Service/Doctor --params -
>
>    # 方式 B：写入 JSON 文件再用 --params-file 读取（自动兼容 PS 5.1 UTF-8 BOM）
>    @{ kind = "encoders"; detail = "standard"; where = "name contains '264'"; limit = 5 } |
>      ConvertTo-Json | Set-Content -Encoding UTF8 .\req.json
>    one-more-ffmpeg client --endpoint http://192.168.1.7:9998 call /omf.v2.Service/CapabilitiesList --params-file .\req.json
>    ```
>
> 2. **直接用 `Invoke-RestMethod` 或 Postman / resterm**（见 §7.0 与 §7.6）。
>
> 3. 若必须在 PS 5.1 内联 `--params`，须对双引号做 `\"` 转义：`--params '{\"detail\":\"compact\"}'`。

```powershell
# PowerShell 远程流式调用示例
one-more-ffmpeg --detail standard --limit 5 `
  client --endpoint https://127.0.0.1:9455 --tls-ca .\omf-ca.pem --rpc-codec cbor `
  exec -- capabilities encoders
```

### 7.2 Go 实验性客户端包（`pkg/rpcclient`，`[EXPERIMENTAL]`）

外部 Go 项目（如桌面端 CodecPilot、后台调度服务）可直接导入公开包 `github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient`（**零 `internal/` 依赖**）：

> **下游编译与代理提示**：
> - **编译前置**：`amd64` 平台导入 `pkg/rpcclient` 必须携带 **`GOAMD64=v2`**（启动期校验 `x86-64-v2 + AVX`；不强制要求 `GOEXPERIMENT=simd`，而编译 `one-more-ffmpeg` 主程序同时要求 `GOAMD64=v2` + `GOEXPERIMENT=simd`）。
> - **默认智能代理**：`pkg/rpcclient` 默认使用 `rpcclient.SmartProxyFromEnvironment`——对环回、RFC 1918 私网（`10.0.0.0/8` / `172.16.0.0/12` / `192.168.0.0/16`）、IPv6 ULA、Link-Local、Tailscale CGNAT（`100.64.0.0/10`）与 `.local` / `.ts.net` 自动直连，仅对公网端点遵循 `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`；也可通过 `Config.Proxy` 传入自定义回调或 `rpcclient.NoProxy`。
> - **每请求目标覆写与全量 CBOR `CallRaw`**：客户端可通过 `Config.DefaultTarget`（`rpcclient.DefaultTarget`）设置客户端级默认 `X-OMF-Default-*` 请求头，或通过 `rpcclient.WithDefaultTarget(ctx, target)` 与 `rpcclient.WithRequestID(ctx, id)` 做单次请求覆写（与 `connect.NewClientContext` 隔离兼容，非法头零重试直接返回 `CodeInvalidArgument`，自定义 `ConnectTransport` 自动克隆上下文且不污染调用方 `CallInfo`）；`Call`/`CallRaw` 对全部 17 个 Unary Procedure（含 `CapabilitiesOptions` 与 `CapabilitiesProfile`）均支持 JSON 与 CBOR 原生编码。
> - **分页与元信息解包**：优先使用 `rpcclient.DecodeDataWithMeta[T](res)` 同时读取载荷 `Data` 与顶层信封 `Cursor` / `Detail` / `Warnings`（`CapabilityListView` 亦同步输出 `next_cursor`）。
> - **端点隔离识别**：若无法确定目标端口是 Connect-RPC 还是纯 MCP Streamable HTTP，先调 `rpcclient.ProbeHealthz` 检查 `IsMCPOnly()` 或捕获 `rpcclient.ErrMCPOnlyEndpoint`。
> - **浏览器 / WebView2 反向代理限制**：浏览器 `fetch` 与 Go `httputil.ReverseProxy` 无法直接代理 UDP `quic://`；桌面 WebView 场景应改走 Go 后端 `pkg/rpcclient` 或服务端返回的 `http_url`。

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

func main() {
	// 1. 解析端点（规范前缀：local / pipe:// / unix:// / https:// / quic:// / http://；旧别名 h3:// / h2:// / h2c:// 自动归一化）
	//    使用 "local" 时第二个参数传入数据目录；网络端点可传空字符串。
	ep, err := rpcclient.ParseEndpoint("https://127.0.0.1:9455", "")
	if err != nil {
		log.Fatal(err)
	}

	// 2. 构建 Connect-RPC v2 客户端（TLS 1.3 + H3->H2 自动回退 + 证书指纹固定 + 动态能力发现 + CBOR/NDJSON + 瞬断重试）
	//    也可用 rpcclient.NewFromReadyFile(ctx, "/tmp/omf-ready.json", rpcclient.Config{Codec: rpcclient.CodecCBOR}) 自动读取端点与 tls_sha256！
	client, err := rpcclient.New(rpcclient.Config{
		Endpoint:               ep,
		Timeout:                15 * time.Second,
		Codec:                  rpcclient.CodecCBOR, // 可选 rpcclient.CodecJSON（默认）、rpcclient.CodecCBOR 或 rpcclient.CodecNDJSON
		CAFile:                 "./omf-ca.pem",      // 生产使用系统根证书时留空；或直接传 ExpectedTLSFingerprint 做 SHA-256 TOFU 固定
		ExpectedTLSFingerprint: "",                  // 可选：填 ReadyInfo.TLSFingerprint，无需分发 CA 文件即可防中间人攻击
		DisableHTTP1:           true,                // 禁用已弃用的 HTTP/1.1 回退
		OnDeprecatedPrefix: func(raw, canonical, warning string) {
			log.Printf("OMF-W1010: %s -> %s (%s)", raw, canonical, warning)
		},
		MaxRetries:    2, // 仅对传输层瞬断 / CodeUnavailable 做指数退避重试
		RetryDelay:    50 * time.Millisecond,
		MaxRetryDelay: 400 * time.Millisecond,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// 3. 动态发现服务端能力与 SIMD 基线（面向未来版本解耦：不硬编码方法或特性列表）
	caps, err := client.DiscoverCapabilities(ctx)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("connected: version=%s negotiated=%s simd=%s features=%v hasCheckArgs=%v\n",
		caps.Version, client.NegotiatedProtocol(), caps.SIMDBaseline, caps.Features, caps.HasMethod("CapabilitiesCheckArgs"))

	// 4. 强类型 Unary 调用（Hardware / CapabilitiesList / Preflight / Exec）
	hw, err := client.Hardware(ctx, rpcclient.SimpleQueryParams{Detail: "standard"})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("hardware exit=%d duration=%dms payload=%s\n", hw.ExitCode, hw.DurationMS, string(hw.Payload))

	// 5. Go 1.27 iter.Seq2 实时流式消费 ExecStream（支持随时 break 取消服务端执行）
	for frame, err := range client.StreamFrames(ctx, rpcclient.ExecParams{
		Args:   []string{"capabilities", "encoders"},
		Detail: "compact",
		Limit:  5,
	}) {
		if err != nil {
			log.Fatal(err)
		}
		var hdr struct {
			Type string `json:"type"`
			Seq  int    `json:"seq"`
		}
		_ = json.Unmarshal(frame, &hdr)
		fmt.Printf("[stream frame] seq=%d type=%s bytes=%d\n", hdr.Seq, hdr.Type, len(frame))
	}
}
```

### 7.3 `curl` 直接调用（HTTPS / HTTP/3 / Unix Socket / gzip）

```bash
# 1) 健康检查（可查看协议与服务端元信息）
curl -sS --cacert ./omf-ca.pem https://127.0.0.1:9455/healthz | jq .

# 2) Unary JSON 调用（Version）
curl -sS --cacert ./omf-ca.pem https://127.0.0.1:9455/omf.v2.Service/Version \
  -H 'Content-Type: application/json' \
  -H 'Connect-Protocol-Version: 1' \
  -H 'Connect-Timeout-Ms: 10000' \
  -d '{"detail":"standard"}' | jq '.payload'

# 3) 查询视频编码器（带 --where 与分页）
curl -sS --cacert ./omf-ca.pem https://127.0.0.1:9455/omf.v2.Service/CapabilitiesList \
  -H 'Content-Type: application/json' \
  -H 'Connect-Protocol-Version: 1' \
  -d '{"kind":"encoders","detail":"standard","where":"media_type == '\''video'\''","limit":5}' \
  | jq '.payload.data.items[].name'

# 4) 支持 HTTP/3 的 curl 强制测试 QUIC（需 curl 编译带 HTTP/3 支持）
curl -sS --http3 --cacert ./omf-ca.pem https://127.0.0.1:9455/healthz

# 5) Linux 直接调用 Unix Domain Socket（无需任何网络端口）
curl -sS --unix-socket /tmp/omf-shared.sock \
  http://omf.local/omf.v2.Service/Hardware \
  -H 'Content-Type: application/json' \
  -H 'Connect-Protocol-Version: 1' \
  -d '{"detail":"compact"}' | jq '.payload'

# 6) 使用原始 Accept: application/x-ndjson 直出流（无需 Connect 5 字节封包）
curl -sS --cacert ./omf-ca.pem https://127.0.0.1:9455/omf.v2.Service/Hardware \
  -H 'Content-Type: application/json' \
  -H 'Accept: application/x-ndjson' \
  -d '{"detail":"standard"}'
```

### 7.4 Python（`httpx`）同步、CBOR 与流式帧解析

> **环回代理防坑**：在 Windows / Linux 上若系统配置了 `HTTP_PROXY` / `HTTPS_PROXY`，调用 `127.0.0.1` 时务必给 `httpx.Client` 传入 **`trust_env=False`**，防止请求被错误转发至代理服务器。

```python
import json
import struct
import httpx

BASE = "https://127.0.0.1:9455"
CA_FILE = "./omf-ca.pem"


def call_unary(client: httpx.Client, procedure: str, body: dict) -> dict:
    resp = client.post(
        f"{BASE}/omf.v2.Service/{procedure}",
        headers={
            "Content-Type": "application/json",
            "Connect-Protocol-Version": "1",
            "Connect-Timeout-Ms": "15000",
        },
        json=body,
    )
    resp.raise_for_status()
    return resp.json()


def call_server_stream(client: httpx.Client, procedure: str, body: dict):
    """直接按 Connect Streaming 5 字节包头规范收发流式帧（无需额外 SDK）。"""
    payload = json.dumps(body).encode("utf-8")
    req_frame = struct.pack(">BI", 0x00, len(payload)) + payload

    with client.stream(
        "POST",
        f"{BASE}/omf.v2.Service/{procedure}",
        headers={
            "Content-Type": "application/connect+json",
            "Connect-Protocol-Version": "1",
        },
        content=req_frame,
    ) as resp:
        resp.raise_for_status()
        buf = bytearray()
        for chunk in resp.iter_bytes():
            buf.extend(chunk)
            while len(buf) >= 5:
                flags, length = struct.unpack(">BI", buf[:5])
                if len(buf) < 5 + length:
                    break
                raw_msg = bytes(buf[5 : 5 + length])
                del buf[: 5 + length]
                msg = json.loads(raw_msg.decode("utf-8"))
                if flags & 0x02:  # EndStreamResponse
                    if "error" in msg:
                        raise RuntimeError(f"Connect stream error: {msg['error']}")
                    return
                yield msg["frame"]


with httpx.Client(verify=CA_FILE, http2=True, timeout=30.0, trust_env=False) as client:
    # 1) Unary 调用
    hw = call_unary(client, "Hardware", {"detail": "standard"})
    print("GPU count:", len(hw["payload"]["data"].get("gpus", [])))

    # 2) Server-Streaming 调用
    for frame in call_server_stream(
        client,
        "ExecStream",
        {"args": ["capabilities", "encoders"], "detail": "compact", "limit": 5},
    ):
        print(frame["type"], frame.get("seq"))
```

### 7.5 TypeScript / Node.js 与浏览器前端（`fetch` + CORS）

Node.js 20+（配置 `NODE_EXTRA_CA_CERTS=./omf-ca.pem` 即可信任自签 CA）或浏览器前端直接调用：

```ts
const BASE = "https://127.0.0.1:9455";

// 1) Unary 调用
async function queryHardware() {
  const res = await fetch(`${BASE}/omf.v2.Service/Hardware`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "Connect-Protocol-Version": "1",
    },
    body: JSON.stringify({ detail: "standard" }),
  });
  if (!res.ok) {
    throw new Error(`RPC failed (${res.status}): ${await res.text()}`);
  }
  const result = await res.json();
  return result.payload;
}

// 2) Server-Streaming（5 字节包头解析）
async function* execStream(args: string[], limit = 10) {
  const payload = new TextEncoder().encode(JSON.stringify({ args, limit, detail: "compact" }));
  const frame = new Uint8Array(5 + payload.length);
  frame[0] = 0x00;
  new DataView(frame.buffer).setUint32(1, payload.length, false); // big-endian
  frame.set(payload, 5);

  const res = await fetch(`${BASE}/omf.v2.Service/ExecStream`, {
    method: "POST",
    headers: {
      "Content-Type": "application/connect+json",
      "Connect-Protocol-Version": "1",
    },
    body: frame,
  });
  if (!res.ok || !res.body) throw new Error(`Stream failed: ${res.status}`);

  const reader = res.body.getReader();
  const dec = new TextDecoder();
  let buf = new Uint8Array(0);

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    const next = new Uint8Array(buf.length + value.length);
    next.set(buf);
    next.set(value, buf.length);
    buf = next;

    while (buf.length >= 5) {
      const flags = buf[0];
      const len = new DataView(buf.buffer, buf.byteOffset, 5).getUint32(1, false);
      if (buf.length < 5 + len) break;
      const msg = JSON.parse(dec.decode(buf.subarray(5, 5 + len)));
      buf = buf.subarray(5 + len);
      if ((flags & 0x02) !== 0) {
        if (msg.error) throw new Error(`${msg.error.code}: ${msg.error.message}`);
        return;
      }
      yield msg.frame;
    }
  }
}
```

### 7.6 Windows PowerShell（`Invoke-RestMethod`）

```powershell
# PowerShell 7+ 原生支持 -SkipCertificateCheck（测试自签证书）或将 CA 导入当前用户受信任根证书
$body = @{ detail = "standard" } | ConvertTo-Json
$res = Invoke-RestMethod `
  -Uri "https://127.0.0.1:9455/omf.v2.Service/Version" `
  -Method Post `
  -Headers @{ "Connect-Protocol-Version" = "1" } `
  -ContentType "application/json" `
  -Body $body `
  -SkipCertificateCheck
$res.payload | ConvertTo-Json -Depth 6
```

---

## 8. 安全边界、并发控制与环境变量

### 8.1 安全策略与反向代理建议

- **可选 Bearer Token 鉴权与请求追踪**：
    - 通过 `--auth-token` 或环境变量 `OMF_RPC_TOKEN` 开启常量时间（`subtle.ConstantTimeCompare`）Bearer 鉴权，自动保护全部 `/omf.v2.Service/*`（包括 Connect Unary/Streaming 与原始 `Accept: application/x-ndjson`），未授权统一返回 `401 Unauthorized` + `WWW-Authenticate: Bearer realm="omf.rpc/v2"`；`GET/HEAD /healthz` 保持免鉴权便于探活。
    - 全请求支持 `X-Request-Id` 透传或自动生成，便于跨进程/跨机器日志关联；公网/多租户场景仍建议前置 **Caddy / Nginx / Tailscale** 提供 TLS 终止与 mTLS/细粒度访问控制。
- **防命令注入与滥用**：
    - `Exec` / `ExecStream` 仅开放**只读查询白名单**（`version`/`detect`/`validate`/`capabilities`/`hardware`/`preflight`/`doctor`），禁止 `install`/`uninstall`/`upgrade`/`update`/`download`/`env`/`journal`/`provider`/`completion` 以及递归 `serve`/`client` 和前导标志绕过。
    - 禁止单/双横杠危险标志（`--output-file`/`-output-file`/`--output`/`--cache-dir`/`--proxy`/`--github-mirror`/`--scan`/`--roots`/`--recursive`/`--help`/`--usage`/`--generate-shell-completion`）与控制字符（NUL/CR/LF）。
    - `Preflight` 与 `Exec` 拦截网络/嵌套协议输入（`http://`/`https://`/`file://`/`pipe:`/`concat:` 等），防范 SSRF。
    - `capabilities check-args` 在实测探针阶段自动拦截 `-report`、`-progress`、`-vstats_file`、`-passlogfile`、`-f tee`、`-f fifo`、`movie=`、`drawtext=textfile=` 等可能越权写盘或外连的 FFmpeg 选项。
    - 所有外部 FFmpeg 进程均通过 `exec.CommandContext` 直调可执行文件，不经 `sh -c` / `cmd.exe /c` 解释，免疫 Shell 命令注入。
- **资源护栏**：
    - 单请求体硬上限 `4 MiB`；HTTP 读头超时 `10s`；`stderr` 截断上限 `16 KiB`。
    - 并发请求数受 `--max-concurrent`（默认 `16`）信号量约束；客户端断连或超时后会立即释放并发槽位并取消底层 FFmpeg 子进程。

### 8.2 相关环境变量

| 环境变量 | 适用角色 | 说明 |
|---|---|---|
| `OMF_RPC_ENDPOINT` | `client` | 未显式传 `--endpoint` 时的默认目标端点 |
| `OMF_RPC_TOKEN` | `serve` & `client` | 可选 Bearer 鉴权令牌（等价 `--auth-token`，推荐用环境变量传递避免进入命令历史） |
| `OMF_INSECURE_HTTP` | `serve` | 设为 `1`/`true` 等价于 `--insecure-http` |
| `OMF_DISABLE_HTTP3` | `serve` & `client` | 设为 `1`/`true` 禁用 UDP/QUIC HTTP/3，直接走 TCP HTTP/2 → HTTP/1.1 |
| `QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING` | `serve` & `client` | `pkg/rpcclient` 默认自动设为 `true` 以静默 Linux/容器 UDP 缓冲区告警 |
| `ONE_MORE_FFMPEG_HOME` | `serve` & `client` | 影响 `--listen local` / `--endpoint local` 派生的默认 Pipe/UDS 路径 |

---

## 9. 常见问题与排错手册（FAQ）

| 现象 / 报错 | 原因 | 排查与解决方法 |
|---|---|---|
| macOS 执行 `serve` 报 `OMF-E1001` | macOS 为客户端专用平台 | 将 `serve` 部署在 Linux 或 Windows 主机，macOS 使用 `one-more-ffmpeg client` 连接 |
| `https://` 报 `x509: certificate is valid for 127.0.0.1, not 192.168.x.x` | 服务端监听 `0.0.0.0` 并用了 `--tls-self-signed`，证书 SAN 不含局域网 IP | 改用 `--listen https://192.168.x.x:9455 --tls-self-signed --tls-ca-out ./omf-ca.pem`，或按 §3 场景 C 用 OpenSSL 签发含目标 IP SAN 的证书 |
| 客户端连 `127.0.0.1` 报 502 / 连接超时 | 系统 `HTTP_PROXY` / `HTTPS_PROXY` 劫持了本机环回请求 | 在 Python `httpx` 中设 `trust_env=False`，或在终端设 `NO_PROXY=127.0.0.1,localhost` |
| 首次 HTTPS 请求固定慢 `1.5s` 后才通 | 防火墙/NAT 丢弃了 UDP（UDP 黑洞），触发 `1.5s` QUIC 探活后自动回退到 HTTP/2 | 若确定网络禁 UDP，给客户端或服务端加 `--disable-http3`（或设 `OMF_DISABLE_HTTP3=1`）即可跳过探活零等待直连 H2 |
| `serve --listen http://...` 直接退出报错 `OMF-E1001` | 明文 HTTP 默认禁止 | 显式传入 `--insecure-http`（或 `OMF_INSECURE_HTTP=1`），或改用 `https://` / `local` |
| `client` 或 `serve` 传入 `--where` / `--output-file` 报 `OMF-E7001` | `--where` 与 `--output-file` 仅限本机命令 | 远程过滤请把 `"where"` 写进 RPC 请求体（配合 `client call --params-file` / `--params -` 或 Postman/resterm）；保存输出请重定向 stdout |
| PowerShell 传 `--params '{"detail":"compact"}'` 报 `OMF-E7005` 或多出单引号 | Windows PowerShell 5.1 剥离原生 `.exe` 参数中的未转义双引号 | 改用 `--params-file req.json`、`ConvertTo-Json \| ... --params -`、`Invoke-RestMethod`，或直接用 Postman / resterm |
| Windows 启动 `serve` 报 UDP 端口被拒绝（`Access is denied`） | 目标端口落在 Hyper-V / WSL2 保留 UDP 端口段内 | 使用 `:0` 自动避让（配合 `--ready-file`），或用 `netsh interface ipv4 show excludedportrange protocol=udp` 避开保留段 |
| `client` 连 `local` 报找不到 Pipe / UDS | 服务端与客户端的 `ONE_MORE_FFMPEG_HOME` 不同，或服务端未启动 | 确认两端 `ONE_MORE_FFMPEG_HOME` 一致，或显式使用同一 `unix:///tmp/omf.sock` / `pipe://my-omf` 路径 |
| 大型 `preflight` 探测中途报 `deadline_exceeded` | 超出客户端 `--timeout`（默认 `30s`）或服务端 `--request-timeout`（默认 `60s`） | 调大两端超时，或改用流式 `PreflightStream` / `exec --stream` 分阶段消费结果 |

---

## 10. 相关文档

- 外部程序集成规范：[`INTEGRATION.md`](../guides/INTEGRATION.md)
- 契约 v2（`omf.*/v2`）与流式帧规范：[`CLI_SCHEMA.md`](CLI_SCHEMA.md)
- `--where` 动态过滤语法：[`WHERE_EXPRESSIONS.md`](WHERE_EXPRESSIONS.md)
- 错误码与警告码注册表（含 `OMF-W1008` / `OMF-W1009`）：[`ERROR_CODES.md`](ERROR_CODES.md)
- 恶劣网络故障注入与双端验证细节：[`E2E_TESTING.md`](../development/E2E_TESTING.md)
