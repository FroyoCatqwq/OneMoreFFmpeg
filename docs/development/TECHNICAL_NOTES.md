# 技术点与注意点

> **文档定位**：关键技术实现细节与踩坑备忘 · **适用版本**：`v1.4.13`（Go `1.27.5` / 21 一级命令 / 58 可见命令 / 契约 v2 `omf.*/v2`） · **目标平台**：Windows x64 · Linux `amd64`/`arm64` · macOS 14+ Apple Silicon

## 1. Go 1.27.x

已核对 `golang/go` 标签，Go 1.27 稳定标签包含：

```text
go1.27.0
go1.27.1
go1.27.2
go1.27.3
go1.27.4
go1.27.5
go1.27.x
```

`go.mod` 当前声明 `go 1.27.5`（随最新安全补丁升级，修复 `go1.27.4` 标准库已知漏洞），CI 使用 `1.27.x`（`check-latest: true`）最新补丁版本。
常规补丁升级不需要单独写 ADR。

Go 业务代码已在 Phase 1–7 全部实现并通过测试；项目状态与现行文档见根 [`README.md`](../../README.md) 与 [`docs/README.md`](../README.md)。

---

## 2. 可以大胆使用的 Go 特性

- 泛型；
- `iter.Seq` / range-over-func 风格迭代器；
- `log/slog` 结构化日志；
- `errors.Join`；
- `context.Context` / `context.AfterFunc`；
- `io/fs` 抽象；
- `slices` / `maps` / `cmp`；
- `debug/buildinfo`；
- `net/http` 客户端超时与重定向控制；
- `encoding/json/v2` 稳定输出（内部 L2 缓存与 NDJSON 预校验热路径协同启用 `bytedance/sonic` SIMD JSON）；
- `vbauerster/mpb/v8` TTY 进度条（`internal/infra/output`，非 TTY 自动退化为纯文本阶段日志）。

限制：

- 除显式基线选用的 `GOEXPERIMENT=simd`（Go 1.27 `simd/archsimd`）外，不引入其他未 GA 的实验语言特性；
- CLI 输出 schema / TOML schema 不暴露实验泛型技巧；
- 不用反射做配置解析主路径；
- 不用 cgo，除非系统 API 确实无法替代，并写 ADR；
- 不用 Go `plugin` 包；
- 当前不提供公共 Go API，因此 `internal/*` 不对外承诺。

---

## 3. 依赖策略

原则：

> 标准库为主 + 少量 6 个月内活跃的第三方库。

硬标准：

```text
2026-05-10 之后有新版本
持续维护
纯 Go 优先
Windows/Linux 可用
许可证清晰
```

当前实际采用的主要直接依赖（完整清单与许可证见仓库根目录 `go.mod` 与 `THIRD_PARTY_NOTICES.md`）：

> **依赖选型原则**：经常维护、持续更新、Release 历史不少于 4–6 个月、纯 Go 零 CGO 优先、许可证清晰且适合本项目。

