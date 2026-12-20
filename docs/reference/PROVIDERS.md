# Provider、来源与 Release Pin

> **文档定位**：内置渠道（`official` / `martin-riedl`）、自定义渠道与 Release Pin 规范 · **适用版本**：`v1.4.0-pre10` · **配套文档**：[`CUSTOM_URL_SPEC.md`](CUSTOM_URL_SPEC.md) · [`CLI_SCHEMA.md`](CLI_SCHEMA.md) · [`ERROR_CODES.md`](ERROR_CODES.md)
>
> Windows / Linux 默认 `official`（FFmpeg-Builds），macOS 14+ Apple Silicon 默认 `martin-riedl`，另支持用户自定义 URL。

## 1. official provider（Windows / Linux 默认）

`resolve`（在 Windows/Linux 上不带 `--provider`）与 `resolve --provider official` 走内置 official provider：

- **数据源**：<https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/tag/latest>（由 FFmpeg 官方推荐）；
- **默认选择**：`--track daily`（`master` 最新快照）、`gpl` variant、`static` linkage，自动匹配当前平台（`win64` / `linux64` / `linuxarm64`）；
- **实验性稳定版（`--track stable` / `--release-line stable|n9.1|n8.1`）**：动态发现上游 `latest` 发布中的最新 `n<major>.<minor>` 稳定分支资产（命名模板 `ffmpeg-{{.Line}}-latest-{{.Target}}-{{.Variant}}{{.LinkageSuffix}}-{{.Version}}{{.Ext}}`），
  或按 `--release-line n9.1` 精确锁定；
- **系统要求**：工具**不解析**上游 README（它会变化），而是在 resolve 结果的 warning 中给出 README 链接
  <https://github.com/FFmpeg-Builds/FFmpeg-Builds#readme>，请自行查看 Windows 版本 / UCRT、glibc / kernel 要求。

### 命名规则（数据驱动，不写死在逻辑中）

所有上游命名约定集中在 `internal/feature/provider/official` 的 `Rules` 结构中：

| 字段 | 默认值 | 说明 |
|---|---|---|
| `Owner` / `Repo` / `Tag` | `FFmpeg-Builds` / `FFmpeg-Builds` / `latest` | GitHub 仓库与 tag |
| `AssetTemplate` | `ffmpeg-{{.Line}}-latest-{{.Target}}-{{.Variant}}{{.LinkageSuffix}}{{.Ext}}` | 每日快照 Go 模板 |
| `StableAssetTemplate` | `ffmpeg-{{.Line}}-latest-{{.Target}}-{{.Variant}}{{.LinkageSuffix}}-{{.Version}}{{.Ext}}` | 稳定版 Go 模板（如 `n9.1` → `-9.1`） |
| `TargetDir` | `win64→win64`、`linux64→linux64`、`linuxarm64→linuxarm64` | 逻辑 target 到资产 token 的映射 |
| `Extensions` | `win64→.zip`、`linux64→.tar.xz`、`linuxarm64→.tar.xz` | 归档扩展名 |
| `SnapshotLine` | `master` | 快照 line token |
| `StableLinePattern` | `^n[0-9]+\.[0-9]+$` | 稳定版 line 正则 |

上游将来若改资产命名，只需更新 `Rules`（数据），无需改解析逻辑。

## 2. martin-riedl provider（macOS 默认 / Linux 可选）

- **数据源**：<https://ffmpeg.martin-riedl.de/>（由独立解析子包 `internal/feature/provider/martinriedl/parser` 基于 `golang.org/x/net/html`、`goquery`、`htmlquery` 结构化解析 DOM 与重定向）；
- **支持平台**：`macos-arm64`（macOS 14+ Apple Silicon 默认）、`linux64`、`linuxarm64`（仅静态构建 `static`）；
- **轨道支持**：`--track daily`（上游 `snapshot`）与 `--track stable`（上游 `release`，支持 `--release-line 9.1` / `n9.1` / `9.0.2`；当 `/redirect/latest/...` 返回 404 时自动回退 `/info/history/...` DOM 解析）；
- **多压缩包组合**：上游分别发布 `ffmpeg.zip`、`ffprobe.zip` 与可选 `ffplay.zip`（各自附带 `.sha256`），
  `resolve` 固定三者 SHA-256 至 `asset_*` 与 `companion_assets[]`，`download`/`install` 原子校验并合并提取到同一版本化 `bin/` 目录；
- **许可证门禁**：
  - `macos-arm64` 为 **GPLv3（可再分发，无 `--enable-nonfree`）**，开箱即用；
  - `linux64` / `linuxarm64` 含 `--enable-nonfree --enable-decklink`，必须显式传入 `--allow-nonfree`（同时发出 `OMF-W1006`，仅限本地自用）。

```bash
# macOS Apple Silicon（自动默认 martin-riedl，GPLv3）
one-more-ffmpeg resolve --output-format json > release.json
one-more-ffmpeg one-install --track stable

# Linux 可选使用 martin-riedl（含 nonfree 组件，需显式授权）
one-more-ffmpeg resolve --provider martin-riedl --track stable --allow-nonfree --output-format json
```

## 3. 每日构建版（daily）与稳定版（stable）互斥切换规则与宿主机平台校验

