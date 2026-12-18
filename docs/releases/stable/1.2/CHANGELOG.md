# OneMoreFFmpeg 1.2.x 正式版更新日志

> 所属通道：`stable` · 分支系列：`1.2.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md)

## [1.2.14] — 2026-12-14

`v1.2.14` 正式版：汇总 `v1.2.14-pre1` / `v1.2.14-pre2` 的全部新能力并将 `capabilities inspect` 与 `capabilities batch` 正式转正，
修复滤镜非法参数判定与跨滤镜反查（如 `crop=640:480:round=down` → `fps.round=down`）、全面升级 5 种 Shell 全命令树动态自动补全、引入 `hashicorp/go-retryablehttp` 幂等重试、拆分模块化 E2E 测试，
并接入 `GoReleaser v2` + `Anchore Syft` SPDX SBOM + `actionlint` 及最新 GitHub Actions / `mise.toml` 工具链。

### Added
- **主程序 `update` 预览版与正式版通道支持**（自 `v1.2.14-pre1` 纳入）：
  - 严格 SemVer 2.0.0 比较（`X.Y.Z` 与 `X.Y.Z-<prerelease>`，同号正式版 > 预览版），支持 `--prerelease` 与 `--channel stable|prerelease`；

    `onemoreffmpeg.update/v1` 新增可选 `channel`、`prerelease` 字段。
- **`capabilities topic` / `--help-topic` 支持 `formats` 与 `format=<name>` / `formats=<name>`**（自 `v1.2.14-pre1` 纳入）：
  - `topic formats` 提取 `AVFormatContext AVOptions`；

    `topic format=<name>` 自动合并 `muxer=<name>` 与 `demuxer=<name>`，附带 `#<name>` 文档锚点。
- **正式版 `capabilities inspect`（别名 `expr`）与 `capabilities batch`**（自 `v1.2.14-pre2` 转正）：
  - 移除 `[experimental]` 标记与 JSON `experimental` 字段，
    源码整理至 `internal/core/model/capability_inspect_batch.go`、`internal/feature/capabilities/inspect_batch.go` 与 `internal/cli/capabilities_inspect_batch.go`；
  - `capabilities inspect` 支持复合 FFmpeg 参数/滤镜链解析（`mattn/go-shellwords v1.0.17` 安全分词、多链/pad/实例名、位置槽位归并、枚举值精确匹配、`-c:*`/`-f`/`-bsf:*`/`-pix_fmt`/`-hwaccel` 联动）；
  - `capabilities batch` 支持全能力并发批量查询（位置速写、显式前缀、可重复标志，`errgroup` + `singleflight` 并发去重保序，支持 `--match`/`--flags`/`--fail-fast`）。
- **5 种 Shell 全命令树动态自动补全全面扩展**：
  - 升级 `bash` / `zsh` / `fish` / `pwsh`（PowerShell 7+） / `powershell`（Windows PowerShell 5.1）动态补全脚本，始终传递当前待补全词（含空格后空词）；
  - 在 `internal/cli/completion.go` 引入统一 `prepareCompletionArgs` 与 `smartShellComplete`，
    全自动覆盖全部子命令、叶子命令标志、`--flag <value>` 与 `--flag=val` 内联值补全（`--channel`、`--provider`、`--variant`、`--linkage`、`--target`、`--mode`、`--license-hint`、`--scope`、`--shell`、`--only`/`--list`、`--help-topic`/`--topic`、`--options`、`--common-args`、`--inspect`、`--log-level`、`--github-mirror`、`--installation-id` 等）。
- **集成 `hashicorp/go-retryablehttp v0.7.8` 幂等 HTTP 重试**：
  - 在 `internal/infra/netpolicy/retry.go` 统一封装 `WrapRetryClient`（仅重试幂等 `GET`/`HEAD` 瞬时网络/5xx/429 错误，绝不重试非幂等请求、context 取消或重定向安全策略拒绝），
    接入 `selfupdate`、`provider` 与 `download`（多镜像回退场景保持即时切镜）；

    同步将 `klauspost/compress` 升级至 `v1.21.0` 并补齐 `MPL-2.0` 许可证声明。
- **发布与 CI 供应链升级（GoReleaser v2 + Anchore Syft + actionlint）**：
  - 新增 `.goreleaser.yaml`，
    由 `goreleaser/goreleaser-action@v7`（`v2.20.6`）+ `Anchore Syft v1.57.2` 统一产出双平台裸二进制（100% 兼容旧版 `update` 自更新）、`.zip`/`.tar.gz` 压缩包、`SHA256SUMS.txt`、SPDX SBOM（`*.spdx.json`）与 `actions/attest-build-provenance@v4` 构建来源证明；
  - 升级 `.github/workflows/{e2e,release}.yml` 全部 Actions 至最新版本（`checkout@v7`、`setup-go@v7`、`setup-uv@v10.4.2`、`upload-artifact@v7`、`attest-build-provenance@v4`、`goreleaser-action@v7`），
    新增 `actionlint@v1.7.12`、`goreleaser check` 与每周定时 `govulncheck` 巡检；

    同步升级 `mise.toml`（新增 `test`/`vet`/`race`/`vuln`/`workflow-lint`/`goreleaser-check`/`goreleaser-snapshot`）。

### Changed
- **拆分模块化 E2E 测试套件**：将原先 683 行的 `test/e2e/test_cli_full_e2e.py` 拆分为 `helpers.py`、`test_envelope_and_core_e2e.py`、`test_capabilities_e2e.py`、`test_capabilities_inspect_batch_e2e.py`、`test_completion_e2e.py` 与 `test_lifecycle_e2e.py`，
  并在 `mise.toml`、CI、`Dockerfile` 与 `test/infra/remote_linux.py` 启用 `test/e2e` 自动发现。

