# OneMoreFFmpeg v1.3.1 正式版发布说明

> **发布日期**：2026-12-17 · **通道**：正式版（Stable） · **分支**：`stable`（系列 `1.3.x`）
> **前置稳定版**：[`v1.3.0`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/tag/v1.3.0) · **完整对比**：[`v1.3.0...v1.3.1`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/compare/v1.3.0...v1.3.1)

`v1.3.1` 正式版合入 `v1.3.1-pre1` 与 `v1.3.1-pre2` 的全部改进并通过 Windows x64、Linux x64、Linux ARM64 与 macOS Apple Silicon 四平台原生 CI 及真实上游实测，重点修复 FFmpeg `-s` 等隐藏 CLI 参数识别问题，正式发布 **`linux/arm64` 与 macOS 14 Sonoma+ Apple Silicon（`darwin/arm64`）** 4 平台构建与自更新支持，内置 **[Martin Riedl](https://ffmpeg.martin-riedl.de/)** 上游渠道，并新增实验性 **上游稳定版解析与 `daily`/`stable` 互斥切换**。

---

## 核心变更

### 1. 修复 `capabilities` 全家桶无法识别 `-s` 及其他隐藏 CLI 参数
- 修复 `capabilities inspect`、`topic`、`batch`、`common-args` 与 `check-args` 无法识别 `-s`（例如 `"-c:v libxvid -b:v 512k -bufsize 1024k -s 640x360"`）等被上游 FFmpeg 8/9 `-h long` 省略的常用参数；
- 新增 `internal/feature/capabilities/common_args_builtin.go` 兜底 CLI 参数目录（仅在当前 FFmpeg `-h long`/`-h full` 无精确命中时生效，绝不覆盖真实 FFmpeg 输出），覆盖 `-s`（含 `-s:v`、`WxH` 及 `hd720`/`hd1080`/`uhd2160`/`vga`/`cif`/`qcif` 分辨率校验与说明）、`-i`、`-aq`、`-vq`、`-nostats`、`-nostdin`、`-noaccurate_seek`、`-noautorotate`、`-noautoscale`、`-noloop`、已弃用的 `-vsync`（提示改用 `-fps_mode`）以及动态 `-no<bool_flag>` 取反标志；
- `capabilities topic -s` 自动归一化为 `common-args=-s`，`check-args` 增加 `-s` 尺寸合法性校验与 `-vsync` 弃用告警。

### 2. 正式支持 `linux/arm64` 与 macOS 14 Sonoma+ Apple Silicon（`darwin/arm64`）
- **4 平台发布与原子自更新**：GoReleaser、`release.yml` 与 `one-more-ffmpeg update` 全面覆盖 `windows/amd64`（`x86-64-v2`）、`linux/amd64`（`x86-64-v2`）、`linux/arm64`（`v8.0`）与 `darwin/arm64`（`v8.0`，仅限 Apple Silicon，不支持 Intel Mac）；
- **macOS 14 Sonoma+ 启动基线硬门禁**：通过 `kern.osproductversion` / `sw_vers` 强制校验 macOS `>= 14.0`，低于 14.0 或 Intel Mac 返回 `OMF-E1004`；
- **Apple Silicon 硬件画像与 VideoToolbox 后端**：`hardware` 解析 `system_profiler SPDisplaysDataType -json` 并通过 `purego` 动态探测 `VideoToolbox.framework` 与可选 Vulkan，`preflight` 自动识别 `*_videotoolbox` 编码器；
- **macOS SMB2/SMB3 检测与环境集成**：通过 `smbutil statshares -a` 校验已挂载 SMB 共享版本与认证状态；`env` 同步管理 `~/.zprofile`，数据目录统一沿用 `~/.local/share/onemoreffmpeg`；
- **`official` 渠道启用 `linuxarm64`**：在 Linux ARM64 主机上自动解析 `FFmpeg-Builds` 的 `linuxarm64` 资产。

### 3. 内置 `martin-riedl` 上游渠道（`https://ffmpeg.martin-riedl.de/`）
- 新建专用 HTML/DOM 解析子包 `internal/feature/provider/martinriedl/parser`，引入最新版 `golang.org/x/net/html`（`v0.65.0`）、`github.com/PuerkitoBio/goquery`（`v1.14.0`）与 `github.com/antchfx/htmlquery`（`v1.4.0`），基于统一 DOM 树结合 CSS 选择器与 XPath 结构化解析上游历史页与详情页；
- **平台默认与许可证守卫**：
  - `macos-arm64` 自动作为 macOS 默认 provider，拉取 **GPLv3 可再分发** 静态包；
  - `linux64` / `linuxarm64` 可通过 `--provider martin-riedl` 选用；解析器读取 `versions.txt` 检测 `--enable-nonfree --enable-decklink`，未显式传入 `--allow-nonfree` 时返回 `OMF-E7001`，授权后附带 `OMF-W1006`；
- **307 重定向 + 404 历史页回退**：优先探测 `/redirect/latest/<os>/<arch>/<channel>/ffmpeg.zip`，遇 404 或显式指定版本号（如 `9.1` / `n9.0`）时自动回退 `/info/history/...` DOM 解析；
- **多压缩包原子下载与合并安装**：向后兼容扩展 `/v1` 可选字段 `release.companion_assets` 与 `artifact.companion_paths`，支持分别下载、独立校验 `.sha256` 并原子合并提取 `ffmpeg.zip`、`ffprobe.zip` 与可选 `ffplay.zip` 至同一受管 `bin/` 目录。

### 4. 实验性上游稳定版解析与 `daily` / `stable` 互斥切换
- **`official` 稳定版动态发现**：支持 `--track stable` / `--release-line stable` 自动选取 `FFmpeg-Builds` `latest` 中最高版本的 `n<major>.<minor>` 稳定资产（如 `n9.1`），也支持 `--release-line n9.1` / `n8.1` 精确锁定；
- **可切换、不可共存**：
  - `one-install --track stable` / `upgrade --track stable` 先完成新轨道下载、校验、安装、`current` 切换与环境刷新，确认成功后再自动清理对立轨道目录（写入可选 `/v1` 字段 `channel`、`removed_opposing_tracks`、`previous_channel`、`new_channel`、`track_switched`）；
  - 跨轨道切换禁止 `upgrade --save-old` 与 `install --no-current`（返回 `OMF-E7001`）；不带 `--track` 运行 `upgrade` 自动继承当前轨道与 provider。

---

## 快速体验

```bash
# 验证 -s 参数解析与命令诊断
one-more-ffmpeg capabilities inspect -- "-c:v libxvid -b:v 512k -bufsize 1024k -s 640x360"
one-more-ffmpeg capabilities check-args -- "-c:v libxvid -b:v 512k -bufsize 1024k -s 640x360"

# 查看内置渠道（official + martin-riedl）
one-more-ffmpeg provider list --json

# 解析并安装上游最新稳定版（与 daily 互斥，切换时自动清理旧轨道）
one-more-ffmpeg one-install --track stable
one-more-ffmpeg upgrade --track daily

# macOS Apple Silicon 默认自动走 martin-riedl（GPLv3）；Linux 选用 martin-riedl 需显式传 --allow-nonfree
one-more-ffmpeg resolve --provider martin-riedl --target macos-arm64 --track stable
one-more-ffmpeg resolve --provider martin-riedl --target linux64 --track stable --allow-nonfree
```

---

## 下载、校验与升级

- **从 `v1.3.0` 升级**：运行 `one-more-ffmpeg update --apply`（支持 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`，替换后自动刷新已安装的 5-Shell 动态补全），或从下方 Assets 下载对应平台裸二进制 / 便携压缩包并校验 `SHA256SUMS.txt`；
- **macOS Gatekeeper 说明**：macOS 产物采用 Go 默认 ad-hoc Mach-O 签名；通过 `curl` 或 `update --apply` 下载后可直接运行，若通过浏览器下载请在首次运行前执行 `xattr -d com.apple.quarantine ./one-more-ffmpeg-v1.3.1-darwin-arm64`；
- **便携压缩包内容**：4 平台 `.zip` / `.tar.gz` 均内置 `LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`、`docs/{USAGE,HOWTO,CONFIGURATION,CHANGELOG,release-v1.3.1}.md` 与 `man/one-more-ffmpeg.1`，附带 Syft SPDX SBOM（`*.spdx.json`）及 GitHub Build Provenance 证明。

---

## 文档与变更日志链接

- 📘 安装指南：[`docs/guides/INSTALL.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/INSTALL.md)
- 🚀 新手上手指南：[`docs/guides/HOWTO.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/HOWTO.md)
- 📖 完整使用教程：[`docs/guides/USAGE.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/USAGE.md)
- 🔌 上游渠道与轨道规则：[`docs/reference/PROVIDERS.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/reference/PROVIDERS.md)
- 🖥️ 系统要求与平台基线：[`docs/reference/SYSTEM_REQUIREMENTS.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/reference/SYSTEM_REQUIREMENTS.md)
- 📋 1.3.x 正式版变更日志：[`docs/releases/stable/1.3/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/stable/1.3/CHANGELOG.md)
- 🧪 1.3.x 预览版演进记录：[`docs/releases/prerelease/1.3/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/prerelease/1.3/CHANGELOG.md)
- 🗂️ 全版本总索引：[`docs/releases/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/CHANGELOG.md)
