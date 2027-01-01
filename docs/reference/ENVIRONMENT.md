# 环境变量与 PATH 管理

> **文档定位**：环境变量、PATH 与代理策略权威参考 · **适用版本**：`v1.4.13` · **平台细则**：[`PLATFORM_ENVIRONMENT.md`](PLATFORM_ENVIRONMENT.md)
>
> **原则**：默认只读、显式写入、先备份后修改、可回滚；不做包管理器识别与共存逻辑。

## 1. 管理的变量

| 变量 | 用途 | 写入方 |
|---|---|---|
| `PATH` | 让 `ffmpeg` 在 shell 中可见 | 仅显式 `env set` |
| `ONE_MORE_FFMPEG_DIR` | 本项目首选 trio 根目录 | 仅显式 `env set` |
| `FFMPEG_DIR` | 通用 FFmpeg 根目录 | 可选写入，需显式 |
| `HTTPS_PROXY` / `HTTP_PROXY` / `ALL_PROXY` / `NO_PROXY` | 网络代理（含 HTTP/HTTPS/SOCKS5/SOCKS5H） | 只读，不持久化 |
| `ONE_MORE_FFMPEG_PROXY` / `ONE_MORE_FFMPEG_GITHUB_MIRROR` | 代理与 GitHub 镜像加速设置（优先于标准代理环境变量） | 只读，不持久化 |
| `ONE_MORE_FFMPEG_GITHUB_API` / `ONE_MORE_FFMPEG_CA_PATH` | 自定义 GitHub API 端点（仅允许 HTTPS 或 loopback HTTP）与私有 CA 证书路径 | 只读，不持久化 |
| `OMF_DISABLE_HTTP3` | 设为 `1`/`true` 时禁用直连 HTTPS 下载及 `[EXPERIMENTAL]` `serve`/`client` 的 HTTP/3（QUIC）监听/探测，直接走 TCP HTTP/2 | 只读，不持久化 |
| `OMF_SMB_MAX_RTT_MS` / `OMF_SMB_MAX_JITTER_MS` / `OMF_SMB_MIN_MBPS` | 覆盖 `preflight --input` 的 SMB2/SMB3 网络健康门禁阈值 | 只读，不持久化 |
| `OMF_RPC_ENDPOINT` | `[EXPERIMENTAL]` 覆盖 `client` 默认连接的 Connect-RPC v2 端点（支持规范前缀 `local` / `pipe://` / `unix://` / `https://` / `quic://` / `http://`；旧别名 `h3://`/`h2://`/`h2c://` 自动归一化并提示 `OMF-W1010`） | 只读，不持久化 |
| `OMF_RPC_TOKEN` | `[EXPERIMENTAL]` 为 `serve` / `client`（及 `mcp serve --listen` 兜底）配置 Bearer Token 鉴权（等价 `--auth-token`，保护 `/omf.v2.Service/*`） | 只读，不持久化 |
| `OMF_MCP_TOKEN` | `[EXPERIMENTAL]` 为 `mcp serve --listen` 配置 Bearer Token 鉴权（优先于 `OMF_RPC_TOKEN`） | 只读，不持久化 |
| `OMF_DEFAULT_FFMPEG` / `OMF_DEFAULT_DIR` / `OMF_DEFAULT_INSTALLATION_ID` / `OMF_DEFAULT_FROM_ENV` | `[EXPERIMENTAL]` 为 `serve` 与 `mcp serve` 配置默认 FFmpeg 目标（等价 `--default-ffmpeg`/`--default-dir`/`--default-installation-id`/`--default-from-env`；最多设置一项；单次请求显式指定目标或 RPC/MCP `X-OMF-Default-*` 请求头时优先覆盖） | 只读，不持久化 |
| `OMF_ISOLATED` | 设为 `1`/`true` 时在 CLI、Connect-RPC 与 MCP 跨传输层一致开启便携隔离模式（跳过宿主机 `ONE_MORE_FFMPEG_DIR`/`FFMPEG_DIR` 与系统常见目录，保留显式 `--dir`、受管安装与 `PATH`；CLI 显式传 `--isolated=false` 可覆盖） | 只读，不持久化 |
| `OMF_INSECURE_HTTP` | 设为 `1`/`true` 时允许 `serve` / `mcp serve` 启动明文 TCP `http://`（`h2c`）监听（等效 `--insecure-http`，输出 `OMF-W1008` 安全告警；无 TLS 加密，未配 `OMF_RPC_TOKEN`/`OMF_MCP_TOKEN`/`--auth-token` 时无鉴权） | 只读，不持久化 |
| `ONE_MORE_FFMPEG_HOME` | data root 覆盖 | 只读，本项目不写 |

