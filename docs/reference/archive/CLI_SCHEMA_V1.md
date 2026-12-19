# CLI v1 契约参考（历史归档 — v1.3.x）

> **弃用提示（`v1.4.0-pre4` 起）**：历史 `--json`（`onemoreffmpeg.result/v1` / `onemoreffmpeg.error/v1`）与 `--lae-compat` / `LAE_FFMPEG_DIR` 已在 **`v1.4.0-pre4` 正式移除**。新集成与自动化脚本请迁移至契约 v2（`--output-format json|ndjson|cbor|cbor-seq`，规范见 `internal/core/contractv2/schema/` 与 [`WHERE_EXPRESSIONS.md`](../WHERE_EXPRESSIONS.md)）。
>
> **文档定位**：CLI stdout JSON v1 历史契约规范 · **适用版本**：`v1.3.x`（`v1.4.0-pre4` 过渡兼容） · **配套文档**：[`ERROR_CODES.md`](../ERROR_CODES.md) · [`schemas/README.md`](../schemas/README.md) · [`INTEGRATION.md`](../../guides/INTEGRATION.md)

## 1. 原则

其他项目只调用 CLI，因此：

> **stdout JSON 就是对外 API。**

规则：

- stdout 只写机器结果；
- stderr 只写日志、进度、人类错误；调用 FFmpeg 的具体命令行默认不展示，开启日志（`--log-level info|debug|trace`）时以结构化日志输出到 stderr；

  `--json` 与 `--quiet` 下默认不输出进度条与命令日志；
- `--json` 成功/失败都必须返回 JSON；
- `--help` 与 `--json` 互斥：`--json help [cmd]` 或 `--json --help` 会以 `OMF-E1001` 错误信封拒绝（退出码 1），因为帮助文本是纯文本，无法放进 stdout JSON；需要帮助请用不带 `--json` 的调用；
- 无 `--json` 时输出人类可读文本，但不能混入 stdout JSON；
- JSON 顶层必须有 `schema`；
- 错误对象必须使用 `ERROR_CODES.md` 的 `code`；
- 主版本变化即不兼容，不静默迁移；
- 本契约当前只有 v1，不承诺旧实验输出。

---

## 2. 通用成功对象

```json
{
  "schema": "onemoreffmpeg.result/v1",
  "ok": true,
  "command": "detect",
  "data": {}
}
```

字段：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schema` | string | 是 | `onemoreffmpeg.result/v1` |
| `ok` | boolean | 是 | 固定 `true` |
| `command` | string | 是 | 子命令名；二级命令用点连接，如 `provider.list` / `env.status` |
| `data` | object | 是 | 命令专属数据；必须含 `schema`，不能为空对象 |

---

## 3. 通用错误对象

见 [`ERROR_CODES.md`](../ERROR_CODES.md)。

```json
{
  "schema": "onemoreffmpeg.error/v1",
  "ok": false,
  "code": "OMF-E7001",
  "message": "invalid command usage",
  "details": {}
}
```

示例：[`schemas/examples/error.example.json`](../schemas/examples/error.example.json)

---

## 3.1 全局参数

| 参数 | 默认 | 说明 |
|---|---|---|
| `--output-format <FMT>` | `text` | 输出格式：`text\|json\|ndjson\|cbor\|cbor-seq`（`omf.*/v2`；历史 `--json` 已在 `v1.4.0-pre4` 移除） |
| `--raw` | false | 包含 FFmpeg 原始输出字段（`raw`）；`pix-fmts`/`sample-fmts`/`layouts` 默认直接展示解释过的完整表格，加 `--raw` 输出 FFmpeg 原生未展开原始表 |
| `--compact` | false | 紧凑无空行输出（便于管道对接 `rg`/`grep`/`awk`/`jq`；可由 `[output].compact` 配置，CLI `--compact=false` 可临时关闭） |
| `--config <PATH>` / `-c` | `<data-root>/config.toml`（存在时） | 显式指定 TOML；显式路径不存在、或 `ONE_MORE_FFMPEG_HOME` 非绝对路径 → `OMF-E7007` |
| `--proxy <URL>` | 环境变量或配置值 | HTTP/HTTPS/SOCKS5/SOCKS5H 代理（优先级：`--proxy` > `ONE_MORE_FFMPEG_PROXY` > `config.toml` > `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY` + `NO_PROXY`） |
| `--github-mirror <MODE>` | `auto` | GitHub 资产下载加速：`auto`（直连失败自动测速回退动态镜像池）、`fast`（实时测速并优选最快镜像）、`off`（仅直连）或逗号分隔 `https://` 前缀；支持 `ONE_MORE_FFMPEG_GITHUB_MIRROR` |
| `--log-level <LEVEL>` | 配置值或 `info` | 覆盖 `[log] level`；显式传入 `info`/`debug`/`trace`（或配置 `debug`/`trace`）时在 stderr 输出所执行的 `ffmpeg` 命令行；`trace` 比 `debug` 更详细 |
| `--quiet` | false | 强制 `error` 级；与 `--log-level` 同时出现时 `--quiet` 优先，并抑制命令日志与进度条 |
| `--in-detail-usage` / `--usage` | false | 打印内置使用指南并退出 0：不指定一级命令时输出完整总览；指定一级命令（如 `capabilities --usage`、`--usage download`、`one-install --in-detail-usage`）时仅输出该命令对应说明。与 `--json` 互斥（stdout 只留 JSON，冲突返回 `OMF-E1001`）；`--help <cmd>` 与 `<cmd> --help`、`help <cmd>` 同样按一级命令输出对应帮助 |

配置加载顺序（已实现）：

1. 显式 `--config`（`--config ""` 表示只用内置默认值）；
2. `<data-root>/config.toml` 存在则加载，不存在则使用默认值；
3. 内置默认值。

未知子命令、未知 flag、多余位置参数都会返回 `OMF-E7001` 且退出码 2，不会退化为“打印帮助并退出 0”。

`--release <FILE>` 接受 UTF-8（可带 BOM）以及 UTF-16LE/BE（PowerShell 5 `>` 默认编码）；仍建议使用 PowerShell 7 的 `Out-File -Encoding utf8`。

写入类命令中 `install` / `uninstall` / `env set|unset|rollback` / `journal rollback` / `provider add` 默认 dry-run；

`download` 与 capabilities 缓存会立即写文件，脚本可用 `--no-cache` 关闭能力缓存。stdout 输出前会校验 `command` 与 `data` 契约，非法输出返回 `OMF-E7003`。

---

## 4. 命令专属 data

> 以下每张表都隐含第一行 `schema` 字段；具体值以示例或章节标题中的 schema 名为准，统一规则见 §2/§5。

实现状态：

