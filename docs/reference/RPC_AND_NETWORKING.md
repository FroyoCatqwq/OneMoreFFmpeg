# 网络通信与 Connect-RPC v2 参考（实验性）

> **状态：`[EXPERIMENTAL]` 实验性功能**（自 `v1.4.0` 预览周期重构为 Connect-RPC v2，协议标识 `omf.rpc/v2`）。
> Connect-RPC v2 协议、TLS 1.3（HTTP/3 → HTTP/2 → HTTP/1.1 自动回退）、CBOR 二进制线编码以及 Go 客户端库 `pkg/rpcclient` 当前均标记为**实验性**，细节可能随后续预览版继续调整；鉴权尚未落地，请仅在可信内网或本机环境测试。

本文专门介绍 OneMoreFFmpeg 的实验性网络通信模型、`one-more-ffmpeg serve` 服务端、`one-more-ffmpeg client` 客户端、Go 客户端包 `pkg/rpcclient`、Connect-RPC v2 方法契约、TLS 1.3 多协议回退与恶劣网络容错机制。

## 1. 设计目标与协议栈（`[EXPERIMENTAL]`）

OneMoreFFmpeg 将核心编码/探测业务逻辑收口到独立的 `internal/engine` 层，并通过 **Connect-RPC v2（`connectrpc.com/connect/v2`）** 同时承载**本机 IPC** 与**跨主机网络通信**：

- **协议层**：Connect-RPC v2（纯 Go 泛型无 Protobuf 绑定），路径规范为 `/omf.v2.Service/<Method>`，原生支持 Unary 与 Server-Streaming RPC，同时保留 `GET /healthz` 轻量健康检查。
- **双线编码（Codec）**：
    - `json`（默认，基于 Go 1.27 标准库 `encoding/json/v2`，`Content-Type: application/json` / `application/connect+json`），跨语言与 `curl` 零门槛。
    - `cbor`（基于 `fxamacker/cbor/v2` 确定性编解码与有界解码，`Content-Type: application/cbor` / `application/connect+cbor`），适合高频结构化调用与低开销传输。
- **传输层与自动回退**：
    - **本机 IPC**：Windows 使用 Named Pipe（`github.com/Microsoft/go-winio`）；Linux 使用 Unix Domain Socket（UDS）。
    - **加密网络（`https://`，`[EXPERIMENTAL]`）**：强制 TLS 1.3，服务端同时监听 UDP/QUIC（HTTP/3）与 TCP（HTTP/2 + HTTP/1.1），响应头附带 `Alt-Svc: h3=":<port>"; ma=86400`。客户端按 **HTTP/3 → HTTP/2 → HTTP/1.1** 自动探测并无感回退。
    - **明文网络（`http://`）**：仅用于开发与受信任内网联调，提供 HTTP/1.1 + h2c，必须显式传 `--insecure-http`（或 `OMF_INSECURE_HTTP=1`）。
- **执行层**：只读与核心查询（`version` / `hardware` / `detect` / `doctor` / `capabilities.list` / `preflight`）直接调用 `internal/engine.Service`，不再依赖 CLI 拼接；`Exec` / `ExecStream` 在进程内复用 CLI 管线，完整保留契约 v2（`omf.*/v2`）与 `--where` 过滤。
- **跨域支持**：所有 HTTP 端点默认返回 Connect 标准 CORS 响应头（含 `Connect-Protocol-Version`、`Connect-Timeout-Ms`、`Content-Encoding` 等），浏览器前端与第三方工具可直接调用。

## 2. 平台支持矩阵

| 平台 | `serve`（服务端） | `client`（客户端） | 本机默认 IPC 传输 |
|---|---|---|---|
| Linux（amd64 / arm64） | 支持 | 支持 | Unix Domain Socket（`<data-root>/omf.sock`） |
| Windows（amd64） | 支持 | 支持 | Named Pipe（`\\.\pipe\one-more-ffmpeg-<hash>`） |
| macOS（arm64） | **不支持（仅客户端）** | 支持 | 仅连接远端 `https://` / `http://` 或已有 `unix://` |

### 为什么 macOS 仅做客户端

