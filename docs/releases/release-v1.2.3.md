# v1.2.3（2026-12-08，正式版）

能力探测体系升级、默认精简可读输出、自动发现与多版本交互/CI指引，以及安装时多 Shell 环境变量一体化配置版本。新增 `onemoreffmpeg.capability-help/v1`（共 18 个 `/v1` schema），向后兼容现有 v1 契约。
产物：Windows x64 / Linux x64 二进制、`SHA256SUMS.txt`、build provenance（手动下载，无包管理器）。

## 主要变更

- **全局 `--raw` 开关与默认精简 Human 输出**：
  - 新增全局 `--raw` 参数：默认省略所有 `raw` 原始输出字段，仅在传入 `--raw` 时附带 `raw`（缓存仍保存完整数据，无 `--raw` 与 `--raw` 可直接共享缓存）。
  - 所有命令默认输出精简清晰的人类可读文本（全面增强 `detect`、`validate`、`capabilities`、`journal list` 的可读输出），仅指定 `--json` 时在 `stdout` 输出 JSON 信封。
- **修复 `--help-topic` 输出全量探测 Bug 并完善 `capabilities` 子命令**：
  - 修复 `capabilities --installation-id <id> --help-topic encoder=libx264 --json` 触发全量探测并返回全部列表的问题：显式传 `--help-topic` 或使用 `capabilities topic <topic>` 时，仅执行 `ffmpeg -h <topic>` 一条命令并返回结构化 `onemoreffmpeg.capability-help/v1`（含 `summary`、`capabilities` 与解析出的 `options` 列表）；
  - 全量能力探测扩展至 18 项，新增 `-hwaccels`、`-protocols`（含 `I`/`O`/`IO` 标记）、`-bsfs`、`-codecs`、`-buildconf`；
  - 新增 `capabilities all`、`capabilities list <kind>`、`capabilities topic <topic>` 与 14 个快捷子命令（`encoders`、`decoders`、`codecs`、`filters`、`hwaccels`、`protocols`、`bsfs`、`muxers`、`demuxers`、`devices`、`pix-fmts`、`layouts`、`sample-fmts`、`buildconf`），支持 `--match` / `--flags` 过滤。
- **FFmpeg 自动发现与多版本选择 / CI & Agent 操作指引**：
  - `detect` 自动扫描受管安装目录（`<data-root>/current` 与 `<data-root>/apps/*/*`）并正确解开 Windows NTFS junction 去重；
  - `capabilities` 与 `validate` 省略目标参数时自动查找（也支持显式指定 `--installation-id`、`--dir` 或 `--ffmpeg`）；
  - 当存在多个可用 FFmpeg 时：交互式 TTY 提示编号选择（支持序号、`installation_id`、`q` 取消）；非交互场景（`--json` / CI / 管道 / Agent）不阻塞，直接返回 `OMF-E7001` 并在结构化 `details` 与人类错误输出中列出全部候选版本与可直接复制执行的命令指引。
- **安装时自动将 `one-more-ffmpeg` 与 `ffmpeg` 目录一并写入多 Shell 环境变量**：
  - `install --apply`（以及 `one-key-install-ffmpeg`、`env set --apply`）自动将 `ffmpeg` 所在目录（`<data-root>/current/bin`）与当前 `one-more-ffmpeg` 所在目录一并写入环境变量（支持 `--no-env` 跳过）；写入系统级作用域（`--system`）强制要求 Administrator / root 权限，非提权进程立即返回 `OMF-E6003`；
  - **Windows（cmd / Windows PowerShell 5 / PowerShell 7）**：将两目录写入用户/系统 `PATH` 并广播 `WM_SETTINGCHANGE`，对带版本后缀的发布二进制（如 `one-more-ffmpeg-v1.2.3-windows-amd64.exe`）自动创建受管 `one-more-ffmpeg.cmd` 包装脚本；
  - **Linux / POSIX（bash / zsh / fish）**：创建 `ffmpeg`/`ffprobe`/`ffplay`/`one-more-ffmpeg` 4 个受管 shims，并自动更新 `~/.profile`、`~/.bashrc`、`~/.zshrc` 与 `~/.config/fish/conf.d/onemoreffmpeg.fish`（系统级 `/etc/profile.d/onemoreffmpeg.sh`、`/etc/fish/conf.d/onemoreffmpeg.fish`、`/etc/zsh/zshenv`），全部操作记入 journal，支持 `env unset` 与 `journal rollback` 无损回滚。

## 安装

```bash
# Linux
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.3/one-more-ffmpeg-v1.2.3-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.3/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
```

Windows 下载 `one-more-ffmpeg-v1.2.3-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。
详见 [`安装指南`](../guides/INSTALL.md)。

## 验证

Windows（`go1.27.4 windows/amd64`：`cmd.exe`、Windows PowerShell 5、PowerShell 7 实测）与 WSL2 Arch Linux（`gofmt`、`go fix -diff`、`go vet`、`golangci-lint v2.15.0` 0 issues、全量 35 包 `go test`、Clang 23 + LLD `-race`、真实 `bash`/`zsh`/`fish` 端到端实测）全部通过。
