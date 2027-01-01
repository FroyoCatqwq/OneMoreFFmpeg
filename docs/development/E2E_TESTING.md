# 端到端测试

多平台与多框架 E2E 测试执行指南。

- **测试入口矩阵**：`test/README.md`
- **容器测试说明**：`test/containers/README.md`
- **覆盖平台**：Windows x64、Linux `amd64`/`arm64`、macOS 14+ Apple Silicon、Docker 全新环境与 GitHub Actions 4 平台矩阵。

## 1. Windows 本地运行

```powershell
pwsh -NoProfile -Command '
  $env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"; $env:GOAMD64="v2"; $env:GOEXPERIMENT="simd"
  go build -trimpath -o dist/one-more-ffmpeg-windows-amd64.exe ./cmd/one-more-ffmpeg
  $env:OMF_BINARY = (Resolve-Path "dist/one-more-ffmpeg-windows-amd64.exe").Path
  uv run --python 3.15 --with-requirements test/e2e/requirements.txt `
    pytest -c test/e2e/pytest.ini -n 4 -q -m "not benchmark" test/e2e
  uv run --python 3.15 --with-requirements test/e2e/requirements.txt `
    robot --outputdir test/e2e/results/robot test/e2e/robot
'
```

也可以使用 `mise` 快捷任务：

- `mise run e2e-pytest` / `e2e-smoke` / `e2e-regression` / `e2e-benchmark` / `e2e-robot`
- 或通过 `noxfile.py` 运行 `nox -s smoke regression e2e robot benchmark go_test go_lint containers`

## 2. Linux 服务器与 WSL2

`test/infra/remote_linux.py` 从 `OMF_LINUX_SERVER_INFO`（默认仓库同级 `Linux-Server-Info.txt`）读取连接信息。

配置文件与密码不会上传，也不会打印到日志。

```powershell
uv run --python 3.15 --with-requirements test/e2e/requirements.txt `
  python test/infra/remote_linux.py check

$env:GOOS="linux"; go build -trimpath -o dist/one-more-ffmpeg-linux-amd64 ./cmd/one-more-ffmpeg
uv run --python 3.15 --with-requirements test/e2e/requirements.txt `
  python test/infra/remote_linux.py all
```

远程执行顺序：SFTP 部署源码与二进制到 `/tmp/omf-e2e` → `mise trust` → `go test ./...` → pytest → Robot → Bats。

## 3. GitHub Actions CI

- **`.github/workflows/e2e.yml`（`quality-e2e`）**
  - `lint`：`gofmt`、`go vet`、`actionlint`、`goreleaser check`、`golangci-lint`（含 `gosec`）。
  - `quality`：`gotestsum` 运行全量 `go test -count=1 ./...`（含 `testscript`）、`govulncheck`、fuzz 短跑。
  - `e2e`（4 平台矩阵：`windows-2025`、`ubuntu-26.04`、`ubuntu-26.04-arm`、`xcode-27`）：运行全部 **40 个** pytest 模块与 Robot Framework。
  - Windows 额外执行真实 HKCU 注册表测试（`OMF_E2E_REAL_ENV=1`）与硬链接管道字符实测。
  - Linux 与 macOS 额外执行 Bats 测试。
- **`.github/workflows/release.yml`**
  - 由 tag 或手动 dispatch 触发，校验变更日志与全量门禁。
  - 使用 GoReleaser 构建 4 平台裸二进制、便携压缩包、`SHA256SUMS.txt`、Syft SPDX SBOM 与 Build Provenance。

## 4. Docker 全新环境验证

```bash
docker compose up --build --abort-on-container-exit --exit-code-from e2e-fresh
```

`Dockerfile` 基于 `golang:1.27-bookworm` 从零安装 `uv` 与 Python 3.15，不挂载任何宿主数据目录。

容器内完整运行 `go test`、全部 40 个 pytest 模块、Robot 与 Bats。

注意：不要在 compose 中将 `/tmp` 挂载为 `noexec` 的 tmpfs，否则会导致 `go test` 失败。

## 5. 测试覆盖范围

### Python E2E（`test/e2e/`，共 40 个 `test_*.py`）

