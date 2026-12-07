# v1.2.2（2026-12-07，正式版）

全量代码安全与可靠性审查修复版本，并引入 `vbauerster/mpb/v8` 进度条与增强版 `uninstall` 命令。17 个 `/v1` JSON schema、错误码与 `<data-root>` 布局保持完全向后兼容。
产物：Windows x64 / Linux x64 二进制、`SHA256SUMS.txt`、build provenance（手动下载，无包管理器）。

## 主要变更

- **引入 `github.com/vbauerster/mpb/v8`（`v8.17.0`）并加固进度条并发收尾**：
  - 在 `internal/infra/output` 中以 `mpb/v8` 替换 `go-pretty/v6/progress`（保留 `go-pretty/v6/table` 渲染表格），消除 `Update` 与 `Complete`/`Fail`/`Abort` 并发竞争、`total == 1` 提前 100% 及终态后继续写行问题；明确暂缓引入 `bytedance/sonic`（继续使用 Go 1.27 标准库 `encoding/json/v2`）。
- **修复 Windows 自更新备份清理与状态机崩溃恢复缺陷**：
  - 修复 Windows 上 `update --apply` 尝试立即删除仍在运行的 `.old` 备份触发 `WRN update backup cleanup failed` 并穿插进活跃进度条的问题；
  - 加固 `selfupdate` 状态机：启动前先检测遗留 `.old` 与未完成恢复状态防止覆盖崩溃元数据、写前日志（write-ahead `backup_created`）、回滚后清理残留 staging/state、只读 `--check` 不生成 `.update.lock`、按最高 SemVer 选择新版、`retryTransport` 响应 `ctx` 取消且默认 `MaxAttempts=3`。
- **修复多平台安装、解压、下载与环境安全高危缺陷**：
  - **Windows 注册表与 NTFS Junction 修复**：修复 `registryEnvStore.Set` 未带 `QUERY_VALUE` 导致 Windows `REG_EXPAND_SZ` 类型 `PATH` 被改写为 `REG_SZ` 的严重问题；修复 NTFS Junction `PrintNameOffset` 偏移 2 字节缺陷并在 `platform.ResolveLink` / `NoSymlinkComponents` 全面兼容 Windows Junction 与 Go 1.23+ `winsymlink=1`；
  - **多段 tar 安装修复**：修复 `install.Run` 私有归档拷贝仅取 `filepath.Ext` 导致 `.tar.xz`/`.tar.gz`/`.tar.zst` 安装全部失败的问题；隔离解压目录与 `stage` 目录；消除失败路径双重回滚误删；完善 `--no-current` 与复用安装 journal 回滚语义；
  - **安全与权限加固**：修复 `validManagedShimBody` 单引号转义绕过漏洞、收紧 `env` 回滚备份与 scope 校验、修复 POSIX `env.Status`/`doctor` 对托管 shim 目录的 `path_contains_current` 判定、避免大体积非托管二进制写入 journal；`journal.Write` 改为 `fsatomic` 原子写并校验 `Schema`/`ID`；`cache.Store` 强制内存 TTL 与 `lockedfile.Read` 剪枝；
  - **Provider / CLI / App 全链路修复**：加固 `official` / `urlpolicy` / `directory` / `github` 重定向与 URL/TLS 代理策略；修复 `journal rollback` 锁外读取竞态、`one-key-*` 预授权与部分失败自动回滚、`detect` 稳定指纹与根排序、`capabilities` 部分失败不污染缓存、`--json h` / `--help=true` 拦截、`mise.toml` 失效 fuzz 路径等。
- **完善 `uninstall` 易用性与全量文档**：
  - `uninstall` 新增 `--current`、`--installation-id`（`os.OpenRoot` 安全扫描 + 歧义校验）、`--unset-env` 与默认自动定位激活 `current`/唯一安装；
  - 更新 `THIRD_PARTY_NOTICES.md`、`README.md`、`docs/guides/*`、`docs/reference/*`、`docs/development/*` 与 man 手册。

## 安装

```bash
# Linux
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.2/one-more-ffmpeg-v1.2.2-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.2/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
```

Windows 下载 `one-more-ffmpeg-v1.2.2-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。
详见 [`安装指南`](../guides/INSTALL.md)。

## 验证

Windows（`go1.27.4 windows/amd64`）与 WSL2 Arch Linux 全套 `gofmt`、`go fix -diff`、`go vet`、`golangci-lint v2.15.0`、`go test -count=1 ./...`、Clang+LLD `-race` 及 `CGO_ENABLED=0` 双平台交叉编译全部通过。
