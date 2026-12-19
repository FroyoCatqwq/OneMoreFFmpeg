# 网络通信与 JSON-RPC 2.0 参考（实验性）

> **状态：`[EXPERIMENTAL]` 实验性功能**（自 `v1.4.0-pre5` 引入，协议标识 `omf.rpc/v1`）。
> 当前阶段协议细节、端点行为与参数可能随后续预览版调整；TLS 1.3 / HTTP/3 与鉴权尚未落地，请仅在可信内网或本机环境测试。

本文专门介绍 OneMoreFFmpeg 的实验性网络通信模型、`one-more-ffmpeg serve` 服务端、`one-more-ffmpeg client` 客户端、JSON-RPC 2.0 方法契约、NDJSON 实时流以及安全边界。

## 1. 设计目标与协议栈

OneMoreFFmpeg 用同一套 HTTP 语义与 JSON-RPC 2.0 协议同时承载**本机 IPC** 和**跨主机网络通信**：

- **协议层**：标准 JSON-RPC 2.0（复用 `github.com/modelcontextprotocol/go-sdk/jsonrpc`），配合轻量 HTTP 健康检查（`/healthz`）与 NDJSON 实时流（`/stream`）。
- **传输层**：
  - 本机 IPC：Windows 使用 Named Pipe（基于 `github.com/Microsoft/go-winio`）；Linux 使用 Unix Domain Socket（UDS）。
  - 跨主机网络：当前阶段提供明文 TCP HTTP/1.1 + h2c（明文 HTTP/2），便于开发、局域网联调与跨语言客户端接入。
- **执行层**：服务端在进程内直接调用 CLI 执行器，不反复拉起子进程，且天然复用契约 v2（`omf.*/v2`）与 `--where` 过滤能力。
- **跨域支持**：所有 HTTP 端点默认返回 `Access-Control-Allow-Origin: *`、`Access-Control-Allow-Methods: GET, POST, OPTIONS`、`Access-Control-Allow-Headers: Content-Type, Accept`，浏览器前端与第三方工具可直接调用。

## 2. 平台支持矩阵

| 平台 | `serve`（服务端） | `client`（客户端） | 本机默认 IPC 传输 |
|---|---|---|---|
| Linux（amd64 / arm64） | 支持 | 支持 | Unix Domain Socket（`<data-root>/omf.sock`） |
| Windows（amd64） | 支持 | 支持 | Named Pipe（`\\.\pipe\one-more-ffmpeg-<hash>`） |
| macOS（arm64） | **不支持（仅客户端）** | 支持 | 仅连接远端 `http://` 或已有 `unix://` |

### 为什么 macOS 仅做客户端

macOS 在 `serve` 场景下存在多项系统限制：

1. macOS Sequoia 起对本地网络访问有严格的 Local Network Privacy 弹窗与权限限制。
2. 未签名 CLI 二进制监听 TCP 端口容易触发应用防火墙反复拦截。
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
| `http://127.0.0.1:9455` 或 `127.0.0.1:9455` | `http` | 环回明文 HTTP（HTTP/1.1 + h2c） |
| `http://0.0.0.0:9455` 或 `0.0.0.0:9455` | `http` | 局域网/全网卡监听，支持其他主机连接 |
| `https://...` | 暂未启用 | 当前返回 `OMF-E1001`，预留给后续 TLS 1.3 + HTTP/3 版本 |

### 默认本机路径规则

- **Windows**：对规范化后的 `DataRoot` 做 SHA-256，取前 8 字节十六进制生成 `\\.\pipe\one-more-ffmpeg-<16hex>`。
- **Linux**：固定落在 `<DataRoot>/omf.sock`。

### 本机多用户连接权限

- **Windows Named Pipe**：SDDL 安全描述符设为 `D:P(A;;GA;;;OW)(A;;GA;;;SY)(A;;GRGW;;;AU)`，允许所有者与 SYSTEM 完全控制、同机已认证用户（Authenticated Users）读写连接。
- **Linux UDS**：创建后将 socket 权限设为 `0666`；若需同机其他用户访问，请将 socket 放在共享目录（如 `unix:///tmp/omf.sock`）。

## 4. 启动服务端：`one-more-ffmpeg serve`

### 常用启动方式

```bash
# 1. 本机默认 IPC（推荐用于单机集成）
one-more-ffmpeg serve

# 2. Linux 指定共享 Unix Socket（同机多用户可连）
one-more-ffmpeg serve --listen unix:///tmp/omf.sock

# 3. 局域网明文 HTTP（必须显式传 --insecure-http 或 OMF_INSECURE_HTTP=1）
one-more-ffmpeg serve --listen http://0.0.0.0:9455 --insecure-http
```

### 全部参数说明