- **契约与核心命令**：`version`、错误信封、契约 v2（`omf.*/v2`）、`detect`、`validate`、`doctor`、`env`、`journal`、`provider`、`update`、`completion`。
- **能力探测与预检**：19 项能力、`inspect` / `batch` / `check-args`、`hardware`（含 WDDM GPU 去重）、`preflight`（格式/编码器/字幕/封面图/缓存）。
- **动态属性测试与全量参数覆盖（`test_dynamic_pbt_faker_e2e.py`）**：实时读取 `omf-docgen -mode cli-tree`，用 `Hypothesis` + `Faker` 递归生成随机 `--where` AST 与全量命令/参数组合，覆盖全部可见命令与参数槽位。
- **`[EXPERIMENTAL]` Connect-RPC v2、MCP stdio、TLS 1.3 HTTP/3 与故障注入**：
  - 涉及模块：`test_rpc_server_client_e2e.py`、`test_rpc_concurrency_e2e.py`、`test_rpc_network_and_probing_e2e.py`、`test_rpc_fault_injection_e2e.py`、`test_rpc_security_and_ux_e2e.py`、`test_mcp_e2e.py`、`test_stress_e2e.py`。
  - 覆盖范围：本地 IPC（Named Pipe / UDS `0600`，`h2c` 优先）、TLS 1.3 自签证书与 `h3`→`h2` 自动回退、规范前缀 `https://`/`quic://`/`http://`（及 `OMF-W1010` 旧别名归一化）与 `--disable-http1`、HTTP/1.1 弃用告警（`OMF-W1009` + `Deprecation`/`Warning`/`X-OMF-Deprecated-Protocol` 头）、JSON/原生 CBOR（含 17 项 Unary `CallRaw`）/NDJSON 三线编码与原始 `Accept: application/x-ndjson` 直出流、Connect-RPC 每请求 `X-OMF-Default-*` Header 覆写（`rpc-header-target`，`401` 先于 `400` 与标志走私拦截）、MCP Stdio / Streamable HTTP（14 只读工具 + 3 只读资源含 `omf://server/info` `resource_count`/`header_target_headers` + `X-OMF-Default-*` Header 覆写 + 显式局域网 IP Host 放行）协议与安全防护、`--insecure-http` 与 `OMF-W1008`、CORS、405/501 边界、服务端流式（`ExecStream` / `PreflightStream`）、24+ 并发背压、高延迟（500ms RTT）、100% UDP 黑洞丢包强制回退、流式半截断断连、macOS 客户端限制，以及 FFmpeg 7.1+/8.x `[<type>]` 数组选项、`check-args` BT.709 色彩合成探针与 `colorspace_mismatch` / `--verify-decode` / `preflight --scope auto` 专项矩阵。
- **平台、文档与管道回归**：Windows NTFS 硬链接 `|` 参数直传、`jq` / `ripgrep` 断管处理、`syrupy` 快照、`pyfakefs` 回归与 `sybil` 文档代码块测试（`test_docs_sybil_e2e.py`）。

### Go 单元与集成测试

- `internal/cli/flag_groups_test.go`：校验 Go 1.27 `iter.Seq` 参数分组、禁止子命令遮蔽根级全局参数、以及 `--deep-scan` 等探测参数仅属于 `detect`。
- `internal/cli/where_pbt_gen_test.go` & `internal/cli/all_commands_flags_pbt_test.go` & `internal/cli/dynamic_cli_pbt_test.go`：基于 `rapid` 的零硬编码递归 `--where` AST 生成器、全量命令/参数 100% 覆盖与集合代数属性测试。
- `internal/core/contractv2/filter_dynamic_pbt_test.go`：底层过滤引擎的 `rapid` 属性测试。
- `internal/rpc/{detect_params,server_client,server_concurrency,server_header_target,server_header_security,server_pbt,server_protocol_edge,server_stress,server_tls_http3,server_faults,server_security,server_cbor_wire,server_v142_protocols}_test.go` & `pkg/rpcclient/{client,call_raw_parity,headers_transport,raw_payload}_test.go`：
  覆盖 Connect-RPC v2 全量 19 个 Procedure（含独立 `DetectParams` 与 17/17 Unary CBOR `CallRaw`）、`X-OMF-Default-*` 三层优先级与安全走私拦截（`rpc-header-target`）、`DefaultTarget`/`WithDefaultTarget`/`WithRequestID` 与 `connectinprocess` 自定义 `ConnectTransport` 非变异上下文隔离、TLS 1.3 `https://`/`quic://` 与明文 `http://`（`h2c` + RFC 7540 自动升级）、HTTP/1.1 弃用告警与 `--disable-http1`、JSON/原生 CBOR `RawPayload`/NDJSON 三线编码、原始 `Accept: application/x-ndjson`（含 gzip 与 413 限流）、只读安全白名单（含 UNC/混合斜杠/SMB/CIFS 与 `Exec` 标志走私拦截）、并发背压与恶劣网络故障注入（100% UDP 黑洞、20% 丢包抖动、400ms 延迟超时恢复、TCP RST `failsafe-go` 重试、流式中断槽位回收）。
