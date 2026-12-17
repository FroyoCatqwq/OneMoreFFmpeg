# OneMoreFFmpeg v1.3.0-pre3 (Prerelease)

> **Prerelease 注意**：本版本为 `v1.3.0` 第三批预览版（`hardware` 与 `preflight` 仍标记 `[experimental]` 与 `"experimental": true`）。可通过 `one-more-ffmpeg update --prerelease --apply` 升级体验。

## 亮点变更

### 1. `[experimental]` `preflight` 重构：聚焦真实编码器短链实测与 `--format` 兼容性
- **取消 `--prefer` 与 `recommendations`**：聚焦“FFmpeg 声明支持 vs 本机真实可运行”的短链实测与输出格式兼容性验证，不再输出主观推荐列表（`github.com/expr-lang/expr` 暂移出 `go.mod`，按规划留待 `v1.4.0-pre1` `--where` 表达式过滤再引入）。
- **真实 FFmpeg 编码器驱动（零硬编码清单）**：
  - `--codec <encoder>`：严格查询**单个**真实 FFmpeg 编码器（如 `h264_nvenc`、`hevc_qsv`、`libxvid`、`aac`、`png`、`mov_text`），误传逗号或 `+` 组合会明确报错 `OMF-E7005` 并提示改用 `--codecs`；
  - `--codecs <e1,e2|all>`（兼容别名 `--encoder`）：查询**多个**真实编码器，全面支持视频（`video`）、音频（`audio`）、图像（`image`）与字幕（`subtitle`）四类编码器；
  - 媒体类型、规范编码族与实验标志均实时读取自当前 FFmpeg 构建的 `capabilities encoders`（不再写死编码器列表，也不再对软件/图像编码器强加 `-pix_fmt yuv420p`）；移除 `--audio-encoder`。
- **`--format` 替代 `--muxer`（`format_probes`）**：
  - `+` 表示**同容器多流组合探测**（例如 `--format mp4 --codecs flv+aac,libx264+aac,png`），`,` 表示逐个独立探测；
  - 只传 `--format <fmt>` 不带编码器时，读取 `capabilities topic muxer=<fmt>` 的 `MuxerDefaults` 并结合当前 FFmpeg 构建动态抽样代表性视频/音频/图像编码器（支持 `image2` 自动附加 `-update 1`）；传入 `--codecs all` 可探测全部非实验性声明编码器；
  - 输出格式不兼容归因更新为 `format_incompatible`，并区分 GPU 驱动崩溃与 CPU 软编进程异常崩溃。

### 2. `hardware` 与 `preflight` 模块化拆分
- **`internal/feature/preflight`**：从单文件 1,219 行拆分为 7 个职责清晰的模块：`preflight.go`（入口与校验）、`catalog.go`（动态能力目录与 `MuxerDefaults`）、`planner.go`（任务规划与动态抽样）、`probe.go`（视频/音频/图像/字幕/解码器/滤镜短链执行）、`format.go`（`--format` 容器兼容性引擎）、`classify.go`（失败归因）与 `cache.go`（指纹与缓存）。
- **`internal/feature/hardware`**：拆分为 `hardware.go`、`host.go`、`gpu.go`、`runtime_common.go`（复用 Linux/Windows `purego` NVML/CUDA/Vulkan 探测，消除重复代码）、`probe_linux.go`、`probe_windows.go` 与 `probe_other.go`。

### 3. 一级命令按需 `--help` / `--usage` / `--in-detail-usage`
- 新增 `--usage` 作为 `--in-detail-usage` 的简短别名；
- 无论使用 `<cmd> --help`、`--help <cmd>`、`help <cmd>`、`<cmd> --usage`、`--usage <cmd>`、`<cmd> --in-detail-usage` 还是 `--in-detail-usage <cmd>`（含 `one-install` / `one-uninstall` 等别名），只要指定了一级命令就**只输出该命令对应的帮助或详细用法**，不再整页倾倒全部命令文档；不带命令时才输出全局帮助/总览。

## 示例

```bash
# 本机自动短链实测（主机匹配硬件后端 + 当前 FFmpeg 构建动态基线软编）
one-more-ffmpeg preflight

# 按真实 FFmpeg 编码器名称实测：单个 --codec，多个 --codecs（或 --encoder）
one-more-ffmpeg preflight --codec png
one-more-ffmpeg preflight --codecs h264_nvenc,hevc_qsv,libxvid,aac,libwebp,mov_text

# 输出格式兼容性实测（'+' 同容器组合，',' 独立探测，不传编码器则动态抽样）
one-more-ffmpeg preflight --format mp4 --codecs flv+aac,libx264+aac,libopus,png
one-more-ffmpeg preflight --format mp4
one-more-ffmpeg preflight --format image2

# 按一级命令按需查看帮助与详细用法
one-more-ffmpeg capabilities --usage
one-more-ffmpeg --usage download
one-more-ffmpeg --help one-install
```

## 验证记录
- Go 全量单元测试 37/37 包通过；`-race`（Clang `CGO_ENABLED=1`）0 竞态；
- Windows + Linux 跨平台 `go vet` / `golangci-lint` 0 问题、`govulncheck` 0 漏洞、`actionlint` 0 问题、`goreleaser check` 通过；
- 模块化 Python `pytest` E2E 65 passed / 5 skipped；Robot Framework 5/5 PASS；
- Windows 11（RTX 4060 + Radeon 610M）与 WSL2 Arch Linux（`CGO_ENABLED=0` + `purego` `/dev/dxg`）真实 FFmpeg 实测通过。

**Full Changelog**: https://github.com/FroyoCatqwq/OneMoreFFmpeg/compare/v1.3.0-pre2...v1.3.0-pre3
