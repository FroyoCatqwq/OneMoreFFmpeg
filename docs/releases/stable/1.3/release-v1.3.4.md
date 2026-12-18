# OneMoreFFmpeg v1.3.4 正式版发布说明

> **发布日期**：2026-12-18 · **通道**：正式版（Stable） · **分支**：`stable`（系列 `1.3.x`）
> **前置稳定版**：[`v1.3.3`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/tag/v1.3.3) · **完整对比**：[`v1.3.3...v1.3.4`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/compare/v1.3.3...v1.3.4)

`v1.3.4` 基于对 `v1.3.3` 的全量源码与安全审计，重点完成了 **Windows 受管别名（`.exe` 硬链接 / `.cmd` 垫片）全链路防误删与防符号链接/目录重定向加固**、**非 NTFS 卷回退 `.cmd` 的显式告警提示**，以及 **自定义 URL 完整性校验边界与多租户 SSRF 风险文档澄清**。所有 23 个冻结命令与 24 个 `/v1` JSON 契约保持完全向后兼容。

---

## 核心修复与安全加固

### 1. Windows 受管别名路径白名单与文件身份二次核验（防篡改、防误删、防越界）
- **目录锚定与符号链接/Junction 阻断**：
  - 收紧 `env set` / `env unset` / `env rollback` / `journal rollback` 与 `update --apply`（`SyncWindowsSelfAlias`）对 `one-more-ffmpeg.exe` 硬链接与 `one-more-ffmpeg.cmd` 垫片的路径校验；
  - 将操作路径严格锚定到当前 `one-more-ffmpeg` 可执行文件所在目录（`SelfExecutable` 父目录），并阻止目标文件或父目录为符号链接/NTFS Junction 时的越界删除或写入；
  - 对 journal 中记载的 `win_self_alias_target` 额外执行目录同源与非符号链接校验，即使 journal 文件被恶意篡改也无法借 `rollback` 指向无关目录或破坏宿主文件。
- **删除/覆写前实时文件身份核验与原子非覆写创建**：
  - 任何删除或替换受管 `one-more-ffmpeg.exe` 硬链接的操作均在执行前实时核验 `NumberOfLinks >= 2 && os.SameFile(alias, selfExe)`，绝不盲信历史 journal 状态；若发现目标已被替换为用户独立可执行文件，立即以 `OMF-E6007`（`NON_MANAGED_FILE`）安全中止；
  - 任何删除受管 `one-more-ffmpeg.cmd` 的操作均在删除前实时核验文件头部的受管标记（`readManagedWindowsCmdShim`），拒绝删除非受管脚本；
  - 新建硬链接改为直接原子调用 `os.Link`（失败再按 `os.ErrExist` 检查是否为既有受管硬链接），消除“先删后建”窗口及误覆盖用户同名 `one-more-ffmpeg.exe` 的风险。

### 2. 非 NTFS 卷回退 `.cmd` 显式告警与操作摘要对齐
- 在 FAT32 / exFAT 等不支持 NTFS 硬链接的卷上执行 `env set --apply` 或 `one-install` 回退生成 `one-more-ffmpeg.cmd` 时：
  - 将操作摘要准确标记为 `shim <path> (non-NTFS .cmd fallback)`，不再误报为 `alias` 硬链接；
  - 通过 `onemoreffmpeg.env-set/v1` 向后兼容新增的可选字段 `warnings`（`omitempty`）以及人类可读输出发出显式 `OMF-W1005` 告警，提醒用户在 PowerShell 5.1/7 中使用逗号分隔多参数写法（例如 `[-bufsize,-crf]`）以避免 `cmd.exe` 将 `|` 误解析为管道符；
  - 同步修正 `envPlan` 指针传递，确保执行期产生的警告完整回传至 CLI 与 JSON 输出，并补充确定性非 NTFS 回退与回滚单元测试。

### 3. 自定义 URL 安全边界文档澄清
- 在 [`docs/reference/CUSTOM_URL_SPEC.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/reference/CUSTOM_URL_SPEC.md) 明确补充：
  - 目录模式同源 `checksum.sha256` 仅用于防传输损坏与校验包完整性，不提供独立于源站之外的发布者签名/抗源站妥协保证；高安全场景建议配合 `--sha256` 固定摘要或受控内网镜像；
  - 若将本 CLI 封装为多租户 Web/API 服务，调用方须在入口层校验并限制 `--url` 目标地址，防止服务端请求伪造（SSRF）。

---

## 下载、校验与升级

- **从 `v1.3.3` 升级**：直接运行 `one-more-ffmpeg update --apply`（支持 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`，替换后自动同步刷新 Windows 硬链接别名与已安装的 5-Shell 动态补全）；
- **便携压缩包内容**：4 平台 `.zip` / `.tar.gz` 均内置 `LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml`、`docs/{USAGE,HOWTO,CONFIGURATION,CHANGELOG,release-v1.3.4}.md` 与 `man/one-more-ffmpeg.1`，附带 Syft SPDX SBOM（`*.spdx.json`）及 GitHub Build Provenance 证明。

---

## 文档与变更日志链接

- 📘 安装指南：[`docs/guides/INSTALL.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/INSTALL.md)
- 🚀 新手上手指南：[`docs/guides/HOWTO.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/HOWTO.md)
- 📖 完整使用教程：[`docs/guides/USAGE.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/guides/USAGE.md)
- 🔌 上游渠道与轨道规则：[`docs/reference/PROVIDERS.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/reference/PROVIDERS.md)
- 🌐 自定义 URL 规范：[`docs/reference/CUSTOM_URL_SPEC.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/reference/CUSTOM_URL_SPEC.md)
- 🖥️ 系统要求与平台基线：[`docs/reference/SYSTEM_REQUIREMENTS.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/reference/SYSTEM_REQUIREMENTS.md)
- 📋 1.3.x 正式版变更日志：[`docs/releases/stable/1.3/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/stable/1.3/CHANGELOG.md)
- 🧪 1.3.x 预览版演进记录：[`docs/releases/prerelease/1.3/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/prerelease/1.3/CHANGELOG.md)
- 🗂️ 全版本总索引：[`docs/releases/CHANGELOG.md`](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/CHANGELOG.md)
