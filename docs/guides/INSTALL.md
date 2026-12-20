# 安装 OneMoreFFmpeg

下载、校验与自更新快速入口。

- **当前稳定版**：`v1.3.5`
- **最新预览版**：`v1.4.0-pre11`（**大功能冻结**，后续 `pre*` 仅做测试与漏洞/Bug 修复）
- **下载与变更**：[GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) · [`更新日志`](../releases/CHANGELOG.md)

所有产物由 GitHub Actions 以 `CGO_ENABLED=0`（`GOAMD64=v2` / `GOARM64=v8.0`）静态编译。

每次发布附带 `SHA256SUMS.txt`、Syft SPDX SBOM（`*.spdx.json`）与 GitHub Build Provenance。

本工具仅通过 GitHub Releases 分发裸二进制与便携压缩包，不通过 Homebrew、Scoop 或包管理器分发。

> **`v1.3` 及更早版本升级必读**：`v1.4` 包含不兼容的契约、配置与缓存变更。
> 从 `v1.3.x` 或更早版本升级/重装到 `v1.4` 时，**不仅要卸载旧版（`one-uninstall` + `completion uninstall`），还必须彻底清理 OneMoreFFmpeg 数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg` 或 `$XDG_DATA_HOME/onemoreffmpeg`；或自定义的 `ONE_MORE_FFMPEG_HOME`），再重新下载安装 `v1.4`。
> 详情见 [`MIGRATION.md`](MIGRATION.md)。

## 1. 支持平台与产物

| 平台 | 运行基线（不满足返回 `OMF-E1004`） | 裸二进制（推荐，支持自更新） | 便携压缩包（含离线文档） |
|---|---|---|---|
| **Windows x64** | Windows 10 1809 / Server 2019+，`x86-64-v2` | `one-more-ffmpeg-v<ver>-windows-amd64.exe` | `one-more-ffmpeg-v<ver>-windows-amd64.zip` |
| **Linux x64** | `glibc >= 2.28`（不支持 musl），`x86-64-v2` | `one-more-ffmpeg-v<ver>-linux-amd64` | `one-more-ffmpeg-v<ver>-linux-amd64.tar.gz` |
| **Linux ARM64** | `glibc >= 2.28`（不支持 musl），`ARMv8.0` | `one-more-ffmpeg-v<ver>-linux-arm64` | `one-more-ffmpeg-v<ver>-linux-arm64.tar.gz` |
| **macOS Apple Silicon** | macOS 14.0 Sonoma+，仅 `darwin/arm64`（`serve` 不可用，仅作客户端） | `one-more-ffmpeg-v<ver>-darwin-arm64` | `one-more-ffmpeg-v<ver>-darwin-arm64.tar.gz` |

详细平台要求见 [`SYSTEM_REQUIREMENTS.md`](../reference/SYSTEM_REQUIREMENTS.md)。

### 可选外部工具

核心功能（含 `--output-format` 与 `--where`）零外部依赖、开箱即用。

如需搭配 `jq`、`jid` 或 `ripgrep`（`rg`）做管道二次处理，请自行安装并加入系统 `PATH`。

## 2. 下载与安装（以 `v1.4.0-pre11` 为例）

如需稳定版，将命令中的版本号替换为 `v1.3.5`。

### Windows（PowerShell）

```powershell
# 1. 校验哈希（与 SHA256SUMS.txt 比对）
Get-FileHash .\one-more-ffmpeg-v1.4.0-pre11-windows-amd64.exe -Algorithm SHA256

# 2. 一键安装 FFmpeg 并自动配置用户 PATH
.\one-more-ffmpeg-v1.4.0-pre11-windows-amd64.exe one-install

# 3. 可选：为 pwsh / powershell 安装动态补全（不支持 cmd）
.\one-more-ffmpeg-v1.4.0-pre11-windows-amd64.exe completion install

# 4. 可选：下载前真实测速选优动态镜像，或使用自定义代理
.\one-more-ffmpeg-v1.4.0-pre11-windows-amd64.exe one-install --speed-test
.\one-more-ffmpeg-v1.4.0-pre11-windows-amd64.exe --proxy socks5://127.0.0.1:1080 one-install
```

### Linux（`amd64` / `arm64`）

```bash
# ARM64 请将 linux-amd64 替换为 linux-arm64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.4.0-pre11/one-more-ffmpeg-v1.4.0-pre11-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.4.0-pre11/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.4.0-pre11-linux-amd64

./one-more-ffmpeg-v1.4.0-pre11-linux-amd64 one-install --speed-test
./one-more-ffmpeg-v1.4.0-pre11-linux-amd64 completion install
```

如需离线 man 页，可下载 `.tar.gz` 解压后运行 `man ./man/one-more-ffmpeg.1`。

### macOS Apple Silicon（macOS 14+）

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.4.0-pre11/one-more-ffmpeg-v1.4.0-pre11-darwin-arm64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.4.0-pre11/SHA256SUMS.txt
shasum -a 256 -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.4.0-pre11-darwin-arm64

# 默认使用 martin-riedl GPLv3 渠道；可加 --track stable 安装稳定版
./one-more-ffmpeg-v1.4.0-pre11-darwin-arm64 one-install
```

> **Gatekeeper 提示**：macOS 产物使用 Go 默认 ad-hoc 签名。
> 通过 `curl` 或 `update --apply` 下载可直接运行；若由浏览器下载，首次运行前需执行：
> `xattr -d com.apple.quarantine ./one-more-ffmpeg-v1.4.0-pre11-darwin-arm64`

## 3. 校验与自更新

- **来源验证**：支持使用 `gh attestation verify` 校验 Release 附带的 Sigstore provenance。
- **CLI 自更新**（升级受管 FFmpeg 请改用 `one-more-ffmpeg upgrade`）：

```bash
one-more-ffmpeg update                        # 只读检查正式版更新
one-more-ffmpeg update --prerelease           # 同时检查预览版与正式版
one-more-ffmpeg update --prerelease --apply   # 升级到最新预览版
one-more-ffmpeg update --apply                # 升级到最新正式版（失败自动回滚）
one-more-ffmpeg update --recover              # 异常中断后的恢复与 .old 清理
```

Windows 下 `update --apply` 会自动同步同目录 NTFS 硬链接并清理旧版 `.cmd`。

## 下一步

安装完成后重开终端即可使用 `ffmpeg` 与 `one-more-ffmpeg`。

分步入门见 [`HOWTO.md`](HOWTO.md)，完整命令手册见 [`USAGE.md`](USAGE.md)。
