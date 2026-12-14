# OneMoreFFmpeg 使用教程

> 面向第一次使用的用户；内置版可用 `one-more-ffmpeg --in-detail-usage` 查看；Linux 可用 `man ./docs/reference/man/one-more-ffmpeg.1` 查看 man 页。

---

## 1. 第一次使用注意

1. 写操作默认 dry-run：`install`、`uninstall`、`env set/unset/rollback`、`journal rollback`、`provider add`、`update` 都需要 `--apply` 才修改文件；`upgrade`（支持 `--check`/`--dry-run`/`--save-old`）、一键命令 `one-key-install-ffmpeg`（别名 `one-install`/`one-key-install`） / `one-key-uninstall-ffmpeg`（别名 `one-uninstall`/`one-key-uninstall`）与 `completion install|uninstall` 默认直接应用（可用 `--dry-run` 预览）；`download` 与能力缓存会立即写文件。
2. 所有命令默认输出精简人类可读文本；传入 `--json` 时 stdout 只输出 JSON、诊断写 stderr（脚本请始终加 `--json`）。
3. 调用 `ffmpeg`/`ffprobe`/`ffplay` 的具体命令行默认不展示以保持输出整洁；开启日志（`--log-level info|debug|trace` 或 `config.toml` 配置 `log.level = "debug"|"trace"`）时会在 stderr 以结构化日志打印完整可复现命令（能力缓存命中也会记录）；JSON 结果通过可选 `command_line` 字段提供可复现命令。
4. 没有配置文件时使用内置默认值；启动时**不打印任何提示**，也不写标记文件。需要完整说明用 `--in-detail-usage` 或读本文档。
5. data root 由 `ONE_MORE_FFMPEG_HOME` 决定；未设置时 Windows 为 `%LOCALAPPDATA%\OneMoreFFmpeg`，Linux 为 `$XDG_DATA_HOME/onemoreffmpeg` 或 `~/.local/share/onemoreffmpeg`。
6. nonfree 构建必须显式 `--allow-nonfree`，且只在本机使用；不会随公开产物分发。
7. 写操作会写 journal；出问题先用 `journal list --json` 找 ID，再 `journal rollback --journal <id> --apply --json`。
8. `update` 用于自更新 CLI 本身（默认严格只读检查，`--apply` 才替换，`--recover` 崩溃恢复）；能力缓存按 FFmpeg 二进制内容指纹失效，替换二进制后下次采集自动重建。
9. 网络下载支持 `--proxy`（HTTP/HTTPS/SOCKS5/SOCKS5H 或 `ONE_MORE_FFMPEG_PROXY`/`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`）、`[network].ca_path` 私密 CA 与 `--github-mirror`（默认 `auto` 直连失败自动回退 `gh-proxy.com` / `gh-proxy.org` 加速）。
10. 下载进度按环境自适应：TTY 显示动画进度条，CI / 输出重定向显示阶段日志，`--json` 与 `--quiet` 不渲染；进度信息只走 stderr。
11. 调试或查看所执行的 FFmpeg 命令行可用 `--log-level info|debug|trace` 输出日志到 stderr，`--quiet` 只留错误（并隐藏进度条）；JSON 模式下日志记录也走 stderr，不污染 stdout。

## 2. 快速开始（Windows）

```powershell
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe version
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe detect
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities                 # 自动发现并输出 19 项能力摘要
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities --dir C:\ffmpeg --json
```

只查一类能力、常用参数或单个 help topic（真正只运行对应 FFmpeg 命令，输出完整可读标志、缩进枚举可选值与带锚点的 FFmpeg 官方文档链接）：

```powershell
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities formats --match mp4
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities pix-fmts                  # 默认直接输出完整解释表格
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities pix-fmts --raw            # 加 --raw 输出 FFmpeg 原生原始表
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities encoders --match h264 --flags video
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities filters --flags timeline
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities options --match pix_fmt
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities options basic
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities common-args -bufsize
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities common-args "[-bufsize|-crf]"
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities common-args -c:v
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities common-args -crf --help-topic encoder=libx264
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities --help-topic common-args=-bufsize
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities topic formats --match probesize
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities topic format=mp4
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities --help-topic formats=mp4 --match editlist
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities topic encoder=libopenh264
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities topic filter=scale --match matrix
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities --only encoders --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe capabilities --raw topic encoder=libx264
```

