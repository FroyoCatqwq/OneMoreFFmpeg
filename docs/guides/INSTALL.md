# 安装 OneMoreFFmpeg

当前稳定版：**v1.2.14**。所有产物由 GitHub Actions 从源码构建，带 SHA-256 校验和与 build provenance。
发布页：<https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/tag/v1.2.14>

> 仅最新正式版受支持；更早的 Release/tag 已撤回，请勿使用旧版本下载链接。
>
> 本工具只发布 **Windows / Linux 二进制手动下载包**（附 `SHA256SUMS.txt`），**不提供 Scoop、dnf、RPM 等包管理器安装方式**。

## Windows（手动下载）

从 Release 下载 `one-more-ffmpeg-v1.2.14-windows-amd64.exe` 与 `SHA256SUMS.txt`：

```powershell
# 校验（详见下方「校验和验证」）
Get-FileHash .\one-more-ffmpeg-v1.2.14-windows-amd64.exe -Algorithm SHA256

# 可直接运行一键安装 FFmpeg 并自动将 ffmpeg 与 one-more-ffmpeg 加入用户 PATH：
.\one-more-ffmpeg-v1.2.14-windows-amd64.exe one-install
# 可选：自动检测当前 Shell（pwsh / powershell）并一键安装动态补全（不支持 cmd）：
.\one-more-ffmpeg-v1.2.14-windows-amd64.exe completion install
# 如需代理或优先走 gh-proxy 加速：
.\one-more-ffmpeg-v1.2.14-windows-amd64.exe --github-mirror gh-proxy one-install
.\one-more-ffmpeg-v1.2.14-windows-amd64.exe --proxy socks5://127.0.0.1:1080 one-install
```

## Linux（手动下载）

```bash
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

## 校验和验证

每个 Release 提供 `SHA256SUMS.txt`，覆盖 Windows / Linux 双平台二进制：

```bash
sha256sum -c SHA256SUMS.txt --ignore-missing        # Linux
# Windows PowerShell:
Get-FileHash .\one-more-ffmpeg-v1.2.14-windows-amd64.exe -Algorithm SHA256
```

Release 同时附带 Sigstore build provenance attestation，可用 `gh attestation verify` 校验来源。

## 保持更新

`update` 用于检查并自更新 OneMoreFFmpeg CLI 本身（支持 `--proxy` 与 `--github-mirror`；如需升级受管 FFmpeg 二进制，请使用 `one-more-ffmpeg upgrade` / `upgrade --save-old`）：

```bash
one-more-ffmpeg update                    # 仅检查正式版，输出是否有新版本及更新日志/Releases 链接
one-more-ffmpeg update --prerelease       # 同时检查预览版（Prerelease）与正式版（或 --channel prerelease）
one-more-ffmpeg update --apply            # 下载校验后原子替换自身（可与 --prerelease 同用）
one-more-ffmpeg update --recover          # 崩溃中断后的恢复与遗留 .old 清理
```

`--apply` 会校验新版本的 SHA-256 digest 并原子替换，失败自动回滚；Windows 上旧版本改名为 `.old` 并在下次 `update --apply` 或 `update --recover` 时自动清理（默认 `update` 保持严格只读）。`--json` 下 stdout 只输出 JSON 信封，进度与日志走 stderr。

## 下一步

安装完成后可直接执行 `one-more-ffmpeg one-install`（或按 [`新手上手指南`](HOWTO.md) 分步执行 `resolve` → `download` → `install --apply`），然后开新终端即可直接使用 `ffmpeg` 与 `one-more-ffmpeg`。