覆盖本项目管理的两个变量（旧值写入 journal 供回滚），不触碰其它变量。

Windows 环境变量名不区分大小写：`env status` 按规范名（`FFMPEG_DIR` / `ONE_MORE_FFMPEG_DIR`）报告，进程环境中诸如 `ffmpeg_dir` 的小写写法也会被识别并归一到规范名。

默认作用域为用户级。`env set/unset --system` 切换到系统级（Windows HKLM 系统环境；Linux `/usr/local/bin` + `/etc/profile.d/onemoreffmpeg.sh` + `/etc/fish/conf.d/onemoreffmpeg.fish`，若 `/etc/zsh` 存在则含 `/etc/zsh/zshenv`）。

授权：已提权（root/Administrator）直接放行；未提权时 dry-run 可加 `--authorize-system` 预览，但 `--apply` 必须真正提权（consent 不能替代提权），否则 `OMF-E6003`。工具绝不自动提权。

权限模型与系统要求见 [`SYSTEM_REQUIREMENTS.md`](SYSTEM_REQUIREMENTS.md)。

### 1.1 data root 解析

所有下载、缓存、安装、journal 与默认配置都位于同一个 data root，解析顺序固定：

1. `ONE_MORE_FFMPEG_HOME`：必须为绝对路径，相对路径直接 `OMF-E7007`，不做“相对当前目录”猜测（显式设置时优先于用户级与 `--system` 默认值）；
2. Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；
3. Linux / macOS（系统级 `--system`）：`/usr/local/share/onemoreffmpeg`（遵循 FHS 规范；已发布的 `<data-root>`、`apps/`、目标版本目录、`bin/` 与 FFmpeg 三件套权限统一设为 `0755`，以便非 root 用户直接通过 `/usr/local/bin/ffmpeg` 执行与校验，而 `tmp/`、`journal/`、`quarantine/` 等运维目录仍保持 `0750`；绝不修改 `/root` 权限）；
4. Linux / macOS（用户级默认）：`$XDG_DATA_HOME/onemoreffmpeg`（仅接受绝对路径），否则 `~/.local/share/onemoreffmpeg`。

目录布局：

```text
<data-root>/
├─ downloads/
├─ cache/
│  └─ capabilities/
├─ apps/<provider>/<release-tag>/<sha256[:16]>/
├─ current -> apps/<...>
├─ current.pointer          # Windows 无 symlink 权限时的回退
├─ journal/<id>.json
├─ quarantine/<journal-id>/ # 卸载/强制重装时的隔离目录
├─ tmp/<journal-id>/        # 安装临时目录
├─ .transaction.lock        # 跨进程全局事务锁
└─ providers.toml
```

规则：

- `internal/infra/paths` 是唯一解析入口，命令不得自行拼接平台路径；
- `--cache-dir`（CLI）优先于默认值；下载目录默认位于 `<data-root>/downloads`；
- data root 不可判定时返回 `OMF-E9003`，不静默回退到当前工作目录；
- Windows 不使用 `XDG_*`；Linux 不读 `LOCALAPPDATA`；
- 优先级：CLI 标志 > 环境变量 > 内置默认值（旧版 `--config` / `config.toml` 已于 `v1.4.0-pre5` 移除）；
- 自定义 provider：`<data-root>/providers.toml`，由 `provider add` 写入，`provider list` / `resolve` 读取；
- `ONE_MORE_FFMPEG_GITHUB_API` 仅允许 https；例外：`localhost` / `127.0.0.1` / `::1` 的 http 允许用于测试与自建镜像。