| 命令 | 状态 |
|---|---|
| `version` / `detect` / `validate` / `capabilities` | 已实现 |
| `provider list` / `provider add` / `resolve` / `download` | 已实现（冻结契约） |
| `install` | 已实现（默认 dry-run，同资产复用也记录审计 journal） |
| `env status` / `doctor` | 已实现（只读） |
| `env set` / `env unset` / `env rollback` | 已实现（默认 dry-run） |
| `uninstall` | 已实现（默认 dry-run，支持隔离到 quarantine 或 `--purge` 彻底删除，支持 `--current`/`--installation-id`（双 ID 识别）/`--unset-env` 与自动定位） |
| `upgrade` | 已实现（默认直接执行 FFmpeg 升级并在切换后删除上一版本，`--save-old` 保留上一版本，`--dry-run`/`--check` 预览，自动继承来源与变体） |
| `journal list` / `journal rollback` | 已实现（rollback 默认 dry-run） |
| `capabilities --only <kind>` / `capabilities <kind>` / `capabilities list <kind>` | 已实现（单命令、单列表输出，支持 `--match` / `--flags`） |
| `capabilities --help-topic <topic>` / `capabilities topic <topic>` / `capabilities options [basic\|long\|full]` / `capabilities common-args <-arg \| [-args1\|-args2] \| [-args1,-args2]>` | 已实现（单命令 `-hide_banner -h <topic>` 结构化输出，schema `capability-help/v1`，支持常用参数单/多参数查询及 `-s`/`-i` 隐藏参数内置兜底） |
| `capabilities inspect <expr...>` / `capabilities batch [query...]` / `capabilities check-args [cmd...]` | 已实现（独立子命令，不动原有单查契约；分别输出 `capability-inspect/v1`、`capability-batch/v1` 与 `capability-check-args/v1`） |
| 内置 provider（`official` / `martin-riedl`） | 已实现（Win/Linux 默认 `official` FFmpeg-Builds，`win64`/`linux64`/`linuxarm64`；macOS 14+ 默认 `martin-riedl` GPLv3，`macos-arm64`，Linux 可选 `--allow-nonfree`；均支持 `daily` 与实验性 `stable` 互斥轨道） |
| 自定义 provider | 已实现（direct 模式 URL + SHA-256 pin 与 directory 模式，可选） |
| `update` | 已实现（默认 dry-run 检查，附更新日志链接；`--apply` 原子自更新，`--recover` 崩溃恢复，Windows 自动延迟清理 `.old` 备份） |
| `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` | 已实现（正式一键命令，别名 `one-install`/`one-key-install` 与 `one-uninstall`/`one-key-uninstall`，默认直接应用，可用 `--dry-run` 预览；一键卸载支持 `--purge`） |
| `completion` | 已实现（纯文本动态自动补全与自动检测安装，仅支持 `bash`/`zsh`/`fish`/`pwsh`/`powershell`，拒绝 `cmd`；传入 `--json` 返回 `OMF-E1001`） |

23 个冻结命令的 data 表与示例**均已实现**，
包含 24 个 `/v1` schema（含 `hardware/v1`、`preflight/v1`、`capability-inspect/v1`、`capability-batch/v1` 与 `capability-check-args/v1`），
由 `internal/core/contracts` 做字段级校验；

`data.schema` 冻结为 `/v1`，未注册的 schema、主版本升级或命令/data.schema 不匹配会得到 `OMF-E7003`。

### 4.1 `version`

`data` 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `schema` | string | `onemoreffmpeg.version/v1` |
| `name` | string | `OneMoreFFmpeg` |
| `version` | string | 语义版本 |
| `go_version` | string | 构建 Go 版本 |
| `git_commit` | string | 提交 hash |
| `build_time` | string | RFC 3339 UTC |
| `os` | string | `windows` / `linux` / `darwin` |
| `arch` | string | `amd64` / `arm64` |

> 开发构建允许 `git_commit` / `build_time` 为 `"unknown"`；发布构建应通过 `-ldflags` 注入真实提交与 RFC 3339 构建时间。

示例：[`schemas/examples/version.example.json`](../schemas/examples/version.example.json)

---

### 4.2 `detect`

`data` 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `schema` | string | `onemoreffmpeg.detect/v1` |
| `placeholder` | boolean | 已废弃；仅 Phase 1 占位使用，Phase 2 起省略 |
| `installations` | array | `Installation[]` |
| `errors` | array | 非致命来源错误 |

`detect` 命令选项：

| 参数 | 默认 | 说明 |
|---|---|---|
| `--dir <PATH>` | 无 | 显式 trio 目录或 ffmpeg 可执行文件路径 |
| `--recursive` | false | 在 `--dir` 下递归查找 |
| `--scan` | false | 显式扫描默认根或 `--roots`；无 `--roots` 时为全盘扫描，要求 elevated（Linux root/sudo、Windows Administrator/SYSTEM），否则 `OMF-E6003` |
| `--roots <CSV>` | 无 | 逗号分隔扫描根；必须配合 `--scan` |
| `--max-depth <N>` | 8 | 扫描最大深度 |
| `--max-files <N>` | 200000 | 一次扫描（所有 root 合计）的最大文件数，超限记 `OMF-E1008` |
| `--timeout <SEC>` | 10 | 扫描/发现预算；仅 `detect` 要求 ≥ `--probe-timeout`，`validate` / `capabilities` 不使用该预算 |
| `--probe-timeout <SEC>` | 5 | 单个 ffmpeg 进程超时；不占用扫描预算 |
| `--include-removable` | false | Windows 默认根包含可移动盘；必须配合 `--scan` |
| `--include-network` | false | Windows 默认根包含网络盘；必须配合 `--scan` |
| `--no-path` | false | 跳过 PATH 发现 |
| `--no-env` | false | 跳过环境变量发现 |
| `--no-common` | false | 跳过常见目录发现 |
| `--no-validate` | false | 跳过运行 ffmpeg 校验命令 |

`Installation`：

```json
{
  "id": "inst-...",
  "root_dir": "...",
  "ffmpeg": "...",
  "ffprobe": "...",
  "ffplay": "...",
  "sources": ["explicit_dir", "PATH"],
  "status": "healthy",
  "version": "n9.0.2",
  "fingerprint": "...",
  "warnings": []
}
```

示例：[`schemas/examples/detect.example.json`](../schemas/examples/detect.example.json)

---

### 4.3 `validate`

支持省略目标参数自动查找，或显式指定三选一（不可混用，否则 `OMF-E7001`）：

```text
one-more-ffmpeg validate
one-more-ffmpeg validate --dir <PATH>
one-more-ffmpeg validate --ffmpeg <EXE>
one-more-ffmpeg validate --installation-id <ID>
```

- 省略目标参数时自动发现本机及受管目录中的 FFmpeg：仅 1 个时自动选中；

  存在多个时，交互式终端会提示用户编号选择，非交互场景（`--json` / CI / 管道 / Agent）会返回 `OMF-E7001` 并在 `details.installations`、`details.hint`、`details.examples` 中列出候选版本与操作指引；
- `--dir` / `--ffmpeg` 只校验指定路径，且与 `--scan` / `--recursive` / `--roots` 互斥（`OMF-E7001`）；父目录下的 `bin/` 会被自动发现；
- `--installation-id` 会重新做一次默认发现并匹配 ID，与 `--scan` / `--recursive` / 非空 `--roots` 互斥（`OMF-E7001`）；纯空白的 `--roots` 视为未提供；
- `--no-validate` 对 validate 无意义，使用即返回 `OMF-E7001`；
- 只要生成了报告就退出 0；判定结果在 `data.status`，脚本必须显式检查；
- `status=unusable` 时报告仍完整返回，不映射成整体错误码。

`data` 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `installation_id` | string | 校验对象 |
| `status` | string | `healthy` / `degraded` / `unusable` / `unknown` |
| `checks` | array | 每项含 `name` / `ok` / `detail` |
| `warnings` | array | `OMF-W*` 列表 |

示例：[`schemas/examples/validate.example.json`](../schemas/examples/validate.example.json)

---

### 4.4 `capabilities`

支持省略目标参数自动查找（与 `validate` 相同的自动发现 / 多版本交互选择 / 非交互 CI 与 Agent 候选列表指引机制），或显式指定 `--dir <PATH>`、`--ffmpeg <EXE>`、`--installation-id <ID>` 之一：