### Fixed
- **修复 `capabilities inspect` 滤镜非法参数仍返回 `found=true` 且缺少跨滤镜提示的缺陷**：
  - 严格对齐真实 FFmpeg 行为：当滤镜收到其不支持的参数（如 `crop=640:480:round=down`，真实 FFmpeg 会报错 `Error applying option 'round' to filter 'crop': Option not found`）或位置参数超界时，
    将顶层与条目 `found` 置为 `false`（人类输出标注 `(invalid parameters)`）、发出 `OMF-W1002` 警告，
    并动态查询真实所属滤镜（如 `fps` 的 `round <int>` 与枚举 `down = 2 — round towards -infty`）给出可直接执行的修正建议（如 `crop=640:480,fps=15:round=down`）；
  - 同步增强误用 `,` 分隔场景（如 `-vf yadif,crop=640:480,round=down` / `-vf fps=15,round=down`）动态附带真实枚举值说明。

## [1.2.13] — 2026-12-14

新增 `ffmpeg -hide_banner -formats` 能力探测（全量 19 项 / 15 类单列表）、除 `-buildconf` 外全部 FFmpeg 调用统一附加 `-hide_banner`、修复 `capabilities buildconf` 引号含空格与多 flag 同行解析 Bug，
并升级 Go 依赖、Python 3.15 与 CI 工具链至最新版本。

### Added
- **新增 `formats` 能力探测（`ffmpeg -hide_banner -formats`）**：
  - 在 `internal/core/model`、`internal/feature/capabilities`、
    `internal/cli` 与 `internal/core/contracts` 新增 `formats` 单列表类别（快捷子命令 `capabilities formats`、别名 `format`、`capabilities list formats`、`capabilities --only formats`，并纳入全量 `capabilities` 19 项探测的 `formats[]` 与 `commands["-formats"]`）；
  - 复用 `decodeFormatFlags` 将 `D`/`E`/`d`（含 `D d <device>` 空格分隔行）展开为完整可读标签（`Demuxing supported`、`Muxing supported`、`Is a device`），
    文档链接映射至 `https://ffmpeg.org/ffmpeg-formats.html`。

### Changed
- **除 `-buildconf` 外，所有 FFmpeg 调用统一附加 `-hide_banner`**：
  - 统一在 `capabilities`（除 `-buildconf` 外的全部 18 个探测与 `-h [topic]` 帮助命令）、`detect`（`-version` / `-L`）、
    `doctor`（三件套 `-version`）与 `install`（`ffmpeg` / `ffprobe` `-version` 校验）调用中传入 `-hide_banner`；

    `-buildconf` 显式保持不加 `-hide_banner`；
  - 能力缓存规格升级至 `capability-commands-v9`，确保旧缓存自动失效刷新。
- **升级 Go 依赖、Python 版本与 CI 工具链至最新版本**：
  - 基于 Go `1.27.5` 升级全部 Go 模块至最新版本（`urfave/cli/v3` `v3.15.2`、`go-pretty/v6` `v6.9.6`、`mattn/go-runewidth` `v0.0.33`、`golang.org/x/sys` `v0.51.0`、`golang.org/x/text` `v0.45.0`、`golang.org/x/tools` `v0.54.0`），
    同步更新 `THIRD_PARTY_NOTICES.md`；
  - E2E 与 Docker / `mise.toml` / CI 环境 Python 版本升级至 `3.15`，质量门禁工具升级至 `golangci-lint@v2.16.0` 与 `govulncheck@v1.11.0`（含 `actions/setup-go` `check-latest: true`）。

### Fixed
- **修复 `capabilities buildconf` 对含空格引号参数与多 flag 同行的解析缺陷**：
  - 在 `internal/feature/capabilities/parser.go` 新增 Shell 引号感知分词 `splitBuildConfTokens` 与外层引号清理 `unquoteBuildConfValue`；
  - 修复 `--extra-libs='-lgomp -ldl'` 被 `strings.Fields` 拆成 `--extra-libs`（`'-lgomp`）与错误条目 `-ldl'` 的问题，
    现正确解析为单条 `--extra-libs`（值 `-lgomp -ldl`，`--raw` 保留 `    --extra-libs='-lgomp -ldl'`）；
  - 修复同行多 flag（如 `    --pkg-config=pkg-config --cross-prefix=x86_64-ffbuild-linux-gnu-`）在 `--raw` 输出中整行重复出现两次的问题，每个条目现各自持有独立干净的原始行。
- **修复自定义目录模式 URL 拼接安全告警（`gosec G125`）**：在 `internal/feature/provider/directory.go` 中对 `base.JoinPath` 的路径段统一执行 `url.PathEscape`。

## [1.2.12] — 2026-12-13

完善 `uninstall --installation-id`（双 ID 识别、`--purge` 彻底删除、非 `current` 环境保护与动态补全）并新增 `upgrade` FFmpeg 自更新命令（默认删旧、`--save-old` 保留上一版本）。

### Added
- **新增 `upgrade` 命令（受管 FFmpeg 自更新，默认直接执行）**：
  - 新增 `internal/app/upgrade.go`、
    `internal/cli/upgrade.go` 与冻结 JSON 契约 `onemoreffmpeg.upgrade/v1`（配套 `contract.schema.json` 与 `docs/reference/schemas/examples/upgrade.example.json`）；
  - 直接运行 `one-more-ffmpeg upgrade` 自动继承当前受管安装的 `provider` / `variant` / `linkage` / `target`（也可通过显式参数覆盖；新安装的 `install.json` 同步持久化 `variant`/`linkage`/`target` 字段），
    严格按“下载校验新归档 → 解压验证新三件套 → 原子切换 `current` 与刷新环境 → 最后彻底删除上一版本目录并清理 `<data-root>/apps` 下空父目录”顺序执行；

    任一步失败时原有 FFmpeg 与 `current` 指针完好无损；
  - 新增 `--save-old`：切换至新版本后完整保留上一版本目录（可继续由 `detect` 发现并随时通过 `uninstall --installation-id` 卸载）；
  - 支持 `--dry-run` / `--check` 只读预览与检查、同资产 SHA-256 幂等提示 `already up to date`、`--force` 强制重装以及离线 `--release` / `--artifact` 升级。
