# CLI 契约参考（v1.4 / 契约 v2 现行）

> **文档定位**：OneMoreFFmpeg `v1.4` 数据契约 v2（`omf.*/v2`）权威规范 · **适用版本**：`v1.4.13` · **配套文档**：[`ERROR_CODES.md`](ERROR_CODES.md) · [`WHERE_EXPRESSIONS.md`](WHERE_EXPRESSIONS.md) · [`schemas/README.md`](schemas/README.md) · [`INTEGRATION.md`](../guides/INTEGRATION.md)
>
> **历史 v1 归档**：旧版 `--json`（`onemoreffmpeg.result/v1` / `onemoreffmpeg.error/v1`）与 `--lae-compat` / `LAE_FFMPEG_DIR` 已在 **`v1.4.0-pre4` 正式移除**；
> 完整 `v1.3.x` 契约文档归档保留于 [`archive/CLI_SCHEMA_V1.md`](archive/CLI_SCHEMA_V1.md) 与 [`schemas/CONTRACT_SCHEMA.md`](schemas/CONTRACT_SCHEMA.md)。

## 1. 设计原则与传输格式

OneMoreFFmpeg 的机器对外 API 统一由全局 `--output-format` 驱动：

> **stdout 只写机器结果；stderr 只写日志、进度条与人类错误。**

| `--output-format` | 说明 | 适用场景 |
|---|---|---|
| `text`（默认） | 人类可读文本；可叠加 `--compact`（去空行/去多余缩进）与 `--raw`（原始表） | 交互终端、`rg`/`grep`/`awk`/`cut`/`head`/`less` 文本管道 |
| `json` | 单行紧凑单对象契约 v2 信封（`omf.<domain>/v2` / `omf.error/v2`） | **`jq`、`jid`、`fx`**、外部脚本、CI、跨语言集成 |
| `ndjson` | 逐行流式帧（`omf.stream/v2`：`meta` → `item*` → `end`/`error`） | **`jq -c`、`jid`**、大列表流式消费、低内存管道 |
| `cbor` | RFC 8949 确定性 CBOR 单对象信封 | 高性能跨进程/本地服务序列化 |
| `cbor-seq` | RFC 8742 CBOR Sequence 流式帧 | 高性能流式二进制管道 |

> **`--output-format` vs `--compact` vs `--detail` 职责边界（切勿混淆）**：
>
> | 参数 | 作用对象 | 行为说明 | 典型外部工具 |
> |---|---|---|---|
> | `--output-format json\|ndjson` | **输出序列化格式** | 输出单行紧凑结构化 JSON / NDJSON（本身即无缩进紧凑格式，无需再加 `--compact`） | `jq`、`jid`、`fx`、Python/Go/JS 脚本、CI |
> | `--compact` | **仅限 `text` 人类模式** | 去除空白行并压缩行内多余缩进，生成紧凑的按行文本；在 `json`/`ndjson`/`cbor`/`cbor-seq` 模式下为 **no-op（不生效）** | `rg`（ripgrep）、`grep`、`awk`、`cut`、`head`、`less` |
> | `--detail compact\|standard\|full` | **数据字段丰度** | 控制返回字段集大小（默认 `compact`），对 `text` 与结构化格式均生效，与 `--compact` 正交 | 任何需要精简或全量字段的消费方 |

关键约束：

- **纯文本互斥**：`--help`、`help`、`--usage`、`--in-detail-usage` 与 `completion` 仅支持纯文本，传入 `--output-format json|ndjson|cbor|cbor-seq` 时以 `OMF-E1001` 错误信封拒绝；
- **TTY 二进制防护**：交互式终端直接请求 `cbor` / `cbor-seq` 且未指定 `--output-file <FILE>` 时返回 `OMF-E1001`，防止向终端刷二进制乱码；
- **原子文件落盘**：传入 `--output-file <FILE>` 时经临时文件原子替换写入目标路径，避免半截文件（仅限本机命令）；
- **日志隔离**：结构化输出模式下 stderr 默认保持干净，仅在显式开启 `--log-level info|debug|trace`（且未传 `--quiet`）时输出结构化日志与 FFmpeg 命令行。

