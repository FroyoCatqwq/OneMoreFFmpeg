# Go 依赖库评估

> 决策日期：2026-11-10；最近更新：2026-12-18（v1.3.4，§8 权威依赖表已对齐 38 个直接依赖 + 28 个间接依赖 = 66 个模块）
> 状态：已接受。§1–§7 是 2026-11-10 的**历史评估快照**（版本表为当时数据，不再更新）；
> **当前实际依赖以 §8 与 `go.mod` / `THIRD_PARTY_NOTICES.md` 为准**。
> 适用：OneMoreFFmpeg CLI-first 范围

---

## 1. 评估标准

用户要求：

> 持续更新，经常维护，至少 6 个月内出新版本。

本次按 2026-11-10 回溯 6 个月，截止线为：

```text
2026-05-10
```

版本表是 2026-11-10 的时点快照；Phase 1 执行 `go get` 时仍以实际 `@latest` 与 6 个月规则重新校验。

第三方库必须满足：

1. Go module proxy `@latest` 的 `Time` 不早于 `2026-05-10`；
2. 项目未 archived；
3. 有明确版本发布，或 Go `x/` 模块有近期 pseudo-version / tagged version；
4. 优先纯 Go、`CGO_ENABLED=0` 可用；
5. Windows x64 + Linux x86_64 可用；
6. 许可证清晰，Phase 1 再用 `go-licenses` / `cargo-deny` 等价工具复核；
7. 不引入与当前简单范围不匹配的大型框架；
8. 不因为“流行”就忽略版本新鲜度。

数据获取方式：

```text
https://proxy.golang.org/<escaped-module>/@latest
```

例如：

```text
https://proxy.golang.org/github.com/!burnt!sushi/toml/@latest
```

说明：

- `Time` 是 Go module proxy 记录的版本时间；
- 对 `golang.org/x/*` 这类高频模块，按 Go module proxy 的最新 tagged/pseudo-version 判断；
- 官方标准库不参与“6 个月内出新版本”筛选，但仍优先使用。

---

## 2. 当前项目范围变化

本评估基于最新范围：

| 项 | 当前状态 |
|---|---|
| Scoop / Homebrew / 包管理器识别 | **取消当前支持，纳入未来考虑** |
| 对外开放 Go API | **取消当前支持，纳入未来考虑** |
| 对外开放插件接口 / JSON-RPC / C ABI | **取消当前支持，纳入未来考虑** |
| 其他项目如何调用 | **只调用本项目产物可执行文件，即 CLI** |
| CLI 对外输出 | JSON / 文件 / 退出码 |
| 配置文件 | TOML 1.1 |
| 语言 | Go 1.27（`go.mod` 声明，CI 用 1.27.x） |

因此当前依赖目标是：

```text
CLI 可执行文件 + 文件/IO + 进程调用 + 下载 + 解压 + 环境变量 + 日志 + 测试
```

不是：

```text
Go SDK + 进程插件框架 + gRPC 服务 + 包管理器集成 + GUI/TUI
```

---

## 3. 结论摘要

### 3.1 建议采用（Phase 1 写入 go.mod）

| 类别 | 库 | 最新版本 | 发布时间 | 结论 |
|---|---|---:|---|---|
| CLI 框架 | `github.com/urfave/cli/v3` | v3.15.2 | 2026-12-14 | 采用 |
| TOML 1.1 | `github.com/pelletier/go-toml/v2` | v2.4.3 | 2026-07-05 | 采用 |
| 日志 | `log/slog` + `github.com/lmittmann/tint` | v1.2.1 | 2026-10-02 | 采用 |
| 并发 | `golang.org/x/sync` | v0.25.0 | 2026-10-15 | 采用 `errgroup` |
| 系统 API | `golang.org/x/sys` | v0.50.0 | 2026-11-06 | 采用 |
| 终端/系统 API | `golang.org/x/term` | v0.48.0 | 2026-11-09 | 采用 |
| 终端检测 | `github.com/mattn/go-isatty` | v0.0.24 | 2026-07-23 | 采用 |
| 压缩/解压 | `archive/zip` + `github.com/klauspost/compress` | v1.20.4 | 2026-11-09 | 采用 |
| xz 解压 | `github.com/ulikunitz/xz` | v0.5.17 | 2026-09-19 | 采用 |
| HTTP 重试 | `net/http`（自带退避；`sethvargo/go-retry` 保留在 go.mod 但运行时未使用） | v0.5.0 | 2026-10-05 | 见 §8 |
| 测试 | `github.com/stretchr/testify` | v1.12.1 | 2026-08-17 | 采用 |
| 可读大小 | `github.com/dustin/go-humanize` | v1.1.0 | 2026-09-17 | 采用 |