- `internal/mcp/{server,header_target,security_and_cache,fuzz}_test.go` & `internal/cli/mcp_{integration,http_integration}_test.go`：内存传输（`mcp.NewInMemoryTransports`）与 Streamable HTTP 并发 L1 缓存复用、14 个只读 MCP 工具 + 3 个只读资源、`X-OMF-Default-*` Header 覆写与安全边界、以及输入模糊测试验证。
- `internal/core/contractv2/pagination_contract_test.go`、`internal/feature/capabilities/array_avoption_test.go`、`internal/feature/capabilities/checkargs/{topology_and_synth,probe_color_diag}_test.go` & `internal/feature/detect/isolated_and_managed_test.go`：覆盖分页计数守恒（`total` / `total_unfiltered` / `next_cursor`）、FFmpeg 7.1+/8.x `[<type>]` 数组选项解析、引号感知滤镜拓扑、BT.709 色彩标注 1:1 多轨合成探针（`probe_input_mode` / `--probe-subtitle` / `colorspace_mismatch`）、`detect` `source: "managed"` 与 `--isolated` / `OMF_ISOLATED`。
- `internal/infra/cache/{zstd,bench}_test.go` & `internal/feature/{capabilities,preflight}/cache_l1_test.go`：L2 Zstd 透明压缩、64 MiB 解压炸弹拦截与 L1 `otter/v2` `cache.Pool` 并发读写基准。
- `internal/infra/netpolicy/mirror_speedtest_test.go` & `internal/feature/install/system_overwrite_test.go`：Hiwiki Brotli 解码、Akams Next.js 动态 Chunk 解析、128 KiB Range 真实吞吐测速、以及 `--overwrite-system-ffmpeg` 提权/受保护目录/自动备份回滚测试。
- `internal/core/contracts/{architecture_boundary,code_health,license_sync}_test.go` & `cmd/omf-docgen/main_test.go`：Go AST 分层依赖边界守卫（52 个包）、代码可维护性门禁（单文件 `<=450` 行、零棘轮）、直接依赖许可证一致性校验与文档生成器单测。
- **WSL2 Arch Linux / Debian 12.15 / openSUSE Leap 16.1 `-race` 与跨 OS 双向实机联调**：常规在 WSL2 Arch Linux、Debian 12.15 与 openSUSE Leap 16.1 执行 `CGO_ENABLED=1 go test -race -count=1 ./...`（0 竞态），并实测 Windows ↔ Linux 双向并发 TLS 1.3 `https://`/`quic://`/H2、明文 `http://`（`h2c`）、UDS `0600`、JSON/CBOR/NDJSON、`X-OMF-Default-*` Header 目标覆写与 MCP Streamable HTTP 互通。
- Go Fuzz（共 12 个目标）：含 `FuzzDynamicWhereExpression`、`FuzzMCPToolInputValidation` 与 `FuzzRPCRequestDecodeAndDispatch`。
- `cmd/one-more-ffmpeg/testdata/*.txtar`：`testscript` 端到端脚本测试。

## 6. 动态属性测试：输入、输出与实测效果

从 `v1.4` 起，`--where` 过滤与 CLI 参数测试不再手写固定样例，而是由生成器在运行时按真实命令树和真实返回数据动态构造。

### 覆盖规模（实时审计）

| 维度 | 实测数量 | 覆盖方式 |
|---|---|---|
| 根级全局参数 | 14 个 | 每次随机组合校验，且强制禁止子命令重复定义 |
| 可见命令 / 子命令 | 58 个 | Go 遍历 `urfave/cli` 命令树；Python 实时解析 `omf-docgen -mode cli-tree` |
| 子命令参数槽位 | 582 个 | 按类型自动生成合法值 + 边界/混沌值 |
| 总参数槽位覆盖率 | **596 / 596（100%）** | 新增任何命令或参数会自动纳入测试 |

### 输入示例

#### 1. 递归随机 `--where` AST 表达式

生成器先从当前命令的真实 JSON 输出中采样字段名与值，再按递归语法树拼装合法表达式（支持比较、正则、包含、`&&`、`||`、`!` 与括号嵌套），同时生成畸形语法做混沌测试：

