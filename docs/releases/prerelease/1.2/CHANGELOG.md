# OneMoreFFmpeg 1.2.x 预览版（Prerelease）更新日志

> 所属通道：`prerelease` · 分支系列：`1.2.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md)

## [1.2.14-pre2] — 2026-12-14

`v1.2.14` 第二批预览版（Prerelease）：在不改动原有单条查询命令与已有冻结 `/v1` 契约的前提下，新增两个独立 `[experimental]` 能力子命令——
复合 FFmpeg 参数/滤镜链解析（`capabilities inspect`）与全能力并发批量查询（`capabilities batch`），
并引入 `github.com/mattn/go-shellwords` `v1.0.17`（2026-11-18）与 `golang.org/x/sync/singleflight` 简化维护、结合 Go 1.27 现代特性保持代码精简模块化。

### Added
- **`[experimental]` 复合 FFmpeg 参数与滤镜链解析（`capabilities inspect` / 别名 `expr`）**：
  - 新增独立子命令 `capabilities inspect <ffmpeg-expr...>` 及结构化 JSON 契约 `onemoreffmpeg.capability-inspect/v1`（标记 `experimental: true`，附 `contract.schema.json` 与 golden example）；
  - 支持免 `--` 透传单横杠 FFmpeg 参数（如 `-vf yadif`、`-vf yadif,crop=640:480,round=down`、`-vf yadif,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p -b:v 512k`）及单字符串引号安全分词（由 `github.com/mattn/go-shellwords` 解析，禁用环境变量展开与反引号执行）；
  - 滤镜链解析支持 `;` 多链、`,` 节点、`[in]`/`[out]` pad 标签、`name@instance`、`key=value` 与位置参数槽位自动归并（如 `crop` 的 `out_w`/`w` 与 `out_h`/`h`）、枚举值精确匹配（如 `fps=15:round=down` → `down = 2`），
    并对误将滤镜选项以 `,` 分隔（如 `yadif,crop=640:480,round=down` 或 `fps=15,round=down`）给出明确的 `:` 修正提示；
  - 组件与列表联动：自动解析 `-c:*`/`-vcodec`/`-acodec`（含 `copy` 及 `encoder=`→`decoder=` 回退）、`-f`（`format=<name>`）、
    `-bsf:*`（`bsf=<name>`）、`-pix_fmt`/`-hwaccel`/`-sample_fmt`/`-ch_layout`（对应列表校验）与通用参数。
- **`[experimental]` 全能力并发批量查询（`capabilities batch`）**：
  - 新增独立子命令 `capabilities batch` 及结构化 JSON 契约 `onemoreffmpeg.capability-batch/v1`（标记 `experimental: true`，附 `contract.schema.json` 与 golden example）；
  - 支持覆盖 `capabilities` 全部能力类别的批量组合：位置速写（`encoders,decoders`、`encoder=libx264,decoder=wmv3`、`[-bufsize|-crf]`、`"-vf yadif"`）、显式前缀（`list:`、`topic:`、`options:`、`common-args:`、`inspect:`、`all`）及可重复参数（`--list`、`--topic`、`--options`、`--common-args`、`--inspect`、`--all`），
    保留 `demuxer=mov,mp4` 名称内逗号；
  - 结合 `golang.org/x/sync/errgroup`（并发上限 `MaxParallel`）与 `golang.org/x/sync/singleflight` 并发去重执行并严格保持输出顺序；

    默认容忍局部失败记录在 `items[].error`，支持 `--match`、`--flags`、`--fail-fast` 与动态 Shell 自动补全。

### Fixed
- 将 `--channel`、`--list`、`--options`、`--common-args`、`--inspect` 同步登记进 `internal/cli/root.go` 的 `takesValue` 表，避免标志值误判。
- 为 `capabilities batch` 启用 `urfave/cli/v3` 的 `DisableSliceFlagSeparator`，防止 `--inspect "-vf yadif,crop=640:480"` 等含逗号滤镜链在 CLI 解析层被误拆。

## [1.2.14-pre1] — 2026-12-14

`v1.2.14` 第一批预览版（Prerelease）：新增 `update` 预览版与正式版通道支持（`--prerelease` / `--channel stable|prerelease`，严格 SemVer 2.0.0 比较），
并新增 `capabilities topic` / `--help-topic` 对 `formats`（`AVFormatContext` 通用选项）与 `format=<name>` / `formats=<name>`（自动合并 `muxer=<name>` + `demuxer=<name>`）的查询支持。

### Added
- **主程序 `update` 支持预览版与正式版通道**：
  - `internal/feature/selfupdate` 新增严格 SemVer 2.0.0 解析与比较（支持 `X.Y.Z` 与 `X.Y.Z-<prerelease>`，同号正式版 > 预览版）；
  - `update` 新增 `--prerelease` 与 `--channel stable|prerelease`（别名 `pre`/`preview`）：稳定版默认仅检查正式版，预览版默认自动跟踪更新预览版或正式版（`--channel stable` 可强制切回仅查正式版）；
  - `onemoreffmpeg.update/v1` 新增向后兼容可选字段 `channel` 与 `prerelease`，同步更新 `contract.schema.json` 与 `contracts` 校验。
- **`capabilities topic` 与 `--help-topic` 支持 `formats` 与 `format=<name>` / `formats=<name>`**：
  - `topic formats`（别名 `format`）复用带缓存的 `ffmpeg -hide_banner -h full` 提取 `AVFormatContext AVOptions`，文档链接映射至 `https://ffmpeg.org/ffmpeg-formats.html#Format-Options`；
  - `topic format=<name>` / `formats=<name>` 自动合并 `muxer=<name>` 与 `demuxer=<name>` 的摘要、能力（带 `[muxer]`/`[demuxer]` 标识）、AVOptions 分组与原始输出，文档链接自动附带 `#<name>` 锚点；

    同步支持动态补全与 `common-args --help-topic`。

### Fixed
- 加固 `parseHelpTopic` 对首行直接以 `<Name> AVOptions:` 开头时的分组头识别。
