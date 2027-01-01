# 上手教程：用第三方 HTTP 工具调用 Connect-RPC v2

> **所属系列**：[零基础教程总览（HOWTO）](../HOWTO.md) · **适用版本**：`v1.4.13`（实验性功能 `[EXPERIMENTAL]`）
>
> **阅读建议**：如果你觉得 [《网络通信与 Connect-RPC v2 详细指南》](../../reference/RPC_AND_NETWORKING.md) 偏底层架构，本篇直接以局域网实测服务器 **`10.55.19.120:9999`**（`OneMoreFFmpeg v1.4.13`）为例，手把手教你用 **Hurl、oha、Restish、Resterm、Postman** 等常见工具完成调用，并一次性讲清楚**能选什么协议、能发什么参数、返回长什么样、常见坑怎么避开**。

---

## 1. 先花 1 分钟看懂 3 个最容易踩的坑

1. **为什么 `buf curl` / `grpcurl` 会报 `415 Unsupported Media Type`？**
   OneMoreFFmpeg 的 Connect-RPC v2 服务端**不依赖 Protobuf**，只接受 `json`、`cbor`、`ndjson` 三种线编码（以及原始流式 `Accept: application/x-ndjson`）。`buf curl` 默认把请求编成 `application/proto`，服务端会直接拒掉。**普通 HTTP 工具就能直接调用，不需要 `.proto` 文件。**
2. **为什么给 `oha` / `hurl` 传 `h2c://10.55.19.120:9999/...` 会报 `http2 error`？**
   - 被弃用的是 **HTTP/1.1 协议版本**（告警码 `OMF-W1009`），**不是 `http://` 这个 URL 前缀**。
   - 按 HTTP/2 标准（RFC 9113），明文 HTTP/2（`h2c`）的 URL scheme 依然是 **`http://`**；`v1.4.4` 已将规范前缀统一为 **`https://`**、**`quic://`** 与 **`http://`**，并在 `--ready-file` 与 `Ping` 中直接提供 `http_url`（旧别名 `h2c://` / `h3://` / `h2://` 自动归一化并提示 `OMF-W1010`）。
   - 因此用 `oha`、`hurl`、`curl` 测 `h2c` 时，地址直接写 **`http://10.55.19.120:9999/...`**；若服务端用 `--listen http://0.0.0.0:9999 --insecure-http`（不加 `--disable-http1`），既支持 `curl --http2` 通过 RFC 7540 `Upgrade: h2c` 自动原地升级为 `h2c`，也继续兼容纯 HTTP/1.1 工具！
3. **为什么有些工具连不上 `h2c://` 端口？**
   像 **Restish、Resterm、Postman** 默认走标准 HTTP 客户端，**不支持明文 `h2c`**，对 `http://` 只会发 HTTP/1.1。如果你的服务端启动时用了严格 `h2c://` 或 `--disable-http1`，这些工具就会连不上——此时把服务端改成 **`https://`**（一行 `--tls-self-signed` 即可），所有工具就能自动走 **TLS 1.3 + HTTP/2（`h2`）**。

---

## 2. 可以指定哪些协议与数据格式？

### 2.1 传输协议一览（服务端 `--listen` 与客户端对应关系）

| 模式 | 服务端启动写法（`10.55.19.120`） | 实际线协议 | 适用场景 | 第三方 HTTP 工具兼容性 |
|---|---|---|---|---|
| **内网严格 `h2c`** | `--listen http://0.0.0.0:9999 --insecure-http --disable-http1` | 纯明文 HTTP/2（拒 HTTP/1.1） | 内网调试、Wireshark 明文抓包、压测 | 需支持 h2c 的工具（`Hurl`、`oha`、带 nghttp2 的 `curl`、`one-more-ffmpeg client`） |
| **跨机 TLS 1.3（推荐）** | `--listen https://10.55.19.120:9999 --tls-self-signed --tls-ca-out ./omf-ca.pem --disable-http1` | TLS 1.3 上同时提供 **HTTP/3 (QUIC)** 与 **HTTP/2 (`h2`)** | 跨机器部署、生产/准生产、所有工具通用 | **全兼容**：`Hurl`、`oha`、`Restish`、`Resterm`、`Postman` 全走 `h2`；`one-more-ffmpeg client` 自动走 `h3` |
| **严格 QUIC/HTTP/3** | `--listen quic://10.55.19.120:9999 --tls-self-signed`（旧别名 `h3://` 自动归一化） | 仅 UDP QUIC HTTP/3 | 弱网/高丢包测试 | `one-more-ffmpeg client`、支持 `--http3-only` 的新版 `curl` |
| **本机 IPC（免端口）** | `--listen local`（默认） | Named Pipe / Unix Socket (`0600`) + `h2c` | 本机伴生进程（如桌面端） | `one-more-ffmpeg client`、`pkg/rpcclient`、Linux 下 `curl --unix-socket` |
| **明文兼容 + 自动升级** | `--listen http://0.0.0.0:9999 --insecure-http`（不加 `--disable-http1`） | `h2c` 优先 + RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动转换，保留 HTTP/1.1 | 兼顾 `curl --http2` 自动升 `h2c` 与 Postman 等 HTTP/1.1 工具 | 全工具可连；纯 HTTP/1.1 请求会收到 `OMF-W1009` 与 `Upgrade: h2c` 提示头 |

