# 测试目录

本项目测试按运行方式与用途分类。

## 1. Go 单元测试（`*_test.go`）—— 按包分布

Go 工具链要求 `*_test.go` 与被测包**同目录**（内部测试 `package xxx` 需要访问未导出符号，`go test ./...` 按包发现测试），因此它们不放在本目录，而是跟随各自源码包：

| 位置 | 覆盖 |
|---|---|
| `internal/{core,infra,app,feature}/<pkg>/*_test.go` / `internal/cli/*_test.go` | 对应包的单元测试（core: `buildinfo`/`contracts`/`errors`/`model`；infra: `cache`/`checksum`/`config`/`ffexec`/`fsatomic`/`lock`/`logging`/`netpolicy`/`output`/`paths`/`platform`；`app`；feature: `archive`/`capabilities`/`completion`/`detect`/`doctor`/`download`/`env`/`install`/`journal`/`provider`（含子包）/`selfupdate`） |
| `internal/<pkg>/*_internal_test.go` | 需要访问包内未导出符号的白盒测试 |
| `internal/<pkg>/*_fuzz_test.go` | fuzz 目标 |
| `cmd/one-more-ffmpeg/{main_test.go,script_test.go}` + `testdata/*.txtar` | CLI 入口与 testscript 脚本测试 |

运行：`mise exec -- go test ./...`、`mise run fuzz`、`mise run quality`。

## 2. 端到端测试（`test/e2e/`）—— 按框架分类

| 路径 | 用途 |
|---|---|
| `test/e2e/test_cli_e2e.py` | CLI 基础命令（version/provider/download/install/env/journal/doctor） |
| `test/e2e/test_envelope_and_core_e2e.py` | 统一 JSON 信封、纯文本拒绝、version/detect/validate/env/journal/doctor 契约 |
| `test/e2e/test_capabilities_e2e.py` | 全量 19 项能力探测、15 类 `--only`、`topic`/`formats`/`format=<name>`、缓存与 `common-args` |
| `test/e2e/test_capabilities_inspect_batch_e2e.py` | `capabilities inspect` 复合参数/滤镜链诊断与 `capabilities batch` 并发批量查询 |
| `test/e2e/test_completion_e2e.py` | 5 种 Shell 动态补全、子命令/标志值补全、安装卸载与 `cmd` 拒绝 |
| `test/e2e/test_lifecycle_e2e.py` | `provider add`、下载/安装安全守卫、`upgrade` 与 `uninstall --installation-id --purge` 闭环 |
| `test/e2e/test_env_real_e2e.py` | 环境变量真实修改（Linux shim/profile、Windows 注册表） |
| `test/e2e/test_update_e2e.py` | 自更新命令（默认 dry-run 检查、stable/prerelease 通道） |
| `test/e2e/helpers.py` | 端到端共享 JSON 信封与错误契约断言工具 |
| `test/e2e/robot/cli.robot` | Robot Framework CLI 流程 |
| `test/e2e/bats/cli.bats` | Bats（Linux shell）流程 |
| `test/e2e/conftest.py` / `pytest.ini` / `requirements.txt` | pytest 配置与 fixture |

运行：`mise run e2e-pytest`、`mise run e2e-robot`、`mise run e2e-all`（pytest + Robot，通过 `uv` 使用 Python 3.15）、`mise run e2e-bats`。

## 3. 测试基础设施（`test/infra/` 与 Docker）

| 路径 | 用途 |
|---|---|
| `test/infra/remote_linux.py` | 通过 SSH 把仓库部署到 Linux 服务器并运行 `go test` + `pytest` + Robot + Bats（`bats-core v1.14.0`）全套 e2e |
| `Dockerfile` / `docker-compose.yml` | 独立 Linux 容器化全新环境 e2e（服务 `e2e-fresh`，Go 1.27 + Python 3.15） |

运行：`mise run e2e-linux-server`（需 `OMF_LINUX_SERVER_INFO` 或本地 `Linux-Server-Info.txt`）；Docker 全新环境可用 `docker compose up --build --abort-on-container-exit --exit-code-from e2e-fresh`。

## 4. 运行产物

`test/e2e/results/`、`__pycache__/`、`.pytest_cache/` 是运行时产物，已在 `.gitignore` 忽略，不提交。

详细 e2e 说明见 [`docs/development/E2E_TESTING.md`](../docs/development/E2E_TESTING.md)。
