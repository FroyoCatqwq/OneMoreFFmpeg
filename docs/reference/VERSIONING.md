# 版本与发布规范

> 本项目遵循 [Semantic Versioning 2.0.0](https://semver.org/)；发布 tag 使用 `v` 前缀，例如 `v1.3.4`。

## 1. 版本号含义（v1.0 起适用标准 SemVer）

- **MAJOR**：不兼容的 CLI 参数、退出码、JSON schema 或安全默认变化；
- **MINOR**：向后兼容的新命令、新字段、新平台、新 provider 能力；
- **PATCH**：向后兼容的 bug 修复、文档修正、测试与构建修复。

`0.y.z` 阶段（历史）同一 minor 内保证 `onemoreffmpeg.*/v1` 字段只增不改；破坏性变化升 minor。
**v1.0 起**：不兼容变化一律升 MAJOR，`/v1` schema 主版本随 MAJOR 递增（见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) §5）。

## 2. 发布流程

```text
1. 全量质量与测试：gofmt -w .、mise run quality（vet / golangci-lint 含 gosec / test / fuzz）、govulncheck、4 平台原生 e2e（windows-latest / ubuntu-latest / ubuntu-24.04-arm / macos-15；pytest / Robot / Bats）、Docker 全新环境
2. 发布前全量文档对齐核查（强制门禁，见下方 §2.1）：核对所有文档、man 页、JSON Schema、golden 示例与依赖清单是否已对齐当前版本
3. 更新 docs/releases/CHANGELOG.md、docs/releases/{stable|prerelease}/<X.Y>/CHANGELOG.md 与 release-vX.Y.Z*.md，以及本文件 §5 历史表与 docs/development/DEVLOG_AND_RANTS.md
4. 提交至 master；确认 GitHub Actions 4 平台质量门禁全绿后 fast-forward 合并至 stable
5. 在 stable 创建 annotated tag：git tag -a vX.Y.Z -m "vX.Y.Z"
6. 推送 stable 与 tag
7. 打 tag 触发 .github/workflows/release.yml：构建 4 平台二进制与便携压缩包、SHA256SUMS、Syft SBOM、provenance
8. 校验 release 资产、checksum、文档外链 HTTP 200，确认无 nonfree 二进制
```

### 2.1 发布前文档对齐核查清单（每版本必检）

每次打 tag 发布新版本前，必须对照代码实现逐项核对以下文件，确保无过时版本号、过时命令/能力计数、旧依赖或语义漂移：

- **入口与安全**：`README.md`、`SECURITY.md`、`THIRD_PARTY_NOTICES.md`（与 `go.mod` / `go list -m all` 逐项核对）、`docs/README.md`；
- **用户指南与示例**：`docs/guides/{HOWTO,INSTALL,USAGE,INTEGRATION,MIGRATION}.md`、`examples/external-caller/README.md`、`internal/cli/usage.go`（`--in-detail-usage`）；
- **权威契约与参考**：`docs/reference/{CLI_SCHEMA,CAPABILITIES,ERROR_CODES,PROVIDERS,CUSTOM_URL_SPEC,DETECTION_AND_VALIDATION,ENVIRONMENT,PLATFORM_ENVIRONMENT,SYSTEM_REQUIREMENTS,VERSIONING}.md` 与 `docs/reference/man/one-more-ffmpeg.1`；
- **Schema 与黄金示例**：`docs/reference/schemas/contract.schema.json`、`docs/reference/schemas/README.md`、`docs/reference/schemas/examples/*.json`（并通过 `go test ./internal/core/contracts/...` 验证）；
- **开发与测试文档**：`docs/development/{ARCHITECTURE,E2E_TESTING,TECHNICAL_NOTES}.md`、`docs/development/adr/0002-dependencies.md`（§8 权威依赖表）、`test/README.md`；
- **发布说明与链接**：`docs/releases/CHANGELOG.md`、`docs/releases/{stable|prerelease}/<X.Y>/CHANGELOG.md` 与 `docs/releases/{stable|prerelease}/<X.Y>/release-vX.Y.Z*.md`，确认无断链或指向已删除旧发布文档的引用。

## 3. 产物命名

由 `.goreleaser.yaml` + Anchore Syft 生成并附带 GitHub Build Provenance：

```text
one-more-ffmpeg-vX.Y.Z-windows-amd64.exe
one-more-ffmpeg-vX.Y.Z-linux-amd64
one-more-ffmpeg-vX.Y.Z-linux-arm64
one-more-ffmpeg-vX.Y.Z-darwin-arm64
one-more-ffmpeg-vX.Y.Z-windows-amd64.zip
one-more-ffmpeg-vX.Y.Z-linux-amd64.tar.gz
one-more-ffmpeg-vX.Y.Z-linux-arm64.tar.gz
one-more-ffmpeg-vX.Y.Z-darwin-arm64.tar.gz
SHA256SUMS.txt
*.spdx.json
```

