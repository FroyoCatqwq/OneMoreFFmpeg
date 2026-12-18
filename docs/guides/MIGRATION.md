# 迁移与回滚指南

OneMoreFFmpeg 仅维护最新正式发布主线，CLI 外部契约保持冻结：人类输出可调整，但 `--json` 契约、错误码、数据目录布局与 journal schema 按 [`VERSIONING.md`](../reference/VERSIONING.md) 管理。
本指南汇总版本间需要注意的迁移点与「环境搞乱后」的恢复流程。

## 1. 数据目录布局

data-root 解析优先级：`ONE_MORE_FFMPEG_HOME`（须绝对路径）→ Windows `LOCALAPPDATA/OneMoreFFmpeg` → Unix `XDG_DATA_HOME/onemoreffmpeg` 或 `~/.local/share/onemoreffmpeg`。

```text
<data-root>/
├─ apps/<provider>/<tag>/<sha16>/   # 版本化安装 + install.json
├─ current（symlink / Windows junction / current.pointer 兜底）
├─ downloads/  cache/  journal/  quarantine/  tmp/
├─ .transaction.lock
├─ providers.toml
└─ config.toml
```

布局在 v0.6–v1.3+ 保持一致；遇到不认识的字段，CLI 按严格模式处理配置（未知字段会报错），请按 [`config.example.toml`](../../config.example.toml) 对照。

## 2. 配置迁移

- TOML 1.1，`schema = "onemoreffmpeg.config/v1"`；未知字段会被严格拒绝。`v1.3.0` 在保持 `v1` 100% 向后兼容前提下新增可选节 `[output]`、`[network].http3`、`[download].min_speed_kib`、`[cache]`、`[capabilities]`、`[preflight]`（含 `[preflight.smb]`）与 `[update]`，完整说明见 [`CONFIGURATION.md`](../reference/CONFIGURATION.md) 与 [`config.example.toml`](../../config.example.toml)。
- 修改配置后先 `doctor --json` 确认健康；网络段（`network.github_api`）必须是 https（测试回环 http 除外）。
- 自定义 provider 存于 `providers.toml`，`provider add` 默认 dry-run，需 `--apply`。

## 3. journal 与事务迁移

- 写操作（`install` / `uninstall` / `upgrade` / `env set|unset`）会写入 journal 记录；`journal list --json` 查看，`journal rollback --journal <id> --apply` 支持回滚 `install`、未加 `--purge` 的 `uninstall`、`env-set` 与 `env-unset`（`env rollback` 会把原 `env-set`/`env-unset` 记录状态标记为 `rolled_back` 而不新建记录；`upgrade` 记录关联的 `install_journal_id`，若升级时使用了 `--save-old`，可通过回滚该 `install_journal_id` 恢复；`uninstall --purge` 为彻底删除，不可回滚）。
- 有 pending 记录时 `doctor` 会显示失败检查项；先回滚 pending 再做其他写操作。
- 跨进程互斥由 `<data-root>/.transaction.lock` 提供；不要手工删除该锁文件，除非确认没有正在运行的写命令。

## 4. 环境搞乱后的恢复流程

```bash
omf doctor                       # 1. 看现状
omf journal list                 # 2. 看是否有 pending
omf journal rollback --journal <id> --apply   # 3. 有 pending 就回滚
omf resolve --json > release.json && omf download --release release.json && omf install --release release.json --apply --force  # 4. 干净重装
omf env unset --apply
omf env set --apply
# 5. 开新终端
ffmpeg -version
omf doctor                       # healthy: true
```

兜底：删除 data-root 前请先 `uninstall --unset-env --apply`（或 `env unset --apply` / `one-key-uninstall-ffmpeg`）清理 shim/profile/注册表及 Windows 受管 `one-more-ffmpeg.exe` 硬链接（或旧版 `.cmd`），如通过 `completion install` 安装过自动补全也请一并执行 `completion uninstall`，否则会留下失效条目；之后整个 data-root 删除只会移除本项目自己的文件：
Linux / macOS `rm -rf ~/.local/share/onemoreffmpeg`，Windows 删除 `%LOCALAPPDATA%\OneMoreFFmpeg`，然后从 [`HOWTO.md`](HOWTO.md) §2 重走。

## 5. `v1.2 → v1.3`（含 `v1.3.1`–`v1.3.4`）升级与兼容注意事项