macOS 在 `serve` 场景下存在多项系统限制：

1. macOS Sequoia 起对本地网络访问有严格的 Local Network Privacy 弹窗与权限限制。
2. 未签名 CLI 二进制监听 TCP/UDP 端口容易触发应用防火墙反复拦截。
3. UDS 路径 `sun_path` 上限为 104 字节，深层目录易超长失败。
4. 跨用户本地 IPC 隔离规则较严。

因此，`one-more-ffmpeg serve` 在 macOS 上会直接返回 `OMF-E1001`，明确提示在 Linux 或 Windows 运行服务端，再由 macOS 使用 `one-more-ffmpeg client` 连接。

## 3. 端点地址规范

`--listen`（服务端）与 `--endpoint`（客户端）使用统一的端点解析规则：

| 写法 | 传输类型 | 说明 |
|---|---|---|
| `local` 或留空 | `pipe` / `unix` | 自动按当前数据目录派生隔离路径，避免多实例冲突 |
| `pipe://my-omf` 或 `\\.\pipe\my-omf` | `pipe` | Windows Named Pipe（自动补齐 `\\.\pipe\` 前缀） |
| `unix:///tmp/omf.sock` | `unix` | Linux Unix Domain Socket（启动时自动清理失效旧 socket 文件） |
| `https://127.0.0.1:9455` / `https://0.0.0.0:9455` | `https` | `[EXPERIMENTAL]` TLS 1.3 + HTTP/3（QUIC）→ HTTP/2 → HTTP/1.1 自动回退 |
| `http://127.0.0.1:9455` 或 `127.0.0.1:9455` | `http` | 环回明文 HTTP（HTTP/1.1 + h2c，服务端需 `--insecure-http`） |
| `http://0.0.0.0:9455` 或 `0.0.0.0:9455` | `http` | 局域网/全网卡明文监听（需 `--insecure-http`，输出 `OMF-W1008`） |

### 默认本机路径规则与多用户权限

- **Windows Named Pipe**：对规范化后的 `DataRoot` 做 SHA-256，取前 8 字节十六进制生成 `\\.\pipe\one-more-ffmpeg-<16hex>`；SDDL 设为 `D:P(A;;GA;;;OW)(A;;GA;;;SY)(A;;GRGW;;;AU)`，允许同机已认证用户读写连接。
- **Linux UDS**：固定落在 `<DataRoot>/omf.sock`，权限 `0666`；如需跨用户访问请置于共享目录（如 `unix:///tmp/omf.sock`）。

## 4. 启动服务端：`one-more-ffmpeg serve`

### 常用启动方式

```bash
# 1. 本机默认 IPC（推荐用于单机集成）
one-more-ffmpeg serve

# 2. TLS 1.3 + HTTP/3 + HTTP/2 + HTTP/1.1（开发自签证书，并导出 CA 供客户端校验）
one-more-ffmpeg serve --listen https://127.0.0.1:9455 --tls-self-signed --tls-ca-out ./omf-ca.pem

# 3. TLS 1.3 使用已有 PEM 证书与私钥
one-more-ffmpeg serve --listen https://0.0.0.0:9455 --tls-cert ./server.crt --tls-key ./server.key

# 4. 仅启 TCP（关闭 QUIC HTTP/3）
one-more-ffmpeg serve --listen https://127.0.0.1:9455 --tls-self-signed --disable-http3

# 5. 局域网明文 HTTP（必须显式传 --insecure-http 或 OMF_INSECURE_HTTP=1）
one-more-ffmpeg serve --listen http://0.0.0.0:9455 --insecure-http
```

### 全部参数说明