支持全部 15 种单列表（既可用快捷子命令也可用 `capabilities list <kind>` 或 `--only <kind>`）：`formats`、`encoders`、`decoders`、`codecs`、`filters`、`hwaccels`、`protocols`、`bsfs`、`muxers`、`demuxers`、`devices`、`pix-fmts`（`pixel_formats`）、`layouts`（`channel_layouts`）、`sample-fmts`（`sample_formats`）、`buildconf`。单类与单 topic 探测同样支持 `--cache-dir` / `--no-cache` / `--refresh` / `--raw`；未指定 `--dir`/`--ffmpeg`/`--installation-id` 时自动发现已验证安装。除 `buildconf` 外所有 FFmpeg 调用统一附加 `-hide_banner`。

## 3. 默认官方 provider + 自定义 provider

`resolve` 不带 `--provider` 时默认使用内置 **official** provider（未指定 `--target` 时会自动匹配当前主机平台：`win64` 或 `linux64`）：查询 FFmpeg-Builds 的 `latest` release，选 master 最新快照 / gpl / static / x86_64 资产。稳定版（n*）暂不支持；系统要求请查看上游 README（warning 会给出链接）。

```powershell
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe resolve --json > release.json
```

也可以注册自己的 URL + SHA-256（直链模式）或自建索引目录（目录模式，支持 http/https，`official` 与 `custom` ID 保留不可用）：

```powershell
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe provider add --id my-ffmpeg --url https://example.invalid/ffmpeg.zip --sha256 <64位SHA256> --apply --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe provider add --id my-mirror --mode directory --name ffmpeg --url https://example.invalid/ffmpeg/ --apply --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe provider list --json
```

自定义来源的版本与资产完全由你提供的 URL 决定。nonfree 变体需 `--allow-nonfree`，且只能本地使用、不可再分发。

## 4. 解析、下载、安装（与一键命令）

```powershell
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe resolve --provider my-ffmpeg --target win64 --json |
  Out-File -Encoding utf8 .\release.json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe download --release .\release.json --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe install --release .\release.json --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe install --release .\release.json --apply --emit-trio-lock --json
# 或一条命令完成默认安装与 PATH 配置（别名 one-install）：
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe one-install
# 如需走 SOCKS5 代理或优先走 gh-proxy 加速：
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe --proxy socks5://127.0.0.1:1080 --github-mirror gh-proxy one-install
```

PowerShell 7 推荐 `Out-File -Encoding utf8`；PowerShell 5 的 `>` 会生成 UTF-16LE，程序也能读取，但建议显式指定编码。

`install --apply` 会：校验归档 SHA-256 → 安全解压（支持 256 MiB+ 字典 `.tar.xz`）→ 保留 `bin/` 与 LICENSE/README → 运行 `ffmpeg -hide_banner -version` / `ffprobe -hide_banner -version` → 写 `install.json` → 切换 `current`（Windows junction，Linux symlink）→ 写 journal → **默认自动执行多 Shell 环境变量与 PATH 配置**（传 `--no-env` 或 `--no-current` 可跳过）。

## 5. 环境与健康检查

```powershell
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe env status --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe env set --json            # dry-run
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe env set --apply --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe doctor --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe doctor --strict --json    # 不健康时退出 1
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe completion detect            # 识别当前 Shell（支持 bash/zsh/fish/pwsh/powershell，拒绝 cmd）
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe completion install           # 自动检测当前 Shell 并一键安装动态补全（支持 --dry-run / --shell / --path）
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe completion uninstall         # 卸载受管补全启动块
```

