# 测试目录

> **文档定位**：测试层级矩阵与常用运行命令速查 · **详细说明**：[`docs/development/E2E_TESTING.md`](../docs/development/E2E_TESTING.md) · **容器故障注入**：[`test/containers/README.md`](containers/README.md)

本项目测试按**模块职责**与**运行层级**（回归 / 冒烟 / E2E / 基准 / 容器故障注入）组织。

## 1. 模块测试矩阵

| 项目模块 | 回归测试 | 冒烟测试 | E2E / 集成测试 |
|---|---|---|---|
| **CLI 命令** | `internal/cli/*_test.go`、`test/e2e/testdata/cli_help.txt` | `nox -s smoke`、`version.txt`、`robot/modules.robot` | `test_cli_e2e.py`、`test_envelope_and_core_e2e.py` |
| **Install Manager** | `internal/feature/{install,journal}/*_test.go`、`internal/app/*_test.go` | `cmd/one-more-ffmpeg/testdata/onekey.txtar` | `test_lifecycle_e2e.py` |
| **Network Provider** | `internal/infra/netpolicy/*_test.go`、`internal/feature/download/*_test.go` | `test_audit_matrix_e2e.py`、`robot/cli.robot` | `test/containers/`（按需） |
| **FSAtomic** | `internal/infra/fsatomic/*_test.go`、`pyfakefs` | `fsatomic_test.go` | `test_env_real_e2e.py`、`test_lifecycle_e2e.py` |
| **Capabilities** | `internal/feature/capabilities/*_test.go` + `testdata/scripts/*.txt` | `capabilities.txt`、`test_audit_matrix_e2e.py` | `test_capabilities_e2e.py`、`test_capabilities_inspect_batch_e2e.py` |
| **Hardware** | `internal/feature/hardware/*_test.go` | `test_smoke_hardware_host_inventory`、`robot/modules.robot` | `test_hardware_e2e.py` |
| **Preflight** | `internal/feature/preflight/*_test.go` + `testdata/software_encoder.txt` | `test_smoke_preflight_targeted_software_encoder` | `test_preflight_core_e2e.py`、`test_preflight_format_e2e.py` |
| **JSON 契约** | `internal/core/contracts/*_test.go`、`syrupy`、`Faker` | `test_snapshot_version_contract` | `test_envelope_and_core_e2e.py` |
| **契约 v2 / 流式帧（v1.4）** | `internal/core/contractv2/*_test.go`（含 `filter_dynamic_pbt_test.go`）、`vectors_v2.json` | `test_contract_v2_unit.py`、`test_contract_v2_vectors.py` | `test_where_experimental_e2e.py`、`test_contract_v2_{core,capabilities,lifecycle,human,completion}_e2e.py` |
| **动态 PBT 与全量命令/参数** | `internal/cli/{flag_groups,where_pbt_gen,all_commands_flags_pbt,dynamic_cli_pbt}_test.go`（`rapid`，58 命令 / 596 参数槽位 100% 覆盖） | `go test -run "TestDynamic\|TestFlagSet" ./internal/cli/...` | `test_dynamic_pbt_faker_e2e.py`（`Hypothesis` + `Faker` + `omf-docgen -mode cli-tree`） |
| **Connect-RPC v2 & MCP（`[EXPERIMENTAL]`）** | `internal/rpc/server_{client,concurrency,default_target,header_target,header_security,h2c_upgrade,pbt,protocol_edge,stress,tls_http3,faults,security,cbor_wire,v142_protocols}_test.go`、`internal/mcp/*_test.go`、`pkg/rpcclient/*_test.go` | `go test ./pkg/rpcclient/... ./internal/rpc/... ./internal/mcp/...` | `test_rpc_server_client_e2e.py`、`test_rpc_concurrency_e2e.py`、`test_rpc_network_and_probing_e2e.py`、`test_rpc_fault_injection_e2e.py`、`test_rpc_security_and_ux_e2e.py`、`test_mcp_e2e.py`、`test_v146_capabilities_and_usable_e2e.py`、`test_v147_rpc_mcp_defaults_e2e.py`、`test_v148_capabilities_scope_profile_e2e.py`、`test_stress_e2e.py` |
| **工程门禁（架构/健康度/许可证）** | `internal/core/contracts/{architecture_boundary,code_health,license_sync}_test.go`、`cmd/omf-docgen/main_test.go` | `go test ./internal/core/contracts/... ./cmd/omf-docgen/...` | CI `quality-e2e` 自动校验 |
| **Shell Completion** | `internal/feature/completion/*_test.go`、`syrupy` | `test_smoke_shell_completion_generation`、`robot/modules.robot` | `test_completion_e2e.py` |

## 2. 常用运行命令

| 目标 | `mise` 命令 | `nox` / 直接命令 |
|---|---|---|
| Go 全量质量门禁（vet / lint / test / fuzz） | `mise run quality` | `mise run lint` / `mise run test-sum` |
| Go 动态 PBT 与全量参数覆盖 | — | `go test -v -run "TestDynamic\|TestFlagSet\|TestNoSubcommandShadowsGlobalFlags\|TestDeepScanFlagsExclusiveToDetect" ./internal/cli/...` |
| Python 动态 PBT 与全量参数 E2E | — | `uv run --project test/e2e pytest -c test/e2e/pytest.ini -v test/e2e/test_dynamic_pbt_faker_e2e.py` |
| 快速冒烟 | `mise run e2e-smoke` | `nox -s smoke` |
| 回归（`pyfakefs` / `syrupy` / `Faker`） | `mise run e2e-regression` | `nox -s regression` |
| 全量并行 E2E（40 个 pytest 模块） | `mise run e2e-pytest` | `nox -s e2e` |
| CLI 性能基准 | `mise run e2e-benchmark` | `nox -s benchmark` |
| Robot Framework / Bats | `mise run e2e-robot` / `mise run e2e-bats` | `nox -s robot` |
| 容器故障注入（需 Docker） | `mise run test-containers` | `nox -s containers` |

Go 侧工具链：`testing` + `testify`、`pgregory.net/rapid`（属性测试）、`google/go-cmp`、`testscript`、`gotestsum`、`golangci-lint v2` 与独立子模块 `testcontainers-go`；

Python 侧工具链：`pytest`、`pytest-xdist`、`pytest-mock`、`syrupy`、`pyfakefs`、`pytest-benchmark`、`Faker`、`nox`、`hypothesis`、`deepdiff`、`jsonschema`、`orjson`、`pydantic` 与 `robotframework`。
