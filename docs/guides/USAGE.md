# OneMoreFFmpeg 使用教程

> **文档定位**：正式与进阶用户完整使用手册 · **适用版本**：`v1.4.0-pre10`（大功能冻结；稳定版 `v1.3.5`）
> **相关文档**：[`HOWTO.md`](HOWTO.md) · [`MIGRATION.md`](MIGRATION.md) · [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md) · [`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md)
>
> 全局速查可用 `one-more-ffmpeg --usage`（或 `--in-detail-usage`），按一级命令查看可用 `one-more-ffmpeg <cmd> --usage` 或 `one-more-ffmpeg --help <cmd>`；
>
> Linux / macOS 可通过 `man ./docs/reference/man/one-more-ffmpeg.1` 阅读 man 页。

## 1. 第一次使用注意

1. **写操作默认 dry-run**：
   - `install`、`uninstall`、`env set/unset/rollback`、`journal rollback`、`provider add`、`update` 都需要显式 `--apply` 才会修改文件；
   - `upgrade`（支持 `--check`/`--dry-run`/`--save-old`）、
     一键命令 `one-key-install-ffmpeg`（别名 `one-install`/`one-key-install`） / `one-key-uninstall-ffmpeg`（别名 `one-uninstall`/`one-key-uninstall`）与 `completion install|uninstall` 默认直接应用（均可加 `--dry-run` 预览）；
   - `download` 与能力缓存会立即写文件。
2. **输出分离原则与 v2 契约**：
   - 默认输出人类可读文本；传入 `--output-format json|ndjson|cbor|cbor-seq` 启用契约 v2（`omf.*/v2`）。
   - 历史 `--json`（v1）与 `--lae-compat` 已在 `v1.4.0-pre4` 移除。
   - 配合 `--detail`、`--where`（实验性，仅本机）、`--limit` / `--cursor` 与 `--output-file` 使用；日志与进度始终只写 stderr。
   - 如需配合 `jq`、`jid` 或 `ripgrep`（`rg`）处理输出，请自行安装并加入系统 `PATH`。
3. **按需查看可复现 FFmpeg 命令**：
   - 调用 `ffmpeg`/`ffprobe`/`ffplay` 的具体命令行默认不展示以保持输出整洁；
   - 开启日志（`--log-level info|debug|trace`）时会在 stderr 以结构化日志打印完整可复现命令（能力缓存命中也会记录）；
   - JSON 结果通过可选 `command_line` 字段提供可复现命令。除 `-buildconf` 外，所有底层 FFmpeg 调用统一附加 `-hide_banner`。
4. **零配置启动**：没有配置文件时使用内置默认值；启动时**不打印任何提示**，也不写标记文件。
5. **data root 路径**：
   - 由 `ONE_MORE_FFMPEG_HOME` 决定；
   - 未设置时 Windows 为 `%LOCALAPPDATA%\OneMoreFFmpeg`，Linux / macOS 为 `$XDG_DATA_HOME/onemoreffmpeg` 或 `~/.local/share/onemoreffmpeg`。
6. **许可证边界**：`nonfree` 构建必须显式 `--allow-nonfree`，且只在本机使用；不会随公开产物分发。
7. **事务日志与回滚**：写操作会写 journal；出问题先用 `journal list --output-format json` 找 ID，再 `journal rollback --journal <id> --apply --output-format json`。
8. **自更新与能力缓存**：
   - `update` 用于自更新 CLI 本身（默认严格只读检查，`--apply` 才替换，`--recover` 崩溃恢复，支持 `--prerelease` / `--channel stable|prerelease`）；
   - 能力缓存按 FFmpeg 二进制内容指纹失效，替换二进制后下次采集自动重建。
9. **网络、代理与自动重试**：
   - 网络下载支持 `--proxy`（HTTP/HTTPS/SOCKS5/SOCKS5H 或 `ONE_MORE_FFMPEG_PROXY`/`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`）、
     `[network].ca_path` 私密 CA 与 `--github-mirror`（默认 `auto` 直连失败自动回退动态测速镜像池，传 `fast` 实时探测公开镜像池并优选最快节点；同时支持 Windows/macOS 自动识别系统代理、Linux 读取 `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`）；
   - 内置基于 `hashicorp/go-retryablehttp` 的幂等 `GET`/`HEAD` 指数退避重试（绝不重试非幂等请求或安全拦截错误，多镜像回退保持即时切换）。
10. **自适应进度条与日志**：TTY 显示动画进度条（`vbauerster/mpb/v8`，含百分比、速率与 ETA），CI / 输出重定向显示纯文本阶段日志，结构化输出与 `--quiet` 不渲染；进度与日志始终只走 stderr。
11. **5 种 Shell 动态自动补全**：内置 `completion install` 自动识别并配置 `bash`、`zsh`、`fish`、`pwsh`（PowerShell 7+）与 `powershell`（Windows PowerShell 5.1）全命令树动态补全，明确拒绝 `cmd`。

---

## 2. 快速开始（Windows / Linux / macOS）

GitHub Releases 同时提供**裸二进制**（兼容 `one-more-ffmpeg update` 自更新）与含许可证和离线文档的 **`.zip` / `.tar.gz` 便携压缩包**，
并附带 `SHA256SUMS.txt` 与 Anchore Syft 生成的 SPDX 2.3 SBOM（`*.spdx.json`）及 GitHub Build Provenance 证明。

### Windows (PowerShell, `amd64`)

```powershell
# 以下以 v1.4.0-pre10 为例（稳定版请将版本号替换为 v1.3.5）
.\one-more-ffmpeg-v1.4.0-pre10-windows-amd64.exe version
.\one-more-ffmpeg-v1.4.0-pre10-windows-amd64.exe detect
.\one-more-ffmpeg-v1.4.0-pre10-windows-amd64.exe capabilities                 # 自动发现并输出 19 项能力摘要
.\one-more-ffmpeg-v1.4.0-pre10-windows-amd64.exe capabilities --dir C:\ffmpeg --output-format json --detail compact
```

### Linux (`amd64` / `arm64`) 与 macOS 14+ Apple Silicon (`darwin/arm64`)

```bash
# ARM64 Linux 请替换为 linux-arm64；macOS Apple Silicon 请替换为 darwin-arm64
chmod +x ./one-more-ffmpeg-v1.4.0-pre10-linux-amd64
./one-more-ffmpeg-v1.4.0-pre10-linux-amd64 version
./one-more-ffmpeg-v1.4.0-pre10-linux-amd64 detect
./one-more-ffmpeg-v1.4.0-pre10-linux-amd64 capabilities                       # 自动发现并输出 19 项能力摘要
./one-more-ffmpeg-v1.4.0-pre10-linux-amd64 capabilities --ffmpeg /usr/bin/ffmpeg --output-format json --detail compact
```

> 下面示例均以已加入 PATH 的 `one-more-ffmpeg` 为例（未加入 PATH 时替换为可执行文件路径即可）。

---

## 3. 能力探测、参数诊断（`inspect`）与批量查询（`batch`）

所有 `capabilities` 子命令均支持 `--dir` / `--ffmpeg` / `--installation-id` 显式指定目标（未传时自动发现已验证安装），
并统一支持 `--cache-dir`、`--no-cache`、`--refresh`、`--probe-timeout <秒>`、`--raw` 与 `--output-format`。

完整契约与字段说明见 [`CAPABILITIES.md`](../reference/CAPABILITIES.md)。

### 3.1 全量摘要与 15 种单列表

支持全部 15 种单列表（既可用快捷子命令，也可用 `capabilities list <kind>` 或 `capabilities --only <kind>`）：`formats`、`encoders`、
`decoders`、`codecs`、`filters`、`hwaccels`、`protocols`、`bsfs`、`muxers`、`demuxers`、`devices`、
`pix-fmts`（`pixel_formats`）、`layouts`（`channel_layouts`）、`sample-fmts`（`sample_formats`）、`buildconf`。

```bash
one-more-ffmpeg capabilities                                       # 全量 19 项能力摘要（4 并发）
one-more-ffmpeg capabilities formats --match mp4                   # 查询封装/解封装格式（-hide_banner -formats）
one-more-ffmpeg capabilities formats --match jpg                   # 自动匹配 image2/mjpeg/jpeg_pipe 并输出编码器提示（支持 mkv/png/jxl/ts/wmv/rmvb/vtt/pgs 等）
one-more-ffmpeg capabilities formats --match jxl                   # 自动匹配 image2/jpegxl_anim/jpegxl_pipe 并提示 jpegxl / libjxl
one-more-ffmpeg capabilities encoders --match h264 --flags video   # 完整可读标志过滤（支持逗号 AND 组合与单字母简写，如 --flags V,F）
one-more-ffmpeg capabilities filters --flags Video,Timeline        # 滤镜支持 I/O 拓扑（Video/Audio/Source/Sink/Dynamic/V->V）+ TSC 组合过滤
one-more-ffmpeg capabilities pix-fmts --flags I,O,8-8-8            # 像素格式支持位深（8-8-8 / 10bit / 12bpp / 3ch）与单字母（I/O/H/P/B）过滤
one-more-ffmpeg capabilities sample-fmts --flags planar,32bit      # 采样格式支持 planar/interleaved/float/signed/unsigned/位宽过滤
one-more-ffmpeg capabilities --only encoders --output-format json                # 单列表 JSON（omf.capabilities/v2）

# 带原生列头的 3 类列表（pix-fmts / sample-fmts / layouts）：
one-more-ffmpeg capabilities pix-fmts                              # 默认直接输出含图例、列头与可读标志解释的完整表格
one-more-ffmpeg capabilities layouts --match 5.1                   # 过滤同时保留图例与表头
one-more-ffmpeg capabilities pix-fmts --raw                        # 加 --raw 切换为 FFmpeg 原生未展开原始表
one-more-ffmpeg capabilities sample-fmts --raw
```

### 3.2 常用参数清单（`options`）、单/多参数查询（`common-args`）与主题帮助（`topic`）

```bash
# 常用 CLI 参数分区清单（basic / long / full，默认 long）
one-more-ffmpeg capabilities options
one-more-ffmpeg capabilities options basic --match pix_fmt

# 常用参数精确查询（必须带前导 '-'；多参数同时支持 [-args1|-args2] 与 [-args1,-args2]；内置 -s/-i/-aq/-vsync/-no<bool> 隐藏参数兜底）
one-more-ffmpeg capabilities common-args -bufsize
one-more-ffmpeg capabilities common-args -s
one-more-ffmpeg capabilities common-args "[-bufsize|-crf]"
one-more-ffmpeg capabilities common-args "[-bufsize,-crf]"
one-more-ffmpeg capabilities common-args -c:v                      # 自动解释流限定符与别名（如 -vcodec）
one-more-ffmpeg capabilities common-args -crf --help-topic encoder=libx264
one-more-ffmpeg capabilities --help-topic common-args=-bufsize
one-more-ffmpeg capabilities topic -s                              # 以 '-' 开头自动路由至 common-args 查询

# 单组件 / 格式主题帮助（输出可读标志、缩进枚举可选值 values 与带锚点官方文档链接）
one-more-ffmpeg capabilities topic formats --match probesize       # AVFormatContext 通用格式选项
one-more-ffmpeg capabilities topic format=mp4                      # 自动合并 muxer=mp4 + demuxer=mp4 与 #mp4 锚点（亦支持 format=mkv/jpg/jxl/ts/vtt 等别名）
one-more-ffmpeg capabilities --help-topic formats=mp4 --match editlist
one-more-ffmpeg capabilities topic encoder=libopenh264
one-more-ffmpeg capabilities topic filter=scale --match matrix
one-more-ffmpeg capabilities --raw topic encoder=libx264           # 附带 FFmpeg 原始帮助文本
```

### 3.3 复合 FFmpeg 参数与滤镜链解析（`capabilities inspect`）

`capabilities inspect`（别名 `expr`，JSON 契约 `onemoreffmpeg.capability-inspect/v1`）可直接传入不带 `--` 的复合 FFmpeg 参数片段或单个带引号字符串，自动拆解滤镜链、校验选项与枚举值，并联动查询编码器/封装格式/位流滤镜/像素格式/硬件加速支持：

```bash
# 1. 复合滤镜链 + 编码器 + 容器 + 像素格式 + 码率一站式解析
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p -b:v 512k

# 2. 复杂多链与 pad 标签 / 实例名解析（支持 -af / -filter_complex）
one-more-ffmpeg capabilities inspect -filter_complex "[0:v]yadif=mode=send_frame[v0];[v0]scale@s1=1280:720[out]"

# 3. 滤镜参数误用严格诊断与跨滤镜反查（严格对齐真实 FFmpeg 行为）
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480:round=down
# -> crop 不含 round 参数：标记 found=false (invalid parameters)、发出 OMF-W1002，
#    并动态反查 fps 滤镜的 round=down (enum: down = 2) 给出修正示例：crop=640:480,fps=15:round=down

one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,round=down
# -> 误用 ',' 分隔滤镜选项时同样自动提示改为 ':' 或补上所属滤镜 fps=15:round=down

# 4. 机器可读 JSON 输出（供下游 Agent / LLM / 脚本消费）
one-more-ffmpeg capabilities inspect "-vf yadif,crop=640:480 -c:v libopenh264 -f mp4" --output-format json
```

### 3.4 全能力并发批量查询（`capabilities batch`）

`capabilities batch`（JSON 契约 `onemoreffmpeg.capability-batch/v1`）允许在一条命令内并发执行任意组合的列表、主题、常用参数、复合表达式或全量探测，底层使用 `errgroup` 控并发、`singleflight` 对重复在途查询自动去重，并严格保持输入顺序：

```bash
# 1. 位置速写（支持逗号批量展开，同时保留 demuxer=mov,mp4 等名称内逗号）
one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,decoder=wmv3

# 2. 显式前缀混排（支持 list: / topic: / options: / common-args: / inspect: / all；多参数方括号同时支持 `|` 与 `,` 分隔）
one-more-ffmpeg capabilities batch list:encoders,formats topic:format=mp4 "common-args:[-bufsize|-crf]" "inspect:-vf yadif,crop=640:480"

# 3. 可重复标志写法（适合脚本拼装，避免位置参数歧义）
one-more-ffmpeg capabilities batch \
  --list encoders,formats \
  --topic encoder=libx264,format=mp4 \
  --options basic \
  --common-args "[-bufsize|-crf]" \
  --inspect "-vf yadif,crop=640:480,fps=15:round=down" \
  --match h264 \
  --output-format json

# 4. 错误策略：默认容忍局部失败并在 items[].error 返回；传入 --fail-fast 遇首个失败即中止
one-more-ffmpeg capabilities batch encoders,invalid-kind --output-format json
one-more-ffmpeg capabilities batch encoders,invalid-kind --fail-fast --output-format json
```

### 3.5 本机硬件配置探测（`hardware`）

`one-more-ffmpeg hardware`（JSON 契约 `onemoreffmpeg.omf.hardware/v2`）无需 CGO、无需依赖外部 CLI，
直接采集本机 CPU/SIMD、内存、核显/独显（在 Windows 上通过 WDDM `D3DKMT` 内核级查询过滤 IDDCX 间接显示镜像与纯显示适配器并采信真实 PCI BDF / Hybrid 标志，在 macOS Apple Silicon 上通过 `system_profiler` 与 `VideoToolbox.framework` 识别 GPU 与硬件编码能力，同时过滤 QEMU/VirtIO、VMware、VirtualBox、Microsoft Basic Render 等虚拟适配器，在无 NUMA 节点的虚拟机上保持零 stderr 噪音）、Linux DRM 权限与 NVML/CUDA/VAAPI/Vulkan/VideoToolbox 运行时库：

```bash
one-more-ffmpeg hardware                        # 输出本机硬件画像（默认过滤虚拟渲染器）
one-more-ffmpeg hardware --include-virtual      # 包含软件/虚拟渲染适配器
one-more-ffmpeg hardware --no-runtime-probe     # 跳过动态库探测（仅硬件与系统信息）
one-more-ffmpeg hardware --output-format json                 # 输出结构化 omf.hardware/v2 JSON
one-more-ffmpeg --log-level info hardware       # 在 stderr 查看全部系统调用/sysfs/dlopen/DXGI 探测日志
```

### 3.5.1 并发 FFmpeg 命令预检与纠错建议（`capabilities check-args`）

`capabilities check-args`（别名 `check`，JSON 契约 `onemoreffmpeg.capability-check-args/v1`）支持对完整或部分 FFmpeg 命令执行**并发静态能力分析 + 默认实时短链实测预检**（`--static-only` 可仅跑静态校验），
精准指出拼写错误、参数位置放错（如 `-hwaccel` 置于 `-i` 后）、滤镜选项错误、编码器专属参数不兼容与容器/编码不匹配，并输出可直接复用的 `suggested_command`：

```bash
# 单条部分参数或完整命令校验
one-more-ffmpeg capabilities check-args -vf yadif,crop=640:480,round=down
one-more-ffmpeg capabilities check-args "ffmpeg -i in.mp4 -c:v flv -c:a aac out.mp4"

# 并发校验多条命令（--cmd 可重复；不提供 --file 以防范命令注入）
one-more-ffmpeg capabilities check-args --concurrency 4 \
  --cmd "ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4" \
  --cmd "ffmpeg -i in.mp4 -hwaccel cuda -c:v libx264 out.mp4" \
  --cmd "ffmpeg -i in.mp4 -c:v libopenh264 -preset fast out.mp4"
one-more-ffmpeg capabilities check-args --static-only --output-format json \
  --cmd "ffmpeg -i in.mp4 -c:v libx264 out.mp4" \
  --cmd "-vf yadif,crop=640:480,round=down" | jq '.data.results[] | {valid, suggested_command}'
```

### 3.6 10 帧短链实测预检与真可播输出格式验证（`preflight`）

`one-more-ffmpeg preflight`（JSON 契约 `onemoreffmpeg.preflight/v1`）默认使用零外部文件的 **10 帧高噪 YUY2 视频 / 0.4s 高音（1760Hz）音频**（静态图 1 帧）短链实测，
也支持通过 `--input <path>` 指定**本地素材、已挂载认证 SMB2/SMB3 盘符/挂载点（Linux `mountinfo`、macOS `smbutil statshares`、Windows WNet/SMB3）或已认证 Windows SMB2/SMB3 UNC 路径（`\\server\share\...`）**（严格拒绝 SMB1、未认证 Guest 与未挂载 `smb://`；
读取前自动执行 SMB 网络质量健康门禁，0 丢包/P95 RTT ≤ 150ms/抖动 ≤ 80ms/吞吐 ≥ 5 MiB/s，不达标即以 `OMF-E1004` 禁止使用 SMB；
暂存后自动执行 1 帧视频 / 0.2s 音频解码体检，精准归因如 8-bit `libdavs2` 无法解码 10-bit AVS2 等输入流限制）。

所有编码器（视频 / 音频 / 图像 / 字幕，含 macOS `*_videotoolbox`）均动态从当前 FFmpeg 构建推导，
支持 **`--status`**（`supported` / `verified` 真支持 / `declared_but_failed` / `not_declared` / `skipped`）与 **`--tag`**（`hwaccel` / `video` / `audio` / `image` / `subtitle` / `decoder` / `filter` / `encoder` / `format`）双过滤，
并支持全命令实验性 **`--compact`** + 优雅 `SIGPIPE`/`EPIPE` 管道输出直接对接 `jq` / `ripgrep`：

> **必填参数规则**：直接运行无参数的 `one-more-ffmpeg preflight` 或仅传 `one-more-ffmpeg preflight --format <fmt>` 将直接返回 `OMF-E7001`，
> 必须显式指定 `--all`、`--scope hardware`、`--codec`、`--codecs`、`--decoder`、`--hwaccel`、`--filter` 等目标参数。
> **真画/真声/真字幕、
> 分级内容指纹与临时文件清理**：所有 `--format` 探测默认执行 **`ffprobe`（校验流数、编码族一致、分辨率与可读帧/包数 > 0）+ `ffmpeg -xerror` 完整解码回环（视频 `blackdetect` 防黑屏、音频 `volumedetect` 防静音/0 采样、软字幕 `go-astisub` 抽取或位图 `overlay` 显画校验）**；
>
> 可通过 `--subtitle-mode soft|burn|both|none` 与 `--subtitle-format auto|srt|ass|vtt|pgs|dvdsub|dvbsub` 组合验证外嵌软字幕与压制硬字幕（经 `subtitles`/`ass`/`overlay` + `psnr` 像素差异校验，覆盖 SRT/ASS/WebVTT/mov_text/蓝光 HDMV PGS/DVD `dvdsub`/DVB `dvbsub`）；
>
> 可选 `--verify-play` 追加无头 `ffplay` 实播校验。
>
> 单探针验证后立即删除临时文件并自动清扫超过 1 小时的残留目录；耗时超过 **2 秒** 时自动向 `stderr` 输出等待提示（`--quiet` 可静默，结构化输出下 `stdout` 保持纯净）。
>
> 每项结果输出 `verification_stage` 与分级内容缓存指纹 `fingerprint_strength`。

```bash
# 全量实测：--all 探测当前 FFmpeg 声明的全部非实验性编码器（video/audio/image/subtitle）+ hwaccels
one-more-ffmpeg preflight --all
one-more-ffmpeg preflight --all --media-type video,audio        # 按媒体类型筛选（video/audio/image/subtitle 任选组合）
one-more-ffmpeg preflight --scope hardware                      # 全部已声明硬件后端与硬件编码器

# 按真实 FFmpeg 编码器名称实测：--codec 查单个，--codecs（别名 --encoder）查多个或 all
# 对有特定分辨率/帧率/码率/像素格式/色彩空间/采样率/位图字幕要求的编码器自动自适应探测并附带 note 说明：
one-more-ffmpeg preflight --codec h264_nvenc
one-more-ffmpeg preflight --codecs h261,h263,h263p,mpeg1video,mpeg2video,libvvenc,libx264rgb,prores_ks,dvvideo,dnxhd,libopenh264,g723_1,libopencore_amrnb,sbc,ac3,dvdsub,dvbsub,xsub
one-more-ffmpeg preflight --decoder h264_cuvid,h264 --filter bwdif_cuda,yadif
one-more-ffmpeg --raw preflight --codec av1_vulkan --no-cache   # 附带完整 FFmpeg 原始 stderr（识别 lavapipe 等软 Vulkan 限制）

# 输出格式 × 编码器兼容性短链实测（--format 必须搭配 --codec / --codecs / --all）
# 支持真实 FFmpeg muxer 以及常见图像/容器扩展名（jpg、png、bmp、mkv、ts、m4a、vtt 等自动映射并校验编码族）
# 默认执行 ffprobe + ffmpeg 真画/真声/软字幕解码回环；加 --verify-play 追加无头 ffplay 实播校验
one-more-ffmpeg preflight --format mp4 --codecs libx264+libmp3lame,mpeg1video+mp2,libx264+aac,flv+aac --verify-play
one-more-ffmpeg preflight --format mp4 --all --media-type video,audio
one-more-ffmpeg preflight --format mp4 --codec libx264 --subtitle-mode burn --subtitle-format ass         # 验证 ASS 压制硬字幕（libass + PSNR 像素差异）
one-more-ffmpeg preflight --format matroska --codec libx264 --subtitle-mode both --subtitle-format pgs    # 验证蓝光 HDMV PGS 软字幕 + 位图压制
one-more-ffmpeg preflight --format matroska --codec libx264 --subtitle-mode both --subtitle-format dvdsub # 验证 DVD dvdsub 软字幕 + 位图压制
one-more-ffmpeg preflight --format matroska --codec libx264 --subtitle-mode both --subtitle-format srt    # 验证 SRT 软字幕抽取 + 压制硬字幕
one-more-ffmpeg preflight --format rm --all                     # 仅保留真实可解码播放的 RealMedia 编码器（rv10/rv20/ac3/aac/real_144）
one-more-ffmpeg preflight --format webp --all                   # 终端默认只展示 supported，折叠不兼容计数（`--raw` / `--output-format json` 保留全量）
one-more-ffmpeg preflight --format jpg --all                    # 自动通过 image2 (.jpg) 校验 mjpeg 编码族
one-more-ffmpeg preflight --format png --codec png
one-more-ffmpeg preflight --format mp3 --all                    # 探测音频编码器 + 内嵌封面图（attached_pic）图像编码器
one-more-ffmpeg preflight --format flac --codecs flac+mjpeg,flac+png                              # 音频 + 封面图双路真解校验
one-more-ffmpeg preflight --scope hardware --status verified --tag hwaccel,video   # 按状态与标签过滤（命中缓存即时返回）
one-more-ffmpeg preflight --format flac --codecs flac+mjpeg --input "\\server\share\track.flac"   # 支持已认证 Windows UNC（含网络健康门禁）
one-more-ffmpeg preflight --format mp4 --codecs libx264+aac --input "I:\影视库\prores.mov" --chunk-size-mib 4 --smb-max-rtt-ms 150 --smb-min-mbps 5
one-more-ffmpeg --compact preflight --scope hardware --status verified | rg nvenc                 # 管道对接 ripgrep / jq（非 TTY 自动静默等待提示）
one-more-ffmpeg preflight --format srt --all                    # 仅探测字幕编码器

# 完整指令与系统探测日志（stderr 输出工具名、阶段、完整命令、退出码与耗时）
one-more-ffmpeg --log-level info preflight --format mp4 --codec libx264 --verify-play
```

---

## 4. 默认官方 provider + 自定义 provider

`resolve` 不带 `--provider` 时在 Windows/Linux 默认使用内置 **official** provider（自动匹配 `win64` / `linux64` / `linuxarm64`），
在 macOS 14+ Apple Silicon 默认使用内置 **martin-riedl** provider（`macos-arm64` GPLv3 静态构建；Linux 亦可通过 `--provider martin-riedl --allow-nonfree` 选用）。

默认拉取每日构建版（`--track daily`），
也可通过实验性 `--track stable` / `--release-line stable|n9.1` 拉取上游稳定版（每日构建版与稳定版严格互斥、不可共存：已装对立轨道时 `one-install`/`install` 会在下载前直接报错 `OMF-E7001`，需通过 `upgrade --track <daily|stable>` 切换或先 `one-uninstall`）。

`install`/`one-install`/`upgrade` 严格校验 `--target` 与当前宿主机架构一致（`OMF-E3003`），跨平台下载请使用 `resolve`/`download`。

系统要求请查看上游 README / 页面（warning 会给出链接）。

```powershell
one-more-ffmpeg resolve --output-format json | Out-File -Encoding utf8 .\release.json
one-more-ffmpeg resolve --track stable --output-format json | Out-File -Encoding utf8 .\release-stable.json
```

也可以注册自己的 URL + SHA-256（直链模式）或自建索引目录（目录模式，支持 http/https，`official`、`martin-riedl` 与 `custom` ID 保留不可用）：

```powershell
one-more-ffmpeg provider add --id my-ffmpeg --url https://example.invalid/ffmpeg.zip --sha256 <64位SHA256> --apply --output-format json
one-more-ffmpeg provider add --id my-mirror --mode directory --name ffmpeg --url https://example.invalid/ffmpeg/ --apply --output-format json
one-more-ffmpeg provider list --output-format json
```

自定义来源的版本与资产完全由你提供的 URL 决定。`nonfree` 变体需 `--allow-nonfree`，且只能本地使用、不可再分发。

---

## 5. 解析、下载、安装（与一键命令）

```powershell
one-more-ffmpeg resolve --provider my-ffmpeg --target win64 --output-format json |
  Out-File -Encoding utf8 .\release.json
one-more-ffmpeg download --release .\release.json --output-format json
one-more-ffmpeg install --release .\release.json --output-format json
one-more-ffmpeg install --release .\release.json --apply --emit-trio-lock --output-format json

# 或一条命令完成默认安装与 PATH 配置（别名 one-install；若托管目录已为最新版则跳过重装）：
one-more-ffmpeg one-install

# 下载前并发真实吞吐测速（128 KiB Range GET），自动优选最快的动态镜像：
one-more-ffmpeg one-install --speed-test

# 如需走 SOCKS5 代理、按延迟探测动态镜像池或调整慢速切源阈值（默认 512 KiB/s，0 关闭）：
one-more-ffmpeg --proxy socks5://127.0.0.1:1080 --github-mirror fast one-install --min-speed 512

# 管理员 / root 提权后，受控覆盖系统级 ffmpeg / ffprobe / ffplay（替换前自动备份至 journal，失败自动回滚）：
one-more-ffmpeg one-install --system --authorize-system --overwrite-system-ffmpeg
# 若目标目录属于受保护 OS/包管理器路径（如 /usr/bin、/opt/homebrew/bin、C:\Windows\System32），需额外显式传入 --force
```

PowerShell 7 推荐 `Out-File -Encoding utf8`；PowerShell 5 的 `>` 会生成 UTF-16LE，程序也能读取，但建议显式指定编码。

`install --apply` / `one-install` 的完整执行链路：

1. **幂等跳过**：检测是否已安装相同最新 `AssetSHA256`（已安装且健康时直接跳过下载与解压，传 `--force` 可强制重装）。
2. **动态镜像与续传**：无硬编码第三方镜像，运行时从 Hiwiki（Brotli）与 Akams（Next.js）动态获取活节点；传 `--speed-test` 可先跑 128 KiB 真实吞吐测速；支持 `Ctrl+C`/断流保留 `.part` 断点续传与 `<512 KiB/s` 自动切镜像续传。
3. **单遍校验与高速解压**：单遍拷贝校验归档 SHA-256，随后纯 Go 高速安全解压（512 KiB 缓冲、`klauspost/compress`、并发 zip 解包，支持 256 MiB+ 字典 `.tar.xz`）。
4. **原子切换与环境集成**：O(1) 移入 `bin/` 并并发校验 `ffmpeg` / `ffprobe` → 写 `install.json` → 切换 `current`（Windows junction，Linux/macOS symlink）→ 写 journal → **默认自动配置多 Shell 环境变量与 PATH**（传 `--no-env` 或 `--no-current` 可跳过）。
5. **可选覆盖系统三件套**：传入 `--overwrite-system-ffmpeg`（须配合 `--system --authorize-system` 且具备真实 Administrator/root 权限）时，会先将既有系统 `ffmpeg`/`ffprobe`/`ffplay` 备份至 `<DataRoot>/backups/system-overwrite-<journalID>` 并写入事务日志，再原子替换；失败自动还原。

国内用户如遇 `api.github.com` 限流可配置 `GITHUB_TOKEN`/`GH_TOKEN` 或 `--proxy`。

---

## 6. 环境配置、健康检查与 5-Shell 动态自动补全

### 6.1 环境集成与体检

```powershell
one-more-ffmpeg env status --output-format json
one-more-ffmpeg env set --output-format json            # dry-run 预览
one-more-ffmpeg env set --apply --output-format json
one-more-ffmpeg doctor --output-format json
one-more-ffmpeg doctor --strict --output-format json    # 不健康时返回 OMF-E6006 并退出 1
```

Windows `env set` 写 `HKCU\Environment`（包含 `<data-root>\current\bin` 与 `one-more-ffmpeg` 所在目录，并在 NTFS 卷上为带版本后缀的 exe 创建原子受管 `one-more-ffmpeg.exe` 硬链接并清理旧版受管 `.cmd`；非 NTFS 卷优雅回退 `.cmd`）并广播 `WM_SETTINGCHANGE`；

Linux/macOS 写 `~/.local/bin` shims（`ffmpeg`/`ffprobe`/`ffplay`/`one-more-ffmpeg`）并维护 `~/.profile`、`~/.bashrc`、
`~/.zshrc`、`~/.zprofile`、
`~/.config/fish/conf.d/onemoreffmpeg.fish` 托管块（`--no-shell-rc`、`--no-path`、`--no-variables`、`--lae-compat` 可控制内容）。

当前进程不会立即看到新的 PATH，请打开新终端。

`doctor` 默认退出 0，即使 `healthy=false`，脚本必须读取 `data.healthy`；加 `--strict` 后不健康会返回 `OMF-E6006` 并退出 1（报告在 `details.report`）。

系统级（全局）环境：`env set --system --apply` 写 Windows HKLM 系统环境或 Linux `/usr/local/bin` + `/etc/profile.d/onemoreffmpeg.sh` + `/etc/fish/conf.d/onemoreffmpeg.fish`（若存在 `/etc/zsh` 则含 `/etc/zsh/zshenv`）。

授权——以 Administrator/root 直接运行可放行；未提权时 dry-run 可加 `--authorize-system` 预览，但 `--apply` 必须真正提权（`--authorize-system` 只记录同意、不能替代提权），否则 `OMF-E6003`。

工具不会自动 sudo/提权；详见 [`SYSTEM_REQUIREMENTS.md`](../reference/SYSTEM_REQUIREMENTS.md)。

### 6.2 5 种 Shell 全命令树动态自动补全

仅支持 **`bash`、`zsh`、`fish`、`pwsh`（PowerShell 7+）、`powershell`（Windows PowerShell 5.1）**；明确拒绝 `cmd` 等未支持 Shell。

```bash
one-more-ffmpeg completion detect                    # 识别当前 Shell 与目标配置文件路径
one-more-ffmpeg completion install --dry-run         # 预览将要写入的补全启动块
one-more-ffmpeg completion install                   # 自动检测当前 Shell 并一键安装动态补全
one-more-ffmpeg completion install --shell zsh       # 显式指定 Shell（也可传 --path 自定义目标文件）
one-more-ffmpeg completion update                    # 刷新全部已安装托管块的 Shell 补全配置（别名 refresh）
one-more-ffmpeg completion pwsh                      # 直接打印动态补全脚本供手动集成
one-more-ffmpeg completion uninstall                 # 卸载受管补全启动块
```

动态补全在每次按 Tab 时实时回调 `one-more-ffmpeg --generate-shell-completion`，随 CLI 升级自动覆盖新命令与新参数，并支持：
- 全部根命令、子命令（含 `capabilities inspect`/`batch`/`formats`/`topic`/`common-args`、`completion update` 等）及叶子命令标志；
- 空格分隔（`--flag <val>`）与内联写法（`--flag=<val>`）值补全，
  涵盖 `--track`、`--channel`、`--provider`（含已注册的自定义 provider）、`--variant`、`--linkage`、`--target`、`--release-line`、`--mode`、`--license-hint`、`--scope`、`--media-type`、`--format`、`--codec`/`--codecs`/`--encoder`、`--shell`、`--only`/`--list`、`--help-topic`/`--topic`、`--options`、`--common-args`、`--inspect`、`--log-level`、`--github-mirror` 以及实时扫描出的受管 `--installation-id`。

> `one-more-ffmpeg update --apply` 在替换新版二进制后会自动调用新版本执行 `completion update`，刷新所有已安装托管块的 Shell 补全配置并输出当前 Shell 的 reload 提示（如需跳过可传 `--no-completion-refresh`）。

---

## 7. 升级、卸载与回滚

```powershell
one-more-ffmpeg upgrade --check                       # 仅检查是否有新版 FFmpeg
one-more-ffmpeg upgrade                               # 自动升级 FFmpeg 并删除上一版本
one-more-ffmpeg upgrade --save-old                    # 自动升级 FFmpeg 并保留上一版本
one-more-ffmpeg upgrade --track stable                # 从 daily 切换到上游稳定版（自动移除旧 daily；跨轨道禁止 --save-old）
one-more-ffmpeg upgrade --track daily                 # 从 stable 切换回每日构建版
one-more-ffmpeg uninstall --apply --output-format json              # 自动选中 current 或唯一托管安装
one-more-ffmpeg uninstall --current --unset-env --apply
one-more-ffmpeg uninstall --installation-id inst-... --apply       # 同时识别 detect 与 install 输出的 ID
one-more-ffmpeg uninstall --installation-id inst-... --purge --apply # 彻底删除，不进 quarantine
one-more-ffmpeg one-uninstall --output-format json                  # 一键卸载 + env unset（one-key-uninstall-ffmpeg 别名）
one-more-ffmpeg journal list --output-format json
one-more-ffmpeg journal rollback --journal journal-... --apply --output-format json
```

`upgrade` 默认自动继承当前受管安装的来源、轨道与变体（`provider`/`track`/`variant`/`linkage`/`target`，可显式传参覆盖），
严格校验 `--target` 与内置 provider 匹配当前宿主机平台（`OMF-E3003`），按“先下载校验 → 解压验证新三件套 → 原子切换 `current` 并刷新环境 → 再删除上一版本”顺序执行；

传入 `--track <daily|stable>` 可在下载前打印切换提示并跨轨道替换（跨轨道互斥，禁止同时传 `--save-old`，否则 `OMF-E7001`）；

同轨道传入 `--save-old` 可保留上一版本，传入 `--dry-run` / `--check` 仅预览不改动磁盘。

`uninstall` 默认把安装目录移到 `<data-root>/quarantine/<journal-id>/`（可用 `journal rollback` 完整恢复），加 `--purge` 可彻底删除释放磁盘空间；不会删除下载归档、provider 或非本项目管理目录。

除 `--root` / `--release` / `--provider --release-tag` 外，
还支持 `--current`、`--installation-id`（同时识别 `detect` 与 `install` 输出的 ID，并支持动态 Tab 补全）、以及省略定位参数时自动选中 active `current`（或唯一已安装目录）；

加 `--unset-env` 可清理托管的 PATH 与环境变量（卸载非 `current` 旧版本时自动保留激活环境）。

`journal rollback` 支持 `install`（含复用安装回滚）、`uninstall`（未 `--purge`）、`env-set`、`env-unset`。

---

## 8. 自更新、日志与进度条

```powershell
one-more-ffmpeg update --output-format json                    # 检查正式版（默认通道），严格只读
one-more-ffmpeg update --prerelease --output-format json       # 检查预览版与正式版（或 --channel prerelease）
one-more-ffmpeg update --apply --output-format json            # 下载+校验+替换
one-more-ffmpeg update --prerelease --apply      # 升级到最新预览版或正式版
one-more-ffmpeg update --recover --output-format json          # 崩溃恢复
one-more-ffmpeg download --release .\release.json --log-level debug --output-format json
```

`update` 默认严格只读 dry-run（人类输出与 `update --help` 同时附带更新日志与 Releases 链接，JSON 返回 `channel` / `prerelease` / `changelog_url` / `release_url`）；

默认对正式版仅检查稳定发布，对已安装的预览版自动跟踪更新预览版与正式版，也可显式传 `--prerelease` 或 `--channel stable|prerelease` 切换通道（按严格 SemVer 2.0.0 优先级比较，同号正式版优先于预览版）。

`--apply` 时按平台选裸二进制产物（完整支持 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`；下载使用连接阶段超时而不受 30 秒整包超时限制，并支持 `--proxy` 与 `--github-mirror` 回退）、校验 release asset 的 SHA-256，
成功后原子替换当前可执行文件（Windows 正在运行的可执行文件改名为 `.old` 并提交 `committed` 状态；若立即删除被系统锁定，会在下一次运行 `update --apply` 或 `update --recover` 时静默自动清理，不影响当前进度条完成行与退出；
且若同目录存在受管 Windows 别名/垫片，会同步刷新为原生 NTFS `one-more-ffmpeg.exe` 硬链接并清理旧版受管 `.cmd`）。

`--check` 与 `--apply` 互斥，`--prerelease` 与 `--channel stable` 互斥，`--recover` 不能与其它 update 标志同用；上述 4 个平台之外不支持自更新（`OMF-E3007`）。

返回 `onemoreffmpeg.update/v1` data schema，字段见 [`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md)。

