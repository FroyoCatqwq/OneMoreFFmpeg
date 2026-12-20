# OneMoreFFmpeg v1.4 技术栈、工程痛点与解决思路

本文系统梳理 OneMoreFFmpeg 当前新版（`v1.4.0` 系列，`master` 分支）用到的核心技术、第三方库与工程方法。

重点不只停留在“用了什么”，而是讲清楚每个决策背后的**真实痛点**、**解决思路**与**取舍边界**，涵盖代码架构、网络通信、测试体系与工程决策。

---

## 1. 新版核心技术栈总览

OneMoreFFmpeg 坚持**纯 Go 单二进制**（零 CGO 交叉编译）+ **Python 自动化 E2E/PBT 测试**的双层架构，依赖选型遵循“优先复用持续维护、有 4 个月以上 Release 记录的成熟库，不手搓轮子”的原则。

| 领域 | 核心技术 / 库 | 作用 |
|---|---|---|
| 语言与运行时 | Go `1.27.5`（`iter.Seq`、`slices`、`os.OpenRoot`、`t.Context()`） | 核心逻辑、惰性迭代、内核级目录沙箱 |
| CLI 框架与文档生成 | `urfave/cli/v3` (`v3.16.0`)、`urfave/cli-docs/v3`、自研 `omf-docgen` | 命令树解析、补全、自动生成去重 CLI 文档与 man 手册 |
| 契约与动态过滤 | `expr-lang/expr` (`v1.18.2`)、`fxamacker/cbor/v2` (`v2.10.0`)、`jsonschema/v6` | `--where` 表达式引擎、CBOR/NDJSON 编码、Schema 校验 |
| 网络通信与 RPC（`[EXPERIMENTAL]`） | `connectrpc.com/connect/v2` (`v2.2.0`)、`quic-go/quic-go`、`failsafe-go`、`Microsoft/go-winio`、UDS | 本地 IPC、TLS 1.3 HTTP/3→H2→H1.1 自动回退、Connect-RPC v2（JSON/CBOR）与服务端流式推送 |
| 并发、缓存与文件安全 | `alitto/pond/v2`、`maypok86/otter/v2`、`gofrs/flock`、`hashicorp/go-retryablehttp` | 协程池、内存缓存、跨进程文件锁、可重试 HTTP 客户端 |
| 硬件探测（零 CGO） | `jaypipes/ghw`、`shirou/gopsutil/v4`、`klauspost/cpuid/v2`、`ebitengine/purego` | CPU/GPU/内存/磁盘探测与动态库无 CGO 加载 |
| Go 侧测试体系 | `pgregory.net/rapid` (`v1.3.0`)、`testify`、`go-internal` (`testscript`)、`go-snaps` | 属性测试（PBT）、CLI 脚本测试、快照测试 |
| Python E2E 测试体系 | `pytest`、`Hypothesis`、`Faker`、`cbor2`、`pyfakefs`、`Syrupy` | 黑盒二进制 E2E、动态命令树覆盖、随机混沌测试 |
| 文档站点 | `Zensical`、`omf-docgen` | 中文文档站静态构建与 GitHub Pages 自动部署 |

---

## 2. CLI 架构重构：从参数冗余到 OOP `FlagGroup` + Go 1.27 迭代器

### 2.1 遇到的痛点

随着命令数增长到 55 个（含子命令），早期手写切片拼接参数的方式暴露了三个严重问题：

1. **全局参数被子命令反复遮蔽**：根命令已有 `--no-cache`，但 `capabilities` 及其 23 个子命令和 `preflight` 又重复声明了 25 次 `--no-cache`。
2. **重型参数过度扩散**：`--scan`、`--recursive`、`--roots`、`--max-depth`、`--max-files`、`--include-removable`、`--include-network`、`--no-validate` 本应只属于发现命令 `detect`，却通过公共函数泄露给了 `validate`、`capabilities` 和 `preflight`，在 27 个命令上反复出现。
3. **自动生成的文档膨胀失控**：`CLI_REFERENCE.md` 因为重复渲染全局参数与父子继承参数，膨胀到 **1,681 行**，实际有效信息被淹没在重复表格里。

### 2.2 解决思路与代码设计

利用 `v1.4.0` 大版本允许 Breaking Change 的窗口，我们在代码与文档生成器两侧做了彻底重构：

- **面向对象 `FlagGroup` / `FlagSet` 组合器（`internal/cli/flag_groups.go`）**：
  - 定义 `FlagGroup` 接口和可嵌入的 `baseFlagGroup` 基类，利用 Go 1.27 的 `iter.Seq[urfave.Flag]` 惰性产出参数，避免中间切片反复拷贝。
  - 提供 `FlagSet` 构建器，支持 `With`、`WithCategory`、`Exclude`、`All()` 与 `Build()`，在组装阶段自动去重、按分组归类。
  - 将全项目参数收口为 9 个高内聚参数组：3 个全局组（`输出与过滤`、`网络与镜像`、`日志与帮助`）和 6 个命令组（目标选择、发现源、深度扫描、缓存控制、能力过滤等）。
