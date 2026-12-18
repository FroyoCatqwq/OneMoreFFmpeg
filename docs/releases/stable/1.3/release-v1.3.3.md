# OneMoreFFmpeg v1.3.3 正式版发布说明

> **发布日期**：2026-12-18 · **通道**：正式版（Stable） · **分支**：`stable`（系列 `1.3.x`）
> **前置稳定版**：[`v1.3.2`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/tag/v1.3.2) · **完整对比**：[`v1.3.2...v1.3.3`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/compare/v1.3.2...v1.3.3)

`v1.3.3` 修复了两个在 Windows 真实环境（含混合显卡笔记本与 PowerShell 5.1 / PowerShell 7）中定位到的关键缺陷：**显卡误识别与重复识别**，以及 **Windows `.cmd` 垫片导致 PowerShell 传入含 `|` 参数（如 `"common-args:[-bufsize|-crf]"`）被 `cmd.exe` 截断报错**。

---

## 核心修复

### 1. 修复显卡误识别与重复识别（Windows WDDM `D3DKMT` + 跨平台物理总线去重）
- **根因定位**：Windows 间接显示驱动（IDDCX，如 GameViewer、Parsec、Sunshine、Spacedesk、远程桌面虚拟显示器）在 `IDXGIFactory1::EnumAdapters1` 中会镜像所绑定渲染显卡的 `Description`、`VendorID`、`DeviceID` 与显存容量并分配独立 `AdapterLuid`，且不设置 `DXGI_ADAPTER_FLAG_SOFTWARE`，导致一台单独显主机在 `hardware` / `preflight` 中被误报为两张完全相同的独立显卡（例如同一张 `NVIDIA GeForce RTX 4060 Laptop GPU` 或 `GTX 1660 Ti` 出现两次）；
- **零 CGO 原生 WDDM 内核级判定（`gdi32.dll`）**：
  - 在 Windows 探测链路中调用 `D3DKMTOpenAdapterFromLuid` + `D3DKMTQueryAdapterInfo`（`KMTQAITYPE_ADAPTERTYPE` 与 `KMTQAITYPE_ADAPTERADDRESS`）：
    - 准确识别 `IndirectDisplayDevice` 与纯显示适配器（`!RenderSupported && !ComputeOnly`），将其标记为 `kind="virtual"`（`evidence="wddm_indirect_display"` / `"wddm_display_only"`，清零虚假显存并在 `--include-virtual` 下附加 `(indirect display)` 标注），默认列表与 `preflight` 彻底不再重复或误报，且不依赖 `--no-runtime-probe` 即可生效；
    - 直接采信 WDDM `HybridDiscrete` / `HybridIntegrated` 标志与真实 PCI Bus:Device:Function（`pci:0000:BB:DD.F`），大幅提升核显/独显判定准确度；
- **NVML 合并与跨平台物理总线去重**：
  - `mergeGPUsWithNVML` 跳过 `virtual` 适配器，不再将真实驱动版本或显存误贴到虚拟/间接显示适配器上；
  - `deduplicateGPUs` 升级为按物理硬件地址（PCI BDF / DXGI LUID）及核显维度去重，保留更完整的真实适配器，同时完整保留多插槽多独显工作站（不同 PCI 槽位的多张同型号显卡）与 macOS `spdisplays_pci` 设备；
  - 扩充虚拟显示器名称关键字（`gameviewer`/`spacedesk`/`todesk`/`sunlogin`/`rustdesk`/`sunshine`/`evdi`/`vkms`/`simpledrm` 等）与新一代 AMD 核显型号（`840M`/`860M`/`8040S`/`8050S`/`8060S`）。

