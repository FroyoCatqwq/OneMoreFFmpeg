# 使用手册：安装、升级、环境与事务管理

> **所属系列**：[完整使用手册总览（USAGE）](../USAGE.md) · **适用版本**：`v1.4.12`

本篇详述 FFmpeg 安装、升级、卸载、动态镜像测速、受控系统级覆盖、多 Shell 环境/补全、事务回滚与 CLI 自更新的完整参数与操作习惯。

---

## 1. 一键安装与卸载（`one-install` / `one-uninstall`）

一键命令默认直接应用，可附加 `--dry-run` 预览完整计划而不改动磁盘。

```bash
# 一键安装（动态测速优选镜像 + 安装 + 写 current + 配置 PATH/shim）
one-more-ffmpeg one-install --speed-test

# 安装实验性上游稳定版轨道（与 daily 严格互斥）
one-more-ffmpeg one-install --track stable --speed-test

# 指定自定义 provider 或跳过环境写入
one-more-ffmpeg one-install --provider corp-dir --no-env

# 一键卸载受管 FFmpeg 与托管环境块
one-more-ffmpeg one-uninstall
```

---

## 2. 分步安装、升级与卸载（`install` / `upgrade` / `uninstall`）

| 命令 | 默认行为 | 关键参数 |
|---|---|---|
| `install` | dry-run（需 `--apply`） | `--release <json>`、`--artifact <file>`、`--no-env`、`--speed-test`、`--overwrite-system-ffmpeg` |
| `upgrade` | 直接执行（可 `--check` / `--dry-run`） | `--track daily\|stable`、`--save-old`、`--speed-test`、`--overwrite-system-ffmpeg` |
| `uninstall` | dry-run（需 `--apply`） | `--current`、`--installation-id <id>`、`--root <dir>`、`--unset-env`、`--purge` |

```bash
# 分步安装
one-more-ffmpeg resolve --output-format json > release.json
one-more-ffmpeg download --release release.json --speed-test
one-more-ffmpeg install --release release.json --apply

# 检查是否有新版本（只读）
one-more-ffmpeg upgrade --check

# 升级并保留旧版本目录（便于随时回切）
one-more-ffmpeg upgrade --save-old --speed-test

# 卸载指定版本（先不加 --apply 预览）
one-more-ffmpeg uninstall --installation-id <inst-id> --apply
```

---

## 3. 动态镜像站发现、代理与实时测速

- **零硬编码动态镜像池**：运行时从 Hiwiki（Brotli 压缩响应）与 Akams（Next.js 静态 chunk）动态拉取在线镜像节点，并支持 jsDelivr 静态加速。
- **镜像策略（`--github-mirror`）**：`auto`（默认，直连失败自动回退镜像池）、`fast`（优先镜像池）、`off`（仅直连）。
- **下载前实测排序（`--speed-test`）**：适用于 `download` / `install` / `one-install` / `upgrade`，执行 128 KiB Range GET 真实吞吐测速并自动选用最快节点。
- **代理与重试**：支持 `--proxy`（HTTP/HTTPS/SOCKS5/SOCKS5H）及系统代理自动识别；内置 `go-retryablehttp` 幂等 `GET`/`HEAD` 指数退避重试。

```bash
one-more-ffmpeg --proxy socks5h://127.0.0.1:1080 one-install
one-more-ffmpeg --github-mirror fast one-install --speed-test
```

---

## 4. 受控覆盖系统级 FFmpeg（`--overwrite-system-ffmpeg`）

适用于 `install`、`one-install` 与 `upgrade`，用于替换系统目录中已存在的 `ffmpeg` / `ffprobe` / `ffplay` 三件套：

- **门禁 1（显式授权）**：必须同时传 `--system --authorize-system`，否则报错 `OMF-E7005`；
- **门禁 2（真实提权）**：必须以 Windows Administrator 或 Unix root（`sudo`）运行，否则报错 `OMF-E6003`；
- **门禁 3（受保护系统目录）**：目标命中 `/usr/bin`、`/opt/homebrew/bin`、`C:\Windows\System32` 等受保护路径时，需额外显式传 `--force`；
- **事务备份与回滚**：覆盖前自动备份原二进制到 `<DataRoot>/backups/system-overwrite-<journalID>`，任何步骤失败自动恢复原文件。

```bash
sudo one-more-ffmpeg upgrade --overwrite-system-ffmpeg --system --authorize-system --dry-run
sudo one-more-ffmpeg upgrade --overwrite-system-ffmpeg --system --authorize-system
```

---

## 5. 环境管理（`env`）与 5-Shell 动态补全（`completion`）

```bash
# 查看当前环境与 PATH 托管状态（只读）
one-more-ffmpeg env status

# 写入或撤销受管 PATH / shim（常规写操作，需 --apply）
one-more-ffmpeg env set --apply
one-more-ffmpeg env unset --apply

# 自动检测并安装/刷新当前 Shell 动态补全（支持 bash / zsh / fish / pwsh / powershell，拒绝 cmd）
one-more-ffmpeg completion install
one-more-ffmpeg completion uninstall

# 也可手动输出补全脚本供自行加载
one-more-ffmpeg completion bash
one-more-ffmpeg completion zsh
one-more-ffmpeg completion fish
one-more-ffmpeg completion powershell
```

---

## 6. 事务日志（`journal`）、健康检查（`doctor`）与 CLI 自更新（`update`）

```bash
# 健康体检（检查 data-root、current、三件套、PATH、缓存等）
one-more-ffmpeg doctor
one-more-ffmpeg doctor --output-format json --detail compact

# 查看历史写操作事务并回滚
one-more-ffmpeg journal list --output-format json
one-more-ffmpeg journal rollback --journal <journal-id> --apply

# 检查并应用 CLI 本体自更新（支持 --prerelease / --channel stable|prerelease）
one-more-ffmpeg update
one-more-ffmpeg update --apply
one-more-ffmpeg update --channel prerelease --apply
one-more-ffmpeg update --recover
```

> 详细规范见：[环境变量与事务参考](../../reference/ENVIRONMENT.md) · [平台环境细则](../../reference/PLATFORM_ENVIRONMENT.md) · [系统运行基线](../../reference/SYSTEM_REQUIREMENTS.md)