Windows `env set` 写 HKCU\Environment（包含 `<data-root>\current\bin` 与 `one-more-ffmpeg` 所在目录，并在带版本后缀的 exe 旁生成受管 `one-more-ffmpeg.cmd`）并广播 `WM_SETTINGCHANGE`；Linux 写 `~/.local/bin` shims（`ffmpeg`/`ffprobe`/`ffplay`/`one-more-ffmpeg`）并维护 `~/.profile`、`~/.bashrc`、`~/.zshrc`、`~/.config/fish/conf.d/onemoreffmpeg.fish` 托管块（`--no-shell-rc`、`--no-path`、`--no-variables`、`--lae-compat` 可控制内容）。当前进程不会立即看到新的 PATH，请打开新终端。`doctor` 默认退出 0，即使 `healthy=false`，脚本必须读取 `data.healthy`；加 `--strict` 后不健康会返回 `OMF-E6006` 并退出 1（报告在 `details.report`）。

系统级（全局）环境：`env set --system --apply` 写 Windows HKLM 系统环境或 Linux `/usr/local/bin` + `/etc/profile.d/onemoreffmpeg.sh` + `/etc/fish/conf.d/onemoreffmpeg.fish`（若存在 `/etc/zsh` 则含 `/etc/zsh/zshenv`）。授权——以 Administrator/root 直接运行可放行；未提权时 dry-run 可加 `--authorize-system` 预览，但 `--apply` 必须真正提权（`--authorize-system` 只记录同意、不能替代提权），否则 `OMF-E6003`。工具不会自动 sudo/提权；例如全局安装到 `/root` 必须自行用 `sudo` 运行。详见 [`SYSTEM_REQUIREMENTS.md`](../reference/SYSTEM_REQUIREMENTS.md)。

## 6. 升级、卸载与回滚

```powershell
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe upgrade --check                       # 仅检查是否有新版 FFmpeg
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe upgrade                               # 自动升级 FFmpeg 并删除上一版本
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe upgrade --save-old                    # 自动升级 FFmpeg 并保留上一版本
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe uninstall --apply --json              # 自动选中 current 或唯一托管安装
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe uninstall --current --unset-env --apply
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe uninstall --installation-id inst-... --apply       # 同时识别 detect 与 install 输出的 ID
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe uninstall --installation-id inst-... --purge --apply # 彻底删除，不进 quarantine
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe one-uninstall --json                  # 一键卸载 + env unset（one-key-uninstall-ffmpeg 别名）
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe journal list --json
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe journal rollback --journal journal-... --apply --json
```

`upgrade` 默认自动继承当前受管安装的来源与变体（`provider`/`variant`/`linkage`/`target`，可显式传参覆盖），严格按“先下载校验 → 解压验证新三件套 → 原子切换 `current` 并刷新环境 → 再删除上一版本”顺序执行；传入 `--save-old` 可保留上一版本，传入 `--dry-run` / `--check` 仅预览不改动磁盘。

`uninstall` 默认把安装目录移到 `<data-root>/quarantine/<journal-id>/`（可用 `journal rollback` 完整恢复），加 `--purge` 可彻底删除释放磁盘空间；不会删除下载归档、provider 或非本项目管理目录。除 `--root` / `--release` / `--provider --release-tag` 外，还支持 `--current`、`--installation-id`（同时识别 `detect` 与 `install` 输出的 ID，并支持动态 Tab 补全）、以及省略定位参数时自动选中 active `current`（或唯一已安装目录）；加 `--unset-env` 可清理托管的 PATH 与环境变量（卸载非 `current` 旧版本时自动保留激活环境）。`journal rollback` 支持 install（含复用安装回滚）、uninstall（未 `--purge`）、env-set、env-unset。

## 7. 自更新与日志

```powershell
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe update --json                    # 检查正式版（默认通道），严格只读
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe update --prerelease --json       # 检查预览版与正式版（或 --channel prerelease）
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe update --apply --json            # 下载+校验+替换
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe update --prerelease --apply      # 升级到最新预览版或正式版
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe update --recover --json          # 崩溃恢复
.\one-more-ffmpeg-v1.2.13-windows-amd64.exe download --release .\release.json --log-level debug --json
```