```text
one-more-ffmpeg capabilities [all] [--dir PATH | --ffmpeg EXE | --installation-id ID] [--raw] [--output-format json]
one-more-ffmpeg capabilities <kind> [--match Q] [--flags F] [--raw] [--output-format json]
one-more-ffmpeg capabilities list <kind> [--match Q] [--flags F] [--raw] [--output-format json]
one-more-ffmpeg capabilities options [basic|long|full] [--scope basic|long|full] [--match Q] [--raw] [--output-format json]
one-more-ffmpeg capabilities common-args <-arg | [-args1|-args2] | [-args1,-args2]> [--help-topic <topic>] [--raw] [--output-format json]
one-more-ffmpeg capabilities topic <topic> [--match Q] [--raw] [--output-format json]
one-more-ffmpeg capabilities --help-topic <topic> [--match Q] [--raw] [--output-format json]
one-more-ffmpeg capabilities --only <kind> [--match Q] [--flags F] [--raw] [--output-format json]
one-more-ffmpeg capabilities inspect <ffmpeg-expr...> [--raw] [--output-format json]
one-more-ffmpeg capabilities batch [query...] [--list K] [--topic T] [--options S] [--common-args A] [--inspect E] [--all] [--match Q] [--flags F] [--fail-fast] [--raw] [--output-format json]
one-more-ffmpeg capabilities check-args [cmd...] [--cmd C]... [--static-only] [--concurrency N] [--raw] [--output-format json]
```

快捷子命令 `<kind>` 包括：`formats`、`encoders`、`decoders`、`codecs`、`filters`、`hwaccels`、`protocols`、`bsfs`、`muxers`、
`demuxers`、`devices`、`pix-fmts`、`layouts`、`sample-fmts`、`buildconf`。

主要参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `--help-topic` | 无 | 仅运行 `-hide_banner -h [topic]` 并返回 `onemoreffmpeg.capability-help/v1`；支持 `basic`（别名 `common`）/ `long` / `full` / `formats`（别名 `format`，提取 `AVFormatContext` 通用选项）/ `format=<n>`（别名 `formats=<n>`，自动合并 `muxer=<n>` + `demuxer=<n>`，支持 `mkv`/`jpg`/`jxl`/`ts`/`vtt` 等扩展名别名）/ `decoder=<n>` / `encoder=<n>` / `filter=<n>` / `muxer=<n>` / `demuxer=<n>` / `bsf=<n>` / `protocol=<n>` / `common-args=-<arg>` / `common-args=[-<arg1>|-<arg2>]` / `common-args=[-<arg1>,-<arg2>]`（未带 `=<expr>` 时提示补充具体参数；`topic -s` 等自动路由至 `common-args=-s`；`common-args` 子命令也可接 `--help-topic` 限定作用域） |
| `--only` | 无 | 仅运行并输出单个能力列表（`onemoreffmpeg.capability-list/v1`） |
| `--match` / `--flags` | 无 | `--match` 对单列表条目或 `options`/`topic`/`--help-topic` 解析出的选项（含分区/说明/枚举值）按不区分大小写子串过滤，对 `formats`/`muxers`/`demuxers` 额外展开常见容器/图像/媒体别名并输出 `match_hints[]`；`--flags` 仅用于单列表，支持逗号 AND 组合、单字母简写、滤镜 I/O 拓扑（`Video`/`Audio`/`V->V`）、像素位深/分量（`8-8-8`/`10bit`/`3ch`）及采样/声道属性；无标志列类别（`hwaccels`/`bsfs`/`buildconf`）返回 `OMF-E7001` |
| `--raw`（全局） | false | 包含原始 FFmpeg 文本（`raw`）；默认不输出 `raw` |
| `--cache-dir` | `<data-root>/cache/capabilities` | capability cache 目录；显式传入时必须为绝对路径，否则 `OMF-E7001` |
| `--refresh` | false | 忽略旧缓存并重新执行 |
| `--no-cache` | false | 不读不写缓存 |
| `--probe-timeout` | 5 | 显式传入时覆盖每个能力命令的单命令超时（秒） |
| `--no-path` / `--no-env` / `--no-common` | false | 控制自动发现与 `--installation-id` 的发现范围 |
| `--scan` / `--roots` | false / 无 | 可选重新发现范围；与 `--dir` / `--ffmpeg` 互斥 |

`capabilities` 不提供 `--no-validate`（help 中也不显示），因为能力采集必须先完成校验。

`--dir` / `--ffmpeg` 与 `--scan` / `--recursive` / `--roots` 同时出现时返回 `OMF-E7001`。

`--timeout` 只约束 detect 的发现预算；能力命令超时由 `--probe-timeout` 显式覆盖，可以大于 `--timeout`。生效的单命令超时与输出上限参与缓存键。

全量模式输出前校验 19 个命令键与必需字段；除 `-buildconf` 外所有 FFmpeg 调用统一附加 `-hide_banner`；默认省略所有 `raw` 字段，仅在指定 `--raw` 时输出。

`data` 遵循 [`CAPABILITIES.md`](../CAPABILITIES.md) 中的 `onemoreffmpeg.capabilities/v1`，必须包含：

| 字段 | 类型 | 说明 |
|---|---|---|
| `schema` | string | `onemoreffmpeg.capabilities/v1` |
| `installation_id` | string | Phase 2 installation id |
| `fingerprint` | string | capabilities cache fingerprint |
| `installation_fingerprint` | string | 可选，Phase 2 installation fingerprint |
| `created_at` | string | 可选，RFC 3339 UTC |
| `cache_hit` | boolean | 可选，true 表示来自缓存 |
| `commands` | object | 固定 19 个命令结果（每项含可选 `command_line` 可复现命令） |
| `version` | object | version / configuration（加 `--raw` 时含 `raw`） |
| `license` | object | summary（加 `--raw` 时含 `raw`） |
| `formats` / `muxers` / `demuxers` / `devices` / `decoders` / `encoders` / `codecs` / `filters` / `hwaccels` / `protocols` / `bsfs` / `pixel_formats` / `channel_layouts` / `sample_formats` / `buildconf` | array | `CapabilityEntry[]`（`flags` 为完整可读标签） |
| `help` | object | key 为 help topic；值为 `{topic, docs_url?, stdout_sha256, found, summary, capabilities, options}`（加 `--raw` 时含 `raw`） |
| `warnings` | array | `OMF-W*` 列表 |

当使用 `--help-topic <topic>`、`capabilities topic <topic>`、`capabilities options [basic|long|full]` 或 `capabilities common-args <-arg | [-args1|-args2] | [-args1,-args2]>` 时，
返回冻结契约 `onemoreffmpeg.capability-help/v1`（含可选 `command_line`、带锚点的 `docs_url`、可选 `match`/`total_options`，`common-args` 模式另附可选 `query`/`queries`/`normalized_arg`/`stream_specifier`/`stream_target`/`aliases`，以及每个选项的 `section` 与缩进枚举/标志可选值 `values[]`，示例：[`schemas/examples/capability-help.example.json`](../schemas/examples/capability-help.example.json)）。

`found=false` 表示 FFmpeg 未识别该 topic（`warnings` 含 `OMF-W1002`）。全量模式下 19 个命令全部失败时返回 `OMF-E2001`，不写缓存。

`CapabilityEntry`（默认不含 `raw`，传 `--raw` 时附带 `raw`）：

```json
{
  "name": "libx264",
  "flags": "Video, Supports direct rendering method 1",
  "description": "H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10"
}
```