- **完善 `uninstall` / `one-key-uninstall-ffmpeg`**：
  - 新增 `--purge` 参数：允许跳过 quarantine 隔离区直接彻底删除安装目录释放空间（`model.UninstallData` 新增可选 `installation_id` 与 `purged` 字段；`journal rollback` 对已 purge 记录返回明确 `OMF-E6005` 拒绝提示）；
  - 为 `uninstall --installation-id`、`one-key-uninstall-ffmpeg --installation-id` 与 `upgrade --installation-id` 注册动态 Shell 补全（自动列出受管安装 ID 与来源/当前标记），
    并清理卸载后的 `<data-root>/apps` 空父目录。

### Fixed
- **修复 `uninstall --installation-id` 无法识别 `detect` 输出 ID 的缺陷**：
  - `install.json` 中的 `installation_id` 与 `detect` 基于路径+二进制哈希生成的指纹 ID 计算规则不同，导致直接复制 `detect` 报告的 `inst-...` 传入 `uninstall --installation-id` 时误报 `OMF-E1002`；
  - 新增 `internal/app/managed.go` 与 `detect.InstallationIDFor`，
    使 `uninstall --installation-id` 与 `one-key-uninstall-ffmpeg --installation-id` 同时识别 `detect` ID 与 `install.json` ID（反向同步修复 `validate` / `capabilities --installation-id` 兼容 `install.json` ID）；

    若传入的是受管目录外的外部 FFmpeg ID，明确返回 `OMF-E6007` 拒绝卸载，未命中时返回 `OMF-E1002` 并附受管候选列表。
- **修复卸载非 `current` 旧版本时误清理激活环境的问题**：
  - 当卸载的并非当前激活的 `current` 版本且另一激活 `current` 仍有效时，`uninstall --unset-env` 与 `one-key-uninstall-ffmpeg` 自动跳过环境清理并给出明确提示，保护现有可用 PATH/shim。
- **修复 `completion` 在 Windows 下对 POSIX 绝对路径（如 `/opt/bin/...`）测试误判的问题**。

## [1.2.11] — 2026-12-10

新增 `capabilities common-args [-args1|-args2]` 多参数列表查询及 `update` 更新日志引导链接，并保持 `-vf yadif` 等复合滤镜值拒绝不变。

### Added
- **`capabilities common-args [-args1|-args2]` 多参数查询**：
  - 在 `internal/feature/capabilities/common_args.go` 新增 `ParseCommonArgQueries` 与 `collectMultiCommonArgs`，
    支持传入方括号与 `|` 分隔的多参数列表（如 `[-bufsize|-crf]`、`[-c:v|-b:v|-ac]`）并兼容 `--help-topic "common-args=[-bufsize|-crf]"`；
  - 复用单次 `-h long` / `-h full`（带缓存）读取并按查询参数顺序归集结果，保持滤镜无 `-` 局部参数屏蔽，JSON 输出复用 `onemoreffmpeg.capability-help/v1` 并附带可选 `queries[]` 字段；
  - `-vf yadif`、`[-vf yadif|-crf]`、`[]`、`[bufsize|-crf]` 等复合表达式或非法格式继续返回 `OMF-E7001`（或 topic 入口 `OMF-E2005`）。
- **`update` 更新日志与发布页引导链接**：
  - 在 `internal/feature/selfupdate/selfupdate.go` 新增 `ChangelogURL()` / `ReleasesURL()`，在 `model.UpdateData` 增加可选 `changelog_url` 字段；

    `update --help`、检查更新（发现新版 / 已是最新）及 `--recover` 输出中直接提供 `changelog` 与 `release notes` 链接引导用户查看更新日志。
- **测试覆盖**：扩展 `common_args_test.go`、`capabilities_common_args_test.go`、`selfupdate_test.go`、`common_args.txtar`、`test_cli_full_e2e.py` 与 `test_update_e2e.py`。

## [1.2.10] — 2026-12-10

新增 5 类 Shell 动态自动补全（`bash` / `zsh` / `fish` / `pwsh` / `powershell`，显式拒绝 `cmd` 等其他 Shell）与当前 Shell 自动检测一键安装能力。

### Added
- **5 类 Shell 动态自动补全与自动检测一键安装（`completion`）**：
  - 新增 `internal/feature/completion/`（跨平台父进程树 + 环境变量 Shell 检测、严格 5-Shell 白名单、动态 `--generate-shell-completion` 脚本渲染与幂等一键安装/卸载）及 `internal/cli/completion.go`；
  - 仅支持 `bash`、`zsh`、`fish`、`pwsh`（PowerShell 7+）与 `powershell`（Windows PowerShell 5.1）；

    传入或检测到 `cmd`、`nu`/`nushell`、`elvish`、`sh` 等时返回 `OMF-E7005` 明确拒绝（`cmd is not supported`）；
  - 在 `internal/cli/root.go` 启用 `urfave/cli/v3` 动态补全（`EnableShellCompletion: true`），
    修复内置 PowerShell 模板缺少 `$commandAst` 子命令支持及 `bash` 含 `-` 函数名兼容性问题，
    并为 `capabilities list`/`options`/`topic`/`common-args` 及 `completion` 注册动态候选 `ShellComplete`（兼容带冒号参数如 `-b:v` / `-c:v`）；
  - 新增 `completion install [--shell <shell>] [--path <file>] [--dry-run]`（自动识别当前终端 Shell 并写入 `~/.bashrc`、`~/.zshrc`、`~/.config/fish/completions/one-more-ffmpeg.fish` 或对应 PowerShell 5/7 `$PROFILE`，默认立即生效且幂等）、`completion detect` 与 `completion uninstall`，
    `one-install` 安装完成后同步提示一键补全命令；
  - **测试覆盖**：新增 `internal/feature/completion/completion_test.go`、`internal/cli/completion_test.go`、
    `cmd/one-more-ffmpeg/testdata/completion.txtar` 与 `test/e2e/test_cli_full_e2e.py`（`test_shell_completion_dynamic_and_install`）。

