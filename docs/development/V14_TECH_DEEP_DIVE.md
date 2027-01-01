# OneMoreFFmpeg v1.4 技术栈、工程痛点与解决思路

> **适用版本**：`v1.4.13` · **Go 版本**：`1.27.5`（零 CGO，`GOAMD64=v2` + `AVX` + `GOEXPERIMENT=simd`）

本文梳理 OneMoreFFmpeg `v1.4` 现行架构的核心技术栈、第三方库选型与工程决策，重点说明每个设计背后的**真实痛点**、**解决思路**与**取舍边界**。

---

## 1. 核心技术栈总览

OneMoreFFmpeg 坚持**纯 Go 单二进制（零 CGO 交叉编译）** + **Python 黑盒 E2E / PBT 测试**双层架构。

依赖选型原则：**经常维护、持续更新、具备 4–6 个月以上稳定 Release 历史、纯 Go 零 CGO 优先、适合本项目**，全仓当前共 **52 个 Go Package** 与 **52 个直接依赖**，对外契约 100% 使用 Go 1.27 `encoding/json/v2`，内部高频热路径协同启用 Go 1.27 `simd/archsimd`（`GOEXPERIMENT=simd`）、Plan 9 SSE4.2/AVX 汇编与 `bytedance/sonic v1.16.0` SIMD JSON。

| 领域 | 核心技术 / 库 | 作用 |
|---|---|---|
| 语言与标准库 | Go `1.27.5`（`encoding/json/v2`、`simd/archsimd`、`iter.Seq`、`os.OpenRoot`、`t.Context()`） | 核心逻辑、v2 JSON、原生 AVX/AVX2/NEON SIMD 向量内建、惰性迭代、内核级解压沙箱 |
| CLI 与文档生成 | `urfave/cli/v3`、`urfave/cli-docs/v3`、自研 `omf-docgen` | 21 个一级命令 / 58 个可见命令树解析、补全与去重 CLI 文档生成 |
| 契约与动态过滤 | `expr-lang/expr`、`fxamacker/cbor/v2`、`jsonschema/v6` | `--where` 表达式引擎、JSON/NDJSON/CBOR/CBOR-Seq 契约与 Schema 校验 |
| RPC 与 AI 代理 | `connectrpc.com/connect/v2`、`quic-go`、`failsafe-go`、`go-winio`、`modelcontextprotocol/go-sdk` | `[EXPERIMENTAL]` Connect-RPC v2（19 个 Procedure + 统一前缀 `https://`/`quic://`/`http://` 与 `http_url` + RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动升级 + JSON/CBOR/NDJSON 三线编码 + 原始 NDJSON 直出流 + `--default-*` 默认目标 + Bearer 鉴权 + `OMF-W1009`/`OMF-W1010`）与 MCP stdio / Streamable HTTP 14 个只读工具 |
| 网络与动态镜像 | `hashicorp/go-retryablehttp`、`andybalholm/brotli`、`goquery`、`htmlquery` | 幂等指数退避重试、Hiwiki Brotli 解压、Akams Next.js chunk 动态节点发现与 `--speed-test` |
| 并发、缓存与文件安全 | `alitto/pond/v2`、`maypok86/otter/v2`、`klauspost/compress/zstd`、`gofrs/flock` | 协程池、L1 内存缓存 + L2 原子 `.json.zst` 磁盘缓存、跨进程文件锁 |
| 零 CGO 硬件探测 | `jaypipes/ghw`、`shirou/gopsutil/v4`、`klauspost/cpuid/v2`、`ebitengine/purego` | 四平台 CPU/GPU/内存/磁盘探测与运行库无 CGO 加载 |
| Go 侧测试体系 | `pgregory.net/rapid`、`testify`、`go-internal` (`testscript`)、`go-snaps` | 动态属性测试（PBT）、12 个 Fuzz 目标、CLI 脚本与快照测试 |
| Python E2E 体系 | `pytest`、`Hypothesis`、`Faker`、`cbor2`、`Sybil`、`Syrupy` | 40 个黑盒 E2E 模块、动态命令树 100% 覆盖、文档示例实跑 |
| 文档站点 | `Zensical`、`Cog`、`omf-docgen` | 中文文档站静态构建、代码指标自动同步与 GitHub Pages 部署 |

