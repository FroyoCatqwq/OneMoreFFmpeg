# 安装 OneMoreFFmpeg

- **当前稳定版**：[`v1.2.14`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/tag/v1.2.14)
- **最新预览版（Prerelease）**：[`v1.3.0-pre10`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/tag/v1.3.0-pre10)（`v1.3.0` 稳定化预览版；包含 AlmaLinux 8 / RHEL 8 基线实测修复、`quic-go` 告警消除、已装最新跳过重装、断点续传与 `<512 KiB/s` 自动切镜像、纯 Go 解压提速与进度展示、完整 TOML 配置参考与 `preflight` 归因修复）

所有产物由 GitHub Actions 从源码以 `CGO_ENABLED=0` + `GOAMD64=v2` 构建，附带 `SHA256SUMS.txt`、Syft SPDX SBOM（`*.spdx.json`）与 GitHub Build Provenance Attestation。

> **运行基线要求（`v1.3.0-pre6+`）**：
> - **CPU**：仅支持 **`x86-64-v2`** 及以上（已放弃 `x86-64-v1` 与 `i386`；未来 ARM 仅规划 `arm64`，暂未提供 ARM 产物）；
> - **Windows**：**Windows 10 1809 / Windows Server 2019（build 17763）及以上**（x64）；
> - **Linux**：**`glibc >= 2.28`**（与上游 FFmpeg 一致，拒绝低于 2.28 或 musl）；
> - 不满足运行基线的主机在启动期直接返回 `OMF-E1004`；详情见 [`系统要求与权限模型`](../reference/SYSTEM_REQUIREMENTS.md)。
>
> 本工具只发布 **Windows / Linux 手动下载产物**（裸二进制 + 便携压缩包），**不提供 Scoop、dnf、RPM 等包管理器安装方式**。

## 产物形式说明

每个 Release 同时提供两类产物：
1. **裸二进制**（`one-more-ffmpeg-v<ver>-windows-amd64.exe` / `one-more-ffmpeg-v<ver>-linux-amd64`）：单文件开箱即用，直接兼容 `one-more-ffmpeg update --apply` 原子自更新；
2. **便携压缩包**（`one-more-ffmpeg-v<ver>-windows-amd64.zip` / `one-more-ffmpeg-v<ver>-linux-amd64.tar.gz`）：自 `v1.3.0-pre7` 起完整打包离线手册与许可证文档：
   - 根目录：`one-more-ffmpeg[.exe]`、`LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`
   - `docs/`：`USAGE.md`、`HOWTO.md`、`CONFIGURATION.md`、`CHANGELOG.md`、`release-v<ver>.md`
   - `man/`：`one-more-ffmpeg.1`（Linux 可安装至 `/usr/local/share/man/man1/` 后通过 `man one-more-ffmpeg` 查看）

## Windows（手动下载）

从 Release 下载裸二进制（或解压 `.zip` 便携包）与 `SHA256SUMS.txt`（下文以稳定版 `v1.2.14` 为例；如需体验最新预览版，替换为 `v1.3.0-pre10` 或先安装后再执行 `one-more-ffmpeg update --prerelease --apply`）：

```powershell
# 校验（详见下方「校验和验证」）
Get-FileHash .\one-more-ffmpeg-v1.2.14-windows-amd64.exe -Algorithm SHA256

# 可直接运行一键安装 FFmpeg 并自动将 ffmpeg 与 one-more-ffmpeg 加入用户 PATH：
.\one-more-ffmpeg-v1.2.14-windows-amd64.exe one-install
# 可选：自动检测当前 Shell（pwsh / powershell）并一键安装动态补全（不支持 cmd）：
.\one-more-ffmpeg-v1.2.14-windows-amd64.exe completion install
# 如需代理或优先走 gh-proxy 加速（直连 HTTPS 默认支持 HTTP/3 自动回退 HTTP/2/1.1；代理时自动绕过 HTTP/3；亦可通过 OMF_DISABLE_HTTP3=1 禁用）：
.\one-more-ffmpeg-v1.2.14-windows-amd64.exe --github-mirror gh-proxy one-install
.\one-more-ffmpeg-v1.2.14-windows-amd64.exe --proxy socks5://127.0.0.1:1080 one-install
```

## Linux（手动下载）

```bash
# 下载裸二进制（如需体验 v1.3.0-pre10 预览版，将版本号替换为 v1.3.0-pre10）
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.14/one-more-ffmpeg-v1.2.14-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.14/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.14-linux-amd64
./one-more-ffmpeg-v1.2.14-linux-amd64 version
# 一键安装 FFmpeg 并配置 bash/zsh/fish shims 与 profile：
./one-more-ffmpeg-v1.2.14-linux-amd64 one-install
# 可选：自动检测当前 Shell（bash / zsh / fish）并一键安装动态补全：
./one-more-ffmpeg-v1.2.14-linux-amd64 completion install
```

如需同时获取离线手册与 man page，可下载 `.tar.gz` 便携压缩包并解压：

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.3.0-pre10/one-more-ffmpeg-v1.3.0-pre10-linux-amd64.tar.gz
tar -xzf one-more-ffmpeg-v1.3.0-pre10-linux-amd64.tar.gz
man ./man/one-more-ffmpeg.1
```

## 校验和验证

每个 Release 提供 `SHA256SUMS.txt`，覆盖 Windows / Linux 裸二进制与 `.zip` / `.tar.gz` 压缩包，并附带 Syft SPDX SBOM（`*.spdx.json`）：

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing        # Linux
# Windows PowerShell:
Get-FileHash .\one-more-ffmpeg-v1.3.0-pre10-windows-amd64.exe -Algorithm SHA256
```

Release 同时附带 Sigstore build provenance attestation，可用 `gh attestation verify` 校验来源。

## 保持更新

`update` 用于检查并自更新 OneMoreFFmpeg CLI 本身（支持 `--proxy` 与 `--github-mirror`；如需升级受管 FFmpeg 二进制，请使用 `one-more-ffmpeg upgrade` / `upgrade --save-old`）：

```bash
one-more-ffmpeg update                    # 仅检查正式版，输出是否有新版本及更新日志/Releases 链接
one-more-ffmpeg update --prerelease       # 同时检查预览版（Prerelease，如 v1.3.0-pre10）与正式版（或 --channel prerelease）
one-more-ffmpeg update --apply            # 下载校验后原子替换自身并自动刷新已安装的 Shell 补全（可与 --prerelease 同用）
one-more-ffmpeg update --recover          # 崩溃中断后的恢复与遗留 .old 清理
```

`--apply` 会校验新版本的 SHA-256 digest 并原子替换，失败自动回滚，并在更新完成后自动刷新已安装的 Shell 自动补全（传 `--no-completion-refresh` 可跳过）；Windows 上旧版本改名为 `.old` 并在下次 `update --apply` 或 `update --recover` 时自动清理（默认 `update` 保持严格只读）。`--json` 下 stdout 只输出 JSON 信封，进度与日志走 stderr。

## 下一步

安装完成后可直接执行 `one-more-ffmpeg one-install`（或按 [`新手上手指南`](HOWTO.md) 分步执行 `resolve` → `download` → `install --apply`），然后开新终端即可直接使用 `ffmpeg` 与 `one-more-ffmpeg`。
