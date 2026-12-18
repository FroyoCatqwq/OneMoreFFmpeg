# 安装 OneMoreFFmpeg

> **文档定位**：下载、校验与自更新快速入口 · **当前稳定版**：[`v1.3.4`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/tag/v1.3.4) · **全部版本与变更**：[`CHANGELOG.md`](../releases/CHANGELOG.md) / [GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases)

所有产物由 GitHub Actions 从源码以 `CGO_ENABLED=0`（`GOAMD64=v2` / `GOARM64=v8.0`）构建，附带 `SHA256SUMS.txt`、Syft SPDX SBOM（`*.spdx.json`）与 GitHub Build Provenance。

本工具仅提供手动下载产物（裸二进制与便携压缩包），不通过 Homebrew、Scoop、dnf 或 RPM 分发。

## 1. 运行基线与产物形式

| 平台 | 运行基线（不满足启动返回 `OMF-E1004`） | 裸二进制（支持 `update --apply`） | 便携压缩包（含离线文档与 man 页） |
|---|---|---|---|
| **Windows x64** | Windows 10 1809 / Server 2019（build 17763）+，`x86-64-v2` | `one-more-ffmpeg-v<ver>-windows-amd64.exe` | `one-more-ffmpeg-v<ver>-windows-amd64.zip` |
| **Linux x64** | `glibc >= 2.28`（不支持 musl），`x86-64-v2` | `one-more-ffmpeg-v<ver>-linux-amd64` | `one-more-ffmpeg-v<ver>-linux-amd64.tar.gz` |
| **Linux ARM64** | `glibc >= 2.28`（不支持 musl），`ARMv8.0` | `one-more-ffmpeg-v<ver>-linux-arm64` | `one-more-ffmpeg-v<ver>-linux-arm64.tar.gz` |
| **macOS Apple Silicon** | macOS 14.0 Sonoma+，仅限 `darwin/arm64`（不支持 Intel） | `one-more-ffmpeg-v<ver>-darwin-arm64` | `one-more-ffmpeg-v<ver>-darwin-arm64.tar.gz` |

便携压缩包内包含可执行文件、`LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`、`docs/{USAGE,HOWTO,CONFIGURATION,CHANGELOG,SERIES_CHANGELOG}.md` 与 `man/one-more-ffmpeg.1`。

详细基线见 [`SYSTEM_REQUIREMENTS.md`](../reference/SYSTEM_REQUIREMENTS.md)。

## 2. 下载与安装（以 `v1.3.4` 为例）

### Windows（PowerShell）

```powershell
# 校验（与 Release 中的 SHA256SUMS.txt 比对）
Get-FileHash .\one-more-ffmpeg-v1.3.4-windows-amd64.exe -Algorithm SHA256

# 一键安装 FFmpeg 并自动将 ffmpeg 与 one-more-ffmpeg 加入用户 PATH
.\one-more-ffmpeg-v1.3.4-windows-amd64.exe one-install

# 可选：为 pwsh / powershell 安装动态自动补全（不支持 cmd）
.\one-more-ffmpeg-v1.3.4-windows-amd64.exe completion install

# 可选：网络受限时启用 gh-proxy 或自定义代理（支持 HTTP/3 自动回退；可用 OMF_DISABLE_HTTP3=1 禁用）
.\one-more-ffmpeg-v1.3.4-windows-amd64.exe --github-mirror gh-proxy one-install
.\one-more-ffmpeg-v1.3.4-windows-amd64.exe --proxy socks5://127.0.0.1:1080 one-install
```

### Linux（`amd64` / `arm64`）

```bash
# ARM64 请将 linux-amd64 替换为 linux-arm64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.3.4/one-more-ffmpeg-v1.3.4-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.3.4/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.3.4-linux-amd64

./one-more-ffmpeg-v1.3.4-linux-amd64 one-install
./one-more-ffmpeg-v1.3.4-linux-amd64 completion install
```

如需离线手册与 man 页，可下载对应 `.tar.gz` 解压后运行 `man ./man/one-more-ffmpeg.1`。

### macOS Apple Silicon（macOS 14+）

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.3.4/one-more-ffmpeg-v1.3.4-darwin-arm64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.3.4/SHA256SUMS.txt
shasum -a 256 -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.3.4-darwin-arm64

# 默认使用 martin-riedl GPLv3 渠道；可加 --track stable 安装稳定版
./one-more-ffmpeg-v1.3.4-darwin-arm64 one-install
```

> **Gatekeeper 提示**：macOS 产物为 Go 默认 ad-hoc 签名。
>
> 通过 `curl` 或 `update --apply` 下载可直接运行；若由浏览器下载，首次运行前需执行 `xattr -d com.apple.quarantine ./one-more-ffmpeg-v1.3.4-darwin-arm64`。

## 3. 校验与自更新

- **来源验证**：除 `SHA256SUMS.txt` 与 SPDX SBOM 外，每个 Release 均附带 Sigstore provenance，可使用 `gh attestation verify` 校验。
- **CLI 自更新**（升级受管 FFmpeg 请用 `one-more-ffmpeg upgrade`）：

```bash
one-more-ffmpeg update                    # 只读检查正式版更新
one-more-ffmpeg update --prerelease       # 同时检查预览版与正式版
one-more-ffmpeg update --apply            # SHA-256 校验后原子替换自身并刷新已安装补全（失败自动回滚）
one-more-ffmpeg update --recover          # 异常中断后的恢复与 .old 清理
```

Windows 下 `update --apply` 会自动同步同目录受管 NTFS `one-more-ffmpeg.exe` 硬链接并清理旧版 `.cmd`。

## 下一步

安装完成后开新终端即可直接使用 `ffmpeg` 与 `one-more-ffmpeg`；分步操作与日常示例见 [`HOWTO.md`](HOWTO.md) 与 [`USAGE.md`](USAGE.md)。