### 3.2 未来候选，不进入当前 M0

| 类别 | 库 | 最新版本 | 发布时间 | 状态 |
|---|---|---:|---|---|
| Worker pool | `github.com/alitto/pond/v2` | v2.7.3 | 2026-10-17 | 候选 |
| Worker pool | `github.com/gammazero/workerpool` | v1.3.0 | 2026-10-19 | 候选 |
| Worker pool | `github.com/panjf2000/ants/v2` | v2.12.1 | 2026-05-25 | 候选 |
| 系统/进程信息 | `github.com/shirou/gopsutil/v4` | v4.26.10 | 2026-10-24 | 候选 |
| 环境变量配置 | `github.com/caarlos0/env/v11` | v11.4.2 | 2026-11-02 | 候选 |
| 环境变量配置 | `github.com/sethvargo/go-envconfig` | v1.4.3 | 2026-07-19 | 候选 |
| ID | `github.com/oklog/ulid/v2` | v2.1.2 | 2026-07-23 | 候选 |
| 进度条 | `github.com/vbauerster/mpb/v8` | v8.16.3 | 2026-10-20 | 候选 |
| 进度条 | `github.com/schollz/progressbar/v3` | v3.19.1 | 2026-06-30 | 候选 |
| Glob 扫描 | `github.com/bmatcuk/doublestar/v4` | v4.10.4 | 2026-10-24 | 候选 |
| 高速 JSON | `github.com/goccy/go-json` | v0.12.0 | 2026-10-29 | 候选 |
| 高速 JSON | `github.com/bytedance/sonic` | v1.15.5 | 2026-10-26 | 候选 |
| HTTP client | `github.com/imroc/req/v3` | v3.61.0 | 2026-08-13 | 候选 |
| HTTP router（未来本地服务） | `github.com/go-chi/chi/v5` | v5.5.0 | 2026-10-14 | 候选，仅未来 |
| Windows named pipe（未来 IPC） | `github.com/Microsoft/go-winio` | v0.6.4 | 2026-10-13 | 候选，仅未来 |
| 未来 JSON-RPC | `github.com/creachadair/jrpc2` | v1.3.6 | 2026-10-20 | 候选，仅未来 |
| 未来 JSON-RPC | `github.com/sourcegraph/jsonrpc2` | v0.2.3 | 2026-09-10 | 候选，仅未来 |
| 未来 RPC | `google.golang.org/grpc` | v1.85.0 | 2026-10-27 | 候选，仅未来 |
| 未来 RPC | `connectrpc.com/connect` | v1.21.1 | 2026-10-14 | 候选，仅未来 |
| 未来插件框架 | `github.com/hashicorp/go-plugin` | v1.8.0 | 2026-04-29 | **不采用**：发布时间早于 2026-05-10，差约 11 天 |

### 3.3 明确拒绝

