# OneMoreFFmpeg v1.3.0-pre11（Prerelease）

发布日期：2026-12-17  
分支：`feat/v1.3`（第十一批 `v1.3.0` 预览版，能力过滤准确性与外部管道可靠性加固）

> **说明**：本版本为 `v1.3.0` 稳定化阶段预览版（Prerelease），针对真实 CLI 使用反馈集中修复 `capabilities formats --match` 扩展名探测盲区、全量 `capabilities <kind> --flags` 过滤缺陷，以及与 `jq`、`head`、`more`、`less`、`ripgrep`、`grep`、`awk`、`cut`、`time` 等外部命令串联时的管道兼容性与异常断管保护。

---

## 核心修复与改进

### 1. `capabilities formats --match` 常用格式别名探测与编码器提示
- 依据 FFmpeg 真实封装/解封装表及常见视频/媒体容器规范，新增覆盖主流视频容器、静态/动态图像、音频、字幕与裸码流的扩展名别名映射（`mkv`/`mka`/`mks`/`mk3d`、`jpg`/`jpeg`、`png`、`jxl`/`jpegxl`、`ts`/`m2ts`/`mts`、`mpg`/`vob`、`wmv`/`wma`、`rmvb`、`ogv`/`ogm`、`heic`/`heif`/`avif`、`vtt`/`ssa`/`pgs`、`y4m`/`h265`/`h266` 等）。
- 查询结果保留真实 FFmpeg `-formats`/`-muxers`/`-demuxers` 条目，同时在人类输出中展示 `hint:` 说明（JSON `onemoreffmpeg.capability-list/v1` 向后兼容新增可选字段 `match_hints[]`），明确指出实际使用的 muxer/demuxer 与典型编码器：
  - `capabilities formats --match jpg` → 命中 `image2` / `image2pipe` / `jpeg_pipe` / `mjpeg` / `mpjpeg`，提示 `muxer: image2 ... codec: mjpeg`
  - `capabilities formats --match png` → 命中 `apng` / `image2` / `image2pipe` / `png_pipe`，提示 `muxer: image2 ... codec: png`
  - `capabilities formats --match jxl` → 命中 `image2` / `image2pipe` / `jpegxl_anim` / `jpegxl_pipe`，提示 `codec: jpegxl / libjxl`
  - `capabilities formats --match mkv` → 命中 `matroska` / `matroska,webm` / `mkvtimestamp_v2`，提示 `muxer: matroska; demuxer: matroska,webm`
- `capabilities topic format=<alias>` 同步支持扩展名回退解析（如 `topic format=mkv` 自动合并 `muxer=matroska` + `demuxer=matroska` 并跳转 `#matroska` 官方文档锚点）。

### 2. 全能力 `capabilities <kind> --flags` 过滤重构
- **支持逗号分隔 AND 组合**：如 `filters --flags Video,Timeline`、`pix-fmts --flags I,O,8-8-8`、`codecs --flags Encoding,Video,Lossless`。
- **修复 `filters --flags Video` 返回 `0/N`**：`filters` 同步匹配流 I/O 拓扑（`Video`、`Audio`、`Source`、`Sink`、`Dynamic`、`V->V`、`A->A`、`|->V`、`V->|`）与 `Timeline`/`Slice`/`Command`（`T`/`S`/`C`/`TSC`）。
- **修复 `pix-fmts --flags 8-8-8` 返回 `0/N`**：`pixel_formats` 同步匹配精确位深模式（`8-8-8` 不再误命中 `8-8-8-8`）、单分量位深（`10bit`/`10`）、`12bpp`、`3ch`/`4ch` 及单字母 `I`/`O`/`H`/`P`/`B`。
- **修复 `encoders`/`decoders`/`codecs`/`formats`/`sample-fmts`/`layouts` 的 `--flags` 缺陷**：
  - 单字母与无点号简写（`F`/`E`/`V`/`H`/`L`/`X` 等）不再因位置解码失效；
  - `formats --flags muxing` / `E` 精确匹配 `Muxing supported`，不再误命中 `Demuxing supported`；
  - `sample-fmts` 支持 `planar`/`interleaved`/`float`/`signed`（不误命中 `unsigned`）/`unsigned`/`16bit`/`32bit`；
  - `layouts` 支持声道名（`LFE`、`FL`）与声道数（`2ch`、`6ch`、`8ch`）；
  - 无标志列类别（`hwaccels`、`bsfs`、`buildconf`）传入 `--flags` 明确返回 `OMF-E7001` 提示改用 `--match`，并更新 5 种 Shell 的 `--flags` 动态补全。