## 4. 兼容性

- CLI 人类输出可调整；`--json` 字段以 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) 为准；
- 错误码编号不复用、不改变语义；新增错误码必须更新注册表与文档；
- 数据目录布局与 journal schema 变化必须升 MAJOR，并提供迁移/回滚说明（见 [`MIGRATION.md`](../guides/MIGRATION.md)）；
- 外部集成只依赖 CLI 契约，见 [`INTEGRATION.md`](../guides/INTEGRATION.md)。

## 5. 历史

| 版本 | 日期 | 说明 |
|---|---|---|
| v0.6.0 | 2026-11-13 | 首个公开 release：Phase 1–5、审查修复、e2e |
| v0.7.0 | 2026-11-14 | 全局事务锁、系统级作用域与显式提权授权、doctor --strict、Windows symlink 回退 |
| v0.8.0 | 2026-11-14 | Phase 6 契约冻结 + 外部调用示例、解压加固、shim 回滚/下载清理修复 |
| v0.9.0 | 2026-11-14 | Phase 1–6 收口：修完 P1-4a / P2-2 / P2-3 / P2-4 / P2-5（历史版本，Release 与文档已撤回） |
| v1.0.0 | 2026-11-16 | 首个稳定版：Phase 1–7 完成、完整 CI 门禁与 release 自动化（历史版本，Release 与文档已撤回） |
| v1.0.1 | 2026-11-17 | Bugfix：全项目源码审计后修复 CLI 契约绕过、token 泄露、重定向降级、GitHub 分页、doctor 假二进制、flag 互斥等缺陷（历史版本，Release 与文档已撤回） |
| v1.0.2 | 2026-11-17 | Bugfix：嵌套 help 契约绕过、锁文件符号链接风险、参数校验、checksums 查找、分页 nil ctx、文档错漏（历史版本） |
| v1.0.3 | 2026-11-18 | Bugfix：全量审查核心包后修复 4 个潜在 bug（emit-trio-lock reuse、能力缓存 W1001、days 溢出、Linux PATH 大小写）（历史版本） |
| v1.1.0 | 2026-11-18 | 首个 MINOR：新增 `update` 自更新命令与下载进度条；独立 output/cache 层；slog+tint 日志接入业务层；能力缓存跨进程锁；进度条 TTY/CI/JSON/Pipe 自适应（历史版本） |
| v1.1.1 | 2026-11-18 | Bugfix：自更新失败可靠恢复、进度四态语义、缓存统一存储、严格 SemVer 校验（历史版本） |
| v1.1.2-pre1 | 2026-11-18 | 预发布：全量审查后修复 16+ bug；自定义 URL 支持 http；引入 go-github/testscript；依赖全量更新（历史版本） |
| v1.1.2-pre2 | 2026-11-20 | 预发布：第二轮细致修复（update --recover 死代码/状态机、fetch panic、下载 symlink、锁一致性等）+ 文档/CI 一致性（历史版本） |
| v1.1.2-pre3 | 2026-11-21 | 预发布：新增默认 official provider（FFmpeg-Builds latest 快照，gpl/static/x86_64，数据驱动命名规则，README 链接提示）（历史版本） |
| v1.1.2-pre4 | 2026-11-20 | 预发布：自定义 URL 目录模式（命名规则/latest.txt/checksum.sha256/TLS 策略），三款官方最新服务器实测（历史版本） |
| v1.1.2 | 2026-11-21 | 正式版：修复预发布审查发现的 release-line 大小写、Rules 逐字段覆盖、GHE base、digest/nonfree 等问题；全量文档更新（历史版本） |
| v1.2.0 | 2026-12-07 | MINOR：Go 1.27 现代化重构、`internal/` 分层整理、`encoding/json/v2` 与质量门禁对齐 |
| v1.2.1 | 2026-12-07 | PATCH：修复 `resolve` 默认目标识别并新增实验性 `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` |
| v1.2.2 | 2026-12-07 | PATCH：全量审查修复 Windows 注册表/Junction、多段 tar 安装、shim 注入防护、selfupdate 状态机与并发/缓存缺陷，集成 `vbauerster/mpb/v8` 与增强版 `uninstall` |
| v1.2.3 | 2026-12-08 | PATCH：全局 `--raw` 开关、全命令默认人类可读输出、修复 `--help-topic` 全量探测、扩展 18 项能力与快捷子命令、多版本交互/CI指引、多 Shell 环境变量集成 |
| v1.2.4 | 2026-12-08 | PATCH：`capabilities` 完整可读标志与 FFmpeg 官方文档链接、HTTP/SOCKS5 代理与 `gh-proxy` 加速回退、修复 Linux `.tar.xz` 256 MiB 字典解压与 POSIX shim 去重、`one-key-*` 转正（别名 `one-install`/`one-uninstall`） |
| v1.2.5 | 2026-12-09 | PATCH：调用 FFmpeg 时展示可复现命令、全量代码审查修复 3 级受管目录发现 / `ONE_MORE_FFMPEG_PROXY` 优先级 / `NO_PROXY` 端口匹配 / `ca_path` 下载透传 / `update --apply` 超时与只读默认 / `official` ID 保留 / `--quiet` 进度抑制，全量文档对齐 |
| v1.2.6 | 2026-12-09 | PATCH：调用 FFmpeg 命令行改为默认不展示而在开启日志时输出、`parseHelpTopic` 解析缩进枚举/标志可选值 `values` 并修复滤镜无 `-` AVOptions、`docs:` 链接按 `<kind>=<name>` 自动附带锚点、新增常用参数查询解析（`capabilities options` / `basic`/`common`/`long`/`full` + `--match`） |
| v1.2.7 | 2026-12-09 | PATCH：`capabilities --raw` 对 `pix-fmts`/`sample-fmts`/`layouts` 展示完整 FFmpeg 原生表格（含图例、列头及 `--match`/`--flags` 保表头过滤与 `list-v2:` 缓存持久化，JSON v1 契约不变），修复 Windows 受限沙盒 NTFS junction `ERROR_UNTRUSTED_MOUNT_POINT` 遍历校验与自动回退 |
| v1.2.8 | 2026-12-10 | PATCH：`pix-fmts`/`sample-fmts`/`layouts` 默认人类输出无需 `--raw` 即可直接展示含图例、列头、分隔线与可读解释的完整表格（加 `--raw` 输出 FFmpeg 原始表）。 |
| v1.2.9 | 2026-12-10 | PATCH：新增 `capabilities common-args <-arg>` 常用 FFmpeg 参数查询（带 `-` 直传、严格单参数、支持 `--help-topic` 与流限定符/别名拆解，兼容冻结 JSON v1 契约）。 |
| v1.2.10 | 2026-12-10 | PATCH：新增 `completion` 动态自动补全（仅支持 `bash`/`zsh`/`fish`/`pwsh`/`powershell`，拒绝 `cmd`）与当前 Shell 自动检测一键安装（`completion install` / `detect` / `uninstall`）。 |
| v1.2.11 | 2026-12-10 | PATCH：`capabilities common-args` 支持 `[-args1|-args2]` 多参数列表查询（仍拒绝 `-vf yadif` 复合表达），`update` 新增更新日志与 Release 引导链接（历史版本） |
| v1.2.12 | 2026-12-13 | PATCH：完善 `uninstall --installation-id`（双 ID 识别、`--purge` 彻底删除、非 `current` 环境保护与动态补全）并新增 `upgrade` FFmpeg 自更新命令（默认删旧、`--save-old` 保留上一版本）（历史版本） |
| v1.2.13 | 2026-12-14 | PATCH：新增 `ffmpeg -hide_banner -formats` 能力探测（19 项 / 15 类单列表）、除 `-buildconf` 外所有 FFmpeg 调用统一附加 `-hide_banner`、修复 `capabilities buildconf` 引号含空格与多 flag 同行解析缺陷、升级 Go 依赖与 Python 3.15 / CI 工具链至最新版本。详见 [`release-v1.2.13.md`](../releases/stable/1.2/release-v1.2.13.md) |
| v1.2.14-pre1 | 2026-12-14 | PRERELEASE：新增主程序 `update` 预览版/正式版通道支持（`--prerelease` / `--channel stable\|prerelease`、严格 SemVer 2.0.0 比较）以及 `capabilities topic`/`--help-topic` 对 `formats` 与 `format=<name>` / `formats=<name>` 的查询支持。详见 [`release-v1.2.14-pre1.md`](../releases/prerelease/1.2/release-v1.2.14-pre1.md) |
| v1.2.14-pre2 | 2026-12-14 | PRERELEASE：新增 `capabilities inspect`（复合参数与滤镜链解析）与 `capabilities batch`（全能力并发批量查询），引入 `mattn/go-shellwords` 与 `singleflight`。详见 [`release-v1.2.14-pre2.md`](../releases/prerelease/1.2/release-v1.2.14-pre2.md) |
| v1.2.14 | 2026-12-14 | PATCH：`capabilities inspect` 与 `batch` 转正并修复滤镜非法参数判定与跨滤镜反查（如 `crop=640:480:round=down` → `fps.round=down`）、5 种 Shell 动态自动补全全面扩展至全命令树与参数值、集成 `hashicorp/go-retryablehttp` 幂等重试、拆分模块化 E2E 测试、接入 GoReleaser v2 + Syft SPDX SBOM + `actionlint` 并升级全部 GitHub Actions 与 `mise.toml`。详见 [`release-v1.2.14.md`](../releases/stable/1.2/release-v1.2.14.md) |
| v1.3.0-pre1–pre11 | 2026-12-15 – 2026-12-17 | PRERELEASE：11 个迭代预览版，陆续验证 `hardware`、`preflight`、`capabilities check-args`、格式别名与 `--flags`、SMB2/3 预检、HTTP/3 与断点续传、全量 TOML 配置与跨平台管道加固。详见 [`prerelease/1.3/CHANGELOG.md`](../releases/prerelease/1.3/CHANGELOG.md) |
| v1.3.0 | 2026-12-17 | MINOR 正式版：`hardware` 与 `preflight` 正式转正（23 个冻结命令 / 24 个 `/v1` schema），升级 `x86-64-v2` + `glibc >= 2.28` + Win10 1809/Server 2019+ 基线，完成 Windows 管道查询容错、Preflight 分级内容指纹、`flags_filter` 严格校验、`format_aliases` 分层重构、GPU 分类置信度与验证阶段语义、全模块测试框架升级（`testscript`/`testcontainers-go`/`gotestsum`/`syrupy`/`pyfakefs`/`pytest-mock`/`pytest-benchmark`/`Faker`/`nox`/Robot）与发布文档分目录规范化。详见 [`release-v1.3.0.md`](../releases/stable/1.3/release-v1.3.0.md) |
| v1.3.1 | 2026-12-17 | PATCH 正式版：修复 `capabilities` 对 `-s` 等隐藏 CLI 参数的识别并支持 `topic -s` 自动路由；新增 `linux/arm64` 与 macOS 14+ Apple Silicon（`darwin/arm64`）全链路构建与测试（含 VideoToolbox 与 `smbutil` SMB2/3 探测）；新增独立 DOM 解析包驱动的 `martin-riedl` provider 与多包合并安装；新增实验性 `--track stable` 上游稳定版与 `daily`/`stable` 互斥切换。详见 [`release-v1.3.1.md`](../releases/stable/1.3/release-v1.3.1.md) |
| v1.3.2 | 2026-12-17 | PATCH 正式版：将 `daily`/`stable` 轨道互斥拦截前移至网络下载前（`install`/`one-install` 直接返回 `OMF-E7001`，仅 `upgrade --track` 可切换并在下载前明示）；强化 `install`/`one-install`/`upgrade` 宿主机 OS/架构与内置 provider 硬校验（跨平台目标在下载前直接返回 `OMF-E3003`）。详见 [`release-v1.3.2.md`](../releases/stable/1.3/release-v1.3.2.md) |
| v1.3.3 | 2026-12-18 | PATCH 正式版：Windows `hardware` 接入 WDDM `D3DKMT` 内核级查询，精准识别并过滤 IDDCX 间接显示/纯显示适配器并按物理 PCI BDF / LUID 去重（消除 RTX 4060/GTX 1660 Ti 重复识别）；Windows 受管别名改用原生 NTFS `one-more-ffmpeg.exe` 硬链接替代 `.cmd`（非 NTFS 回退 `.cmd`，`update --apply` 自动同步），彻底解决 PowerShell 5.1/7 传 `|` 参数被 `cmd.exe` 截断报错；`capabilities common-args` 同步兼容逗号多参数写法 `[-bufsize,-crf]`。详见 [`release-v1.3.3.md`](../releases/stable/1.3/release-v1.3.3.md) |
| v1.3.4 | 2026-12-18 | PATCH 正式版：安全审计加固 Windows 受管别名（`.exe` 硬链接 / `.cmd` 垫片）目录锚定、符号链接/Junction 阻断、执行前实时文件身份核验（`OMF-E6007`）与原子非覆写 `os.Link`；非 NTFS 卷回退 `.cmd` 显式输出 `OMF-W1005` 告警与准确操作摘要；澄清自定义 URL 完整性校验与多租户 SSRF 边界。详见 [`release-v1.3.4.md`](../releases/stable/1.3/release-v1.3.4.md) |
