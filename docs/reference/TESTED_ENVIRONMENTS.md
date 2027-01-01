# 已测试系统环境

> **文档定位**：记录实际测试过且确认基本可用的操作系统与架构组合 · **最近更新**：`v1.4.13`（`2027-01-01`）
>
> **免责声明**：列入本文档的系统环境均经过实际运行与核心功能验证，**至少能够正常安装与使用，但不保证在所有机器配置下 100% 无任何问题**。诸如定制 SELinux/AppArmor 策略、企业代理/防火墙拦截、特定显卡驱动异常、精简容器缺少系统库或极低磁盘/内存空间等边缘场景，仍可能出现个案问题。
>
> 编译期与启动期的**最低平台硬基线**（如 `x86-64-v2 + AVX`、`glibc >= 2.28`、Windows 10 1809+、macOS 14.0+ Apple Silicon）请参见 [`SYSTEM_REQUIREMENTS.md`](SYSTEM_REQUIREMENTS.md)。

---

## 1. 真机与虚拟机实测环境

以下环境由开发者在真实物理机或完整虚拟机中手动执行了功能与边界回归验证：

| 操作系统 / 发行版 | 架构 | 内核 / 运行库 / 硬件规格 | 验证版本 | 已验证范围 | 备注 |
|---|---|---|---|---|---|
| **openEuler 20.03 (LTS-SP4)** | `linux/amd64` | Kernel `4.19.90` · `glibc 2.28` · `x86-64-v2`（2 vCPU / 1475 MiB RAM / `ext4` / `firewalld` 开启） | `v1.4.0-pre11` | 静态二进制启动、动态镜像与安装、`--overwrite-system-ffmpeg --dry-run`、`--where`（JSON/NDJSON/CBOR/CBOR-Seq）、`capabilities`（`list`/`topic`/`common-args`/`check-args` 沙箱）、`preflight`、`hardware`、Connect-RPC v2（UDS `0700`/`0600` + JSON/CBOR + 安全拦截）、MCP stdio（7 个只读工具） | **Linux 最低基线实测**（刚好卡在 `glibc 2.28` 与 `x86-64-v2` 下限） |
| **openEuler 22.03 (LTS-SP4)** | `linux/amd64` | Kernel `5.10.0` · `glibc 2.34` · `x86-64-v2`（1 vCPU `Nehalem` / 1536 MiB RAM / PVE VM） | `v1.4.0` | 三类账号（无 `sudo` / 有 `sudo` / `root`）零基础 `one-install`、`root --system` 落盘 `/usr/local/share/onemoreffmpeg` 后 `omf_nosudo` 跨用户访问、严格 Shell 探测（`bash` 通过、`sh` 拒绝）、缓存冷热加速、`validate`/`capabilities`/`preflight`/`update`（零 Token 透传）、Connect-RPC v2（UDS JSON/CBOR/NDJSON/CBOR-Seq + `where`）、MCP stdio（7 工具）、`one-uninstall --system --purge` | 详细命令审计见 [`PVE_OPENEULER_22_TEST_REPORT.md`](PVE_OPENEULER_22_TEST_REPORT.md) |
| **openSUSE Leap 16.1** | `linux/amd64` | Linux Kernel `6.12` · `glibc 2.40` · Intel Core i5-4690K Haswell（`x86-64-v3 + AVX/AVX2` / `firewalld` 开启 / `gcc 15.3` / `go 1.27.5` / `ffmpeg-7 7.1.5` 启用 `libzimg2`/`zscale`） | `v1.4.13` | 全新真机虚拟机实装工具链与发行版原生 FFmpeg 7.1.5，实测 FFmpeg 7.1+/8.x 数组型 `AVOption`（`aformat` 6 选项、`buffersink`）、`check-args` BT.709 合成探针（`aformat`/`colorspace`/`zscale` HDR→SDR）与 `colorspace_mismatch`、核心包 `CGO_ENABLED=1 go test -race`（0 竞态）、无 SIMD `pkg/rpcclient -race`、Python E2E（6/6 Syrupy 快照）以及 Windows 11 → openSUSE Leap 16.1 跨机 TLS 1.3 **HTTP/3 (`h3`)** + Bearer Auth + CBOR `CapabilitiesOptions`/`CapabilitiesProfile`/1,349 B `CapabilitiesCheckArgs` + `X-OMF-Default-FFmpeg` + `401`-before-`400` + Streamable HTTP MCP `omf://server/info`（`resource_count=3`）全链路 | **v1.4.13 全新 RPM 发行版真机实测与跨机 HTTP/3 + CBOR + MCP 实证环境** |
| **Debian 12.15 (bookworm)** | `linux/amd64` | Kernel `6.1.0-59-amd64` · `glibc 2.36` · Intel Core i5-4690K Haswell（4 vCPU `x86-64-v3 + AVX/AVX2` / 1.9 GiB RAM / Homebrew + apt） | `v1.4.12` | 全仓 52/52 包 `CGO_ENABLED=1 go test -race`（低内存分片 0 OOM / 0 竞态，实机捕获并验证 POSIX `--system` `/etc/fish` `0750` 权限降级修复）、无 SIMD `pkg/rpcclient -race -count=3`、40 模块 Python 3.15 Pytest（231 passed / 3 skipped / 6 snapshots passed，根目录零残留）+ 14 Robot + 5 Bats、真实 FFmpeg（`N-130976`）16 场景矩阵（分页守恒 `140/233` 与 0 命中显式 `total=0`、`check-args` 1:1 多轨合成探针 / 5 态 `probe_input_mode` / `--probe-subtitle` / 滤镜拓扑 / FFmpeg 7+ `-/<opt>` 与混合斜杠 UNC 拦截、`detect --isolated`/`--no-managed`、`--` 防呆 `OMF-E7001`、`preflight --scope auto`）、`curl 8.24.0` 四协议（HTTP/3 QUIC / HTTP/2 `DetectParams` / CBOR / 原始 `x-ndjson` / `Upgrade: h2c` `101` 与 5 MiB `413`）、`oha 1.17.0` 2,000 请求 32 并发 Ping（6,639 req/s，p99 11.46ms，FD 8→8 零泄漏）与 300 请求 16 并发 `CapabilitiesProfile`（639 req/s）、Windows 11 → Debian 12.15 跨机 TLS 1.3 HTTP/3 + `SmartProxyFromEnvironment` 私网直连 + 无 `--allowed-hosts` 显式局域网 IP 自动放行 + 官方 Python `mcp` SDK（14 工具 / 3 资源 / `X-OMF-Default-*` 覆写与 `OMF-E7001`/`OMF-E1001` 拒绝 / 401·403·404 隔离） | **v1.4.12 全量压测、四协议 RPC 与跨机 MCP Streamable HTTP 实证环境** |
| **Ubuntu 22.04.5 LTS** | `linux/amd64` | Kernel `5.15.0` · `glibc 2.35` · Intel Core i5-4690K Haswell（2 vCPU `x86-64-v3 + AVX/AVX2`，无 AVX-512 / 1.9 GiB RAM） | `v1.4.4` | 全仓 52 包 `go test -race`（0 竞态）、Haswell SIMD 实测基准（`CountByte` 22.98 GB/s / `CRC32C` 9.27 GB/s）、全量 E2E（222 pytest + 6 snapshots + 14 Robot + 5 Bats）、真实 `one-install --speed-test` + `capabilities`/`preflight` + 12 MCP 工具与 3 MCP 资源实测、Windows 11 ↔ Ubuntu 跨机局域网全协议测试（TLS 1.3 `https://` H3/H2、SHA-256 指纹固定、`quic://`/`h3://`、`http://` `h2c` 与 RFC 7540 `101 Switching Protocols`、`http/1.1` `OMF-W1009`、480 并发混合 RPC + 4,000 次 `oha` 8,406–13,200 req/s 压测、下游 CodecPilot 全链路实测） | **v1.4.4 跨机局域网与 Haswell SIMD 全量压测实证环境** |
| **Windows 11（x64）** | `windows/amd64` | Windows 11 Pro for Workstations（x64） | `v1.4.13` | 全量 52/52 包 `go test`、无 SIMD `pkg/rpcclient`、架构边界与代码健康度门禁（单文件 `<=450` 行 + 直接依赖许可一致）、`golangci-lint v2.16.0`、`govulncheck`、`actionlint`、`goreleaser check`、3 项 Release Fuzz、四平台零 CGO 交叉编译、真实 Windows FFmpeg 8.1+ 实测（含 `aformat` 数组选项、`zscale` HDR→SDR `check-args` 与 CBOR/`X-OMF-Default-*` RPC）、40 模块 Pytest + Robot Framework + Sybil + Cog / Zensical 构建 | 日常开发与完整回归主环境 |
| **Arch Linux（WSL2）** | `linux/amd64` | WSL2 Linux 7.3 内核 · 滚动最新 `glibc` | `v1.4.13` | 全仓 52/52 包 `CGO_ENABLED=1 go test -race`（0 竞态）、无 SIMD `pkg/rpcclient -race`、扩充 Python E2E 套件与原生 Linux FFmpeg 实测 | Linux 竞态、压测与 POSIX 行为回归环境 |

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