| 参数 | 默认值 | 说明 |
|---|---|---|
| `--listen` | `local` | 监听端点：`local`、`unix:///path`、`pipe://name`、`http://host:port` |
| `--insecure-http` | `false` | 显式确认启用明文 HTTP（也可用环境变量 `OMF_INSECURE_HTTP=1`） |
| `--max-concurrent` | `16` | 并发执行上限（信号量限流，超出后排队等待或随上下文取消） |
| `--request-timeout` | `60s` | 单次请求执行超时（Go duration 格式，如 `30s`、`2m`） |
| `--idle-timeout` | 空（禁用） | 无请求空闲超时，到期后自动优雅退出（如 `5m`） |
| `--ready-file` | 空 | 绑定成功后原子写入就绪 JSON，退出时自动删除 |

### 就绪文件（`--ready-file`）格式

适合进程管理器或测试脚本等待端口就绪（配合 `:0` 随机端口尤为方便）：

```json
{
  "protocol": "omf.rpc/v1",
  "version": "1.4.0-pre5",
  "transport": "http",
  "endpoint": "http://127.0.0.1:54321",
  "pid": 12345,
  "started_at": "2026-12-19T16:00:00Z"
}
```

### 优雅退出

服务端监听 `SIGINT` 与 `SIGTERM`：

- 收到信号或触发 `--idle-timeout` 后，停止接收新连接。
- 给在途请求最多 `5s` 的优雅收尾窗口（`http.Server.Shutdown`）。
- 退出时自动清理 UDS 文件与 `--ready-file`。

## 5. HTTP 端点与传输行为

服务端注册了 3 个 HTTP 路径：

| 路径 | 方法 | Content-Type | 用途 |
|---|---|---|---|
| `/healthz` | `GET` / `HEAD` | `application/json` | 健康检查与服务端元信息（与 `omf.ping` 同结构） |
| `/rpc` | `POST` | `application/json` | JSON-RPC 2.0 入口（支持单请求、Batch、Notification） |
| `/stream` | `POST` | `application/x-ndjson` | 实时 NDJSON 流式执行，逐帧 `Flush()` 推送 |

### 请求体与批处理限制

- `/rpc` 与 `/stream` 请求体硬上限均为 **4 MiB**（超限返回 HTTP `413` 与 JSON-RPC Parse Error `-32700`）。
- `/rpc` 支持 JSON-RPC 2.0 **Batch 数组**，单批最多 **64** 条请求；批内请求并发调度并受 `--max-concurrent` 统一约束。
- **Notification**（无 `id` 的合法请求）会正常执行但不返回响应体，HTTP 状态码为 `204 No Content`。
- HTTP 请求头读取超时固定为 `10s`（防慢速连接耗尽资源）。

## 6. JSON-RPC 2.0 方法目录

服务端共暴露 **9** 个内置方法，参数反序列化均启用严格模式（`DisallowUnknownFields`），传入未知字段将返回 `-32602 Invalid params`：

| 方法名 | 只读 | 说明 |
|---|---|---|
| `omf.ping` | 是 | 健康检查，返回 `ok`、`status`、`protocol`、`version`、`transport`、`endpoint`、`server_time` |
| `omf.methods` | 是 | 返回协议版本与全部可用方法目录 |
| `omf.exec` | 否 | 通用 CLI 命令执行入口，返回结构化 `ExecResult` |
| `omf.version` | 是 | 查询构建与运行环境信息 |
| `omf.hardware` | 是 | 查询 CPU / GPU / 内存硬件画像 |
| `omf.detect` | 是 | 扫描本机已安装的 FFmpeg |
| `omf.doctor` | 是 | 运行环境与安装健康诊断 |
| `omf.capabilities.list` | 是 | 查询编码器、解码器、滤镜等能力列表 |
| `omf.preflight` | 是 | 执行封装与编解码兼容性预检 |

### 通用执行参数（`omf.exec` 与 `/stream`）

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

- `output_format` 仅支持 `json`（默认）、`ndjson`、`text`；`/stream` 强制使用 `ndjson`。
- `timeout_ms` 只能**收紧**服务端 `--request-timeout`，不能突破服务端上限。
- **内置安全拦截**：
  - 禁止通过 RPC 递归执行 `serve` 或 `client`。
  - 禁止传入 `--output` / `--output=...`，防止远端触发服务端任意文件写入。
- `stderr` 最多捕获 **16 KiB**，超出部分自动截断并附带 `...(truncated)`。

### 返回结构（`ExecResult`）

```json
{
  "exit_code": 0,
  "format": "json",
  "payload": { "schema": "omf.version/v2", "ok": true, "data": { "..." : "..." } },
  "stderr": "",
  "duration_ms": 12
}
```

- `format == "json"` 且 stdout 为合法 JSON 时，结果放入 `payload`。
- `format == "ndjson"` 时，逐行 JSON 放入 `frames` 数组。
- `format == "text"` 或非 JSON 输出时，放入 `text`。

### 便捷查询方法参数

