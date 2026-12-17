# OneMoreFFmpeg v1.3.1-pre2

> **预览版（Prerelease）** · 发布日期：2026-12-17 · 分支：`master`
> 完整预览版历史：[`prerelease/1.3/CHANGELOG.md`](CHANGELOG.md) · 总索引：[`CHANGELOG.md`](../../CHANGELOG.md)

`v1.3.1-pre2` 在 `v1.3.1-pre1`（`-s` 等隐藏 CLI 参数修复与 `linux/arm64` + `darwin/arm64` 4 平台构建）基础上，正式落地内置 **`martin-riedl`** 上游 FFmpeg 渠道（macOS Apple Silicon 默认、Linux 可选）以及实验性 **上游稳定版解析与每日构建版/稳定版互斥切换**。

---

## 核心变更

### 1. 内置 `martin-riedl` 上游渠道（`https://ffmpeg.martin-riedl.de/`）
- **独立 DOM 解析子包（`internal/feature/provider/martinriedl/parser`）**：引入最新版 `golang.org/x/net/html`（`v0.65.0`）、`github.com/PuerkitoBio/goquery`（`v1.14.0`）与 `github.com/antchfx/htmlquery`（`v1.4.0`），一次构建标准 DOM，结合 CSS 选择器与 XPath 结构化解析上游历史表与详情页，不再依赖脆弱 HTML 正则。
- **平台默认与许可证守卫**：
  - **macOS 14+ Apple Silicon（`macos-arm64`）**：自动作为默认 provider，拉取 GPLv3 可再分发静态包；
  - **Linux（`linux64` / `linuxarm64`）**：可通过 `--provider martin-riedl` 选用；解析器读取 `versions.txt` 检测 `--enable-nonfree --enable-decklink`，未显式传入 `--allow-nonfree` 时以 `OMF-E7001` 拒绝，授权后发出 `OMF-W1006`。
- **307 重定向 + 404 历史页回退**：优先探测 `/redirect/latest/<os>/<arch>/<channel>/ffmpeg.zip`，当上游返回 404（如 `macos/arm64/release`）或用户显式传 `--release-line 9.1` / `n9.0` 时自动回退解析 `/info/history/<os>/<arch>/<channel>`。
- **多压缩包原子下载与合并安装**：向后兼容扩展 `/v1` 契约 `release.companion_assets` 与 `artifact.companion_paths`，支持分别下载、独立校验 `.sha256` 并原子合并提取 `ffmpeg.zip`、`ffprobe.zip` 与可选 `ffplay.zip` 至同一受管 `bin/` 目录。

### 2. 实验性上游稳定版与 `daily` / `stable` 互斥切换
- **`official` 稳定版动态解析**：支持 `--track stable` / `--release-line stable` 自动选取 `FFmpeg-Builds` `latest` 中最高版本的 `n<major>.<minor>` 稳定资产（如 `n9.1`），也支持 `--release-line n9.1` / `n8.1` 精确指定。
- **可切换、不可共存**：
  - `one-install --track stable` / `upgrade --track stable` 会先完成新轨道安装、校验、`current` 切换与环境刷新，再自动清理对立轨道的受管目录；若环境更新失败，回滚期间对立轨道保持完好；
  - 跨轨道禁止使用 `upgrade --save-old` 与 `install --no-current`（返回 `OMF-E7001`）；
  - 不带 `--track` 运行 `upgrade` 自动继承当前已安装轨道与 provider。

---

## 快速体验示例

```bash
# 查看内置渠道（official + martin-riedl）
one-more-ffmpeg provider list --json

# 解析上游最新稳定版（Windows/Linux 走 official n9.1，macOS 走 martin-riedl 9.1）
one-more-ffmpeg resolve --track stable

# 解析 macOS Apple Silicon GPLv3 稳定版（含 ffmpeg/ffprobe/ffplay 三包 SHA-256）
one-more-ffmpeg resolve --provider martin-riedl --target macos-arm64 --track stable

# Linux 选用 martin-riedl（含 nonfree，需显式授权）
one-more-ffmpeg resolve --provider martin-riedl --target linux64 --track stable --allow-nonfree

# 在每日构建版与稳定版之间互斥切换
one-more-ffmpeg one-install --track stable
one-more-ffmpeg upgrade --track daily
```

---

## 构建产物（4 平台）

- `one-more-ffmpeg-v1.3.1-pre2-windows-amd64.exe` / `.zip`
- `one-more-ffmpeg-v1.3.1-pre2-linux-amd64` / `.tar.gz`
- `one-more-ffmpeg-v1.3.1-pre2-linux-arm64` / `.tar.gz`
- `one-more-ffmpeg-v1.3.1-pre2-darwin-arm64` / `.tar.gz`（macOS 14 Sonoma+ Apple Silicon）
- `SHA256SUMS.txt` + Syft SPDX SBOM（`*.spdx.json`）+ GitHub Build Provenance Attestation
