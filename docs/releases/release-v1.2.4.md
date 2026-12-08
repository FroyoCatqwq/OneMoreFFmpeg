# v1.2.4（2026-12-08，正式版）

能力输出全面可读化（完整标志描述 + 官方 `ffmpeg.org` 文档页指引）、HTTP/HTTPS/SOCKS5 代理与 `gh-proxy` 加速回退、修复 Linux `.tar.xz` 256 MiB 字典解压与 POSIX shim 去重，以及 `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` 正式转正版本。
保持 CLI JSON v1 契约完全向后兼容（20 个冻结命令 / 18 个 `/v1` schema）。
产物：Windows x64 / Linux x64 二进制、`SHA256SUMS.txt`、Sigstore build provenance（手动下载，无包管理器）。

## 主要变更

- **`capabilities` 标志全面可读化与 FFmpeg 官方文档页指引**：
  - 将 `encoders`、`decoders`、`codecs`、`filters`、`muxers`、`demuxers`、`devices`、`pixel_formats`、`protocols` 以及 `help` 选项（AVOptions）的单字母标志（如 `V....D`、`D.VI.S`、`TS`、`IO...`、`E..V.....T.`）全部解析为与 FFmpeg 官方图例一致的完整可读标签（如 `Video, Frame-level multithreading, Supports direct rendering method 1`、`Encoding, Video, Runtime`），并将滤镜流拓扑（如 `V->V`、`|->A`、`V->N`）一并解码为可读描述；
  - `--flags` 过滤支持不区分大小写的可读关键词（如 `--flags video`、`--flags hardware`、`--flags timeline`），同时兼容传统简写代码（如 `--flags IO`、`--flags DE`）；
  - 为所有 `capabilities` 列表与 `topic` / `--help-topic` 输出（含人类可读输出与可选 JSON 字段 `docs_url`）附上对应的 `https://ffmpeg.org/` 官方文档页链接（参照 `https://ffmpeg.org/documentation.html` 按主题自动映射至 `ffmpeg-codecs.html`、`ffmpeg-filters.html`、`ffmpeg-formats.html`、`ffmpeg-devices.html`、`ffmpeg-protocols.html`、`ffmpeg-bitstream-filters.html`、`ffmpeg-scaler.html`、`ffmpeg-utils.html`、`ffmpeg-all.html` 等）；
  - 能力缓存规格升至 `capability-commands-v5`，旧缓存自动失效刷新。
- **HTTP/HTTPS/SOCKS5 代理与 `gh-proxy` 加速下载**：
  - 新增全局 `--proxy` 参数、环境变量 `ONE_MORE_FFMPEG_PROXY` 与 `config.toml` `[network].proxy`，支持 `http://`、`https://`、`socks5://`、`socks5h://`（并自动兼容环境变量 `HTTP_PROXY`、`HTTPS_PROXY`、`ALL_PROXY` 及 `NO_PROXY` 通配符/CIDR）；
  - 新增全局 `--github-mirror` 参数、环境变量 `ONE_MORE_FFMPEG_GITHUB_MIRROR` 与 `config.toml` `[network].github_mirror`：默认 `auto`（直连优先，失败自动回退 `https://gh-proxy.com` → `https://gh-proxy.org`），支持 `gh-proxy`（优先走加速镜像）、`off`（仅直连）或自定义 `https://` 镜像前缀；镜像仅用于公开 GitHub 文件下载，不发送 API Token，且全程强制 SHA-256 校验（损坏响应自动回退下一节点）。
- **`one-key-*` 系列命令正式转正并完善**：
  - 移除 `one-key-install-ffmpeg` 与 `one-key-uninstall-ffmpeg` 的 `[experimental]` 标记，新增便捷别名 `one-install` / `one-key-install` 与 `one-uninstall` / `one-key-uninstall`（JSON `command` 保持冻结名称不变）；
  - 补齐 `one-key-install-ffmpeg --emit-trio-lock` 与 `one-key-uninstall-ffmpeg --installation-id`（与 `--root` 互斥校验）；补充 Linux `.tar.xz` 全链路在线测试与 `WriteEnv` 失败自动回滚测试。
- **Bug 修复与文档清理**：
  - 修复 Linux 官方 `ffmpeg-master-latest-linux64-gpl.tar.xz` 因 256 MiB LZMA2 字典超过 `ulikunitz/xz` 默认 128 MiB 上限而误报 `OMF-E5001: archive is corrupt` 的问题（`DictCap` 调整为 `512 MiB`）；
  - 修复 `ffmpeg -demuxers` 中设备解封装器标志带空格（`D d kmsgrab`）导致名称误解析为 `"d"` 的 Bug；
  - 修复 Linux 执行 `one-install` 后 `detect` 将 `~/.local/bin/ffmpeg` 受管 shim 与底层 `<data-root>/apps/.../bin` 误识别为两个安装的问题；
  - 补全 `contract.schema.json` 的 `capabilityHelp` 与扩展列表定义，同步更新全部活跃文档并清理历史已撤回版本说明与旧重构阶段基线文档。

## 安装

```bash
# Linux
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.4/one-more-ffmpeg-v1.2.4-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.4/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.4-linux-amd64
./one-more-ffmpeg-v1.2.4-linux-amd64 one-install
```

Windows 下载 `one-more-ffmpeg-v1.2.4-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。
详见 [`安装指南`](../guides/INSTALL.md)。

## 验证

Windows（`go1.27.4 windows/amd64`）与 WSL2 Arch Linux（`gofmt`、`go vet`、`golangci-lint v2.15.0` 0 issues、全量 35 包 `go test -race`、真实 61.9 MiB Linux `.tar.xz` `one-install` → `capabilities` 可读标志与官方文档链接 → `one-uninstall` 端到端实测）全部通过。
