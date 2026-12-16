# OneMoreFFmpeg v1.3.0-pre7 Release Notes

> Prerelease · `2026-12-16` · Built with Go `1.27.5` (`CGO_ENABLED=0`, `GOAMD64=v2`)

`v1.3.0-pre7` 是 `v1.3.0` 的第七批预览版（Prerelease）：新增并发 FFmpeg 命令静态分析 + 实测诊断子命令 **`capabilities check-args`**（自动指出错误并给出修正命令），新增 **`preflight --input`** 本地与**实验性已挂载 SMB2/SMB3 共享**素材测试（强制认证且禁用 SMB1，支持分片并发暂存与大文件 2 秒流拷贝抽片），支持**音频容器内嵌封面图（`attached_pic`，如 FLAC/MP3/M4A 音频 + MJPEG/PNG 封面）**预检，引入 3 个近 6 个月内持续发版的活跃 Go 开源库（`mvdan.cc/sh/v3`、`alitto/pond/v2`、`quic-go/quic-go` HTTP/3 自动回退传输），并将 `USAGE.md`、`HOWTO.md`、`CHANGELOG.md`、当前版本 Release Notes 与 `man/one-more-ffmpeg.1` 随便携压缩包完整打包发布。

## 重点变更

### 1. 并发 FFmpeg 命令预检与纠错建议（`capabilities check-args`）
- 新增独立子命令 `one-more-ffmpeg capabilities check-args`（别名 `check`，JSON 契约 `onemoreffmpeg.capability-check-args/v1`）：
  - **多命令并发校验**：基于 `github.com/alitto/pond/v2` 有界并发池，支持单条位置参数、多条 `--cmd`、或 `--file <cmds.txt|->` 批量并发校验完整或部分 FFmpeg 命令，通过 `--concurrency` 控制并发度；
  - **静态能力分析 + 默认实时短链实测**：基于 `mvdan.cc/sh/v3/shell`（禁用环境变量展开并兼容 Windows 盘符/UNC 反斜杠路径）解析命令，结合当前 FFmpeg 构建的真实列表与 AVOptions，精准指出拼写错误参数（Levenshtein 模糊候选）、位置放错的输入/解码参数（如 `-hwaccel cuda` 放在 `-i` 之后或编码器放在 `-i` 之前）、滤镜选项误用（如 `-vf yadif,crop=640:480,round=down` 自动建议 `fps=15:round=down`）、编码器专属参数不兼容（如 `libopenh264 -preset`、`h264_nvenc -crf`），并默认在临时目录中安全执行零副作用的短链实测预检（捕获容器/编码不兼容如 `flv` 写入 `.mp4`），支持 `--static-only` 跳过实测，自动生成 `suggested_command` 修正建议。

### 2. `preflight --input` 本地与实验性 SMB2/SMB3 素材分片暂存预检
- 新增 `preflight --input <path>` 与 `--chunk-size-mib <1..64>`（默认 `4` MiB）：
  - **严格 SMB2/SMB3 安全门禁（禁止 SMB1 与未认证访问）**：
    - 拒绝未挂载的 `smb://` URL 及未映射的原始 UNC 路径（`OMF-E7005`）；
    - Windows 通过零提权、零子进程 Win32 API（`GetDriveType` + `WNetGetConnectionW` + `GetFileInformationByHandleEx(FileRemoteProtocolInfo)` + `NetUseGetInfo`）实时校验协议族为 SMB、协商版本 `>= 2.0`（如 `3.1.1`，拒绝 SMB1）且连接状态已认证（拒绝匿名/Guest）；
    - Linux 通过 `moby/sys/mountinfo` 解析 `/proc/self/mountinfo` 校验 `cifs`/`smb3` 挂载点 `vers=2.x/3.x`（拒绝 `vers=1.0`）且不含 `guest`/`sec=none`；
  - **自适应分片读取与大文件抽片暂存**：
    - `<= 64 MiB` 的 SMB 共享素材（如 32 MiB FLAC 音频）：使用 `alitto/pond/v2` 并发 `ReadAt` 分片（默认 4 MiB/片）拉取至本地临时目录，后续所有预检探针零网络重读；
    - `> 64 MiB` 的超大素材（如 30–40 GB ProRes422 `.mov`）：先执行头尾分片可读性验证，再通过 `-t 2 -c copy` 一次性提取 2 秒短片至本地临时目录，探针结束后即时彻底清理临时目录；
  - 终端输出与 JSON `input_source` 完整记录来源类型、SMB 方言、认证状态、分片传输模式、分片数、耗时与探测到的真实流列表（`detected_streams`）。