---

## 2. CLI 架构重构：面向对象 `FlagGroup` + Go 1.27 迭代器

### 2.1 遇到的痛点

命令数增长到 **58 个可见命令（596 个参数槽位）** 后，早期切片拼接参数暴露了三个问题：

1. **全局参数被子命令反复遮蔽**：`--no-cache` 等全局参数曾在 25 个子命令中被重复声明。
2. **重型参数过度扩散**：深度扫描参数（`--scan`、`--recursive`、`--roots`、`--max-depth` 等）曾泄露给 `validate`、`capabilities` 与 `preflight`。
3. **自动生成的 CLI 文档膨胀**：重复渲染全局参数与继承参数曾导致 `CLI_REFERENCE.md` 膨胀到 1,681 行。

### 2.2 解决思路

- **OOP `FlagGroup` / `FlagSet` 组合器（`internal/cli/flag_groups.go`）**：利用 Go 1.27 `iter.Seq[urfave.Flag]` 惰性产出参数，在组装阶段自动去重、按分组归类；将深度扫描参数严格收口为 `detect` 专属。
- **文档生成器去重（`cmd/omf-docgen/render_markdown.go`）**：全局参数按 `Category` 分表，子命令将继承自父命令的参数折叠为单行引用，`CLI_REFERENCE.md` 篇幅缩减超 60%。
- **结构化防回归测试（`internal/cli/flag_groups_test.go`）**：`TestNoSubcommandShadowsGlobalFlags` 与 `TestDeepScanFlagsExclusiveToDetect` 递归扫描整棵命令树，防止未来再次遮蔽或泄露。

---

## 3. 契约 v2、`encoding/json/v2` 全量迁移与动态 `--where`

### 3.1 遇到的痛点

- **过滤参数爆炸与语义漂移**：若为每个字段单独加 `--filter-*`，参数量会失控；`json` 与 `ndjson` 分开实现分页/过滤极易产生不一致。
- **JSON v1 历史包袱与错误降级**：混合使用 `encoding/json` v1/v2 增加维护成本；`expr-lang/expr` 多行报错超过 200 字符上限时会触发契约降级为 `OMF-E9001`。
- **RPC CBOR 二次编解码开销**：早期客户端与服务端在 CBOR 模式下会先反序列化为中间 JSON 再重编码，带来额外分配。

### 3.2 解决思路

- **全仓迁移 `encoding/json/v2`**：生产代码 0 处引用旧版 `encoding/json` v1，统一使用 Go 1.27 `encoding/json/v2` 与 `encoding/json/jsontext`。
- **统一动态表达式引擎**：在 `internal/core/contractv2` 投影层集成 `expr-lang/expr`，对 `compact` / `standard` / `full` 实际字段直接求值，覆盖 `json`、`ndjson`、`cbor`、`cbor-seq` 四种结构化格式；通过 `compactWhereErrorMessage` 确保任何非法表达式稳定返回 `OMF-E1001`。
- **CBOR 零重新编码直通（`RawPayload`）**：`pkg/rpcclient` 与 `internal/rpc` 引入 `RawPayload`，CBOR 线缆字节直接透传至底层契约解码，消除多余的 JSON↔CBOR 往返转换。

---

## 4. 引擎解耦、Connect-RPC v2 与 MCP AI 代理接入

### 4.1 遇到的痛点

- **频繁拉起子进程开销高**：桌面端（如 CodecPilot）、IDE 插件与自动化脚本频繁调用 `one-more-ffmpeg` 时，Windows 进程冷启动开销明显。
- **业务与入口耦合**：CLI、远程 RPC 与 AI 代理如果各自拼装探测逻辑，必然出现行为分叉。
- **跨网通信与平台差异**：本机需要零端口占用的 IPC，远端需要 TLS 1.3 + QUIC 并在 UDP 黑洞网络下安全回退；macOS 服务端则受限于本地网络权限弹窗与 104 字节 UDS `sun_path` 上限。

### 4.2 解决思路

