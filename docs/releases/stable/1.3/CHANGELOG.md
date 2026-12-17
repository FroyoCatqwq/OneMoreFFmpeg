# OneMoreFFmpeg 1.3.x 正式版更新日志

> 所属通道：`stable` · 分支系列：`1.3.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md) · 1.3.x 预览演进记录：[`prerelease/1.3/CHANGELOG.md`](../../prerelease/1.3/CHANGELOG.md)

## [1.3.0] — 2026-12-17

`v1.3.0` 正式版：合入 `v1.3.0-pre1` 至 `v1.3.0-pre11` 的全部特性并完成审计加固，`hardware` 与 `preflight` 正式转正（移除 `[experimental]` 标记），契约冻结升级至 **23 个一级命令 / 24 个 `/v1` schema**。详见正式发布说明 [`release-v1.3.0.md`](release-v1.3.0.md)。

### Added
- **正式版 `hardware` 命令（`onemoreffmpeg.hardware/v1`）**：零 CGO 采集 CPU/SIMD、内存、核显/独显/虚拟 GPU（含 `confidence`/`evidence`/`source`）、Linux 渲染节点权限与 NVML/CUDA/VAAPI/Vulkan 动态运行时。
- **正式版 `preflight` 命令（`onemoreffmpeg.preflight/v1`）**：基于 10 帧高噪 YUY2 视频与 0.4s 高音音频的短链实测，动态读取 FFmpeg 声明能力，支持分辨率/帧率/像素格式/色彩空间/码率/位图字幕自适应重试、`ffprobe` + 解码回环 + `blackdetect`/`volumedetect`/软硬字幕（SRT/ASS/VTT/mov_text/PGS/`dvdsub`/`dvbsub`）真显画校验、`--verify-play` 无头实播、音频封面图（`attached_pic`）、`--input` 本地与已认证 SMB2/SMB3（含 UNC 与网络质量门禁）、`--status`/`--tag` 双过滤、`verification_stage` 阶段语义以及分级输入内容指纹缓存（`full_sha256`/`sampled_sha256`/`params_only`）。
- **并发 FFmpeg 命令诊断（`capabilities check-args` / `onemoreffmpeg.capability-check-args/v1`）**：静态分析 + 临时目录零副作用短链实测，指出参数/滤镜/封装错误并生成修正建议命令。
- **格式扩展名别名与全能力 `--flags` 引擎**：`capabilities formats --match` / `topic format=<alias>` 支持常见容器/图像/音频/字幕/裸码流别名（模型分离 `container`/`Muxers`/`Demuxers`/`ElementaryStreams`/`Confidence`）并输出 `match_hints[]`；`--flags` 支持逗号 AND、滤镜 I/O 拓扑、像素位深与采样格式/声道属性，严格拒绝空逗号 token 与无标志列类别。
- **高可靠下载、纯 Go 解压提速与 Shell 补全同步**：HTTP/3（QUIC）自动回退、`official` 解析重试与每日构建窗口回退、已装最新托管版自动跳过重装、`.part` 断点续传与 `<512 KiB/s` 低速切镜像、`completion update` 及 `update --apply` 自动刷新已安装的 5-Shell 动态补全。
- **完整 `onemoreffmpeg.config/v1` 配置节与全局管道友好化**：新增 `[output]`、`[network].http3`、`[cache]`、`[capabilities]`、`[preflight]`、`[update]` 配置节及 [`CONFIGURATION.md`](../../../reference/CONFIGURATION.md)；全局 `--compact` 与跨平台只读管道监听优雅适配 `jq`/`head`/`more`/`less`/`rg`/`grep`/`awk`/`cut`/`time`。
- **工程测试体系升级**：引入 `testscript` 全模块脚本测试、隔离 `test/containers`（`testcontainers-go`）、`gotestsum`、独立 `golangci-lint` CI Gate，以及 Python `pytest-mock`/`syrupy`/`pyfakefs`/`pytest-benchmark`/`Faker`/`nox` 与扩展 Robot Framework 套件。

### Changed
- **平台运行基线升级与启动硬门禁**：要求 `x86-64-v2`（`GOAMD64=v2`）、Linux `glibc >= 2.28`（拒绝 musl）与 Windows 10 1809 / Windows Server 2019+，移除 `i386`；不满足基线时启动直接返回 `OMF-E1004`。
- **一级命令按需 `--help` / `--usage`**：修复带值标志吞没帮助/用法参数的问题。
- **发布文档按通道与分支系列拆分**：`docs/releases/` 按 `stable/<X.Y>/` 与 `prerelease/<X.Y>/` 分目录维护各系列 `CHANGELOG.md` 与 `release-*.md`。

### Fixed
- 修复 Windows stdout 管道监听将 `NtQueryInformationFile` 非断管查询失败误判为断管的风险。
- 修复 `preflight` 缓存仅凭文件大小与修改时间做指纹导致同大小同 `mtime` 内容变更误命中旧缓存的风险。
- 修复 `flags_filter` 静默忽略连续/首尾空逗号 token 的校验漏洞。
- 修复 `docs/reference/schemas/README.md` 与冻结契约（23 命令 / 24 `/v1` schema / 29 份样例）的版本漂移并纳入 CI 强门禁。