---

## 2. 单对象成功信封（`omf.<domain>/v2`）

机器可读定义：[`schemas/v2/envelope_v2.schema.json`](schemas/v2/envelope_v2.schema.json) · [`schemas/v2/contract_v2.cddl`](schemas/v2/contract_v2.cddl)

```json
{
  "schema": "omf.version/v2",
  "ok": true,
  "command": "version",
  "detail": "compact",
  "data": {
    "name": "OneMoreFFmpeg",
    "version": "1.4.13",
    "os": "linux",
    "arch": "amd64"
  }
}
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schema` | string | 是 | 匹配 `^omf\.[a-z]+/v2$`，按命令领域标识（见 §5） |
| `ok` | boolean | 是 | 固定 `true` |
| `command` | string | 是 | 规范命令名；二级命令用点号连接，如 `provider.list`、`env.status`、`journal.list` |
| `detail` | string | 否 | 当前投影详细度：`compact`（默认）\| `standard` \| `full` |
| `data` | any | 是 | 命令载荷（对象、数组，或被 `--where` 过滤未命中时显式为 `null`） |
| `warnings` | array | 否 | 非致命告警数组 `[{code, message, details?}]`（`OMF-Wxxxx`） |
| `cursor` | string | 否 | 列表分页游标，配合 `--limit` / `--cursor` 继续拉取（能力列表 `total` 恒为筛选后命中总数且 0 命中显式输出 `0`，原始总数见 `total_unfiltered`；`check-args` 分页保持 `total == valid + invalid` 并双写 `next_cursor`） |

---

## 3. 单对象错误信封（`omf.error/v2`）

详见 [`ERROR_CODES.md`](ERROR_CODES.md)。所有结构化失败输出均返回：

```json
{
  "schema": "omf.error/v2",
  "ok": false,
  "command": "detect",
  "error": {
    "code": "OMF-E1001",
    "message": "directory does not exist",
    "details": {
      "path": "C:/Tools/FFmpeg"
    },
    "cause": "optional upstream diagnostic"
  }
}
```

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `schema` | string | 是 | 固定 `omf.error/v2` |
| `ok` | boolean | 是 | 固定 `false` |
| `command` | string | 是 | 触发错误的命令名（未知命令时可为 `"root"`） |
| `error.code` | string | 是 | 稳定错误码（`OMF-E[0-9]{4}`） |
| `error.message` | string | 是 | 短错误描述（≤ 200 字符） |
| `error.details` | object | 否 | 机器可读上下文 |
| `error.cause` | string | 否 | 上游诊断摘要（非稳定字段） |

---

## 4. 流式帧协议（`omf.stream/v2`：`ndjson` / `cbor-seq`）

机器可读定义：[`schemas/v2/stream_frame_v2.schema.json`](schemas/v2/stream_frame_v2.schema.json)

流式模式按 `meta` → `item`（0..N 条）→ `end`（或 `error`）顺序输出，`seq` 从 `1` 起严格单调递增：

```json
{"type":"meta","seq":1,"schema":"omf.provider/v2","command":"provider.list","detail":"compact"}
{"type":"item","seq":2,"item":{"id":"official","kind":"builtin"}}
{"type":"end","seq":3,"count":1,"exit_code":0}
```

- 失败帧：`{"type":"error","seq":N,"exit_code":1,"error":{"code":"OMF-E...","message":"..."}}`；
- 分页支持：`--limit <N>` 与 `--cursor <TOKEN>` 同时适用于 `json` 与 `ndjson`/`cbor-seq` 列表输出；
- 单帧边界防护：NDJSON 解码器（`contractv2.DecodeStream` 与 `pkg/rpcclient.StreamRawNDJSON`）强制单帧上限 `32 MiB`，CBOR 解码器强制单文档上限 `16 MiB` 及嵌套/元素数上限，防范异常无换行流或恶意载荷引发 OOM。

