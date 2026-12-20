# 上手教程：远程服务（Serve / Client）与 AI 代理接入（MCP）

> **所属系列**：[零基础教程总览（HOWTO）](../HOWTO.md) · **适用版本**：`v1.4.0-pre10`

除了在终端里敲命令，OneMoreFFmpeg 还支持两种高频集成模式：

1. **Connect-RPC v2 服务（`serve` / `client`，`[EXPERIMENTAL]`）**：常驻服务，免去重复拉起子进程开销，支持本机 IPC 与跨机器 TLS 1.3（HTTP/3 → HTTP/2 → HTTP/1.1）。
2. **MCP Stdio 服务（`mcp serve`）**：让 Claude Desktop、Cursor、Gemini CLI 等 AI 客户端直接调用本机 7 个只读 FFmpeg 诊断工具。

---

## 1. 快速体验本机 IPC 服务（Windows / Linux）

> **平台说明**：`serve` 服务端支持 Windows 与 Linux（含 WSL2）；macOS 仅作为 `client` 连接远端服务端。

### 启动服务端

```bash
# 默认监听本机 IPC（Linux: Unix Domain Socket；Windows: Named Pipe），不占用 TCP 端口
one-more-ffmpeg serve
```

### 在另一个终端用 `client` 调用

```bash
# 探活与查看版本
one-more-ffmpeg client version

# 查询远端/本机服务发现的 FFmpeg 与硬件画像
one-more-ffmpeg client detect
one-more-ffmpeg client hardware

# 结合 --where 表达式过滤编码器（JSON / CBOR 双线编码）
one-more-ffmpeg client capabilities --only encoders --output-format json
```

---

## 2. 跨机器加密通信（TLS 1.3 + HTTP/3 自动回退）

以「Windows 启动服务端、Linux/WSL2 或 macOS 作为客户端」为例：

### 服务端（一键生成自签证书并导出 CA）

```powershell
one-more-ffmpeg serve `
  --listen https://0.0.0.0:8443 `
  --tls-self-signed `
  --tls-ca-out .\omf-ca.pem
```

### 客户端（指定 CA 与服务端地址）

```bash
# 客户端会自动先探测 HTTP/3 (QUIC)，若网络屏蔽 UDP 则在 1.5s 内无感回退 HTTP/2 / HTTP/1.1
one-more-ffmpeg client \
  --endpoint https://<server-ip>:8443 \
  --tls-ca ./omf-ca.pem \
  hardware --output-format json
```

> 若仅在受信内网调试明文 `http://`，服务端与客户端均须显式传 `--insecure-http`（并触发 `OMF-W1008` 告警）。

---

## 3. 接入 AI 代理（MCP Stdio：`mcp serve`）

`one-more-ffmpeg mcp serve` 通过标准输入输出（stdio）暴露 **7 个严格只读工具**，绝不修改本机文件或 PATH：

- `ffmpeg_detect`（发现本机 FFmpeg）
- `ffmpeg_hardware_profile`（主机硬件画像）
- `ffmpeg_doctor`（健康体检）
- `ffmpeg_capabilities_list`（15 类能力列表）
- `ffmpeg_capabilities_topic`（单编码器/滤镜/复用器帮助）
- `ffmpeg_capabilities_check_args`（FFmpeg 命令行静态诊断）
- `ffmpeg_preflight`（短链实测预检）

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

> 完整协议与排错指南见：[契约、过滤、RPC 与 MCP 手册](../usage/CONTRACT_WHERE_RPC_MCP.md) · [网络通信与 Connect-RPC v2 权威参考](../../reference/RPC_AND_NETWORKING.md)
