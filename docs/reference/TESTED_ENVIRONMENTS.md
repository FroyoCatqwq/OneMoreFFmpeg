# 已测试系统环境

> **文档定位**：记录实际测试过且确认基本可用的操作系统与架构组合 · **最近更新**：`v1.4.3`（`2026-12-24`）
>
> **免责声明**：列入本文档的系统环境均经过实际运行与核心功能验证，**至少能够正常安装与使用，但不保证在所有机器配置下 100% 无任何问题**。诸如定制 SELinux/AppArmor 策略、企业代理/防火墙拦截、特定显卡驱动异常、精简容器缺少系统库或极低磁盘/内存空间等边缘场景，仍可能出现个案问题。
>
> 编译期与启动期的**最低平台硬基线**（如 `x86-64-v2`、`glibc >= 2.28`、Windows 10 1809+、macOS 14.0+ Apple Silicon）请参见 [`SYSTEM_REQUIREMENTS.md`](SYSTEM_REQUIREMENTS.md)。

---

## 1. 真机与虚拟机实测环境

以下环境由开发者在真实物理机或完整虚拟机中手动执行了功能与边界回归验证：

| 操作系统 / 发行版 | 架构 | 内核 / 运行库 / 硬件规格 | 验证版本 | 已验证范围 | 备注 |
|---|---|---|---|---|---|
| **openEuler 20.03 (LTS-SP4)** | `linux/amd64` | Kernel `4.19.90` · `glibc 2.28` · `x86-64-v2`（2 vCPU / 1475 MiB RAM / `ext4` / `firewalld` 开启） | `v1.4.0-pre11` | 静态二进制启动、动态镜像与安装、`--overwrite-system-ffmpeg --dry-run`、`--where`（JSON/NDJSON/CBOR/CBOR-Seq）、`capabilities`（`list`/`topic`/`common-args`/`check-args` 沙箱）、`preflight`、`hardware`、Connect-RPC v2（UDS `0700`/`0600` + JSON/CBOR + 安全拦截）、MCP stdio（7 个只读工具） | **Linux 最低基线实测**（刚好卡在 `glibc 2.28` 与 `x86-64-v2` 下限） |
| **openEuler 22.03 (LTS-SP4)** | `linux/amd64` | Kernel `5.10.0` · `glibc 2.34` · `x86-64-v2`（1 vCPU `Nehalem` / 1536 MiB RAM / PVE VM） | `v1.4.0` | 三类账号（无 `sudo` / 有 `sudo` / `root`）零基础 `one-install`、`root --system` 落盘 `/usr/local/share/onemoreffmpeg` 后 `omf_nosudo` 跨用户访问、严格 Shell 探测（`bash` 通过、`sh` 拒绝）、缓存冷热加速、`validate`/`capabilities`/`preflight`/`update`（零 Token 透传）、Connect-RPC v2（UDS JSON/CBOR/NDJSON/CBOR-Seq + `where`）、MCP stdio（7 工具）、`one-uninstall --system --purge` | 详细命令审计见 [`PVE_OPENEULER_22_TEST_REPORT.md`](PVE_OPENEULER_22_TEST_REPORT.md) |
| **Windows 11（x64）** | `windows/amd64` | Windows 11 Pro for Workstations（x64） | `v1.4.3` | 全量 51 包 `go test`、`govulncheck`（0 漏洞）、RPC/MCP Fuzz、全量 Python E2E（221 passed）、14 项 Robot、Sybil 文档与 Zensical 构建、下游模拟 `pkg/rpcclient` 全 17 接口与 Bearer 401 验证（Named Pipe `h2c` / TLS 1.3 `h3://`/`quic://` / `h2c://` / `json`·`cbor`·`ndjson` / 原始 NDJSON / `OMF-W1009` / `--disable-http1`）、真实 Python MCP SDK 12 工具接入 | 日常开发与完整回归主环境 |
| **Arch Linux（WSL2）** | `linux/amd64` | WSL2 Linux 7.3 内核 · 滚动最新 `glibc` | `v1.4.3` | 全仓 `go vet` + 核心/RPC/MCP/CLI `-race`（0 竞态）+ 全量 51 包 `go test`、Windows ↔ WSL2 8 组双向跨 OS 全协议压测（含 `-race` 服务端 0 竞态、CA 证书信任、`h3`/`quic`/`h2c`/`http1.1`、Bearer 鉴权与 CLI 互调）、UDS `0600`、5 项 Bats 冒烟、真实 Go MCP SDK 12 工具接入 `-race` 服务端 | Linux 竞态、跨 OS 双向压测与 POSIX 行为回归环境 |

---

## 2. GitHub Actions CI 持续验证环境

以下环境在每次 `master` 提交与发布标签构建时由 CI 自动执行回归测试（详见 `.github/workflows/e2e.yml`）：

| CI Runner / 系统 | 架构 | 自动验证内容 |
|---|---|---|
| **Ubuntu 26.04 LTS**（`ubuntu-26.04`） | `linux/amd64` | 全量 Go 单元测试、契约测试、代码健康门禁、`golangci-lint`、Bats E2E、Docker 容器下载故障注入测试与 Release 产物校验 |
| **Ubuntu 26.04 ARM64**（`ubuntu-26.04-arm`） | `linux/arm64` | 原生 ARM64 Go 单元测试 + Bats E2E 全链路回归 |
| **Windows Server 2025**（`windows-2025`） | `windows/amd64` | 原生 Windows 单元测试 + 真实 `HKCU` 环境变量读写与回滚 E2E |
| **macOS 27 / Xcode 27**（`xcode-27`） | `darwin/arm64` | 原生 Apple Silicon Go 单元测试 + Bats E2E 全链路回归 |

---

## 3. 未逐一实测与明确不支持的环境

- **满足基线但尚未逐一实测的系统**：Debian 10+、Ubuntu 20.04 / 22.04、RHEL / Rocky / AlmaLinux 8 / 9、Fedora、openSUSE、Windows 10 1809–22H2、Windows Server 2019–2025、macOS 14 Sonoma（Apple Silicon）等，理论上只要满足 [`SYSTEM_REQUIREMENTS.md`](SYSTEM_REQUIREMENTS.md) 中的最低要求均可正常运行，但未在每一款发行版上单独跑过全量手工测试。
- **明确不支持（启动期返回 `OMF-E1004` 硬拒绝）**：
  - `x86-64-v1` 老旧 CPU 与 `i386`（32 位 x86）；
  - Linux `musl`（如原生 Alpine 无 glibc 环境）或 `glibc < 2.28`（如 CentOS 7、Ubuntu 18.04）；
  - Windows 10 1809 / Windows Server 2019 之前的旧版 Windows；
  - Intel Mac（`darwin/amd64`）与 macOS 13 及更早版本。

---

## 4. 欢迎补充实测反馈

如果你在其他发行版或系统版本上完成了验证（或遇到了兼容性问题），可以运行以下命令收集环境信息并通过仓库 GitHub Issues 反馈，帮助我们补充此列表：

```bash
one-more-ffmpeg hardware --detail full --output-format json
one-more-ffmpeg doctor --output-format json
```
