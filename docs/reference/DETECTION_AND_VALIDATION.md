# FFmpeg 发现与可用性校验

> **文档定位**：FFmpeg 自动发现与三件套可用性校验规范 · **适用版本**：`v1.4.0-pre10` · **实现入口**：`internal/feature/detect/`（CLI：`detect` / `validate`）
>
> **原则**：先只读、显式扫描、结果可审计、不误删；不做包管理器识别。

## 1. 发现来源优先级

当前默认顺序：

```text
1. 显式 --dir
2. ONE_MORE_FFMPEG_DIR
3. FFMPEG_DIR
4. PATH
5. 常见目录
7. 全盘扫描（仅 --scan 显式触发）
```

结果排序（已实现）：先按“是否找到 ffmpeg”，再按来源优先级（`explicit_dir` < `env` < `PATH` < `common_dir` < `scan`），最后按 `root_dir` 字典序。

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

状态：

| 状态 | 含义 |
|---|---|
| `healthy` | 三件套完整、版本一致、命令成功 |
| `degraded` | ffmpeg/ffprobe 可用，但 ffplay 缺失或某项 warning |
| `unusable` | 无法启动、版本不一致、权限错误、损坏 |
| `unknown` | 信息不足，需要进一步验证 |

---

## 9. 输出示例

正式 CLI JSON 形状见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) 与 [`schemas/examples/detect.example.json`](schemas/examples/detect.example.json)。

```json
{
  "schema": "onemoreffmpeg.result/v1",
  "ok": true,
  "command": "detect",
  "data": {
    "schema": "onemoreffmpeg.detect/v1",
    "installations": [
      {
        "id": "inst-...",
        "root_dir": "C:/Tools/FFmpeg/bin",
        "ffmpeg": "C:/Tools/FFmpeg/bin/ffmpeg.exe",
        "ffprobe": "C:/Tools/FFmpeg/bin/ffprobe.exe",
        "ffplay": "C:/Tools/FFmpeg/bin/ffplay.exe",
        "sources": ["explicit_dir", "PATH"],
        "status": "healthy",
        "version": "n9.0.2",
        "fingerprint": "...",
        "warnings": []
      }
    ],
    "errors": []
  }
}
```

`sources` 当前只包含：

```text
explicit_dir
env
PATH
common_dir
scan
```

不包含包管理器 source。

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

## 11. CLI 映射（v1 契约冻结）

```text
detect --dir <PATH> [--recursive] [--output-format json]
detect --scan [--roots <CSV>] [--max-depth N] [--max-files N] [--timeout SEC] [--output-format json]
detect --no-path --no-env --no-common --output-format json
validate [--dir <PATH> | --ffmpeg <EXE> | --installation-id <ID>] [--output-format json]
```

实现规则：

- `detect` 默认执行校验；`--no-validate` 只做发现与 hash；
- `validate` 省略定位参数时自动发现：仅 1 个候选自动选中；多个候选时交互终端提示编号选择，非交互/CI/`--output-format json` 返回 `OMF-E7001` 及候选清单；
- `validate --installation-id` 不依赖持久化数据库，会重新执行默认发现（不启用 `--scan`），同时识别 `detect` 指纹 ID 与受管目录 `install.json` 写入的安装 ID；
- `validate --dir` / `--ffmpeg` 只校验显式路径；
- 调用 `ffmpeg`/`ffprobe`/`ffplay` 的命令行默认不展示，开启日志（`--log-level info|debug|trace`）时输出到 stderr；
- 所有命令都不写磁盘、不改 PATH、不下载、不安装。
