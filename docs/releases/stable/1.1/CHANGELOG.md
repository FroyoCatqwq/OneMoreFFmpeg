# OneMoreFFmpeg 1.1.x 正式版更新日志

> 所属通道：`stable` · 分支系列：`1.1.x` · 返回总索引：[`CHANGELOG.md`](../../CHANGELOG.md)

## [1.1.2] — 2026-11-21

首个包含自定义 URL 目录模式的稳定版本。

### Fixed
- `--release-line` 保留大小写（`YYYYMMDDTHHMMSSZ` 时间戳快照可正确解析）。
- official provider `Rules` 逐字段覆盖生效；`SnapshotLine` 从规则读取；`StableLinePattern` 安全编译；digest 严格 hex 校验。
- GitHub Enterprise API base 不再二次追加 `/api/v3`。
- directory 模式 nonfree 需 `--allow-nonfree` 并输出 `W1006`。

### Changed
- 全量文档更新到 v1.1.2；HOWTO 清除已删除的 `--channel stable`/`release list` 等过时命令。

## [1.1.1] — 2026-11-18

v1.1.0 bugfix：聚焦自更新可靠性、进度语义与缓存正确性。本版同时移除了内置 provider 与 Scoop/dnf 支持，CLI 契约调整为 18 命令 / 17 schema。

### Fixed
- **自更新回滚**：
  - 失败时不再忽略恢复错误；`errors.Join` 同时报告"新程序安装失败"与"旧程序恢复失败"，保留唯一可恢复备份及其路径；
  - 新增 staged/verified/backup_created/replaced/committed 阶段 journal 与 `Recover()` 崩溃恢复；保留原可执行文件权限；备份清理失败记录诊断。
- **进度语义**：
  - `Progress` 拆为 `Update/Complete/Fail/Abort/Close` 四态互斥幂等；失败/取消/校验失败/提交失败不再显示 100%/completed；
  - 未知 Content-Length 不伪造百分比；TTY 与非 TTY 语义一致；进度只写 stderr。
- **缓存**：
  - key 文件名改为 SHA-256 稳定摘要（消除 `a/b` 与 `a_b` 碰撞），entry 保存 key digest 与 schema 并校验；读写错误真实传播；
  - 新增 `Prune()` 过期/损坏文件清理（限制在 cache root、不跟随 symlink）；`InvalidateErr` 不吞 I/O 错误。
- **capabilities**：缓存读写统一走 `internal/cache` 的 JSON/锁/原子写辅助，业务层只保留 fingerprint 与有效性判断。
- **版本校验**：自更新只接受严格 `X.Y.Z`（拒绝缺/多/空字段、非数字、前导零、溢出、prerelease），数值语义比较；`v` 前缀由 Check 规范化。
- **Windows 测试**：自更新替换/恢复用可注入 `FileOps` 在临时文件上测试，Windows CI 不再跳过核心替换路径。

### Changed
- 文档：README 澄清"用户主动 update"与"后台自动更新"的区别；CHANGELOG/VERSIONING/安装指南/第三方声明同步到 v1.1.1。
- 新增：全盘扫描（`detect --scan` / `--dir --recursive`）要求 elevated 权限（Linux root/sudo，Windows Administrator/SYSTEM），防止普通权限下无效的全盘遍历。

## [1.1.0] — 2026-11-18

首个 MINOR 版本：新增自更新与下载进度条两个功能，并保持 CLI 契约稳定扩充。

### Added
- **`update` 命令（自更新）**：
  - 默认 dry-run 检查 GitHub Releases 最新稳定版，`--apply` 下载并校验 SHA-256 后原子替换当前可执行文件；Windows 采用旧文件改名策略，失败自动回滚。
  - 新增 `onemoreffmpeg.update/v1` schema。
- **下载进度条**：TTY 显示进度条+百分比+ETA；CI/重定向输出阶段日志（无动画字符）；`--json` 仅 stdout JSON；进度走 stderr 不污染数据。
- **日志框架接入业务层**：`log/slog` + `lmittmann/tint`，install/download/capabilities 等通过 `logging.FromContext(ctx)` 输出调试日志，`--log-level` / `--quiet` 控制。
- **独立 `internal/output` 层**：CLI 与下载层不再直接使用 JSON/表格/进度第三方库（encoding/json/v2、go-pretty、tidwall/pretty 封装在 output 包内）。
- **独立 `internal/cache` 层**：基于 otter 的内存缓存 + 磁盘持久化（TTL、原子写），调用方不直接接触缓存库。

### Changed
- 能力缓存写入改为原子写 + `internal/lock` 的 OS 级跨进程锁；fingerprint 含 FFmpeg 二进制内容 hash，替换二进制自动失效。
- 引入依赖：`jedib0t/go-pretty/v6`、`tidwall/pretty`、`maypok86/otter/v2`、标准库 `encoding/json/v2`；`gofrs/flock` 继续作为文件并发锁。