---

## 5. 全部命令与 v2 Schema 映射

`internal/core/contractv2/schema.go` 注册了全部 v2 Schema 标识符（共 20 个，涵盖全部现行 CLI 命令及预留 `omf.server/v2`）：

| 命令 | `command` 字段 | v2 `schema` | 默认行为与说明 |
|---|---|---|---|
| `version` | `version` | `omf.version/v2` | 构建/运行时版本与平台信息（只读） |
| `detect` | `detect` | `omf.detect/v2` | 自动/显式发现 FFmpeg 三件套（只读） |
| `validate` | `validate` | `omf.validate/v2` | 校验指定或自动发现的 FFmpeg 三件套（只读） |
| `capabilities` / `capabilities all` / `capabilities <kind>` / `list` / `profile` / `options` / `common-args` / `topic` / `inspect` / `batch` / `check-args` | `capabilities` | `omf.capabilities/v2` | 19 项能力探测、聚合画像（`profile`）、常用参数、复合表达式解析、批量查询（含 `--count-only`）与命令预检（详见 [`CAPABILITIES.md`](CAPABILITIES.md)） |
| `hardware` | `hardware` | `omf.hardware/v2` | 主机 CPU/SIMD、内存、GPU 与硬件加速运行时画像（只读） |
| `preflight` | `preflight` | `omf.preflight/v2` | 10 帧短链实测预检（`declared` vs `runnable`）与往返校验（只读） |
| `doctor` | `doctor` | `omf.doctor/v2` | 安装、环境与事务健康诊断（`--strict` 不健康返回 `OMF-E6006`） |
| `provider list` | `provider.list` | `omf.provider/v2` | 列出内置与自定义下载源（离线只读） |
| `provider add` | `provider.add` | `omf.provider/v2` | 注册自定义 direct/directory 源（默认 dry-run，`--apply` 落盘至 `providers.toml`） |
| `resolve` | `resolve` | `omf.release/v2` | 解析上游/自定义发布元数据与资产清单（含 SHA-256 锁定） |
| `download` | `download` | `omf.artifact/v2` | HTTP Range 续传、动态镜像池故障切换与 SHA-256 校验下载 |
| `install` | `install` | `omf.install/v2` | 受管目录原子安装、三件套校验与事务记录（默认 dry-run） |
| `uninstall` | `uninstall` | `omf.uninstall/v2` | 隔离至 quarantine 或 `--purge` 删除受管安装（默认 dry-run） |
| `upgrade` | `upgrade` | `omf.upgrade/v2` | 升级当前受管 FFmpeg（默认直接应用，`--dry-run`/`--check` 预览，`--save-old` 保留旧版） |
| `one-key-install-ffmpeg` | `one-key-install-ffmpeg` | `omf.install/v2` | 别名 `one-install`/`one-key-install`；默认执行 resolve+download+install+env（`--dry-run` 预览） |
| `one-key-uninstall-ffmpeg` | `one-key-uninstall-ffmpeg` | `omf.uninstall/v2` | 别名 `one-uninstall`/`one-key-uninstall`；一键清理受管安装与环境（`--dry-run` 预览） |
| `env status` | `env.status` | `omf.env/v2` | 检查受管 PATH / shim / profile 状态（只读） |
| `env set` | `env.set` | `omf.env/v2` | 配置受管 PATH / shim / shell rc（默认 dry-run，`--apply` 生效） |
| `env unset` | `env.unset` | `omf.env/v2` | 移除受管 PATH / shim / shell rc 托管块（默认 dry-run） |
| `env rollback` | `env.rollback` | `omf.env/v2` | 按 journal ID 回滚环境变更（默认 dry-run） |
| `journal list` | `journal.list` | `omf.journal/v2` | 列出所有受管操作审计日志（只读） |
| `journal rollback` | `journal.rollback` | `omf.journal/v2` | 按 journal ID 回滚安装/环境事务（默认 dry-run） |
| `update` | `update` | `omf.update/v2` | 检查或应用 OneMoreFFmpeg 自身更新（默认 dry-run，`--apply` 原子替换，`--recover` 崩溃恢复） |
| `serve` | `serve` | `omf.server/v2`（Connect-RPC v2 `omf.rpc/v2`） | `[EXPERIMENTAL]` 启动本地 IPC（Windows Named Pipe / Linux UDS `0600`，优先 `h2c`）、TLS 1.3（`https://` HTTP/3 → HTTP/2、严格 `quic://`）或明文 `http://`（默认 `h2c` + RFC 7540 `Upgrade: h2c` 自动升级）Connect-RPC v2 服务端（`json`/`cbor`/`ndjson` 三线编码 + `Accept: application/x-ndjson` 原始流式输出，19 个 `/omf.v2.Service/*` Procedure，支持 `--default-*` 默认目标、`--auth-token`/`OMF_RPC_TOKEN` Bearer 鉴权与 `X-Request-Id`；HTTP/1.1 已弃用 `OMF-W1009`，旧前缀别名 `h3://`/`h2://`/`h2c://` 归一化并提示 `OMF-W1010`，支持 `--disable-http1`；明文 TCP 须显式 `--insecure-http` 并输出 `OMF-W1008`；macOS 仅作为客户端，不支持 `serve`） |
| `client` (`ping` / `methods` / `call` / `exec`) | `client.*` | 透传远端 `omf.*/v2` 或 `omf.server/v2` | `[EXPERIMENTAL]` 通过本地 IPC（`h2c`）、`https://` / `quic://`（HTTP/3 → HTTP/2）或 `http://`（优先 `h2c`；旧别名 `h3://`/`h2://`/`h2c://` 归一化并提示 `OMF-W1010`）连接运行中的 Connect-RPC v2 `serve` 实例，支持 `--rpc-codec json\|cbor\|ndjson`、`--auth-token`/`OMF_RPC_TOKEN`、`--disable-http1`、`--params-file` / `--params -`（HTTP/1.1 协商触发 `OMF-W1009` 弃用告警；Windows / Linux / macOS 全平台支持） |
| `mcp serve` | `mcp.serve` | MCP JSON-RPC 2.0（默认 stdio NDJSON；加 `--listen` 时为纯只读 Streamable HTTP `omf.mcp/streamable-http`） | `[EXPERIMENTAL]` 启动严格只读 MCP 服务端，暴露 14 个 FFmpeg 诊断工具与 3 个只读资源（默认 stdio；传入 `--listen` 时启用纯只读 Streamable HTTP，支持 `--default-*` 默认目标、每请求 `X-OMF-Default-*` Header 覆写与显式局域网 IP Host 自动放行，绝不暴露 Connect-RPC；拒绝 `--output-format`/`--where`/`--output-file`） |
| `completion` | — | 纯文本（不支持结构化输出） | 生成/安装 `bash`/`zsh`/`fish`/`pwsh`/`powershell` 动态补全（拒绝 `cmd`） |

