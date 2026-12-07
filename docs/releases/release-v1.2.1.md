# v1.2.1（2026-12-07，正式版）

Bug 修复与实验性一键安装/卸载版本。对外提供 `one-key-install-ffmpeg` 与 `one-key-uninstall-ffmpeg` 两条实验性命令，并修复 `official` provider 在未显式传入 `--target` 时报错 `OMF-E3003` 的问题；17 个 `/v1` JSON schema 与 `<data-root>` 布局保持完全兼容。
产物：Windows x64 / Linux x64 二进制、`SHA256SUMS.txt`、build provenance（手动下载，无包管理器）。

## 主要变更

- **修复 `resolve` 默认目标平台识别（`OMF-E3003`）**：
  - `official.Request.Normalize()` 现自动依据当前运行平台补全默认 `Target`（`windows/amd64` -> `win64`，`linux/amd64` -> `linux64`），消除直接运行 `one-more-ffmpeg resolve` 或 `resolve --json` 时出现的 `details: {"target":""}` 错误；
  - 对齐 `official` resolver 的 `nonfree` 授权校验（缺失 `--allow-nonfree` 返回 `OMF-E7001`，授权后附加 `OMF-W1006`）。
- **新增实验性一键安装 / 卸载命令**：
  - `one-key-install-ffmpeg`：单命令完成解析/下载（或复用 `--release`/`--artifact`）、安装、切换 `current` 并配置环境变量（默认直接生效，支持 `--dry-run` 预览与 `--no-env` 跳过环境修改）；
  - `one-key-uninstall-ffmpeg`：自动识别激活的 `current`（或唯一托管目录，可通过 `--root` 显式覆盖），校验后先清理环境变量再安全隔离目录（默认直接生效，支持 `--dry-run`、`--no-env`）。
- **测试与文档同步**：
  - 新增 `internal/app/onekey_test.go`、`internal/cli/onekey_test.go` 与 `internal/feature/provider/official` 回归测试；
  - 补充 golden schema 示例 `one-key-install-ffmpeg.example.json` / `one-key-uninstall-ffmpeg.example.json` 并同步手册与参考文档。

## 安装

```bash
# Linux
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.1/one-more-ffmpeg-v1.2.1-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.1/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
```

Windows 下载 `one-more-ffmpeg-v1.2.1-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。
详见 [`安装指南`](../guides/INSTALL.md)。

## 验证

Windows（`go1.27.4 windows/amd64`）与 WSL2 Arch Linux 全套 `gofmt`、`go fix -diff`、`go vet`、`golangci-lint`、`go test -count=1 ./...`、Clang+LLD `-race` 及 `CGO_ENABLED=0` 双平台交叉编译全部通过。
