# OneMoreFFmpeg 1.3.x 正式版更新日志

> 所属通道：`stable` · 分支系列：`1.3.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md) · 1.3.x 预览演进记录：[`prerelease/1.3/CHANGELOG.md`](../../prerelease/1.3/CHANGELOG.md)

## [1.3.5] — 2026-12-18

`v1.3.5` 正式版：作为 `v1.4` 破坏性大版本开发前的架构整理与依赖升级基线版，保持 `v1.3.x` 对外 CLI 与 `onemoreffmpeg.*/v1` 契约 100% 向后兼容；同时完成全量依赖更新、大文件模块化拆分、统一查询服务与构建源接口收敛，并引入 Go 1.27 / Python 3.15 面向 v1.4 的契约与测试基础设施。

> **即将到来的 v1.4 升级预告**：下一大版本 `v1.4` 将是一次不兼容旧版的破坏性更新（引入 `omf.*/v2` 数据契约、CBOR/NDJSON 流式协议、Local Server/Client IPC 与 MCP stdio 适配）。届时所有运行在 `1.3.x` 的环境均需重新安装并更新。

### Changed
- **全量依赖与工具链升级**：
  - Go 直接依赖 `github.com/gabriel-vasile/mimetype` 升级至 `v1.4.17`，CI/发版工具 `Syft` 升级至 `v1.58.0`，Python 3.15 测试依赖清单全部抬升至最新已验证版本；
  - 引入并校验 v1.4 核心 Go 依赖（`fxamacker/cbor/v2 v2.10.0`、`modelcontextprotocol/go-sdk v1.9.1`、`expr-lang/expr v1.18.2`）与 Python 3.15 测试/数据分析依赖（`polars`、`numpy`、`cbor2`、`mcp`、`msgspec`、`orjson`、`polyfactory`、`mimesis`、`pytest-randomly`），同步补齐 `THIRD_PARTY_NOTICES.md` 与 `third_party/licenses/` 全部上游许可证文本。
- **架构收敛与大文件拆分（零破坏向后兼容）**：
  - 新增 `internal/app/query.go`（统一只读查询服务 `app.QueryService`），并将 `cli/detect.go`、`cli/hardware.go` 接入统一应用服务边界，为 v1.4 CLI / Local Server / MCP 共享同一入口铺路；
  - 新增 `internal/feature/provider/resolver.go`（统一 `provider.ReleaseSource` 接口与 Go 1.27 `iter.Seq` 注册表 `SourceRegistry`）；
  - 拆分仓库体积最大的三个核心文件：`internal/feature/provider/official/official.go`（拆出 `upstream.go`）、`internal/feature/capabilities/flags_filter.go`（拆出 `flags_filter_media.go`）与 `internal/feature/capabilities/help.go`（拆出 `help_formats.go`）。

### Added
- **v1.4 Data Contract v2 内部契约基础包（`internal/core/contractv2/`）**：基于 Go 1.27 `encoding/json/v2`、`iter.Seq2`、`omitzero` 与 `fxamacker/cbor/v2` / `expr-lang/expr` 实现 `omf.*/v2` 模型、三档投影（`compact`/`standard`/`full`）、四态 `ProbeState` 及四格式（JSON/NDJSON/CBOR/CBOR-Seq）编解码与基准测试。
- **Python 3.15 契约与真随机数据分析测试基础（`test/e2e/contract_v2.py`、`test/e2e/test_contract_v2_unit.py`）**：基于 PEP 695 泛型、`msgspec`、`cbor2`、`polars`、`polyfactory` 与 `secrets` OS 熵源真随机种子完成 v2 契约往返与流分析单测。

## [1.3.4] — 2026-12-18

`v1.3.4` 正式版：基于 `v1.3.3` 全量代码审计，对 Windows 受管别名（`.exe` 硬链接 / `.cmd` 垫片）的路径白名单与文件身份核验进行全面安全加固，补齐非 NTFS 卷回退 `.cmd` 时的显式 `OMF-W1005` 告警提示，并明确自定义 URL 校验边界。

### Fixed
- **Windows 受管别名路径白名单与文件身份二次核验（防越界与防误删）**：
  - 将 `env set` / `env unset` / `env rollback` / `journal rollback` / `update --apply`（`SyncWindowsSelfAlias`）对 `one-more-ffmpeg.exe` 与 `one-more-ffmpeg.cmd` 的操作严格锚定至当前可执行文件所在目录，
    并阻断目标路径或父目录为符号链接/NTFS Junction；
  - 所有删除/覆写操作改为执行前实时核验文件身份（`.exe` 要求 `NumberOfLinks >= 2 && os.SameFile`，`.cmd` 要求受管标记），遇用户独立文件立即以 `OMF-E6007` 中止；
  - 新建硬链接改用非覆写原子 `os.Link`。
- **非 NTFS 卷回退 `.cmd` 显式告警与操作摘要修正**：
  - 当 FAT32/exFAT 等不支持硬链接的卷回退生成 `one-more-ffmpeg.cmd` 时，将操作摘要更新为 `shim ... (non-NTFS .cmd fallback)`，
    并通过 `onemoreffmpeg.env-set/v1` 可选字段 `warnings`（`omitempty`）与人类输出发出 `OMF-W1005` 告警，
    提示 PowerShell 用户改用逗号分隔写法 `[-bufsize,-crf]` 规避 `cmd.exe` 管道符解析问题；
  - 同步修复 `envPlan` 指针传递以确保执行期警告准确回传。
- **自定义 URL 安全边界文档澄清**：在 `docs/reference/CUSTOM_URL_SPEC.md` 明确同源 `checksum.sha256` 仅保证完整性而非发布者认证，并标注多租户服务封装时的 SSRF 入口校验责任。

## [1.3.3] — 2026-12-18

`v1.3.3` 正式版：修复 Windows 环境下间接显示驱动（IDDCX）导致的显卡重复识别与误识别，
以及 Windows PowerShell 5.1 / PowerShell 7 通过受管 `.cmd` 垫片调用含 `|` 参数（如 `"common-args:[-bufsize|-crf]"`）时被 `cmd.exe` 截断报错的问题。

### Fixed
- **修复显卡误识别与重复识别（Windows WDDM `D3DKMT` + 跨平台物理总线去重）**：
  - 在 Windows 探测链路中零 CGO 调用 `gdi32.dll` 的 `D3DKMTOpenAdapterFromLuid` / `D3DKMTQueryAdapterInfo`（`KMTQAITYPE_ADAPTERTYPE` 与 `KMTQAITYPE_ADAPTERADDRESS`），
    准确将 IDDCX 间接显示镜像（如 GameViewer/Parsec/Sunshine/远程虚拟显示器）与纯显示适配器识别为 `virtual`（`wddm_indirect_display` / `wddm_display_only`，清零虚假显存并在 `--include-virtual` 中标注 `(indirect display)`），
    默认模式及 `--no-runtime-probe` 均不再重复上报物理显卡；
  - 直接采信 WDDM `HybridDiscrete`/`HybridIntegrated` 与真实 PCI BDF 地址（`pci:0000:BB:DD.F`）；
  - 修复 `mergeGPUsWithNVML` 跳过虚拟适配器，升级 `deduplicateGPUs` 按物理 PCI/LUID 去重同时保留真实多独显与 macOS `spdisplays_pci`；
  - 扩充虚拟适配器与新一代 AMD 核显识别关键字。
- **修复 PowerShell 5.1 / PowerShell 7 传参含 `|` 被 `.cmd` 垫片拆成管道报错**：
  - Windows `env set` / `one-install` 在 NTFS 卷上改为为带版本后缀的二进制创建原子原生硬链接 `one-more-ffmpeg.exe`（零磁盘开销、免管理员权限、不受 PowerShell `ExecutionPolicy` 限制且完全绕过 `cmd.exe`），
    自动清理旧版受管 `one-more-ffmpeg.cmd`，完整支持 `env unset`、`env rollback` 与 `update --apply` 自更新同步，
    并在 FAT32/exFAT 等不支持硬链接的卷上优雅回退 `.cmd`；
  - 同时扩展 `capabilities common-args` / `batch` 方括号列表兼容逗号分隔（如 `[-bufsize,-crf]`）。

## [1.3.2] — 2026-12-17

`v1.3.2` 正式版：修复 `v1.3.1` 实测中发现的两个高优先级边界问题——`one-install` / `install` 未在下载前拦截与当前受管安装对立的 `daily`/`stable` 轨道，
以及 `install` / `one-install` / `upgrade` 允许指定异构宿主机 `--target` 并开始下载跨平台构建（例如在 Linux x64 上下载 `macos-arm64`）。

### Fixed
- **`daily` 与 `stable` 互斥前移至下载前硬拦截**：
  - `one-install` 与 `install` 在发现已安装对立轨道时立即返回 `OMF-E7001`（零网络请求、零下载），引导改用 `upgrade --track <daily|stable>` 或先执行 `one-uninstall`；
  - `upgrade --track` 在开始下载前向 `stderr` 输出明确的轨道切换与旧版本删除提示，并修正 `--dry-run` 跨轨道预览文案及补齐 `--min-speed`/`Stage` 回调透传。
- **宿主机平台 `--target` 与内置 provider 硬校验**：
  - `install`、`one-install` 与 `upgrade` 强制校验 `--target` 及离线 `--release` JSON 的 `target` 必须匹配当前宿主机平台（`win64` / `linux64` / `linuxarm64` / `macos-arm64`），
    同时校验内置 provider 兼容性，不匹配时在任何网络请求前直接返回 `OMF-E3003`；
  - `resolve` 与 `download` 保留跨平台 `--target` 用于离线拉取；
  - 同步将 `install`/`one-install`/`upgrade` 的 `--target` 与 `--provider` 动态补全收窄至当前宿主机可用项。

## [1.3.1] — 2026-12-17

`v1.3.1` 正式版：修复 `capabilities` 全家桶对 `-s` 等上游隐藏 CLI 参数的识别缺陷，
正式发布 **`linux/arm64` 与 macOS 14 Sonoma+ Apple Silicon（`darwin/arm64`）** 4 平台构建、原生 CI 与自更新支持，
内置 **[Martin Riedl](https://ffmpeg.martin-riedl.de/)** 渠道（基于 `x/net/html` + `goquery` + `htmlquery` 独立 DOM 解析子包与多压缩包合并安装），
并新增实验性 **上游稳定版解析与 `daily`/`stable` 互斥切换**。

### Fixed
- **修复 `capabilities inspect` / `topic` / `batch` / `common-args` / `check-args` 无法识别 `-s` 及其他被 FFmpeg 8/9 `-h long` 省略的常用 CLI 参数**：
  - 新增 `common_args_builtin.go` 兜底目录（绝不覆盖真实 FFmpeg 输出），
    支持 `-s`（含 `WxH` 与 `hd720`/`hd1080`/`uhd2160` 等尺寸校验）、`-i`、`-aq`、`-vq`、`-nostats`、`-nostdin`、`-noaccurate_seek`、`-noautorotate`、`-noautoscale`、`-noloop`、已弃用 `-vsync`（提示 `-fps_mode`）及动态 `-no<bool_flag>`；
  - `topic -s` 自动归一化为 `common-args=-s`。
- **修复 ARM64 / macOS 自更新与自定义 provider 目标平台限制**：
  - `selfupdate` 扩展支持 `linux/arm64` 与 `darwin/arm64` 裸二进制原子更新；
  - `provider.DefaultTarget()`、`NormalizeRequest()` 与目录模式 `targetOS`/`targetArch` 补齐 `linuxarm64` 与 `macos-arm64`。

### Added
- **`linux/arm64` 与 macOS 14 Sonoma+ Apple Silicon（`darwin/arm64`）全栈支持**：macOS 14.0+ 启动期基线硬门禁（拒绝 Intel Mac 与 macOS < 14.0）、Apple Silicon GPU / `VideoToolbox.framework` 动态探测与 `*_videotoolbox` 预检识别、macOS `smbutil statshares` SMB2/3 共享校验、`~/.zprofile` 管理、`official` 渠道启用 `linuxarm64`，
  以及 4 平台 GoReleaser 产物与 GitHub Actions 原生 `ubuntu-24.04-arm` / `macos-15` E2E。
- **内置 `martin-riedl` 上游 FFmpeg 渠道与独立 DOM 解析子包**：
  - 引入最新版 `golang.org/x/net v0.65.0`、`github.com/PuerkitoBio/goquery v1.14.0` 与 `github.com/antchfx/htmlquery v1.4.0`（已同步 `third_party/licenses/` 与 `THIRD_PARTY_NOTICES.md`）；
  - macOS 默认 GPLv3 可再分发、Linux 可选（通过 `versions.txt` 自动检测 `--enable-nonfree` 并强制 `--allow-nonfree` + `OMF-W1006`）；
  - 支持 307 重定向与 404 自动回退 `/info/history/...` DOM 解析；
  - 向后兼容扩展 `/v1` `companion_assets` / `companion_paths`，实现 `ffmpeg.zip` + `ffprobe.zip` + 可选 `ffplay.zip` 独立 SHA-256 校验与合并提取安装。
- **实验性上游稳定版解析与 `daily` / `stable` 互斥切换**：
  - `official` 新增 `StableAssetTemplate` 与最高 `n<major>.<minor>` 动态发现（`--track stable` / `--release-line stable|n9.1|n8.1`）；
  - 每日构建版与稳定版可互相切换但**不可共存**（先验证安装新轨道并切 `current` / 刷新环境，再自动清理对立轨道；跨轨道禁止 `--save-old` 与 `--no-current`）；
  - `upgrade` 默认继承当前轨道与 provider；同步 5-Shell 动态补全。

## [1.3.0] — 2026-12-17

`v1.3.0` 正式版：合入 `v1.3.0-pre1` 至 `v1.3.0-pre11` 的全部特性并完成审计加固，`hardware` 与 `preflight` 正式转正（移除 `[experimental]` 标记），契约冻结升级至 **23 个一级命令 / 24 个 `/v1` schema**。

### Added
- **正式版 `hardware` 命令（`onemoreffmpeg.hardware/v1`）**：零 CGO 采集 CPU/SIMD、内存、核显/独显/虚拟 GPU（含 `confidence`/`evidence`/`source`）、Linux 渲染节点权限与 NVML/CUDA/VAAPI/Vulkan 动态运行时。
- **正式版 `preflight` 命令（`onemoreffmpeg.preflight/v1`）**：基于 10 帧高噪 YUY2 视频与 0.4s 高音音频的短链实测，动态读取 FFmpeg 声明能力，
  支持分辨率/帧率/像素格式/色彩空间/码率/位图字幕自适应重试、`ffprobe` + 解码回环 + `blackdetect`/`volumedetect`/软硬字幕（SRT/ASS/VTT/mov_text/PGS/`dvdsub`/`dvbsub`）真显画校验、`--verify-play` 无头实播、音频封面图（`attached_pic`）、`--input` 本地与已认证 SMB2/SMB3（含 UNC 与网络质量门禁）、`--status`/`--tag` 双过滤、`verification_stage` 阶段语义以及分级输入内容指纹缓存（`full_sha256`/`sampled_sha256`/`params_only`）。
- **并发 FFmpeg 命令诊断（`capabilities check-args` / `onemoreffmpeg.capability-check-args/v1`）**：静态分析 + 临时目录零副作用短链实测，指出参数/滤镜/封装错误并生成修正建议命令。
- **格式扩展名别名与全能力 `--flags` 引擎**：
  - `capabilities formats --match` / `topic format=<alias>` 支持常见容器/图像/音频/字幕/裸码流别名（模型分离 `container`/`Muxers`/`Demuxers`/`ElementaryStreams`/`Confidence`）并输出 `match_hints[]`；
  - `--flags` 支持逗号 AND、滤镜 I/O 拓扑、像素位深与采样格式/声道属性，严格拒绝空逗号 token 与无标志列类别。
- **高可靠下载、纯 Go 解压提速与 Shell 补全同步**：HTTP/3（QUIC）自动回退、`official` 解析重试与每日构建窗口回退、已装最新托管版自动跳过重装、
  `.part` 断点续传与 `<512 KiB/s` 低速切镜像、`completion update` 及 `update --apply` 自动刷新已安装的 5-Shell 动态补全。
- **完整 `onemoreffmpeg.config/v1` 配置节与全局管道友好化**：
  - 新增 `[output]`、`[network].http3`、`[cache]`、`[capabilities]`、`[preflight]`、`[update]` 配置节及 [`CONFIGURATION.md`](../../../reference/CONFIGURATION.md)；
  - 全局 `--compact` 与跨平台只读管道监听优雅适配 `jq`/`head`/`more`/`less`/`rg`/`grep`/`awk`/`cut`/`time`。
- **工程测试体系升级**：引入 `testscript` 全模块脚本测试、隔离 `test/containers`（`testcontainers-go`）、`gotestsum`、独立 `golangci-lint` CI Gate，
  以及 Python `pytest-mock`/`syrupy`/`pyfakefs`/`pytest-benchmark`/`Faker`/`nox` 与扩展 Robot Framework 套件。

### Changed
- **平台运行基线升级与启动硬门禁**：
  - 要求 `x86-64-v2`（`GOAMD64=v2`）、Linux `glibc >= 2.28`（拒绝 musl）与 Windows 10 1809 / Windows Server 2019+，移除 `i386`；
  - 不满足基线时启动直接返回 `OMF-E1004`。
- **一级命令按需 `--help` / `--usage`**：修复带值标志吞没帮助/用法参数的问题。
- **发布文档按通道与分支系列拆分**：`docs/releases/` 按 `stable/<X.Y>/` 与 `prerelease/<X.Y>/` 分目录维护各系列 `CHANGELOG.md`。

### Fixed
- 修复 Windows stdout 管道监听将 `NtQueryInformationFile` 非断管查询失败误判为断管的风险。
- 修复 `preflight` 缓存仅凭文件大小与修改时间做指纹导致同大小同 `mtime` 内容变更误命中旧缓存的风险。
- 修复 `flags_filter` 静默忽略连续/首尾空逗号 token 的校验漏洞。
- 修复 `docs/reference/schemas/README.md` 与冻结契约（23 命令 / 24 `/v1` schema / 29 份样例）的版本漂移并纳入 CI 强门禁。
