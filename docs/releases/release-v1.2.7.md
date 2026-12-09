# v1.2.7（2026-12-09，正式版）

唯一受支持版本；CLI JSON 外部契约（20 个命令 / 18 个 `/v1` schema）保持冻结兼容。

## 本次变更

### 1. `capabilities --raw` 原生完整表格输出与过滤完善
- 针对 FFmpeg 原生输出带真实列头的三类列表（`pix-fmts`、`sample-fmts`、`layouts`），在 `--raw` 人类模式下直接输出 FFmpeg 原生完整表格（含图例、表头、分隔线和数据行），并自动剔除可能泄漏到 stdout 的版本 banner；
- 支持与 `--match` / `--flags` 组合：过滤时自动保留原生图例与列头，仅输出匹配的数据行，避免输出未过滤全表；
- 单列表缓存升级为 `list-v2:` 键与 `cachedListData` 内部包装（能力缓存规格 `capability-commands-v8`），缓存命中后 `--raw` 仍完整保留原生表头；默认人类输出（完整可读 `FLAGS` 标签）与 JSON v1 契约完全不变（不向 JSON 暴露内部 `raw_stdout`）。

### 2. 修复 Windows 受限环境 `ERROR_UNTRUSTED_MOUNT_POINT` 挂载点遍历问题
- 修复 Windows 受限令牌/沙盒环境下 `createJunction` 写入 `FSCTL_SET_REPARSE_POINT` 成功但 NTFS 以 `ERROR_UNTRUSTED_MOUNT_POINT` 拒绝遍历导致 `platform` 与 `doctor` trio 检查失败的问题：`createJunction` 现会在关闭句柄后立即校验挂载点可遍历性，不可遍历时自动清理并回退到目录 symlink（或 `install` 的 `current.pointer`）；
- `doctor` 在检查 `current/bin` 三件套前显式校验 `current` 链接可遍历性并给出清晰诊断说明。

## 安装

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.7/one-more-ffmpeg-v1.2.7-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.7/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.7-linux-amd64
./one-more-ffmpeg-v1.2.7-linux-amd64 one-install
```

Windows 下载 `one-more-ffmpeg-v1.2.7-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 验证

- Windows (`go1.27.x windows/amd64`)：`go vet ./...`、`go test -count=1 ./...` 全部 35 个包（含 `doctor` 与 `platform` 不可信挂载点回退回归测试）通过；
- WSL2 Arch Linux (`go1.27.x linux/amd64`)：`gofmt -l .`、`go vet ./...`、`golangci-lint run ./...` 0 问题、`go test -race -count=1 ./...` 全部 35 个包通过，并实测真实 FFmpeg 的 `pix-fmts --raw`、`sample-fmts --raw`、`layouts --raw`（含 `--match` 过滤与缓存命中）。
