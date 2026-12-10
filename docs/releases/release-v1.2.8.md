# v1.2.8（2026-12-10，正式版）

唯一受支持版本；CLI JSON 外部契约（20 个命令 / 18 个 `/v1` schema）保持冻结兼容。

## 本次变更

### `capabilities` 原生带列头列表默认即输出完整解释表格（`pix-fmts` / `sample-fmts` / `layouts`）
- **默认人类输出（不加 `--raw`）**：无需再加 `--raw`，`capabilities pix-fmts`、`capabilities sample-fmts`、`capabilities layouts` 直接输出包含**图例、列头、分隔线与解释后可读数据行**的完整对齐表格：
  - `pix-fmts`：输出五项标志图例、`NAME / NB_COMPONENTS / BITS_PER_PIXEL / BIT_DEPTHS / FLAGS` 列头与分隔线，并将单字母代码解释为完整可读标签（如 `Supported input format, Supported output format`）；
  - `sample-fmts`：输出 planar/interleaved 图例、`NAME / DEPTH / DESCRIPTION` 列头与分隔线，详细解释每个采样格式的位深、数据类型及平面/交错布局；
  - `layouts`：输出 `Individual channels` 与 `Standard channel layouts` 表，新增 `DESCRIPTION` 列自动将 `FL+FR` 等组合展开解释为 `2 ch (front left + front right)`。
- **传入 `--raw`**：输出 FFmpeg 原生未展开的原始表格（保留单字母标志与原生格式）；
- **过滤与缓存**：默认解释表格与 `--raw` 原始表格均支持 `--match` / `--flags` 过滤保留表头，支持能力缓存命中直接渲染；JSON v1 输出契约完全不变。

## 安装

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.8/one-more-ffmpeg-v1.2.8-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.8/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.8-linux-amd64
./one-more-ffmpeg-v1.2.8-linux-amd64 one-install
```

Windows 下载 `one-more-ffmpeg-v1.2.8-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 验证

- Windows (`go1.27.x windows/amd64`)：`go vet ./...`、`go test -count=1 ./...` 全部 35 个包通过；
- WSL2 Arch Linux (`go1.27.x linux/amd64`)：`gofmt -l .`、`go vet ./...`、`golangci-lint run ./...` 0 问题、`go test -race -count=1 ./...` 全部 35 个包通过，并实测真实 FFmpeg 的 `pix-fmts` / `sample-fmts` / `layouts` 默认解释表格与 `--raw` 原始表格输出。