> **安全提醒**：跨机器或非本机监听时，强烈建议开启 `--auth-token <你的密钥>`（或设置环境变量 `OMF_RPC_TOKEN`）。开启后，所有 `/omf.v2.Service/*` 请求都必须携带 `Authorization: Bearer <你的密钥>`；仅 `GET /healthz` 保持免鉴权供探活使用。

### 2.2 可以发送与接收的 4 种数据格式

| 格式名称 | 请求头怎么写 | 服务端返回 `Content-Type` | 返回体特点 | 适合什么时候用 |
|---|---|---|---|---|
| **JSON（默认）** | `Content-Type: application/json`<br>`Connect-Protocol-Version: 1` | `application/json` | 标准单行 JSON，可读性最好 | 绝大多数调试、脚本、Web/Postman 调用 |
| **CBOR（紧凑二进制）** | `Content-Type: application/cbor`<br>`Connect-Protocol-Version: 1` | `application/cbor` | RFC 8949 确定性二进制（空请求体 `""` 或单字节 `0xa0` 均合法，体积比 JSON 小约 20%） | 高频机器调用、测试二进制编解码 |
| **Connect NDJSON** | `Content-Type: application/ndjson`<br>`Connect-Protocol-Version: 1` | `application/ndjson` | 单条 JSON + 末尾换行 `\n` | Connect-RPC v2 NDJSON 线编码 |
| **原始流式 `x-ndjson`** | `Content-Type: application/json`<br>`Accept: application/x-ndjson` | `application/x-ndjson; charset=utf-8` | **逐行实时刷出**，无 Connect 二进制帧头，每行一条 `omf.stream/v2` JSON | 用普通 HTTP 工具调流式接口（`ExecStream`、`PreflightStream`） |

> **关于 gzip 压缩**：如果客户端发送了 `Accept-Encoding: gzip`（`oha`、`Restish`、`Postman` 默认都会带），服务端会对大于阈值的 JSON/CBOR 响应做 gzip 压缩（响应头带 `Content-Encoding: gzip`）。如果调试时想肉眼直看原始明文字节或抓包对照，关闭压缩即可（例如 `oha --disable-compression` 或发送 `Accept-Encoding: identity`）。

### 2.3 工具能力速查表（基于实测最新正式版）

| 工具（实测版本） | 明文 `h2c` | TLS `h2` | QUIC `h3` | 原生 CBOR | 原始 `x-ndjson` 流 | 最适合拿来做什么 |
|---|---|---|---|---|---|---|
| **Hurl**（`8.1.0`） | ✅ `--http2-prior-knowledge` | ✅ `--http2` | 视 libcurl 构建 | ✅（`hex,a0;` 发包） | ✅ | 编写可复用的 `.hurl` 自动化回归剧本与断言 |
| **oha**（`1.17.0`） | ✅ `--http2` | ✅ `--http2` | ❌（预编译版未含 H3） | ✅（`-T application/cbor`） | ✅ | `--debug` 单次查看原始 HTTP/2 帧头体 + 并发压测 |
| **Restish**（`2.3.0`） | ❌（明文仅 HTTP/1.1） | ✅（自动 ALPN `h2`） | ❌ | ✅（`-c cbor -o json` 自动解码！） | ✅（`-o ndjson`） | **查看 CBOR 解码后的可读结构**、日常命令行交互 |
| **Resterm**（`1.20.0`） | ❌（明文仅 HTTP/1.1） | ✅（自动 ALPN `h2`） | ❌ | 仅原始字节 | ✅ | 终端 TUI 管理 `.http` 请求集 + 无界面批跑 |
| **Postman**（`v11+`） | ❌（明文仅 HTTP/1.1） | ✅（自动 ALPN `h2`） | ❌ | 仅原始字节 | ✅（以文本展示） | 图形化界面点点点、团队共享 Collection |
| **`one-more-ffmpeg client`**（`v1.4.13`） | ✅ `http://`（默认 `h2c`） | ✅ `https://` | ✅ `https://` / `quic://` | ✅ `--rpc-codec cbor` | ✅ `--stream` | **全协议参考客户端**（唯一覆盖全部协议 + IPC） |
| **`curl`** | ⚠️ 需带 nghttp2 构建（Win11 自带版不支持） | ⚠️ 同左 | 需 HTTP/3 构建 | ✅（配合 `Format-Hex` / `xxd`） | ✅ `-N` | Linux/macOS 终端快速一行探活 |

---

## 3. 服务端启动示例（以 `10.55.19.120:9999` 为例）

下文的示例统一使用演示 Token **`OpenEuler`**（实际部署请换成你自己的随机高强度密钥）。

### 模式 A：纯 `h2c` 明文模式（搭配 Hurl / oha / Wireshark 抓包）

在 `10.55.19.120` 上执行：

```bash
one-more-ffmpeg serve \
  --listen http://0.0.0.0:9999 \
  --insecure-http \
  --disable-http1 \
  --auth-token OpenEuler
```