日志：全局 `--log-level error|warn|info|debug|trace`（显式传入 `info`/`debug`/`trace` 或配置 `debug`/`trace` 时输出所执行的 `ffmpeg`/`ffprobe`/`ffplay` 命令行，预检缓存命中也会完整打印各 cached 校验阶段；`trace` 比 `debug` 更详细）、
`--quiet`（只留错误，优先于 `--log-level`，同时抑制命令日志与进度条）。

日志走 stderr（默认 `tint` 文本格式），`--output-format json` 模式下 stdout 仍只有结果信封。

配置优先级：**CLI 标志 > 环境变量 > 内置默认值**（`v1.4.0-pre5` 已移除旧版 `--config` / `config.toml`，详见 [`ENVIRONMENT.md`](../reference/ENVIRONMENT.md)）。

进度条：`download`、`install`、`upgrade`、`one-install` 与 `update --apply` 输出进度。

TTY 使用 `vbauerster/mpb/v8` 渲染动态进度条（百分比、速率 + ETA）；

在 CI（`CI` / `GITHUB_ACTIONS` / `GITLAB_CI`）、`TERM=dumb`、`NO_COLOR` 或非 TTY 输出重定向时改为阶段日志（`label: 25%` / `50%` / `75%` 与 `label: completed 100% (<size>)`，无控制字符）；