- **独立核心引擎（`internal/engine`）**：抽离 `engine.Service` 接口与 `engine/enginetest` 测试桩，并用 AST 门禁 `architecture_boundary_test.go` 锁定依赖方向，让 CLI、RPC 与 MCP 共享同一套强类型只读探测/预检/诊断引擎。
- **Connect-RPC v2（`[EXPERIMENTAL]`，`internal/rpc` + `pkg/rpcclient`）**：
  - 基于 `connectrpc.com/connect/v2` 提供 19 个 `/omf.v2.Service/*` Procedure（Unary + Server-Streaming，含独立 `DetectParams`、17 项 Unary JSON+CBOR `CallRaw` 全覆盖、`CapabilitiesCheckArgs` 4096 B 命令行上限），支持 `json` / 原生 CBOR `RawPayload` / `ndjson` 三线编码、`Accept: application/x-ndjson` 原始逐帧刷盘直出流，以及 `--default-*` 默认目标、每请求 `X-OMF-Default-*` Header 覆写（`rpc-header-target`）、`--auth-token`/`OMF_RPC_TOKEN` Bearer 鉴权与 `X-Request-Id` 追踪。
  - `https://` 强制 TLS 1.3，服务端双栈监听 QUIC HTTP/3（`KeepAlivePeriod: 15s` / `MaxIdleTimeout: 45s` / `MaxIncomingStreams: 256`）与 TCP HTTP/2，严格 QUIC 统一使用 `quic://`（旧别名 `h3://`/`h2://`/`h2c://` 自动归一化并提示 `OMF-W1010`）；本机 IPC 与明文 `http://` 默认优先协商 `h2c` 并支持 RFC 7540 HTTP/1.1 `Upgrade: h2c` 自动升级；HTTP/1.1 已标记弃用（`OMF-W1009`，支持 `--disable-http1`）。
  - 服务端聚焦 Windows（Named Pipe + HTTPS/QUIC/`http://` `h2c`）与 Linux（UDS `0600` + HTTPS/QUIC/`http://` `h2c`），已完成 Windows ↔ WSL2 Arch Linux / Debian 12.15 双向并发 `-race` 风暴实测；macOS 明确定位为客户端专用。
- **MCP Stdio & Streamable HTTP 服务端（`internal/mcp`，`one-more-ffmpeg mcp serve`）**：
  - 基于官方 `github.com/modelcontextprotocol/go-sdk`，通过 stdio（默认）或纯只读 Streamable HTTP（`--listen`，支持每请求 `X-OMF-Default-*` Header 覆写与显式局域网 IP Host 自动放行）暴露 14 个严格只读工具（`ffmpeg_version`、`ffmpeg_detect`、`ffmpeg_validate`、`ffmpeg_hardware_profile`、`ffmpeg_doctor`、`ffmpeg_capabilities_list`、`ffmpeg_capabilities_topic`、`ffmpeg_capabilities_options`、`ffmpeg_capabilities_profile`、`ffmpeg_capabilities_common_args`、`ffmpeg_capabilities_inspect`、`ffmpeg_capabilities_batch`、`ffmpeg_capabilities_check_args`、`ffmpeg_preflight`）与 3 个只读资源，让 Claude / Cursor / Gemini 等 AI 客户端直接调用本机全套 FFmpeg 诊断能力。

---

## 5. 动态镜像池、实时测速与双层 Zstd 缓存

### 5.1 动态镜像站发现与 `--speed-test`（零硬编码）

- **痛点**：早期硬编码的公共 GitHub 镜像站频繁失效；部分聚合站启用了 `Content-Encoding: br`（Brotli）压缩或将节点列表藏在 Next.js 前端构建 chunk 中，常规 HTTP/HTML 抓取直接失效。
- **解决思路**：
  - 彻底删除硬编码的 `DefaultGitHubMirrors`，改为运行时动态发现。
  - 引入 `github.com/andybalholm/brotli` 解压 Hiwiki（`git.hiwiki.org/zh-CN/mirrors`）响应，结合 Akams（`github.akams.cn`）Next.js `/_next/static/chunks/*.js` 静态脚本解析，动态汇总 90+ 去重在线节点，并支持 jsDelivr 加速。
  - `download` / `install` / `one-install` / `upgrade` 新增 `--speed-test`，下载前执行 128 KiB Range GET 真实吞吐测速，自动选择最快可用镜像。