## [1.2.9] — 2026-12-10

新增 `capabilities common-args` 常用 FFmpeg 参数精准查询（免 `--` 带 `-` 直传、严格单参数、支持 `--help-topic`）并同步全套单元测试与 E2E 覆盖版本。

### Added
- **`capabilities common-args <-arg>` 单参数智能查询与 `--help-topic` 集成**：
  - 新增 `internal/feature/capabilities/common_args.go`（`ParseCommonArgQuery`、`CollectCommonArg`、`DocsURLForCommonArg`）及 `capabilities common-args` 子命令（`internal/cli/capabilities.go`、`internal/cli/root.go`），
    支持直接以带 `-` 形式查询单个常用 FFmpeg CLI 参数或 AVOption（如 `-bufsize`、`-crf`、`-c:v`、`-c`、`-b:v`、`-ac`、`-vf`、`-probesize`、`-flags`、`-preset`）；
  - **严格单参数与前导 `-` 约束**：缺省参数、遗漏前导 `-`（如 `bufsize`）或传入多段/带空格表达式（如 `-vf yadif`，暂不解析滤镜值）时返回 `OMF-E7001` 明确提示；
  - **多源分级检索与去噪**：优先检索 `-h long`，
    对 `-bufsize`/`-crf`/`-preset`/`-probesize` 及桥接选项 `-b:v`/`-profile`/`-g` 自动从缓存的 `-h full` 补充 `AVCodecContext`/`AVFormatContext`/编码器 `AVOptions`，
    并过滤非 `filter=<name>` 作用域下的无 `-` 滤镜局部参数避免污染（`bandpass b`、`avectorscope ac`）；
  - **流限定符与别名解析**：自动拆解 `:<stream_spec>`（如 `:v`、`a:0`）及常见别名（`-vcodec`↔`-c:v`、`-vf`↔`-filter:v`、`-vb`↔`-b:v` 等），映射至精准 `ffmpeg.org` 文档页与锚点；
  - **双向打通 `--help-topic`**：
    - 支持 `capabilities common-args -crf --help-topic encoder=libx264` 与 `capabilities --help-topic common-args=-bufsize`（裸 `common-args` 未带 `=-<arg>` 时返回 `OMF-E2005` 提示）；
    - JSON 输出沿用冻结的 `onemoreffmpeg.capability-help/v1` 契约，
      在 `model.CapabilityHelpData` 新增向后兼容 `omitempty` 字段（`query`、`normalized_arg`、`stream_specifier`、`stream_target`、`aliases`）；
  - **测试覆盖**：新增 `common_args_test.go`、`capabilities_common_args_test.go`、
    `cmd/one-more-ffmpeg/testdata/common_args.txtar` 与 `test/e2e/test_cli_full_e2e.py` E2E 用例（同步增强 `test/e2e/conftest.py` fake FFmpeg 模拟）。

## [1.2.8] — 2026-12-10

`capabilities` 原生带列头三类列表（`pix-fmts` / `sample-fmts` / `layouts`）默认直接输出完整解释表格（无需 `--raw`），`--raw` 保留原始表输出版本。

### Changed
- **默认人类输出即展示完整解释表格，无需 `--raw`**：
  - 新增 `internal/feature/capabilities/native_table.go`（`FormatNativeTableExplained`），
    为带真实列头的三类列表（`pixel_formats`/`pix-fmts`、`sample_formats`/`sample-fmts`、`channel_layouts`/`layouts`）在默认（不加 `--raw`）人类模式下直接输出完整表格（含图例、对齐列头、分隔线与解释后的数据行）：
    - `pix-fmts`：保留五项图例并对齐输出 `NAME / NB_COMPONENTS / BITS_PER_PIXEL / BIT_DEPTHS / FLAGS`（`FLAGS` 使用完整可读标签而非单字母）；
    - `sample-fmts`：提供 planar/interleaved 图例并对齐输出 `NAME / DEPTH / DESCRIPTION`（解释位深、有/无符号/浮点及 planar/interleaved 布局）；
    - `layouts`：默认展示 `Individual channels` 与 `Standard channel layouts`，对齐输出 `NAME / DECOMPOSITION / DESCRIPTION`（自动基于 FFmpeg 声道定义展开如 `2 ch (front left + front right)`）。
  - 传入 `--raw` 时切换输出 FFmpeg 原生未展开的原始表格；两种模式均支持 `--match`/`--flags` 过滤保留图例与表头，支持 `list-v2:` 缓存命中完整渲染，JSON v1 契约完全保持不变。

## [1.2.7] — 2026-12-09

`capabilities --raw` 原生完整表格展示完善（含过滤保留列头与缓存持久化）及 Windows 受限沙盒 NTFS junction 遍历回退修复版本。