示例：[`schemas/examples/capabilities.example.json`](../schemas/examples/capabilities.example.json)、
[`schemas/examples/capability-list.example.json`](../schemas/examples/capability-list.example.json)、
[`schemas/examples/capability-help.example.json`](../schemas/examples/capability-help.example.json)、
[`schemas/examples/capabilities-inspect.example.json`](../schemas/examples/capabilities-inspect.example.json)、
[`schemas/examples/capabilities-batch.example.json`](../schemas/examples/capabilities-batch.example.json)

当使用 `capabilities inspect` 时，
返回 `onemoreffmpeg.capability-inspect/v1`（包含 `expression`、`found`、`items[]`——每项标注 `kind` 为 `filtergraph`/`component`/`flag` 并内嵌匹配的 `filters[]`/`params[]`/`hint` 或 `component_help`/`list_entry`/`flag_help`；滤镜参数不合法时 `found` 严格为 `false` 并发出 `OMF-W1002`）。

当使用 `capabilities batch` 时，返回 `onemoreffmpeg.capability-batch/v1`（包含 `total`、`succeeded`、`failed`、`items[]`——每项承载 `all`/`list`/`help`/`inspect` 之一或结构化 `error`）。

当使用 `capabilities check-args` 时，
返回 `onemoreffmpeg.capability-check-args/v1`（包含 `concurrency`、`static_only`、`total`、`valid`、`invalid`、`results[]`——每项记录 `mode`、`valid`、`static_valid`、`probe_status`、`diagnostics[]` 与 `suggested_command`）。

---

### 4.5 `provider list`（已实现，离线）

`data` 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `providers` | array | 内置 `official` 与 `martin-riedl` 在前，后接用户登记的自定义 provider（按 `providers.toml` 顺序） |

provider 摘要：

```json
[
  {
    "id": "official",
    "repository": "FFmpeg-Builds/FFmpeg-Builds",
    "channels": ["daily", "stable"],
    "variants": ["gpl", "lgpl", "nonfree"],
    "linkages": ["static", "shared"],
    "redistributable": true
  },
  {
    "id": "martin-riedl",
    "repository": "https://ffmpeg.martin-riedl.de/",
    "channels": ["daily", "stable"],
    "variants": ["gpl", "nonfree"],
    "linkages": ["static"],
    "redistributable": true
  }
]
```

示例：[`schemas/examples/provider-list.example.json`](../schemas/examples/provider-list.example.json)

---

### 4.6 `provider add`（已实现）

`data` 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | string | 新 provider id（小写，保留 id 不可用） |
| `url` | string | `http`/`https` 直链或静态目录 base URL |
| `sha256` | string | direct 模式必填（64 位 hex）；directory 模式可为空 |
| `status` | string | `added` / `dry-run` |

参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `--id` | 无 | 必填；`^[a-z0-9][a-z0-9-]{0,63}$`，不能是保留名 `custom`、`official` 或 `martin-riedl` |
| `--url` | 无 | 必填；`http`/`https`（direct 模式格式必须与 `archive.FormatFor` 一致：`.zip` / `.tar.xz` / `.tar.gz` / `.tgz` / `.tar.zst`） |
| `--sha256` | 无 | direct 模式必填；缺失或格式错误返回 `OMF-E3009` |
| `--checksums-url` | 无 | 可选；`http`/`https` |
| `--license-hint` | `custom` | `gpl` / `lgpl` / `nonfree` / `custom` |
| `--mode` | `direct` | `direct`（直链+pin）或 `directory`（目录 base URL + `checksum.sha256` + 命名约定） |
| `--name` | 无 | directory 模式产物文件名前缀（如 `ffmpeg`） |
| `--apply` | false | 实际写入；不带时默认 dry-run |
| `--dry-run` | false | 强制预览；与 `--apply` 互斥，同时出现时返回 `OMF-E7001`（退出码 2） |

整个 `LoadCustomFile → AddCustom → Save` 链路持有 `providers.toml.lock`；锁竞争 `OMF-E6009`（退出 1）。

存储：`<data-root>/providers.toml`，schema `onemoreffmpeg.providers/v1`；重复 id 返回 `OMF-E7005`，不覆盖旧 pin。文件写入为临时文件 + rename。

示例：[`schemas/examples/provider-add.example.json`](../schemas/examples/provider-add.example.json)

---

### 4.7 `resolve`（已实现）

`data.schema` = `onemoreffmpeg.release/v1`。

Windows/Linux 默认 `official` provider 查询 FFmpeg-Builds `latest` release（支持 `daily` `master` 快照与实验性 `stable` `nX.Y` 稳定版）；

macOS 14+ Apple Silicon 默认 `martin-riedl` provider（`https://ffmpeg.martin-riedl.de/`，GPLv3 静态构建；Linux 可通过 `--provider martin-riedl --allow-nonfree` 选用，返回主包 `ffmpeg.zip` 与可选 `companion_assets[]`）；

自定义 provider 支持 `direct`（基于登记的 `asset_url` + `asset_sha256` 产出 pin）和 `directory`（按目录约定与 `checksum.sha256` 解析）。

| 参数 | 默认 | 说明 |
|---|---|---|
| `--provider <ID>` | `official`（Win/Linux） / `martin-riedl`（macOS） | `official`、`martin-riedl` 或已登记自定义 provider ID |
| `--track <TRACK>` | `daily` | `daily`（每日构建快照）或 `stable`（实验性上游稳定版；与 `daily` 互斥不可共存） |
| `--target <T>` | 当前平台 | `win64` / `linux64` / `linuxarm64` / `macos-arm64`；其他平台 `OMF-E3003` |
| `--variant <V>` | `gpl` | `gpl` / `lgpl` / `nonfree` |
| `--linkage <L>` | `static` | `static` / `shared`（`martin-riedl` 仅支持 `static`） |
| `--release-line <LINE>` | 无（`daily` 默认 `master`） | 支持 `master`、`stable`（自动最新稳定线）与显式版本（如 `n9.1` / `9.1`）；自定义 `directory` 支持版本/快照线；自定义 `direct` 拒绝并返回 `OMF-E7001` |
| `--allow-nonfree` | false | nonfree 必填（含 `martin-riedl` Linux 构建），缺失返回 `OMF-E7001`；成功输出 `OMF-W1006` |

自定义 `direct` 模式不接受 `--release-line`（返回 `OMF-E7001`）；

若登记了 `checksums_url`，resolve 时拉取并校验 `checksums_sha256`（失败或不一致返回错误）；

`url`/`checksums_url` 允许 `http`/`https` 并阻止重定向链 `https -> http` 降级。

输出前按 `onemoreffmpeg.release/v1` 做运行时字段级校验，不满足契约返回 `OMF-E7003`。nonfree 变体要求 `--allow-nonfree` 并输出 `OMF-W1006`。

### 4.8 `download`（已实现）

`data` 字段遵循 `onemoreffmpeg.artifact/v1`：

| 字段 | 类型 | 说明 |
|---|---|---|
| `artifact_id` | string | `art-` + sha256 前 16 位 |
| `provider` | string | provider id |
| `release_tag` | string | resolve 记录的 tag（可能为 `latest` + pin） |
| `asset_name` | string | 资产名 |
| `asset_sha256` | string | SHA-256 |
| `local_path` | string | 本地主归档文件路径 |
| `companion_paths` | object | 可选；多压缩包发行（如 `martin-riedl`）的伴随归档路径映射（`ffprobe`/`ffplay` → 绝对路径） |
| `verified` | boolean | 固定 true；失败不会返回 artifact |
| `downloaded_at` | string | RFC 3339 UTC |
| `warnings` | array | 可选；nonfree 下载带 `OMF-W1006` |