| 库 | 最新版本 | 发布时间 | 拒绝原因 |
|---|---:|---|---|
| `github.com/spf13/cobra` | v1.10.2 | 2025-12-03 | 超过 6 个月无新版本；虽流行但不满足硬标准 |
| `github.com/spf13/pflag` | 随 cobra 生态 | — | 当前 CLI 用 `urfave/cli/v3`，不需要第二套参数体系 |
| `github.com/spf13/viper` | v1.21.0 | 2025-09-08 | 超过 6 个月；配置层过重 |
| `github.com/BurntSushi/toml` | v1.6.0 | 2025-12-18 | 超过 6 个月；且 TOML 1.1 支持不如 `go-toml/v2` 明确 |
| `github.com/rs/zerolog` | v1.35.1 | 2026-04-20 | 早于截止线；`log/slog` 已足够 |
| `go.uber.org/zap` | v1.28.0 | 2026-04-28 | 早于截止线；`log/slog` 已足够 |
| `github.com/charmbracelet/log` | v1.0.0 | 2026-03-09 | 早于截止线 |
| `github.com/google/go-cmp` | v0.7.0 | 2025-01-14 | 超过 6 个月；`testify` + 标准库足够 |
| `go.uber.org/goleak` | v1.3.0 | 2023-10-24 | 过旧 |
| `go.uber.org/mock` | v0.6.0 | 2025-08-18 | 超过 6 个月；当前不需要 mock 生成 |
| `github.com/hashicorp/go-retryablehttp` | v0.7.8 | 2025-06-18 | 超过 6 个月；用 `net/http` + `go-retry` |
| `github.com/cenkalti/backoff/v5` | v5.0.3 | 2025-07-23 | 超过 6 个月 |
| `github.com/avast/retry-go/v4` | v4.7.0 | 2025-10-14 | 超过 6 个月 |
| `github.com/valyala/fasthttp` | v1.78.0 | 2026-11-09 | 版本新，但与标准 `net/http` API 差异大，当前场景不需要 |
| `github.com/google/renameio/v2` | v2.0.2 | 2026-01-10 | 超过 6 个月；原子写用标准库实现 |
| `github.com/natefinch/atomic` | v1.0.1 | 2021-06-28 | 过旧 |
| `github.com/adrg/xdg` | v0.5.3 | 2024-10-31 | 超过 6 个月；`os.UserConfigDir` 等标准库足够 |
| `github.com/spf13/afero` | v1.15.0 | 2025-09-08 | 超过 6 个月；IO 抽象层当前过重 |
| `github.com/charlievieth/fastwalk` | v1.0.14 | 2025-09-09 | 超过 6 个月；先用 `filepath.WalkDir` |
| `github.com/sourcegraph/conc` | v0.3.0 | 2023-02-25 | 过旧 |
| `github.com/creack/pty` | v1.1.24 | 2024-10-31 | 超过 6 个月；当前不需要 PTY |
| `github.com/google/uuid` | v1.6.0 | 2024-01-23 | 超过 6 个月；若需要 ID 用 `oklog/ulid/v2` 候选 |
| `github.com/joho/godotenv` | v1.5.1 | 2023-02-05 | 过旧；且本项目默认 TOML |
| `github.com/Netflix/go-env` | v0.1.2 | 2024-10-28 | 过旧 |
| `github.com/mholt/archiver/v4` | v4.0.0-alpha.9 | 2024-11-08 | alpha 且过旧；用 `klauspost/compress` + `ulikunitz/xz` |
| `github.com/otiai10/copy` | v1.14.1 | 2025-01-05 | 超过 6 个月；标准库足够 |
| `github.com/eclipse/paho.mqtt.golang` | v1.5.1 | 2025-09-16 | 超过 6 个月；当前不需要 MQTT |
| `github.com/nats-io/nats.go` | v1.55.0 | 2026-10-23 | 版本新，但当前 CLI-first 范围不需要消息系统 |
| `github.com/redis/go-redis/v9` | v9.23.0 | 2026-10-05 | 版本新，但当前不需要 Redis |

---

## 4. 分类评估

### 4.1 文件读写 / IO

采用：

- 标准库：`os`、`io`、`fs`、`filepath`、`bufio`、`crypto/sha256`；
- `archive/zip`：zip 容器；
- `github.com/klauspost/compress`：deflate / gzip / zstd 等高性能压缩；
- `github.com/ulikunitz/xz`：`.tar.xz` 解压；
- `github.com/dustin/go-humanize`：日志中的人类可读大小；
- `github.com/bmatcuk/doublestar/v4`：未来 glob 扫描候选。

不用：

- `afero`：抽象层过重，且版本过旧；
- `otiai10/copy`：标准库足够；
- `mholt/archiver/v4`：alpha、过旧；
- `google/renameio/v2` / `natefinch/atomic`：原子写通过 `os.CreateTemp` + `Rename` + `Sync` 自实现，减少依赖。

### 4.2 高性能并发

采用：

- `golang.org/x/sync/errgroup`：并发探测、能力命令、扫描；
- 标准库 semaphore pattern / channel：控制并发上限。

候选：

- `alitto/pond/v2`
- `gammazero/workerpool`
- `panjf2000/ants/v2`

当前不默认引入 worker pool，因为 M0 的并发规模不大；`errgroup` + 有界 channel 足够。若全盘扫描或下载并发出现瓶颈，再 A/B 引入。

拒绝：

- `sourcegraph/conc`：2023 后无新版本。

### 4.3 协议通信 / 程序通信

当前范围：

- 其他项目只调用 CLI 可执行文件；
- 进程通信通过：
  - 参数；
  - stdout JSON；
  - stderr 日志；
  - 退出码；
  - 输出文件 / `install.json` / 未来 `ffmpeg-trio.lock`。
- 不开放 Go API；
- 不开放 JSON-RPC / gRPC / C ABI 插件。

未来候选：

| 用途 | 候选 |
|---|---|
| JSON-RPC | `creachadair/jrpc2` / `sourcegraph/jsonrpc2` |
| gRPC | `google.golang.org/grpc` |
| Connect RPC | `connectrpc.com/connect` |
| Windows named pipe | `Microsoft/go-winio` |
| Go 插件框架 | `hashicorp/go-plugin`（但当前不满足 6 个月硬标准） |
| HTTP client | `imroc/req/v3` |
| HTTP router | `go-chi/chi/v5` |

明确拒绝当前引入：