结构化输出与 `--quiet` 不渲染。进度只写 stderr。

---

## 9. v1.4 数据契约 v2 输出、流式帧与过滤分页（`--output-format`）

`v1.4` 引入了统一的数据契约 v2 输出管线，面向脚本、CI 管道与外部程序调用（历史 `--json` v1 与 `--lae-compat` 已于 `v1.4.0-pre4` 移除）：

| 全局标志 | 说明与取值 |
|---|---|
| `--output-format` | 输出线协议格式：`text`（默认）、`json`（单包 `omf.*/v2`）、`ndjson`（逐行流式帧）、`cbor`（RFC 8949 Core Deterministic CBOR）、`cbor-seq`（RFC 8742 流式 CBOR 序列） |
| `--detail` | 投影详细程度：`compact`（默认精简）、`standard`（标准字段）、`full`（完整字段；`preflight` 与 `capabilities check-args` 对 `raw_probe_stderr` 施加截断保护） |
| `--where` | **`[EXPERIMENTAL]`** 基于 `expr-lang/expr` 的全命令动态 JSON/NDJSON 过滤表达式（支持 `--output-format json\|ndjson` 搭配全部三档 `--detail compact\|standard\|full`，支持子字段、非布尔真值与管道/可选链/集合函数，如 `verify_commands`、`media_type == 'video'`、`any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends`） |
| `--limit` / `--cursor` | 列表类输出（如 `capabilities encoders`、`detect`、`hardware`、`preflight`）的分页条数与游标翻页 |
| `--output-file <path>` | 将本机 CLI 编码结果原子写入目标文件（临时文件 + rename）；交互式终端直接写二进制 `cbor` / `cbor-seq` 会返回 `OMF-E1001`，需改用管道或 `--output-file` |
| `--no-cache` | 跳过本地能力/探测缓存，强制实时探测 |

