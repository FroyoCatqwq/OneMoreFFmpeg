# OneMoreFFmpeg v1.3.2 正式版发布说明

> **发布日期**：2026-12-17 · **通道**：正式版（Stable） · **分支**：`stable`（系列 `1.3.x`）
> **前置稳定版**：[`v1.3.1`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/tag/v1.3.1) · **完整对比**：[`v1.3.1...v1.3.2`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/compare/v1.3.1...v1.3.2)

`v1.3.2` 是一次针对 `v1.3.1` 真实主机（AlmaLinux / RHEL 8 基线）实测反馈的快速修复版本，彻底补齐 **`daily` / `stable` 轨道下载前互斥硬拦截** 与 **`install` / `one-install` / `upgrade` 宿主机平台 `--target` 与内置 provider 硬校验**，避免误下载对立轨道或跨平台归档。

---

## 核心修复

### 1. `daily` 与 `stable` 互斥规则前移至下载前硬拦截
- **`one-install` / `install` 发现已安装对立轨道时直接拒绝（`OMF-E7001`，零网络请求、零下载）**：
  - 例如本机已安装 `daily` 轨道时执行 `one-more-ffmpeg one-install --track stable` 或 `install --track stable`（无论在线解析还是离线 `--release`，无论 `--dry-run` 还是 `--apply`），立即返回 `OMF-E7001` 并提示改用 `one-more-ffmpeg upgrade --track stable` 切换轨道或先执行 `one-more-ffmpeg one-uninstall`；反向（已装 `stable` 再 `one-install --track daily`）同样立即拦截；
- **`upgrade --track <daily|stable>` 作为专用切换入口并增加下载前明确提示**：
  - 跨轨道切换前在 `stderr` 明确输出 `switching track: <old> -> <new> (mutually exclusive; existing <old> installation <id> will be removed after verification)`，再开始下载、校验、安装、切 `current` 与自动清理旧轨道；
  - 跨轨道切换继续拒绝 `--save-old`（`OMF-E7001`），并修正 `--dry-run` 预览在跨轨道场景下误提示 `pass --save-old to keep` 的文案；同时补齐 `upgrade` 下载阶段透传 `--min-speed` 与阶段提示回调。

### 2. `install` / `one-install` / `upgrade` 严格限制当前宿主机平台 `--target` 与内置 provider
- **宿主机架构硬校验（`OMF-E3003`，下载前零网络拦截）**：
  - `install`、`one-install` 与 `upgrade` 强制校验 `--target` 及离线 `--release` JSON 中的 `target` 必须与当前宿主机 OS/架构一致（`windows/amd64` → `win64`、`linux/amd64` → `linux64`、`linux/arm64` → `linuxarm64`、`darwin/arm64` → `macos-arm64`）；
  - 在 Linux x64 主机上执行 `one-more-ffmpeg one-install --provider martin-riedl --target macos-arm64 --allow-nonfree` 等跨平台安装命令，立即返回 `OMF-E3003`（提示跨平台拉取请使用 `resolve` 或 `download`），绝不再开始下载异构平台压缩包；
  - 同时校验内置 provider 与当前宿主机的兼容性（例如 Windows 上安装直接拒绝 `--provider martin-riedl`，macOS 上安装直接拒绝 `--provider official`）；
- **`resolve` 与 `download` 完整保留跨平台 `--target` 能力**：方便在任一机器上解析与下载离线归档供其他平台使用；
- **动态 Shell 补全按命令作用域精准收窄**：`one-install` / `install` / `upgrade` 的 `--target` 与 `--provider` 补全仅提示当前宿主机可用项；`resolve` / `download` 保持全平台补全。

---

## 快速验证示例

```bash
# 已安装 daily 时，one-install --track stable 在下载前立即拦截（OMF-E7001）
one-more-ffmpeg one-install --track stable

# 使用 upgrade --track stable 安全切换（下载前明确提示，校验完成后自动清理 daily）
one-more-ffmpeg upgrade --track stable --dry-run
one-more-ffmpeg upgrade --track stable

# 在 Linux x64 主机尝试安装 macos-arm64 构建立即被拦截（OMF-E3003）
one-more-ffmpeg one-install --track stable --provider martin-riedl --target macos-arm64 --allow-nonfree

# 跨平台解析与离线下载仍通过 resolve / download 完整支持
one-more-ffmpeg resolve --provider martin-riedl --target macos-arm64 --track stable
one-more-ffmpeg download --provider martin-riedl --target macos-arm64 --track stable
```

---

## 下载、校验与升级

- **从 `v1.3.1` 升级**：运行 `one-more-ffmpeg update --apply`（支持 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`，替换后自动刷新已安装的 5-Shell 动态补全），或从下方 Assets 下载对应平台裸二进制 / 便携压缩包并校验 `SHA256SUMS.txt`；
- **便携压缩包内容**：4 平台 `.zip` / `.tar.gz` 均内置 `LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`、`docs/{USAGE,HOWTO,CONFIGURATION,CHANGELOG,release-v1.3.2}.md` 与 `man/one-more-ffmpeg.1`，附带 Syft SPDX SBOM（`*.spdx.json`）及 GitHub Build Provenance 证明。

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