```text
# 合法随机 AST（从真实输出字段动态构造，非硬编码）
!(name == 'libx264') && (media_type == 'video' || name contains 'h26')
(ok == true) && !(exit_code != 0)
(kind == 'encoder' && name startsWith 'lib') || (kind == 'decoder')

# 畸形语法混沌输入（验证返回规范错误信封，绝不 panic 或返回 E9001）
name == 'h264' && (
((name matches '[unclosed') || )
! && == 123
```

#### 2. 全量命令与参数隔离输入

针对每个命令与参数，按参数类型（`bool` / `int` / `string` / `stringSlice` / `duration` / 枚举）生成安全输入，并将可能写盘或联网的命令自动隔离在临时 `ONE_MORE_FFMPEG_HOME` 或 `--dry-run` / `--help` 模式下执行：

```text
# 自动生成的合法参数组合样例
one-more-ffmpeg --output-format json capabilities encoders --where "name startsWith 'lib'" --limit 10
one-more-ffmpeg --output-format ndjson hardware --where "!(vendor == 'unknown')"
one-more-ffmpeg --output-format json env status --where "path_contains_current || !path_contains_current"
one-more-ffmpeg --output-format json preflight --codecs libx264 --format mp4
```

### 真实测试输出

#### Go 侧（`go test -v`）

```powershell
go test -v -run "TestDynamic|TestFlagSet|TestNoSubcommandShadowsGlobalFlags|TestDeepScanFlagsExclusiveToDetect" ./internal/cli/...
```

实测输出摘要（Go 1.27.5 / Windows x64）：

```text
=== RUN   TestDynamicAllCommandsAndAllFlagsCoverage
    [rapid] OK, passed 100 tests (211.68ms)
    [rapid] OK, passed 100 tests (1.32s)
--- PASS: TestDynamicAllCommandsAndAllFlagsCoverage (2.75s)
=== RUN   TestDynamicCLIWhereJSONEqualsNDJSONAndSetAlgebra
    [rapid] OK, passed 100 tests (16.76s)
    [rapid] OK, passed 100 tests (176.38ms)
--- PASS: TestDynamicCLIWhereJSONEqualsNDJSONAndSetAlgebra (18.81s)
=== RUN   TestDynamicCLIDocumentWhereComplementAndNDJSONEquivalence
    [rapid] OK, passed 100 tests (5.60s)
--- PASS: TestDynamicCLIDocumentWhereComplementAndNDJSONEquivalence (6.77s)
PASS
ok  github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli  26.612s
```

#### Python E2E 侧（`pytest -v`）

```powershell
uv run --project test/e2e pytest -c test/e2e/pytest.ini -v test/e2e/test_dynamic_pbt_faker_e2e.py
```

实测输出摘要（Python 3.15.3 / pytest 9.2.0 / Hypothesis 6.177.1 / Faker 40.83.0）：

```text
test/e2e/test_dynamic_pbt_faker_e2e.py::test_dynamic_all_commands_and_all_flags_coverage PASSED
test/e2e/test_dynamic_pbt_faker_e2e.py::test_dynamic_faker_chaos_never_panics_or_returns_e9001 PASSED
test/e2e/test_dynamic_pbt_faker_e2e.py::test_dynamic_where_ast_json_ndjson_and_set_algebra_with_faker PASSED
test/e2e/test_dynamic_pbt_faker_e2e.py::test_dynamic_hardware_and_version_document_where_with_faker PASSED
============================== 4 passed in 17.72s ==============================
```

### 实际测试效果

- **数学不变量校验**：对 5 个列表命令（`capabilities encoders/decoders/formats/filters`、`provider list`）与 7 个文档命令（`version`、`hardware`、`preflight`、`validate`、`env status`、`doctor`、`journal list`）持续验证补集定律（`where(P) ∪ where(!P) == 全集` 且交集为空）、交换律与幂等性。
- **双格式强等价**：同一随机 `--where` 表达式分别以 `--output-format json` 和 `--output-format ndjson` 执行，忽略跨秒时间戳等易变字段后，数据内容必须完全一致。
- **反脆弱与防回归**：任何随机/畸形输入都不得触发进程 panic 或 `E9001` 未知内部错误；同时在 CI 中拦截“子命令误重定义全局参数”和“探测参数泄漏到其他命令”两类架构回归。

## 7. 隔离规则

- 所有测试均使用独立临时 `ONE_MORE_FFMPEG_HOME`，不污染宿主环境。
- 常规用例中的 `env` 仅测 dry-run；真实写入由 `test_env_real_e2e.py` 单独隔离并在 `finally` 中恢复。