- `hashicorp/go-plugin`：发布时间 2026-04-29，早于截止线；
- `nats.go` / `go-redis`：当前不需要消息/缓存中间件；
- `fasthttp`：API 与标准库差异大，当前无性能证据。

### 4.4 CLI 框架

采用：

- `github.com/urfave/cli/v3` v3.15.2，2026-12-14。

理由：

- 6 个月内有新版；
- Go module 主流；
- 适合子命令、flag、help、version；
- 比自己拼 `flag` 更稳定；
- 比 `cobra` 更符合版本新鲜度硬标准。

拒绝：

- `spf13/cobra`：最新 v1.10.2 是 2025-12-03，超过 6 个月；
- `alecthomas/kong` v1.17.0 2026-10-30 很新，但 `urfave/cli/v3` 更主流，作为备选观察；
- `spf13/viper`：配置层过重且版本过旧。

### 4.5 配置文件：TOML 1.1

采用：

- `github.com/pelletier/go-toml/v2` v2.4.3，2026-07-05。

已通过官方 README 核实：

```text
This library supports TOML v1.1.2.
Import: github.com/pelletier/go-toml/v2
License: MIT
```

采用点：

- TOML 1.1；
- 类 `encoding/json` 的 API；
- 支持 strict mode，可检测未知字段/拼写错误；
- 错误信息带行列上下文；
- 支持 commented config，适合生成带说明的配置文件；
- 纯 Go，无 cgo。

拒绝：

- `BurntSushi/toml`：v1.6.0 2025-12-18，超期，且 TOML 1.1 支持不如 `go-toml/v2` 明确；
- `viper`：过重且超期；
- `koanf/v2`：v2.4.1 2026-10-18 很新，但当前只需要单文件 TOML，不需要多源配置层，列为未来候选。

### 4.6 HTTP 相关通信

采用：

- 标准库 `net/http`；
- `github.com/sethvargo/go-retry` v0.5.0，2026-10-05，用于下载重试/backoff；
- `golang.org/x/time/rate`（来自 `golang.org/x/time` v0.16.0 2026-08-19）用于限流。

候选：

- `imroc/req/v3`：若标准库样板过多再评估；
- `go-chi/chi/v5`：仅未来本地 HTTP 服务；
- `valyala/fasthttp`：当前拒绝，API 差异大且无性能证据。

拒绝：

- `hashicorp/go-retryablehttp`：2025-06-18，超期；
- `cenkalti/backoff/v5`：2025-07-23，超期；
- `avast/retry-go/v4`：2025-10-14，超期。

### 4.7 系统 API

采用：

- `golang.org/x/sys`：Windows registry、文件系统、底层调用；
- `golang.org/x/term`：终端宽度/交互判断；
- `github.com/mattn/go-isatty`：是否 TTY；
- 标准库 `os/exec` / `os.UserConfigDir` / `os.UserHomeDir`。

候选：

- `shirou/gopsutil/v4`：进程/磁盘/系统信息，未来 `doctor` 可能需要；
- `Microsoft/go-winio`：未来 named pipe / Windows 容器场景；
- `adrg/xdg`：拒绝，版本过旧，标准库足够。

### 4.8 日志

采用：

- 标准库 `log/slog`：
  - 生产 JSON handler；
  - 结构化字段；
  - 与 `context` 集成；
- `github.com/lmittmann/tint` v1.2.1 2026-10-02：
  - 开发环境彩色文本 handler；
  - 不污染 stdout JSON。

拒绝：

- `rs/zerolog`：2026-04-20，早于截止线；
- `go.uber.org/zap`：2026-04-28，早于截止线；
- `charmbracelet/log`：2026-03-09，早于截止线；
- `sirupsen/logrus`：维护模式，不评估采用。

### 4.9 测试

采用：

- 标准库 `testing`；
- `github.com/stretchr/testify` v1.12.1 2026-08-17；
- 标准库 fuzz；
- fake ffmpeg 脚本；
- golden files。

拒绝：

- `google/go-cmp`：2025-01-14，超期；
- `go.uber.org/goleak`：2023-10-24，过旧；
- `go.uber.org/mock`：2025-08-18，超期；
- `testcontainers-go`：当前范围不需要容器测试。

### 4.10 插件

当前状态：

> **插件不实现，不引入插件依赖。**

未来重新开放时优先考虑：

- `creachadair/jrpc2`：JSON-RPC；
- `google.golang.org/grpc`：gRPC；
- `connectrpc.com/connect`：Connect RPC；
- `Microsoft/go-winio`：Windows named pipe；
- `hashicorp/go-plugin`：观察，但当前版本不满足 6 个月硬标准。

不使用 Go 标准库 `plugin` 包：Windows 不支持，跨版本 ABI 脆弱。