> 完整子命令参数表由代码自动生成，见 [`CLI_REFERENCE.md`](CLI_REFERENCE.md)。

---

## 6. 投影详细度（`--detail`）与动态过滤（`--where`）

- **`--detail compact`（默认）**：低 token、高信号摘要字段，适合高频脚本与 AI/自动化代理；能力类响应在 `compact` 档位仍保留 `installation_id` 与 `fingerprint` 便于跨调用关联；
- **`--detail standard`**：平衡视图，保留常用诊断与元数据；
- **`--detail full`**：完整结构化载荷（包含历史 v1 对等的全部业务字段）；
- **`--where <EXPR>` `[EXPERIMENTAL, LOCAL-ONLY]`**：基于 `expr-lang` 的**条件过滤器**（只负责筛选列表项或判定整份文档是否匹配，不裁剪字段；
  精确提取字段请配合 `jq`）。直接绑定当前 `--detail` 投影后的真实字段树（复合命令写元素字段裁剪主数组，写顶层字段判定整份文档），支持嵌套子字段、非布尔真值、`?.`、`??`、管道 `|` 与集合函数；
  支持 `--output-format json|ndjson|cbor|cbor-seq`（`text` 下返回 `OMF-E1001`）；**仅限本机命令使用**，RPC 调用请使用请求体中的 `"where"` 字段。
  完整语法与示例见 [`WHERE_EXPRESSIONS.md`](WHERE_EXPRESSIONS.md)。