| 类别 | 库 |
|---|---|
| CLI / Shell 分词 | `github.com/urfave/cli/v3`、`github.com/mattn/go-shellwords`、`mvdan.cc/sh/v3` |
| TOML / CBOR / 表达式 / MCP | `github.com/pelletier/go-toml/v2`、`github.com/fxamacker/cbor/v2`、`github.com/expr-lang/expr`、`github.com/modelcontextprotocol/go-sdk` |
| HTTP 重试 / HTTP/3 / Connect-RPC v2 / GitHub API / DOM 解析 | `github.com/hashicorp/go-retryablehttp`、`github.com/failsafe-go/failsafe-go`、`github.com/quic-go/quic-go`、`connectrpc.com/connect/v2`、`github.com/google/go-github/v93`、`github.com/PuerkitoBio/goquery`、`github.com/antchfx/htmlquery`、`golang.org/x/net` |
| 日志 / TTY | `log/slog` + `github.com/lmittmann/tint`、`github.com/mattn/go-isatty` |
| 文件锁 / 并发池 / 集合工具 | `github.com/gofrs/flock`、`golang.org/x/sync`、`github.com/alitto/pond/v2`、`github.com/samber/lo` |
| 系统 API / 硬件画像 / 平台基线 | `golang.org/x/sys`、`golang.org/x/mod`、`github.com/ebitengine/purego`、`github.com/klauspost/cpuid/v2`、`github.com/shirou/gopsutil/v4`、`github.com/jaypipes/ghw`、`github.com/Microsoft/go-winio`、`github.com/moby/sys/{mountinfo,sequential,symlink,user}` |
| 压缩 / 解码 / 媒体与字幕 | `github.com/klauspost/compress`、`github.com/andybalholm/brotli`、`github.com/ulikunitz/xz`、`github.com/asticode/go-astisub`、`github.com/gabriel-vasile/mimetype` |
| 表格 / 进度条 / 缓存 / 美化 / 大小 | `github.com/jedib0t/go-pretty/v6`、`github.com/vbauerster/mpb/v8`、`github.com/maypok86/otter/v2`、`github.com/tidwall/pretty`、`github.com/dustin/go-humanize` |
| 测试 / Schema / PBT | `github.com/stretchr/testify`、`github.com/rogpeppe/go-internal`、`github.com/santhosh-tekuri/jsonschema/v6`、`pgregory.net/rapid`、`github.com/gkampitakis/go-snaps`、`github.com/google/go-cmp` |

当前不引入：

- 通用业务 Go SDK（公开包仅限实验性远程客户端 `pkg/rpcclient`）；
- C ABI / c-shared / gRPC Protobuf 代码生成栈；
- `hashicorp/go-plugin`；
- 包管理器适配库；
- 消息系统 / Redis / NATS；
- 大型 Web 框架。

所有依赖写进 `go.sum` 并跑 `go vet` / `govulncheck` 评估。

---

## 4. 进程执行

统一 `ffexec`：

- `exec.CommandContext`；
- 参数数组，不拼字符串；
- 不调用 `cmd.exe` / `/bin/sh -c`；
- stdout/stderr 分别 capture；
- `io.LimitReader`；
- 超时取消；
- Windows 用 `taskkill /T /F` + `Process.Kill` 终止进程树（D7：Job Object 永久不实现）；
- Linux 设置 process group，`kill(-pgid)`；
- 记录 exit code、duration、stdout hash、stderr hash；
- 默认不回显底层命令；开启日志（`--log-level info|debug|trace` 且非 `--quiet`）时通过 `ffexec.WithCommandReporter` 写入结构化 stderr 日志；
- 不把 stderr 全部写入日志，防止噪声。

能力命令和校验命令都不得绕过此执行器。

---

## 5. 下载安全

- 控制平面强制 HTTPS（允许 loopback 测试），自定义 URL 支持 `http`/`https` 并阻止重定向链 `https -> http` 降级；
- 禁止 `file://` 与 URL 内嵌凭据；
- 限制重定向次数与下载大小；
- 大文件下载超时只约束连接阶段（dial / TLS 握手 / 响应头），不设整体 `http.Client.Timeout`，避免大资产与自更新包在慢链路上被 body 读取超时中断；

  代理支持 `--proxy`、`ONE_MORE_FFMPEG_PROXY` 与 `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`；

  `ONE_MORE_FFMPEG_CA_PATH` 私密 CA 透传至 resolve / download / install / update；公开 GitHub 资产支持 `gh-proxy` 镜像回退加速；
- 校验来源：`official` provider 读取 GitHub Release Asset 原生 `digest`（`sha256:...`）；

  自定义 `directory` 模式读取 `checksum.sha256`；自定义 `direct` 模式强制 `--sha256` pin（可选 `--checksums-url` 二次核对）；
- direct URL 必须显式提供 SHA-256；
- 先下载到临时文件，再原子移动；
- 下载完成前不执行、不解压；
- token 不写日志；
- 不执行下载包里的 `.ps1` / `.sh` / installer；
- 幂等 `GET`/`HEAD` 指数退避与 `Retry-After` 解析由 `hashicorp/go-retryablehttp` 统一封装在 `internal/infra/netpolicy/retry.go`（直连 HTTPS 默认经 `quic-go` 优先尝试 HTTP/3 并自动回退 HTTP/2 / HTTP/1.1）。

---

## 6. 解压安全

