# v1.2.10（2026-12-10，正式版）

唯一受支持版本；CLI JSON 外部契约（20 个命令 / 18 个 `/v1` schema）保持冻结兼容。

## 本次变更

### 5 类 Shell 动态自动补全与自动检测一键安装
- **严格限定支持 5 种主流 Shell（拒绝 `cmd` 与其它未支持 Shell）**：
  - 仅支持 **`bash`**、**`zsh`**、**`fish`**、**`pwsh`**（PowerShell 7+）与 **`powershell`**（Windows PowerShell 5.1）；
  - 传入或检测到 `cmd`、`nushell`/`nu`、`elvish`、`xonsh`、`sh`、`tcsh` 等均严格拒绝并返回 `OMF-E7005`（提示 `cmd is not supported`）。
- **动态补全生成（跟随新版本命令与参数自动演进）**：
  - 在 `internal/cli/root.go` 启用 `urfave/cli/v3` 的 `EnableShellCompletion` 与 `ConfigureShellCompletionCommand`，并修复内置 PowerShell 模板不支持 `$commandAst` 子命令/短参及 `bash` `-` 函数名兼容性等问题；所有补全脚本均在按 `<Tab>` 时实时回调 `one-more-ffmpeg ... --generate-shell-completion`，随版本升级自动覆盖新命令与新选项；
  - 为 `capabilities list`（14 类能力）、`capabilities options`（`basic|long|full`）、`capabilities topic`（topic 前缀含 `common-args=-`）、`capabilities common-args`（高频 `-bufsize`/`-crf`/`-c:v`/`-b:v`/`-ac` 等参数，正确转义冒号）与 `completion` 补充动态候选 `ShellComplete` 回调。
- **当前 Shell 自动检测与一键安装 / 卸载**：
  - 新增 `internal/feature/completion/`，在 Linux 通过 `/proc/<ppid>` 祖先链、在 Windows 通过 Toolhelp 进程树优先识别父进程 Shell（兼容 `.cmd` shim 下识别真实 PowerShell 5.1 / PowerShell 7，避免混淆），并结合 `FISH_VERSION` / `ZSH_VERSION` / `BASH_VERSION` / `POWERSHELL_DISTRIBUTION_CHANNEL` / `PSModulePath` / `$SHELL` / `ComSpec` 回退识别；
  - 新增 `one-more-ffmpeg completion install`（默认直接应用，支持 `--dry-run`、`--shell <shell>`、`--path <file>`）、`completion detect` 与 `completion uninstall`，在 `~/.bashrc`、`~/.zshrc`、`~/.config/fish/completions/one-more-ffmpeg.fish`、`~/Documents/PowerShell/Microsoft.PowerShell_profile.ps1` 与 `~/Documents/WindowsPowerShell/Microsoft.PowerShell_profile.ps1` 写入幂等 `# >>> OneMoreFFmpeg completion >>>` 启动块（优先加载 PATH 中的 `one-more-ffmpeg`，缺失时回退当前可执行路径）；
  - `completion` 全系输出遵循契约防火墙：搭配 `--json` 时返回 `OMF-E1001` 拒绝。

## 安装

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.10/one-more-ffmpeg-v1.2.10-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.10/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.10-linux-amd64
./one-more-ffmpeg-v1.2.10-linux-amd64 one-install
./one-more-ffmpeg-v1.2.10-linux-amd64 completion install
```

Windows 下载 `one-more-ffmpeg-v1.2.10-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验（在 Windows PowerShell 5.1 或 PowerShell 7 中运行 `completion install` 即可一键开启补全）。

## 验证

- **WSL2 Arch Linux（`go test -count=1 ./...`）**：全部 35 个测试包（含 `internal/feature/completion`、`internal/cli/completion_test.go` 与 `cmd/one-more-ffmpeg/testdata/completion.txtar`）通过；
- **竞争检测（`go test -race -count=1`）**：`internal/feature/completion`、`internal/cli`、`cmd/one-more-ffmpeg` 通过；
- **静态检查与端到端 E2E**：`go vet ./...`、`golangci-lint run ./internal/feature/completion/... ./internal/cli/... ./internal/core/...` 0 问题；`pytest` E2E（57 通过，2 个网络/Windows 注册表门禁跳过）；实机验证 Linux `bash`/`zsh`/`fish` 与 Windows `powershell.exe` (5.1) / `pwsh.exe` (7) 动态补全与 `cmd` 拒绝。