- **现代 64 位运行基线与四平台支持**：`amd64` 编译目标为 `GOAMD64=v2`（强制 `x86-64-v2`，放弃 `x86-64-v1` 与 `i386`），`arm64` 为 `GOARM64=v8.0`；Linux（`amd64` / `arm64`）启动期强制检查 `glibc >= 2.28`（拒绝 musl 及旧版 glibc），Windows 强制检查 Windows 10 1809 / Windows Server 2019（build `>= 17763`），macOS 强制检查 macOS 14.0 Sonoma+ Apple Silicon（`darwin/arm64`，拒绝 Intel Mac）；不满足时直接返回结构化 `OMF-E1004`。
- **`daily` / `stable` 轨道严格互斥与宿主机平台校验（`v1.3.1`–`v1.3.2`）**：实验性 `--track stable` 与默认 `daily` 不可共存，已装对立轨道时 `install`/`one-install` 在下载前直接返回 `OMF-E7001`，需使用 `upgrade --track <daily|stable>` 切换或先 `one-uninstall`；`install`/`one-install`/`upgrade` 严格要求 `--target` 与内置 provider 匹配当前宿主机（否则 `OMF-E3003`）；Linux 选用 `--provider martin-riedl` 需显式传 `--allow-nonfree`。
- **Windows 受管 `.cmd` 垫片迁移至原生 NTFS 硬链接与安全加固（`v1.3.3`–`v1.3.4`）**：从 `v1.3.2` 及更早版本升级的 Windows 用户，若原先通过 `one-install` / `env set --apply` 生成了受管 `one-more-ffmpeg.cmd`，执行 `one-more-ffmpeg update --apply` 或一次 `one-more-ffmpeg env set --apply` 即可自动迁移为原生 NTFS `one-more-ffmpeg.exe` 硬链接并清理旧 `.cmd`，彻底消除 PowerShell 5.1 / 7 传递含 `|` 参数（如 `"common-args:[-bufsize|-crf]"`）时的 `cmd.exe` 解析错误；`v1.3.4` 进一步加固了受管别名的目录锚定与删除前身份核验（`OMF-E6007`），并在非 NTFS 卷回退 `.cmd` 时发出显式 `OMF-W1005` 警告。
- **`hardware` 与 `preflight` 转正**：`v1.3.0` 正式版移除 `[experimental]` 标识与默认 JSON `experimental` 字段；裸 `preflight` 与裸 `preflight --format <fmt>` 一律返回 `OMF-E7001`，需显式指定目标；`--input` 支持本地文件、已挂载认证 **SMB2/SMB3** 共享及已认证 Windows SMB2/SMB3 UNC（含网络质量健康门禁与 1 帧解码体检），严格拒绝 SMB1、未认证 Guest 与未挂载 `smb://`。
- **`capabilities` 增强与严格校验**：`capabilities check-args` 出于安全考虑不提供 `--file`（使用位置参数或可重复 `--cmd`）；`--flags` 严格拒绝空逗号 token（如 `Video,,Timeline`）并返回 `OMF-E7001`；`common-args` 同时支持 `[-a|-b]` 与 `[-a,-b]` 写法及 `-s`/`-i` 等隐藏 CLI 参数内置兜底。
- **HTTP/3（QUIC）自动回退**：直连 HTTPS 下载与查询自动优先尝试 HTTP/3 并在失败时透明回退 HTTP/2 / HTTP/1.1（配置代理或本地回环时自动绕过）；如所在网络环境屏蔽 UDP/443 且希望跳过首次探测，可在 `config.toml` 设置 `[network] http3 = false` 或设置环境变量 `OMF_DISABLE_HTTP3=1`。
- **双分支维护策略**：`master` 分支承接最新功能与开发预览，`stable` 分支仅承载经充分验证的稳定发布版本；大功能与破坏性变更（如 JSON Summary Profile、NDJSON 流式协议等）规划于 `1.4` 版本周期。

## 6. 版本兼容

- `0.x` 阶段：同一 minor 内 JSON `data.schema` 字段只增不改；破坏性变化升 minor。
- `v1.0` 起遵循标准 SemVer：不兼容的 CLI 参数 / 退出码 / schema / 安全默认变化升 **MAJOR**。
- 外部消费者只依赖 [`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md) 与 [`ERROR_CODES.md`](../reference/ERROR_CODES.md)，不依赖内部 Go 结构体。