`update` 默认严格只读 dry-run（人类输出与 `update --help` 同时附带更新日志与 Releases 链接，JSON 返回 `channel` / `prerelease` / `changelog_url` / `release_url`）；默认对正式版仅检查稳定发布，对已安装的预览版自动跟踪更新预览版与正式版，也可显式传 `--prerelease` 或 `--channel stable|prerelease` 切换通道（按严格 SemVer 2.0.0 优先级比较，同号正式版优先于预览版）。`--apply` 时按平台选产物（下载使用连接阶段超时而不受 30 秒整包超时限制，并支持 `--proxy` 与 `--github-mirror` 回退）、校验 release asset 的 SHA-256，成功后原子替换当前可执行文件（Windows 正在运行的可执行文件改名为 `.old` 并提交 `committed` 状态；若立即删除被系统锁定，会在下一次运行 `update --apply` 或 `update --recover` 时静默自动清理，不影响当前进度条完成行与退出）。`--check` 与 `--apply` 互斥，`--prerelease` 与 `--channel stable` 互斥，`--recover` 不能与其它 update 标志同用；非 amd64 平台不支持自更新（`OMF-E3007`）。返回 `onemoreffmpeg.update/v1` data schema，字段见 [`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md)。

日志：全局 `--log-level error|warn|info|debug|trace`（显式传入 `info`/`debug`/`trace` 或配置 `debug`/`trace` 时输出所执行的 `ffmpeg` 命令行；`trace` 比 `debug` 更详细）、`--quiet`（只留错误，优先于 `--log-level`，同时抑制命令日志与进度条）。日志走 stderr（默认 `tint` 文本格式；在 `config.toml` 中设置 `[log] json = true` 时切换为 `slog` JSON handler），`--json` 模式下 stdout 仍只有结果信封。

进度条：`download`、`install`、`upgrade`、`one-install` 与 `update --apply` 输出进度。TTY 使用 `vbauerster/mpb/v8` 渲染动态进度条（百分比、速率 + ETA）；在 CI（`CI` / `GITHUB_ACTIONS` / `GITLAB_CI`）、`TERM=dumb`、`NO_COLOR` 或非 TTY 输出重定向时改为阶段日志（`label: 25%` / `50%` / `75%` 与 `label: completed 100% (<size>)`，无控制字符）；`--json` 与 `--quiet` 不渲染。进度只写 stderr。

## 8. Linux man 页

```bash
man ./docs/reference/man/one-more-ffmpeg.1
# 或安装后
sudo cp docs/reference/man/one-more-ffmpeg.1 /usr/local/share/man/man1/
mandb 2>/dev/null || true
man one-more-ffmpeg
```

## 9. 故障排查

| 现象 | 处理 |
|---|---|
| `E7001` | 参数组合非法，看 `--help` |
| `E7003` | JSON/schema 不匹配，检查 `--release` 文件 |
| `E3010` | `latest` 缺少 release_id/published_at/asset_sha256 |
| `E4002` | 归档 SHA-256 与 pin 不一致；`update --apply` 也会校验资产 digest |
| `E5008` | 安装后三件套无法运行 |
| `E6007` | 试图删除/覆盖非本项目管理文件 |
| `E6009` | data-root 或能力缓存正被另一进程加锁，稍后重试 |
| `update` 显示无更新但版本确实落后 | 检查网络与 stderr 日志（`--log-level debug`）；非 amd64 平台不支持自更新 |
| `OMF-E6003` on `detect --scan` | 全盘扫描需提权：Linux 用 sudo/root，Windows 用 Administrator/SYSTEM；或改用 `--scan --roots <具体目录>` |
| `doctor healthy=false` | 查看 `checks[]` 中失败的项 |
| 能力检测结果疑似过时 | 确认是否替换过 FFmpeg 二进制；缓存按内容指纹自动失效，必要时 `--refresh` |
| `journal_pending` 非空 | `journal list --json` 后 rollback 或人工确认 |
