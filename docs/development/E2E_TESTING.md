# 端到端测试

> 基础环境：PowerShell 7 + coreutils；Linux 服务器信息文件为仓库同级的 `Linux-Server-Info.txt`（由 `OMF_LINUX_SERVER_INFO` 覆盖）
> 工具：mise、uv（Python 3.15）、nox、pytest + pytest-asyncio + pytest-xdist + pytest-timeout + pytest-rerunfailures + pytest-mock + syrupy + pyfakefs + pytest-benchmark + Faker + anyio + hypothesis + pydantic、Robot Framework、Bats 1.14.0（pin）、Go 1.27 + testify + go-internal/testscript + gotestsum + golangci-lint + testcontainers-go（按需子模块）
> 平台：Windows x64 本机 + Linux `amd64`/`arm64` + macOS 14+ Apple Silicon + Docker 全新环境 + GitHub Actions 4 平台 matrix

---

## 1. Windows 本地

```powershell
pwsh -NoProfile -Command '
  $env:CGO_ENABLED="0"; $env:GOOS="windows"; $env:GOARCH="amd64"
  go build -trimpath -o dist/one-more-ffmpeg-windows-amd64.exe ./cmd/one-more-ffmpeg
  $env:OMF_BINARY = (Resolve-Path "dist/one-more-ffmpeg-windows-amd64.exe").Path
  uv run --python 3.15 --with-requirements test/e2e/requirements.txt `
    pytest -c test/e2e/pytest.ini -n 2 -q test/e2e
  uv run --python 3.15 --with-requirements test/e2e/requirements.txt `
    robot --outputdir test/e2e/results/robot test/e2e/robot
'
```

或 `mise run e2e-pytest` / `mise run e2e-smoke` / `mise run e2e-regression` / `mise run e2e-benchmark` / `mise run e2e-robot`（也可通过根目录 `noxfile.py` 运行 `nox -s smoke regression e2e robot benchmark go_test go_lint containers`）。

## 2. Linux 服务器

`test/infra/remote_linux.py` 从 `OMF_LINUX_SERVER_INFO`（默认仓库同级的 `Linux-Server-Info.txt`）读取连接信息；文件与密码不会上传、不会打印。

```powershell
uv run --python 3.15 --with-requirements test/e2e/requirements.txt `
  python test/infra/remote_linux.py check

$env:GOOS="linux"; go build -trimpath -o dist/one-more-ffmpeg-linux-amd64 ./cmd/one-more-ffmpeg
uv run --python 3.15 --with-requirements test/e2e/requirements.txt `
  python test/infra/remote_linux.py all
```

远程流程：SFTP 部署源码与 Linux 二进制到 `/tmp/omf-e2e` → `mise trust` → `go test ./...` → pytest e2e → Robot → Bats。远程使用 mise 提供的 Python 3.15、uv、Go 1.27.x。

## 3. CI

- `.github/workflows/e2e.yml`（`quality-e2e`）：拆分为并行的 `lint`（`gofmt` / `go vet` / `actionlint@v1.7.12` / `goreleaser check` / `golangci-lint@v2.16.0` 含 `gosec`）与 `quality`（`gotestsum@v1.13.0` 跑全量 `go test -count=1 ./...` 含 `testscript` 并上传 JUnit XML、`govulncheck@v1.11.0`、fuzz 短跑，含每周定时巡检）两个独立 Gate；
  `e2e` job（`needs: [lint, quality]`）在 **4 平台矩阵**（`windows-latest`、`ubuntu-latest`、`ubuntu-24.04-arm`、`macos-15`，通过 `actions/setup-go@v7` + `astral-sh/setup-uv@v10.4.2` 直接配置 Go `1.27.x` 与 Python `3.15`）构建 CLI 并跑模块化 pytest 套件（`test/e2e` 自动发现全部 16 个 `test_*.py`，含 `syrupy` 快照、`pyfakefs`、`pytest-mock`、`Faker`，默认 `-m "not benchmark"` 并输出 `--junitxml`）与 Robot（`cli.robot` + `modules.robot`），
  Windows 额外跑带 `OMF_E2E_REAL_ENV=1` 的真实 HKCU 注册表 e2e 及真实 `powershell.exe`/`pwsh.exe` 硬链接管道字符实测；
  Linux 与 macOS 额外跑 pin 到 `v1.14.0` 的 Bats；`workflow_dispatch` 可额外触发远程 Linux server job。
  远程连接信息由仓库 secret `OMF_LINUX_SERVER_INFO` 提供。