### 5.2 L1 内存池 + L2 原子 Zstd 缓存与探测并发优化

- **痛点**：
  1. 全量 19 项 FFmpeg 能力 JSON 体积较大（数百 KB 至 MB 级），冷读磁盘与反序列化耗时高，且高频并发查询（如 RPC/MCP 场景）会反复解析磁盘文件。
  2. 通过 `hyperfine 2.0.0` 全命令基准 profiling 定位到：`detect` / `validate` / `capabilities` / `preflight` 在定位目标 FFmpeg 时，每次都会串行执行 3 路大文件 SHA-256 与 4 路 FFmpeg 子进程（`-version` / `-L`），导致单次探测固定开销高达 **~505 ms（Windows 11） / ~320 ms（WSL2 Arch Linux）**，成为热路径最大瓶颈。
- **解决思路**：
  - **L2 磁盘层**：`internal/infra/cache` 升级为原子 `.json.zst` 存储（`klauspost/compress/zstd`），实测压缩比约 **30×**，并设置 **64 MiB 解压炸弹上限**，同时兼容读取旧版未压缩 JSON。
  - **L1 内存层**：叠加 `maypok86/otter/v2` `cache.Pool`，热命中延迟较冷读提升约 **165–543×**，按 FFmpeg 二进制内容指纹自动失效。
  - **探测冷路径并发 + 治理完善的 Stat 感知探测缓存（`internal/feature/detect/probe_cache.go`）**：
    - 3 路 SHA-256 与 4 路 FFmpeg 子进程全部并发执行，使无缓存实时路径直接提速 **2.5×–2.9×**；
    - L1（5m）+ L2（24h）探针缓存以 `(canonical_root, no_validate, stat+EvalSymlinks)` 为键实现二进制变更即时失效，叠加 `singleflight.Group` 防并发缓存击穿，禁止缓存 `unusable`/失败结果（零负缓存污染），且严格保证 `detect` 只读零写盘、`validate` / `--no-cache` / `--refresh` / `preflight` 实测执行 100% 绕过缓存（完整边界见 [`DETECTION_AND_VALIDATION.md`](../reference/DETECTION_AND_VALIDATION.md) 第 8.1 节）。
- **实测基准对比（`hyperfine 2.0.0`，`--shell=none`，mean）**：

| 命令场景 | Windows 11 优化前 | Windows 11 优化后 | 提升 | WSL2 Arch 优化前 | WSL2 Arch 优化后 | 提升 |
|---|---:|---:|---:|---:|---:|---:|
| `detect (json)` | 515.47 ms | 42.33 ms | **12.2× (-91.8%)** | 319.82 ms | 18.82 ms | **17.0× (-94.1%)** |
| `validate (json)`（纯实时无缓存） | 503.18 ms | 174.23 ms | **2.9× (-65.4%)** | 314.56 ms | 112.61 ms | **2.8× (-64.2%)** |
| `capabilities list encoders (warm)` | 505.51 ms | 43.53 ms | **11.6× (-91.4%)** | 322.47 ms | 20.67 ms | **15.6× (-93.6%)** |
| `capabilities list encoders (--no-cache)` | 542.86 ms | 216.07 ms | **2.5× (-60.2%)** | 324.28 ms | 122.31 ms | **2.7× (-62.3%)** |
| `capabilities topic libx264` | 510.02 ms | 43.27 ms | **11.8× (-91.5%)** | 320.98 ms | 20.78 ms | **15.4× (-93.5%)** |
| `capabilities common-args -crf` | 525.12 ms | 63.02 ms | **8.3× (-88.0%)** | 336.99 ms | 37.50 ms | **9.0× (-88.9%)** |
| `capabilities check-args` | 585.09 ms | 127.52 ms | **4.6× (-78.2%)** | 360.86 ms | 68.16 ms | **5.3× (-81.1%)** |
| `preflight (libx264+aac+scale)` | 537.30 ms | 77.15 ms | **7.0× (-85.6%)** | 340.35 ms | 47.57 ms | **7.2× (-86.0%)** |
| `client call Detect (json)` | 501.66 ms | 37.41 ms | **13.4× (-92.5%)** | 310.05 ms | 20.09 ms | **15.4× (-93.5%)** |
| `mcp serve (init+list+detect)` | — | — | — | 332.69 ms | 42.48 ms | **7.8× (-87.2%)** |