### Added
- **`capabilities --raw` 原生完整表格输出（含过滤与缓存支持）**：
  - 针对 FFmpeg 原生输出自带列头的三类列表（`pixel_formats`/`pix-fmts`、`sample_formats`/`sample-fmts`、`channel_layouts`/`layouts`），
    在 `--raw` 人类输出模式下直接展示完整 FFmpeg 原生表格（含图例、列头、分隔线与列对齐数据行），并自动剥离可能泄漏至 stdout 的版本横幅；
  - `CapabilityListData` 新增非导出内部字段 `rawStdout`（配 `NativeRaw()` / `SetNativeRaw()`，`StripRaw()` 自动清除），
    `CollectList` 改用 `cachedListData` 包装与 `list-v2:` 缓存键（能力缓存规格升至 `capability-commands-v8`），确保缓存命中后 `--raw` 依然能展示完整表头，
    且默认输出（完整可读标志）与冻结 JSON v1 契约完全不变。

### Fixed
- **`--raw` 原生表格与 `--match`/`--flags` 组合过滤修复**：
  - 修复对 `pix-fmts`、`sample-fmts`、`layouts` 同时传入 `--raw` 与 `--match`/`--flags` 时忽略过滤条件输出全量未过滤表格的缺陷；
  - 现保留原生图例与列头，仅输出过滤命中的原始列对齐数据行，并在 `readListCache` 中校验原生表输出非空、在 `CollectList` 统一执行 `Normalize()`。
- **Windows 受限沙盒 `ERROR_UNTRUSTED_MOUNT_POINT` 修复（同时解决 `platform` 与 `doctor` 沙盒失败）**：
  - 在 `internal/infra/platform/link_windows.go` 的 `createJunction` 中关闭句柄后立即执行 `os.Stat` 遍历校验：当受限令牌沙盒允许写入 `FSCTL_SET_REPARSE_POINT` 但 NTFS 以 `ERROR_UNTRUSTED_MOUNT_POINT` 拒绝遍历该挂载点时，
    立即清理该不可用 junction，使 `CreateLink` 正常回退至 `os.Symlink`（开发者模式）或 `install` 的 `current.pointer`，并在无链接权限沙盒下优雅跳过链接测试；
  - 在 `internal/feature/doctor/doctor.go` 的 `checkTrio` 中增加 `current` 链接可遍历性显式检查与清晰诊断信息。

## [1.2.6] — 2026-12-09

按需日志展示 FFmpeg 命令行、`parseHelpTopic` 缩进枚举/标志可选值与滤镜 AVOptions 解析、官方文档锚点与常用参数查询解析版本。

### Added
- **枚举/位掩码可选值解析（`values`）与滤镜无 `-` AVOptions 修复**：
  - 在 `internal/core/model` 新增 `HelpOptionValue` 结构体，并为 `HelpOption` 增加可选字段 `section` 与 `values`（`omitempty`，完全兼容冻结的 `onemoreffmpeg.capability-help/v1` 契约）；
  - 升级 `parseHelpTopic`：完整解析缩进的 `<int>` 数值枚举（名称、数值、完整可读标志、说明，如 `libopenh264` 的 `-profile` / `-coder` / `-rc_mode`）与 `<flags>` 位掩码常量（如 `mp4` 的 `-movflags faststart`），
    同时修复滤镜 AVOptions（如 `filter=scale` 无前导 `-` 的选项与枚举值）无法解析的问题；

    人类模式缩进展示，JSON 模式输出于可选 `values` 字段。
- **FFmpeg 官方文档链接自动附带锚点**：
  - `DocsURLForTopic` 为 `encoder=<name>`、`decoder=<name>`、`filter=<name>`、`muxer=<name>`、`demuxer=<name>`、`bsf=<name>`、
    `protocol=<name>` 自动附加 `#<name>` 锚点（例如 `https://ffmpeg.org/ffmpeg-codecs.html#libopenh264`、`https://ffmpeg.org/ffmpeg-filters.html#scale`）；

    `basic`/`common`/`long` 指向 `https://ffmpeg.org/ffmpeg-all.html#Options`，`full` 指向 `https://ffmpeg.org/ffmpeg-all.html`。
- **FFmpeg 常用参数查询与解析**：
  - `ValidateHelpTopic` / `NormalizeHelpTopic` 新增 `basic`（别名 `common`，调用 `ffmpeg -h`）支持，
    并与 `long`（`ffmpeg -h long`）、`full`（`ffmpeg -h full`）共用结构化分区选项解析（`Global options`、`Per-file options`、`Per-stream options`、`Video options`、`Audio options`、`Subtitle options`、`AVCodecContext AVOptions` 等）；
  - 新增 `capabilities options [basic|long|full]`（别名 `common`，默认 `long`）子命令，
    并为 `capabilities options`、`capabilities topic` 与 `capabilities --help-topic` 增加 `--match <子串>` 过滤（匹配分区、名称、类型、标志、说明及枚举值，JSON 附可选 `match`/`total_options`）；

    能力缓存规格升至 `capability-commands-v7`。

### Changed
- **FFmpeg 命令行改为默认隐藏、开启日志时展示**：
  - 移除默认人类模式 stderr `running:` 回显及能力输出中的默认 `command:` 行，保持终端输出简洁；
  - 开启日志（`--log-level info|debug|trace` 或 `config.toml` 配置 `log.level = "debug"|"trace"`，且未启用 `--quiet`）时，
    通过结构化日志在 stderr 输出所执行的 `ffmpeg`/`ffprobe`/`ffplay` 完整可复现命令（含能力缓存命中时的 `exec ffmpeg (cached)`）；

    JSON 模式下可选 `command_line` 字段仍保持输出且默认不污染 stderr。

## [1.2.5] — 2026-12-09

调用 FFmpeg 可复现命令透明展示、全量代码审查缺陷修复与全套文档对齐版本。