### 3. 外部命令与管道支持全面加固（`jq`/`head`/`more`/`less`/`rg`/`grep`/`awk`/`cut`/`time`）
- **下游断管即时取消（解决 `jq` 错表达式意外断管挂起）**：新增跨平台只读 stdout 管道监听器（Linux/Unix 使用 `unix.Poll(POLLERR|POLLHUP|POLLNVAL)`，Windows 使用 `NtQueryInformationFile(FilePipeLocalInformation)`）；当下游命令提前关闭管道（例如 `one-more-ffmpeg preflight --all --json | jq '.invalid['` 或 `| head -n 5`），立即取消 `ctx`、终止在途 FFmpeg 探测、清理临时文件并静默退出 `0`（`set -o pipefail` 下 `head`/`rg`/`less` 返回 `0`，`jq` 错表达式仍由 `jq` 返回非 0 退出码）。
- **全路径断管保护与零 stderr 污染**：引入 `output.PipeSafeWriter` 覆盖 `--help` 模板、`--usage`、`completion`、人类文本与 JSON 输出；修复 `writeFailure` 在 `--json` 报错叠加下游断管时向 stderr 误打印 `OMF-E7006: stdout JSON write failed` 的缺陷。
- **管道与分页器显示保护**：当 stdout 接入管道时自动抑制 `download`/`install`/`one-install`/`upgrade`/`update`/`preflight` 的交互式 stderr 进度条（避免干扰 `less`/`more` 终端画面，显式传 `--log-level` 仍可开启日志）；日志自动着色同步遵守 `NO_COLOR` 与 `TERM=dumb`。

---

## 升级与体验示例

```bash
# 从旧版预览版自更新至 v1.3.0-pre11（同步自动刷新已安装的 Shell 补全）
one-more-ffmpeg update --prerelease --apply

# 格式别名查询与编码器提示
one-more-ffmpeg capabilities formats --match jpg
one-more-ffmpeg capabilities formats --match jxl
one-more-ffmpeg capabilities formats --match mkv
one-more-ffmpeg capabilities topic format=mkv

# 增强 --flags 过滤
one-more-ffmpeg capabilities filters --flags Video,Timeline
one-more-ffmpeg capabilities pix-fmts --flags I,O,8-8-8
one-more-ffmpeg capabilities sample-fmts --flags planar,32bit

# 外部命令与管道协作
one-more-ffmpeg --compact capabilities filters --flags Video | head -n 10 | awk '{print $1}'
one-more-ffmpeg capabilities formats --match jxl --json | jq -r '.data.entries[].name'
```

## 校验与产物

- 所有发布产物（`windows/amd64`、`linux/amd64`，`GOAMD64=v2`）均附带 `SHA256SUMS.txt`、SPDX 2.3 SBOM（`*.spdx.json`）与 GitHub Build Provenance Attestation。
- 便携压缩包（`.zip` / `.tar.gz`）内置可执行文件、`LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`、`docs/`（含 `USAGE.md`、`HOWTO.md`、`CONFIGURATION.md`、`CHANGELOG.md`、`release-v1.3.0-pre11.md`）与 `man/one-more-ffmpeg.1`。