---

## 6. 系统安全、受控覆盖与零 CGO 底座

- **内核级解压沙箱**：直接采用 Go 标准库 `os.OpenRoot` / `*os.Root` 约束归档解压目标目录，从句柄层面封死路径穿越与符号链接逃逸。
- **单点 DataRoot 事务锁**：全仓仅 `internal/app` 在生产路径持有 `gofrs/flock` DataRoot 锁，彻底消除分散加锁引发的死锁。
- **受控系统级 FFmpeg 覆盖（`--overwrite-system-ffmpeg`）**：
  - 为满足高级用户替换系统已装 FFmpeg 的需求，设置三道硬性安全门禁：必须显式传 `--system --authorize-system`（否则报 `OMF-E7005`）、必须具备真实操作系统 Administrator / root 权限（`platform.IsElevated()`，否则报 `OMF-E6003`）、命中受保护系统/包管理器目录（如 `/usr/bin`、`/opt/homebrew/bin`、`C:\Windows\System32`）需额外确认 `--force`。
  - 覆盖前自动将原二进制备份至 `<DataRoot>/backups/system-overwrite-<journalID>` 并写入事务日志，替换失败自动回滚。
- **纯 Go 零 CGO 硬件画像**：结合 `ghw`、`gopsutil/v4`、`cpuid/v2` 与 `purego`，零 CGO 实现 Windows / Linux / macOS 硬件与加速探测。

---

## 7. 测试工程：零硬编码随机 PBT 与 100% 命令/参数覆盖

- **递归随机 `--where` AST 生成器**：
  - Go 侧（`pgregory.net/rapid`）与 Python 侧（`Hypothesis` + `Faker`）均实时自省真实命令 JSON 字段，递归生成嵌套布尔代数、管道函数与随机畸形表达式，验证交/并/补/德摩根律及 `json`/`ndjson` 分页等价性，并过滤 `*_at` 等易变时间戳消除跨秒假阳性。
- **全命令与全参数 100% 动态覆盖**：
  - Go（`all_commands_flags_pbt_test.go`）与 Python（`omf-docgen -mode cli-tree`）动态遍历全部 **58 个可见命令** 与 **596 个参数槽位**，自动验证 `--help` 文档化、非法类型参数稳定返回 `omf.error/v2`（绝不 panic / `OMF-E9001`）及安全隔离执行，末尾强制断言 **100% 覆盖率**。
- **恶劣网络故障注入与文档实跑**：
  - Go 与 Python 双侧内置故障代理，覆盖 100% UDP 黑洞回退、高丢包/抖动、TCP RST 与流式截断。
  - `test_docs_sybil_e2e.py` 使用 `Sybil` 扫描全部 `docs/**/*.md`，直接抽取并执行安全只读 CLI 示例，防止文档命令过时。

---

## 8. 核心工程决策备忘（v1.4.13 正式版基线）

1. **大版本果断做减法**：移除旧版 `config.toml`、v1 `--json`/`--lae-compat`、硬编码镜像列表与 `GITHUB_TOKEN`/`GH_TOKEN` 透传，将历史 v1 Schema 与早期 ADR 归档至 `docs/archive/`，降低长期维护负担。
2. **代码是文档与测试的唯一真相源**：CLI 参考、Cog 指标总览与 E2E 命令树均从源码实时生成或自省，从根源消除漂移。
3. **重库复用，轻手搓**：严格遵循“经常维护、持续更新、4–6 个月以上稳定 Release、零 CGO 优先”标准，把精力聚焦在契约、安全与跨平台边界。
4. **先冻结再多轮实机打磨转正**：自 `v1.4.0-pre10` 冻结大功能后，历经 Windows 11、WSL2 Arch Linux、openEuler 20.03（最低基线）与 openEuler 22.03（PVE VM 多用户跨权限 + RPC/MCP 复测）全链路验证，最终发布 `v1.4.0` 正式版；所有踩坑持续记录在 [`DEVLOG_AND_RANTS.md`](DEVLOG_AND_RANTS.md)。