---

## 2. 推荐模型：current 指针

安装目录使用版本化目录，不每次改 PATH：

```text
<data-root>/
├─ apps/<provider>/<release-tag>/<sha256-16hex>/
└─ current（symlink / Windows junction / directory pointer） -> apps/<...>
```

PATH 只加入一次：

```text
<data-root>/current/bin
```

或环境变量只指向一次：

```text
ONE_MORE_FFMPEG_DIR=<data-root>/current
```

切换版本时只改 `current`，不改 PATH。

优点：

- 回滚简单；
- 不污染系统环境变量；
- 不会 PATH 越来越长；
- 多版本共存；
- 与 LAE / VideoDamage 的 `--ffmpeg-dir` 兼容。

---

## 3. Windows

### 3.1 默认行为

- 只修改当前用户 PATH；
- 不修改 machine PATH，除非 `--system --apply` 且已提权；
- 不删除 PATH 中已有项；
- 不改变 PATH 顺序，固定追加 `current/bin`（同时将 `one-more-ffmpeg` 所在目录加入 PATH，并在 NTFS 卷上为带版本后缀的 exe 创建受管 `one-more-ffmpeg.exe` 硬链接且清理旧版受管 `.cmd`，非 NTFS 卷回退受管 `one-more-ffmpeg.cmd`）；
- 写入前保存旧值到 journal；
- 写入后广播 `WM_SETTINGCHANGE`；
- 新进程才生效，当前进程不假装已生效。

### 3.2 包管理器共存（未来）

当前不识别也不处理：

```text
Scoop
winget
Chocolatey
```

未来如果重新开放包管理器适配，需要单独 ADR，并明确：

- 不覆盖 shim；
- 不调用 `scoop update` / `scoop install`；
- 不改包管理器内部目录；
- `env status` 报告实际解析来源；
- PATH 顺序固定，CLI 不提供调整参数。

### 3.3 风险

- Windows PATH 有长度和用户/系统作用域问题；
- 修改注册表需要正确处理 UTF-16 / REG_EXPAND_SZ；
- 不能按字符串粗暴替换；
- `ffmpeg.exe` 正在运行时不能直接覆盖，需要 quarantine 与提示。

---

## 4. Linux / macOS

### 4.1 默认行为

- 不改 `/etc/profile`；
- 不改 `/etc/environment`；
- 在 `~/.profile`、`~/.bashrc`、`~/.zshrc`、`~/.zprofile` 与 `~/.config/fish/conf.d/onemoreffmpeg.fish` 维护托管块（可用 `--no-shell-rc` 跳过），
  系统级写 `/etc/profile.d/onemoreffmpeg.sh`、`/etc/fish/conf.d/onemoreffmpeg.fish`（若 `/etc/zsh` 存在则含 `/etc/zsh/zshenv`）；
- 不要求 root（用户级）；
- 在 `~/.local/bin` 创建受管 shims（`ffmpeg` / `ffprobe` / `ffplay` / `one-more-ffmpeg`）；

### 4.2 shim

示例：

```text
~/.local/bin/ffmpeg          -> <data-root>/current/bin/ffmpeg
~/.local/bin/ffprobe         -> <data-root>/current/bin/ffprobe
~/.local/bin/ffplay          -> <data-root>/current/bin/ffplay
~/.local/bin/one-more-ffmpeg -> <current one-more-ffmpeg executable>
```

shim 由本项目管理，卸载时按 journal 删除；不删除同名但非本项目创建的文件。

### 4.3 包管理器共存（未来）

当前不识别也不处理：

```text
Homebrew
apt / dnf / pacman
snap / flatpak
```

未来如果重新开放，需要单独 ADR，并明确：

