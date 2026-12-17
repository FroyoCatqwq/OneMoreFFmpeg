# OneMoreFFmpeg v1.2.14

> 发布日期：2026-12-14
> 类型：PATCH（正式稳定版；汇总 `v1.2.14-pre1` 与 `v1.2.14-pre2` 并正式转正 `inspect` / `batch`，同步升级 5-Shell 补全、HTTP 重试、E2E 拆分与 GoReleaser + Syft SBOM 发布体系）

---

## 核心变更

### 1. `capabilities inspect` 与 `capabilities batch` 正式转正 + 严格滤镜参数诊断修复
- **转正去实验化**：移除 `[experimental]` 标注与 JSON `experimental` 字段，稳定契约 `onemoreffmpeg.capability-inspect/v1` 与 `onemoreffmpeg.capability-batch/v1` 正式纳入 v1 冻结体系（21 个命令 / 21 个 `/v1` schema）。
- **修复 `crop=640:480:round=down` / `,round=down` 诊断问题**：
  - 真实 FFmpeg 中 `crop` 不含 `round` 选项（执行会报 `Option not found`），`round=down` 属于 `fps` 滤镜（枚举值 `down = 2`）；
  - 现严格对齐真实 FFmpeg：当滤镜存在未识别具名参数或超界位置参数时，`found` 置为 `false`（人类输出标注 `(invalid parameters)`）、发出 `OMF-W1002` 警告，并**动态查询真实所属滤镜帮助**输出完整枚举含义与修正示例（如 `crop=640:480,fps=15:round=down`）；
  - 正确写法 `-vf yadif,crop=640:480,fps=15:round=down` 返回 `found=true` 并解析 `round=down (enum: down = 2 — round towards -infty)`。
- **全面强化测试**：覆盖多链滤镜、pad/实例名、位置槽位归并、组件/列表联动、`--raw` 开关、全部 6 类 batch 查询、重复查询 `singleflight` 合并、局部失败与 `--fail-fast`。

### 2. `update` 预览版/正式版通道与 `capabilities topic formats` / `format=<name>`
- **`update` 通道管理**：新增 `--prerelease` 与 `--channel stable|prerelease` 及严格 SemVer 2.0.0 比较；稳定版默认仅跟踪正式版，预览版自动跟踪更新预览版或同号正式版。
- **`formats` 主题帮助**：`capabilities topic formats` 提取 `AVFormatContext AVOptions`，`topic format=<name>` / `formats=<name>`（及 `--help-topic`）自动合并 `muxer=<name>` + `demuxer=<name>` 并附带 `#<name>` 官方文档锚点。

### 3. 5 种 Shell 全命令树动态自动补全升级
- 升级 `bash`、`zsh`、`fish`、`pwsh`（PowerShell 7+）与 `powershell`（Windows PowerShell 5.1）动态补全脚本（继续明确拒绝 `cmd` 等未支持 Shell）；
- 落地全命令树统一补全器：补全全部根命令、子命令、叶子命令标志（如 `update` / `doctor` / `resolve` 按 Tab 直接展开参数），以及 `--channel`、`--provider`、`--variant`、`--linkage`、`--target`、`--mode`、`--license-hint`、`--scope`、`--shell`、`--only`/`--list`、`--help-topic`/`--topic`、`--options`、`--common-args`、`--inspect`、`--log-level`、`--github-mirror`、`--installation-id` 的空格分隔与 `--flag=val` 内联值补全。

### 4. 接入 `hashicorp/go-retryablehttp` 与依赖更新
- 引入 `github.com/hashicorp/go-retryablehttp v0.7.8`（封装于 `internal/infra/netpolicy/retry.go`），统一为 `selfupdate`、`provider` 与 `download` 的幂等 `GET`/`HEAD` 请求提供退避重试（绝不重试非幂等请求、context 取消或重定向安全拒绝，多镜像回退保持即时切换）；
- 升级 `github.com/klauspost/compress` 至 `v1.21.0`，补齐 `MPL-2.0` 第三方许可证文本与 `THIRD_PARTY_NOTICES.md`。

### 5. 模块化 E2E 拆分与 GoReleaser v2 + Syft SBOM + CI/mise 升级
- **模块化 E2E**：将 `test_cli_full_e2e.py` 拆分为 `helpers.py`、`test_envelope_and_core_e2e.py`、`test_capabilities_e2e.py`、`test_capabilities_inspect_batch_e2e.py`、`test_completion_e2e.py` 与 `test_lifecycle_e2e.py`。
- **GoReleaser + Syft 发布体系**：接入 `.goreleaser.yaml`（GoReleaser `v2.20.6`）与 `Anchore Syft v1.57.2`，同时产出双平台裸二进制（兼容旧版 `one-more-ffmpeg update` 自更新）、`.zip`/`.tar.gz` 便携压缩包、`SHA256SUMS.txt`、SPDX SBOM（`*.spdx.json`）及 GitHub Build Provenance 证明。
- **CI 与 `mise.toml` 升级**：全部 GitHub Actions 升级至最新版本（`checkout@v7`、`setup-go@v7`、`setup-uv@v10.4.2`、`upload-artifact@v7`、`attest-build-provenance@v4`、`goreleaser-action@v7`），新增 `actionlint@v1.7.12`、`goreleaser check` 与每周定时 `govulncheck` 巡检。

---

## 快速体验示例

```bash
# 1. 复合滤镜链与参数精准解析（正确写法）
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p

# 2. 滤镜参数误用自动诊断与跨滤镜反查（严格对齐真实 FFmpeg）
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480:round=down
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,round=down

# 3. 并发批量查询全部能力类别
one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,decoder=wmv3 "inspect:-vf yadif,crop=640:480"

# 4. 安装或刷新 5-Shell 动态自动补全
one-more-ffmpeg completion install
```

---

## 发布产物与校验

本次发布由 GoReleaser v2 + Anchore Syft 自动构建并附带 GitHub Build Provenance：

- `one-more-ffmpeg-v1.2.14-windows-amd64.exe`（裸二进制，兼容 `update` 自更新）
- `one-more-ffmpeg-v1.2.14-linux-amd64`（裸二进制，兼容 `update` 自更新）
- `one-more-ffmpeg-v1.2.14-windows-amd64.zip`（含 `LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`）
- `one-more-ffmpeg-v1.2.14-linux-amd64.tar.gz`（含 `LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`）
- `SHA256SUMS.txt`（全产物 SHA-256 校验清单）
- `*.spdx.json`（Anchore Syft 生成的 SPDX 2.3 SBOM）

> 本仓库公开 Release 不包含任何 `nonfree` FFmpeg 二进制；详细变更见 [`CHANGELOG.md`](../../CHANGELOG.md)。
