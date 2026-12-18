# 迁移与回滚指南

> **文档定位**：数据目录、跨版本升级注意事项与异常恢复速查 · **适用版本**：`v1.3.x` · **版本规范**：[`VERSIONING.md`](../reference/VERSIONING.md)

CLI 外部契约保持冻结：`--json` 字段、错误码、数据目录布局与 journal schema 严格遵循 SemVer 2.0.0。

## 1. 数据目录布局

优先级：`ONE_MORE_FFMPEG_HOME`（须绝对路径）→ Windows `LOCALAPPDATA/OneMoreFFmpeg` → Unix `XDG_DATA_HOME/onemoreffmpeg` 或 `~/.local/share/onemoreffmpeg`。

```text
<data-root>/
├─ apps/<provider>/<tag>/<sha16>/   # 版本化安装 + install.json
├─ current                          # symlink / Windows junction / current.pointer 兜底
├─ downloads/  cache/  journal/  quarantine/  tmp/
├─ .transaction.lock
├─ providers.toml
└─ config.toml
```

该布局在 `v0.6`–`v1.3+` 保持兼容；

配置文件（TOML 1.1，`schema = "onemoreffmpeg.config/v1"`）按严格模式解析，未知字段会被拒绝，
请对照 [`config.example.toml`](../../config.example.toml) 与 [`CONFIGURATION.md`](../reference/CONFIGURATION.md)。

## 2. 事务与环境异常恢复

所有写操作（`install` / `uninstall` / `upgrade` / `env set|unset`）均写入 journal 并由 `<data-root>/.transaction.lock` 串行化（无正在运行的写命令前勿手工删除锁文件）。

当 `doctor` 提示不健康或存在 `pending` 记录时：

```bash
omf doctor                                      # 1. 诊断现状
omf journal list                                # 2. 检查是否存在 pending 记录
omf journal rollback --journal <id> --apply     # 3. 回滚 pending（uninstall --purge 不可回滚）
omf one-install --force                         # 4. 干净重装并重建环境（或手动 env unset/set）
# 5. 重开终端验证
ffmpeg -version && omf doctor
```

彻底清理 data-root 前，请先执行 `omf uninstall --unset-env --apply`（或 `omf one-uninstall`）与 `omf completion uninstall`，
再删除 `%LOCALAPPDATA%\OneMoreFFmpeg`（Windows）或 `~/.local/share/onemoreffmpeg`（Linux/macOS）。

## 3. `v1.2 → v1.3`（含 `v1.3.1`–`v1.3.4`）升级要点

| 主题 | 变更要点与应对 |
|---|---|
| **运行基线升级** | `amd64` 要求 `x86-64-v2`、Linux 要求 `glibc >= 2.28`（拒绝 musl）、Windows 要求 Win10 1809 / Server 2019+、macOS 仅支持 14.0+ Apple Silicon；不满足启动返回 `OMF-E1004`。 |
| **轨道互斥与平台校验** | `daily` 与 `--track stable` 互斥，已装对立轨道时 `install`/`one-install` 在下载前返回 `OMF-E7001`，请改用 `upgrade --track <daily\|stable>`；`install`/`one-install`/`upgrade` 严格校验 `--target` 与宿主机一致（否则 `OMF-E3003`）。 |
| **Windows 受管别名迁移** | `v1.3.3+` 在 NTFS 上改用原生硬链接 `one-more-ffmpeg.exe` 替代 `.cmd`；从 `v1.3.2` 及更早版本升级后执行一次 `update --apply` 或 `env set --apply` 即可自动迁移，消除 PowerShell 传递含 `|` 参数被 `cmd.exe` 截断的问题；非 NTFS 回退 `.cmd` 时会发出 `OMF-W1005` 告警。 |
| **新增转正能力与严格校验** | `hardware` 与 `preflight` 转正（裸 `preflight` 返回 `OMF-E7001`；`--input` 支持本地与已认证 SMB2/3）；`capabilities --flags` 拒绝空逗号 token；`common-args` 同时支持 `[-a\|-b]` 与 `[-a,-b]`。 |
| **HTTP/3 自动回退** | 直连 HTTPS 默认优先 HTTP/3 并透明回退 HTTP/2/1.1；屏蔽 UDP/443 的网络可在 `config.toml` 设 `[network] http3 = false` 或环境变量 `OMF_DISABLE_HTTP3=1`。 |