### 模式 B：TLS 1.3 加密模式（**所有 5 款第三方工具全通用**，支持 `h3` + `h2`）

在 `10.55.19.120` 上执行（注意把本机局域网 IP `10.55.19.120` 写进 `--listen`，这样自动生成的自签证书 SAN 会包含该 IP）：

```bash
one-more-ffmpeg serve \
  --listen https://10.55.19.120:9999 \
  --tls-self-signed \
  --tls-ca-out ./omf-ca.pem \
  --auth-token OpenEuler \
  --disable-http1
```

启动成功后终端会输出类似：

```text
one-more-ffmpeg serve ready: endpoint=https://10.55.19.120:9999 transport=https protocol=omf.rpc/v2 http=h3,h2 codecs=json,cbor,ndjson auth=bearer
```

将 `./omf-ca.pem` 复制到客户端机器后，客户端即可零告警验证服务端证书；若只是临时内网调试，也可在各工具里加跳过校验开关（如 `-k` / `--insecure` / `--rsh-insecure`）。

---

## 4. 各工具详细调用教程

> **Windows PowerShell 5.1 特别提醒**：PowerShell 5.1 把 JSON 字符串传给原生命令（如 `oha`）时容易吞掉内部双引号（把 `'{"args":["version"]}'` 变成 `{args:[version]}`）。在 **PowerShell 7+ (`pwsh`)** 或 **Linux/macOS Bash** 中单引号 JSON 可直接用；如果还在用旧版 Windows PowerShell 5.1，请把请求体写成文件用 `-D body.json` 发送，或者把双引号转义为 `'{\"args\":[\"version\"]}'`（Hurl、Resterm 使用独立请求文件，完全不受此影响）。

---

### 4.1 Hurl（推荐用于 `h2c` + `h2` 自动化测试与多编码校验）

Hurl（8.1+）自带带 `nghttp2` 的 libcurl，在 Windows / Linux / macOS 上都能直接测**明文 `h2c`** 和 **TLS `h2`**，还可以用 `hex,a0;` 发送标准 CBOR 空 map `{}`。

新建文件 `omf_h2c.hurl`（测模式 A 的明文 `http://` 纯 `h2c` 服务）：

```hurl
# 1. 健康检查（免鉴权）
GET http://10.55.19.120:9999/healthz
HTTP 200

# 2. Ping（h2c + JSON）
POST http://10.55.19.120:9999/omf.v2.Service/Ping
Authorization: Bearer OpenEuler
Content-Type: application/json
Connect-Protocol-Version: 1
{}
HTTP 200
[Asserts]
header "Content-Type" contains "application/json"
jsonpath "$.http_protocol" == "h2c"
jsonpath "$.auth_required" == true

# 3. Ping（h2c + CBOR，0xa0 是 RFC 8949 空 map {}）
POST http://10.55.19.120:9999/omf.v2.Service/Ping
Authorization: Bearer OpenEuler
Content-Type: application/cbor
Connect-Protocol-Version: 1
hex,a0;
HTTP 200
[Asserts]
header "Content-Type" contains "application/cbor"

# 4. Ping（h2c + Connect NDJSON 线编码）
POST http://10.55.19.120:9999/omf.v2.Service/Ping
Authorization: Bearer OpenEuler
Content-Type: application/ndjson
Connect-Protocol-Version: 1
{}
HTTP 200
[Asserts]
header "Content-Type" contains "application/ndjson"

# 5. 查询 H.264 编码器（最多返回 3 条）
POST http://10.55.19.120:9999/omf.v2.Service/CapabilitiesList
Authorization: Bearer OpenEuler
Content-Type: application/json
Connect-Protocol-Version: 1
{"kind":"encoders","match":"264","limit":3}
HTTP 200
[Asserts]
jsonpath "$.exit_code" == 0

# 6. 静态体检一条 FFmpeg 命令
POST http://10.55.19.120:9999/omf.v2.Service/CapabilitiesCheckArgs
Authorization: Bearer OpenEuler
Content-Type: application/json
Connect-Protocol-Version: 1
{"commands":["ffmpeg -i in.mp4 -c:v libx264 -crf 23 out.mp4"],"static_only":true}
HTTP 200
[Asserts]
jsonpath "$.exit_code" == 0

# 7. 流式接口（原始 x-ndjson 直出）
POST http://10.55.19.120:9999/omf.v2.Service/ExecStream
Authorization: Bearer OpenEuler
Content-Type: application/json
Accept: application/x-ndjson
{"args":["version"]}
HTTP 200
[Asserts]
header "Content-Type" contains "application/x-ndjson"
```

运行命令：

```bash
# 模式 A（明文 h2c）：跑完所有断言（实测 10 条请求约 200ms）
hurl --http2-prior-knowledge --test omf_h2c.hurl

# 想看每一条的完整 HTTP/2 请求头、响应头与返回体：
hurl --http2-prior-knowledge --very-verbose omf_h2c.hurl

# 模式 B（HTTPS TLS 1.3 + h2）：把文件里的 http:// 换成 https://，加 --cacert（或临时 -k）
hurl --http2 --cacert ./omf-ca.pem --test omf_https.hurl
```

---

### 4.2 oha（推荐用于单次 `h2c` 协议/字节排查 + 高并发压测）

