# v1.2.14-pre1（2026-12-14，预览版）

> **预览版说明**：本版本为 `v1.2.14` 第一批预发布预览版（GitHub Prerelease）。CLI JSON 外部契约（**21 个命令 / 19 个 `/v1` schema**）保持冻结向后兼容；后续 `v1.2.14-pre2` 将上线实验性批量查询与 `-vf` 滤镜链解析，最终收口发布 `v1.2.14` 正式版。

## 本次变更

### 1. 主程序 `update` 支持预览版与正式版通道
- `internal/feature/selfupdate/version.go` 升级为严格 **SemVer 2.0.0** 解析与比较（支持 `X.Y.Z` 与 `X.Y.Z-<prerelease>`，严格校验非法字符、空段与数字段前导零；同号正式版优先级高于预览版，如 `1.2.13 < 1.2.14-pre1 < 1.2.14-pre2 < 1.2.14`）；
- `one-more-ffmpeg update` 新增 **`--prerelease`** 与 **`--channel <stable|prerelease>`**（支持别名 `pre` / `preview`）：
  - **稳定版用户默认仅检查正式版（`stable`）**，不受预览版打扰；传入 `--prerelease` 或 `--channel prerelease` 可检查并更新到包含预览版与正式版在内的最高版本；
  - **已运行预览版的用户（如 `v1.2.14-pre1`）默认自动跟踪预览版与正式版**，可直接通过 `one-more-ffmpeg update --apply` 平滑升级到 `v1.2.14-pre2` 或 `v1.2.14` 正式版；如需强制只看正式版，可显式传 `--channel stable`；
  - `--prerelease` 与 `--channel stable`、`--recover` 与 `--prerelease`/`--channel` 互斥（返回 `OMF-E1001`），非法通道值返回 `OMF-E7005`；
- `onemoreffmpeg.update/v1` 新增向后兼容的可选字段 `channel`（`stable` / `prerelease`）与 `prerelease`（`bool`），同步更新 `docs/reference/schemas/contract.schema.json`。

### 2. `capabilities topic` 与 `--help-topic` 支持 `formats` / `format=<name>`
- 因为 FFmpeg 原生 `-h` 不支持 `-h formats` 或 `-h format=<name>`（仅支持 `muxer=<name>` / `demuxer=<name>`），OneMoreFFmpeg 现提供统一的上层查询支持：
  - **`capabilities topic formats` / `capabilities --help-topic formats`**（别名 `format`）：复用带缓存的 `ffmpeg -hide_banner -h full` 精准提取通用封装/解封装选项分区 `AVFormatContext AVOptions`，文档链接映射至 `https://ffmpeg.org/ffmpeg-formats.html#Format-Options`；
  - **`capabilities topic format=<name>` / `capabilities --help-topic formats=<name>`**（如 `format=mp4`）：自动并行复用 `muxer=<name>` 与 `demuxer=<name>` 探测结果并合并展示（带 `[muxer]` / `[demuxer]` 能力标识与不重名的分组标题），文档链接自动附带 `#<name>` 锚点（如 `https://ffmpeg.org/ffmpeg-formats.html#mp4`）；
- 同步支持 `capabilities common-args -probesize --help-topic formats`、`capabilities common-args -brand --help-topic format=mp4` 以及动态 Shell 补全提示；
- 加固 `parseHelpTopic` 对首行直接为 `<Name> AVOptions:` 时的分组头识别。

## 安装与体验

已有 `v1.2.13` 可直接通过预览版下载更新：

```bash
# 从 GitHub Releases 手动下载 v1.2.14-pre1（或后续从 pre1 起直接用 update --prerelease）
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.14-pre1/one-more-ffmpeg-v1.2.14-pre1-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.14-pre1/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.14-pre1-linux-amd64
```

Windows 下载 `one-more-ffmpeg-v1.2.14-pre1-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 常用示例

```bash
# 查询通用封装/解封装格式选项（AVFormatContext AVOptions）
one-more-ffmpeg capabilities topic formats --match probesize
one-more-ffmpeg capabilities --help-topic formats --json

# 合并查询指定容器格式的 muxer + demuxer 能力与 AVOptions
one-more-ffmpeg capabilities topic format=mp4
one-more-ffmpeg capabilities --help-topic formats=mp4 --match editlist

# 检查或升级预览版与正式版
one-more-ffmpeg update --prerelease
one-more-ffmpeg update --channel prerelease --apply
one-more-ffmpeg update --channel stable
```

## 验证

- **全量单元测试（`go test -count=1 ./...`）**：全部 35 个含测试包通过（新增 SemVer 2.0.0 预发布比较、`selfupdate` 通道筛选、`topic formats` / `format=<name>` 单测与 CLI 契约测试）；
- **并发竞争检测（`go test -race -count=1`）**：核心包 0 data races；
- **代码质量与安全门禁**：`gofmt`、`go vet`（Windows + Linux 交叉）、`golangci-lint v2.16.0`（含 `gosec`）、`govulncheck v1.11.0`（0 vulnerabilities）及全部 fuzz smoke 通过；
- **Python 3.15 端到端测试**：`pytest` 与 `Robot Framework` 全量通过（新增 `topic formats` / `format=mp4` 与 `update --prerelease` / `--channel` E2E 用例）。
