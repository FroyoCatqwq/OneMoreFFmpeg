# v1.2.11（2026-12-10，正式版）

唯一受支持版本；CLI JSON 外部契约（20 个命令 / 18 个 `/v1` schema）保持冻结兼容。

## 本次变更

### `capabilities common-args` 多参数列表查询（`[-args1|-args2]`）
- **方括号多参数查询**：
  - `capabilities common-args` 在保留单个带 `-` 参数用法（如 `-bufsize`、`-crf`、`-c:v`）的基础上，新增支持以方括号与 `|` 分隔的多参数列表格式 **`[-args1|-args2]`**（例如 `[-bufsize|-crf]`、`[-c:v|-b:v|-ac]`），同步支持 `--help-topic "common-args=[-bufsize|-crf]"` 与 `capabilities topic "common-args=[-bufsize|-crf]"`；
  - 单次多参数查询复用同一次 `-h long` / `-h full`（带缓存）读取，自动去重并在 `Capabilities` 摘要列出各参数命中数、未精确命中提示、流限定符说明与别名，同时延续“忽略非 `filter=` 作用域下的无 `-` 滤镜局部选项”去噪规则；
  - JSON 输出沿用冻结契约 `onemoreffmpeg.capability-help/v1`，新增可选 `omitempty` 字段 `queries[]`（列表模式输出展开后的查询参数切片）。
- **严格拦截范围不变**：
  - 目前仍不解析 `-vf yadif`、`[-vf yadif|-crf]` 等带空格或复合参数值的表达式，缺少前导 `-`、空括号 `[]` 或拆分多参数仍返回 `OMF-E7001`（或 topic 入口 `OMF-E2005`）拒绝。

### `update` 引导查看更新日志与发布页链接
- 在保持 `update` 零额外网络与内嵌包体积的前提下，为 `internal/feature/selfupdate` 新增 `ChangelogURL()` 与 `ReleasesURL()`，在 `model.UpdateData` 新增可选 `omitempty` 字段 `changelog_url`；
- `update --help`、`update` 检查更新（有新版 / 已是最新）及 `update --recover` 均输出清晰的 `changelog:`（`https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/main/docs/releases/CHANGELOG.md`）与 `release notes:` / `releases:` 链接，方便用户随时跳转查看版本变更细节。

## 安装

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.11/one-more-ffmpeg-v1.2.11-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.11/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.11-linux-amd64
./one-more-ffmpeg-v1.2.11-linux-amd64 one-install
./one-more-ffmpeg-v1.2.11-linux-amd64 completion install
```

Windows 下载 `one-more-ffmpeg-v1.2.11-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 验证

- **WSL2 Arch Linux（`go test -count=1 ./...`）**：全部 35 个包（含 `cmd/one-more-ffmpeg` 脚本测试与 `internal/testutil` `[no test files]`）通过；
- **静态检查与端到端 E2E**：`go vet ./...`、`git diff --check` 通过；`golangci-lint`（`capabilities`/`selfupdate`/`cli`/`core`）0 issues；Linux 构建产物 `pytest` E2E（57 passed, 2 skipped，2 项为环境变量门禁跳过）；实机验证真实 FFmpeg 下的 `capabilities common-args '[-bufsize|-crf]'`、`[-c:v|-b:v|-ac]` 及 `update` 输出 `release notes` / `changelog` 链接。