- 通过 `--track daily|stable`（或 `--release-line master|stable|n9.1`）选择轨道，默认 `daily`；
- **严格互斥、下载前拦截**：系统中仅保留一条受管轨道。

  若已安装对立轨道，执行 `one-install` / `install` 会在**任何网络请求与下载前**直接返回 `OMF-E7001`，引导改用 `upgrade --track <daily|stable>` 或先执行 `one-uninstall`；
- **专用切换入口（`upgrade --track`）**：
  - 通过 `upgrade --track stable`（或 `daily`）切换时，会在下载前于 `stderr` 明确提示将替换并删除旧轨道，随后完成新轨道下载、校验、解压、二进制自检、`current` 切换与环境刷新，全部成功后再自动删除旧轨道安装目录；
  - 跨轨道切换禁止 `--save-old` 与 `--no-current`（返回 `OMF-E7001`）；不带 `--track` 执行 `upgrade` 会自动继承当前已安装轨道；
- **宿主机架构硬校验**：
  - `install`、`one-install` 与 `upgrade` 强制校验 `--target`（含离线 `--release` JSON 的 `target`）及内置 provider 必须与当前宿主机架构一致，否则在下载前直接返回 `OMF-E3003`；
  - 跨平台解析与离线下载请使用 `resolve --target ...` 与 `download --target ...`。

## 4. 自定义 provider（可选）

支持两种模式（均支持 `http`/`https`，适合自建静态文件服务器，`official`、`martin-riedl` 与 `custom` 为保留 provider ID）：

1. **直链模式（`--mode direct`，默认）**：URL 指向具体归档文件，`--sha256`（64 位 hex）必填；
2. **目录模式（`--mode directory`）**：URL 指向静态目录，按命名规则与 `latest.txt` + `checksum.sha256` 动态解析最新构建（详见 [`CUSTOM_URL_SPEC.md`](CUSTOM_URL_SPEC.md)）。

```bash
# 直链模式
one-more-ffmpeg provider add --id my-ffmpeg --url https://example.invalid/ffmpeg.zip --sha256 <64位SHA256> --apply
# 目录模式
one-more-ffmpeg provider add --id my-mirror --mode directory --name ffmpeg --url https://example.invalid/ffmpeg/ --apply
one-more-ffmpeg provider list --output-format json
one-more-ffmpeg resolve --provider my-ffmpeg --output-format json > release.json
```

- 归档格式支持 `zip` / `tar.xz` / `tar.gz` / `tgz` / `tar.zst`；
- 直链模式下 SHA-256 必填，下载时强制校验，可选 `--checksums-url` 提供第二信源；目录模式从 `checksum.sha256` 自动拉取并校验；
- `provider list` 显示内置 `official` 与 `martin-riedl` + 用户自定义（按 `providers.toml` 顺序）。

## 5. 共享流程、校验来源与安全约束

```bash
one-more-ffmpeg resolve --output-format json > release.json                  # 默认 official（macOS 默认 martin-riedl）
one-more-ffmpeg resolve --track stable --output-format json > release.json   # 实验性稳定版
one-more-ffmpeg download --release release.json                # 强制 SHA-256 校验（含 companion_assets）
one-more-ffmpeg install --release release.json --apply         # 校验宿主机平台与轨道无冲突后安装并自动配置 env（切换对立轨道请用 upgrade --track）
```

`resolve` 只产出 `onemoreffmpeg.release/v1` pin，不下载；`download` / `install` 消费同一 pin，与来源无关。

### 校验来源与安全上限

- **`official`**：从 GitHub Releases API 目标资产原生 `digest`（`sha256:...`）读取校验值；控制平面强制严格 HTTPS（仅 loopback 允许 HTTP 测试）；
- **`martin-riedl`**：每个 zip 包（`ffmpeg.zip` / `ffprobe.zip` / `ffplay.zip`）附带独立 `.sha256` 校验并写入 `asset_sha256` 与 `companion_assets[]`；
- **自定义 `direct` 模式**：登记的 `asset_sha256` 为必需 pin；若配置 `checksums_url` 则同时按最多 `max_redirects`（默认 5）与 4 MiB 上限拉取验证一致，不一致直接失败；
- **自定义 `directory` 模式**：按 7 字段命名规则组装 URL 并从同目录 `checksum.sha256`（单文件上限 2 MiB）读取摘要；
- **通用防护**：
  - 自定义来源允许 `http`/`https`，禁止 URL 内嵌 userinfo（`user:pass@host`），重定向链全程阻止 `https -> http` 降级；
  - 资产名经 `SafeAssetName` 校验（无路径分隔符、无 `..`）；写入路径受 OS 级跨进程锁保护。

## 6. 明确不做

- 稳定版与每日构建版长期共存（两者支持通过 `upgrade --track` 互相切换，但不可共存）；
- 32 位架构（`i386` / 32 位 ARM）与 Intel Mac（`darwin/amd64`）；
- 第三方插件机制 / C ABI；私有制品库；后台自动更新（用户主动 `update` 已支持；实验性 Connect-RPC v2 服务与公开 Go 客户端包 `pkg/rpcclient` 仅封装远程 RPC 协议，见 [`RPC_AND_NETWORKING.md`](RPC_AND_NETWORKING.md)）。

完整字段与退出码见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md) 与 [`ERROR_CODES.md`](ERROR_CODES.md)。
