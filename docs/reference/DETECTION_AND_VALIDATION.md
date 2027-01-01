# FFmpeg 发现与可用性校验

> **文档定位**：FFmpeg 自动发现与三件套可用性校验规范 · **适用版本**：`v1.4.13` · **实现入口**：`internal/feature/detect/`（CLI：`detect` / `validate`）
>
> **原则**：先只读、显式扫描、结果可审计、不误删；不做包管理器识别。

## 1. 发现来源优先级

当前默认顺序：

```text
1. 显式 --dir
2. OneMoreFFmpeg 受管目录（managed）
3. ONE_MORE_FFMPEG_DIR
4. FFMPEG_DIR
5. PATH
6. 常见目录
7. 全盘扫描（仅 --scan 显式触发）
```

结果排序（已实现）：先按“是否找到 ffmpeg”，再按来源优先级（`explicit_dir` < `managed` < `env` < `PATH` < `common_dir` < `scan`），最后按 `root_dir` 字典序。

`detect` 返回全部候选，不自动选中；`validate --dir` / `capabilities --dir` 取排序后的第一个含 `ffmpeg` 的安装。

### 1.1 当前不做的发现源

以下能力纳入未来考虑，当前不实现：

```text
Scoop
Homebrew
winget
Chocolatey
apt / dnf / pacman
snap / flatpak 专门适配
```

原因：

- 不同平台差异大；
- 需要理解包管理器 shim / prefix / link；
- 会引入额外进程调用和权限边界；
- 当前功能还不完善，先保证通用路径发现可靠。

---

## 2. 显式目录

```text
one-more-ffmpeg detect --dir C:/Tools/FFmpeg --output-format json
```

要求：

- 目录必须存在；
- 查找 `ffmpeg` / `ffprobe` / `ffplay`；
- Windows 自动尝试 `.exe`；
- Linux 检查可执行位；
- 缺失 ffplay 允许 warning，不直接判失败；
- 不递归默认进入子目录，除非 `--recursive`。

---

## 3. 环境变量

识别：

```text
ONE_MORE_FFMPEG_DIR
FFMPEG_DIR
```

语义：

- 可以指向 trio 根目录；
- 可以指向 `bin/` 目录；
- 可以指向 `ffmpeg` 可执行文件；
- 路径不存在时记录 warning，不中断其他来源；
- 不做 PATH 回退拼接猜测。

另外扫描 `PATH`：按平台分隔符遍历 `os.Getenv("PATH")` 各目录直接查找 `ffmpeg`（不调用外部 `where.exe`，也不做模糊拼接）。

---

## 4. 常见目录：Windows

当前检查 OneMoreFFmpeg 受管目录（`<data-root>/current/bin`、`<data-root>/apps/<provider>/<tag>/<sha>/bin`）与常见系统目录，不专门解析包管理器：

```text
C:\ffmpeg\bin
C:\Program Files\ffmpeg\bin
%LOCALAPPDATA%\Programs\ffmpeg\bin
%USERPROFILE%\bin
```

规则：

- 不调用 `scoop`；
- 不解析 Scoop shim；
- 不写包管理器目录；
- 未来若开放包管理器识别，再单独加 adapter。

其他 Windows 风险：

- 路径可能有空格、UNC、长路径；
- 不默认扫描网络盘；
- 不默认扫描可移动盘。

---

## 5. 常见目录：Linux / macOS

当前检查 OneMoreFFmpeg 受管目录（`<data-root>/current/bin`、`<data-root>/apps/<provider>/<tag>/<sha>/bin`）与常见 POSIX 目录（macOS 与 Linux 共用此目录集合，不专门解析 Homebrew/apt/dnf）：

```text
/usr/bin
/usr/local/bin
/opt/ffmpeg/bin
~/.local/bin
```

规则：

- 不调用 `brew`；
- 不解析 Homebrew prefix；
- 不执行 `brew install` / `brew upgrade`；
- 不修改 `/usr/bin`；
- 未来若开放包管理器识别，再单独加 adapter。

---

## 6. 全盘扫描

必须显式启用：

```text
one-more-ffmpeg detect --scan --roots C:/ --output-format json
one-more-ffmpeg detect --scan --roots /,/home,/opt --output-format json
```

默认不扫描全盘。

### Windows 默认根

- 所有固定 NTFS 盘；
- 排除可移动盘、网络盘，除非显式 `--include-removable` / `--include-network`。

### Linux 默认根

```text
/
/home
/opt
/usr/local
```

排除：

```text
/proc
/sys
/dev
/run
/tmp
/var/lib/docker
```

以及：

- symlink loop；
- 无权限目录；
- 特殊文件系统；
- 超过 `--max-depth` 的目录；
- 超过 `--max-files`（所有 root 合计）后停止，写入 `data.errors[]` 的 `OMF-E1008`；
- 扫描超过 `--timeout` 后停止发现，写入 `OMF-E1008`；校验阶段不受该预算影响，每个进程单独使用 `--probe-timeout`。