- **明确职责边界（Breaking Change）**：
  - 移除 25 处子命令对 `--no-cache` 的重复声明，统一由根命令全局生效。
  - 将 9 个深度扫描参数收口为 `detect` 专属，`validate` 参数从 16 项降到 7 项，`capabilities` 基础参数从 18 项降到 9 项。
  - `parseDetectOptionsInChain` 兼容未声明深度扫描参数的命令链，自动回退默认发现选项。
- **文档生成器去重（`cmd/omf-docgen/render_markdown.go`）**：
  - 用面向对象的 `MarkdownDocRenderer` 重写 Markdown 渲染逻辑。
  - 全局参数按 `Category` 分表展示；子命令隐藏全局参数，并将继承自父命令的公共参数折叠为单行引用（例如 `> 继承父命令 [capabilities](#capabilities) 的通用参数（9 项）。`），表格只保留该子命令独有的参数。
  - 重构后 `CLI_REFERENCE.md` 从 **1,681 行**降至 **613 行**（缩减 **63.5%**）。
- **测试防回归（`internal/cli/flag_groups_test.go`）**：
  - `TestNoSubcommandShadowsGlobalFlags` 递归扫描整棵命令树，防止未来再次出现子命令遮蔽全局参数。
  - `TestDeepScanFlagsExclusiveToDetect` 锁定重型扫描参数只能存在于 `detect`。

---

## 3. 契约 v2、动态 `--where` 与多格式输出

### 3.1 遇到的痛点

- **过滤参数爆炸**：如果为每个命令的每个字段都单独加 `--only-xxx` / `--filter-yyy`，CLI 参数数量会失控。
- **双管线语义漂移**：同时支持 `json` 与 `ndjson` 流式输出时，过滤条件和 `--limit` 分页逻辑如果分开写，极易出现 JSON 和 NDJSON 结果不一致。
- **错误契约降级**：`expr-lang/expr` 的语法报错有时包含多行高亮片段，超过契约规定的 200 字符错误消息上限时，会触发校验失败并降级为 `OMF-E9001`（内部错误），误导调用方。

### 3.2 解决思路

- **统一动态表达式引擎**：引入 `expr-lang/expr`（`v1.18.2`），在 `internal/core/contractv2` 投影层实现 `DynamicWhere`，支持对 `compact` / `standard` / `full` 三个细节级别的实际输出字段直接求值，覆盖列表过滤与单文档条件门控。
- **显式格式与作用域边界**：`--where` 实验性支持 `json`、`ndjson`、`cbor`、`cbor-seq` 四种结构化格式（仅拒绝 `text`，二进制 CBOR 保持 TTY 防刷屏保护）；同时 CLI `--where` 与 `--output-file` 严格限定为本机命令专用，RPC 调用统一通过请求体 `"where"` 字段与实验性 `"output_format": "ndjson"` 传递。
- **错误消息收敛**：通过 `compactWhereErrorMessage` 截断整理编译器诊断，确保任何非法表达式都稳定返回 `OMF-E1001`（输入参数错误）并附带当前命令的可用字段提示，永不退化为 `OMF-E9001`。
- **二进制同构契约**：使用 `fxamacker/cbor/v2` 提供 `cbor` 与 `cbor-seq` 输出，与 JSON 共用同一套 v2 投影结构与 Schema 向量校验。

---

## 4. 核心引擎解耦与实验性 Connect-RPC v2（`internal/engine` / `serve` / `client` / `pkg/rpcclient`）

### 4.1 遇到的痛点

- **频繁拉起子进程的开销**：外部桌面端、IDE 插件或自动化脚本如果每次查询都启动一个 `one-more-ffmpeg` 进程，在 Windows 上开销尤为明显。
- **核心业务与传输层耦合**：早期 RPC 依赖进程内转调 CLI 参数字符串，如果未来同时接入本地服务、远程服务或 AI 工具，需要把核心 FFmpeg 探测/预检引擎从 CLI 和 RPC 中彻底抽离。
- **跨机器调用与本地 IPC 割裂**：本机希望走零端口占用的 Named Pipe / Unix Domain Socket，局域网或远程客户端又需要安全加密的 TLS 1.3 与现代多路复用传输（且要兼容屏蔽 UDP 的恶劣网络）。
- **macOS 做服务端的系统阻力**：macOS Sequoia+ 的本地网络隐私弹窗、未签名二进制触发应用防火墙拦截、以及 104 字节的 UDS `sun_path` 长度限制，会让服务端体验和排错成本急剧上升。