参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `--release <PATH>` | 无 | 读取 `resolve --output-format json` 输出或裸 release 对象；给定时不再解析 |
| `--dir <PATH>` | `[download] dir` 或 `<data-root>/downloads` | 必须为绝对路径 |
| `--max-bytes <N>` | `[download] max_bytes`（512 MiB） | 覆盖单资产上限 |
| `--min-speed <KiB/s>` | `[download] min_speed_kib`（512） | 持续低速切换镜像的速率阈值（KiB/s，0 关闭） |
| provider 参数 | 同 `resolve` | 未给 `--release` 时先执行 resolve |

落盘规则：

```text
<dir>/<asset_sha256[0:16]>/<asset_name>
<dir>/<asset_sha256[0:16]>/artifact.json
```

- 先校验 `checksums_url`（含其自身 SHA-256 与目标行），再下载资产；校验失败不会留下半成品；
- 已有同名文件且摘要匹配时复用，不重新下载资产；但 checksums 第二源每次仍重新校验；
- 先写 `*.part`，流式 SHA-256 通过后再原子提交；提交失败会备份旧文件并回滚；
- `artifact.json` 写入失败时删除本次新下载的资产，不保留“有资产无记录”的目录；复用已有资产时不会删除它；
- 失败删除临时文件与空目录；
- `license_hint=nonfree` 或 `variant=nonfree*` 仍需 `--allow-nonfree`，离线 release 文件同样适用；
- `--release` 文件按完整 `onemoreffmpeg.release/v1` 契约校验；不存在的路径 `E7007`，字段非法 `E7003`，未 pin 的 latest `E3010`。

示例：[`schemas/examples/artifact.example.json`](../schemas/examples/artifact.example.json)

---

### 4.9 `install`（已实现，默认 dry-run）

`data` 字段遵循 `onemoreffmpeg.install/v1`：

| 字段 | 类型 | 说明 |
|---|---|---|
| `installation_id` | string | 安装 ID |
| `root_dir` | string | 版本化安装目录 |
| `current_pointer` | string | `directory_junction` / `symlink` / `pointer_file` / `missing` |
| `provider` | string | provider id |
| `repository` | string | `owner/repo` 或自定义来源标识 |
| `channel` | string | 可选；安装轨道（`daily` 或 `stable`） |
| `release_tag` | string | 具体 tag |
| `asset_sha256` | string | SHA-256 |
| `binaries` | object | 三件套 hash |
| `license_hint` | string | gpl / lgpl / nonfree / custom |
| `redistributable` | boolean | nonfree 必须为 false |
| `lock_path` | string | 由 `--emit-trio-lock` 触发时的可选输出 |
| `journal_id` | string | 安装事务 ID；**dry-run 时省略**，非 dry-run 必填（v0.9.0 起） |
| `dry_run` | boolean | 是否只预览 |
| `removed_opposing_tracks` | array | 可选；切换 `daily`/`stable` 轨道时自动移除的对立轨道安装根目录列表 |
| `already_installed` | boolean | 可选；当托管目录已存在健康且 SHA-256 一致的最新版并跳过重复下载/解压时为 `true`（`v1.3.0-pre10+`） |

参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `--release <PATH>` | 无 | 离线 release JSON；未提供时按 provider / `--track` / `--target` 等参数在线 resolve（`install` / `one-install` 在下载前强制校验宿主机平台 `OMF-E3003` 与 `daily`/`stable` 轨道无冲突 `OMF-E7001`） |
| `--artifact <PATH>` | 自动下载 | 已下载归档；必须绝对路径且 SHA-256 与 pin 一致（`E4002`） |
| `--min-speed <KiB/s>` | `512` | 持续低速切换镜像的速率阈值（KiB/s，0 关闭；覆盖 `[download].min_speed_kib`） |
| `--apply` | false | 实际安装并默认配置多 Shell PATH/env；不带该参数为 dry-run，不写任何文件 |
| `--force` | false | 目标目录已存在时先隔离旧目录再安装 |
| `--no-current` | false | 不更新 `current` 指针（同时跳过环境变量写入） |
| `--emit-trio-lock` | false | 在安装目录写 `ffmpeg-trio.lock` |
| `--no-env` | false | 仅安装并切换 `current`，跳过 PATH / 变量 / shim / shell rc 写入 |
| `--no-path` / `--no-variables` / `--no-shell-rc` | false | 控制随安装执行的环境变量写入内容（同 `env set`） |
| `--system` / `--authorize-system` | false | 系统级环境作用域（`--apply` 时需 Administrator/root） |
| `--allow-nonfree` | false | nonfree release 必填 |

落盘与事务：

```text
<data-root>/apps/<provider>/<release-tag>/<sha256[:16]>/
  ├─ bin/ffmpeg[.exe]
  ├─ bin/ffprobe[.exe]
  ├─ bin/ffplay[.exe]（若归档包含）
  ├─ install.json
  └─ ffmpeg-trio.lock（可选）
<data-root>/current                  symlink -> apps/...（Windows 无权限时 current.pointer）
<data-root>/journal/<id>.json        pending -> committed / failed
<data-root>/tmp/<journal-id>/        解压临时目录，成功后删除
```

- 归档只接受 `.zip` / `.tar.xz` / `.tar.gz` / `.tgz` / `.tar.zst`；其他 `E5001`；
- 拒绝绝对路径、`..`、盘符、symlink、非普通 tar 条目（`E5002`）；
- 安装后运行 `ffmpeg -hide_banner -version` / `ffprobe -hide_banner -version`（`E5008`）；
- 同一 asset 重复安装幂等；不同 asset 需 `--force`（`E5003`）；
- `current` 是真实目录时拒绝覆盖（`E5004`）；旧目录隔离失败 `E5007`。

示例：[`schemas/examples/install.example.json`](../schemas/examples/install.example.json)

---

### 4.10 `env status`（已实现，只读）

`data` 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `current_type` | string | directory_junction / symlink / pointer_file / missing |
| `current_target` | string | current 指向的版本化目录 |
| `path_contains_current` | boolean | PATH 是否包含 current/bin |
| `resolved_ffmpeg` | string | 实际解析到的 ffmpeg |
| `variables` | object | 关键变量当前值摘要 |
| `warnings` | array | `OMF-W*` |

实现行为：

- `current_type` 由 `current` symlink / 真实目录 / `current.pointer` / 缺失判定；
- `path_contains_current` 检查进程 PATH 是否包含 `<data-root>/current/bin`（Windows 大小写不敏感）；
- `resolved_ffmpeg` 只在 `current/bin` 可访问时给出；
- `current.pointer` 模式会带 `OMF-W1005`（PATH 无法跟随 pointer）；
- `variables` 中未设置的变量输出 `null`。

示例：[`schemas/examples/env-status.example.json`](../schemas/examples/env-status.example.json)

---

### 4.11 `env set` / `env unset` / `env rollback`（已实现，默认 dry-run）

`data` 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `dry_run` | boolean | 是否只预览 |
| `applied` | boolean | 是否实际写入 |
| `operations` | array | 操作摘要 |
| `journal_id` | string | 事务 ID |
| `rollback_supported` | boolean | 是否可回滚 |
| `warnings` | array | 可选（`omitempty`），执行期产生的 `OMF-W*` 警告（例如 Windows 非 NTFS 卷回退 `.cmd` 时发出 `OMF-W1005`） |

参数：`--apply`（默认 dry-run）、`--no-path`、`--no-variables`、`--no-shell-rc`、`--system`、`--authorize-system`；