### 2. 修复 Windows PowerShell 5.1 / PowerShell 7 调用 `one-more-ffmpeg` 含 `|` 参数报错
- **根因定位**：此前 `env set` / `one-install` 在带版本后缀的 Windows 二进制旁生成 `one-more-ffmpeg.cmd` 包装脚本。在 Windows PowerShell 5.1 与 PowerShell 7 中执行 `one-more-ffmpeg capabilities batch ... "common-args:[-bufsize|-crf]"` 时，PowerShell 会去掉无空格参数的引号后再交给 `cmd.exe` 启动 `.cmd`，`cmd.exe` 将 `|` 误解析为管道符，直接报错 `'-crf]' is not recognized as an internal or external command`；
- **改用零空间占用的原生 NTFS 硬链接别名 `one-more-ffmpeg.exe`**：
  - `env set --apply` / `one-install` 在 NTFS 卷上优先为带版本后缀的二进制创建原子 NTFS 硬链接 `one-more-ffmpeg.exe`（无需管理员权限、0 额外磁盘占用、绕过 `cmd.exe` 且不受 PowerShell `ExecutionPolicy = Restricted` 限制），并自动清理旧版受管 `one-more-ffmpeg.cmd`；
  - 严格通过文件硬链接计数（`NumberOfLinks >= 2`）+ `os.SameFile` 区分受管硬链接与用户手动重命名的独立 `one-more-ffmpeg.exe`，绝不覆盖或误删用户独立二进制；完整支持 `env unset --apply` 与 `env rollback`；
  - 在不支持硬链接的卷（如 FAT32 / exFAT）上自动回退受管 `one-more-ffmpeg.cmd`；
  - `one-more-ffmpeg update --apply` 自更新后自动同步刷新受管 `one-more-ffmpeg.exe` 硬链接并迁移清理旧 `.cmd`；
- **兼容逗号分隔多参数写法**：`capabilities common-args` / `capabilities batch` 的方括号多参数列表在继续支持 `[-bufsize|-crf]` 的同时，新增兼容 `[-bufsize,-crf]` 逗号分隔写法。

---

## 快速验证示例

```powershell
# 1. 硬件探测：单独显 + 核显 + 虚拟显示器主机不再重复识别显卡
one-more-ffmpeg hardware --no-runtime-probe
one-more-ffmpeg hardware
one-more-ffmpeg hardware --include-virtual

# 2. PowerShell 5.1 / PowerShell 7：从 v1.3.2 升级后运行一次 env set --apply 即可将旧 .cmd 迁移为原生 .exe 硬链接
one-more-ffmpeg env set --apply
one-more-ffmpeg capabilities batch list:encoders,formats topic:format=mp4 "common-args:[-bufsize|-crf]" "inspect:-vf yadif,crop=640:480"
```

---

## 下载、校验与升级

- **从 `v1.3.2` 升级**：运行 `one-more-ffmpeg update --apply`（支持 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`，替换后自动刷新已安装的 5-Shell 动态补全）；若当前 Windows 目录仍存在旧版 `one-more-ffmpeg.cmd`，升级完成后执行一次 `one-more-ffmpeg env set --apply`（或直接下载新版 `v1.3.3` 运行 `one-install` / `env set --apply`）即可无缝切换为原生 `one-more-ffmpeg.exe` 硬链接别名；
- **便携压缩包内容**：4 平台 `.zip` / `.tar.gz` 均内置 `LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`、`docs/{USAGE,HOWTO,CONFIGURATION,CHANGELOG,release-v1.3.3}.md` 与 `man/one-more-ffmpeg.1`，附带 Syft SPDX SBOM（`*.spdx.json`）及 GitHub Build Provenance 证明。

---

## 文档与变更日志链接

- 📘 安装指南：[`docs/guides/INSTALL.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/INSTALL.md)
- 🚀 新手上手指南：[`docs/guides/HOWTO.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/HOWTO.md)
- 📖 完整使用教程：[`docs/guides/USAGE.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/USAGE.md)
- 🔌 上游渠道与轨道规则：[`docs/reference/PROVIDERS.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/reference/PROVIDERS.md)
- 🖥️ 系统要求与平台基线：[`docs/reference/SYSTEM_REQUIREMENTS.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/reference/SYSTEM_REQUIREMENTS.md)
- 📋 1.3.x 正式版变更日志：[`docs/releases/stable/1.3/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/stable/1.3/CHANGELOG.md)
- 🧪 1.3.x 预览版演进记录：[`docs/releases/prerelease/1.3/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/prerelease/1.3/CHANGELOG.md)
- 🗂️ 全版本总索引：[`docs/releases/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/CHANGELOG.md)
