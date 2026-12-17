# 测试目录

本项目测试按**模块职责**与**运行层级**（回归 / 冒烟 / E2E / 基准 / 容器故障注入）组织。

## 1. 模块测试矩阵

| 项目模块 | 回归测试 | 冒烟测试 | E2E / 集成测试 |
|---|---|---|---|
| CLI 命令 | `internal/cli/*_test.go`、`test/e2e/testdata/cli_help.txt` | `nox -s smoke`、`test/e2e/testdata/version.txt`、`robot/modules.robot` | `test_cli_e2e.py`、`test_envelope_and_core_e2e.py` |
| Install Manager | `internal/feature/{install,journal}/*_test.go`、`internal/app/*_test.go` | `cmd/one-more-ffmpeg/testdata/onekey.txtar` | `test_lifecycle_e2e.py` |
| Network Provider | `internal/infra/netpolicy/*_test.go`、`internal/feature/download/*_test.go` | `test/e2e/test_audit_matrix_e2e.py`、`robot/cli.robot` | `test/containers/`（`testcontainers-go` 按需） |
| FSAtomic | `internal/infra/fsatomic/{fsatomic,fsatomic_regression}_test.go`、`pyfakefs` | `fsatomic_test.go` 原子写入 | `test_env_real_e2e.py`、`test_lifecycle_e2e.py` |
| Capabilities | `internal/feature/capabilities/*_test.go` + `testdata/scripts/{format_alias,flags_filter}.txt` | `test/e2e/testdata/capabilities.txt`、`test_audit_matrix_e2e.py` | `test_capabilities_e2e.py`、`test_capabilities_inspect_batch_e2e.py` |
| Hardware | `internal/feature/hardware/{hardware,hardware_regression}_test.go` | `test_smoke_hardware_host_inventory`、`robot/modules.robot` | `test_hardware_e2e.py` |
| Preflight | `internal/feature/preflight/{preflight,cache_audit,script}_test.go` + `testdata/software_encoder.txt` | `test_smoke_preflight_targeted_software_encoder` | `test_preflight_core_e2e.py`、`test_preflight_format_e2e.py` |
| JSON 契约 | `internal/core/contracts/{freeze,jsonschema,audit_contract}_test.go`、`syrupy` 快照、`Faker` | `test_snapshot_version_contract` | `test_envelope_and_core_e2e.py` |
| NDJSON（v1.4 规划） | `audit_contract_test.go` 流协议规范校验、`test_audit_matrix_e2e.py` | `@pytest.mark.ndjson` | CLI 流式占位（`xfail`/`Skip`，随 v1.4 转绿） |
| Shell Completion | `internal/feature/completion/*_test.go`、`syrupy` 头部快照 | `test_smoke_shell_completion_generation`、`robot/modules.robot` | `test_completion_e2e.py` |

## 2. Go 测试工具链

- `testing` + `github.com/stretchr/testify`（`assert`/`require`，避免过度 mock）
- `github.com/rogpeppe/go-internal/testscript`：
  - `cmd/one-more-ffmpeg/testdata/*.txtar`
  - `test/e2e/testdata/{cli_help,version,capabilities}.txt`
  - `internal/feature/capabilities/testdata/scripts/{format_alias,flags_filter}.txt`
  - `internal/feature/preflight/testdata/software_encoder.txt`
- `gotest.tools/gotestsum`（`v1.13.0`）：结构化输出与 JUnit XML（`mise run test-sum`）
- `github.com/golangci/golangci-lint/v2`（`v2.16.0`）：与 `go test` 分离的独立 PR 静态检查 Gate（`mise run lint` / `.github/workflows/e2e.yml` `lint` job）
- `github.com/testcontainers/testcontainers-go`（`v0.45.0`）：独立子模块 [`test/containers/`](containers/README.md) + `//go:build containers`，不污染主 `go.mod` 与默认 `go test ./...`，按需运行 `mise run test-containers` / `nox -s containers`

## 3. Python / Robot / Nox 端到端测试

- 框架与库：`pytest`、`pytest-asyncio`、`pytest-xdist`、`pytest-timeout`、`pytest-rerunfailures`、`pytest-mock`、`syrupy`（快照）、`pyfakefs`（虚拟文件系统）、`pytest-benchmark`（基准，默认禁用，按需运行）、`Faker`（确定性合成测试数据）、`nox`、`anyio`、`hypothesis`、`pydantic`、`robotframework`、`paramiko`。
- 常用命令：
  - `mise run e2e-smoke` / `nox -s smoke`：快速全模块冒烟
  - `mise run e2e-regression` / `nox -s regression`：`pyfakefs` / `pytest-mock` / `Faker` / `syrupy` 快照 / NDJSON 契约回归
  - `mise run e2e-pytest` / `nox -s e2e`：全量并行 E2E（默认含 `syrupy`，跳过 `benchmark`）
  - `mise run e2e-benchmark` / `nox -s benchmark`：`pytest-benchmark` CLI 性能基准
  - `mise run e2e-robot` / `nox -s robot`：Robot Framework（`cli.robot` + `modules.robot`）
  - `mise run e2e-bats`：Linux Bats 冒烟

详细说明见 [`docs/development/E2E_TESTING.md`](../docs/development/E2E_TESTING.md)。