`env rollback --journal <id> --apply` 恢复备份，默认 dry-run。

Windows 写入后广播 `WM_SETTINGCHANGE`（同时将 `<data-root>\current\bin` 与 `one-more-ffmpeg` 所在目录加入 PATH，并在 NTFS 卷上为带版本后缀的 exe 创建受管 `one-more-ffmpeg.exe` 硬链接且清理旧版受管 `.cmd`，非 NTFS 卷回退 `.cmd` 并发出 `OMF-W1005` 警告；`apply`/`unset`/`rollback` 均将路径锚定到当前 `SelfExecutable` 目录并在删除/替换前实时核验文件身份，遇用户独立文件返回 `OMF-E6007`）；

Linux/macOS 维护 `~/.local/bin` shims（`ffmpeg`/`ffprobe`/`ffplay`/`one-more-ffmpeg`）及 `~/.profile`、`~/.bashrc`、`~/.zshrc`、`~/.zprofile`、`~/.config/fish/conf.d/onemoreffmpeg.fish` 托管块，
并支持 `--no-path` / `--no-variables` 控制内容。

`--system` 切换到系统级作用域（Windows `HKLM` 系统环境；Linux `/usr/local/bin` shim + `/etc/profile.d/onemoreffmpeg.sh` + `/etc/fish/conf.d/onemoreffmpeg.fish`，若 `/etc/zsh` 存在则含 `/etc/zsh/zshenv`）。

授权规则：进程已提权（root / Administrator）直接放行；

未提权时 dry-run 可用 `--authorize-system` 预览，但 **`--apply` 必须真正提权**——`--authorize-system` 只记录同意、不能替代提权，未提权的 `--apply` 返回 `OMF-E6003`（退出 2）。工具绝不自动提权。

详见 [`SYSTEM_REQUIREMENTS.md`](../SYSTEM_REQUIREMENTS.md)。

`install` / `uninstall` / `upgrade` / `one-key-*` / `env set|unset|rollback` / `journal rollback` 的实际写入路径均持有全局 data root 事务锁 `<data-root>/.transaction.lock`；

被其他事务占用且等待超时返回 `OMF-E6009`（退出 1）。

示例：[`schemas/examples/env-set.example.json`](../schemas/examples/env-set.example.json)

---

### 4.12 `doctor`（已实现，只读）

`data` 字段：

| 字段 | 类型 | 说明 |
|---|---|---|
| `healthy` | boolean | 总体健康 |
| `checks` | array | 每项含 `name` / `ok` / `detail` |
| `warnings` | array | `OMF-W*` |
| `journal_pending` | array | 未提交/未回滚 journal |

检查项：`platform_baseline`、`data_root`、`current_exists`、`trio_valid`、`path_contains_current`、`no_pending_journal`；
当 journal 目录中有损坏/不可读记录时额外出现 `journals_readable`（v0.9.0 起，值为 false）。

默认报告整体仍退出 0，脚本必须读取 `healthy`；`journal_pending` 为未完成 journal 的 ID 列表。

`--strict` 在 `healthy=false` 时改为返回 `OMF-E6006`（退出 1），完整报告置于错误对象 `details.report`；健康时仍输出正常结果并退出 0。

示例：[`schemas/examples/doctor.example.json`](../schemas/examples/doctor.example.json)

---

### 4.13 `uninstall`（已实现，默认 dry-run）

`data` 遵循 `onemoreffmpeg.uninstall/v1`：`root_dir` / `dry_run` / `applied` / 可选 `installation_id` / 可选 `purged` / 可选 `journal_id`。

- 目标定位（以下至多五选一；全部省略时自动选择当前激活的 `current` 或 `<data-root>/apps` 下唯一受管安装）：
  - `--root <ABS>`：必须是 `<data-root>/apps/` 下的安装目录，否则 `OMF-E6007`；
  - `--release <json>`：根据 release pin 推导目标目录；
  - `--provider <id> --release-tag <tag>`：按来源与 release 标签唯一匹配；
  - `--installation-id <ID>`：同时识别 `detect` 与 `install` 报告的安装 ID（支持动态 Tab 补全）；

    若命中受管目录之外的外部 FFmpeg 则返回 `OMF-E6007` 明确拒绝，未命中时返回 `OMF-E1002` 并列出受管候选；
  - `--current`：卸载当前 `current` 指向的受管安装（无激活指针返 `OMF-E1002`）；
- `--unset-env`：清理本工具托管的 PATH / 环境变量 / shim 后再移除目录；若卸载的是非 `current` 旧版本且仍有另一激活 `current` 版本，自动跳过环境清理以保护当前可用环境；
- `--purge`：在原子清理 `current` 后彻底删除安装目录（不保留 quarantine，无法通过 `journal rollback` 恢复）；

  不传时默认移入 `<data-root>/quarantine/<journal-id>/`（可回滚）；
- `--apply`：实际执行隔离/删除（写入 journal 并清理 `<data-root>/apps` 下空父目录）；不带时为 dry-run；
- 隔离或删除后若 `current` 指向该目录，同时移除 `current` / `current.pointer`；
- 不删除下载归档、provider、配置或非本项目管理的目录。

---

### 4.14 `capabilities --only <kind>`（已实现）

`data` 遵循 `onemoreffmpeg.capability-list/v1`：`kind` / `entries` / 可选 `total_entries` / 可选 `match` / 可选 `flags_filter` / `command` / 可选 `command_line` / 可选 `docs_url` / `installation_id` / `fingerprint` / 可选 `cache_hit` / `warnings`。

只执行该类别所需的 FFmpeg 命令，不输出其他类别。

`--cache-dir` / `--no-cache` / `--refresh` 同样生效（缓存键 `list-v2:<kind>:<fingerprint>`，写入失败记录 `OMF-W1007`）。

不支持的 `--only <kind>` 属于非法枚举值，返回 `OMF-E7005`（退出 2），而非 help topic 的 `OMF-E2005`。

### 4.15 `journal list` / `journal rollback`（已实现）

- `journal list`：`onemoreffmpeg.journal-list/v1`，输出全部 record 摘要与 pending ID；

  遇到损坏/不可读记录不再静默跳过，返回 `OMF-E6005`（带 `file` 详情，退出 1）；
- `journal rollback --journal <id> --apply`：`onemoreffmpeg.journal-action/v1`，支持 `install` / `uninstall` / `env-set` / `env-unset`；

  默认 dry-run，只返回预览，预览的 `action` 取自记录本身；
- 校验在 dry-run 与 `--apply` 下都先执行：journal id 强制白名单，拒绝 `..` 与路径分隔符；id 非法、记录不存在或读取失败返回 `OMF-E6005`（退出 1）；

  记录已回滚（`rolled-back`）或 action 不在支持列表返回 `OMF-E7001`（退出 2）；
- `env rollback --journal <id>` 只接受 `env-set` / `env-unset` 记录；

  指向 install/uninstall 记录或已回滚记录返回 `OMF-E7001`，id 非法/缺失返回 `OMF-E6005`；
- uninstall 先把安装目录移入 `<data-root>/quarantine/<journal-id>/`，回滚时恢复目录与 current。

### 4.16 `update`（v1.1，默认 dry-run）

`data.schema` = `onemoreffmpeg.update/v1`。

查询 OneMoreFFmpeg 自身 GitHub Releases 的最新版，与内建版本比较；默认只检查，`--apply` 才下载并替换当前可执行文件（`update --recover` 用于崩溃恢复）。

