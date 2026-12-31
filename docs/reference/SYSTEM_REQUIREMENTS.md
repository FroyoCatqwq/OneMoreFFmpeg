# 系统要求与权限模型

> **文档定位**：运行基线、静态构建目标与提权权限模型规范 · **适用版本**：`v1.4.12` · **构建参数**：Go `1.27.5`、`CGO_ENABLED=0`、`GOAMD64=v2`、`GOEXPERIMENT=simd`、`GOARM64=v8.0`
>
> **已实测环境清单**：详见 [`TESTED_ENVIRONMENTS.md`](TESTED_ENVIRONMENTS.md)（真机、openEuler 20.03 最低基线虚拟机与 CI 四平台实测记录）。

## 0. 全盘扫描权限（v1.1.2 起）

`detect --scan` 在未指定 `--roots` 时使用默认全盘根（Linux `/`、`/home`、`/opt`、`/usr/local`；Windows 所有固定盘符），`detect --dir <volume-root> --recursive` 从文件系统根递归遍历。

这类**全盘扫描要求 elevated 进程**：

| 平台 | 可接受的运行身份 |
|---|---|
| Linux | `root`（euid 0），或 `sudo one-more-ffmpeg detect --scan ...` |
| Windows | 提升的 Administrator 令牌，或 `SYSTEM` 账户 |

普通权限下执行全盘扫描返回 `OMF-E6003`（`SYSTEM_SCOPE_DENIED`），JSON `details` 含 `elevated:false` 与 `scan:true`，并在消息中提示用 sudo/管理员重新运行。

这样可以避免普通用户得到大量"权限拒绝"导致的**不完整且误导**的扫描结果。

**不受影响**：指定具体目录的扫描（`--dir <普通目录>`、`--scan --roots <dir1,dir2>`）不需要提权，普通用户可正常使用。

---

## 1. 处理器架构与操作系统基线（启动期硬门禁）

