# OneMoreFFmpeg

> 统一管理 FFmpeg 的发现、校验、下载、安装、环境变量与能力检查的 Go CLI。

- **当前稳定版**：[`v1.3.3`](docs/releases/stable/1.3/release-v1.3.3.md)（历史变更与通道分目录索引见 [`CHANGELOG.md`](docs/releases/CHANGELOG.md) · 配置参考见 [`CONFIGURATION.md`](docs/reference/CONFIGURATION.md)）
- **仓库与产物**：<https://github.com/FroyoCatqwq/OneMoreFFmpeg> · [GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases)
- **支持平台**：Windows 10 1809 / Windows Server 2019+ (x64, `x86-64-v2`) · Linux `amd64` (`x86-64-v2`) & `arm64` (`glibc >= 2.28`) · macOS 14 Sonoma+ Apple Silicon (`darwin/arm64`) · **许可证**：`GPL-3.0-only`

> **第一次使用？** 请先阅读 [`新手上手指南 (HOWTO.md)`](docs/guides/HOWTO.md) 或从 [Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) 下载二进制并按 `SHA256SUMS.txt` 校验（不提供 Scoop/dnf/RPM 包）。
> 默认来源：Windows / Linux 默认拉取 [FFmpeg-Builds](https://github.com/FFmpeg-Builds/FFmpeg-Builds)（`win64` / `linux64` / `linuxarm64`）；macOS 14+ Apple Silicon 默认拉取 [Martin Riedl](https://ffmpeg.martin-riedl.de/)（`macos-arm64` GPLv3 静态包；Linux 亦可选 `--provider martin-riedl --allow-nonfree`）。实验性支持 `--track stable` / `--release-line n9.1` 解析上游稳定版（每日构建版与稳定版可互相切换，但不能共存）。

---

## 快速开始

### 一键安装与环境配置

```bash
# Linux（amd64 / arm64）或 macOS 14+ Apple Silicon（darwin-arm64）
chmod +x one-more-ffmpeg-v1.3.3-linux-amd64
./one-more-ffmpeg-v1.3.3-linux-amd64 one-install
./one-more-ffmpeg-v1.3.3-linux-amd64 completion install   # 自动识别 bash/zsh/fish/pwsh 并一键开启补全
```

```powershell
# Windows (PowerShell)
.\one-more-ffmpeg-v1.3.3-windows-amd64.exe one-install
.\one-more-ffmpeg-v1.3.3-windows-amd64.exe completion install   # 自动识别 PowerShell 5.1 / 7（不支持 cmd）
```

> 也支持分步可控流程：`resolve` → `download` → `install --apply` → 打开新终端即可同时使用 `ffmpeg` 与 `one-more-ffmpeg`。后续升级 FFmpeg 直接运行 `one-more-ffmpeg upgrade`（自动更新并删除旧版本，加 `--save-old` 保留上一版本）；卸载指定受管版本可直接复制 `detect` 或 `install` 输出的 ID 运行 `one-more-ffmpeg uninstall --installation-id <id> --apply`（加 `--purge` 彻底删除）。如需代理或镜像加速，可搭配 `--proxy` 与 `--github-mirror`。

### 常用能力查询

```bash
# 自动发现 FFmpeg 并输出 19 项能力摘要
one-more-ffmpeg capabilities

# 查看支持的容器/图像/媒体格式（ffmpeg -hide_banner -formats，支持 mkv/jpg/png/jxl/ts/wmv/rmvb/vtt/pgs 等常见别名与编码器提示）
one-more-ffmpeg capabilities formats --match mp4
one-more-ffmpeg capabilities formats --match jpg                   # 自动匹配 image2/mjpeg/jpeg_pipe 并提示对应编码器
one-more-ffmpeg capabilities formats --match jxl                   # 自动匹配 image2/jpegxl_anim/jpegxl_pipe 并提示 jpegxl/libjxl
one-more-ffmpeg capabilities formats --match mkv                   # 自动匹配 matroska/matroska,webm 并提示典型编解码器

# 全能力增强 --flags 过滤（支持逗号 AND 组合、单字母简写、滤镜 I/O 拓扑、像素位深与采样格式属性）
one-more-ffmpeg capabilities filters --flags Video,Timeline        # 滤镜支持 Video/Audio/Source/Sink/Dynamic/V->V + TSC 组合
one-more-ffmpeg capabilities pix-fmts --flags I,O,8-8-8            # 像素格式支持 8-8-8/10bit/12bpp/3ch/H/I/O/P/B 过滤
one-more-ffmpeg capabilities sample-fmts --flags planar,32bit      # 采样格式支持 planar/interleaved/float/signed/unsigned/位宽

# 带原生列头的列表（pix-fmts / sample-fmts / layouts）默认直接输出完整解释表格
one-more-ffmpeg capabilities pix-fmts
one-more-ffmpeg capabilities layouts --match 5.1
one-more-ffmpeg capabilities pix-fmts --raw          # 加 --raw 输出 FFmpeg 原生原始表

# 编码器/滤镜/容器格式选项、枚举可选值（values）与带锚点官方文档链接（format= 支持 mkv/jpg/jxl 等别名）
one-more-ffmpeg capabilities topic formats --match probesize
one-more-ffmpeg capabilities topic format=mkv
one-more-ffmpeg capabilities topic encoder=libopenh264
one-more-ffmpeg capabilities topic filter=scale --match matrix

# FFmpeg 常用 CLI 参数分区查询与单/多参数精确查询（带 `-` 传入，多参数支持 `[-a|-b]` 与 `[-a,-b]`；内置 `-s`/`-i` 等隐藏参数兜底）
one-more-ffmpeg capabilities options
one-more-ffmpeg capabilities options basic --match pix_fmt
one-more-ffmpeg capabilities common-args -bufsize
one-more-ffmpeg capabilities common-args "[-bufsize|-crf]"
one-more-ffmpeg capabilities common-args "[-bufsize,-crf]"
one-more-ffmpeg capabilities common-args -s
one-more-ffmpeg capabilities common-args -crf --help-topic encoder=libx264
one-more-ffmpeg capabilities common-args -c:v
one-more-ffmpeg capabilities --help-topic common-args=-bufsize

# 复合 FFmpeg 参数/滤镜链解析（inspect）与并发多能力批量查询（batch）
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480:round=down   # 自动检测非法滤镜参数并反查 fps.round=down
one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,decoder=wmv3
one-more-ffmpeg capabilities batch --list encoders,formats --topic format=mp4 --inspect "-vf yadif"
# 并发 FFmpeg 命令静态分析 + 实测诊断与纠错建议（check-args）
one-more-ffmpeg capabilities check-args --cmd "ffmpeg -i in.mp4 -c:v flv out.mp4" --cmd "-vf yadif,crop=640:480,round=down" --concurrency 4
# 本机硬件画像与高噪 YUY2 / 多格式字幕 / 封面图 / SMB2-3（含认证 UNC 与网络质量门禁）预检
one-more-ffmpeg hardware
one-more-ffmpeg hardware --include-virtual --json
one-more-ffmpeg preflight --all                                                   # 探测全部已声明非实验性编码器（视频/音频/图像/字幕）+ hwaccels
one-more-ffmpeg preflight --scope hardware --status verified --tag hwaccel,video  # 按状态（supported/verified/declared_but_failed/not_declared/skipped）与标签精准过滤
one-more-ffmpeg preflight --all --media-type video,audio                          # 按媒体类型筛选全量探测
one-more-ffmpeg preflight --codecs h261,mpeg2video,libvvenc,g723_1,libopencore_amrnb,dnxhd,dvdsub # 自适应分辨率/帧率/码率/像素格式/色彩空间/位图字幕约束实测
one-more-ffmpeg preflight --format mp4 --codecs libx264+libmp3lame,libx264+aac --verify-play      # 行内媒体类型标签 + 10 帧高噪 YUY2/高音音频 + ffprobe/解码回环 + 可选无头 ffplay
one-more-ffmpeg preflight --format flac --codecs flac+mjpeg,flac+png                              # 音频容器内嵌封面图（attached_pic）+ 音频双路校验
one-more-ffmpeg preflight --format flac --codecs flac+mjpeg --input "\\server\share\track.flac"   # 指定本地、已挂载 SMB2/3 盘符或已认证 Windows UNC（含网络质量门禁与 1 帧解码体检，严禁 SMB1）
one-more-ffmpeg --compact capabilities filters --flags Video | head -n 10 | awk '{print $1}'      # 全面管道与外部命令友好（jq/head/more/less/rg/grep/awk/cut/time；断管立即取消探测并静默退出）
one-more-ffmpeg preflight --format matroska --codec libx264 --subtitle-mode both --subtitle-format pgs    # 蓝光 HDMV PGS 软字幕 + 压制硬字幕真显画校验
one-more-ffmpeg preflight --format matroska --codec libx264 --subtitle-mode both --subtitle-format dvdsub # DVD 光盘字幕软封装 + 压制硬字幕真显画校验
one-more-ffmpeg preflight --format mp4 --codec libx264 --subtitle-mode burn --subtitle-format ass         # ASS 硬字幕压制 + PSNR 像素差异校验
one-more-ffmpeg preflight --format rm --all                                       # ffprobe + 真画/真声解码回环精准筛出真可播编码器
one-more-ffmpeg preflight --format jpg --all                                      # 自动解析图像/容器扩展名（jpg/png/mkv 等）并校验编码族
one-more-ffmpeg --log-level info preflight --format mp4 --codec libx264 --verify-play # 在 stderr 追踪全部系统探测与 ffmpeg/ffprobe/ffplay 真实指令

# 按一级命令按需查看帮助与详细用法
one-more-ffmpeg capabilities --usage
one-more-ffmpeg --help one-install
```

---

## 1. 定位与职责边界

OneMoreFFmpeg 专注解决 **“FFmpeg 从哪里来、装到哪里、怎么验证、怎么被发现、支持什么能力”**，让个人用户和下游系统（如毕业设计主系统、`LiveArchiveEncoder` 等）通过 **CLI 可执行文件 + 冻结 JSON v1 契约** 使用 FFmpeg。

### 核心能力（已实现）

- **发现与校验（`detect` / `validate`）**
  - 自动发现 `PATH`、环境变量、3 级受管目录（含 POSIX shim 与 NTFS junction 自动去重）、指定目录（`--dir`/`--ffmpeg`）、常见目录及显式 `--scan` 全盘扫描；
  - 校验 `ffmpeg`/`ffprobe`/`ffplay` 三件套可用性与指纹；多版本并存时，交互终端提示编号选择，非交互 / CI / `--json` 返回候选清单与示例命令。
- **下载、安装、升级与回滚（`resolve` / `download` / `install` / `upgrade` / `uninstall` / `one-install` / `one-uninstall` / `journal`）**
  - 内置 `official`（FFmpeg-Builds `latest` 快照与实验性 `nX.Y` 稳定版）、`martin-riedl`（`https://ffmpeg.martin-riedl.de/`，macOS Apple Silicon 默认 GPLv3 渠道，Linux 可选 `--allow-nonfree`，支持 `ffmpeg.zip`/`ffprobe.zip`/`ffplay.zip` 多包校验与合并安装）与自定义 URL（直链模式 / 目录模式）来源，全程强制 SHA-256 校验；
  - 支持 `--track daily|stable`（实验性稳定版，每日构建版与稳定版严格互斥、不可共存：已装对立轨道时 `one-install` / `install` 在下载前直接返回 `OMF-E7001` 阻止下载，需通过 `upgrade --track <daily|stable>` 切换并在下载前明确提示，或先 `one-uninstall`；跨轨道禁止 `--save-old` 与 `--no-current`）；`install` / `one-install` / `upgrade` 强制校验 `--target` 与内置 provider 匹配当前宿主机平台（`OMF-E3003`），跨平台拉取请使用 `resolve` / `download`；
  - 支持 `--proxy`（HTTP/HTTPS/SOCKS5/SOCKS5H 与 `ONE_MORE_FFMPEG_PROXY`/`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`）、`[network].ca_path` 私密 CA 透传与 `--github-mirror`（`auto` 直连失败自动回退 `gh-proxy` 加速）；
  - 安全解压（支持 256 MiB+ 字典 `.tar.xz`）、版本化安装、`current` 指针管理、事务日志与回滚；
  - 新增 `upgrade` 自更新 FFmpeg（默认自动继承当前安装来源与变体、先校验切换新版本再删除旧版本，传入 `--save-old` 保留上一版本，支持 `--dry-run`/`--check` 预览）；
  - 完善 `uninstall --installation-id`（同时识别 `detect` 与 `install` 报告的安装 ID、支持动态补全、支持 `--purge` 彻底删除、卸载非当前版本时自动保护激活环境、拒绝卸载非受管外部 FFmpeg）。
- **跨 Shell 环境集成与动态自动补全（`env` / `completion` / `doctor` / `update`）**
  - 自动配置 Windows（HKCU/HKLM `PATH` + 原生 NTFS `one-more-ffmpeg.exe` 硬链接别名，非 NTFS 回退受管 `.cmd`，无损兼容 `cmd` / PowerShell 5.1 / PowerShell 7 含 `|` 等特殊字符参数）与 Linux/macOS（`~/.local/bin` shims + `bash` / `zsh` / `fish` 配置，支持 `--system`）；
  - 内置全命令树动态自动补全（`completion install` 自动识别当前 Shell 并一键安装，`completion update` 刷新全部已安装补全钩子，且 `update --apply` 自更新成功后自动同步刷新已安装的 Shell 补全；仅支持 `bash`、`zsh`、`fish`、`pwsh` PowerShell 7 与 `powershell` Windows PowerShell 5.1，明确拒绝 `cmd` 等未支持 Shell），按 Tab 实时补全全部子命令、叶子命令参数与枚举值；
  - 提供 `doctor`（支持 `--strict`）健康检查，以及按需手动触发的 `update` / `update --apply` / `update --recover` 自更新（支持 `--prerelease` / `--channel stable|prerelease` 切换预览版与正式版通道，并在 `--apply` 后自动刷新已安装的 Shell 补全，传 `--no-completion-refresh` 可跳过）。
- **19 项 FFmpeg 能力与参数精细解析（`capabilities`）**
  - 支持全量 19 项探测（含 `-hide_banner -formats`）、单列表快捷子命令（`formats` / `encoders` / `decoders` / `codecs` / `filters` / `hwaccels` / `protocols` / `bsfs` / `muxers` / `demuxers` / `devices` / `pix-fmts` / `layouts` / `sample-fmts` / `buildconf`）与 `--match` / `--flags` 过滤；除 `-buildconf` 外所有 FFmpeg 调用统一附加 `-hide_banner`；
  - 全列表与 AVOptions 使用**完整可读标志**取代单字母缩写（含滤镜流拓扑展开），`pix-fmts` / `sample-fmts` / `layouts` 默认直接输出完整解释表格（加 `--raw` 输出原生表）；
  - `topic` / `--help-topic`（支持 `formats`、`format=<name>` 自动合并 muxer+demuxer 及 `topic -s` 直转常用参数）、`options` 与 `common-args`（单参数与 `[-a|-b]` / `[-a,-b]` 多参数精确查询，含 `-s`/`-i`/`-aq`/`-vsync`/`-no<bool>` 隐藏参数内置兜底）支持常用 CLI 参数、滤镜无 `-` AVOptions、缩进枚举/位掩码可选值 `values` 解析，并附带含 `#<name>` 锚点的 FFmpeg 官方文档链接；
  - 新增正式版 `capabilities inspect`（复合 FFmpeg 参数与滤镜链拆解，自动参数槽位匹配、枚举值解析；遇到滤镜不支持的参数如 `crop=640:480:round=down` 或误用 `,` 分隔时，严格标记 `found=false`、发出 `OMF-W1002` 并动态反查所属滤镜如 `fps.round=down` 给出修正示例）、`capabilities batch`（全能力并发批量查询，基于 `errgroup` + `singleflight` 并发去重）与 `capabilities check-args`（并发静态分析 + 短链实测 FFmpeg 完整/部分命令并输出 `suggested_command`）；
  - 默认输出精简整洁；传入 `--json` 输出冻结 v1 结构化数据（`raw` 默认省略，仅 `--raw` 输出；附可选 `command_line`）；开启 `--log-level info|debug|trace` 时在 stderr 输出实际执行的 FFmpeg 命令。
- **本机硬件画像与短链实测预检（`hardware` / `preflight`）**
  - `hardware` 零 CGO 探测 CPU/SIMD、平台基线（`x86-64-v*` / `glibc` / Windows build / macOS 版本）、内存、核显/独显与运行时库（NVML / CUDA / VAAPI / Vulkan / VideoToolbox）；Windows 经 WDDM `D3DKMT` 内核查询识别并过滤 IDDCX 间接显示与纯显示适配器并按物理 PCI BDF / LUID 去重；
  - `preflight` 基于 10 帧高噪 YUY2 视频 / 0.4s 高音音频短链（或 `--input` 本地/认证 SMB2-3 共享含 Windows UNC 与网络质量门禁）执行真画/真声/封面图/多格式软硬字幕与可选 `--verify-play` 无头 `ffplay` 实测，支持 `--status` / `--tag` 双过滤与分级内容指纹缓存。

### 操作与安全约束

- **默认输出与变更安全**：全部命令默认输出精简人类可读文本（`--json` 输出 JSON）；常规写入命令（`install`/`uninstall`/`env`/`journal rollback`/`provider add`/`update`）默认 **dry-run**，需显式 `--apply`；`upgrade`、一键命令（`one-install`/`one-uninstall`）与 `completion install|uninstall` 默认直接应用并支持 `--dry-run` 预览；`download` 与能力缓存直接写文件。
- **明确不做**：
  - 不识别包管理器（Scoop / winget / apt）管理的第三方 FFmpeg；
  - 不提供 Go SDK / 插件 / JSON-RPC / C ABI；
  - 不提供 GUI / TUI、FFmpeg 自构建、私有制品库或后台常驻静默自动更新服务。

---

## 2. 对外契约与文档导航

完整文档索引见 [`docs/README.md`](docs/README.md)。常用入口如下：

| 类别 | 文档 | 说明 |
|---|---|---|
| **新手上手** | [`HOWTO.md`](docs/guides/HOWTO.md) · [`INSTALL.md`](docs/guides/INSTALL.md) | 零基础安装、一键命令、代理镜像与常见问题排查 |
| **使用教程** | [`USAGE.md`](docs/guides/USAGE.md) · [`MIGRATION.md`](docs/guides/MIGRATION.md) | 全流程命令示例、版本迁移与回滚说明 |
| **外部集成** | [`INTEGRATION.md`](docs/guides/INTEGRATION.md) · [`schemas/`](docs/reference/schemas/README.md) | 外部程序（Python / PowerShell）调用规范与 Schema 示例 |
| **冻结契约** | [`CLI_SCHEMA.md`](docs/reference/CLI_SCHEMA.md) · [`ERROR_CODES.md`](docs/reference/ERROR_CODES.md) | CLI JSON v1（23 个命令 / 24 个 `/v1` schema / 退出码 0·1·2·130） |
| **能力规范** | [`CAPABILITIES.md`](docs/reference/CAPABILITIES.md) | 19 项能力入口、可读标志表、原生表格、文档锚点与 `inspect`/`batch` |
| **架构与测试** | [`ARCHITECTURE.md`](docs/development/ARCHITECTURE.md) · [`E2E_TESTING.md`](docs/development/E2E_TESTING.md) · [`adr/`](docs/development/adr/) | 分层架构约束、质量门禁、模块化 E2E 测试与架构决策记录 |
| **版本与发布** | [`CHANGELOG.md`](docs/releases/CHANGELOG.md) · [`release-v1.3.3.md`](docs/releases/stable/1.3/release-v1.3.3.md) · [`1.3 预览演进`](docs/releases/prerelease/1.3/CHANGELOG.md) | 按 `stable/` 与 `prerelease/` 及 `1.0`–`1.3` 分支系列拆分的变更历史与发布说明（便携 `.zip`/`.tar.gz` 内置 `docs/` 与 `man/` 手册，附 Syft SPDX SBOM） |

---

## 3. 技术决策

| 项 | 决策 |
|---|---|
| 语言 / 工具链 | Go only；`go.mod` 声明 `go 1.27.5`，CI 采用 `1.27.x` 最新补丁版本，`CGO_ENABLED=0` + `GOAMD64=v2` / `GOARM64=v8.0` 交叉编译 |
| 目标平台 | Windows 10 1809 / Server 2019+ (`amd64`, `x86-64-v2`) · Linux `amd64` (`x86-64-v2`) & `arm64` (`glibc >= 2.28`) · macOS 14 Sonoma+ Apple Silicon (`darwin/arm64`)；放弃 `i386`、`x86-64-v1` 与 Intel Mac |
| CLI 命名 | `one-more-ffmpeg`（一键命令内置别名 `one-install` / `one-uninstall`；文档中的 `omf` 为用户自定义 alias） |
| 核心依赖 | `urfave/cli/v3`、`vbauerster/mpb/v8`、`go-pretty/v6/table`、`pelletier/go-toml/v2`、`hashicorp/go-retryablehttp`、`quic-go`、`alitto/pond/v2`、`PuerkitoBio/goquery`、`antchfx/htmlquery`、`asticode/go-astisub`、`gabriel-vasile/mimetype`、`ebitengine/purego`、`klauspost/cpuid/v2`、`log/slog` + `tint`、标准库 `encoding/json/v2` |
| 安装来源 | Windows/Linux 默认 `official`（FFmpeg-Builds `daily` 快照与实验性 `stable` `nX.Y`，`win64`/`linux64`/`linuxarm64`）；macOS 默认 `martin-riedl`（`macos-arm64` GPLv3 静态构建，Linux 可选 `--provider martin-riedl --allow-nonfree`）+ 可选自定义 URL（`http`/`https`）；`nonfree` 仅限本地使用 |
| 外部集成 | 仅调用 CLI 可执行文件，由 [`freeze_test.go`](internal/core/contracts/freeze_test.go) 守护契约冻结 |
| 版本规范 | SemVer；schema / 错误码 / 目录布局显式版本化，见 [`VERSIONING.md`](docs/reference/VERSIONING.md) |

---

## 4. 开发与验证命令

需要 Go 1.27（本机配置了 `mise` 时可用 `mise exec -- ...`）：

```bash
go mod tidy && go build ./... && go test ./... && go vet ./...
go run ./cmd/one-more-ffmpeg version --json
go run ./cmd/one-more-ffmpeg detect --json --no-path --no-env --no-common
go run ./cmd/one-more-ffmpeg capabilities --dir C:/Tools/FFmpeg/bin --json --no-cache
```

- **质量门禁与全量 E2E**：`mise run quality`、`mise run e2e-all`
- **Docker 全新环境验证**：`docker compose up --build --abort-on-container-exit --exit-code-from e2e-fresh`
- **四平台交叉编译**：`CGO_ENABLED=0 GOAMD64=v2 GOOS=windows GOARCH=amd64 go build ./cmd/one-more-ffmpeg`（Linux `amd64` 设为 `GOOS=linux`；ARM64 设为 `GOARM64=v8.0 GOARCH=arm64` 并指定 `GOOS=linux` 或 `GOOS=darwin`）

---

## 5. 许可证

`GPL-3.0-only`，详见 [`LICENSE`](LICENSE) 与 [`许可证决策`](docs/development/adr/0003-license.md)。
该许可证仅覆盖 OneMoreFFmpeg 自身源代码与文档，不自动覆盖第三方 FFmpeg 资产；第三方依赖清单见 [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md)。