oha（1.17+）的 **`--debug`** 参数可以只发 1 个请求并把完整的 `HTTP/2.0` 请求/响应头和字节体直接打印出来，加上 **`--disable-compression`** 可以去掉 gzip 壳直看原文：

```bash
# ① h2c + JSON：Ping
oha --debug --http2 --disable-compression -m POST \
  -H "Authorization: Bearer OpenEuler" \
  -H "Connect-Protocol-Version: 1" \
  -T "application/json" -d '{}' \
  http://10.55.19.120:9999/omf.v2.Service/Ping

# ② h2c + Connect NDJSON：Ping（返回 Content-Type: application/ndjson）
oha --debug --http2 --disable-compression -m POST \
  -H "Authorization: Bearer OpenEuler" \
  -H "Connect-Protocol-Version: 1" \
  -T "application/ndjson" -d '{}' \
  http://10.55.19.120:9999/omf.v2.Service/Ping

# ③ h2c + CBOR：Ping（空 body 即可，返回未压缩的 198 B 原始 CBOR 字节）
oha --debug --http2 --disable-compression -m POST \
  -H "Authorization: Bearer OpenEuler" \
  -H "Connect-Protocol-Version: 1" \
  -T "application/cbor" -d "" \
  http://10.55.19.120:9999/omf.v2.Service/Ping

# ④ h2c + 原始流式 x-ndjson：ExecStream（注意字段名是 args，不是 argv）
oha --debug --http2 --disable-compression -m POST \
  -H "Authorization: Bearer OpenEuler" \
  -T "application/json" -A "application/x-ndjson" \
  -d '{"args":["version"]}' \
  http://10.55.19.120:9999/omf.v2.Service/ExecStream

# ⑤ 并发压测 h2c 多路复用（200 次请求，10 连接 × 每连接 4 路并发）
oha -n 200 -c 10 -p 4 --http2 -m POST \
  -H "Authorization: Bearer OpenEuler" \
  -H "Connect-Protocol-Version: 1" \
  -T "application/json" -d '{}' \
  http://10.55.19.120:9999/omf.v2.Service/Ping
```

> **连接模式 B（`https://`）**：把 URL 换成 `https://10.55.19.120:9999/...` 并加上 `--insecure` 即可走 TLS 1.3 + `h2`（注：官方预编译版 `oha` 未开启 HTTP/3 特性，测 HTTP/3 请用 `one-more-ffmpeg client`）。

---

### 4.3 Restish（查看 CBOR 解码结果最直观的 CLI）

> **使用 Restish 必看 3 点**：
> 1. Restish（2.3+）**不支持明文 `h2c`**，请连接**模式 B（`https://10.55.19.120:9999`）**自动走 TLS 1.3 + `h2`（或者服务端未禁用 HTTP/1.1 的普通 `http://`）。
> 2. Restish 默认发出的 `Accept` 头里包含 `application/x-ndjson;q=0.8`，会触发 OneMoreFFmpeg 的原始流式拦截；**调普通 JSON / CBOR 接口时务必显式传 `-H "Accept: application/json"` 或 `-H "Accept: application/cbor"`**。
> 3. Restish 简写语法里纯数字（如 `match: 264`）会被当成 JSON 数字而非字符串，字符串匹配请加引号（`match: "264"`）或用管道传标准 JSON。

```powershell
# ① TLS 1.3 + HTTP/2 (h2) + JSON（正式环境把 --rsh-insecure 换成 --rsh-ca-cert .\omf-ca.pem）
'{}' | restish post -v --rsh-insecure `
  -H "Authorization: Bearer OpenEuler" `
  -H "Connect-Protocol-Version: 1" `
  -H "Accept: application/json" `
  -c json `
  https://10.55.19.120:9999/omf.v2.Service/Ping

# ② TLS 1.3 + HTTP/2 (h2) + 原生 CBOR，并用 -o json 自动把二进制 CBOR 解码成可读 JSON！
'{}' | restish post -v --rsh-insecure `
  -H "Authorization: Bearer OpenEuler" `
  -H "Connect-Protocol-Version: 1" `
  -H "Accept: application/cbor" `
  -c cbor -o json `
  https://10.55.19.120:9999/omf.v2.Service/Ping

# ③ 带参数查询编码器（使用 JSON 管道，避免简写把 "264" 误判为数字）
'{"kind":"encoders","match":"264","limit":2}' | restish post --rsh-insecure `
  -H "Authorization: Bearer OpenEuler" `
  -H "Connect-Protocol-Version: 1" `
  -H "Accept: application/json" `
  -c json `
  https://10.55.19.120:9999/omf.v2.Service/CapabilitiesList

# ④ 原始流式 x-ndjson（-o ndjson 逐行打印流帧）
'{"args":["version"]}' | restish post --rsh-insecure `
  -H "Authorization: Bearer OpenEuler" `
  -H "Accept: application/x-ndjson" `
  -c json -o ndjson `
  https://10.55.19.120:9999/omf.v2.Service/ExecStream