- `.github/workflows/release.yml`：tag（或 dispatch 指定已有 tag）触发，校验 release notes 存在、跑全量质量门禁、安装 Anchore Syft `v1.57.2`，通过 `goreleaser/goreleaser-action@v7`（GoReleaser `v2.20.6`）构建并发布 **4 平台**裸二进制 + `.zip`/`.tar.gz` 便携压缩包 + `SHA256SUMS.txt` + SPDX SBOM（`*.spdx.json`），随后由 `actions/attest-build-provenance@v4` 生成构建来源证明。

## 4. Docker 全新环境验证

在有 Docker + Docker Compose 的机器上（例如 Linux CI 服务器）：

```bash
docker compose up --build --abort-on-container-exit --exit-code-from e2e-fresh
```

`Dockerfile` 从 `mirror.gcr.io/library/golang:1.27-bookworm` 构建干净容器，安装 uv + Python 3.15，
从零构建 CLI 并跑 go test + 全量 `test/e2e` pytest 套件（16 个测试文件）+ Robot + Bats；不挂载任何宿主数据目录，
用于证明仓库在全新环境可独立构建与测试。注意不要在 compose 中把 `/tmp` 挂成 tmpfs（默认 noexec 会让 `go test` 失败）。

## 5. 覆盖

- version / 错误对象 / 未知命令 / `--in-detail-usage`；
- 单类能力探测 `--only`；
- 本地 HTTP 模拟的自定义 provider 资产（http/https）；
- uninstall → journal list → journal rollback 恢复安装目录；
- provider list / provider add dry-run；
- env status / doctor；
- detect / validate / capabilities（临时编译 fake FFmpeg trio）；
- install dry-run → apply → LICENSE/锁文件/current → env set dry-run → uninstall；
- 非法 release 拒绝；
- asyncio 并行只读命令；
- Windows junction / Linux symlink 与 shim 路径差异由同一套 pytest 用例覆盖；
- 模块化 pytest 套件（共 16 个 `test_*.py`，涵盖 `test_cli_e2e.py`、`test_envelope_and_core_e2e.py`、`test_capabilities_e2e.py`、`test_capabilities_inspect_batch_e2e.py`、`test_completion_e2e.py`、`test_lifecycle_e2e.py`、`test_update_e2e.py`、`test_track_and_providers_e2e.py`、`test_hardware_e2e.py`、`test_preflight_core_e2e.py`、`test_preflight_format_e2e.py`、`test_config_toml_e2e.py`、`test_async_pipe_and_filters_e2e.py`、`test_audit_matrix_e2e.py`、`test_pyfakefs_and_mock_regression.py`、`test_snapshots_syrupy.py`、`test_benchmarks.py` 等，共享 `fake_ffmpeg.py`、`runner.py`、基于 Pydantic v2 的 `helpers.py` 与 AnyIO 并发封装 `arun_many`）：全部 23 个冻结命令 / 24 个 `/v1` schema、完整 `onemoreffmpeg.config/v1` TOML 配置与优先级覆盖、帮助选项防吞没（含 Hypothesis 属性测试）、`daily`/`stable` 互斥与宿主机目标拦截、Windows NTFS 硬链接 PowerShell 5.1/7 `|` 参数直传、WDDM GPU 去重、`preflight` 状态/标签过滤与 `--verify-play` 阶段及缓存日志追踪、AVS2 10-bit 解码体检归因、`capabilities check-args` 并发校验、`--compact` 与 `jq`/`ripgrep` 真实管道断管测试及错误退出码；
- Go CLI 脚本与集成测试（`cmd/one-more-ffmpeg/testdata/{onekey,common_args,completion,json_contract,provider_list,version}.txtar`、`internal/cli/{onekey,upgrade_uninstall,completion,capabilities_common_args,capabilities_inspect_batch}_test.go`、`internal/app/{onekey,upgrade_uninstall,track,target}_test.go`）：
  覆盖 `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` 完整在线下载与回滚链路、幂等复用与 `--force`、`--variant nonfree` / `--allow-nonfree` 门禁、`upgrade`（`--save-old`/删旧/回滚）、`uninstall --current` / `--installation-id` / `--purge` / `--unset-env`、`common-args`、`inspect`/`batch` 与全命令树 `completion`。

所有测试使用独立临时 `ONE_MORE_FFMPEG_HOME`。基础与能力 E2E 模块中的 `env` 用例只测 dry-run；
`test_env_real_e2e.py` 会真实写入：Linux 通过临时 `HOME` 隔离（shim/`.profile` 写在临时目录），
Windows 通过 `OMF_E2E_REAL_ENV=1` marker 控制的真实 HKCU 注册表写入并在 `finally` 中恢复，CI 的 Windows job 会设置该 marker。
