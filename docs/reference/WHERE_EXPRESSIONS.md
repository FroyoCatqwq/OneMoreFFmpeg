# `--where` 表达式语法与动态字段参考（实验性 / Experimental，v1.4.13）

> **[EXPERIMENTAL / 实验性功能]**
> `--where`（基于 `expr-lang/expr`）当前标记为**实验性功能**，在经过充分真实场景测试并稳定后才会转正。
>
> - **核心定位**：`--where` 是**条件过滤器（类似 SQL `WHERE`）**，只决定**保留哪些数组项或整份文档是否匹配**，**不会裁剪/提取单个字段**；字段详细度用 `--detail`，精确提取字段请配合管道交给 `jq`。
> - **支持的输出格式**：全面支持 `--output-format json`、`--output-format ndjson`、`--output-format cbor`、`--output-format cbor-seq`（二进制 CBOR 须配合 `--output-file` 或管道输出，禁止直打交互式终端）。
> - **支持的 Detail 级别**：全面支持 `--detail compact`、`--detail standard`、`--detail full`（省略 `--detail` 时按标准行为默认为 `compact`）。
> - **作用域边界（本机专用）**：CLI `--where` **仅限本机命令使用**；使用 `serve` / `client` 进行 RPC 调用时，请直接在 RPC 请求体中传入 `"where"` 字段，不要在 `client`/`serve` 命令行上使用 `--where`（会被明确拒绝并返回 `OMF-E7001`）。
> - **不支持的格式**：`text`（人类视图请使用 `--match` / `--flags` / `--status` 或外部 `jq`/`rg`）会返回 `OMF-E1001`。

---

## 0. 定位与边界：过滤（`--where`） vs 档位（`--detail`） vs 提取（`jq`）

| 工具 / 参数 | 职责 | 典型示例 |
| --- | --- | --- |
| **`--where`** | **条件过滤（Filter）**：筛掉不满足条件的列表项或整份文档，**保留完整结构** | `--where "media_type == 'video' && hwaccel == true"` |
| **`--detail`** | **粗粒度字段档位**：选择 `compact` / `standard` / `full` 输出层 | `--detail full` |
| **`jq`** | **精确字段提取与重组（Projection）**：只输出指定字段或重新格式化 | `\| jq '.data.format_probes[].verify_commands'` |

### 三个最容易混淆的场景

1. **裸写字段名（如 `--where "verify_commands"`）不是“只提取该字段”**
    - 这是**真值（Truthy）过滤简写**，等价于 `len(verify_commands) > 0`，含义是“只保留 `verify_commands` 非空的探测项”，匹配后会输出该项的**完整 JSON**。

    - 若只想看 `verify_commands` 数组本身，请接管道提取：

        ```powershell
        one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --detail full --where "verify_commands" | jq '.data.format_probes[].verify_commands'
        ```

2. **复合命令中“项级过滤”与“文档级判定”的区别（以 `hardware` 为例）**
    - 写 **GPU 项级字段**（如 `--where "vendor == 'amd'"`）：直接**裁剪 `gpus` 数组**，只保留 AMD 显卡。
    - 写 **顶层文档字段**（如 `--where "cpu.physical_cores >= 8 && 'AVX2' in cpu.simd && any(gpus, .vendor == 'amd')"`）：判定**整台机器的 `hardware` 文档是否满足条件**——命中时**原样返回整份文档（含全部 GPU）**，不命中时返回 `"data": null`。
3. **条件互斥导致 0 条结果属于正常过滤，不是报错**
    - 例如 `capabilities encoders --where "media_type == 'video' && name contains 'lib' && hwaccel == true"` 返回 0 条，因为 FFmpeg 中 `lib*`（`libx264`、`libx265`、`libsvtav1`、`libaom-av1` 等）均为纯软件编码器（`hwaccel: false`）；
      筛选硬件编码器应写 `--where "media_type == 'video' && hwaccel == true"`（匹配 `_nvenc`、`_amf`、`_qsv`、`_d3d12va`、`_vulkan` 等）。

---

## 1. 工作原理：真正动态匹配当前输出的 JSON / NDJSON

`--where` 不会依赖静态字段白名单，而是直接将当前命令在指定 `--detail` 级别下**实际投影出的 JSON/NDJSON 对象**作为表达式环境：