```

实测第 ② 条（CBOR 请求 + `-o json` 解码）会在终端直接显示：

```json
{
  "auth_required": true,
  "codecs": ["json", "cbor", "ndjson"],
  "endpoint": "https://10.55.19.120:9999",
  "http_protocol": "h2",
  "ok": true,
  "protocol": "omf.rpc/v2",
  "protocols": ["h3", "h2"],
  "server_time": "2026-12-25T05:01:36Z",
  "status": "ready",
  "transport": "https",
  "version": "1.4.13"
}
```

---

### 4.4 Resterm（终端 `.http` TUI 工作台与命令行批跑）

Resterm（1.20+）不支持明文 `h2c`，推荐配合**模式 B（`https://10.55.19.120:9999`）**自动走 TLS 1.3 + **HTTP/2 (`h2`)**。

新建 `omf.http`：

```http
@baseUrl = https://10.55.19.120:9999
@token = OpenEuler

### 1. Healthz（免鉴权）
# @name Healthz
GET {{baseUrl}}/healthz

### 2. Connect-RPC Ping
# @name Ping
POST {{baseUrl}}/omf.v2.Service/Ping
Authorization: Bearer {{token}}
Content-Type: application/json
Connect-Protocol-Version: 1

{}

### 3. 列出全部 19 个接口
# @name Methods
POST {{baseUrl}}/omf.v2.Service/Methods
Authorization: Bearer {{token}}
Content-Type: application/json
Connect-Protocol-Version: 1

{}

### 4. 查询编码器（过滤 h264，限 3 条）
# @name CapabilitiesList
POST {{baseUrl}}/omf.v2.Service/CapabilitiesList
Authorization: Bearer {{token}}
Content-Type: application/json
Connect-Protocol-Version: 1

{
  "kind": "encoders",
  "match": "264",
  "limit": 3
}

### 5. 静态体检 FFmpeg 命令
# @name CheckArgs
POST {{baseUrl}}/omf.v2.Service/CapabilitiesCheckArgs
Authorization: Bearer {{token}}
Content-Type: application/json
Connect-Protocol-Version: 1

{
  "commands": [
    "ffmpeg -i in.mp4 -c:v libx264 -crf 23 out.mp4"
  ],
  "static_only": true
}

### 6. 原始 NDJSON 流式执行
# @name ExecStream
POST {{baseUrl}}/omf.v2.Service/ExecStream
Authorization: Bearer {{token}}
Content-Type: application/json
Accept: application/x-ndjson

{
  "args": ["version"]
}
```

运行方式：

```bash
# 打开交互式 TUI（自签证书加 -k；若已配置 CA 可去掉 -k）
resterm -k omf.http

# 无界面批跑全部请求并显示响应头（适合脚本验证）
resterm run -k -a -H omf.http

# 只跑单条具名请求
resterm run -k -r Ping -H omf.http
```

---

### 4.5 Postman（桌面最新版 v11+ 图形化操作步骤）

> **协议说明**：Postman 桌面版不支持明文 `h2c`，请把服务端启动在**模式 B（`https://10.55.19.120:9999`）**，Postman 会自动通过 TLS 协商 **HTTP/2**（或连接未禁用 HTTP/1.1 的普通 `http://`）。

#### 第 1 步：配置自签证书（仅模式 B 需要）
- **正式做法**：打开 `Settings → Certificates → CA Certificates`，开启开关并选择服务端导出的 `omf-ca.pem`。
- **临时调试**：打开 `Settings → General`，关闭 **`SSL certificate verification`**。

#### 第 2 步：建一个 Collection 统一管理地址与 Token
1. 新建 Collection（如 `OneMoreFFmpeg RPC v2`）。
2. 切到 **`Variables`** 页签，新增两个变量：
   - `baseUrl` = `https://10.55.19.120:9999`
   - `token` = `OpenEuler`
3. 切到 **`Authorization`** 页签：
   - Auth Type 选 **`Bearer Token`**
   - Token 填 `{{token}}`（子请求全部继承 `Inherit auth from parent`）。

#### 第 3 步：新建常见请求（全都是 `POST`，JSON Body）
- **请求 1：Ping**
  - Method / URL：`POST` `{{baseUrl}}/omf.v2.Service/Ping`
  - Headers：`Content-Type: application/json`、`Connect-Protocol-Version: 1`
  - Body：选 **`raw` → `JSON`**，填入 `{}`，点击 **Send**。
- **请求 2：查询编码器（`CapabilitiesList`）**
  - URL：`POST` `{{baseUrl}}/omf.v2.Service/CapabilitiesList`
  - Headers：同上
  - Body（raw JSON）：
    ```json
    {
      "kind": "encoders",
      "match": "264",
      "limit": 5
    }
    ```
- **请求 3：流式接口（`ExecStream` 原始 NDJSON）**
  - URL：`POST` `{{baseUrl}}/omf.v2.Service/ExecStream`
  - Headers：`Content-Type: application/json`、**`Accept: application/x-ndjson`**（不写 `Connect-Protocol-Version` 也可）
  - Body（raw JSON）：
    ```json
    {
      "args": ["version"]
    }
    ```
  - 响应区切到 **`Raw`** 即可看到逐行返回的 `meta` / `item` / `end` 三条 JSON。