### 4.2 解决思路与演进落地（`[EXPERIMENTAL]`）

- **先解耦，再升级协议栈**：
  - 先抽取 `internal/engine.Service`（及测试桩 `internal/engine/enginetest`）并用 AST 架构守卫 `architecture_boundary_test.go` 锁定依赖方向，让 CLI 与 RPC 的只读核心能力共用同一套强类型引擎，零代码重复。
  - 引入 `connectrpc.com/connect/v2`（纯 Go 泛型、无 Protobuf 代码生成负担）替代早期 JSON-RPC 2.0，提供 11 个 `/omf.v2.Service/*` Procedure（Unary + Server-Streaming）与 JSON / CBOR 双线编码，并对外提供零 `internal/` 依赖的实验性 Go 客户端包 `pkg/rpcclient`。
- **TLS 1.3 + HTTP/3 → HTTP/2 → HTTP/1.1 安全自动回退**：
  - `https://` 强制 TLS 1.3（支持 `--tls-cert/--tls-key` 与自签 `--tls-self-signed --tls-ca-out`），服务端双栈监听 UDP/QUIC（HTTP/3）与 TCP（HTTP/2 + HTTP/1.1），Windows 下采用 UDP-first `:0` 绑定策略规避 Hyper-V/WSL2 保留端口冲突。
  - 客户端 `FallbackRoundTripper` 先通过 `1.5s` 幂等 `GET /healthz` 探测 QUIC 可达性，遇到 100% UDP 黑洞立即降级为 TCP HTTP/2 或 HTTP/1.1，绝不重放非幂等 POST 请求；幂等读请求接入 `failsafe-go` 指数退避重试以抵御瞬时 TCP RST。
  - 明文 `http://` 仍必须显式传入 `--insecure-http` 并强制输出 `OMF-W1008` 告警；鉴权留待后续版本补齐。