### 9.1 常用示例

```bash
# 1) 单包 JSON v2（顶层 schema 为 omf.<domain>/v2，内层 data 不再包含冗余 data.schema）
one-more-ffmpeg version --output-format json --detail compact
one-more-ffmpeg provider list --output-format json --detail standard
one-more-ffmpeg env status --output-format json --detail full
one-more-ffmpeg journal list --output-format json --detail standard

# 2) [EXPERIMENTAL] 条件过滤（支持 compact/standard/full 与子字段） + 游标分页
one-more-ffmpeg capabilities encoders --output-format json --detail standard --where "media_type == 'video'" --limit 10
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --detail full --where "verify_commands"
one-more-ffmpeg capabilities encoders --output-format json --limit 10 --cursor <next_cursor>

# 3) 流式帧（meta -> item... -> end，异常为 error 帧，seq 从 1 递增）
one-more-ffmpeg capabilities encoders --output-format ndjson --detail compact --limit 5
one-more-ffmpeg provider list --output-format cbor-seq --detail standard --output-file ./providers.cborseq

# 4) 参数静态校验 + v2 投影
one-more-ffmpeg capabilities check-args --cmd "ffmpeg -y -i in.mp4 -c:v libx264 out.mp4" --output-format json --detail standard

# 5) 人类可读文本视图（使用 --flags / --match / --status，支持 --detail / --limit / --cursor / --output-file；--where 仅限结构化 --output-format）
one-more-ffmpeg capabilities encoders --output-format text --detail full --flags Audio --limit 5
one-more-ffmpeg capabilities encoders --flags Audio --match aac --compact --limit 5
one-more-ffmpeg provider list --output-format json --detail full --where "id == 'official' && 'stable' in channels"
```