> **快捷导入技巧**：点击 Postman 左上角 **`Import`**，直接粘贴任意一条 `curl` 命令（例如下面的标准 `curl`）即可自动生成完整请求。

---

### 4.6 对照参考：`one-more-ffmpeg client`（支持 `quic://`）与 `curl`

#### `one-more-ffmpeg client`（全协议唯一通杀，含实测 HTTP/3 QUIC）

```bash
export OMF_RPC_TOKEN=OpenEuler   # Windows PowerShell: $env:OMF_RPC_TOKEN = "OpenEuler"

# 模式 A：明文 http://（默认自动协商 h2c，可切换 json / cbor / ndjson）
one-more-ffmpeg client --endpoint http://10.55.19.120:9999 --rpc-codec json ping
one-more-ffmpeg client --endpoint http://10.55.19.120:9999 --rpc-codec cbor ping
one-more-ffmpeg client --endpoint http://10.55.19.120:9999 --rpc-codec ndjson ping

# 模式 B：TLS 1.3 自动协商 QUIC HTTP/3（实测返回 http: h3！）
one-more-ffmpeg client --endpoint https://10.55.19.120:9999 --tls-ca ./omf-ca.pem --rpc-codec cbor ping

# 调任意强类型接口
one-more-ffmpeg client --endpoint http://10.55.19.120:9999 call CapabilitiesList --params '{"kind":"encoders","match":"264","limit":3}'
```

#### 标准 `curl`（Linux / macOS，或 Windows 下带 nghttp2 的 curl）

> **注意**：Windows 11 系统自带的 `C:\Windows\System32\curl.exe` 未编译 `nghttp2`，传 `--http2-prior-knowledge` 会报错 `the installed libcurl version does not support this`。在 Windows 上测 `h2c` 请直接用上面的 **Hurl** 或 **oha**。

```bash
# Linux / macOS 上测明文 h2c + JSON
curl --http2-prior-knowledge -i -X POST \
  -H "Authorization: Bearer OpenEuler" \
  -H "Content-Type: application/json" \
  -H "Connect-Protocol-Version: 1" \
  -d '{}' \
  http://10.55.19.120:9999/omf.v2.Service/Ping
```

---

## 5. 全部 19 个接口：能发什么参数、返回什么数据？

所有接口路径格式均为 **`POST /omf.v2.Service/<方法名>`**（外加 `GET /healthz`）。

### 5.1 先看懂 3 种返回体结构

1. **`Ping` / `Methods`**：直接返回顶层 JSON 对象（例如 `Ping` 返回 `ok`、`status`、`version`、`http_protocol`、`codecs`、`protocols`、`auth_required`、`server_time`）。
2. **其余 15 个一元业务接口**：统一返回 **`ExecResult`** 外壳，真正的数据在 `payload` 里（符合契约 v2 `omf.*/v2`）：
   ```json
   {
     "exit_code": 0,
     "format": "json",
     "payload": {
       "schema": "omf.version/v2",
       "ok": true,
       "command": "version",
       "detail": "compact",
       "data": {
         "name": "OneMoreFFmpeg",
         "version": "1.4.13",
         "os": "linux",
         "arch": "amd64"
       }
     },
     "duration_ms": 2
   }
   ```
   > 若服务端发生业务错误（如多安装歧义 `OMF-E7001`），HTTP 仍可能是 200，同时 `exit_code != 0` 且 `payload.ok == false`、`payload.error` 含具体错误码与提示；若是参数格式错、未授权或限流，则返回 HTTP 4xx/5xx + Connect 错误 JSON `{"code":"...","message":"..."}`。
3. **2 个流式接口（`ExecStream`、`PreflightStream`）**：使用 `Accept: application/x-ndjson` 时，逐行返回 `omf.stream/v2` 帧（实测 `10.55.19.120` 响应）：
   ```json
   {"command":"version","detail":"compact","schema":"omf.version/v2","seq":1,"type":"meta"}
   {"item":{"arch":"amd64","name":"OneMoreFFmpeg","os":"linux","version":"1.4.13"},"seq":2,"type":"item"}
   {"count":1,"exit_code":0,"seq":3,"type":"end"}
   ```

### 5.2 高频公共可选参数（绝大多数业务接口都支持）

| 字段名 | 类型 | 说明 | 示例值 |
|---|---|---|---|
| `detail` | string | 返回详细程度：`compact`（默认）/ `standard` / `full` | `"standard"` |
| `where` | string | 动态过滤表达式（同 CLI `--where`） | `"type == 'video'"` |
| `limit` | int | 分页每页条数 | `10` |
| `cursor` | string | 分页游标（取自上一页返回的 `next_cursor`） | `"..."` |
| `output_format` | string | 载荷格式：`"json"`（默认）或 `"ndjson"` | `"json"` |
| `no_cache` | bool | 跳过本地缓存，实时重探 | `true` |
| `refresh` | bool | 强制刷新能力/预检缓存 | `true` |
| `installation_id` | string | 目标机装有多个 FFmpeg 时指定安装 ID（避免 `OMF-E7001`） | `"inst-..."` |
| `dir` / `ffmpeg` | string | 直接指定 FFmpeg 所在目录或可执行文件路径（亦可通过互斥 HTTP 请求头 `X-OMF-Default-FFmpeg` / `X-OMF-Default-Dir` / `X-OMF-Default-Installation-Id` 按单次请求覆写，特性标签 `rpc-header-target`；优先级：请求体字段 > 请求头 > 服务端 `--default-*`） | `"/usr/bin"` |