| 字段 | 类型 | 说明 |
|---|---|---|
| `current_version` | string | 当前内建版本 |
| `latest_version` | string | 最新匹配版本（有更新时） |
| `channel` | string | 可选；生效更新通道（`stable` 或 `prerelease`；`--recover` 时省略） |
| `prerelease` | bool | 可选；仅当目标更新为预览版（如 `1.2.14-pre1`）时为 `true` |
| `update_available` | bool | 是否存在更新 |
| `asset_name` | string | 对应平台的产物名（有更新时） |
| `release_url` | string | Release 页面（有更新时） |
| `changelog_url` | string | 完整更新日志页面链接（`docs/releases/CHANGELOG.md`） |
| `applied` | bool | 是否已执行替换（仅 `--apply` 成功为 true） |
| `recovered` | string | 仅 `--recover` 时返回恢复处置结果（如 `none` / `already-committed` / `restored-previous`） |
| `operations` | array | 检查/应用的操作摘要 |

规则：

- 支持 `--prerelease` 与 `--channel <stable|prerelease>`（接受别名 `pre`/`preview`）：稳定版默认仅检查正式版（`stable`），预览版默认自动跟踪更新预览版与正式版（`prerelease`），传 `--channel stable` 可强制只看正式版；

  按严格 SemVer 2.0.0 优先级比较（同号正式版 > 预览版）；
- `--check` 与 `--apply` 互斥，`--prerelease` 与 `--channel stable` 互斥，`--recover` 不能与 `--apply`/`--check`/`--prerelease`/`--channel` 同用，冲突返回 `OMF-E1001`；

  非法 `--channel` 值返回 `OMF-E7005`；
