# Release v1.3.0-pre9 (Prerelease)

- **发布日期**：2026-12-16
- **类型**：Prerelease（`v1.3.0` 第九批预览版——稳定化与可维护性重构阶段）
- **运行基线**：Windows 10 1809 / Windows Server 2019+ (`x86-64-v2`) · Linux x86_64 (`x86-64-v2`, `glibc >= 2.28`)

---

## 本版重点

### 1. `--verify-play` 全链路审计与修复 + 热缓存零重复抽流
- **修复 `--input` + 缓存命中时的重复 SMB 拉流与误导性日志**：将输入验证拆分为缓存前的轻量门禁（路径校验、SMB2/3 + 认证校验、实时 SMB 网络健康检查）与仅在缓存未命中时执行的 2 秒抽流 / `input_ffprobe` / 1 帧解码体检；缓存命中时直接跳过重复抽流，同时用最新 SMB 健康指标刷新 `input_source.smb_health`。
- **持久化并完整追踪全部校验阶段**：`PreflightCheck` 与 `PreflightFormatProbe` 新增可选 `/v1` 字段 `verify_stages[]`（如 `["ffprobe","decode","ffplay"]`）与 `verify_commands[]`；缓存命中开启 `--log-level trace` 时完整打印 `exec ffmpeg (cached)`、`exec ffprobe (cached)`、`exec ffmpeg (cached) phase=decode` 与 `exec ffplay (cached)`，彻底消除缓存命中日志只见 `ffmpeg` 不见 `ffprobe`/`ffplay` 的误导；`--raw` 人类输出同步展示 `verify: ffprobe -> decode -> ffplay`。
- **补齐独立编码器 `--verify-play` 闭环**：不带 `--format` 的独立探测（如 `--codec libx264 --verify-play`、`--scope hardware --verify-play`）现在复用自适应重试后的真实编码参数与硬件上传滤镜链（`vaapi`/`vulkan`/`d3d12va`），覆盖视频/音频/图像编码器，并完整执行 `verify_encode -> ffprobe -> decode -> ffplay`。
- **`ffprobe` 缺失显式告警**：`verifyFormatOutput` 在缺失 `ffprobe` 时不再静默跳过，改为记录 `OMF-W1002` 警告并将对应条目 `verified` 置为 `false`。
- 预检缓存版本递增至 `preflight-v8`，确保旧缓存自动重建。

### 2. 全面模块化拆分大型业务代码、Go 测试、Python E2E 与配置包
- **17 个超长 Go 业务文件无损拆分为 48 个单一职责文件**，全仓库所有非测试 `.go` 文件均控制在 **≤ 442 行**（对外包与 API 零破坏）：
  - `capabilities/inspect_batch.go` (1503 行) → `inspect_parse.go` / `inspect.go` / `inspect_filter.go` / `batch.go`
  - `capabilities/check_args.go` (1086 行) → `check_args.go` / `check_args_catalog.go` / `check_args_parse.go` / `check_args_analyze.go`
  - `capabilities/parser.go`、`common_args.go`、`capabilities.go` 均按解析/收集/别名职责拆解
  - `preflight/verify.go`、`format.go`、`probe.go`、`adaptive.go`、`input_stage.go`、`preflight.go` 拆为清晰子模块
  - `cli/root.go`、`cli/completion.go`、`cli/capabilities.go`、`env/apply.go`、`completion/completion.go`、`core/model/model.go`、`infra/config/config.go` 全部模块化拆分
- **Go 测试与 Python E2E 同步模块化**：
  - 5 个大型 Go 测试文件（`root_test.go`、`onekey_test.go`、`capabilities_new_test.go`、`preflight_test.go`、`contracts_test.go`）全部拆分至 ≤ 367 行；
  - `test/e2e/conftest.py` 拆为 `fake_ffmpeg.py` + `runner.py` + `conftest.py`；`test_preflight_e2e.py` 拆为 `test_preflight_core_e2e.py` + `test_preflight_format_e2e.py`，并新增 `test_config_toml_e2e.py`。

### 3. 完善 `onemoreffmpeg.config/v1` TOML 配置体系与文档
- 保持 `schema = "onemoreffmpeg.config/v1"` 向后兼容（严格拒绝未知键，`--allow-nonfree` 保持 CLI 专用安全边界），增量补齐 v1.3 全部常用配置节并完整接入 CLI 优先级链（CLI > Env > `config.toml` > 默认值）：
  - `[output]`：`compact`
  - `[network]`：新增 `http3`（与 `OMF_DISABLE_HTTP3` 联动）
  - `[cache]`：`dir`、`enabled`
  - `[capabilities]`：`probe_timeout`、`concurrency`
  - `[preflight]`：`timeout`、`max_parallel`、`verify_play`、`subtitle_mode`、`subtitle_format`、`chunk_size_mib`、`no_hardware` 与 `[preflight.smb]`（`max_rtt_ms`、`max_jitter_ms`、`min_mbps`）
  - `[update]`：`channel`、`refresh_completions`
- 同步重写 [`config.example.toml`](../../../../config.example.toml) 并新增完整配置参考文档 [`docs/reference/CONFIGURATION.md`](../../../reference/CONFIGURATION.md)。

---

## 验证摘要
- 静态与安全门禁：`gofmt`、Windows + Linux (`GOAMD64=v2`) `go vet`、`golangci-lint`（0 issues）、`govulncheck`（0 vulns）、`actionlint`、`goreleaser check` 全部通过；
- 全量 Go 单元测试 + Clang `-race` 竞态检测（0 races）+ WSL2 Linux Go 测试通过；
- Python E2E（`pytest -n 4`：**78 passed, 5 skipped**）+ Robot Framework（**5/5 PASS**）通过；
- 本地真实 FFmpeg（11 类容器冷启实测 + `avi`/`mp4` 冷/热缓存对比 + 真实 SMB 3.1.1 热缓存跳过重复抽流与完整 cached `ffprobe`/`decode`/`ffplay` 追踪日志 + 独立编码器 `--verify-play`）全部验证通过。

---

## 安装与升级

```bash
# 从旧预览版一键升级到 v1.3.0-pre9
one-more-ffmpeg update --prerelease --apply
```