- **已接入完整 v2 投影器的命令**：`version`、`detect`、`validate`、`hardware`、`capabilities`（含全部 15 个快捷子命令与 `check-args`）、`preflight`、`doctor`、`provider list/add`、`env status/set/unset/rollback`、`journal list`、`update`；
  其中 `capabilities`、`detect`、`hardware`、`preflight`、`provider list`、`journal list`、`capabilities check-args` 均支持逐条流式帧输出。
- **正式契约规范与校验**：JSON Schema Draft 2020-12 位于 `internal/core/contractv2/schema/{envelope_v2,stream_frame_v2}.schema.json`，RFC 8610 CDDL 位于 `internal/core/contractv2/cddl/contract_v2.cddl`，跨语言黄金测试向量位于 `internal/core/contractv2/testdata/vectors_v2.json`。
- **可选外部工具**：核心功能零外部依赖；若需在命令行用 `jq` 或 `ripgrep`（`rg`）二次检索输出，请自行手动安装并加入系统 `PATH`。

### 9.2 `[EXPERIMENTAL]` `--where` 动态过滤速查表

`--where` 当前为实验性功能，定位是**条件过滤器（类似 SQL `WHERE`）**：

- 只决定保留哪些数组项或整份文档是否匹配，**不会裁剪字段结构**（提取单个字段请用管道接 `jq`）。
- 适用于所有 v2 命令的 `--output-format json|ndjson` 与全部三档 `--detail`（默认 `compact`）。
- `text` / `cbor` / `cbor-seq` 下传入 `--where` 返回 `OMF-E1001`（人类模式请改用 `--match` / `--flags` / `--status`）。
- 复合对象（如 `hardware`、`preflight`）支持元素级过滤与文档级判定；不命中时返回 `"data": null`。
- 完整语法、边界说明与排错见 [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)。

