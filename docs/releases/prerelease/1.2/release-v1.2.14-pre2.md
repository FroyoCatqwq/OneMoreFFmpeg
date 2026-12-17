# OneMoreFFmpeg v1.2.14-pre2 (Prerelease)

> **发布日期**：2026-12-14
> **标签**：`v1.2.14-pre2`（GitHub Prerelease，非正式稳定版）
> **构建基线**：Go `1.27.5` · `CGO_ENABLED=0` · Windows x64 / Linux x86_64
> **完整变更日志**：[`CHANGELOG.md`](../../CHANGELOG.md)

`v1.2.14-pre2` 是 `v1.2.14` 系列的第二批预览版。在包含 `v1.2.14-pre1` 全部功能（`update --prerelease/--channel` 与 `topic formats`/`format=<name>`）的基础上，新增两个独立 `[experimental]` 能力子命令：**复合 FFmpeg 参数/滤镜链解析（`capabilities inspect`）** 与 **全能力并发批量查询（`capabilities batch`）**，同时保持全部既有单查命令与稳定 `/v1` 契约完全向后兼容。

---

## 本次预览版变更亮点

### 1. `[experimental]` 复合 FFmpeg 参数与滤镜链解析（`capabilities inspect`）
- 新增独立子命令 `capabilities inspect <ffmpeg-expr...>`（别名 `expr`），免 `--` 即可直接传入单横杠 FFmpeg 参数或带引号表达式字符串（采用 `github.com/mattn/go-shellwords v1.0.17` 安全分词，禁用环境变量展开与反引号执行）。
- **滤镜链深度拆解**（`-vf` / `-af` / `-filter` / `-filter_complex` / `-lavfi` 或裸滤镜链）：
  - 解析 `;` 多链、`,` 串行节点、`[in]`/`[out]` pad 标签、`name@instance` 实例名、`key=value` 与位置参数（自动归并同描述别名槽位，例如 `crop=640:480` 精确映射到 `out_w`/`w` 与 `out_h`/`h`）；
  - 逐节点探测本地 FFmpeg `filter=<name>`，匹配选项定义与枚举值说明（例如 `fps=15:round=down` 命中 `enum: down = 2 — round towards -infty`）；
  - 当某个节点未命中且疑似把滤镜选项误用 `,` 分隔（例如 `-vf yadif,crop=640:480,round=down` 或 `-vf fps=15,round=down`）时，给出具体的 `:` 分隔修正提示 `hint`。
- **组件与列表联动**：自动将 `-c:v`/`-vcodec` 路由至 `encoder=<v>`（未命中回退 `decoder=<v>`，特殊识别 `copy`）、`-f` 路由至 `format=<v>`、`-bsf:*` 路由至 `bsf=<v>`、`-pix_fmt`/`-hwaccel`/`-sample_fmt`/`-ch_layout` 路由至对应能力列表查询，其余通用参数回落 `common-args`。
- 新增实验性结构化 JSON 契约 `onemoreffmpeg.capability-inspect/v1`（带 `experimental: true` 字段，已同步至 `contract.schema.json` 与 golden example）。

### 2. `[experimental]` 全能力并发批量查询（`capabilities batch`）
- 新增独立子命令 `capabilities batch`，支持在单次调用中组合查询 `capabilities` 的全部能力：
  - **位置速写**：`encoders,decoders`、`encoder=libx264,decoder=wmv3`、`[-bufsize|-crf]`、`"-vf yadif,crop=640:480"`；
  - **显式前缀**：`list:`、`topic:`、`options:`、`common-args:`、`inspect:`、`all`（智能保留 `demuxer=mov,mp4` 等名称内逗号）；
  - **可重复参数**：`--list`、`--topic`、`--options`、`--common-args`、`--inspect`、`--all`，以及 `--match`、`--flags`、`--fail-fast`。
- 底层通过 `golang.org/x/sync/errgroup`（受控并发上限 `MaxParallel`）与 `golang.org/x/sync/singleflight` 合并重复在途查询，并严格保持结果输入顺序；默认容忍局部失败记录到 `items[].error`，传入 `--fail-fast` 可在首个失败项立即中止。
- 新增实验性结构化 JSON 契约 `onemoreffmpeg.capability-batch/v1`（带 `experimental: true` 字段，已同步至 `contract.schema.json` 与 golden example）。

---

## 快速体验示例

```bash
# 从 v1.2.14-pre1 直接升级到 v1.2.14-pre2（预览版默认自动跟踪新预览版/正式版）
one-more-ffmpeg update --apply

# 或从稳定版显式切到预览版通道体验
one-more-ffmpeg update --prerelease --apply

# [experimental] 复合滤镜链解析（含误用 `,` 提示）
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,round=down
one-more-ffmpeg capabilities inspect -vf yadif,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p -b:v 512k
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480 --json

# [experimental] 全能力并发批量查询
one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,decoder=wmv3
one-more-ffmpeg capabilities batch --list encoders,formats --topic format=mp4 --inspect "-vf yadif,crop=640:480" --json
```

---

## 资产与校验

| 平台 | 文件 | 说明 |
|---|---|---|
| Windows x64 | `one-more-ffmpeg-v1.2.14-pre2-windows-amd64.exe` | 静态纯 Go 二进制（`CGO_ENABLED=0`） |
| Linux x86_64 | `one-more-ffmpeg-v1.2.14-pre2-linux-amd64` | 静态纯 Go 二进制（`CGO_ENABLED=0`） |
| 校验清单 | `SHA256SUMS.txt` | 所有构建产物的 SHA-256 校验和 |

---

## 反馈与后续计划

本版本为 `v1.2.14` 预览版（第二批）。欢迎实测 `capabilities inspect`、`capabilities batch` 及 `v1.2.14-pre1` → `v1.2.14-pre2` 自更新体验；收集反馈并完成最终打磨后，将正式发布 **`v1.2.14`** 稳定版。