- zip：防 zip slip、拒绝重复与大小写碰撞条目、基于 `os.OpenRoot` 沙箱约束与并发解压实时原子字节预算；
- tar.xz：防绝对路径、`..`、symlink 逃逸；
- 拒绝设备文件、FIFO、setuid 位；
- 限制总解压大小；
- 限制文件数量；
- 保留可执行位仅用于 Linux；
- Windows 不信任压缩包里的 ACL；
- 解压目标只能是本项目管理的 temp / apps 子目录；
- 解压后重新校验三件套 SHA-256。

---

## 7. 全盘扫描注意点

- 默认关闭；
- 显式 `--scan`；
- 显式 roots；
- 固定盘优先；
- 排除 `/proc` / `/sys` / `/dev` / 网络盘 / 可移动盘；
- symlink loop 检测；
- 权限错误聚合而不是终止；
- 最大深度、最大文件数、总超时；
- 只读，不打开文件内容，除非路径名匹配；
- 结果按规范化 `root_dir` 去重（Windows 沿路径链解析 NTFS junction、Linux 映射受管 POSIX shim 回真实目录，二进制 hash 仅用于 `fingerprint` / `id`）；
- 日志显示扫描进度和取消原因；
- 当前不识别包管理器 shim / prefix，避免额外复杂度。

---

## 8. Windows 注意点

- `ffmpeg.exe` / `ffprobe.exe` / `ffplay.exe`；
- 路径可能有空格、UNC、长路径；
- 用户 PATH vs 系统 PATH；
- `REG_EXPAND_SZ` vs `REG_SZ`；
- 修改 PATH 后广播 `WM_SETTINGCHANGE`；
- 当前进程不会自动看到新 PATH；
- 正在运行的 exe 不能覆盖；
- 当前不解析 Scoop shim；
- 当前不调用 `scoop` / `winget` / `choco`；
- 不默认写 machine PATH；
- 不调用 UAC 静默提权；
- 包管理器识别属于未来 ADR。

---

## 9. Linux 注意点

- 可执行位；
- XDG 目录；
- `~/.local/bin` 是否已在 PATH；
- 用户级默认不写 `/etc/profile`、
  不写 root 拥有文件（仅在显式 `--system --apply` 且已提权时写入 `/usr/local/bin/*`、`/etc/profile.d/onemoreffmpeg.sh`、`/etc/fish/conf.d/onemoreffmpeg.fish` 与条件性的 `/etc/zsh/zshenv`）；
- `current` 用 symlink 或 directory pointer；
- 默认不触碰 `/usr/bin/ffmpeg`（仅在显式 `--overwrite-system-ffmpeg --system --authorize-system` + 真实 root 提权 + 受保护目录 `--force` 时执行带备份回滚的受控替换）；
- 当前不解析 Homebrew prefix；
- 当前不调用 `brew` / `apt` / `dnf` / `pacman`；
- 包管理器识别属于未来 ADR；
- snap / flatpak 路径未来再评估。

---

## 10. 能力解析注意点

- FFmpeg 输出不是稳定 API；
- 不同版本列宽、flags、描述可能变化；
- parser 必须容错；
- 保留 raw stdout hash；
- 不按 provider 名称推断能力；
- 除 `-buildconf` 外，全部 FFmpeg 调用统一附加 `-hide_banner`；`-buildconf` 已纳入契约 v2（`omf.capabilities/v2`）公开能力集合（全量 19 项探测 / 15 类单列表），解析采用 Shell 引号感知分词；
- `-h <topic>` 必须 allowlist，并兼容 FFmpeg 7.1+/8.x `[<type>]` 数组型 `AVOption`（含尾部填充如 `[<int>     ]` 归一化）；
- 未知行进入 warnings，不让整个命令失败；
- 缓存必须包含二进制 hash 与 schema 版本（现为 `capability-commands-v10`）。

---

## 11. 环境变量注意点

- 默认 dry-run；
- 写入前 journal；
- 失败 rollback；
- 覆盖本项目管理的变量并保存旧值供回滚；
- 不删除非本项目创建项；
- 不静默改 PATH 顺序；
- Windows 与 Linux 用不同策略；
- `ONE_MORE_FFMPEG_DIR` 是本项目首选；
- 环境变量变化对已启动进程不生效，要如实报告；
- 当前不为包管理器写共存逻辑。

