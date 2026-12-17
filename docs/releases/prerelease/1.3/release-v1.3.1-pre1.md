# OneMoreFFmpeg v1.3.1-pre1（Prerelease）

> 通道：**Prerelease（预览版）** · 发布日期：**2026-12-17** · 完整 1.3.x 预览版日志：[`CHANGELOG.md`](CHANGELOG.md)

`v1.3.1-pre1` 是 `v1.3.1` 的第一批预览版，聚焦修复 FFmpeg 8/9 常用 CLI 参数（如 `-s`）未被 `capabilities` 识别的问题，并正式落地 **`linux/arm64`** 与 **`darwin/arm64`（macOS 14 Sonoma+ Apple Silicon）** 平台基线、硬件/SMB 探测、原生 CI 与 4 平台构建产物。

> `martin-riedl.de` 内置渠道（macOS 默认 + Linux 可选）以及实验性上游稳定版解析与 daily/stable 互斥切换将在下一批 **`v1.3.1-pre2`** 合入。

---

## 本版亮点

### 1. 修复 `capabilities inspect / topic / batch / common-args / check-args` 不识别 `-s` 等参数

上游 FFmpeg 8/9 将 `-s`（视频分辨率）等常用 CLI 参数从 `-h long` / `-h full` 列表中隐藏，导致 `one-more-ffmpeg capabilities inspect -- "-c:v libxvid -b:v 512k -bufsize 1024k -s 640x360"` 将 `-s` 判为 `not found`。

- 新增 `internal/feature/capabilities/common_args_builtin.go` 兜底 CLI 参数目录（真实 FFmpeg 输出始终优先，仅在无精确命中时补充），覆盖 `-s`（含 `-s:v`、`WxH` 及 `hd720`/`hd1080`/`uhd2160`/`vga` 等标准缩写校验）、`-i`、`-aq`、`-vq`、`-nostats`、`-nostdin`、`-noaccurate_seek`、`-noautorotate`、`-noautoscale`、`-noloop`、已弃用 `-vsync`（提示改用 `-fps_mode`）以及动态 `-no<bool_flag>` 取反标志；
- 修正 `parser.go` 中 `helpCLIOptionLineRe` 漏掉 `-?` 的问题；
- `capabilities topic -s` 自动归一化为 `common-args=-s`，`batch` 与 `check-args` 全面同步识别与校验。

### 2. 新增 `linux/arm64` 与 `darwin/arm64`（macOS 14 Sonoma+）原生支持与产物

- **macOS 14 Sonoma+ 启动基线硬门禁**：仅支持 Apple Silicon（`darwin/arm64`），拒绝 Intel Mac（`darwin/amd64`）与 macOS `< 14.0`（返回结构化 `OMF-E1004`）；
- **Apple Silicon 硬件画像与 VideoToolbox**：零 CGO 解析 `system_profiler SPDisplaysDataType -json`（回退 `sysctl`）并经 `purego` 探测 `VideoToolbox.framework` 与可选 Vulkan/MoltenVK；`preflight` 同步识别 `*_videotoolbox` 硬件编码器；
- **macOS SMB2/SMB3 检测**：`preflight --input` 通过 `smbutil statshares -a` 校验已挂载共享协议版本与认证状态（严禁 SMB1 与 Guest）；
- **`official` 源支持 `linuxarm64`**：在 Linux ARM64 主机上自动解析 `FFmpeg-Builds` 的 `linuxarm64` 归档；
- **macOS Shell 环境**：数据目录沿用 `~/.local/share/onemoreffmpeg`，`env` 同步管理 `~/.zprofile`（含回滚白名单）；
- **4 平台 GoReleaser 产物 + 原生 ARM64/macOS CI**：`windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64` 全套裸二进制、便携包、SBOM 与 Build Provenance Attestation；`quality-e2e` 接入原生 `ubuntu-24.04-arm` 与 `macos-14` 测试矩阵。

---

## 下载与校验

- **裸二进制**（支持 `one-more-ffmpeg update --prerelease --apply` 自更新）：
  - `one-more-ffmpeg-v1.3.1-pre1-windows-amd64.exe`
  - `one-more-ffmpeg-v1.3.1-pre1-linux-amd64`
  - `one-more-ffmpeg-v1.3.1-pre1-linux-arm64`
  - `one-more-ffmpeg-v1.3.1-pre1-darwin-arm64`
- **便携压缩包**（内置 `USAGE.md`、`HOWTO.md`、`CONFIGURATION.md`、`CHANGELOG.md`、本版 Release Notes、`config.example.toml` 与 `man/one-more-ffmpeg.1`）：
  - `one-more-ffmpeg-v1.3.1-pre1-windows-amd64.zip`
  - `one-more-ffmpeg-v1.3.1-pre1-linux-amd64.tar.gz`
  - `one-more-ffmpeg-v1.3.1-pre1-linux-arm64.tar.gz`
  - `one-more-ffmpeg-v1.3.1-pre1-darwin-arm64.tar.gz`
- **完整性与供应链**：`SHA256SUMS.txt`、Syft SPDX SBOM（`*.spdx.json`）与 GitHub Build Provenance Attestation。

> **macOS Gatekeeper 说明**：macOS 产物采用 Go 默认 ad-hoc 签名。使用 `curl` 或 `one-more-ffmpeg update --prerelease --apply` 下载可直接运行；若经浏览器下载，首次执行前请运行 `xattr -d com.apple.quarantine ./one-more-ffmpeg-v1.3.1-pre1-darwin-arm64`。