自 `v1.4.4` 起，OneMoreFFmpeg 在**编译期（`GOAMD64=v2` + `GOEXPERIMENT=simd`）与进程启动期（`init()` + `platform.CheckRuntimeBaseline()`）**双重强制以下最低平台与 SIMD 指令集基线（参考 [x86-64 Microarchitecture levels](https://en.wikipedia.org/wiki/X86-64#Microarchitecture_levels)）：

不满足条件时进程无法编译或启动，直接返回 `OMF-E1004`（退出码 `1`）并拒绝继续执行，同时在 `hardware` 与 `doctor`（`platform_baseline`、`simd_acceleration`）中透明报告检测结果与已启用的 SIMD 内核。

### 处理器架构

| 架构 | 状态 | 说明 |
|---|---|---|
| `amd64`（**`x86-64-v2 + AVX`** 及以上） | **强制要求** | 编译强制 `GOAMD64=v2` + `GOEXPERIMENT=simd`，启动强制检测 SSE3 / SSSE3 / SSE4.1 / SSE4.2 / POPCNT / CMPXCHG16B + **AVX（含 OSXSAVE）**，并在热路径全面启用 `simd/archsimd` + SSE4.2/AVX 汇编 + `bytedance/sonic` SIMD JSON；**无 AVX 或仅 `x86-64-v1` 的 CPU 无法编译且无法启动** |
| `i386`（32 位 x86） | **已放弃** | 不再提供构建与运行时支持 |
| `arm64`（`aarch64`，`ARMv8.0-A + NEON`） | **已支持（`v1.3.1+`）** | 编译采用 `GOARM64=v8.0` + `GOEXPERIMENT=simd`（NEON 向量内建）；支持 Linux `arm64`（`glibc >= 2.28`）与 macOS Apple Silicon `arm64`（macOS 14 Sonoma 及以上）；不支持 32 位 ARM 与 Intel Mac（`darwin/amd64`） |

### Windows

| 级别 | 版本 | 说明 |
|---|---|---|
| 最低 | **Windows 10 1809 / Windows Server 2019**（build `17763`） | x64（`x86-64-v2`+）；启动期通过 `RtlGetNtVersionNumbers()` 校验，**放弃 1809 / Server 2019 以前所有旧版 Windows** |
| 推荐 | Windows 11 24H2 及以上 | 内置 `sudo`，开发者模式完善 |

current 指针优先使用目录 **junction**（普通用户通常无需特权）。

junction 创建被拒绝时回退到目录 **symlink**，再回退到 `current.pointer` 文件。symlink 在以下任一条件下可用：

- 开启**开发者模式**（Windows 10 1809+ / Windows 11）；
- Windows 11 24H2+ 内置 `sudo`（在开发者选项中启用）；
- 旧版本 Windows 安装 `gsudo`。

辅助脚本（见 `scripts/`）：

- `scripts/elevate.ps1 <command> [args...]`：用 `sudo` → `gsudo` → RunAs（UAC）依次尝试提权运行命令；这是沙箱受限时的**手动授权**步骤。
- `scripts/enable-developer-mode.ps1`：启用开发者模式（写 HKLM，需提权运行），使 symlink 无需提权即可创建。

### Linux

| 级别 | 要求 | 说明 |
|---|---|---|
| 最低 | **`glibc >= 2.28`**（与上游 FFmpeg 一致，如 RHEL 8 / Debian 10 / Ubuntu 20.04+） | 支持 `amd64`（`x86-64-v2`+）与 `arm64`（`aarch64`）；启动期零子进程检查 `gnu_get_libc_version()`（回退 `ldd --version`），低于 `2.28` 或 musl 直接拒绝（`OMF-E1004`） |
| 推荐 | `glibc >= 2.39`（RHEL 10、Debian 13、Ubuntu 24.04 及以上） | 更新的内核、GPU 驱动与工具链 |

二进制为 `CGO_ENABLED=0` 静态链接（`amd64` 强制 `GOAMD64=v2`，`arm64` 使用 `GOARM64=v8.0`）；

但因受管 FFmpeg 依赖上游 Linux glibc 生态，启动门禁与上游 FFmpeg 保持一致，统一要求 `glibc >= 2.28`。

### macOS（Apple Silicon，`v1.3.1+`）

| 级别 | 要求 | 说明 |
|---|---|---|
| 最低 | **macOS 14.0 Sonoma**（Apple Silicon `darwin/arm64`） | 仅支持 Apple Silicon（M1/M2/M3/M4+）；启动期通过 `kern.osproductversion` / `sw_vers` 校验，低于 macOS 14.0 或 Intel Mac（`darwin/amd64`）直接返回 `OMF-E1004` |
| 推荐 | macOS 15 Sequoia 及以上 | 完整 VideoToolbox 硬件编解码与最新 Metal 驱动 |

数据目录沿用与 Linux 一致的 XDG 风格 `~/.local/share/onemoreffmpeg`（可通过 `ONE_MORE_FFMPEG_HOME` 或 `XDG_DATA_HOME` 覆盖）；

用户环境写入涵盖 `~/.local/bin` shims、`~/.profile`、`~/.bashrc`、`~/.zshrc`、`~/.zprofile` 与 Fish `conf.d`。

---

## 2. 权限与授权模型

OneMoreFFmpeg **绝不自动提权**（不会静默调用 `sudo` / `runas`）。

- 默认所有写入都在用户级 data root 与用户环境（Windows `HKCU\Environment` + 原生 NTFS `one-more-ffmpeg.exe` 硬链接，Linux/macOS `~/.local/bin` + `~/.profile`/`~/.bashrc`/`~/.zshrc`/`~/.zprofile`/`~/.config/fish/conf.d/onemoreffmpeg.fish`），普通用户即可完成。
- 系统级操作（`env set/unset --system`：Windows `HKLM` 系统环境、Linux `/usr/local/bin` + `/etc/profile.d/onemoreffmpeg.sh` + `/etc/fish/conf.d/onemoreffmpeg.fish`，若 `/etc/zsh` 存在则含 `/etc/zsh/zshenv`）需要授权：
  - 进程**已提权**（Linux `root` / euid 0；Windows Administrator 提升令牌）→ 视为已授权，可直接操作；
  - **未提权 + dry-run**：传 `--authorize-system` 可预览将发生的改动；未传则 `OMF-E6003`（退出 2）；
  - **未提权 + `--apply`**：一律 `OMF-E6003`（退出 2）。

    `--authorize-system` 只记录用户同意，**不能替代提权**——写 HKLM / `/usr/local/bin` 必须由真正提权的进程执行，否则会产生半写入的系统作用域。
- 非管理员请求系统级操作时明确拒绝并告知；具备管理员权限但未直接以超户运行的用户，`--apply` 同样必须先提权（sudo/管理员）。
- 例：把 FFmpeg 全局安装到 `/root` 等特权目录，必须用 `sudo`（此时进程为 root，直接放行）。

---

## 3. 事务并发

`install` / `uninstall` / `upgrade` / `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` / `env set|unset|rollback` / `journal rollback` 的实际写入路径持有全局 data root 事务锁 `<data-root>/.transaction.lock`，避免并发写互相交错。

锁是 **OS 级 advisory lock**（Linux `flock` / Windows `LockFileEx`），绑定在打开的文件描述符上：持有进程崩溃时由内核自动释放，不存在"陈旧锁回收"的竞态，锁文件也不会被删除。

活跃锁等待超过 5 秒返回 `OMF-E6009`（退出 1）。dry-run 预览不加锁。

## 4. 回滚路径白名单与只读不写盘

- `env rollback` 从 journal 读取路径时会做严格白名单校验（`internal/feature/env/rollback_guard.go`）：POSIX shim 目录仅接受 `~/.local/bin`（用户级）与 `/usr/local/bin`（系统级）；

  shell profile 仅接受受管白名单路径（用户级 `~/.profile`、`~/.bashrc`、`~/.zshrc`、`~/.zprofile`、`~/.config/fish/conf.d/onemoreffmpeg.fish`；系统级 `/etc/profile.d/onemoreffmpeg.sh`、`/etc/fish/conf.d/onemoreffmpeg.fish`、`/etc/zsh/zshenv`）；

  Windows 自别名/垫片路径经 `safeWindowsSelfAlias*` / `safeWindowsSelfShimPath` 校验仅限 `one-more-ffmpeg.exe` 硬链接或 `one-more-ffmpeg.cmd` 且拒绝重解析点与越界路径；其余/相对/空白一律 `OMF-E7001`。

  这防止有人篡改 journal 文件后让回滚往任意目录写文件。
- 程序启动**不打印任何提示**，也不写任何标记文件（`.first-use` 已移除）。

  只读命令（`version` / `detect` / `validate` / `provider list` / `resolve` / `doctor` / `env status` / `journal list` / 默认 `update` 等）以及各写命令的 dry-run 预览完全不写盘；

只有带 `--apply` 的写命令、
默认直接生效的写命令（`upgrade`、`one-key-install-ffmpeg`、`one-key-uninstall-ffmpeg`、`completion install|uninstall`，均支持 `--dry-run`）、
`download` 与 `capabilities`（写缓存，`--no-cache` 除外）才会落文件。

## 5. 网络传输与 SMB 共享素材要求（`v1.3.0-pre7+` / `v1.3.0-pre8`）

- **HTTP/3（QUIC）自动回退**：
  - 直连 HTTPS 的 `GET`/`HEAD` 请求由 `quic-go` 优先尝试 HTTP/3（UDP/443），超时或不可用时自动无缝回退至 HTTP/2 / HTTP/1.1 并缓存主机状态；
  - 存在 `--proxy`/环境代理、访问回环地址或设置 `OMF_DISABLE_HTTP3=1` 时自动绕过 HTTP/3。
- **SMB2/SMB3 素材预检与网络质量门禁（`preflight --input`）**：
  - 接受**已挂载到本地盘符/目录的认证 SMB2/SMB3 共享**以及**已建立活跃认证会话的 Windows SMB2/SMB3 UNC 路径（`\\server\share\...`）**；
  - 未挂载的 `smb://` URL、SMB1 共享及 Guest/匿名会话均被硬拒绝。
  - 在读取素材前会执行 SMB 网络条件健康检查（默认 0 丢包/超时、P95 RTT ≤ 150ms、样本间抖动 ≤ 80ms、吞吐 ≥ 5 MiB/s，可通过 `--smb-max-rtt-ms` / `--smb-max-jitter-ms` / `--smb-min-mbps` 或 `OMF_SMB_*` 调整，不可绕过 SMB1/认证禁令），
    网络不稳定或丢包时直接以 `OMF-E1004` 禁止使用 SMB。