- **macOS 明确收口为仅客户端**：不做无谓对抗，服务端聚焦 Windows 与 Linux；macOS 保持完整 `client` 与 `pkg/rpcclient` 能力，可无缝连接任意远端 `omf` 服务端。
- **全链路恶劣网络故障注入**：Go（`internal/rpc/server_faults_test.go`）与 Python 真实二进制 E2E（`test/e2e/test_rpc_fault_injection_e2e.py`）均构建了可控延迟/丢包/黑洞/断连代理，覆盖 100% UDP 黑洞回退、20% 丢包+抖动、400ms–500ms 高延迟、TCP RST 瞬断与流式半截断场景。
- **显式标注 `[EXPERIMENTAL]`**：在 CLI 帮助、`--usage` 与全部文档（[`docs/reference/RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md)）中统一标明实验性状态。

---

## 5. 系统安全、并发控制与零 CGO 底座

### 5.1 遇到的痛点

- **解压目录穿越与符号链接逃逸**：手写 `filepath.Clean` + 前缀判断容易在 Windows NTFS Junction、符号链接和 8.3 短路径（如 `RUNNER~1`）组合下出现绕过或误判。
- **并发写冲突**：多进程同时执行安装、缓存更新或事务日志写入时，容易互相踩坏状态文件。
- **跨平台编译复杂度**：如果硬件探测依赖 CGO 调用 C 库，GitHub Actions 四平台交叉编译的维护成本会成倍上升。

### 5.2 解决思路

- **内核级解压沙箱**：直接采用 Go 标准库 `os.OpenRoot` / `*os.Root` 约束目标根目录，从操作系统句柄层面封死目录穿越。
- **单点锁所有权**：全仓按 `internal/{core,infra,app,feature,cli,testutil}` 六层解耦，统一由 `internal/app` 持有基于 `gofrs/flock` 的数据目录锁，消除分散加锁带来的死锁风险。
- **纯 Go 硬件画像**：结合 `ghw`、`gopsutil/v4`、`cpuid/v2` 与 `purego` 动态调用，在不开启 CGO 的前提下完成四平台硬件探测，保持单二进制分发优势。

---

## 6. 测试工程：零硬编码随机 `--where` AST 与全命令/全参数 100% 覆盖

这是 `v1.4` 投入最大、也最能提前抓出隐蔽 Bug 的部分。

### 6.1 遇到的痛点

1. **写死的测试表达式覆盖面太窄**：手写几条 `media_type == 'video'` 或固定的坏用例，测不到深层括号嵌套、管道函数组合、复合布尔代数以及奇怪字段名的边界行为。
2. **命令与参数一多必然漏测**：项目有 55 个可见命令和上百个参数，靠人工维护测试列表，新增命令或删改参数后极易失同步。
3. **跨秒时间戳导致 CI 偶发红灯**：文档补集律测试会连续跑两次 CLI（一次 `expr`，一次 `!(expr)`）。如果两次调用刚好跨越整秒边界，`collected_at` 发生变化，会导致 `pred` 和 `!(pred)` 同时成立或同时失败。
4. **Windows 子进程启动慢导致随机测试超时**：直接对需要探测 FFmpeg 的命令跑上千次随机组合，在 Windows 上频繁拉起进程会轻易突破 60 秒。

### 6.2 解决思路

- **递归随机 `--where` AST 生成器（零硬编码）**：
  - **Go 侧**（`internal/cli/where_pbt_gen_test.go` + `internal/cli/dynamic_cli_pbt_test.go`）：
    - `introspectWhereSchema` 实时解析命令输出的真实 JSON（支持 `bool`、`string`、`number`、`[]string` 及两层嵌套对象），动态提取字段路径与观测值。
    - 基于 `pgregory.net/rapid` 实现递归 AST 生成器 `drawExpr`，随机组合 `==`/`!=`/`contains`/`startsWith`/`endsWith`/`| len()`/`| lower()`/`in [...]`/数值比较与 `&&`/`||`/`!`/嵌套括号。
    - `drawMalformedWhereExpr` 随机合成未闭合引号、括号失衡、悬空运算符、随机未知字段和未知函数，彻底取代写死的坏用例数组。
    - 端到端验证 **AND 交集律、OR 并集律、补集律、双重否定、德摩根律、随机 `--limit` 分页 JSON/NDJSON 等价性**，以及非法表达式 100% 返回 `OMF-E1001`。
  - **Python E2E 侧**（`test/e2e/test_dynamic_pbt_faker_e2e.py`）：
    - 基于 `Hypothesis` 的 `st.recursive` 与 `Faker`，构建同构的 `_where_ast_strategy` 和 `_malformed_where_strategy`，直接对编译好的真实二进制做黑盒属性测试。
- **全项目 100% 命令与参数动态覆盖**：
  - **Go 侧**（`internal/cli/all_commands_flags_pbt_test.go`）遍历实时 `urfave/cli` 命令树；**Python E2E 侧**通过 `omf-docgen -mode cli-tree` 动态拉取实时命令树 JSON。
  - 自动覆盖根命令全部 14 个全局参数 + 全部 55 个可见命令/子命令及其所有声明参数，逐项检查：
    1. `--help` 必须文档化每一个声明参数；
    2. 类型化参数（`bool`/`int`/`int64`/`float64`）传入非法值必须返回结构化 `omf.error/v2`，绝不 panic 或返回 `OMF-E9001`；
    3. 全参数安全隔离执行（假 FFmpeg 目录、不可达本地代理 `--proxy http://127.0.0.1:1`、`--apply=false`、`--dry-run=true`、`serve` 短超时上下文），确保自身声明的参数不会报 `flag provided but not defined`。
  - 测试末尾强制断言 **命令覆盖率 100%** 与 **参数覆盖率 100%**。以后只要新增任何命令或参数，不改测试代码也会自动纳入覆盖范围。
- **根治跨秒假阳性**：
  - 在 Go（`isVolatileDocumentField`）与 Python（`_is_volatile_field`）中统一过滤 `*_at`、时间戳、耗时、PID 等单次运行易变字段，消除时序抖动。
- **保持快速反馈**：
  - 通过 `--cache-dir`、`--no-runtime-probe`、单次测试内结果 memo 缓存、以及“首轮全量扫遍 + 后续随机抽样 Fuzz”的组合策略，让 Go 侧与 Python 侧全量动态 PBT 分别稳定控制在 20~30 秒内完成。

---

## 7. 关键工程决策备忘

回顾这一轮重构，有四条贯穿始终的工程原则值得固化下来：

1. **敢在大版本做减法**：彻底删除废弃的 TOML 配置链路与未使用的旧代码，收口冗余的 CLI 参数，把历史 v1 Schema 移入 `archive/`，减少长期维护的心智负担。
2. **代码是文档与测试的唯一真相源**：CLI 参数参考由 `omf-docgen` 直接从 Go 命令树生成，E2E 测试也从同一棵命令树动态自省，从根源消灭“代码改了、文档和测试还停在半年前”的漂移。
3. **重库复用，轻手搓**：从 `connect-go`、`quic-go`、`failsafe-go`、`go-winio`、`expr`、`cbor` 到 `rapid`/`Hypothesis`/`Faker`，把精力集中在业务契约与边界治理，而不是重复造基础轮子。
4. **踩坑必须落盘**：所有真实故障（跨秒假阳性、Windows 8.3 短路径、macOS 防火墙限制、代理重定向坑）统一沉淀进 [`DEVLOG_AND_RANTS.md`](DEVLOG_AND_RANTS.md)，让防御代码的来龙去脉有迹可循。