---

## 7. 全局参数总览

| 参数 | 默认值 | 说明 |
|---|---|---|
| `--output-format <FMT>` | `text` | `text`（默认人类可读）\| `json\|ndjson`（单行紧凑 JSON，供 `jq`/`jid`/`fx`/脚本使用）\| `cbor\|cbor-seq`（二进制，`omf.*/v2`） |
| `--detail <LEVEL>` | `compact` | 字段丰度投影：`compact\|standard\|full`（控制返回字段集，与 `--compact` 正交） |
| `--where <EXPR>` | 无 | `[EXPERIMENTAL, LOCAL-ONLY]` 动态 `expr-lang` 过滤（支持 `json\|ndjson\|cbor\|cbor-seq`；RPC 请用请求体 `where`） |
| `--limit <N>` | `0`（不限） | 列表/流式输出最大条数 |
| `--cursor <TOKEN>` | 无 | 分页游标 |
| `--output-file <FILE>` | stdout | 原子写入目标文件（推荐用于 `cbor`/`cbor-seq`，仅限本机命令） |
| `--no-cache` | `false` | 跳过本地能力与预检缓存 |
| `--compact` | `false` | **仅限 `text` 模式**：去空行、压缩进的按行紧凑文本，供 `rg`/`grep`/`awk`/`cut`/`head`/`less` 管道使用；在 `json`/`ndjson`/`cbor` 下不生效（对接 `jq`/`jid` 请用 `--output-format json\|ndjson`） |
| `--raw` | `false` | 包含 FFmpeg 原始输出字段 / 原生未展开表 |
| `--proxy <URL>` | 自动识别 | HTTP/HTTPS/SOCKS5/SOCKS5H 代理；Windows/macOS 自动识别 OS 系统代理，Linux 仅读取标准环境变量 `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`（`OMF_NO_SYSTEM_PROXY=1` 禁用 OS 系统代理） |
| `--github-mirror <MODE>` | `auto` | `auto`（直连失败回退动态镜像池）\| `fast`（优先动态测速最快节点）\| `off`（仅直连）\| 自定义 `https://` 前缀；支持 `ONE_MORE_FFMPEG_GITHUB_MIRROR` |
| `--log-level <LEVEL>` | `info` | `error\|warn\|info\|debug\|trace`（`info`/`debug`/`trace` 在 stderr 输出 FFmpeg 命令行） |
| `--quiet` | `false` | 强制 `error` 级并抑制进度条与命令日志 |
| `--in-detail-usage` / `--usage` | `false` | 打印内置详细使用指南（支持按命令/子命令限定范围，与结构化输出互斥返回 `OMF-E1001`） |

未知子命令、未知 flag 或多余位置参数均返回 `OMF-E7001`（退出码 `2`）。`--release <FILE>` 兼容 UTF-8（含 BOM）与 UTF-16LE/BE。

---

## 8. 历史 v1 契约归档

如需查阅 `v1.3.x` 的 `onemoreffmpeg.result/v1` / `onemoreffmpeg.error/v1` 完整字段表与 29 份黄金示例，请访问：

- [`archive/CLI_SCHEMA_V1.md`](archive/CLI_SCHEMA_V1.md) — v1 完整 CLI 契约归档文档
- [`schemas/CONTRACT_SCHEMA.md`](schemas/CONTRACT_SCHEMA.md) — v1 Schema 字段规范归档
- [`schemas/README.md`](schemas/README.md) — v2 现行 Schema 与 v1 29 份黄金示例总索引
