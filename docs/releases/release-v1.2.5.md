# v1.2.5（2026-12-09，正式版）

调用 FFmpeg 时展示可直接复现命令、全量代码审查 Bug 修复与全套文档对齐版本。CLI JSON v1 外部契约（20 个命令 / 18 个 `/v1` schema / 退出码 0·1·2·130）保持完全兼容。

## 亮点变更

### 1. 调用 FFmpeg 时展示可复现命令
- 每当 OneMoreFFmpeg 在人类非 `--quiet` 模式下调用 `ffmpeg`、`ffprobe` 或 `ffplay`（覆盖 `detect`、`validate`、`capabilities`、`doctor`、`install`、`one-install`），stderr 会实时输出经过当前平台安全转义的完整命令：`running: <ffmpeg> <args...>`，可直接复制用 `ffmpeg` 手动复现；
- `capabilities` 的单列表、单 `topic` 与全量人类输出均提供 `command: ...` 行（即使命中缓存也会按当前可执行文件路径展示）；
- `--json` 模式下 stderr 保持完全干净不输出 `running:` 行，并在 `CapabilityListData`、`CapabilityHelpData` 与 `CapabilitySet.Commands` 中提供可选 `command_line` 字段；`--quiet` 同步抑制 `running:` 与进度条；能力缓存规格升级至 `capability-commands-v6`。

### 2. 全量代码审查缺陷修复
- 修复 `detect` 的 `managedDirs()` 未扫描 3 级安装路径 `<data-root>/apps/<provider>/<tag>/<sha>/bin` 导致非 `current` 受管安装无法被自动发现的问题；
- 修复 `ONE_MORE_FFMPEG_PROXY` 未能覆盖 `config.toml` `[network].proxy` 的优先级缺陷，以及 `NO_PROXY` 带显式端口（如 `host:8443`）误匹配默认 80/443 端口的问题；
- 将 `config.toml` 的 `[network].ca_path` 私密 CA 配置完整透传到 `resolve`、`download`、`install`、`one-key-install-ffmpeg` 与 `update`；
- 修复 `update --apply` 继承 30 秒整包请求超时导致慢速网络下载失败的问题、修复镜像回退时进度条实例未关闭重置的缺陷，并使无参数 `update` 保持严格只读；
- 将 `"official"` 纳入 `provider add` 保留 ID 防止遮蔽内置官方源；`--quiet` 同步抑制下载/自更新进度条；补齐能力列表缓存的 `installation_id` 校验与 `capabilities` 子命令帮助文案；消除 Windows 负载下 `TestRunnerGrandchildPipeDoesNotHang` 的偶发超时误报。

### 3. 文档与内置 Detail Usage 全量对齐
- 同步更新 `--in-detail-usage`（`internal/cli/usage.go`）、`README.md`、`docs/guides/{HOWTO,USAGE,INSTALL,INTEGRATION}.md`、`docs/reference/{CLI_SCHEMA,CAPABILITIES,DETECTION_AND_VALIDATION,ENVIRONMENT,PLATFORM_ENVIRONMENT,PROVIDERS,PROVIDER_RESOLVER,SYSTEM_REQUIREMENTS,VERSIONING,ERROR_CODES}.md`、man 页、`contract.schema.json`、golden 示例、`config.example.toml`、`SECURITY.md` 与外部调用说明至 `v1.2.5`。

## 快速安装与校验

```bash
# Linux x86_64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.5/one-more-ffmpeg-v1.2.5-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.5/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.5-linux-amd64
./one-more-ffmpeg-v1.2.5-linux-amd64 one-install
```

Windows 下载 `one-more-ffmpeg-v1.2.5-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 验证记录
- Windows (`go1.27.x windows/amd64`)：`go vet ./...`、`go test -count=1 ./...` 全部 35 个包通过；
- WSL2 Arch Linux (`go1.27.x linux/amd64`)：`gofmt -l .`、`go vet ./...`、`golangci-lint run ./...` 0 问题、`go test -race -count=1 ./...` 全部 35 个包通过，并实测人类模式 `running:` / `command:` 与 `--json` 契约输出。