1. **集合型命令优先按元素过滤，找不到元素字段时自动回退到整份文档过滤**：
    - 如 `hardware` 同时支持 GPU 项级简写（`vendor == 'nvidia' && dedicated_vram_mib >= 4096`）与整份文档嵌套查询（`cpu.physical_cores >= 8 && 'AVX2' in cpu.simd && any(gpus, .vendor == 'nvidia')`）。
    - 如 `preflight --format avi --detail full` 支持按探测项过滤（`verify_commands`、`any(verify_commands, .tool == 'ffprobe')`、`format == 'avi' && 'h263p' in encoders`），也支持按文档字段过滤（`summary.verified >= 1`）。
2. **所有非集合 v2 命令（如 `version`、`env status`、`capabilities all/topic/inspect/batch`、`update` 等）直接对投影后的文档对象求值**：
    - 匹配时返回完整 `data`（NDJSON 输出 1 条 `item` 帧）。
    - 不匹配时，JSON 返回显式 `"data": null`（`ok: true`，退出码 0）；NDJSON 返回 0 条 `item` 帧（仅 `meta` + `end`，`exit_code: 0`）。
3. **支持布尔表达式与真值（Truthy）子字段选择器**：
    - 除了返回 `bool` 的比较表达式外，也可以直接写字段或子字段路径，例如 `--where "verify_commands"`、`--where "gpus"`、`--where "failure_reason"`：
        - `[]` / `{}` / `""` / `0` / `false` / `null` 视为 `false`；
        - 非空数组/对象/字符串、非零数值、`true` 视为 `true`。
4. **按 `--detail` 级别动态可见与智能报错**：
    - `compact` 下只暴露 `compact` 输出中实际存在的字段；若查询了仅在 `standard` 或 `full` 出现的字段（如 `verify_commands`、`raw_line`、`redistributable`），会返回 `OMF-E1001`，并在 `error.cause` 中列出当前 `detail` 级别的真实可用字段，同时提示尝试 `--detail standard` 或 `--detail full`。

---

## 2. `expr-lang` 常用语法速查

> 引号提示：在 PowerShell / Bash / Zsh / Fish 中，请用双引号包裹整个 `--where "..."`，表达式内部字符串使用单引号 `'...'`。

### 2.1 比较、逻辑与成员测试

| 语法 | 说明 | 示例 |
| --- | --- | --- |
| `==`, `!=`, `<`, `<=`, `>`, `>=` | 相等与数值/字符串比较 | `dedicated_vram_mib >= 4096`, `cpu.physical_cores == 16` |
| `&&`, `\|\|`, `!` | 逻辑与、或、非 | `verified && kind == 'encoder'`, `!ok` |
| `'val' in list` | 列表成员包含（**注意用单引号**） | `'libx264' in encoders`, `'AVX2' in cpu.simd` |
| `'val' not in list` | 列表成员不包含 | `'subtitle' not in media_types` |
| `field`（真值判断） | 非空数组/字符串/对象或非零数值为真 | `verify_commands`, `failure_reason`, `gpus` |
| `cond ? a : b` | 三元条件表达式 | `verified ? (format == 'avi') : false` |

### 2.2 嵌套子字段、管道、可选链与 `let` 绑定

| 语法 | 说明 | 示例 |
| --- | --- | --- |
| `a.b.c` / `list[0].k` / `list[-1].k` | 嵌套字段访问与正/负下标 | `cpu.physical_cores >= 8`, `verify_commands[-1].tool == 'ffmpeg'` |
| `list[0:2]` | 切片 | `verify_commands[0:1] \| len() == 1` |
| `x \| fn()` | 管道运算符（将左值作为右函数第一参数） | `verify_commands \| len() >= 2`, `name \| lower() startsWith 'lib'` |
| `a?.b` | 可选链（安全访问可能为空的嵌套字段） | `verify_commands[0]?.tool` |
| `(a?.b ?? 'default') == 'x'` | 空值合并（**与 `==` 混用时必须加括号**） | `(verify_commands[0]?.tool ?? '') == 'ffprobe'` |
| `let x = ...; expr` | 局部绑定变量 | `let tools = map(verify_commands, .tool); 'ffprobe' in tools` |

### 2.3 集合谓词与聚合函数