只匹配文件名：

```text
ffmpeg / ffmpeg.exe / ffmpeg.com（Windows）
ffprobe / ffprobe.exe / ffprobe.com（Windows）
ffplay / ffplay.exe / ffplay.com（Windows）
```

匹配后按目录聚合 trio，不把散落在不同目录的二进制拼成一套。

---

## 7. 去重

去重 key（已实现）：

```text
rootKey(canonical(root_dir))     # canonical 解析 symlink；Windows 转小写
```

规则：

- 只按根目录去重，不把二进制 hash 放进 key；hash 只用于 `fingerprint` / `id`；
- Windows 沿路径链解析 NTFS junction（如 `<data-root>/current/bin` → `<data-root>/apps/.../bin`），Linux 识别受管 POSIX shim（含 `# OneMoreFFmpeg managed shim`）并映射回真实二进制目录，避免同一次安装被重复发现；
- 同一目录多个硬链接只保留一个；
- 同一目录被多个 source 发现时合并 `sources[]`，priority 取最小值；
- 无任何 ffmpeg/ffprobe/ffplay 的候选会被丢弃，不产出“幽灵安装”；
- 不删除任何文件。

---

## 8. 可用性校验

每个候选执行：

1. 三个路径存在（ffplay 可 warning）；
2. 文件可执行；
3. `ffmpeg -hide_banner -version`；
4. `ffprobe -hide_banner -version`；
5. `ffplay -hide_banner -version`（若存在）；
6. `ffmpeg -hide_banner -L`；
7. 核心版本一致；
8. 记录二进制 SHA-256；
9. 记录 stdout/stderr 摘要；
10. 生成 `Installation.fingerprint`；
11. 输出状态。

状态与 `usable` 布尔字段（自 `v1.4.6` 起统一在 `detect` / `validate` 视图输出）：

| 状态 | `usable` | 含义 |
|---|---|---|
| `healthy` | `true` | 三件套完整、版本一致、命令成功 |
| `degraded` | `true` | ffmpeg/ffprobe 可用，但 ffplay 缺失或某项 warning |
| `unusable` | `false` | 无法启动、版本不一致、权限错误、损坏 |
| `unknown` | `false` | 信息不足，需要进一步验证 |

### 8.1 并发探测、缓存治理与实时边界

单次完整校验包含 3 路二进制 SHA-256 计算与最多 4 个子进程（`ffmpeg`/`ffprobe`/`ffplay -version` 与 `ffmpeg -L`）。系统通过**并发冷探测 + 状态感知双层缓存**优化延迟，同时严格守护实时一致性与只读安全边界：

1. **冷态/实时路径全并发**：3 路 `hashFile` 与 4 路 FFmpeg 子进程并发执行，即便在完全关闭缓存的场景下，单次实时校验耗时也能降低 60%–65%。
2. **基于文件元数据的即时失效（Stat-Keyed Invalidation）**：
   - 缓存键由 `schema`、`canonical_root`、`no_validate` 与三元组各二进制的实时 `os.Stat` + `filepath.EvalSymlinks` 元数据（`resolved_path|size|mtime_ns|mode`）共同生成；
   - 只要二进制被替换、覆盖、修改权限、删除或符号链接指向发生变化，缓存键立即变更并触发实时重探，**无需等待 TTL 过期**。
3. **缓存击穿（Cache Breakdown / Stampede）防护**：
   - 进程内按缓存键接入 `golang.org/x/sync/singleflight.Group`；当 `serve` / `mcp` 等常驻服务在冷启动或二进制升级瞬间收到大量并发请求时，同一安装目录仅执行 **1 次** 真实哈希与子进程探测，其余并发请求共享结果；
   - `singleflight` 内部使用 `context.WithoutCancel(ctx)`（仍受单子进程 `runner.Timeout` 严格约束），防止单个上游请求取消连带中止同 key 的共享探测；读取返回时深拷贝切片并按当次调用现场重算 `sources[]`，消除并发数据竞争与来源串话。
4. **防负缓存污染（No Negative Caching）**：
   - `unusable`、哈希读取失败或上下文取消/超时的探测结果**绝不写入 L1/L2 缓存**，避免临时权限故障、缺失 DLL 或环境抖动被长期锁定；环境恢复后下一次请求立即通过。
5. **L1/L2 双层 TTL 与只读零写盘约束**：
   - **L1（内存 `otter/v2`，TTL 5 分钟）**：常驻进程内自动生效，无任何磁盘 I/O；
   - **L2（磁盘 `<cache-dir>/detect-probes/*.json.zst`，TTL 24 小时）**：仅由允许写缓存的命令（如 `capabilities` / `preflight`）在未传 `--no-cache` / `--refresh` 时写入；
   - `detect` 默认 `WriteCache=false`，严格遵守**零磁盘写入**约束（缓存目录不存在时绝不创建目录，也不写任何文件；仅在目录与有效条目已存在时只读消费）。