### Added
- **调用 FFmpeg 时展示可复现命令**：
  - 在 `internal/infra/ffexec` 新增 `CommandReporter`、`WithCommandReporter` 与跨平台命令格式化 `FormatCommand`（POSIX 单引号转义与 Windows `CommandLineToArgvW` 兼容双引号转义）；
  - 人类非 `--quiet` 模式下，每次实际调用 `ffmpeg`/`ffprobe`/`ffplay` 前会在 stderr 线程安全地打印 `running: <完整命令>`，方便用户直接复制复现；

    `--json` 与 `--quiet` 下静默不污染 stderr，`--log-level debug|trace` 下同步写入结构化调试日志；
  - `capabilities` 全量/单列表/单 topic 人类输出附带 `command: <完整命令>` 行（缓存命中同样展示并按当前路径刷新）；

    JSON 输出新增可选字段 `command_line`（`CapabilityListData`、`CapabilityHelpData`、`CapabilityCommand`），能力缓存规格升至 `capability-commands-v6`。

### Fixed
- **受管目录 3 级路径发现**：修复 `detect` 的 `managedDirs()` 仅扫描 2 级目录（`apps/<provider>/<tag>`）而漏掉实际安装目录 `apps/<provider>/<tag>/<short-sha>/bin` 的 Bug。
- **代理环境变量与 `NO_PROXY` 端口修复**：
  - 修复 `networkConfigFor` 中 `ONE_MORE_FFMPEG_PROXY` 无法覆盖 `config.toml` `[network].proxy` 的优先级缺陷；
  - 修复 `bypassNoProxy` 在默认端口（80/443）省略时被带显式非默认端口（如 `example.com:8443`）的 `NO_PROXY` 误命中的 Bug。
- **`ca_path` 私密 CA 全链路透传**：
  - 新增 `netpolicy.ApplyCAPath` / `NewTransportWithCA` / `NewHTTPClientWithCA`，
    将 `config.toml` `[network].ca_path` 透传至 `resolve`、`download`、`install`、`one-key-install-ffmpeg` 与 `update` 全链路；
  - `urlpolicy` 不可读 CA 文件改为返回规范错误码 `OMF-E7007`。
- **自更新可靠性修复**：
  - 修复 `update --apply` 复用 30 秒整包请求超时导致慢网速下大二进制下载中断的问题（改为仅连接阶段超时）；修复镜像回退时 `selfupdate` 进度条资源未关闭重置的缺陷；
  - 默认无参数 `update` 恢复严格只读（仅 `--apply`/`--recover` 清理 `.old` 备份）。
- **Provider / CLI / 缓存 / 测试稳定性修复**：
  - 保留 `"official"` provider ID 防止 `provider add --id official` 遮蔽内置官方源；
  - `--quiet` 同步抑制 `download`/`install`/`one-install`/`update` 进度条；
  - 同步 `capabilities list` / `<kind>` 的 `--flags` 帮助文案；
  - `readListCache` 补齐 `installation_id` 校验与 `cacheWarnings` 合并；
  - 放宽 Windows 负载下 `TestRunnerGrandchildPipeDoesNotHang` 的耗时上限避免偶发误报。
- **全套文档与内置 Detail Usage 对齐**：更新 `internal/cli/usage.go`（`--in-detail-usage`）、`README.md`、`docs/README.md`、
  `docs/guides/*`、`docs/reference/*`（含 man 页、`contract.schema.json` 与 golden 示例）、`config.example.toml`、
  `SECURITY.md` 与 `examples/external-caller/README.md` 至 `v1.2.5`。

## [1.2.4] — 2026-12-08

能力探测标志全面可读化、FFmpeg 官方文档指引、HTTP/SOCKS5 代理与 `gh-proxy` 加速回退、Linux `.tar.xz` 大字典修复与一键命令转正版本。

### Added
- **完整可读能力标志**：
  - 将 `encoders`/`decoders`/`codecs`/`filters`/`muxers`/`demuxers`/`devices`/`pixel_formats`/`protocols` 与 `help` 选项（AVOptions）的单字母标志全部解析为完整可读标签（并解码滤镜流拓扑 `V->V`/`|->A` 等）；
  - `--flags` 支持不区分大小写的可读关键词过滤并兼容简写代码；能力缓存规格升至 `capability-commands-v5`。
- **FFmpeg 官方文档页指引**：参照 `https://ffmpeg.org/documentation.html`，为所有 `capabilities` 列表、`all` 与 `topic`/`--help-topic` 输出（含人类输出与可选 JSON `docs_url` 字段）附带对应官方文档页链接。
- **HTTP/HTTPS/SOCKS5 代理与 `gh-proxy` 加速下载**：
  - 新增全局 `--proxy`、`--github-mirror` 参数、`ONE_MORE_FFMPEG_PROXY` / `ONE_MORE_FFMPEG_GITHUB_MIRROR` 环境变量与 `config.toml` `[network].proxy` / `github_mirror` 配置；
  - 支持 `HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`（含 `*.domain` 与 CIDR）及 `gh-proxy.com` / `gh-proxy.org` 自动回退加速（仅公开下载链接，不传 API Token，全程强制 SHA-256 校验）。
- **一键命令正式转正与增强**：`one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` 移除实验状态，
  新增别名 `one-install` / `one-key-install` 与 `one-uninstall` / `one-key-uninstall`，
  补齐 `--emit-trio-lock` 与 `--installation-id`。

### Fixed
- 修复 Linux `.tar.xz` 官方构建（256 MiB LZMA2 字典）超过 `ulikunitz/xz` 默认 128 MiB 上限导致 `OMF-E5001: archive is corrupt` 的 Bug（`DictCap` 提升至 `512 MiB`）。
- 修复 `ffmpeg -demuxers` 中设备解封装器标志带空格（`D d kmsgrab`）被误解析为名称 `"d"` 的 Bug。
- 修复 Linux 上 `detect` 将 `~/.local/bin/ffmpeg` 受管 POSIX shim 与底层 `<data-root>/apps/.../bin` 识别为两个独立安装的问题。
- 补全 `contract.schema.json` 的 `capabilityHelp` 与扩展能力列表字段，同步更新全部文档并清理历史已废弃文档。

