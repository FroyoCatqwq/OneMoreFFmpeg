# 端到端测试

多平台与多框架 E2E 测试执行指南。

- **测试入口矩阵**：`test/README.md`
- **容器测试说明**：`test/containers/README.md`
- **覆盖平台**：Windows x64、Linux `amd64`/`arm64`、macOS 14+ Apple Silicon、Docker 全新环境与 GitHub Actions 4 平台矩阵。

## 1. Windows 本地运行

```powershell
pwsh -NoProfile -Command '
  $env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"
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
  - `e2e`（4 平台矩阵：`windows-latest`、`ubuntu-latest`、`ubuntu-24.04-arm`、`macos-15`）：运行全部 17 个 pytest 模块与 Robot Framework。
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

容器内完整运行 `go test`、全部 17 个 pytest 模块、Robot 与 Bats。

注意：不要在 compose 中将 `/tmp` 挂载为 `noexec` 的 tmpfs，否则会导致 `go test` 失败。

## 5. 测试覆盖范围

### Python E2E（`test/e2e/`，共 17 个 `test_*.py`）

- **契约与核心命令**：`version`、错误信封、契约 v2（`omf.*/v2`）、`detect`、`validate`、`doctor`、`env`、`journal`、`provider`、`update`、`completion`。
- **能力探测与预检**：19 项能力、`inspect` / `batch` / `check-args`、`hardware`（含 WDDM GPU 去重）、`preflight`（格式/编码器/字幕/封面图/缓存）。
- **动态属性测试（`test_dynamic_pbt_faker_e2e.py`）**：结合 `omf-docgen -mode cli-tree`、`hypothesis` 与 `Faker`，随机生成命令参数与 `--where` AST，验证集合代数、`json == ndjson` 等价性、分页与防 panic。
- **JSON-RPC 2.0 服务与客户端（`test_rpc_server_client_e2e.py`）**：覆盖本地 IPC（Named Pipe / UDS）与明文 HTTP/1.1+h2c、`--insecure-http` 与 `OMF-W1008`、CORS、batch/notification、NDJSON 流式执行、24 并发混合背压、半关闭断连与 macOS 客户端限制。
- **平台与管道回归**：Windows NTFS 硬链接 `|` 参数直传、`jq` / `ripgrep` 断管处理、`syrupy` 快照与 `pyfakefs` 回归。

### Go 单元与集成测试

- `internal/rpc/server_client_test.go`：并发限流、背压、客户端中途断连取消、畸形大包与优雅退出。
- `internal/core/contractv2/filter_dynamic_pbt_test.go` & `internal/cli/dynamic_cli_pbt_test.go`：基于 `rapid` 的命令树与 `--where` 属性测试。
- `cmd/one-more-ffmpeg/testdata/*.txtar`：`testscript` 端到端脚本测试。

## 6. 隔离规则

- 所有测试均使用独立临时 `ONE_MORE_FFMPEG_HOME`，不污染宿主环境。
- 常规用例中的 `env` 仅测 dry-run；真实写入由 `test_env_real_e2e.py` 单独隔离并在 `finally` 中恢复。
