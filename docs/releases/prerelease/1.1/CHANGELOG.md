# OneMoreFFmpeg 1.1.x 预览版（Prerelease）更新日志

> 所属通道：`prerelease` · 分支系列：`1.1.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md)

## [1.1.2-pre4] — 2026-11-20

新功能：自定义 URL 目录模式（静态文件托管，不锁死版本）。

### Added
- `internal/customurl`：`naming`（7 字段文件名解析/生成/枚举校验）、`checksum`（checksum.sha256 推导+严格解析）、`latest`（纯文本 latest.txt）、`urlpolicy`（TLS≥1.2、可选 CA、重定向链防降级）。
- `provider add --mode directory --name <软件名>`：URL 指向目录（无需文件名），resolve 时读 latest.txt / `--release-line`，按命名规则生成资产名与同目录 checksum.sha256。
- 三款服务器官方最小配置与来源说明：`docs/deployment/`（httpd 2.4.71 / nginx 1.30.7 / Caddy 2.11.9，均官方最新版实测）。
- 规范文档：[`CUSTOM_URL_SPEC.md`](../../../reference/CUSTOM_URL_SPEC.md)。

### Changed
- 契约放宽：`release` 允许单独 `checksums_url`（checksum.sha256 不做自身校验）。
- config 新增 `[network] ca_path`（可选私有 CA）。
- 明确不支持 7z（Go 标准库无原生支持、无稳定依赖）、不做 SSRF 过滤。

## [1.1.2-pre3] — 2026-11-21

新功能：默认 FFmpeg-Builds 官方 latest 快照 provider。

### Added
- **official provider（默认）**：
  - `resolve` 不带 `--provider` 时查询 FFmpeg-Builds/FFmpeg-Builds 的 `latest` release，按可配置命名规则选资产。
  - 默认 `master` 快照 / `gpl` / `static` / x86_64（win64、linux64）。
- 命名规则数据驱动：集中在 `internal/provider/official` 的 `Rules` 结构（Owner/Repo/Tag/AssetTemplate/TargetDir/Extensions/SnapshotLine/StableLinePattern），上游改名只需改数据不改逻辑。
- 系统要求提示：resolve 结果给出上游 README 链接（不解析 README 内容，避免上游改版导致解析失败）。
- `provider list` 显示内置 official + 自定义 provider。

### Changed
- 稳定版（`n*`）明确拒绝（`OMF-E3004`），待其命名规则确定后再支持；非 x86_64 架构拒绝（`OMF-E3003`）。
- 自定义 URL provider 保留为可选补充（支持 http/https）。

## [1.1.2-pre2] — 2026-11-20

预发布版本：第二轮细致排查后修复更深层 bug，并补文档/CI 一致性。

### Fixed
- **自更新崩溃恢复**：
  - `Recover()` 此前是死代码（CLI 无入口），且把 `replaced`（新二进制已就位）误判为需回滚；
  - 现接线 `update --recover`，并修正状态机（`replaced` 提交新版本、`backup_created` 才回滚）。错误消息指向恢复命令。
- **panic**：`fetchURL` 在检查 `url.Parse` 错误前解引用 `parsed`，畸形 URL（控制字符/坏转义）会 panic；现先判错。
- **TOCTOU**：下载缓存版本目录新增符号链接防护（此前 archive/install/journal 有、download 缺）。
- **重试配置**：`[network] max_attempts` 通过 retry transport 真正作用于 go-github 自更新查询（此前死配置）。
- **竞态/隔离**：
  - progress terminal state 读写锁；testscript 隔离 Windows `LOCALAPPDATA`；
  - cache 读写统一使用同一把 `lockedfile` 锁（`<path>.lock`），消除锁不一致。
- `doctor --help`/内置 usage 修正退出码描述并补 `--strict`；usage 补 `update --recover`。

### Changed
- CI pin `govulncheck@v1.10.0`（此前 `@latest` 不可复现）。
- 文档一致性：依赖清单/版本（THIRD_PARTY_NOTICES、ADR-0002）、`channel=daily`、命令数 18、`update.example.json`、schema `$id`、E1001 多语义、E2E 测试描述。

## [1.1.2-pre1] — 2026-11-18

预发布版本：全量审查后修复 16+ 项 bug/缺陷，并引入 go-github 与 testscript。

### Security / Correctness
- 自更新读取 `[network] github_api` / `max_attempts` 配置（此前为死配置）；URL 校验拒绝 userinfo、重定向禁止 https→http 降级；digest 校验完整 hex。
- 自定义 URL（provider add / asset_url / checksums_url / download / resolve）**允许 http 与 https**，便于自建镜像服务器；

  仍拒绝 URL 内嵌凭据，禁止 https→http 重定向降级。
- checksums 抓取真正使用 `Resolver.Timeout` / `MaxRedirects`（此前硬编码 30s）。
- `provider add --json` dry-run 输出规范化后的 provider ID，与 `--apply` 一致。
- `env rollback` / `journal rollback` 缺 `--journal` 返回 `E6005`（对齐文档），不再误报用法错误。
- release pin 契约只接受 `channel=daily`（无内置 provider 后 stable catalog 已移除）。
- 进度渲染终态读取加锁，消除 `Close()` 与 `Complete()/Fail()` 的竞态；journal ID 回退防跨天碰撞。

### Added / Refactor
- 引入 `github.com/google/go-github/v93` 并用于自更新的 GitHub Releases 查询（为将来从 GitHub 获取 FFmpeg release 资产打基础）。
- 引入 `github.com/rogpeppe/go-internal/testscript`，新增 `cmd/one-more-ffmpeg/testdata/*.txtar` 脚本化 CLI 测试（version / provider list / JSON 契约）。
- 移除死依赖 `sethvargo/go-retry` 与空导入保活文件；`provider list` variants 与 resolve 校验统一为 `gpl/lgpl/nonfree`。
- 清理已删除 flag 的 argv 扫描表；`takesValue` 不再包含 release 时代 flag。
- 所有依赖更新至最新版本（直接依赖 + 间接依赖）。
- 文档：清理 README/man/CLI_SCHEMA 中内置 provider 与 released 命令残留；修正 http URL 说明。