- `omf.version` / `omf.hardware` / `omf.detect` / `omf.doctor`：接受 `detail`、`where`、`no_cache`。
- `omf.capabilities.list`：接受 `kind`（如 `encoders`、`filters`）、`dir`、`ffmpeg`、`detail`、`where`、`limit`、`cursor`、`no_cache`。
- `omf.preflight`：接受 `format`、`codecs`、`input`、`dir`、`ffmpeg`、`detail`、`where`、`no_cache`。

## 7. 客户端调用方式

### 7.1 内置 CLI 客户端：`one-more-ffmpeg client`

客户端支持全局参数 `--endpoint`（可用环境变量 `OMF_RPC_ENDPOINT` 替代，默认 `local`）与 `--timeout`（默认 `30s`）：

```bash
# 健康检查
one-more-ffmpeg client --endpoint http://192.168.1.20:9455 ping

# 查看方法列表
one-more-ffmpeg client --endpoint http://192.168.1.20:9455 methods

# 调用指定 JSON-RPC 方法
one-more-ffmpeg client --endpoint http://192.168.1.20:9455 call omf.hardware --params '{"detail":"standard"}'

# 执行任意远端命令（参数写在 -- 之后）
one-more-ffmpeg --detail standard --where "media_type == 'video'" \
  client --endpoint http://192.168.1.20:9455 exec -- capabilities encoders

# 实时流式接收 NDJSON 帧（走 POST /stream）
one-more-ffmpeg client --endpoint http://192.168.1.20:9455 exec --stream -- capabilities encoders
```

### 7.2 使用 `curl` 直接调用

```bash
# 健康检查
curl -s http://127.0.0.1:9455/healthz

# JSON-RPC 2.0 单请求
curl -s http://127.0.0.1:9455/rpc \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"omf.version","params":{"detail":"compact"}}'

# JSON-RPC 2.0 批处理
curl -s http://127.0.0.1:9455/rpc \
  -H 'Content-Type: application/json' \
  -d '[
    {"jsonrpc":"2.0","id":1,"method":"omf.ping"},
    {"jsonrpc":"2.0","id":2,"method":"omf.methods"}
  ]'

# 实时 NDJSON 流（--no-buffer 边到边输出）
curl -N -s http://127.0.0.1:9455/stream \
  -H 'Content-Type: application/json' \
  -d '{"args":["capabilities","encoders"],"detail":"compact","limit":5}'
```

### 7.3 使用 Python（`httpx`）调用

```python
import httpx

base = "http://127.0.0.1:9455"

# 1. JSON-RPC 调用
resp = httpx.post(
    f"{base}/rpc",
    json={"jsonrpc": "2.0", "id": 1, "method": "omf.hardware", "params": {"detail": "standard"}},
    timeout=30.0,
)
resp.raise_for_status()
print(resp.json()["result"]["payload"])

# 2. 流式读取 NDJSON
with httpx.stream(
    "POST",
    f"{base}/stream",
    json={"args": ["capabilities", "encoders"], "detail": "compact"},
    timeout=60.0,
) as r:
    for line in r.iter_lines():
        if line:
            print(line)
```

## 8. 并发、断连与容错机制

- **并发信号量**：`/rpc` 与 `/stream` 共享容量为 `--max-concurrent` 的信号量，防止并发 FFmpeg 探测压垮宿主机。
- **客户端断连传播**：客户端中途断开连接时，HTTP `r.Context()` 会立即取消，并向下游 CLI 执行器传播取消信号，迅速终止无用工作并归还并发槽位。
- **批处理容错**：Batch 请求中某条子请求参数错误或方法不存在，只会在该条响应返回 JSON-RPC 错误对象，不会中断同批其他合法请求。
- **流式零缓冲**：`/stream` 响应头携带 `Cache-Control: no-store`，每写入一块 NDJSON 数据立即调用 `http.Flusher.Flush()`，适合长耗时能力探测与预检进度消费。

## 9. 安全边界与后续规划

### 当前安全提醒（`OMF-W1008`）

当前 `v1.4.0-pre5` 的 TCP 传输为**明文且无鉴权**：

- 启动 `http://` 服务端必须显式传入 `--insecure-http` 或设置 `OMF_INSECURE_HTTP=1`，否则拒绝启动。
- 启动时会在 `stderr` 打印 `OMF-W1008` 警告；监听非环回地址（如 `0.0.0.0`）时会输出更醒目的 `SECURITY WARNING [OMF-W1008]`。
- **切勿将明文端口直接暴露到公网**。如需跨不可信网络访问，请先放在受信任内网、VPN（如 Tailscale/WireGuard）或 TLS 反向代理（Nginx / Caddy）之后。

### 后续版本规划

- **加密传输**：在 `v1.4.0` 正式版前引入 TLS 1.3 + HTTP/3（QUIC）加密传输，正式开放 `https://` 端点。
- **鉴权与权限**：后续版本再补充 Token / mTLS 鉴权与只读/读写权限分级。