- 不覆盖 `/usr/bin/ffmpeg`；
- 不执行 `brew link` / `brew unlink`；
- 不调用系统包管理器安装/升级；
- `env status` 报告 `command -v ffmpeg` 的实际来源；
- 是否 prepend PATH 必须由用户显式指定。

---

## 5. 命令设计

```text
one-more-ffmpeg env status --output-format json
one-more-ffmpeg env set --output-format json                    # 预览（默认 dry-run）
one-more-ffmpeg env set --apply --output-format json            # 实际写入
one-more-ffmpeg env unset --apply --output-format json
one-more-ffmpeg env rollback --journal <id> --apply --output-format json
one-more-ffmpeg doctor --output-format json
```

所有写操作**默认 dry-run**，只有 `--apply` 才落盘。`--apply` + `--system` 必须真正提权；
`--authorize-system` 只记录系统级同意，不能替代提权（见 `SYSTEM_REQUIREMENTS.md`）。

| 参数 | 作用 |
|---|---|
| `--apply` | 实际写入；不带则只预览 |
| `--no-path` | 不改 PATH |
| `--no-variables` | 不改环境变量 |
| `--no-shell-rc` | 不改 Linux shell profile |
| `--system` | 系统级作用域；`--apply` 时需要提权 |
| `--authorize-system` | 记录系统级同意（dry-run 预览可只用这个） |

完整参数与 JSON 字段以 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) §4.11 为准。

Windows 注册表、UAC、`REG_EXPAND_SZ`、`WM_SETTINGCHANGE`、junction / pointer_file、Linux shim / shell rc 与 journal 细则见 [`PLATFORM_ENVIRONMENT.md`](PLATFORM_ENVIRONMENT.md)。

错误码见 [`ERROR_CODES.md`](ERROR_CODES.md)，`env status` / `doctor` 输出形状见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md)。

`doctor` 的检查项（`platform_baseline` / `data_root` / `current_exists` / `trio_valid` / `path_contains_current` / `no_pending_journal`，及条件性的 `journals_readable`）以 [`PLATFORM_ENVIRONMENT.md`](PLATFORM_ENVIRONMENT.md) §9 为准。

---

## 6. Journal

每次写入在 `<data-root>/journal/<id>.json` 生成一条记录（`internal/feature/journal.Record`）：

```json
{
  "schema": "onemoreffmpeg.journal/v1",
  "id": "journal-0123456789abcdef",
  "action": "env-set",
  "status": "committed",
  "created_at": "2026-11-21T00:00:00Z",
  "updated_at": "2026-11-21T00:00:00Z",
  "target": "<data-root>",
  "details": {
    "scope": "user",
    "shell_rc_backup": "<data-root>/journal/profile-xxx.bak"
  }
}
```

字段：`schema` / `id` / `action` / `status`（`pending`｜`committed`｜`failed`｜`rolled-back`）/ `created_at` / `updated_at` / 可选 `target` / `temp_dir` / `previous` / `details`（字符串键值，具体键随 action 而定，例如 `scope`、`*_previous`、`shell_rc_backup`、`shim_*` 以及 Windows 自别名/垫片键 `win_self_alias_{path,present,managed,target}` 与 `win_self_shim_{path,present,managed,body}`）。

**没有** `operations[]` 或 `rollback_supported` 字段——
命令输出形状见 `docs/reference/schemas/examples/journal-list.example.json` 与 `journal-action.example.json`（它们是命令的 `data` 载荷，不是 journal 文件本身的样例）。

规则：

- 先写 journal，再改系统；每步成功后更新记录；全部成功才标记 `committed`；
- 失败自动 rollback 并把状态置为 `failed`（含 `error` / `undo_error`）；rollback 失败也要保留记录并报错；
- journal 文件由 `internal/infra/fsatomic.WriteFile` 原子写入（temp + Sync + Rename）；
- journal 不保存 token / 密码。

---

## 7. 严格 Shell 探测与不支持 `cmd` / `sh` 的原因

