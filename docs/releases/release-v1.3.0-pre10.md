# OneMoreFFmpeg v1.3.0-pre10（Prerelease）

发布日期：2026-12-17  
分支：`feat/v1.3`（第十批 `v1.3.0` 预览版，稳定化与诊断增强阶段）

> **说明**：本版本为 `v1.3.0` 稳定化阶段预览版（Prerelease），在全新安装的 **AlmaLinux 8.10（RHEL 8 基线、`glibc 2.28`、`x86-64-v2`、`net.core.rmem_max=208 kiB`）** 环境中完成端到端实测，重点修复 `quic-go` 告警、`official` 上游偶发解析失败、重复重装、弱网/国内下载可靠性、纯 Go 解压安装性能与进度展示，以及 Linux 无 GPU 场景下的 `preflight` 归因问题。

---

## 核心修复与改进

### 1. 消除 Linux 下 `quic-go` UDP 接收缓冲区告警
- 在 `internal/infra/netpolicy/http3.go` 默认设置 `QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING=true`（仅当用户未在环境中显式设置时生效），彻底消除 RHEL 8 / AlmaLinux 8 等默认 `net.core.rmem_max=208 kiB` 主机上的 `failed to sufficiently increase receive buffer size` 刷屏输出。
- 跳过已知不提供 HTTP/3 的 `api.github.com` / `github.com` / `uploads.github.com`，避免每次 `resolve` / `one-install` / `update` 白白等待 UDP 握手超时。

### 2. 已安装最新托管版 FFmpeg 自动跳过重装
- `one-install` / `install`（未传 `--force` 与 `--artifact` 时）在下载前先检查本地托管目录是否已存在匹配最新 `AssetSHA256` 且 `ffmpeg`/`ffprobe` 验证健康的安装；若已是最新且 `PATH`/shim 已就绪，**零下载、零解压、零重复写环境**，1~2 秒内返回 `already installed`（JSON 契约 `onemoreffmpeg.install/v1` 向后兼容新增可选字段 `already_installed`；传入 `--force` 仍强制重装）。
- 若 `PATH` 仅检测到系统非托管 `ffmpeg`（如 `dnf`/`apt` 安装），发出非致命提示并正常安装 OneMoreFFmpeg 托管最新版本。

### 3. 下载可靠性增强（断点续传、`<512 KiB/s` 自动切镜像、国内网络适配）
- **中断与不完整流断点续传**：采用确定性 `.part` + `.part.meta`；用户 `Ctrl+C` 中断、网络断流或流不完整（`EOF < Content-Length`）时自动保留 `.part`，下次执行或自动重试时通过 HTTP `Range`（`206 Partial Content`）继续下载（支持跨镜像续传），完成后严格校验整文件 SHA-256（校验不匹配自动清除损坏 `.part` 并切源重试）。
- **低速切源与卡死保护**：默认持续速率 `< 512 KiB/s`（可由 `--min-speed <KiB/s>` 或 `config.toml` `[download].min_speed_kib` 调整，`0` 关闭）且仍有候选镜像时自动保留 `.part` 切换下一镜像并续传；全部候选源均低速时给出慢速告警并继续完成；新增 20s 零字节空闲看门狗避免连接永久挂起。
- **国内用户加速**：`auto` 模式直连 GitHub 缩短首包/握手探测超时（10s），结合低速自动切源更快回退至 `gh-proxy` / 自定义镜像。

### 4. 修复 `one-install` 偶发 `upstream release not found` / `cannot be fetched`
- `official.Resolver` 接入 `hashicorp/go-retryablehttp` 幂等重试（默认 3 次）并自动读取环境变量 `GITHUB_TOKEN` / `GH_TOKEN` 提升 GitHub API 速率上限。
- 当每日上游重建窗口 `releases/tags/latest` 瞬时返回 404 或目标平台资产尚未上传完成时，自动回退 `GetLatestRelease` / `ListReleases` 选取最近完整发布（仍强制要求合法 `sha256:` 摘要）。

### 5. 纯 Go 解压与安装提速 + 分阶段进度展示
- **纯 Go 解压优化（零外部 `xz` 依赖）**：`tar.xz`/`tar.gz`/`tar.zst` 全面接入 512 KiB `bufio.Reader` 与 512 KiB `io.CopyBuffer`，`.tar.gz` 切换至 `klauspost/compress/gzip`，`.zip` 注册 `klauspost/compress/flate` 并启用有界并发解压；继续完整保留路径防越权、符号链接拒绝、`os.Root` 隔离与解压炸弹比率上限。
- **消除安装冗余磁盘 I/O**：单遍 `copyAndHashFile` 合并私有归档拷贝与 SHA-256 校验、同文件系统 `os.Rename` O(1) 移入三件套、并发计算三件套 SHA-256 与并发执行 `ffmpeg`/`ffprobe` 验证。
- **完整安装进度**：非 `--json`/`--quiet` 模式下完整展示 下载进度条 → `verifying archive ...` → `extracting ...` 进度条 → `validating ffmpeg binaries...`。

### 6. `preflight` / `hardware` / `capabilities` 基线环境审计修复
- 修复 Linux 无 NVIDIA 驱动时 FFmpeg 输出 `Cannot load libcuda.so.1` + `Operation not permitted`（`AVERROR(EPERM)`）被误归因为 `permission_denied` 的问题，现准确归因为 `missing_runtime`（附 `libcuda.so.1` 提示）。
- 修复 `*_v4l2m2m` 在无 V4L2 M2M 设备的 Linux 服务器/虚拟机上被归因为 `unknown_error` 的问题，现准确归因为 `no_device`。

---

## 升级方式

```bash
# 从旧版预览版自更新至 v1.3.0-pre10
one-more-ffmpeg update --prerelease --apply

# 验证基线环境与预检
one-more-ffmpeg one-install
one-more-ffmpeg hardware
one-more-ffmpeg preflight --scope hardware --no-cache
```

## 校验与产物

- 所有发布产物（`windows/amd64`、`linux/amd64`，`GOAMD64=v2`）均附带 `SHA256SUMS.txt`、SPDX 2.3 SBOM（`*.spdx.json`）与 GitHub Build Provenance Attestation。
- 便携压缩包（`.zip` / `.tar.gz`）内置可执行文件、`LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`、`docs/`（含 `USAGE.md`、`HOWTO.md`、`CONFIGURATION.md`、`CHANGELOG.md`、`release-v1.3.0-pre10.md`）与 `man/one-more-ffmpeg.1`。