## [1.2.3] — 2026-12-08

能力探测体系全面升级、默认精简可读输出、自动多版本选择与多 Shell 环境变量集成版本。

### Added
- **全局 `--raw` 开关**：默认省略 FFmpeg 原始输出（`raw` 字段），仅在指定 `--raw` 时包含；缓存仍保存完整数据，无 `--raw` 与 `--raw` 可无缝共享缓存。
- **完善 `capabilities` 及子命令与 18 项探测**：
  - 新增 5 项 FFmpeg 能力探测与专用解析器：`-hwaccels`、`-protocols`（含 `I`/`O`/`IO` 标记）、`-bsfs`、`-codecs`、`-buildconf`（全量增至 18 项）；
  - 新增子命令：`capabilities all`、`capabilities list <kind>`、`capabilities topic <topic>` 及 14 个快捷子命令（`encoders`/`decoders`/`codecs`/`filters`/`hwaccels`/`protocols`/`bsfs`/`muxers`/`demuxers`/`devices`/`pix-fmts`/`layouts`/`sample-fmts`/`buildconf`），
    支持 `--match` 与 `--flags` 过滤；
  - 新增 schema `onemoreffmpeg.capability-help/v1`（共 18 个 `/v1` schema），`ValidateHelpTopic` 扩展支持 `long`、`bsf=<name>`、`protocol=<name>`。
- **FFmpeg 自动发现与多版本选择 / CI & Agent 指引**：
  - `detect` 自动纳入受管安装目录（`<data-root>/current` 与 `<data-root>/apps/*/*`）并经 `platform.ResolveLink` 正确去重 NTFS junction；
  - `capabilities` 与 `validate` 支持省略目标参数自动查找及 `--ffmpeg <exe>` 参数；

    检测到多个 FFmpeg 时，交互式 TTY 提示编号选择，非交互场景（`--json` / CI / 管道 / Agent）不阻塞，直接返回含完整候选清单、`hint` 与可执行示例命令的结构化错误与人类提示。
- **安装时自动写入 `one-more-ffmpeg` 与 `ffmpeg` 目录至多 Shell 环境变量**：
  - `install --apply`（以及 `one-key-install-ffmpeg`、`env set --apply`）一并将 `ffmpeg`（`<data-root>/current/bin`）与当前 `one-more-ffmpeg` 所在目录加入环境变量（提供 `--no-env` 跳过，`--system` 强制要求 Administrator/root 权限否则返回 `OMF-E6003`）；
  - **Windows**：写入用户/系统 `PATH`，并在带版本后缀的 release 二进制旁生成受管 `one-more-ffmpeg.cmd` 包装脚本，使 `cmd`、`Windows PowerShell 5`、`PowerShell 7` 均可直接运行 `one-more-ffmpeg` 与 `ffmpeg`；
  - **Linux / POSIX**：生成 `ffmpeg`/`ffprobe`/`ffplay`/`one-more-ffmpeg` 受管 shims，
    并自动维护 `~/.profile`、`~/.bashrc`、`~/.zshrc` 与 `~/.config/fish/conf.d/onemoreffmpeg.fish`（系统级 `/etc/profile.d/onemoreffmpeg.sh`、`/etc/fish/conf.d/onemoreffmpeg.fish`、`/etc/zsh/zshenv`），
    覆盖 `bash`、`zsh`、`fish`，全部纳入 journal 支持完整 `unset` 与原子回滚。

### Changed
- 全命令默认输出精简的人类可读文本（增强 `detect`、`validate`、`capabilities`、`journal list` 的可读展示），仅指定 `--json` 时输出 JSON。

### Fixed
- 修复 `capabilities --installation-id <id> --help-topic encoder=libx264 --json` 实际运行并输出全量能力探测的 Bug：显式指定 `--help-topic`（或 `capabilities topic`）时仅执行 `ffmpeg -h <topic>` 单条命令并输出结构化 `capability-help/v1` 结果。

## [1.2.2] — 2026-12-07

全量代码审查安全与可靠性修复版本，集成 `vbauerster/mpb/v8` 进度条并完善 `uninstall` 易用性。

### Added
- 引入 `github.com/vbauerster/mpb/v8`（`v8.17.0`）并在 `internal/infra/output` 中实现基于 `mpb` 的 TTY 动画进度条与确定大小/未知大小下载进度渲染，配合 `mpb.WithAutoRefresh()`、互斥终态保护与 `sync.Once` 收尾刷新；

  明确暂缓引入 `bytedance/sonic`（继续使用 Go 1.27 标准库 `encoding/json/v2`）。
- 完善 `uninstall` 易用性：新增 `--current`、`--installation-id`（基于 `os.OpenRoot` 安全扫描与多匹配歧义报错）、`--unset-env` 参数，并支持在省略定位参数时自动选择激活的 `current` 或 `<data-root>/apps` 下唯一受管安装。
- 扩充 `cmd/one-more-ffmpeg/testdata/onekey.txtar`、`internal/cli/onekey_test.go`、`internal/app/app_test.go`、`install_test.go`、安全回归测试与全套项目文档。

### Fixed
- **Windows 注册表与 Junction 关键修复**：
  - 修复 `registryEnvStore.Set` 仅以 `SET_VALUE` 打开注册表键导致 `REG_EXPAND_SZ` 类型 `PATH` 被静默改写为 `REG_SZ` 的严重缺陷；
  - 修复 Windows NTFS Junction `PrintNameOffset` 偏移 2 字节缺陷与扩展路径/相对路径处理，新增 `platform.ResolveLink` 并在 `NoSymlinkComponents`/`install` 中兼容 Go 1.23+ NTFS Junction。
