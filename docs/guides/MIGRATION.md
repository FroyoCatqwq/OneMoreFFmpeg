# 迁移与回滚指南

> **文档定位**：数据目录、跨版本升级注意事项与异常恢复速查 · **适用版本**：`v1.3.x` / `v1.4.0-pre3` · **版本规范**：[`VERSIONING.md`](../reference/VERSIONING.md) · **`--where` 参考**：[`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)

CLI 外部契约按主/次版本分阶段演进：在 `v1.4.0-pre3` 预览阶段，传统 `--json`（`onemoreffmpeg.result/v1`）与 `--lae-compat` 已正式标记为 **`[DEPRECATED]`**（继续保留向后兼容，计划在 `v1.4.x` 逐步移除），全面转向新版数据契约 v2（`--output-format`，`omf.*/v2`）。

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

该布局在 `v0.6`–`v1.4.0-pre3` 保持兼容；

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

## 3. `v1.3 → v1.4`（预览版 `v1.4.0-pre1` – `v1.4.0-pre3`）破坏性升级与迁移要点

> **重要提醒（所有 `v1.3.x` 用户必读）**：`v1.4` 是架构与数据契约大版本升级，包含不兼容变更。**所有 `v1.3.x` 用户在升级或测试 `v1.4.0-pre3` 时，请重新安装/更新可执行文件，并在首次执行能力探测时使用 `--refresh` 刷新本地缓存**；稳定版 `stable` 分支仍停留在 `v1.3.5`。

| 主题 | 变更要点与迁移建议 |
|---|---|
| **重新安装与更新** | 获取 `v1.4.0-pre3` 对应平台二进制覆盖原程序，或在已有版本上运行 `one-more-ffmpeg update --prerelease --apply` 完成原子升级与补全脚本刷新；升级后建议运行一次 `one-more-ffmpeg doctor` 与 `one-more-ffmpeg capabilities --refresh`。 |
| **数据契约 v2（`--output-format`）** | 新增 `--output-format json\|ndjson\|cbor\|cbor-seq`、`--detail compact\|standard\|full`、`--where`（`[EXPERIMENTAL]`）、`--limit`、`--cursor`、`--output`、`--no-cache`。v2 信封顶层 `schema` 统一为 `omf.<domain>/v2`（错误为 `omf.error/v2`），内层 `data` 彻底移除冗余 `data.schema` 字段；流式帧遵循 `meta` / `item` / `end` / `error` 序列（`seq >= 1`）。 |
| **弃用项（`[DEPRECATED]`）** | 旧版 `--json`（`onemoreffmpeg.result/v1`）与 `--lae-compat` 在 `v1.4.0-pre3` 正式标记为 `[DEPRECATED]`，仍保持向后兼容但计划在 `v1.4.x` 逐步移除；请尽快迁移到 `--output-format json\|ndjson\|cbor\|cbor-seq`。 |
| **`[EXPERIMENTAL]` `--where` 动态过滤** | `--where` 标记为实验性，全面支持所有 v2 命令在 `--output-format json\|ndjson` 下搭配全部三档 `--detail compact\|standard\|full`（默认 `compact`），按实际投影出的 JSON 字段树动态匹配，支持子字段（如 `verify_commands`）、非布尔真值与 `expr-lang` 扩展语法（管道 `\|`、`?.`、`??`、`let`、切片、集合函数等）；`text`/`cbor`/`cbor-seq`/已弃用 `--json` 仍返回 `OMF-E1001`（人类模式请用 `--match`/`--flags`/`--status`）。完整语法见 [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)。 |
| **已接入 v2 投影器的命令** | `version`、`detect`、`validate`、`hardware`、`capabilities`（含 `list`/`encoders` 等 15 种快捷子命令与 `check-args`）、`preflight`、`doctor`、`provider list/add`、`env status/set/unset/rollback`、`journal list`、`update` 均已支持 `compact\|standard\|full` 三档投影；`preflight` 与 `capabilities check-args` 在 `full` 档位会对 `raw_probe_stderr` 施加截断上限。 |
| **TTY 二进制保护与原子写入** | 向交互式终端直接输出 `cbor` / `cbor-seq` 会被拒绝（返回 `OMF-E1001`），必须重定向管道或传入 `--output <file>`（使用临时文件 + 原子重命名落盘）。 |
| **正式 Schema / CDDL 校验** | v2 契约提供 Draft 2020-12 JSON Schema（`internal/core/contractv2/schema/*.schema.json`）、RFC 8610 CDDL（`internal/core/contractv2/cddl/contract_v2.cddl`）及跨语言黄金测试向量（`testdata/vectors_v2.json`），外部消费方可直接据此生成强类型解析器。 |
| **可选外部工具（`jq` / `rg`）** | `jq` 与 `ripgrep`（`rg`）不再内置自动下载器或随包分发；如需在外部脚本中配合使用，请用户自行手动安装并添加到系统环境变量 `PATH`。 |

## 4. `v1.2 → v1.3`（含 `v1.3.1`–`v1.3.5`）升级要点

| 主题 | 变更要点与应对 |
|---|---|
| **运行基线升级** | `amd64` 要求 `x86-64-v2`、Linux 要求 `glibc >= 2.28`（拒绝 musl）、Windows 要求 Win10 1809 / Server 2019+、macOS 仅支持 14.0+ Apple Silicon；不满足启动返回 `OMF-E1004`。 |
| **轨道互斥与平台校验** | `daily` 与 `--track stable` 互斥，已装对立轨道时 `install`/`one-install` 在下载前返回 `OMF-E7001`，请改用 `upgrade --track <daily\|stable>`；`install`/`one-install`/`upgrade` 严格校验 `--target` 与宿主机一致（否则 `OMF-E3003`）。 |
| **Windows 受管别名迁移** | `v1.3.3+` 在 NTFS 上改用原生硬链接 `one-more-ffmpeg.exe` 替代 `.cmd`；从 `v1.3.2` 及更早版本升级后执行一次 `update --apply` 或 `env set --apply` 即可自动迁移，消除 PowerShell 传递含 `|` 参数被 `cmd.exe` 截断的问题；非 NTFS 回退 `.cmd` 时会发出 `OMF-W1005` 告警。 |
| **新增转正能力与严格校验** | `hardware` 与 `preflight` 转正（裸 `preflight` 返回 `OMF-E7001`；`--input` 支持本地与已认证 SMB2/3）；`capabilities --flags` 拒绝空逗号 token；`common-args` 同时支持 `[-a\|-b]` 与 `[-a,-b]`。 |
| **HTTP/3 自动回退** | 直连 HTTPS 默认优先 HTTP/3 并透明回退 HTTP/2/1.1；屏蔽 UDP/443 的网络可在 `config.toml` 设 `[network] http3 = false` 或环境变量 `OMF_DISABLE_HTTP3=1`。 |