| 函数 | 说明 | 示例 |
| --- | --- | --- |
| `any(list, pred)` | 至少 1 个元素满足（对象元素用 `.field`，标量用 `#`） | `any(verify_commands, .phase == 'decode' && .tool == 'ffmpeg')` |
| `all(list, pred)` | 所有元素满足 | `all(gpus, .dedicated_vram_mib >= 256)` |
| `one(list, pred)` | 恰好 1 个元素满足 | `one(runtimes, .name == 'cuda')` |
| `none(list, pred)` | 没有任何元素满足 | `none(checks, !.ok)` |
| `filter(list, pred)` | 过滤出子列表 | `filter(verify_commands, .tool == 'ffmpeg') \| len() >= 1` |
| `map(list, expr)` | 投影为新列表 | `'ffprobe' in map(verify_commands, .tool)` |
| `find(list, pred)` | 返回首个匹配元素 | `find(gpus, .vendor == 'nvidia')?.kind == 'discrete'` |
| `count(list, pred)` | 统计匹配个数 | `count(encoders, # startsWith 'lib') >= 1` |
| `len`, `first`, `last`, `uniq`, `sort`, `sum`, `min`, `max`, `keys`, `values` | 常用集合/字典函数 | `len(verify_commands) >= 2`, `'host' in keys(data)` |

### 2.4 字符串内置函数与运算符

| 语法 / 函数 | 说明 | 示例 |
| --- | --- | --- |
| `contains`, `startsWith`, `endsWith` | 子串/前后缀匹配 | `name contains '264'`, `version startsWith '1.4'` |
| `matches` | 正则匹配 | `name matches '^libx26[45]$'` |
| `lower()`, `upper()`, `trim()`, `replace()`, `split()`, `join()` | 字符串变换 | `trim(name) \| lower() == 'aac'` |

---

## 3. 实战示例（JSON & NDJSON，全 Detail 级别）

```powershell
# 1. preflight：过滤包含 verify_commands 的探测项（--where 保留整项；只提取字段请管道接 jq）
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --detail full --where "verify_commands"
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --detail full --where "verify_commands" | jq '.data.format_probes[].verify_commands'
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format ndjson --detail full --where "any(verify_commands, .phase == 'decode' && .tool == 'ffmpeg')"
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --detail full --where "let tools = map(verify_commands, .tool); 'ffprobe' in tools && (verify_commands[0]?.phase ?? '') == 'ffprobe'"

# 2. capabilities：支持 compact / standard / full（lib* 为软件编码器 hwaccel=false，硬件编码器直接筛 hwaccel == true；支持 attributes 与 profile）
one-more-ffmpeg capabilities encoders --output-format json --detail compact --where "name | lower() startsWith 'libx26'"
one-more-ffmpeg capabilities encoders --output-format ndjson --detail standard --where "media_type == 'video' && hwaccel == true" --limit 5
one-more-ffmpeg capabilities encoders --output-format ndjson --detail standard --where "media_type == 'audio' && name contains 'aac'" --limit 5
one-more-ffmpeg capabilities pix-fmts --output-format json --detail standard --where "attributes != nil && attributes.bits_per_pixel >= 24" --limit 5
one-more-ffmpeg capabilities profile --output-format json --detail compact --where "usable == true && counts.encoders > 0"

# 3. hardware：项级简写裁剪 gpus 数组 vs 顶层字段对整份文档做真假判定
one-more-ffmpeg hardware --output-format json --detail compact --where "vendor == 'nvidia' && dedicated_vram_mib >= 4096"
one-more-ffmpeg hardware --output-format json --detail full --where "cpu.physical_cores >= 8 && 'AVX2' in cpu.simd && any(gpus, .vendor == 'nvidia')"

# 3.5 capabilities check-args --verify-decode：按解码回环结果过滤
one-more-ffmpeg capabilities check-args --verify-decode --cmd "ffmpeg -i in.mp4 -c:v rv20 -f avi out.avi" --cmd "ffmpeg -i in.mp4 -c:v libx264 -f mp4 out.mp4" --output-format json --detail standard --where "decode_status == 'failed'"

# 4. 任意 v2 命令（如 detect / version / env status / provider list / doctor）
one-more-ffmpeg detect --output-format json --detail compact --where "usable == true"
one-more-ffmpeg version --output-format json --detail compact --where "os == 'windows' && version startsWith '1.4'"
one-more-ffmpeg provider list --output-format json --detail standard --where "'stable' in channels && (channels | len() >= 2)"
one-more-ffmpeg env status --output-format json --detail full --where "path_contains_current"
```