| 命令（不限于下表，所有 v2 命令均支持） | 典型字段（随 `--detail` 实际 JSON 动态可见） | 常用 `expr` 示例 |
|---|---|---|
| `capabilities <kind>`（含 15 个子命令） | `compact`: `name, kind, hwaccel`；`standard`: +`media_type, hardware, description`；`full`: +`flags, raw_line` | `media_type == 'audio'`、`media_type == 'video' && hwaccel`、`name contains '264'` |
| `capabilities check-args` | `index`, `command`, `valid`, `static_valid`, `probe_status`, `mode`, `probe_duration_ms` | `!valid`、`probe_status == 'failed'`、`command contains 'libx264'` |
| `provider list` | `id`, `repository`, `channels`, `variants`, `linkages`, `redistributable` | `id == 'official'`、`'stable' in channels`、`(channels \| len() >= 2)` |
| `detect` | `id`, `version`, `status`, `ffmpeg`, `ffprobe`, `ffplay`, `root_dir`, `sources`, `fingerprint` | `status == 'ok'`、`'path' in sources`、`version contains '8.'` |
| `hardware`（完整文档路径 + GPU 简写） | 文档：`host`, `cpu`, `memory`, `gpus`, `candidate_backends`, `runtimes`, `collected_at`；GPU 简写：`index`, `name`, `vendor`, `kind`, `dedicated_vram_mib`, `driver_version`, `accessible` | `any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends`、`cpu.physical_cores >= 8 && 'AVX2' in cpu.simd`、`dedicated_vram_mib >= 4096` |
| `preflight`（`checks`、`format_probes` 与子字段） | `kind`, `name`, `backend`, `declared`, `verified`, `status`, `failure_reason`, `format`, `encoders`, `media_types`, `codec_key`, `verify_commands` | `verify_commands`、`any(verify_commands, .phase == 'decode')`、`format == 'avi' && 'libx264' in encoders` |
| `validate` / `doctor` / `version` / `env status` | 按对应命令实际 JSON 顶层或项字段动态绑定 | `ok == false`、`os == 'windows' && version startsWith '1.4'`、`path_contains_current` |
| `journal list` | `id`, `action`, `status`, `target`, `created_at`, `updated_at` | `status == 'pending'`、`action == 'install'` |