- 默认严格只读 dry-run：只检查不下载、不替换、不改磁盘（`applied=false`）；
- `--apply` 时按平台选择二进制（支持 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`；下载仅约束连接阶段超时，支持 `--proxy`/`ca_path`/`--github-mirror`），
  SHA-256 校验通过后原子替换，并自动刷新已安装的 Shell 自动补全（传 `--no-completion-refresh` 可跳过）；

  Windows 同步刷新同目录受管原生 NTFS `one-more-ffmpeg.exe` 硬链接（并清理旧版受管 `.cmd`），运行中的 exe 改名为 `.old` 并留待下次 `update --apply` / `update --recover` 时静默自动清理；任一步提交前失败则自动回滚；
- 进度条走 stderr，`--json` 与 `--quiet` 时不渲染，stdout 仍是纯 JSON 信封；
- 上述 4 个平台之外不支持自更新，返回 `OMF-E3007`。

### 4.17 `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg`（一键命令）

两条高层快捷命令复用已有 `/v1` 安装与卸载 schema（分别返回 `onemoreffmpeg.install/v1` 与 `onemoreffmpeg.uninstall/v1`），默认直接应用，可通过 `--dry-run` 演练、`--no-env` 跳过环境变量修改。

- `one-key-install-ffmpeg`（别名 `one-install` / `one-key-install`）：顺序执行 `resolve`（或 `--release`）→ `download`/`install`（支持 `--emit-trio-lock`、`--force`、`--system` 等）→ `env set`；

  重复执行且未传 `--force` 时幂等复用已有同 SHA-256 安装并写入新的复用回滚 `journal_id`，传入 `--force` 时则执行全新强制覆盖重装；
- `one-key-uninstall-ffmpeg`（别名 `one-uninstall` / `one-key-uninstall`）：按 `--root` / `--installation-id` → 当前激活 `current` → `<data-root>/apps` 下唯一受管安装定位目标，
  校验边界后执行 `env unset` → `uninstall`（支持 `--purge` 彻底删除，不传则移入 quarantine；0 个安装报 `OMF-E1002`，多个且无激活 `current` 报 `OMF-E7001`）。

### 4.18 `upgrade`（v1.2.12，FFmpeg 自更新，默认直接执行）

`data.schema` = `onemoreffmpeg.upgrade/v1`（示例：[`schemas/examples/upgrade.example.json`](../schemas/examples/upgrade.example.json)）。

用于升级受管 FFmpeg 到最新构建，默认自动继承当前受管安装的 `provider` / `variant` / `linkage` / `target`（也可通过显式参数覆盖）。

| 字段 | 类型 | 说明 |
|---|---|---|
| `provider` | string | 升级使用的来源 ID |
| `repository` | string | 可选；上游仓库标识 |
| `previous_installation_id` | string | 可选；升级前的受管安装 ID |
| `previous_root_dir` | string | 升级前的受管安装根目录（绝对路径） |
| `previous_release_tag` | string | 可选；升级前 release 标签 |
| `previous_asset_sha256` | string | 可选；升级前资产 SHA-256 |
| `previous_channel` | string | 可选；升级前安装轨道（`daily` / `stable`） |
| `new_installation_id` | string | 可选；升级后的安装 ID |
| `new_root_dir` | string | 目标/新安装根目录（绝对路径） |
| `new_release_tag` | string | 目标 release 标签 |
| `new_channel` | string | 可选；升级后目标轨道（`daily` / `stable`） |
| `new_asset_name` | string | 可选；目标归档文件名 |
| `new_asset_sha256` | string | 目标资产 SHA-256（64 位小写十六进制） |
| `current_pointer` | string | 当前指针类型（`symlink`/`directory_junction`/`pointer_file`/`missing`） |
| `track_switched` | bool | 可选；是否发生了 `daily` ↔ `stable` 跨轨道切换 |
| `update_available` | bool | 远端资产是否与当前不同 |
| `up_to_date` | bool | 当前是否已是最新（同 SHA-256 且未传 `--force`） |
| `save_old` | bool | 是否启用 `--save-old` 保留上一版本（跨轨道禁止） |
| `old_removed` | bool | 本次是否已彻底删除上一版本目录 |
| `removed_opposing_tracks` | array | 可选；跨轨道切换时已自动清理的对立轨道安装根目录列表 |
| `dry_run` | bool | 是否为演练/检查模式（`--dry-run` 或 `--check`） |
| `applied` | bool | 是否已实际执行升级 |
| `journal_id` | string | 升级审计日志 ID（`applied=true` 时必有） |
| `install_journal_id` | string | 可选；内部新版本安装事务 ID |
| `lock_path` | string | 可选；`--emit-trio-lock` 生成的锁文件路径 |

规则：
- 默认直接执行升级；`--dry-run` / `--check` 仅检查并预览升级计划，不下载、不落盘、不删旧；
- 严格采用“先下载校验新归档 → 解压验证新三件套 → 原子切换 `current` 并刷新环境 → 最后处理旧版本”的顺序，任一前置步骤失败时原有 FFmpeg 与 `current` 保持完全完好；
- 未传 `--save-old` 时，在切换完成后彻底删除上一版本目录并清理 `<data-root>/apps` 下空父目录；

  传入 `--save-old` 时保留上一版本目录（可用 `detect` 发现并通过 `uninstall --installation-id` 随时卸载）；
- 若尚无任何受管 FFmpeg 安装，返回 `OMF-E1002` 并提示先执行 `one-key-install-ffmpeg`。

---

### 4.19 `hardware`（v1.3.0 正式转正）

- `result.command`：`hardware`
- `data.schema`：`onemoreffmpeg.hardware/v1`
- 示例：[`schemas/examples/hardware.example.json`](../schemas/examples/hardware.example.json)

| 字段 | 类型 | 说明 |
|---|---|---|
| `experimental` | boolean | 可选；历史 `v1.3.0-pre*` 兼容字段，正式版默认省略 |
| `collected_at` | string | RFC3339 UTC 采集时间戳 |
| `host` | object | `os` / `arch` / `platform` / `platform_version` / `kernel_version` / `x64_level` / `glibc_version` / `windows_build` / `macos_version` / `wsl` / `container` / `mount_fs` / `mount_noexec` |
| `cpu` | object | `vendor` / `brand` / `physical_cores` / `logical_cores` / `cache_l2_kb` / `cache_l3_kb` / `hybrid` / `simd[]` |
| `memory` | object | `total_mb` / `available_mb`（MiB） |
| `gpus[]` | array | `index` / `name` / `vendor` / `vendor_id` / `device_id` / `kind`（`discrete`\|`integrated`\|`virtual`\|`unknown`） / `confidence` / `evidence[]` / `source` / `dedicated_vram_mb` / `shared_mem_mb` / `driver_version` / `render_node` / `bus_info` / `accessible` / `access_note`（Windows 经 WDDM `D3DKMT` 识别过滤 IDDCX 间接显示/纯显示适配器并按物理 PCI BDF / LUID 去重） |
| `runtimes[]` | array | 零 CGO 动态库探查结果：`name`（`nvml`\|`cuda`\|`vaapi`\|`vulkan`\|`videotoolbox`） / `library` / `available` / `version` / `detail` |
| `candidate_backends[]` | string[] | 基于 OS、活跃非虚拟 GPU 与运行库推导的候选加速后端（如 `cuda` / `nvenc` / `d3d11va` / `amf` / `qsv` / `vaapi` / `vulkan` / `videotoolbox`） |
| `warnings[]` | array | 警告数组 |

---

### 4.20 `preflight`（v1.3.0 正式转正）

- `result.command`：`preflight`
- `data.schema`：`onemoreffmpeg.preflight/v1`
- 示例：[`schemas/examples/preflight.example.json`](../schemas/examples/preflight.example.json)
- 参数规则：禁止无参数调用或仅传 `--format <fmt>`（均返回 `OMF-E7001`）；

  须显式指定 `--all`、`--scope hardware`、`--codec`、`--codecs`（别名 `--encoder`）、`--decoder`、`--hwaccel`、`--filter` 或 `--format <fmt>` 搭配 `--codec`/`--codecs`/`--all`；

支持 `--media-type video,audio,image,subtitle`、`--status` / `--tag` 过滤、`--input`（本地文件 / 已挂载认证 SMB2-3 / 已认证 Windows SMB2-3 UNC 含网络质量门禁与 1 帧解码体检）、`--subtitle-mode soft|burn|both|none` 与 `--subtitle-format auto|srt|ass|vtt|pgs|dvdsub|dvbsub`、`--verify-play` 追加无头 `ffplay` 实播校验，
以及码率/分辨率/帧率/像素格式/色彩空间/位图字幕自适应约束探测。

| 字段 | 类型 | 说明 |
|---|---|---|
| `experimental` | boolean | 可选；历史 `v1.3.0-pre*` 兼容字段，正式版默认省略 |
| `installation_id` | string | 执行短链实测的目标 FFmpeg 安装 ID |
| `fingerprint` | string | 64 位小写 SHA-256（绑定安装指纹、主机 GPU/运行库、scope/all/media_types/format/subtitle_mode/subtitle_format/输入内容指纹/目标编码器与超时），用于缓存复用与失效 |
| `fingerprint_strength` | string | 可选；分级内容指纹强度标识（如 `full_sha256` / `sampled_sha256` / `synthetic`） |
| `scope` | string | `hardware` \| `all` \| `targeted` \| `format`（历史兼容保留 `auto` 枚举值，不再由 CLI 默认生成） |
| `subtitle_mode` | string | 可选；本次运行的字幕验证模式（`soft` \| `burn` \| `both` \| `none`） |
| `subtitle_format` | string | 可选；本次运行的字幕夹具格式（`auto` \| `srt` \| `ass` \| `vtt` \| `pgs` \| `dvdsub` \| `dvbsub`） |
| `input_source` | object | 可选；`--input` 指定素材时的来源类型、SMB 协议版本、认证状态、分片暂存方式、流探测与网络健康摘要 |
| `status_filter` / `tag_filter` / `unfiltered_total` | array / int | 可选；传入 `--status` / `--tag` 过滤时记录生效过滤条件与过滤前总项数 |
| `collected_at` | string | RFC3339 UTC 实测时间戳 |
| `cache_hit` | boolean | 可选；命中预检缓存时为 `true`（未命中省略） |
| `hardware_summary` | object | 可选；主机 OS/Arch/WSL/核数/SIMD/GPU 厂商与列表/`candidate_backends` 精简摘要 |
| `summary` | object | 聚合计数：`total`、`supported`、`verified`（可选，通过完整验证/实播的真支持数）、`declared_but_failed`、`not_declared`、`skipped` |
| `checks[]` | array | 单项实测：`kind`（`encoder`\|`decoder`\|`hwaccel`\|`filter`）、`name`、`media_type`（`video`\|`audio`\|`image`\|`subtitle`\|`hardware`）、`codec_family`、`backend`、`declared`、`status`、`verified`（可选）、`verification_stage`（可选）、`verify_stages[]`（可选，如 `["verify_encode","ffprobe","decode","ffplay"]`）、`verify_commands[]`（可选，记录 `{tool, phase, command_line}`）、`failure_reason`、`hint`、`command_line`、`exit_code`、`duration_ms`、`stderr_summary`、`raw_stderr`（仅 `--raw` 保留） |
| `format_probes[]` | array | 输出格式 × 编码器短链实测：`format`、`encoders[]`、`media_types[]`、`encoder_details[]`（`{name, media_type, codec_family}`）、`codec_key`、`declared`、`status`、`verified`（可选）、`verification_stage`（可选）、`verify_stages[]`（可选，如 `["ffprobe","decode","ffplay"]`）、`verify_commands[]`（可选，记录 `{tool, phase, command_line}`）、`failure_reason`、`hint`、`command_line`、`exit_code`、`duration_ms`、`stderr_summary`、`raw_stderr`（仅 `--raw` 保留） |
| `warnings[]` | array | 警告数组 |

---

## 5. 版本与兼容性

> **契约冻结**：CLI 命令集（23 个 `result.command`，`hardware` 与 `preflight` 已于 `v1.3.0` 正式转正）、`data.schema` 集（24 个，全 `/v1`）与退出码映射已冻结，
> 由 `internal/core/contracts/freeze_test.go` 在 CI 中守护——任何静默改动都会使测试失败。契约变更必须走主版本升级与 [`VERSIONING.md`](../VERSIONING.md)。
> 外部消费者见 `examples/external-caller/`。

- 每个命令的 `data` 对象必须包含 `schema` 字段并带版本；顶层 `onemoreffmpeg.result/v1` 只表示信封；
- 新增可选字段允许；
- 删除字段、改变字段语义、改变类型、改变 `code` 语义都必须升主版本；
- 消费者必须忽略未知可选字段；
- `ERROR_CODES.md` 与本文档必须同步更新；
- 未来重新开放 Go API / 插件时，不得直接复用 Go 内部结构体作为协议。

---

## 6. 示例文件

示例位于：

```text
docs/reference/schemas/examples/
```

它们是 v1 形状基准，不是完整 JSON Schema Draft 文件。
这些示例即当前 golden 基准，由 `internal/core/contracts/TestValidateExamples` 与 `TestGoldenExamplesCoverEveryFrozenCommand` 在 CI 中守护；

新增或修改命令/schema 必须同步更新示例与冻结测试。