---

## 5. 当时建议的最小依赖集（历史）

Phase 1 时据此写入 `go.mod` / `go.sum`；**当前实际依赖已增加，见 §8**：

```text
github.com/urfave/cli/v3
github.com/pelletier/go-toml/v2
github.com/lmittmann/tint
github.com/stretchr/testify          // test only
golang.org/x/sync
golang.org/x/sys
golang.org/x/term
golang.org/x/time
github.com/mattn/go-isatty
github.com/dustin/go-humanize
github.com/klauspost/compress
github.com/ulikunitz/xz
github.com/sethvargo/go-retry
```

历史说明：Phase 0 时仓库只有 `go.mod`；上表是 Phase 1 计划的最小集（13 项）。**v1.1.2 的实际依赖（16 个直接 + 2 个间接）见 §8。**

---

## 6. 原待办（均已完成）

- [x] Phase 1 用 `go get` 固定版本；
- [x] `go mod tidy`；
- [x] `go test ./...` / `go vet ./...`；
- [x] `govulncheck` 评估（已接入 CI quality gate）；
- [x] 许可证清单生成；项目许可证已确定为 GPL-3.0-only，见 [`0003-license.md`](0003-license.md)；
- [x] Windows/Linux（及 darwin）交叉编译；
- [x] 若未来重新开放 API/插件，再重新评估 RPC / 插件框架，不直接引入当前依赖。

---

## 7. 结论

> 建议采用“标准库为主 + 少量 6 个月内活跃第三方库”的策略。
>
> 核心第三方库：CLI 用 `urfave/cli/v3`，TOML 1.1 用 `go-toml/v2`，日志用 `slog+tint`，并发用 `x/sync`，压缩包用 `klauspost/compress` + `ulikunitz/xz`，测试用 `testify`。
>
> 包管理器识别、Go API、JSON-RPC、gRPC、C ABI 插件都明确推迟，不进入当前依赖范围。
>
> **注意**：以上 §1–§7 是 Phase 1 时的核心库评估历史记录；后续版本引入了 `flock` / `go-internal` / `jsonschema` / `go-github` / `mpb/v8` 等依赖，见 §8 权威列表。

---

## 8. 当前实际依赖（v1.3.4，权威）

以 `go.mod` 与 `THIRD_PARTY_NOTICES.md` 为准（共 **38 个直接依赖 + 28 个间接依赖 = 66 个非主模块**）；

许可证全文见 `third_party/licenses/`。

### 8.1 直接依赖（38 个 + 标准库 `encoding/json/v2`）

