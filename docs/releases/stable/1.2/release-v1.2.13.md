# v1.2.13（2026-12-14，正式版）

唯一受支持版本；CLI JSON 外部契约（**21 个命令 / 19 个 `/v1` schema**）保持冻结向后兼容，全量 `capabilities` 扩展至 **19 项探测 / 15 类单列表**，采用 **Go 1.27.5** 最新依赖构建。

## 本次变更

### 1. 新增 `ffmpeg -hide_banner -formats` 能力探测
- 新增 `one-more-ffmpeg capabilities formats`（支持 `capabilities list formats`、`capabilities --only formats`、别名 `format` 与 `--match` / `--flags` / `--raw` / `--json`），同步纳入全量 `capabilities` 的 `formats[]` 与 `commands["-formats"]`；
- 完整解析 FFmpeg `D` / `E` / `d`（含 `D d <device>` 空格分隔设备行）为可读标志（`Demuxing supported`、`Muxing supported`、`Is a device`），并附带 `https://ffmpeg.org/ffmpeg-formats.html` 官方文档链接。

### 2. 统一附加 `-hide_banner`（`-buildconf` 除外）
- 除 `ffmpeg -buildconf` 外，全项目所有 `ffmpeg` / `ffprobe` / `ffplay` 调用（覆盖 `capabilities` 全量与单类/单 topic 探测、`detect`、`validate`、`doctor`、`install`、`upgrade`）统一传递 `-hide_banner`，避免冗余版本横幅干扰解析与日志；
- `capabilities` 缓存规格升级至 `capability-commands-v9`，旧缓存自动失效重建。

### 3. 修复 `capabilities buildconf` 解析 Bug
- 引入 Shell 引号感知分词与外层引号清理，修复 `--extra-libs='-lgomp -ldl'` 等含空格引号参数被拆裂成残缺值与多余条目 `-ldl'` 的缺陷；
- 修复同行多参数（如 `--pkg-config=pkg-config --cross-prefix=...`）在 `capabilities buildconf --raw` 中整行重复输出的问题，现每条配置在默认与 `--raw` 模式下均准确且无重复。

### 4. Go 依赖、Python 与工具链升级
- 全部 Go 依赖升级至最新版本：`urfave/cli/v3 v3.15.2`、`go-pretty/v6 v6.9.6`、`mattn/go-runewidth v0.0.33`、`golang.org/x/sys v0.51.0`、`golang.org/x/text v0.45.0`、`golang.org/x/tools v0.54.0`；
- 基于最新 Go `1.27.5` 构建（修复 `go1.27.4` 标准库已知漏洞，`govulncheck ./...` 0 vulnerabilities）；
- E2E / `mise.toml` / `Dockerfile` / CI 升级至 **Python 3.15**、`golangci-lint v2.16.0` 与 `govulncheck v1.11.0`。

## 安装

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.13/one-more-ffmpeg-v1.2.13-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.13/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.13-linux-amd64
./one-more-ffmpeg-v1.2.13-linux-amd64 one-install
./one-more-ffmpeg-v1.2.13-linux-amd64 completion install
```

Windows 下载 `one-more-ffmpeg-v1.2.13-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 常用示例

```bash
# 查看支持的封装/解封装格式（ffmpeg -hide_banner -formats）
one-more-ffmpeg capabilities formats --match mp4
one-more-ffmpeg capabilities formats --flags "Is a device"

# 查看修复后的构建配置（不附加 -hide_banner，引号值完整、--raw 无重复）
one-more-ffmpeg capabilities buildconf
one-more-ffmpeg capabilities buildconf --raw

# 开启 debug 日志查看实际调用的 -hide_banner 命令
one-more-ffmpeg --log-level debug capabilities formats --no-cache
```

## 验证

- **全量单元测试（`go test -count=1 ./...`）**：全部 35 个含测试包通过（共 36 个包，含 `contracts` 冻结测试与新增 `formats` / `buildconf` / `-hide_banner` 单测）；
- **并发竞争检测（`go test -race -count=1`）**：核心包 0 data races；
- **代码质量与安全门禁**：`gofmt`、`go vet`（Windows + Linux 交叉）、`golangci-lint v2.16.0`（含 `gosec`）、`govulncheck v1.11.0`（0 vulnerabilities）及全部 fuzz smoke 通过；
- **Python 3.15 端到端测试**：`pytest`（56 passed, 1 skipped）与 `Robot Framework` 全量通过。