### 3. 音频容器内嵌封面图（`attached_pic` / 音频 + 图像）预检支持
- 动态读取 FFmpeg muxer 的 `Default video codec` 与 MIME 信息：对于原生支持封面图的音频格式（如 `flac`、`mp3`、`m4a`/`ipod`、`mka`/`matroska`、`wma`/`asf` 等），自动识别 `audio + image` 能力；
- 支持 `preflight --format flac --codecs flac+mjpeg,flac+png`、`preflight --format mp3 --codecs libmp3lame+png,libmp3lame+mjpeg` 以及 `--format flac --all`（单图像编码器自动搭配默认音频编码器并以 `-disposition:v:0 attached_pic` 封装）；
- 搭配 `--input` 传入带封面图的真实音频文件（如含 `audio:flac` + `image(attached_pic):mjpeg` 的 `.flac`）时，自动映射并转码真实音频流与封面图像流，经 `ffprobe` 与双路 `ffmpeg -xerror`（音频 `volumedetect` + 封面图帧解码）严格校验。

### 4. 引入活跃 Go 工具库与 HTTP/3（QUIC）自动回退传输
- 引入 3 个近 6 个月内持续发版、纯 Go（`CGO_ENABLED=0`）且与 GPL-3.0 兼容的依赖：
  - `mvdan.cc/sh/v3 v3.15.0`（BSD-3-Clause）：Shell 级 FFmpeg 命令分词；
  - `github.com/alitto/pond/v2 v2.7.3`（MIT）：有界并发池，用于 `capabilities check-args` 并发检查与 SMB 分片读取；
  - `github.com/quic-go/quic-go v0.66.0`（MIT）：在 `internal/infra/netpolicy/http3.go` 为直连 HTTPS `GET`/`HEAD` 请求提供 **HTTP/3（QUIC）自动回退 HTTP/2 / HTTP/1.1** 传输（代理、回环地址与 `OMF_DISABLE_HTTP3=1` 时自动绕过，单次失败自动缓存主机降级）。

### 5. 便携压缩包内置完整手册与文档
- 更新 `.goreleaser.yaml` 与 `.github/workflows/release.yml` 守卫检查：便携压缩包（`.zip` / `.tar.gz`）现在自动包含：
  - 根目录：`one-more-ffmpeg[.exe]`、`LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`
  - `docs/`：`USAGE.md`、`HOWTO.md`、`CHANGELOG.md`、`release-v1.3.0-pre7.md`
  - `man/`：`one-more-ffmpeg.1`
- 裸二进制文件名（`one-more-ffmpeg-v1.3.0-pre7-<os>-amd64[.exe]`）保持不变，100% 兼容 `one-more-ffmpeg update --prerelease --apply` 自更新。

## 后续演进与分支策略

- **`v1.3.0` 稳定化阶段（功能冻结）**：自 `v1.3.0-pre7` 起至 `v1.3.0` 正式版发布期间**不再引入新功能**，专注于 Bug 修复、边界条件完善与诊断日志输出优化，方便排错与稳定交付；
- **`1.3.x` 分支**：面向 `v1.3` 系列的向后兼容新功能增量迭代；
- **`1.4` 分支**：承载大功能与破坏性变更（Breaking Changes）。

## 产物与校验

- 裸二进制：`one-more-ffmpeg-v1.3.0-pre7-windows-amd64.exe`、`one-more-ffmpeg-v1.3.0-pre7-linux-amd64`（`GOAMD64=v2`）
- 便携压缩包（含 `docs/` 与 `man/` 手册）：`one-more-ffmpeg-v1.3.0-pre7-windows-amd64.zip`、`one-more-ffmpeg-v1.3.0-pre7-linux-amd64.tar.gz`
- 校验与供应链：`SHA256SUMS.txt`、Syft SPDX SBOM（`*.spdx.json`）及 GitHub Build Provenance Attestation