- **安装、解压、下载与自更新关键修复**：
  - 修复 `install.Run` 私有归档命名仅使用 `filepath.Ext` 导致 `.tar.xz`/`.tar.gz`/`.tar.zst` 安装必败的问题；

    隔离 `extract` 与 `stage` 目录；移除重复回滚块避免误删已恢复旧版；

    修复同 SHA-256 复用 journal 契约、`--force` 覆盖重装、`--no-current` 回滚、文件读写权限与 `os.ReadDir` 替代 `filepath.Glob`；
  - 修复 Windows `update --apply` 备份清理与进度条串行冲突、崩溃恢复状态防覆盖（写前日志 `backup_created`）、回滚后残留清理、只读 `--check` 避免创建 `.update.lock`、最高 SemVer 选择与 `retryTransport` 取消响应；
  - 修复 `archive` zip 声明大小限制/符号链接先于 `IsDir`/只读权限/DOS 保留名空格；

    修复 `download` `artifact.json` 冲突、`failProgress` 取消判定、连接复用与 `.owner-*` 清理。
- **环境、发现、能力、诊断与 Journal 关键修复**：
  - 修复 `env/shell.go` `validManagedShimBody` 命令注入绕过漏洞与 `env` 回滚备份/scope 边界检查；

    修复 POSIX `env.Status`/`doctor` 的 `path_contains_current` 判定、shell RC 块边界解析与保留权限、Windows `PATH` 分号/引号处理；
  - 修复 `journal.Write` 改用 `fsatomic` 原子写（避免原地截断与并发读写冲突）并校验 `Schema`/`ID`、保留 `CreatedAt`；
  - 修复 `cache.Store` 内存层 TTL 生效与 `Prune()` 加锁读取；修复 `detect` 稳定指纹与根排序/提权校验；

    修复 `capabilities` nil ctx panic、部分命令失败不污染缓存、W1003 不写入重建缓存与解析器补充；
  - 修复 `provider`（`official`、`urlpolicy`、`directory`、`github`、`naming`、`custom`）URL/重定向/TLS 代理策略与错误码映射；

    修复 `app`/`cli` 锁内重读 `journal rollback`、`one-key-*` 预授权与部分失败回滚、`--json h`/`--help=true` 拦截、`mise.toml` 失效 fuzz 路径等。

## [1.2.1] — 2026-12-07

Bug 修复与实验性一键安装/卸载命令。

### Fixed
- 修复 `official.Request.Normalize()` 未在 `Target` 为空时按宿主平台（`windows/amd64` -> `win64`、`linux/amd64` -> `linux64`）设置默认值导致直接运行 `resolve` 报 `OMF-E3003` 的问题。
- 在 `official.Resolver.Resolve()` 中校验并透传 `--allow-nonfree` 与 `OMF-W1006` 警告。

### Added
- 新增实验性命令 `one-key-install-ffmpeg`（一键 resolve/download/install/env）与 `one-key-uninstall-ffmpeg`（自动识别当前或唯一受管安装并完成 env 清理 + 隔离卸载），均默认直接应用且提供 `--dry-run` 与 `--no-env` 等选项。
- 补充 `internal/app/onekey_test.go`、`internal/cli/onekey_test.go`、`official_test.go` 回归测试及两项命令 golden 示例。

## [1.2.0] — 2026-12-07

架构模块化重整、安全硬化与 Go 1.20–1.27 全量现代化的正式版本，CLI 外部契约（18 命令 / 17 `/v1` schema / 退出码 / `<data-root>` 布局）保持完全兼容。

### Added
- `internal/app` 跨模块写事务层（`install` / `uninstall` / `env` / `journal`），作为生产路径中唯一的 `lock.DataRoot` 持有者。
- `internal/infra/netpolicy`（Strict HTTPS vs Custom HTTP/HTTPS 策略、redirect 目标预检、全链防降级与回调后校验）与 `internal/infra/fsatomic`。

### Changed
- 重组源码为 `internal/{core,infra,app,feature,cli,testutil}` 分层结构（35 个 package），CLI 内部直接依赖由 22 降至 19；

  消除 `platform -> model`、`contracts -> capabilities` 与 `download/selfupdate -> output` 逆向依赖。
- 将 `cache.Store`（`otter/v2`）真实接入 `capabilities` 缓存路径；

  升级 `go-pretty/v6 v6.9.5`、`klauspost/compress v1.20.5`、`tidwall/pretty v1.3.1`、`ulikunitz/xz v0.5.18`。
- 使用 Go 1.20–1.27 特性与标准库全量重写：`errors.AsType`、Go 1.26 `new(expr)`、`os.OpenRoot` / `*os.Root` 解压沙箱、
  `slices`/`maps`/`cmp.Or`、`strings.SplitSeq`/`Cut`/`CutPrefix`/`CutSuffix`、`sync.OnceFunc`、
  `errors.Join` 与测试集 `t.Context()`。
- 同步更新架构文档、man 页、reference 与 `.golangci.yml` 路径映射。

### Fixed
- 修复 Windows 8.3 短/长路径单测断言，并在 `cmd/one-more-ffmpeg` `script_test.go` 中按工作目录隔离 `GOCOVERDIR`。
- 修复 `netpolicy` 重定向检查顺序与回调绕过风险；为 `selfupdate` 增加 `.update.lock` 互斥锁、`crypto/rand` 临时文件名与 `OMF-E*` 错误包装。
- 修正 `PROVIDER_RESOLVER.md`、`README.md`、`MIGRATION.md`、`CLI_SCHEMA.md` 与示例 JSON 中的过时描述。

### Removed
- 删除 dead code `internal/deps`、冗余 `cache/fileio.go`，以及未使用的 `selfupdate.Options.Now`、`platform.LinkKind` 与 `github.LatestRelease`/`ReleaseByTag`。
