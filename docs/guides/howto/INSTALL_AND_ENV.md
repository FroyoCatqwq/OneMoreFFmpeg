# 上手教程：安装、镜像测速、环境与排错

> **所属系列**：[零基础教程总览（HOWTO）](../HOWTO.md) · **适用版本**：`v1.4.0-pre10`

本篇带你完成 FFmpeg 安装、国内网络加速测速、多 Shell PATH 配置、受控系统级覆盖与常见排错。

---

## 1. 一键安装（最推荐）

`one-install`（完整命令名 `one-key-install-ffmpeg`）自动完成：**解析最新版 → 下载并校验 SHA-256 → 解压安装 → 建立 `current` → 写入 PATH / shim**。

### Linux / macOS

```bash
chmod +x one-more-ffmpeg-v1.4.0-pre10-linux-amd64
alias omf=./one-more-ffmpeg-v1.4.0-pre10-linux-amd64

# 1) 一键安装（国内网络建议加 --speed-test 自动测速优选动态镜像）
omf one-install --speed-test

# 2) 安装当前 Shell 的 Tab 动态自动补全（支持 bash / zsh / fish / pwsh）
omf completion install

# 3) 打开新终端（或重新加载 shell 配置）后验证
ffmpeg -version
one-more-ffmpeg doctor
```

### Windows（PowerShell）

```powershell
Rename-Item .\one-more-ffmpeg-v1.4.0-pre10-windows-amd64.exe omf.exe

# 1) 一键安装（支持 --speed-test 自动测速优选镜像）
.\omf.exe one-install --speed-test

# 2) 安装 PowerShell 动态补全（支持 PowerShell 5.1 / 7+，不支持 cmd）
.\omf.exe completion install

# 3) 关闭当前窗口，打开新的 PowerShell 验证
ffmpeg -version
one-more-ffmpeg doctor
```

> **dry-run 提示**：`one-install` 默认直接生效，传 `--dry-run` 可先预览不改动；常规 `install` / `env set` 默认预览，必须加 `--apply` 才会写入。

---

## 2. 分步可控安装

如果需要先审阅下载链接或离线分发，可拆成三步：

```bash
# 1) 解析目标版本元数据
one-more-ffmpeg resolve --output-format json > release.json

# 2) 下载并校验 SHA-256（支持断点续传与 --speed-test）
one-more-ffmpeg download --release release.json --speed-test

# 3) 安装并配置环境（加 --no-env 可跳过写 PATH，稍后手动 env set --apply）
one-more-ffmpeg install --release release.json --apply
```

---

## 3. 网络代理与动态镜像测速

OneMoreFFmpeg **不硬编码静态镜像表**，而是在运行时动态拉取 Hiwiki / Akams 等在线镜像池（90+ 节点），并支持 jsDelivr 静态加速。

```bash
# 方式 A：下载前实时 128 KiB Range GET 测速，自动挑最快镜像
one-more-ffmpeg one-install --speed-test

# 方式 B：显式指定代理（支持 http / https / socks5 / socks5h）
one-more-ffmpeg --proxy socks5://127.0.0.1:1080 one-install

# 方式 C：指定镜像策略（auto 默认失败自动切源 / fast 优先动态镜像池 / direct 仅直连）
one-more-ffmpeg --github-mirror fast one-install
```

---

## 4. 受控覆盖系统级 FFmpeg（进阶）

如果系统目录（如 `/usr/local/bin` 或 `C:\Program Files\...`）已存在旧版 FFmpeg 且你希望直接替换系统三件套，必须同时满足三道安全门禁：

1. 显式传入 `--overwrite-system-ffmpeg --system --authorize-system`；
2. 以真实 **Administrator（Windows 管理员终端）** 或 **root（`sudo`）** 权限运行；
3. 若目标位于受保护系统/包管理器目录（如 `/usr/bin`、`/opt/homebrew/bin`、`C:\Windows\System32`），需额外追加 `--force`。

```bash
# 先预览影响范围（不会改动系统文件）
sudo one-more-ffmpeg one-install --overwrite-system-ffmpeg --system --authorize-system --dry-run

# 确认无误后执行（覆盖前会自动备份到 <DataRoot>/backups/system-overwrite-<journalID>）
sudo one-more-ffmpeg one-install --overwrite-system-ffmpeg --system --authorize-system
```

---

## 5. 升级、卸载与回滚

```bash
# 检查并一键升级（加 --check 只检查；加 --save-old 保留旧版本）
one-more-ffmpeg upgrade --speed-test

# 一键卸载 FFmpeg 与托管环境配置
one-more-ffmpeg one-uninstall

# 查看事务流水并回滚某次写操作
one-more-ffmpeg journal list --output-format json
one-more-ffmpeg journal rollback --journal <journal-id> --apply

# 自更新 CLI 本体（默认只检查，加 --apply 替换）
one-more-ffmpeg update --apply
```

---

## 6. 常见排错：装完了为什么找不到 `ffmpeg`？

按以下顺序排查，99% 的问题都能在 1 分钟内定位：

1. **没有重开终端**：PATH 写入对当前已打开的终端不生效，请**关闭并重新打开一个新终端**。
2. **漏加 `--apply`**：如果用的是 `install` 而不是 `one-install`，必须带 `--apply` 才会真正落地。
3. **检查环境状态**：执行 `one-more-ffmpeg env status` 与 `one-more-ffmpeg doctor`，确认 `current` 不是 `missing` 且 PATH 已包含托管目录。
4. **手动补写环境**：若安装时传了 `--no-env`，补执行 `one-more-ffmpeg env set --apply` 后重开终端。
5. **从 `v1.3` 及更早版本升级**：必须先卸载旧版并**彻底删除旧数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg`），再重新安装 `v1.4`。

> 详细参数说明请查阅：[安装、升级与环境管理手册](../usage/INSTALL_UPGRADE_ENV.md) · [环境与事务参考](../../reference/ENVIRONMENT.md)