| 库 | 版本 | 用途 |
|---|---|---|
| `github.com/Microsoft/go-winio` | v0.6.4 | **v1.3.0-pre1 引入（仅 Windows）**：NTFS Reparse Point 编解码与 `ReadLinkTarget` |
| `github.com/urfave/cli/v3` | v3.15.2 | CLI 框架与动态 Shell 补全 |
| `github.com/pelletier/go-toml/v2` | v2.4.3 | 配置（TOML 1.1） |
| `github.com/lmittmann/tint` | v1.2.1 | 开发日志 handler |
| `github.com/mattn/go-isatty` | v0.0.24 | TTY 检测 |
| `github.com/mattn/go-shellwords` | v1.0.17 | **v1.2.14 引入**：`capabilities inspect` 安全类 Shell 分词（禁用 env/反引号展开） |
| `github.com/dustin/go-humanize` | v1.1.0 | 人类可读大小 |
| `github.com/ebitengine/purego` | v0.11.3 | **v1.3.0-pre1 引入**：零 CGO 动态加载 NVML/CUDA/VAAPI/Vulkan 运行时库 |
| `github.com/jaypipes/ghw` | v0.27.0 | **v1.3.0-pre1 引入（仅 Linux）**：离线 PCI 显卡设备名与驱动信息补全 |
| `github.com/klauspost/compress` | v1.21.0 | zstd/gzip/deflate |
| `github.com/klauspost/cpuid/v2` | v2.4.2 | **v1.3.0-pre1 引入**：纯 Go CPU 厂商/核心/缓存与 AVX2/AVX-512 SIMD 探测 |
| `github.com/moby/sys/mountinfo` | v0.8.0 | **v1.3.0-pre1 引入**：挂载点文件系统类型与 `noexec` 检测（`hardware` / `doctor`） |
| `github.com/moby/sys/sequential` | v0.8.0 | **v1.3.0-pre1 引入**：大文件顺序扫描读取优化（下载校验） |
| `github.com/moby/sys/symlink` | v0.3.1 | **v1.3.0-pre1 引入**：作用域内符号链接安全解析（`platform.ResolveInScope`） |
| `github.com/moby/sys/user` | v0.5.1 | **v1.3.0-pre1 引入（仅 Linux）**：零 CGO 解析 `/etc/group` 检测 `video`/`render` 组权限 |
| `github.com/shirou/gopsutil/v4` | v4.26.11 | **v1.3.0-pre1 引入**：OS/内核/WSL2、物理内存与 `completion detect` 父进程链遍历 |
| `github.com/ulikunitz/xz` | v0.5.18 | xz 解压 |
| `golang.org/x/sync` | v0.25.0 | `errgroup` + `singleflight` 并发与批量去重 |
| `golang.org/x/sys` | v0.51.0 | Windows 注册表 / DXGI / Linux `unix` syscall |
| `github.com/stretchr/testify` | v1.12.1 | 测试断言 |
| `github.com/gofrs/flock` | v0.13.2 | **v1.0.1 引入**：跨进程 OS 文件锁（替代手写 flock/LockFileEx） |
| `github.com/rogpeppe/go-internal` | v1.16.0 | **v1.0.1 引入**：`lockedfile`（用于 `internal/infra/cache`）；**v1.1.2 引入** `testscript` CLI 脚本测试 |
| `github.com/santhosh-tekuri/jsonschema/v6` | v6.0.3 | **v1.0.1 引入**：校验 golden examples 与 `contract.schema.json` |
| `github.com/jedib0t/go-pretty/v6` | v6.9.6 | **v1.1 引入**：表格输出（封装在 `internal/infra/output`） |
| `github.com/vbauerster/mpb/v8` | v8.17.0 | **v1.2.1+ 引入（采用）**：TTY 多行安全进度条与下载/自更新进度展示（Unlicense，封装在 `internal/infra/output`） |
| `github.com/tidwall/pretty` | v1.3.1 | **v1.1 引入**：JSON 美化（封装在 `internal/infra/output`） |
| `github.com/google/go-github/v93` | v93.0.0 | **v1.1.2 引入**：GitHub Releases 查询（自更新 + FFmpeg 资产获取） |
| `github.com/hashicorp/go-retryablehttp` | v0.7.8 | **v1.2.14 引入**：幂等 GET/HEAD HTTP 重试与退避（封装在 `internal/infra/netpolicy/retry.go`，统一供 `selfupdate`/`provider`/`download` 使用，MPL-2.0） |
| `github.com/maypok86/otter/v2` | v2.4.0 | **v1.1 引入**：内存缓存（封装在 `internal/infra/cache`） |
| `github.com/asticode/go-astisub` | v0.45.0 | **v1.3.0-pre6 引入**：SRT/ASS/WebVTT 合成字幕夹具生成与软字幕抽取解析校验（MIT） |
| `github.com/gabriel-vasile/mimetype` | v1.4.16 | **v1.3.0-pre6 引入**：字幕/媒体夹具 MIME 与魔数识别（MIT） |
| `golang.org/x/mod` | v0.44.0 | **v1.3.0-pre6 引入**：`semver` 比较 Linux `glibc >= 2.28` 启动基线门禁（BSD-3-Clause） |
| `mvdan.cc/sh/v3` | v3.15.0 | **v1.3.0-pre7 引入**：`capabilities check-args` Shell 级 FFmpeg 命令分词（禁用变量展开，兼容 Windows 路径，BSD-3-Clause） |
| `github.com/alitto/pond/v2` | v2.7.3 | **v1.3.0-pre7 引入**：有界并发池，用于 `capabilities check-args` 并发校验与 SMB2/3 分片读取（MIT） |
| `github.com/quic-go/quic-go` | v0.66.0 | **v1.3.0-pre7 引入**：`netpolicy` HTTP/3（QUIC）传输，直连 HTTPS 自动回退 HTTP/2 / HTTP/1.1（MIT） |
| `github.com/PuerkitoBio/goquery` | v1.14.0 | **v1.3.1-pre2 引入**：`martinriedl/parser` CSS 选择器 HTML DOM 解析（BSD-3-Clause） |
| `github.com/antchfx/htmlquery` | v1.4.0 | **v1.3.1-pre2 引入**：`martinriedl/parser` XPath HTML DOM 解析（MIT） |
| `golang.org/x/net` | v0.65.0 | **v1.3.1-pre2 升级为直接依赖**：`martinriedl/parser` 底层 `html` tokenizer/DOM 树解析（BSD-3-Clause） |
| 标准库 `encoding/json/v2` | Go 1.27 内置 | **v1.1 引入**：JSON 编解码（封装在 `internal/infra/output`） |