---

### 5.3 按场景分组：19 个接口速查与请求示例

#### A. 探活与接口自发现（2 个）

| 方法名 | 作用 | 可传参数 | 请求示例 |
|---|---|---|---|
| `Ping` | 探活、查协商协议（`http_protocol`）与支持编码 | 无（空对象 `{}`） | `{}` |
| `Methods` | 列出服务端开放的全部 19 个接口及只读/流式标记 | 无（空对象 `{}`） | `{}` |

#### B. 环境发现、校验、硬件与体检（5 个）

| 方法名 | 作用 | 专属参数（此外支持 5.2 公共参数） | 请求示例 |
|---|---|---|---|
| `Version` | 查 OneMoreFFmpeg 版本与 OS/架构 | 仅公共参数 | `{}` |
| `Detect` | 发现目标机上的全部 FFmpeg 安装（独立 `DetectParams`） | `dir`、`no_path`、`no_env`、`no_common`、`no_managed`、`isolated`、`no_validate`（bool，跳过耗时验证） | `{"no_cache": true, "isolated": false}` |
| `Validate` | 校验指定 FFmpeg/ffprobe/ffplay 三件套完整性 | `installation_id` / `dir` / `ffmpeg` | `{}` 或 `{"installation_id": "inst-xxx"}` |
| `Hardware` | 探测 CPU/内存/GPU 与硬件加速能力 | `include_virtual`（含虚拟显卡）、`skip_runtime_probe`（跳过 NVML/CUDA/VAAPI/Vulkan 运行时探针） | `{"detail": "standard"}` |
| `Doctor` | 综合健康体检（安装、PATH、缓存、权限） | `strict`（bool，不健康时返回 `OMF-E6006`） | `{"strict": false}` |

#### C. FFmpeg 能力查询与命令行体检（8 个）

| 方法名 | 作用 | 必填/核心参数 | 请求示例 |
|---|---|---|---|
| `CapabilitiesList` | 列出某类能力（编码器/解码器/滤镜/复用器/硬解等） | `kind`（如 `encoders`、`decoders`、`filters`、`formats`、`muxers`、`demuxers`、`hwaccels`、`pix-fmts`、`bsfs`、`protocols`、`codecs`、`devices`、`sample-fmts`、`layouts`、`buildconf`）、`match`（关键词）、`flags`（标志过滤，含 `Hardware`/`Software`） | `{"kind": "encoders", "match": "264", "limit": 5}` |
| `CapabilitiesTopic` | 查单个编码器/滤镜/复用器的详细帮助参数 | **`topic`**（必填，如 `encoder=libx264`、`filter=scale`、`muxer=mp4`）、`match` | `{"topic": "encoder=libx264"}` |
| `CapabilitiesOptions` | 查 `basic` / `long` / `full` 通用 FFmpeg CLI 选项清单 | `scope`（可选：`basic` / `long` / `full`，默认 `long`）、`match` | `{"scope": "basic", "match": "pix_fmt"}` |
| `CapabilitiesProfile` | 单次聚合返回 FFmpeg 版本、指纹、15 类计数、硬件加速存在性与样例 | 仅公共参数（`installation_id`/`dir`/`ffmpeg`/`detail`/`refresh`/`no_cache`） | `{"detail": "compact"}` |
| `CapabilitiesCommonArgs` | 查常用 FFmpeg 参数定义与别名（支持裸组件名消歧、双命名空间合并与空 `arg` 范围全量查询） | `arg`（如 `-crf`、`[-bufsize,-crf]`，传 `scope_topic` 时可留空）、`scope_topic`（如 `encoder=libx264` 或裸名 `libx264`/`mp4`） | `{"arg": "-crf", "scope_topic": "libx264"}` |
| `CapabilitiesInspect` | 深度解析一组参数或滤镜链 | **`args`**（必填字符串数组） | `{"args": ["-c:v", "libx264", "-vf", "scale=1280:-2"]}` |
| `CapabilitiesBatch` | 单次请求并发查询多项能力（最多 32 项） | `queries`、`lists`、`topics`、`options`、`common_args`、`inspect`、`all`、`match`、`flags`、`fail_fast`、`count_only`（列表项仅返回计数） | `{"lists": ["encoders", "filters"], "count_only": true}` |
| `CapabilitiesCheckArgs` | 体检完整 FFmpeg 命令是否合法可用（含 BT.709 1:1 合成探针、`probe_input_mode` 与 `colorspace_mismatch`） | **`commands`**（必填命令数组，单条上限 `4096 B`）、`static_only`（仅静态检查不跑 FFmpeg）、`verify_decode`（实测解码）、`probe_subtitle`（`auto`/`none`/`text`/`bitmap`）、`concurrency` | `{"commands": ["ffmpeg -i in.mp4 -c:v libx264 -crf 23 out.mp4"], "static_only": true}` |

#### D. 短链实测预检与通用只读执行（4 个）