---

## 12. CLI 输出注意点

对外集成边界包括 **CLI（`--output-format` 契约 v2）**、**Connect-RPC v2（`[EXPERIMENTAL]`，`pkg/rpcclient`）** 与 **只读 MCP（Stdio / Streamable HTTP）**：

- CLI JSON 契约见 [`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md) 与 [`schemas/`](../reference/schemas/)；
- 错误码见 [`ERROR_CODES.md`](../reference/ERROR_CODES.md)；
- stdout 只能是机器结果；
- stderr 才能写日志/进度/错误；
- JSON 顶层必须有 `schema`；
- 错误必须有稳定 `code`；
- 不把 Go 结构体字段名当协议；
- 文件路径必须明确返回；
- 退出码稳定；
- 结构化输出（`--output-format`）与人类可读输出不能混在 stdout；
- 版本不兼容直接报错，不静默迁移；
- 不对外暴露 `internal/*` 通用 Go API 或动态插件协议（公开 Go 包仅限零内部依赖的实验性客户端 `pkg/rpcclient`）。

---

## 13. 许可证注意点

- 本项目采用 GPL-3.0-only，见根目录 `LICENSE` 与 [`许可证决策`](adr/0003-license.md)；
- `official`（FFmpeg-Builds）GPL/LGPL 与 nonfree 变体不是同一合规模型；
- nonfree 二进制不得进入 public GitHub Release（需要用户显式 `--allow-nonfree` 仅本地使用）；
- 不随源码仓库提交任何 FFmpeg 二进制；
- 不把 nonfree 资产缓存上传为 CI artifact；
- `install.json` 记录 `redistributable`；
- `license_hint` 只是提示，不构成法律意见。

---

## 14. 测试策略

- fake ffmpeg：覆盖正常/超时/非零退出/乱码/权限错误；
- golden parser：每种能力命令至少 2 个版本格式；
- TOML strict mode 测试；
- CLI JSON 快照；
- 指定目录、PATH、环境变量样例；
- 全盘扫描用临时目录树；
- 下载用 `httptest.Server`；
- checksum 故意错误测试；
- zip slip / tar escape 测试；
- PATH rollback 测试；
- 真机集成：官方 `official`（FFmpeg-Builds）与自定义 URL（direct / directory）各至少一次；
- CI 4 平台矩阵（`windows-2025` / `ubuntu-26.04` / `ubuntu-26.04-arm` / `xcode-27`）+ Go 1.27.x；

  发布前必须按 [`VERSIONING.md`](../reference/VERSIONING.md) §2.1 执行全量文档对齐核查。

当前不做：

- Scoop 模拟目录测试；
- Homebrew prefix 模拟测试；
- 旧版 JSON-RPC 2.0 兼容测试（已于 `v1.4.0-pre7` 迁移至 Connect-RPC v2，见 [`RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md)）；
- C ABI 测试。

---

## 15. 性能注意点

- 能力命令默认并发上限 4，避免启动风暴；
- 探测源并发有上限；
- 全盘扫描用 `errgroup` + 有界 channel；
- 大文件 hash 用流式 SHA-256；
- 缓存避免重复启动 ffmpeg；
- 日志节流；
- 下载不做无上限并发；
- 所有长操作支持 context 取消；
- 有界并发池采用 `github.com/alitto/pond/v2`（用于 `capabilities check-args` 并发校验与 SMB2/3 分片读取）。

---

## 16. 明确不做

- 不自动注册系统级后台守护服务（systemd / Windows Service）；
- 不自构建 FFmpeg；
- 不链接 libav*；
- 不做 GUI / TUI / CUI；
- 不用 Go `plugin` 包；
- 当前不识别包管理器；
- 不开放底层核心逻辑为通用 Go SDK（仅通过实验性 `pkg/rpcclient` 封装远程 Connect-RPC v2 客户端协议）；
- 不开放 C ABI / 动态插件机制；
- 不静默改系统；
- 不公开分发 nonfree；
- 不兼容旧实验 schema；
- 不把未 pin 的 floating `latest` 当安装记录；
