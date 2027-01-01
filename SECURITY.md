# 安全政策

> **当前受支持版本**：
> - 稳定版：`v1.4.13`（当前受支持稳定分支 `stable` / `master`）
>
> 安全修复遵循 SemVer，合入 PATCH 或必要时 MAJOR 版本；`v1.3.x` 及更早版本已停止支持。

## 报告漏洞

请勿在公开 Issue 中披露安全漏洞，请通过 GitHub 私有安全通告渠道联系维护者：
<https://github.com/FroyoCatqwq/OneMoreFFmpeg/security/advisories/new>

报告时请尽量提供：受影响版本、复现步骤与影响范围。确认后我们将协调修复与披露节奏。

## 安全模型与边界

OneMoreFFmpeg 是本机 CLI 与本地服务工具，安全边界如下（细则见 [`ARCHITECTURE.md`](docs/development/ARCHITECTURE.md) 与 [`SYSTEM_REQUIREMENTS.md`](docs/reference/SYSTEM_REQUIREMENTS.md)）：

- **数据目录信任**：用户级 `<data-root>` 为私有目录（目录权限 `0750`、状态文件 `0600`）；POSIX `--system` 默认使用 `/usr/local/share/onemoreffmpeg`（发布链路 `0755` 供多用户只读执行，私有元数据目录 `tmp`/`journal`/`quarantine`/`backups` 保持 `0750`），切勿置于共享可写目录。
- **变更安全（Dry-Run、提权边界与事务锁）**：
  - 常规写入命令（`install` / `uninstall` / `env` / `provider add` / `journal rollback` / `update`）默认 dry-run，需显式 `--apply`；
  - 覆盖系统级 FFmpeg（`--overwrite-system-ffmpeg`）需同时显式传参、具备管理员/root 权限并开启 `--apply`，覆盖前强制备份并写入 journal；
  - 写入操作通过 `<data-root>/.transaction.lock` 串行互斥，`selfupdate` 使用独立 `.update.lock`。
- **网络与校验**：
  - 所有下载强制 SHA-256 校验及大小/重定向上限；控制平面 API 强制 HTTPS，自定义 URL 禁止跨重定向 `https -> http` 降级；
  - 绝不读取或透传 `GITHUB_TOKEN` / `GH_TOKEN`，GitHub API 始终保持匿名请求（限流时返回 `OMF-E3006`）；
  - 自定义 URL 安全边界见 [`CUSTOM_URL_SPEC.md`](docs/reference/CUSTOM_URL_SPEC.md)。
- **解压与受管文件防护**：
  - 解压拒绝绝对路径、`..`、符号链接、重复/大小写碰撞路径与保留名，限制条目数、单文件/总体积与压缩比，并在并发 ZIP 解压中实施实时原子全局字节预算；
  - Windows 受管别名（`.exe` 硬链接 / `.cmd`）操作前锚定自身目录、阻断符号链接/Junction 并实时核验文件身份，遇用户独立文件以 `OMF-E6007` 中止。
- **本地服务、MCP、沙箱与外部集成边界**：
  - `serve` Unix Domain Socket 权限收紧为 `0600`（目录 `0700`），仅限当前用户进程访问；HTTP/1.1 `Upgrade: h2c` 严格限制请求体大小（超限返回 `413`），NDJSON 流式解码（服务端与 `pkg/rpcclient` / `contractv2`）强制 `32 MiB` 单帧上限；全量 RPC `dir`/`ffmpeg` 参数、每请求 `X-OMF-Default-*` Header（`rpc-header-target`，Bearer `401` 先于 `400`）与 `Exec` 参数校验统一阻断 UNC/混合斜杠路径（`\\`/`//`/`\/`/`/\`）、远程协议 scheme、控制字符与 `--`/单横线/`--generate-shell-completion` 标志走私；
  - `mcp serve` 默认经本机 `stdio` 通信，传入 `--listen` 时启用纯只读 Streamable HTTP（绝不暴露 Connect-RPC），内置 `http.CrossOriginProtection`、显式绑定局域网 IP 自动放行与 `--allowed-hosts` DNS Rebinding 防护（通配 `0.0.0.0`/`::` 维持回环默认拦截）、Bearer Token 鉴权（未鉴权非回环/隧道暴露输出 `OMF-W1011`）、每请求 `X-OMF-Default-*` 冲突/UNC/控制字符校验与 POST 并发限流；
  - `capabilities check-args` 实测沙箱自动拦截写文件标志（含 DASH `-init_seg_name`/`-media_seg_name`、FFmpeg 7+ `-/<opt>` 读文件标志与 `-filter_complex_script`）、网络协议、`pipe:`、Windows/SMB UNC 路径（`\\`/`//`/`\/`/`/\`/`smb://`/`cifs://`，防止 `os.Stat` 触发 Windows NTLM 握手泄漏）及滤镜本地文件读取操作符（`movie=`/`textfile=`/`subtitles=`/`ass=`/`lut3d=`）；
  - `nonfree` 仅限本地使用，二进制不随公开 Release 分发；
  - 外部集成通过 CLI 可执行文件、冻结契约 v2 信封、Connect-RPC v2 或只读 MCP 交互（见 [`INTEGRATION.md`](docs/guides/INTEGRATION.md)）。
- **静态安全分析与排除审计**：
  - CI 默认启用 `golangci-lint`（含 `gosec`）、`govulncheck` 与 `TestThirdPartyNoticesMatchesGoMod` 许可证一致性门禁；
  - 不再对 `gosec` 安全规则做全局宽泛排除；必要的细粒度例外均使用行内 `// #nosec <规则> -- <原因>` 或严格限定到 4 个 Win32 FFI 文件的 `G103` 路径规则，并在 CI 中输出完整安全排除清单。

## 已知限制

- `journal` 为 `<data-root>` 下的明文 JSON 文件，未签名/加密，回滚前会做严格路径与身份白名单校验，但目录本身需依赖系统权限保护。
- `--output-format json`（及 `ndjson` / `cbor` / `cbor-seq`）模式下错误信封与成功信封均输出到 `stdout`，日志输出到 `stderr`；调用方应按 `schema` 字段解析。