#### 实时场景与缓存策略边界表

| 命令 / 场景 | 是否读探测缓存 | 是否写 L2 磁盘 | 设计原因 |
|---|---|---|---|
| `validate`（CLI / Engine / RPC） | **否（强制实时）** | **否** | 权威完整性与运行健康检查，必须实时捕获动态库损坏、权限变更或环境故障 |
| 任意命令携带 `--no-cache` | **否（强制实时）** | **否** | 显式绕过所有探针与能力缓存，保证 100% 现场实测 |
| `capabilities` / `preflight` 携带 `--refresh` | **否（强制实时）** | **否（探针）** | 强制跳过旧缓存并重新执行现场探测 |
| `preflight` 10 帧真实编解码探测 | **否（始终实时）** | **否** | 驱动状态、GPU 显存、硬件上下文与音画输出属于运行时动态状态，绝不静态缓存 |
| `doctor` / `hardware` 运行时探针 / `update` | **否（始终实时）** | **否** | 诊断、硬件状态与远端版本检查均依赖实时现场状态 |
| 注入自定义 `runner.Env` 的调用 | **否（强制实时）** | **否** | 避免 `LD_LIBRARY_PATH` 等临时环境变量差异导致缓存错配 |
| `detect`（默认） | 是（stat 键校验） | **否（严格只读）** | 保持 `detect` 零磁盘副作用，同时在常驻进程或已有 L2 缓存时显著提速 |
| `capabilities` 目标解析（默认） | 是（stat 键校验） | 是（仅健康/降级） | 二进制本身不可变，配合 stat 键实现跨进程毫秒级热命中 |

---

## 9. 输出示例（契约 v2）

正式 CLI 契约 v2 形状见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md)（`--output-format json --detail standard`）：

```json
{
  "schema": "omf.detect/v2",
  "ok": true,
  "command": "detect",
  "detail": "standard",
  "data": {
    "found": true,
    "count": 1,
    "installations": [
      {
        "id": "inst-...",
        "version": "n9.1",
        "status": "healthy",
        "usable": true,
        "ffmpeg": "C:/Tools/FFmpeg/bin/ffmpeg.exe",
        "ffprobe": "C:/Tools/FFmpeg/bin/ffprobe.exe",
        "ffplay": "C:/Tools/FFmpeg/bin/ffplay.exe",
        "root_dir": "C:/Tools/FFmpeg/bin",
        "sources": ["explicit_dir", "PATH"],
        "fingerprint": "..."
      }
    ]
  }
}
```

`sources` 当前包含：

```text
explicit_dir
managed
env
PATH
common_dir
scan
```

其中 `managed` 独立标识 `OneMoreFFmpeg` 受管安装目录（`<data-root>/current` 与 `<data-root>/apps/...`，可用 `--no-managed` 单独关闭，不再与系统 `common_dir` 耦合）；`--isolated`（或环境变量 `OMF_ISOLATED=1`）一键开启便携隔离模式，跳过宿主机 `ONE_MORE_FFMPEG_DIR`/`FFMPEG_DIR` 与系统 `common_dir`（仍保留显式 `--dir`、`managed` 与 `PATH`）。不包含包管理器 source。

---

## 10. 安全边界

- `detect` 默认只读；
- 不写 PATH；
- 不写注册表；
- 不写 shell profile；
- 不下载；
- 不安装；
- 不删除；
- 不执行下载包内脚本；
- 不执行任意用户传入命令；
- 全盘扫描只读且有超时；
- 日志不打印 token / 凭据；
- 对 UNC、网络盘、符号链接保持显式警告；
- 不因缺少包管理器路径而失败。

---

## 11. CLI 映射（契约 v2 现行）

```text
detect --dir <PATH> [--recursive] [--output-format json]
detect --scan [--roots <CSV>] [--max-depth N] [--max-files N] [--timeout SEC] [--output-format json]
detect --no-path --no-env --no-common --no-managed --output-format json
detect --isolated --output-format json
validate [--dir <PATH> | --ffmpeg <EXE> | --installation-id <ID>] [--output-format json]
```

实现规则：

- `detect` 默认执行校验；`--no-validate` 只做发现与 hash；
- `validate` 省略定位参数时自动发现：仅 1 个候选自动选中；多个候选时交互终端提示编号选择，非交互/CI/`--output-format json` 返回 `OMF-E7001` 及候选清单；
- `validate --installation-id` 不依赖持久化数据库，会重新执行默认发现（不启用 `--scan`），同时识别 `detect` 指纹 ID 与受管目录 `install.json` 写入的安装 ID；
- `validate --dir` / `--ffmpeg` 只校验显式路径；
- 调用 `ffmpeg`/`ffprobe`/`ffplay` 的命令行默认不展示，开启日志（`--log-level info|debug|trace`）时输出到 stderr；
- 所有命令都不写磁盘、不改 PATH、不下载、不安装。