- **关于 `github.com/bytedance/sonic`**：经评估当前**暂缓引入**；

  CLI 主链路继续使用 Go 1.27 标准库 `encoding/json/v2` 以避免不必要的可选 JIT/汇编约束并保持纯 Go 跨平台一致性。
- `gofrs/flock` 继续作为文件并发锁（v1.0.1 引入）。

### 8.2 间接依赖（`go.mod`，28 个）

- `github.com/hashicorp/go-cleanhttp` v0.5.2（`go-retryablehttp` 依赖，MPL-2.0）
- `github.com/vbauerster/cupwriter` v0.0.5、`github.com/acarl005/stripansi` v0.0.0-20180116102854-5a71ef0e047d、`github.com/VividCortex/ewma` v1.2.0（`mpb/v8` 依赖）
- `github.com/mattn/go-runewidth` v0.0.33、`github.com/rivo/uniseg` v0.4.7、`github.com/clipperhouse/uax29/v2` v2.7.0（`go-pretty` / `mpb` 终端宽度与 Unicode 宽度依赖）
- `github.com/andybalholm/cascadia` v1.3.5、`github.com/antchfx/xpath` v1.4.0、`github.com/golang/groupcache` v0.0.0-20210331224755-41bb18bfe9da（`goquery` / `htmlquery` 依赖）
- `github.com/jaypipes/pcidb` v1.1.1、`github.com/go-ole/go-ole` v1.3.0、`github.com/yusufpapurcu/wmi` v1.2.4、
  `github.com/lufia/plan9stats` v0.0.0-20261101121723-be84dd9509a0、
  `github.com/power-devops/perfstat` v0.0.0-20260916203055-22a1a467d9f0、`github.com/tklauser/go-sysconf` v0.4.0、
  `github.com/tklauser/numcpus` v0.12.0、
  `howett.net/plist` v1.0.2-0.20250314012144-ee69052608d9（`ghw` / `gopsutil` 依赖）
- `github.com/quic-go/qpack` v0.6.0、`golang.org/x/crypto` v0.61.0（`quic-go` 依赖）
- `go.yaml.in/yaml/v3` v3.0.6、`gopkg.in/yaml.v3` v3.0.1、`golang.org/x/text` v0.45.0、`golang.org/x/tools` v0.54.0
- `github.com/google/go-querystring` v1.2.0、`github.com/dlclark/regexp2` v1.12.0
- `github.com/asticode/go-astikit` v0.20.0、`github.com/asticode/go-astits` v1.8.0（`go-astisub` 依赖，MIT）

### 8.3 开发工具链（不在 go.mod）

- `golangci-lint` v2.16.0（含 `gosec` linter）—— CI 与本地质量门禁使用，见 `.golangci.yml`；
- `gotestsum` v1.13.0 —— Go 单元测试汇总与 JUnit XML 报告输出；
- `govulncheck` v1.11.0 —— 依赖漏洞扫描（含每周定时 CI 巡检）；
- `actionlint` v1.7.12 —— GitHub Actions 工作流静态检查；
- `GoReleaser` v2.20.6 + `Anchore Syft` v1.57.2 —— 4 平台发布构建（裸二进制 + `.zip`/`.tar.gz` + `SHA256SUMS.txt` + SPDX SBOM），见 `.goreleaser.yaml` 与 `.github/workflows/release.yml`；
- Bats-core v1.14.0、Python 3.15、Go 1.27.5 —— 见 `mise.toml` 与 CI。

### 8.4 变更记录