| 参数 | 默认值 | 说明 |
|---|---|---|
| `--listen` | `local` | 监听端点：`local`、`unix:///path`、`pipe://name`、`https://host:port`、`http://host:port` |
| `--insecure-http` | `false` | 显式确认启用明文 HTTP（也可用环境变量 `OMF_INSECURE_HTTP=1`） |
| `--tls-cert` / `--tls-key` | 空 | `https://` 使用的 PEM 证书与私钥路径（需成对提供） |
| `--tls-self-signed` | `false` | 为 `https://` 生成临时内存 ECDSA P-256 TLS 1.3 自签证书（适合开发测试） |
| `--tls-ca-out` | 空 | 配合 `--tls-self-signed` 将自签证书原子写入文件，供客户端 `--tls-ca` 校验 |
| `--disable-http3` | `false` | 在 `https://` 上关闭 UDP/QUIC HTTP/3 监听，仅提供 TCP HTTP/2 + HTTP/1.1 |
| `--disable-http2` | `false` | 关闭 HTTP/2（及 h2c），在 TCP 上仅提供 HTTP/1.1 |
| `--max-concurrent` | `16` | 并发执行上限（信号量限流，超出后排队等待或随上下文取消） |
| `--request-timeout` | `60s` | 单次请求执行超时（Go duration 格式，如 `30s`、`2m`） |
| `--idle-timeout` | 空（禁用） | 无请求空闲超时，到期后自动优雅退出（如 `5m`） |
| `--ready-file` | 空 | 绑定成功后原子写入就绪 JSON，退出时自动删除 |

### 就绪文件（`--ready-file`）格式

适合进程管理器或测试脚本配合 `:0` 随机端口等待服务就绪（Windows 下 `:0` 采用 UDP-first 双栈绑定以自动避开 Hyper-V/WSL2 保留 UDP 端口段）：

```json
{
  "protocol": "omf.rpc/v2",
  "version": "1.4.0-pre7",
  "transport": "https",
  "endpoint": "https://127.0.0.1:54321",
  "protocols": ["h3", "h2", "http/1.1"],
  "codecs": ["json", "cbor"],
  "tls_fingerprint": "sha256:...",
  "pid": 12345,
  "started_at": "2026-12-20T08:00:00Z"
}
```

### 优雅退出

服务端监听 `SIGINT` 与 `SIGTERM`：

- 收到信号或触发 `--idle-timeout` 后，立即停止接收新连接。
- 同时优雅关闭 HTTP/3（QUIC）与 TCP HTTP/2+HTTP/1.1 服务，给予在途请求最多 `5s` 收尾窗口。
- 退出时自动清理 UDS 文件与 `--ready-file`。

## 5. HTTP 端点与传输协议自动回退

### 端点列表

| 路径 | 方法 | 协议 / Content-Type | 用途 |
|---|---|---|---|
| `/healthz` | `GET` / `HEAD` | `application/json` | 轻量健康检查、支持协议列表与服务端元信息（亦用于客户端 QUIC 探测） |
| `/omf.v2.Service/<Unary>` | `POST` | `application/json` 或 `application/cbor`（Connect Unary） | Connect-RPC v2 一元调用，支持 `gzip` 压缩 |
| `/omf.v2.Service/<Stream>` | `POST` | `application/connect+json` 或 `application/connect+cbor` | Connect-RPC v2 服务端流式帧推送 |

- 请求体与单消息硬上限均为 **4 MiB**（超限返回 Connect `resource_exhausted` / HTTP `413`）。
- 未知 Procedure 返回 Connect `unimplemented`（HTTP `501` / `404`）；不支持的 HTTP 方法返回 `405`；HTTP 请求头读取超时固定为 `10s`。

### TLS 1.3 HTTP/3 → HTTP/2 → HTTP/1.1 回退机制

客户端 `FallbackRoundTripper`（`pkg/rpcclient/transport_http3.go`）采用安全、幂等的协商策略：

1. **首次连接幂等探活**：当目标为 `https://` 且未禁用 HTTP/3（未传 `--disable-http3` 且未设 `OMF_DISABLE_HTTP3=1`）时，先通过 QUIC 发起一个 `1.5s` 超时的只读 `GET /healthz` 探测请求，**绝不**拿可能产生副作用的 `POST` 请求去试探或重放。
2. **无缝降级**：若 UDP 被防火墙/NAT 丢弃（UDP 黑洞）或服务端未开 HTTP/3，探活超时/失败后立即锁定并切换至 TCP TLS 1.3（ALPN 优先 `h2`，若服务端关闭 HTTP/2 或客户端传 `--disable-http2` 则自动回退 `http/1.1`）。
3. **跨机与容器友好**：客户端初始化默认屏蔽 `quic-go` 接收缓冲区不足告警噪音（`QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING=true`）。

