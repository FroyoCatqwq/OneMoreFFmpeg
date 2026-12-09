# v1.2.6（2026-12-09，正式版）

唯一受支持版本；CLI JSON 外部契约（20 个命令 / 18 个 `/v1` schema）保持冻结兼容。

## 本次变更

### 1. 调用 FFmpeg 命令行改为默认不展示，开启日志时输出
- 默认人类输出不再在 stderr 打印 `running:` 行、也不在能力 stdout 附带 `command:` 行，保持终端输出清爽；
- 当显式开启日志（`--log-level info|debug|trace` 或 `config.toml` 设置 `[log] level = "debug"|"trace"`，且未指定 `--quiet`）时，通过结构化日志在 stderr 打印每条执行的 `ffmpeg`/`ffprobe`/`ffplay` 完整命令（含能力缓存命中时的 `exec ffmpeg (cached)`），方便直接复制复现；
- `--json` 模式下 stderr 默认保持干净，可选字段 `command_line` 仍在能力 JSON 中提供可复现命令。

### 2. `parseHelpTopic` 解析缩进枚举/标志可选值（`values`）与滤镜无 `-` AVOptions
- 在 `HelpOption` 中新增可选字段 `values`（`HelpOptionValue[]`：名称、数值、完整可读标志、说明）与 `section`（`omitempty`，兼容冻结 v1 契约）；
- 完整解析 `<int>` 数值枚举（如 `libopenh264` 的 `-profile` / `-coder` / `-rc_mode`）与 `<flags>` 位掩码可选值（如 `mp4` 的 `-movflags`），人类输出缩进展示；
- 修复滤镜 AVOptions（如 `filter=scale` 无前导 `-`）此前无法被解析的问题，完整解析滤镜选项及其枚举值。

### 3. `docs:` 链接自动附带组件锚点
- `encoder=<name>` / `decoder=<name>` → `https://ffmpeg.org/ffmpeg-codecs.html#<name>`（如 `#libopenh264`）
- `filter=<name>` → `https://ffmpeg.org/ffmpeg-filters.html#<name>`（如 `#scale`）
- `muxer=<name>` / `demuxer=<name>` → `https://ffmpeg.org/ffmpeg-formats.html#<name>`
- `bsf=<name>` → `https://ffmpeg.org/ffmpeg-bitstream-filters.html#<name>`
- `protocol=<name>` → `https://ffmpeg.org/ffmpeg-protocols.html#<name>`
- `basic` / `common` / `long` → `https://ffmpeg.org/ffmpeg-all.html#Options`，`full` → `https://ffmpeg.org/ffmpeg-all.html`。

### 4. FFmpeg 常用参数查询与解析
- 新增 `capabilities options [basic|long|full]`（别名 `common`，默认 `long`）以及 `capabilities topic basic|common|long|full`，参考 `https://ffmpeg.org/ffmpeg-all.html` 按分区结构化解析常用 CLI 参数（全局选项、输入输出文件选项、流选项、视频/音频/字幕选项及 `AVCodecContext` 等）；
- `capabilities options`、`capabilities topic` 与 `capabilities --help-topic` 统一支持 `--match <子串>` 按分区、名称、类型、标志、说明及枚举值过滤；能力缓存规格升级至 `capability-commands-v7`。

## 安装

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.6/one-more-ffmpeg-v1.2.6-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.6/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.6-linux-amd64
./one-more-ffmpeg-v1.2.6-linux-amd64 one-install
```

Windows 下载 `one-more-ffmpeg-v1.2.6-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 验证

- Windows (`go1.27.x windows/amd64`)：`go vet ./...`、`go test -count=1 ./...` 全部 35 个包通过；
- WSL2 Arch Linux (`go1.27.x linux/amd64`)：`gofmt -l .`、`go vet ./...`、`golangci-lint run ./...` 0 问题、`go test -race -count=1 ./...` 全部 35 个包通过，并实测真实 FFmpeg 的 `capabilities topic encoder=libopenh264`、`filter=scale`、`muxer=mp4`、`capabilities options` 及 `--log-level` 日志展示。
