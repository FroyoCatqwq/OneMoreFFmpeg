# OneMoreFFmpeg v1.3.0-pre8（Prerelease）

> `v1.3.0` 第八批预览版（Prerelease）。聚焦帮助标志解析修复、`preflight` 状态/标签过滤与真支持（`verified`）区分、AVS2 10-bit 输入解码体检归因、已认证 Windows SMB UNC 路径与 SMB 网络条件门禁、全命令实验性管道友好化（`--compact` + `SIGPIPE`/`EPIPE` 优雅退出，方便对接 `jq` / `ripgrep`）、移除 `capabilities check-args --file` 安全加固，以及 Go（`testing/synctest`）与 Python E2E（`anyio` / `hypothesis` / `pydantic` / `pytest-rerunfailures`）异步并发与属性测试扩充。

## 主要变更

### 1. 全局修复 `--help` / `-h` / `--usage` / `--in-detail-usage` 被误解析为参数值
- 修复 `preflight --scope hardware --input --usage`、`preflight --input --help`、`download --provider --usage`、`capabilities --help-topic --help` 等任意带值标志后紧跟帮助选项时，帮助选项被吞作参数值而报 `OMF-E7005` 的问题；
- `normalizeHelpArgs` 统一将前导/尾随在未完成参数后的 `--help`/`-h` 规整到对应一级/二级命令帮助；需要传字面值 `--usage` 时仍可通过 `--input=--usage` 或 `--` 显式传递。

### 2. `preflight` 状态与标签双过滤（`--status` / `--tag`）及 `verified`（真支持）标识
- 新增 **`--status`**（逗号分隔或可重复）：支持 `supported`（支持）、`verified`（真支持：通过完整解码回环或 `--verify-play` 实测验证）、`declared_but_failed`（有能力没法用，别名 `failed`）、`not_declared`（不可用，别名 `unavailable`）、`skipped`（跳过）；
- 新增 **`--tag`**（逗号分隔或可重复）：支持 `hwaccel`、`video`、`audio`、`image`、`subtitle`、`decoder`、`filter`、`encoder`、`format`；
- JSON `onemoreffmpeg.preflight/v1` 向后兼容新增可选字段 `verified`、`summary.verified`、`status_filter`、`tag_filter`、`unfiltered_total`；过滤后命中缓存秒返回且保持 `summary` 与返回条目一致。

### 3. 输入流 1 帧解码体检与 AVS2 10-bit（`libdavs2`）精准归因
- `preflight --input` 在 `ffprobe` 扫描后自动执行 1 帧视频解码与 0.2s 音频解码体检，识别 8-bit `libdavs2` 解码 10-bit AVS2 报 `Un-supported bit-depth 10 in this version` 等解码器位深限制，归类为 `decoder_bitdepth_unsupported`；
- 当输入流本身在当前 FFmpeg 下无法解码时，依赖该流的编码探测如实标记失败并归因为 `input_decode_failed`（不再误报为编码器 `unknown_error`），同时不影响纯 `hwaccel` 或健康音频流探测；
- 新增 `libxavs2` 编码器探针约束画像（8-bit `yuv420p` / 标准帧率）。

### 4. 已认证 Windows SMB UNC 路径支持与 SMB 网络条件健康门禁
- Windows `preflight --input` 现除映射盘符（如 `I:\...`）外，支持**已认证的 SMB2/SMB3 UNC 路径**（`\\server\share\...`），经零提权 Win32 API（`GetFileInformationByHandleEx(FileRemoteProtocolInfo)` + `NetUseGetInfo` / `NetUseEnum`）强制校验 SMB2/SMB3 且存在活跃认证会话，仍严禁 SMB1、Guest/匿名会话及未挂载 `smb://`；
- 新增 **SMB 网络条件健康门禁（`internal/feature/preflight/smb_health.go`）**：读取 SMB 素材前执行预热 + 5 次分散偏移延迟/抖动探针与吞吐实测，默认阈值 **0 丢包/超时、P95 RTT ≤ 150ms、RFC 样本间抖动 ≤ 80ms、吞吐 ≥ 5 MiB/s**（可通过 `--smb-max-rtt-ms` / `--smb-max-jitter-ms` / `--smb-min-mbps` 或 `OMF_SMB_*` 环境变量调整，不可绕过 SMB1/认证门禁）；不达标直接返回 `OMF-E1004` 禁止使用 SMB；分片复制亦增加单分片超时保护，防止网络中断挂起。

### 5. 实验性管道友好化与 `--compact` 输出（适配 `ripgrep` / `jq` / `awk`）
- 全局优雅处理 `SIGPIPE` / `EPIPE` / Windows `ERROR_BROKEN_PIPE`：被 `| rg -m 1`、`| head`、`| jq` 提前关闭管道时静默以退出码 `0` 退出，不再向 `stderr` 打印 `OMF-E7006`；
- 检测到 `stdout` 接管道（非 TTY）且未显式指定 `--log-level` 时自动静默 `preflight` 的 `stderr` 等待提示；
- 新增全局预览标志 **`--compact`**：输出无空行、去除前导缩进的紧凑文本行，便于直接管道对接 `ripgrep`/`grep`/`awk`（`--json` 本身为单行紧凑 JSON，可直接管道对接 `jq`）。

### 6. 安全加固：移除 `capabilities check-args --file`
- 鉴于从文件/标准输入批量读取命令字符串可能带来命令注入或任意文件读取风险，移除 `capabilities check-args` 的 `--file` 参数（仍保留位置参数与可重复 `--cmd` 并发校验）。

### 7. Go 与 Python E2E 测试扩充及 6 组真实 SMB 媒体库实测
- Go 测试新增 Go 1.27 标准库 `testing/synctest` 虚拟时钟测试、SMB 网络门禁/UNC/AVS2 位深/`--status`/`--tag`/`--compact`/断管测试；
- Python E2E 引入近 6 个月持续活跃维护的 `anyio>=4.16`、`hypothesis>=6.173`、`pydantic>=2.14` 与 `pytest-rerunfailures>=16.7`，强化结构化异步并发（`arun_many`）、Pydantic v2 契约模型校验与属性测试（`73 passed, 5 skipped` + Robot `5/5`）；
- 完成 6 组真实 SMB 3.1.1 素材实测（含内封 HDMV PGS MKV、外挂字幕 HEVC-10bit FLAC MKV 经 UNC `\\dh4300p-frcat\FroyoSMB\...`、DVD `VTS_02_1.VOB`、23 GiB 4K HDR BDRemux MKV、11 GiB 蓝光 `01049.m2ts` 与老格式 `.mpg`/`.avi`），全部校验通过且零临时目录残留。

## 校验与安装

- 从本 Release 下载对应平台的裸二进制或便携压缩包（`.zip` / `.tar.gz`，内含 `docs/` 离线手册与 `man/one-more-ffmpeg.1`）及 `SHA256SUMS.txt`；
- 已安装用户可直接运行 `one-more-ffmpeg update --prerelease --apply`（自更新后自动刷新已安装的 Shell 动态补全）。
