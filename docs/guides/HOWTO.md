# 零基础上手教程（HOWTO）

> **文档定位**：按主题拆分的零基础快速上手指南 · **适用版本**：`v1.4.12`
> **相关文档**：[`INSTALL.md`](INSTALL.md) · [`USAGE.md`](USAGE.md) · [`MIGRATION.md`](MIGRATION.md)

> **⚠️ 从 `v1.3` 或更早版本升级/重装到 `v1.4` 必读**：
> 升级或重新安装到 `v1.4` 时，**不仅要卸载旧版，还必须彻底删除 OneMoreFFmpeg 数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg` 或 `$XDG_DATA_HOME/onemoreffmpeg`；若自定义了 `ONE_MORE_FFMPEG_HOME` 则删除对应目录），再重新安装，避免旧版 `config.toml`、v1 缓存与目录元数据残留引发冲突。

---

## 1. 先搞清楚 3 件事

1. **OneMoreFFmpeg 不是 FFmpeg 本身**，而是跨平台 FFmpeg 安装管理器、能力探测引擎、Connect-RPC v2 服务与 MCP AI 工具后端。
2. **最省事的一条命令**：运行 `one-more-ffmpeg one-install --speed-test`，然后**重开一个新终端**即可直接使用 `ffmpeg`。
3. **dry-run 保护**：`install` / `uninstall` / `env` / `provider add` / `journal rollback` / `update` 默认只预览，需加 `--apply` 生效；`one-install` / `one-uninstall` / `upgrade` / `completion install` 默认直接执行（可加 `--dry-run` 预览）。

---

## 2. 按主题分步上手

本指南已按常见场景拆分为 6 篇短小精悍的专题教程，按需直接点击阅读：

| 专题教程 | 适合解决什么问题 | 核心命令 |
|---|---|---|
| [**1. 安装、镜像测速、环境与排错**](howto/INSTALL_AND_ENV.md) | 首次安装 FFmpeg、国内动态镜像测速、受控覆盖系统 FFmpeg、解决 `ffmpeg: command not found` | `one-install` / `install` / `upgrade` / `env` / `doctor` / `completion` |
| [**2. 下载渠道（Provider）与自定义来源**](howto/PROVIDERS.md) | 了解内置 `official` / `martin-riedl`、切换 `daily`/`stable` 轨道、接入内网自托管镜像 | `provider list\|add` / `resolve` |
| [**3. 能力查询、参数诊断与预检**](howto/CAPABILITIES_AND_PREFLIGHT.md) | 查编码器/滤镜/参数、静态体检 FFmpeg 命令、探测本机 GPU 硬件加速、实测短链可播性 | `capabilities` / `check-args` / `hardware` / `preflight` |
| [**4. 远程服务（Serve/Client）与 AI 代理（MCP）**](howto/SERVE_AND_MCP.md) | 启动本机 IPC 或跨机器 TLS 1.3 RPC 服务、把本机 FFmpeg 能力接入 Claude / Cursor 等 AI 工具 | `serve` / `client` / `mcp serve` |
| [**5. MCP Streamable HTTP 与 ngrok/frp 实战指南**](howto/MCP_STREAMABLE_HTTP_GUIDE.md) | 零基础开启纯只读 MCP HTTP 端口、对接 `ngrok`/`frp`/Nginx/局域网 TLS 1.3、MCP Inspector 调试与安全排错 | `mcp serve --listen` |
| [**6. 用第三方 HTTP 工具调用 Connect-RPC v2**](howto/RPC_CLIENT_TOOLS.md) | 用 Hurl、oha、Restish、Resterm、Postman 调 `h2c`/`h2`、看懂 JSON/CBOR/NDJSON 返回、速查 19 个接口参数与 Wireshark 抓包 | `hurl` / `oha` / `restish` / `resterm` / `Postman` |

---

## 3. 3 分钟最短体验（Linux / macOS / Windows）

```bash
# 1) 确认工具可运行
one-more-ffmpeg version

# 2) 一键测速下载、校验、安装 FFmpeg 并配置 PATH
one-more-ffmpeg one-install --speed-test

# 3) 打开新终端后验证并体检
ffmpeg -version
one-more-ffmpeg doctor
```

需要全命令与进阶参数详解，请继续阅读 [**完整使用手册（USAGE）**](USAGE.md) 或自动生成的 [**CLI 全量参考**](../reference/CLI_REFERENCE.md)。