## 6. Connect-RPC v2 方法目录

服务端共暴露 **11** 个内置 Procedure（CLI 客户端与 `ResolveSpec` 同时支持完整路径 `/omf.v2.Service/Hardware`、短名 `Hardware` 及点分别名 `omf.hardware`）：

| 点分别名 | Connect Procedure 路径 | 类型 | 只读 | 说明 |
|---|---|---|---|---|
| `omf.ping` | `/omf.v2.Service/Ping` | Unary | 是 | 健康检查，返回 `ok`、`status`、`protocol`、`protocols`、`codecs`、`http_protocol` 等 |
| `omf.methods` | `/omf.v2.Service/Methods` | Unary | 是 | 返回协议版本 `omf.rpc/v2` 与全部可用 Procedure 目录 |
| `omf.version` | `/omf.v2.Service/Version` | Unary | 是 | 查询构建与运行环境信息（直调 `internal/engine`） |
| `omf.hardware` | `/omf.v2.Service/Hardware` | Unary | 是 | 查询 CPU / GPU / 内存硬件画像（直调 `internal/engine`） |
| `omf.detect` | `/omf.v2.Service/Detect` | Unary | 是 | 扫描本机已安装的 FFmpeg（直调 `internal/engine`） |
| `omf.doctor` | `/omf.v2.Service/Doctor` | Unary | 是 | 运行环境与安装健康诊断（直调 `internal/engine`） |
| `omf.capabilities.list` | `/omf.v2.Service/CapabilitiesList` | Unary | 是 | 查询编码器、解码器、滤镜等能力列表（直调 `internal/engine`） |
| `omf.preflight` | `/omf.v2.Service/Preflight` | Unary | 是 | 执行封装与编解码兼容性预检（直调 `internal/engine`） |
| `omf.preflight.stream` | `/omf.v2.Service/PreflightStream` | Server Stream | 是 | 流式推送预检进度、检查项与格式探针帧 |
| `omf.exec` | `/omf.v2.Service/Exec` | Unary | 否 | 通用 CLI 命令进程内执行入口，返回结构化 `ExecResult` |
| `omf.exec.stream` | `/omf.v2.Service/ExecStream` | Server Stream | 否 | 实时服务端流式执行，逐帧推送契约 v2 NDJSON 帧 |

### 通用执行参数（`Exec` 与 `ExecStream`）

```json
{
  "args": ["capabilities", "encoders"],
  "output_format": "json",
  "detail": "standard",
  "where": "media_type == 'video'",
  "limit": 20,
  "cursor": "",
  "no_cache": false,
  "timeout_ms": 15000
}
```

关键规则：

- `output_format` 仅支持 `json`（默认）、`ndjson`、`text`；`ExecStream` 强制输出流式帧。
- `timeout_ms` 只能**收紧**服务端 `--request-timeout`，不能突破服务端上限。
- **内置安全拦截**：禁止通过 RPC 递归执行 `serve` 或 `client`；禁止传入 `--output` / `--output=...` 防止远端任意文件写入。
- `stderr` 最多捕获 **16 KiB**，超出部分自动截断并附带 `...(truncated)`。

## 7. 客户端调用方式

### 7.1 内置 CLI 客户端：`one-more-ffmpeg client`

客户端支持 `--endpoint`（环境变量 `OMF_RPC_ENDPOINT`，默认 `local`）、`--timeout`（默认 `30s`）、`--codec json|cbor`、`--tls-ca`、`--tls-insecure-skip-verify`、`--disable-http3`、`--disable-http2`：

