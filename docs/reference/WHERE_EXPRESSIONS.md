# `--where` 过滤表达式参考手册（`expr-lang`，v1.4+）

> **文档定位**：`--where` 过滤表达式完整语法、动态全量 JSON 字段表与避坑指南 · **适用版本**：`v1.4.0-pre2`（v1.4 契约 v2） · **相关文档**：[`USAGE.md`](../guides/USAGE.md) · [`MIGRATION.md`](../guides/MIGRATION.md) · [`ERROR_CODES.md`](ERROR_CODES.md)

`one-more-ffmpeg` 从 `v1.4` 起内置 [expr-lang/expr](https://expr-lang.org/) 表达式引擎，支持通过 `--where "<表达式>"` 在服务端直接过滤列表/流式输出。

---

## 1. 四条核心规则（必读）

1. **仅限 JSON / NDJSON 输出（`--output-format json|ndjson`）**：`--where` **只能**与以下两种 JSON 线协议搭配使用：
   - `--output-format json`（单包 `omf.*/v2` JSON 信封）
   - `--output-format ndjson`（流式逐帧 JSON：`meta` → `item` → `end`）
   - `--output-format cbor` / `cbor-seq` 不接入 `--where`（二进制序列面向高效传输，传入 `--where` 会返回 `OMF-E1001`；需要二进制落盘时请配合 `--output <文件>` 或管道重定向，直接输出到交互式终端同样会被 `OMF-E1001` 拦截）
   - 如需对 JSON/NDJSON 做更复杂的二次裁剪或聚合，可配合手动安装的 `jq` 或 `ripgrep`（`rg`）处理。
2. **人类 `text` 模式不接入 `--where`**：默认文本模式（或 `--output-format text`）传入 `--where` 会直接返回 `OMF-E1001`。人类阅读请使用原生过滤参数：
   - `--match <关键字>`（`capabilities` 列表按名称/描述匹配）
   - `--flags <标志>`（`capabilities` 列表按标志匹配，如 `--flags Audio`）
   - `--status <状态>`（`preflight` 按状态筛选，如 `--status verified`）
   - 注：`--detail compact|standard|full`、`--limit N`、`--cursor <游标>`、`--output <文件>` 在人类 `text` 模式下仍然可用。
3. **旧版 `--json`（v1）不接入 `--where`**：`--json --where ...` 会明确返回 `OMF-E1001`（不会静默忽略），请改用 `--output-format json`。
4. **强制全量动态绑定（`--detail full`）**：使用 `--where` 时，未显式传 `--detail` 会**自动默认提升为 `--detail full`**，使表达式与实际输出的完整 JSON 字段树一一对应；若显式传入 `--detail compact` 或 `--detail standard`，会直接返回 `OMF-E1001`（避免裁剪字段导致语义错位）。对于复合命令（如 `hardware`），`--where` 同时支持按完整 JSON 文档路径求值（例如 `any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends`、`cpu.physical_cores >= 8 && 'AVX2' in cpu.simd`，不匹配时 JSON 返回 `"data": null`、NDJSON 返回 0 条 item）以及单条 GPU 简写（例如 `dedicated_vram_mib == 485`）。

---

## 2. Shell 引号规范（最常见踩坑）

**必须用双引号 `"..."` 包裹整条 `--where` 表达式，表达式内部的字符串字面量用单引号 `'...'`。**

如果不加外层双引号，PowerShell / Bash 会先按空格和 `&&` 把命令行切碎，导致 `one-more-ffmpeg` 收到多余位置参数并报错 `OMF-E7001: unexpected positional arguments`：

```powershell
# 错误：没加外层双引号，Shell 会把空格和 && 当成命令分隔符
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --where verified == true && kind == 'format'

# 正确（PowerShell / Bash / Zsh / CMD 通用）
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --where "verified == true && kind == 'format'"
```

---

## 3. `expr` 常用语法大全（含数组、字符串、逻辑、空值）

`--where` 采用**严格类型编译**（`expr.Env(schema)` + `expr.AsBool()`）：
- 表达式最终结果必须是布尔值（`bool`）；
- **不存在隐式类型转换**（例如不能拿 `bool` 和 `1` 或 `'ok'` 比较）；
- **所有字符串字面量都必须加单引号**（例如 `'libx264'`），不加引号会被当成字段名并报 `unknown name`。

### 3.1 数组（列表）字段语法——重点必看！

很多字段的类型是字符串数组（`[]string`），例如 `preflight` 的 `encoders` / `media_types`、`provider list` 的 `channels` / `variants` / `linkages`、`detect` 的 `sources`。

**判断数组里是否包含某个元素，必须用 `'元素' in 数组字段`（元素在左，数组在右）！**

```powershell
# 假设某条探测结果的 encoders 为 ["libx264", "aac"]

# ❌ 误区 1：写成 encoders == ['libx264']
#    含义是「整个数组必须严格等于只有 1 个元素的 ['libx264']」，
#    因为实际数组是 ["libx264", "aac"]，所以永远匹配不到（返回 0 条）！
one-more-ffmpeg preflight --codecs libx264+aac --format avi --output-format ndjson --where "format == 'avi' && encoders == ['libx264']"

# ❌ 误区 2：写成 encoders == [libx264] 或 encoders == libx264
#    libx264 没加单引号，expr 会把它当成一个字段名，直接报错 unknown name libx264！

# ❌ 误区 3：把不存在的字段写进 in 右边（如 'libx264' in decoders）
#    preflight 没有 decoders 字段，会报 unknown name decoders，并在 cause 里列出全部可用字段。

# ✅ 正确写法 1：判断数组是否包含某元素（最常用）
one-more-ffmpeg preflight --codecs h263p+libmp3lame --codecs libx264+aac --format avi --output-format ndjson --where "format == 'avi' && 'libx264' in encoders"

# ✅ 正确写法 2：判断同时包含多个元素
one-more-ffmpeg preflight --codecs libx264+aac --format avi --output-format ndjson --where "'libx264' in encoders && 'aac' in encoders"

# ✅ 正确写法 3：判断不包含某元素（not in）
one-more-ffmpeg preflight --codecs h263p+libmp3lame --codecs libx264+aac --format avi --output-format ndjson --where "not ('h263p' in encoders)"

# ✅ 正确写法 4：按数组长度或高阶谓词函数筛选（len / any / all / none / count）
--where "len(encoders) >= 2"                              # 组合编码器数量 >= 2
--where "any(encoders, {# startsWith 'lib'})"             # 任意一个编码器以 lib 开头
--where "all(encoders, {# != 'h263p'})"                   # 所有编码器都不是 h263p
--where "count(encoders, {# contains '264'}) > 0"         # 包含 264 的编码器个数 > 0
```

> 记忆口诀：**判断「包不包含」用 `'值' in 字段`；判断「整组完全一样」才用 `字段 == ['值1', '值2']`。**

### 3.2 字符串常用操作

| 运算符 / 写法 | 含义 | 示例 |
|---|---|---|
| `==` / `!=` | 精确相等 / 不相等（区分大小写） | `media_type == 'audio'`、`status != 'skipped'` |
| `contains` | 包含子串 | `name contains '264'`、`description contains 'NVIDIA'` |
| `startsWith` | 前缀匹配 | `name startsWith 'h264_'` |
| `endsWith` | 后缀匹配 | `name endsWith '_nvenc'` |
| `matches` | Go 正则表达式匹配 | `name matches '^(h264\|hevc)_'` |
| `in [...]` | 字段值是否在指定候选集合中 | `status in ['supported', 'skipped']`、`vendor in ['nvidia', 'amd']` |

### 3.3 布尔值、数字与可空字段（`nil`）

| 字段类型 | 合法写法 | 常见错误写法（均报 `OMF-E1001`） |
|---|---|---|
| `bool` | `verified == true`、`verified == false`、简写 `verified`、`!verified` | `verified == 1`、`verified == 'ok'`、`verified == ok` |
| `int` / `uint64` | `dedicated_vram_mib >= 4096`、`index == 0`、`probe_duration_ms < 500` | `dedicated_vram_mib >= '4096'` |
| 可空布尔 `*bool`（如 `hwaccel`、`accessible`） | `hwaccel == true`、`hwaccel != true`、`hwaccel == nil` | `hwaccel == 'true'` |

### 3.4 逻辑组合与括号优先级

- 与：`&&`（或 `and`）
- 或：`||`（或 `or`）
- 非：`!`（或 `not`）
- 括号：`(...)` 明确优先级，混合使用 `&&` 与 `||` 时务必加括号：

```powershell
--where "(media_type == 'video' && hwaccel == true) || name == 'libx264'"
```

---

## 4. 支持 `--where` 的 9 个命令与完整字段表

所有支持 `--where` 的命令都支持 Shell 动态补全（输入 `--where <Tab>` 可直接看到可用字段与示例表达式）。

### 4.1 `capabilities <kind>`（全部 15 种列表子命令）
适用子命令：`encoders`、`decoders`、`codecs`、`filters`、`formats`、`muxers`、`demuxers`、`devices`、`hwaccels`、`protocols`、`bsfs`、`pix-fmts`、`layouts`、`sample-fmts`、`buildconf`（以及 `capabilities list <kind>` / `--only <kind>`）。

| 字段 | 类型 | 说明 |
|---|---|---|
| `name` | `string` | 能力名称（如 `aac`、`libx264`、`h264_nvenc`） |
| `kind` | `string` | 能力分类名（如 `encoders`） |
| `media_type` | `string` | 媒体类型：`video`、`audio`、`subtitle`、`data` 或空字符串 `""` |
| `hardware` | `string` | 硬件后端提示（如有） |
| `hwaccel` | `*bool` | 是否硬件加速：`true`、`false` 或 `nil` |
| `description` | `string` | FFmpeg 描述文本 |
| `flags` | `string` | 解析后的可读标志字符串 |
| `raw_line` | `string` | FFmpeg 原始输出行 |

```powershell
one-more-ffmpeg capabilities encoders --output-format json --where "media_type == 'audio'" --limit 5
one-more-ffmpeg capabilities encoders --output-format ndjson --where "media_type == 'video' && hwaccel == true"
one-more-ffmpeg capabilities filters --output-format json --where "name startsWith 'scale' || name contains 'crop'"
```

### 4.2 `capabilities check-args`

| 字段 | 类型 | 说明 |
|---|---|---|
| `index` | `int` | 命令序号（从 `0` 开始） |
| `command` | `string` | 被检查的 FFmpeg 命令文本 |
| `valid` | `bool` | 总体是否合法 |
| `static_valid` | `bool` | 静态检查是否通过 |
| `probe_status` | `string` | 实测探测状态（如 `passed`、`failed`、`skipped`） |
| `mode` | `string` | 检查模式 |
| `probe_duration_ms` | `int64` | 探测耗时（毫秒） |

```powershell
one-more-ffmpeg capabilities check-args --output-format json --where "valid == false" -- -i in.mp4 out.mp4
```

### 4.3 `preflight`（同时支持 `checks` 与 `format_probes`）

- 探测硬件/编码器（`--scope hardware|all`）时，`--where` 过滤 `checks`；
- 探测封装格式兼容性（`--format ... --codecs ...`）时，`--where` 过滤 `format_probes`。

| 字段 | 类型 | 适用范围 | 说明 |
|---|---|---|---|
| `kind` | `string` | 通用 | `encoder`、`hwaccel`，格式探测时固定为 `'format'` |
| `name` | `string` | 通用 | 检查项名；格式探测时等于容器名（如 `'avi'`） |
| `backend` | `string` | `checks` | 硬件后端（如 `nvenc`、`qsv`、`vaapi`；格式探测时为 `""`） |
| `declared` | `bool` | 通用 | FFmpeg 构建是否声明支持 |
| `verified` | `bool` | 通用 | 是否通过真实短链 / 回环验证 |
| `status` | `string` | 通用 | `supported`、`declared_but_failed`、`not_declared`、`skipped` |
| `failure_reason` | `string` | 通用 | 失败原因码（成功时为 `""`） |
| `format` | `string` | `format_probes` | 容器格式名（如 `'avi'`、`'mp4'`、`'mkv'`） |
| `encoders` | `[]string` | `format_probes` | 参与测试的编码器数组（如 `['libx264', 'aac']`，用 `'libx264' in encoders`） |
| `media_types` | `[]string` | `format_probes` | 流媒体类型数组（如 `['video', 'audio']`，用 `'audio' in media_types`） |
| `codec_key` | `string` | `format_probes` | 归一化编码组合键（如 `'h264+aac'`、`'h263p+mp3'`） |

```powershell
# 筛选验证通过的格式探测
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --where "verified == true"

# 筛选 avi 容器中包含 libx264 编码器的组合（注意数组用 '值' in encoders）
one-more-ffmpeg preflight --codecs h263p+libmp3lame --codecs libx264+aac --format avi --output-format ndjson --where "format == 'avi' && 'libx264' in encoders"

# 筛选硬件预检中已实测通过的硬件编码器
one-more-ffmpeg preflight --scope hardware --output-format json --where "verified == true && kind == 'encoder'"
```

### 4.4 `detect`

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | `string` | 安装 ID |
| `version` | `string` | 检测到的 FFmpeg 版本 |
| `status` | `string` | 状态（如 `'ok'`、`'broken'`） |
| `ffmpeg` / `ffprobe` / `ffplay` | `string` | 三个可执行文件路径 |
| `root_dir` | `string` | 安装根目录 |
| `sources` | `[]string` | 发现来源数组（如 `['path']`、`['managed']`，用 `'path' in sources`） |
| `fingerprint` | `string` | 安装内容指纹 |

```powershell
one-more-ffmpeg detect --output-format json --where "status == 'ok' && 'path' in sources"
```

### 4.5 `hardware`（支持完整 JSON 路径与 GPU 单条简写）

- **完整文档路径字段**（与 `--output-format json --detail full` 输出的 `data.*` 树完全一致）：`host`（`os`, `arch`, `platform`, `x64_level`, `windows_build` 等）、`cpu`（`physical_cores`, `logical_cores`, `brand`, `vendor`, `simd`, `cache_l2_kb`, `cache_l3_kb`）、`memory`（`total_mib`, `available_mib`）、`gpus`、`candidate_backends`、`runtimes`（`name`, `state`, `version`, `library`）、`collected_at`。当文档级谓词不匹配时，JSON 信封返回 `"data": null`，NDJSON 返回 `0` 条 `item`。
- **GPU 列表简写字段**（直接过滤 `data.gpus`）：`index`、`name`、`vendor`、`kind`、`dedicated_vram_mib`、`driver_version`、`accessible`。

| 字段 | 类型 | 说明 |
|---|---|---|
| `index` | `int` | GPU 索引 |
| `name` | `string` | GPU 型号名称 |
| `vendor` | `string` | 厂商（如 `'nvidia'`、`'amd'`、`'intel'`、`'apple'`） |
| `kind` | `string` | 显卡类型（`'discrete'` 独显、`'integrated'` 核显等） |
| `dedicated_vram_mib` | `uint64` | 独立显存容量（MiB） |
| `driver_version` | `string` | 驱动版本 |
| `accessible` | `*bool` | 运行时可访问性探测结果 |

```powershell
one-more-ffmpeg hardware --output-format json --where "any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends"
one-more-ffmpeg hardware --output-format json --where "cpu.physical_cores >= 8 && 'AVX2' in cpu.simd"
one-more-ffmpeg hardware --output-format json --where "any(runtimes, .name == 'cuda' && .state == 'supported')"
one-more-ffmpeg hardware --output-format json --where "vendor == 'nvidia' && dedicated_vram_mib >= 4096"
```

### 4.6 `provider list`

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | `string` | 渠道 ID（`'official'`、`'martin-riedl'` 或自定义 ID） |
| `repository` | `string` | 来源仓库或域名 |
| `channels` | `[]string` | 支持通道数组（如 `['daily', 'stable']`，用 `'stable' in channels`） |
| `variants` | `[]string` | 支持变体数组（如 `['gpl', 'lgpl', 'nonfree']`，用 `'gpl' in variants`） |
| `linkages` | `[]string` | 支持链接方式数组（如 `['static', 'shared']`） |
| `redistributable` | `bool` | 是否允许再分发 |

```powershell
one-more-ffmpeg provider list --output-format json --where "id == 'official' && 'stable' in channels"
```

### 4.7 `journal list`

| 字段 | 类型 | 说明 |
|---|---|---|
| `id` | `string` | 事务日志 ID |
| `action` | `string` | 操作类型（如 `'install'`、`'uninstall'`、`'upgrade'`、`'env.set'`） |
| `status` | `string` | 事务状态（`'pending'`、`'committed'`、`'rolled_back'`、`'failed'`） |
| `target` | `string` | 目标路径或标识 |
| `created_at` / `updated_at` | `string` | RFC 3339 时间戳 |

```powershell
one-more-ffmpeg journal list --output-format json --where "status == 'pending'"
```

### 4.8 `validate` 与 4.9 `doctor`

| 字段 | 类型 | 说明 |
|---|---|---|
| `name` | `string` | 检查项名称 |
| `ok` | `bool` | 是否通过 |
| `detail` | `string` | 检查详情 |

```powershell
one-more-ffmpeg doctor --output-format json --where "ok == false"
one-more-ffmpeg validate --output-format json --where "name contains 'ffmpeg'"
```

---

## 5. 不支持 `--where` 的命令清单

以下非列表命令传入 `--where` 会直接返回 `OMF-E1001`：
- `capabilities all`、`capabilities topic`、`capabilities options`、`capabilities common-args`、`capabilities inspect`、`capabilities batch`
- `version`、`resolve`、`download`、`install`、`uninstall`、`upgrade`、`one-key-install-ffmpeg`、`one-key-uninstall-ffmpeg`、`update`
- `env status`、`env set`、`env unset`、`env rollback`
- `provider add`
- `journal rollback`、`journal prune`
- `completion *`

---

## 6. 常见报错速查与排查

| 报错信息 | 原因 | 解决方法 |
|---|---|---|
| `OMF-E7001: unexpected positional arguments` | `--where` 表达式未加外层双引号，被 Shell 按空格/`&&` 拆散 | 用双引号包裹整个表达式：`--where "verified == true && kind == 'format'"` |
| `OMF-E1001: --where is only supported with --output-format json or ndjson` | 在人类 `text`、`cbor`/`cbor-seq` 或旧版 `--json` 下使用了 `--where` | 改用 `--output-format json` 或 `--output-format ndjson`；人类模式请改用 `--match`/`--flags`/`--status` |
| `OMF-E1001: --where requires --detail full` | 与 `--where` 同时显式传入了 `--detail compact` 或 `--detail standard` | 省略 `--detail`（自动默认 `full`）或显式传 `--detail full` |
| `compile filter ... unknown name <x>` | 字段名拼错，或字符串值漏加单引号（如 `[libx264]`、`== ok`） | 字符串值加单引号 `'libx264'`；查看报错 `cause` 中的 `available fields` 或按 `--where <Tab>` 补全 |
| `compile filter ... mismatched types bool and int/string` | 拿布尔字段与数字或字符串比较（如 `verified == 1`、`verified == 'ok'`） | 改为 `verified == true`、`verified == false` 或直接写 `verified` |
| 数组条件写 `encoders == ['libx264']` 返回 0 条 | `==` 要求整个数组完全一致，而实际数组含多个元素（如 `["libx264","aac"]`） | 改为包含判断：`'libx264' in encoders` |
| `OMF-E1001: refusing to write raw binary CBOR to an interactive terminal` | 在交互式终端直接输出 `cbor` / `cbor-seq` | 加上 `--output ./out.cbor` 或通过管道重定向给下游程序 |