`completion detect` / `completion install` 仅支持 **5 种交互式 Shell 白名单**：`bash`、`zsh`、`fish`、`pwsh`（PowerShell 7+）与 `powershell`（Windows PowerShell 5.1）。

### 7.1 严格探测顺序

1. **祖先进程树优先且严格裁决**：从最近父进程向上遍历（最多 8 跳），对进程名剥离登录 Shell 前缀 `-`（如 `-bash`、`-sh`）与 `.exe` 后缀进行分类。**命中第一个已知 Shell 进程即直接裁决**：若当前正运行在 `cmd.exe` 或 `sh`/`dash`/`ash` 内（即便上层祖先是 `pwsh` 或 `bash`），立即返回 `OMF-E7005` 拒绝，绝不静默跳过并向上误判。
2. **环境变量兜底**：仅当祖先进程链中未识别出任何已知 Shell 时，才依次检查 `FISH_VERSION`、`ZSH_VERSION`、`BASH_VERSION`、`POWERSHELL_DISTRIBUTION_CHANNEL`、`PSModulePath`（Windows PowerShell 5.1 要求包含用户态 `\Documents\WindowsPowerShell\` 前缀，避免被 `cmd.exe` 继承的系统级 `PSModulePath` 误判）、`$SHELL` 与 Windows `ComSpec`。

### 7.2 为什么不支持 `cmd`（`cmd.exe`）与 POSIX `sh`

| Shell | 拒绝策略 | 技术原因 |
|---|---|---|
| **`cmd` (`cmd.exe`)** | 明确拒绝（`OMF-E7005`） | 1. **无原生可编程补全与标准用户 rc/profile 机制**：`cmd.exe` 不提供类似 `complete` / `Register-ArgumentCompleter` 的动态补全注册接口，也不存在可靠的跨环境启动 profile 钩子（Windows PATH 持久化通过注册表 `HKCU\Environment` 完成）。<br>2. **元字符与引号解析脆弱**：`cmd.exe` 对 `\|`、`&`、`%`、`^` 存在二次展开风险，容易截断含管道/表达式的 FFmpeg 与 `--where` 参数。<br>3. **已有原生替代**：现代 Windows 内置 Windows PowerShell 5.1，并可安装 PowerShell 7（`pwsh`）。 |
| **POSIX `sh`（含 `dash` / `ash`）** | 明确拒绝（`OMF-E7005`） | 1. **无动态补全 API**：POSIX `sh` 规范不包含可编程补全（无 `complete` / `compdef`），无法驱动动态子命令、标志与值补全。<br>2. **交互式启动文件加载不一致**：非登录交互式 `sh` 在不同发行版默认不加载 `~/.profile`，仅依赖非标准的 `ENV` 变量，无法保证受管配置块的可靠加载与幂等卸载。<br>3. **软链 POSIX 模式陷阱**：在 openEuler / RHEL 等系统中 `/bin/sh` 常软链到 `bash`，但以 `sh` 名义启动时会切入 POSIX 严格模式（禁用数组与可编程补全），必须按进程名严格拒绝而非误判为 `bash`。 |

> **说明**：Linux 下 `env set` 生成的受管 shim 脚本（`~/.local/bin/ffmpeg` 等）仅使用 `#!/bin/sh` 做最轻量的 `exec` 转发，不涉及交互式补全或 Shell 扩展特性，与上述交互式 Shell 支持边界互不冲突。

---

## 8. 明确禁止

- 静默修改 PATH；
- 静默覆盖 `FFMPEG_DIR`；
- 静默修改系统 PATH；
- 静默改 shell rc；
- 删除非本项目创建的 ffmpeg；
- 覆盖正在运行的 Windows exe；
- 把 nonfree 路径写进公开 CI 的默认环境变量；
- 没有 dry-run 就执行 env set；
- 读取或透传 `GITHUB_TOKEN` / `GH_TOKEN`（GitHub API 请求保持匿名，限流时返回 `OMF-E3006` 提示用户稍后重试）；
- 当前阶段为包管理器写专门兼容逻辑。