### 9.3 Connect-RPC v2 服务与客户端（`serve` / `client`，`[EXPERIMENTAL]`，`v1.4.0-pre7+`）

> 实验性功能（协议 `omf.rpc/v2`，支持 JSON / CBOR 与 TLS 1.3 HTTP/3 → HTTP/2 → HTTP/1.1 自动回退），完整协议与参数参考见 [`RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md)。

Windows 与 Linux 支持启动常驻 Connect-RPC v2 服务，供本机跨用户或跨机器客户端调用；macOS 仅作为 `client` 使用。

```bash
# 1) 启动本地 IPC 服务（默认：Windows Named Pipe / Linux UDS，跨用户可连）
one-more-ffmpeg serve

# 2) 启动 TLS 1.3 服务（HTTP/3 + HTTP/2 + HTTP/1.1，自签证书开发测试并导出 CA）
one-more-ffmpeg serve --listen https://127.0.0.1:18443 --tls-self-signed --tls-ca-out ./omf-ca.pem

# 3) 通过 client 调用（自动 H3 -> H2 -> H1.1 回退，可选 --rpc-codec cbor）
one-more-ffmpeg client --endpoint https://127.0.0.1:18443 --tls-ca ./omf-ca.pem ping
one-more-ffmpeg client --endpoint https://127.0.0.1:18443 --tls-ca ./omf-ca.pem --rpc-codec cbor exec -- version
one-more-ffmpeg --limit 5 client --endpoint https://127.0.0.1:18443 --tls-ca ./omf-ca.pem exec --stream -- capabilities encoders

# 4) 开发/内网明文 HTTP/1.1+h2c（无 TLS、无鉴权，切勿暴露公网）
one-more-ffmpeg serve --listen http://127.0.0.1:18080 --insecure-http
```

---

## 10. Linux man 页

```bash
man ./docs/reference/man/one-more-ffmpeg.1
# 或安装后
sudo cp docs/reference/man/one-more-ffmpeg.1 /usr/local/share/man/man1/
mandb 2>/dev/null || true
man one-more-ffmpeg
```

---

## 11. 故障排查

| 现象 | 处理 |
|---|---|
| `OMF-E7001` | 参数组合非法（如 `common-args` 漏传 `-`、`batch` 未传查询、互斥标志混用、`daily`/`stable` 对立轨道冲突、`martin-riedl` Linux 缺 `--allow-nonfree`、或 `completion` 检测到 `cmd`），看对应命令 `--help` |
| `OMF-E3003` | `install`/`one-install`/`upgrade` 指定的 `--target` 或内置 provider 与当前宿主机平台不匹配（跨平台下载请用 `resolve`/`download`） |
| `OMF-E7003` | JSON/schema 不匹配，检查 `--release` 文件编码与内容 |
| `OMF-E2005` | `--help-topic` / `topic` 不在安全 allowlist 内（如 `common-args` 漏了 `=<arg>`），改用合法主题如 `formats`、`format=mp4`、`encoder=libx264` |
| `OMF-W1002` | help topic 未命中、解析到未知行，或 `capabilities inspect` 检测到滤镜不支持的参数（例如 `crop=640:480:round=down`）；按输出中的 `hint` 与反查结果修正（如 `crop=640:480,fps=15:round=down`） |
| `OMF-E3007` | 当前平台不在受支持的 4 个自更新平台（`windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`）内，或 Release 资产解析失败 |
| `OMF-E3010` | `latest` 缺少 `release_id` / `published_at` / `asset_sha256` |
| `OMF-E4002` | 归档 SHA-256 与 pin 不一致；`update --apply` 也会校验资产 digest |
| `OMF-E5008` | 安装后三件套无法运行 |
| `OMF-E6003` | `--system` 或 `detect --scan` 全盘扫描需提权：Linux 用 `sudo`/root，Windows 用 Administrator/SYSTEM；或改用 `--scan --roots <具体目录>` |
| `OMF-E6007` | 试图删除/覆盖非本项目管理文件 |
| `OMF-E6009` | data-root 或能力缓存正被另一进程加锁，稍后重试 |
| `update` 显示无更新但版本确实落后 | 检查网络与 stderr 日志（`--log-level debug`）；如需跟踪预览版请加 `--prerelease` |
| `doctor healthy=false` | 查看 `checks[]` 中失败的项 |
| 能力检测结果疑似过时 | 确认是否替换过 FFmpeg 二进制；缓存按内容指纹自动失效，必要时加 `--refresh` |
| `journal_pending` 非空 | `journal list --output-format json` 后 `journal rollback --journal <id> --apply` 或人工确认 |