| 版本 | 变更 |
|---|---|
| Phase 1（v0.6.0） | 落地 §5 的 13 项最小集 |
| v1.0.1 | 新增 `gofrs/flock`、`rogpeppe/go-internal/lockedfile`、`santhosh-tekuri/jsonschema/v6`；引入 golangci-lint v2 + gosec 门禁 |
| v1.1.0 | 新增 `go-pretty/v6`、`tidwall/pretty`、`maypok86/otter/v2`、标准库 `encoding/json/v2`；输出/缓存分别收敛到 `internal/output`、`internal/cache` |
| v1.1.2 | 新增 `google/go-github/v93`（GitHub Releases 查询）与 `go-internal/testscript`（CLI 脚本测试）；移除 `go-retry`；所有依赖更新至最新版 |
| v1.2.0 | 重组包路径至 `internal/infra/{output,cache}`，升级 `go-pretty/v6` / `klauspost/compress` / `tidwall/pretty` / `ulikunitz/xz` |
| v1.2.2 | 新增 `github.com/vbauerster/mpb/v8` v8.17.0（采用）替代 `go-pretty/v6/progress`；`go-pretty/v6` 保留用于表格渲染；明确暂缓 `bytedance/sonic` |
| v1.2.13 | 升级至 `go 1.27.5` 与最新模块版本（`urfave/cli/v3 v3.15.2`、`go-pretty/v6 v6.9.6`、`golang.org/x/sys v0.51.0`、`go-runewidth v0.0.33`、`x/text v0.45.0`、`x/tools v0.54.0`），同步升级 `golangci-lint@v2.16.0`、`govulncheck@v1.11.0` 与 Python `3.15` |
| v1.2.14 | 新增 `mattn/go-shellwords v1.0.17`（`inspect` 安全分词）与 `hashicorp/go-retryablehttp v0.7.8`（幂等 HTTP 重试封装，间接引入 `go-cleanhttp v0.5.2`），升级 `klauspost/compress v1.21.0`；引入 `GoReleaser v2.20.6`、`Anchore Syft v1.57.2` 与 `actionlint v1.7.12` 并升级全部 GitHub Actions 至最新主版本 |
| v1.3.0-pre1 | 新增 `shirou/gopsutil/v4 v4.26.11`、`klauspost/cpuid/v2 v2.4.2`、`ebitengine/purego v0.11.3`、`jaypipes/ghw v0.27.0`（仅 Linux）、`Microsoft/go-winio v0.6.4`（仅 Windows）与 `moby/sys/{mountinfo,sequential,symlink,user}`；支撑实验性 `hardware` 硬件画像与平台底层加固 |
| v1.3.0-pre2 | 新增 `github.com/expr-lang/expr v1.18.2`（MIT）；支撑实验性 `preflight` 声明式硬件加速决策规则引擎 |
| v1.3.0-pre3 | 精简 `preflight`（移除 `--prefer` 与推荐引擎，聚焦短链实测与 `--format` 兼容性），`github.com/expr-lang/expr` 暂移出 `go.mod` 并延后至 `v1.4.0-pre1` `--where` 引入；完成 `hardware` / `preflight` 模块化拆分 |
| v1.3.0-pre6 | 引入 `asticode/go-astisub v0.45.0`（MIT）、`gabriel-vasile/mimetype v1.4.16`（MIT）与 `golang.org/x/mod v0.44.0`（BSD-3-Clause），支撑多格式字幕合成/解析、MIME 识别与 `glibc >= 2.28` 启动门禁；升级 `go-ole v1.3.0`、`plan9stats` 及全部 Python E2E 依赖至最新版本 |
| v1.3.0-pre7 | 引入 `mvdan.cc/sh/v3 v3.15.0`、`alitto/pond/v2 v2.7.3` 与 `quic-go/quic-go v0.66.0`，支撑 `capabilities check-args`、SMB2/3 并发分片读取与 HTTP/3 自动回退 |
| v1.3.0 | 正式版转正，引入独立按需子模块 `test/containers/`（`testcontainers-go`）与 `gotestsum v1.13.0` / `syrupy` / `pyfakefs` / `pytest-mock` / `pytest-benchmark` / `Faker` / `nox` 全链路测试体系 |
| v1.3.1 | 引入 `PuerkitoBio/goquery v1.14.0`、`antchfx/htmlquery v1.4.0` 并将 `golang.org/x/net v0.65.0` 提升为直接依赖，支撑独立子包 `martinriedl/parser` 解析 `ffmpeg.martin-riedl.de` |
| v1.3.2–v1.3.4 | 无新增第三方依赖；v1.3.3 通过 `golang.org/x/sys/windows` 直接调用 `gdi32.dll` WDDM `D3DKMT` 与 NTFS `MoveFileEx` / `GetFileInformationByHandle`（零 CGO）；v1.3.4 加固 Windows 受管别名路径与身份校验 |
| v1.4.0-pre1–pre3 | 引入 `fxamacker/cbor/v2`（Core Deterministic CBOR + RFC 8742 `cbor-seq`）与 `expr-lang/expr v1.18.2`（实验性 `--where` 动态过滤）；`v1.4.0-pre3` 在测试侧新增 `pgregory.net/rapid v1.3.0`（Go 属性测试）与 `github.com/google/go-cmp/cmp`（仅 `_test.go`），Python E2E 新增 `deepdiff` 与 `jsonschema` |
| v1.4.0-pre5–pre6+ | 引入 `samber/lo`、`failsafe-go/failsafe-go` 与 `connectrpc.com/connect/v2 v2.2.0`（Apache-2.0），支撑核心引擎解耦、实验性 Connect-RPC v2（`omf.rpc/v2`、JSON/CBOR）、TLS 1.3 HTTP/3→H2→H1.1 自动回退与幂等重试（全仓达 50 个直接依赖 + 48 个间接依赖，由 `TestThirdPartyNoticesMatchesGoMod` 自动守卫） |