| 方法名 | 作用 | 必填/核心参数 | 请求示例 |
|---|---|---|---|
| `Preflight` | 生成极短合成样本，真机实测编码/封装/滤镜/硬解链路是否能跑通 | `scope`（如 `auto`）、`all`、`media_types`、`codec` / `codecs`、`decoders`、`hwaccels`、`filters`、`format`、`subtitle_mode`、`subtitle_format`、`input`、`status_filters`、`tag_filters`、`verify_play`、`skip_hardware` | `{"codec": "libx264", "format": "mp4"}` |
| `PreflightStream` | **流式版** `Preflight`，每完成一项立即推送一条 `item` 帧 | 同 `Preflight`（配合 `Accept: application/x-ndjson` 使用） | `{"scope": "auto"}` |
| `Exec` | 以 RPC 方式执行任意只读 CLI 子命令（禁止修改本机的写命令） | **`args`**（必填字符串数组，如 `["capabilities", "hwaccels"]`）、`timeout_ms` | `{"args": ["capabilities", "hwaccels"]}` |
| `ExecStream` | **流式版** `Exec`，逐行返回 `omf.stream/v2` 帧 | **`args`**（必填字符串数组，**注意不是 `argv`**）、`timeout_ms`（配合 `Accept: application/x-ndjson`） | `{"args": ["capabilities", "encoders"], "limit": 5}` |

---

## 6. Wireshark 抓包看 `h2c` 原始帧与排错速查

### 6.1 用 Wireshark 查看 `10.55.19.120:9999` 的 `h2c` 详细帧

明文 `h2c` 不加密、无需任何密钥，但因为 `9999` 不是 80/443，Wireshark 默认按普通 TCP 显示，按以下 3 步即可完整展开：

1. **过滤流量**：在顶部 Display Filter 输入 `ip.addr == 10.55.19.120 && tcp.port == 9999`。
2. **指定解码为 HTTP/2**：右键任意一条 `9999` 端口的 TCP 包 → **`Decode As...`（解码为...）** → 确认 `TCP port = 9999` → 在 `Current` 列选择 **`HTTP2`** → 点 OK。
3. **展开帧内容**：
   - 在第一包可以看到 `Magic: PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n` 与 `SETTINGS`（确认是纯 `h2c`）；
   - 展开 `HEADERS` 帧即可看到 HPACK 解压后的 `:method`、`:path`、`authorization`、`content-type`；
   - 展开 `DATA` 帧即可看到 Wireshark 内置解析好的 **`CBOR`** 树或 **`JavaScript Object Notation`** 树（发包时加上 `--disable-compression` 或 `Accept-Encoding: identity` 可省去 gzip 壳，字节对照最直观）。

> 若后续测的是模式 B（`https://` TLS 1.3 + `h2`/`h3`），在客户端设置环境变量 `SSLKEYLOGFILE` 后，到 Wireshark 的 `Edit → Preferences → Protocols → TLS → (Pre)-Master-Secret log filename` 选中该文件即可同样解密展开。

### 6.2 常见报错速查

| 现象 / 报错 | 原因 | 解决办法 |
|---|---|---|
| `415 Unsupported Media Type` | 发了 `application/proto`（如 `buf curl`）或未传 `Content-Type` | 改用 `Content-Type: application/json`、`application/cbor` 或 `application/ndjson` |
| `401 Unauthorized` | 服务端开了 `--auth-token` 但请求漏带或写错 Token | 加上请求头 `Authorization: Bearer <TOKEN>`（仅 `/healthz` 免鉴权） |
| `oha` 报 `Error: http2 error` | 把 URL 错写成了 `h2c://10.55.19.120:9999/...` | 第三方工具 URL 必须写 `http://10.55.19.120:9999/...`，用 `--http2` 开关指定 h2c |
| `invalid_argument: args must not be empty` | `Exec` / `ExecStream` 误传了 `argv` 或为空 | 改为 `{"args": ["version"]}` |
| `restish` 调 JSON/CBOR 却返回 NDJSON 文本或报错 | `restish` 默认 `Accept` 头含 `application/x-ndjson;q=0.8` | 显式加 `-H "Accept: application/json"` 或 `-H "Accept: application/cbor"` |
| `cannot unmarshal JSON number into Go string` | `restish` 简写把 `match: 264` 解析成数字 | 加引号 `match: "264"` 或直接用标准 JSON 管道 |
| `certificate is not yet valid` / `expired` | 服务端与客户端机器时钟/时区不同步（如虚拟机时钟偏移） | 校准两机 NTP/时区；临时内网调试可加 `-k` / `--insecure` / `--rsh-insecure` |
| 响应头出现 `OMF-W1009` / `Deprecation: true` | 当前请求走了已弃用的 HTTP/1.1 | 改用 `h2c`（`--http2` / `--http2-prior-knowledge`）或改连 `https://`（TLS 1.3 `h2`/`h3`） |

---

> 需要更底层的协议帧格式、安全限流参数或 Go SDK（`pkg/rpcclient`）接入说明，请继续阅读：[网络通信与 Connect-RPC v2 详细指南](../../reference/RPC_AND_NETWORKING.md)。