```bash
# 健康检查（自动协商 H3 -> H2 -> H1.1，并展示协商结果）
one-more-ffmpeg client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem ping

# 使用 CBOR 线编码查询硬件画像
one-more-ffmpeg client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem --codec cbor \
  call /omf.v2.Service/Hardware --params '{"detail":"standard"}'

# 查看服务端方法目录（也支持短别名如 omf.hardware）
one-more-ffmpeg client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem methods

# 执行任意远端命令（参数写在 -- 之后）
one-more-ffmpeg --detail standard --where "media_type == 'video'" \
  client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem exec -- capabilities encoders

# 实时流式接收服务端帧（走 /omf.v2.Service/ExecStream）
one-more-ffmpeg --limit 5 \
  client --endpoint https://127.0.0.1:9455 --tls-ca ./omf-ca.pem exec --stream -- capabilities encoders
```

### 7.2 使用 `curl` 直接调用（Connect Unary JSON）

```bash
# 健康检查
curl -s --cacert ./omf-ca.pem https://127.0.0.1:9455/healthz

# Connect-RPC v2 Unary 调用（零额外封装，直接 POST JSON）
curl -s --cacert ./omf-ca.pem https://127.0.0.1:9455/omf.v2.Service/Version \
  -H 'Content-Type: application/json' \
  -H 'Connect-Protocol-Version: 1' \
  -d '{"detail":"compact"}'
```

### 7.3 使用 Python（`httpx`）调用

```python
import httpx

base = "https://127.0.0.1:9455"

with httpx.Client(verify="./omf-ca.pem", http2=True, timeout=30.0) as client:
    resp = client.post(
        f"{base}/omf.v2.Service/Hardware",
        headers={"Connect-Protocol-Version": "1"},
        json={"detail": "standard"},
    )
    resp.raise_for_status()
    print(resp.json()["payload"])
```

### 7.4 使用 Go 实验性客户端包（`pkg/rpcclient`，`[EXPERIMENTAL]`）

外部 Go 程序可直接引入公开包 `github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient`（零 `internal/` 依赖）：

```go
client, err := rpcclient.New(rpcclient.Options{
    Endpoint:  "https://127.0.0.1:9455",
    Codec:     rpcclient.CodecCBOR, // 或 rpcclient.CodecJSON
    TLSCAFile: "./omf-ca.pem",
    Timeout:   15 * time.Second,
})
if err != nil {
    return err
}
defer client.Close()

ping, err := client.Ping(ctx)
```

## 8. 并发、断连与恶劣网络容错

- **并发信号量**：所有 RPC 与流式调用共享 `--max-concurrent` 信号量，防止并发 FFmpeg 探测压垮宿主机。
- **瞬断自动重试**：`pkg/rpcclient` 对幂等只读调用接入 `failsafe-go` 指数退避重试，在遭遇瞬时 TCP RST / 连接中断时自动恢复；非幂等写操作不盲目重放。
- **高延迟与超时控制**：客户端 `--timeout` 与请求级 `timeout_ms` 均通过 `context.Context` 与 Connect `Connect-Timeout-Ms` 双向传递，超过截止时间立即失败返回并释放服务端槽位。
- **丢包与 UDP 黑洞恢复**：在高丢包或 UDP 100% 黑洞环境下，QUIC 探活自动回退到 TCP HTTP/2 或 HTTP/1.1；客户端中途断开连接（包括流式截断）时，服务端立即感知 `ctx.Done()` 取消下游 FFmpeg 执行并归还并发槽位。
- **自动化故障注入测试**：上述高延迟、丢包、UDP 黑洞、TCP RST 瞬断与流式半截断场景均已由 Go（`internal/rpc/server_faults_test.go`）与 Python 真实二进制 E2E（`test/e2e/test_rpc_fault_injection_e2e.py`）持续回归验证。

## 9. 安全边界与后续规划

- **明文传输提醒（`OMF-W1008`）**：启动 `http://` 服务端仍须显式传 `--insecure-http`（或 `OMF_INSECURE_HTTP=1`），并在 stderr 打印 `OMF-W1008` 安全告警；**切勿将无鉴权端口直接暴露到公网**。
- **加密传输（已落地，实验性）**：跨主机调用建议优先使用 `https://`（TLS 1.3 + 自签/私有 CA 证书），或置于受信任内网 / VPN（WireGuard / Tailscale）之后。
- **鉴权与权限（后续规划）**：Token / mTLS 鉴权与只读/读写权限分级将在后续版本补充。
