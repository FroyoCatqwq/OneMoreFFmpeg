# 新手上手指南（HOWTO）

> 面向第一次使用 OneMoreFFmpeg 的你。照着「最短正确流程」走一遍即可用上 `ffmpeg`。
> 如果你已经遇到「装完了却 `ffmpeg: command not found`」，直接跳到 [§5 排错](#5-为什么装完了-ffmpeg-还是找不到)。

---

## 1. 先搞清楚：这个工具是什么

OneMoreFFmpeg **不是 FFmpeg 本身**，而是一个「FFmpeg 安装管理器」。它帮你：

1. 从 FFmpeg-Builds 官方 latest（或你自己的 URL）**下载** FFmpeg 压缩包并校验；
2. **安装**到一个带版本号的目录；
3. 把 `ffmpeg` / `ffprobe` / `ffplay` 三个命令**接进你的 PATH**；
4. 以后可以**切换版本、卸载、回滚**。

装好之后，你敲的 `ffmpeg` 才是真正的 FFmpeg。

### 必须先懂的 5 个词

| 词 | 含义 |
|---|---|
| **data-root** | 所有下载/安装/记录的「家目录」。Linux：`~/.local/share/onemoreffmpeg`；Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`。 |
| **current** | 一个指向「当前启用版本」的链接。`ffmpeg` 命令最终就是指向 `current/bin/ffmpeg`。**没有 current，ffmpeg 就用不了。** |
| **PATH / shim** | 让终端能找到 `ffmpeg` 与 `one-more-ffmpeg` 的机制。Linux 在 `~/.local/bin` 放转发脚本（shim）并更新 `~/.profile`/`~/.bashrc`/`~/.zshrc`/fish 配置；Windows 改用户 PATH 并为带版本后缀的 exe 生成 `one-more-ffmpeg.cmd`。**`install --apply` 与 `one-install` 默认会自动完成这一步（传 `--no-env` 可跳过），也可单独执行 `env set --apply`。** |
| **dry-run** | 常规写操作（`install`/`uninstall`/`env`/`provider add`/`update`）**默认只预览、不改动**，必须加 `--apply` 才真正执行；一键命令 `one-install` / `one-uninstall` 默认直接生效，传 `--dry-run` 预览。 |
| **journal** | 每次写操作的流水记录，出了问题可以 `journal rollback` 回滚。 |

> 一句话记住最省事用法：直接运行 **`omf one-install`**（`one-key-install-ffmpeg` 的别名，默认完成解析、下载、安装、建立 `current` 与多 Shell PATH/env 配置；支持 `--proxy` 与 `--github-mirror gh-proxy` 加速），然后**开新终端**即可使用 `ffmpeg` 和 `one-more-ffmpeg`。
> 如需分步可控流程：**`resolve` → `download` → `install --apply`（自动建 `current` 并配好 PATH/env，加 `--no-env` 则手动 `env set --apply`）→ 开新终端 → `ffmpeg` 可用**。

---

## 2. 最短正确流程（Linux）

假设你已经从 [Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) 下载了 `one-more-ffmpeg-v1.2.5-linux-amd64`。下面用 `omf` 代指这个文件。

```bash
# 0) 赋予执行权限，改个短名字（可选）
chmod +x one-more-ffmpeg-v1.2.5-linux-amd64
alias omf=./one-more-ffmpeg-v1.2.5-linux-amd64

# 1) 确认能跑
omf version
# 期望：OneMoreFFmpeg 1.2.5 (...) linux/amd64 ...

# 推荐捷径（一键安装）：一条命令完成解析、下载、安装并写 bash/zsh/fish PATH/shim
omf one-install
# 如需走代理或优先使用 gh-proxy 加速：
# omf --proxy socks5://127.0.0.1:1080 one-install
# omf --github-mirror gh-proxy one-install

# 或标准分步流程：解析官方 FFmpeg-Builds 最新快照（默认 gpl/static/x86_64），然后下载安装。
# 无需注册 provider：official 是内置默认来源，且会自动匹配当前平台 target。
omf resolve --json > release.json
omf download --release release.json
omf install --release release.json --apply
# 期望最后几行：
#   root: /home/you/.local/share/onemoreffmpeg/apps/official/...
#   current: symlink          <-- 看到 current 不是 missing 就对了
#   installation: inst-...
#   env: applied=true journal=journal-...
#   open a new shell to use ffmpeg and one-more-ffmpeg
# （若 install 时加了 --no-env，可再单独执行 omf env set --apply）

# 2) 关键：打开一个【新终端】（或执行 source ~/.profile / ~/.bashrc / ~/.zshrc）
#    当前这个终端不会立刻看到新 PATH！

# 3) 在新终端里验证
ffmpeg -version
# 期望：ffmpeg version ... （成功！）

# 4) 体检，应全绿
omf doctor
# healthy: true
```

稳定版（`n*` 资产）目前**暂不支持**（`OMF-E3004`），请使用默认的 master 快照。

---

## 3. 最短正确流程（Windows）

下载 `one-more-ffmpeg-v1.2.5-windows-amd64.exe`，在 PowerShell 里：

```powershell
# 改个短名字（可选）
Rename-Item .\one-more-ffmpeg-v1.2.5-windows-amd64.exe omf.exe

.\omf.exe version
# 推荐一键安装（自动下载、校验、建 current 并把 ffmpeg 与 one-more-ffmpeg 写入 HKCU 用户 PATH）：
.\omf.exe one-install
# 或分步执行：
# .\omf.exe resolve --json | Out-File -Encoding utf8 release.json
# .\omf.exe download --release release.json
# .\omf.exe install --release release.json --apply
# 关键：【关掉当前 PowerShell，开一个新的】
ffmpeg -version                              # 新窗口里验证
one-more-ffmpeg doctor                       # healthy: true
```

> Windows 不需要 `source`，但**必须开新终端**才能看到新 PATH。

---

## 4. 每个命令到底干了什么

| 命令 | 作用 | 会改东西吗 |
|---|---|---|
| `version` | 看版本 | 否 |
| `install --apply` | 从 release/artifact 校验+解压+建立 current，并默认配置多 Shell PATH/env（传 `--no-env` 或 `--no-current` 可跳过环境写入） | 是（默认 dry-run） |
| `env set --apply` | 单独接 PATH / 写 shim / 写多 Shell profile 与环境变量 | 是（默认 dry-run） |
| `doctor` | 体检，看哪里没接好 | 否 |
| `env status` | 看 current / PATH / 变量现状 | 否 |
| `detect` | 扫描系统里**已有的**与受管目录下的 FFmpeg（自动去重 POSIX shim 与 junction） | 否 |
| `uninstall --apply` | 把某版本移入 quarantine（省略 `--root` 时自动匹配 `current` 或唯一安装，可用 `--unset-env` 一并清理环境） | 是（默认 dry-run） |
| `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` | 一键安装 / 一键卸载（别名 `one-install` / `one-uninstall`，组合 download+install+env，默认直接生效，加 `--dry-run` 预览） | 是（默认 apply） |
| `journal list` / `journal rollback --apply` | 看流水 / 回滚 | rollback 是 |
| `provider list` / `provider add --apply` | 看 / 添加 provider | add 是（默认 dry-run） |
| `capabilities` / `capabilities <kind>` / `capabilities topic <topic>` | 检查 FFmpeg 18 项能力（自动发现、完整可读标志、官方文档链接、可复现 FFmpeg 命令，默认走缓存） | 否（只读，写缓存文件） |
| `update` / `update --apply` | 检查新版（严格只读） / 自更新本程序 | apply 是（默认 dry-run） |

> **透明可复现命令**：每当 OneMoreFFmpeg 在人类模式下调用 `ffmpeg`/`ffprobe`/`ffplay`（如 `detect`、`validate`、`capabilities`、`doctor`、`install`），stderr 会打印 `running: <完整命令>`，能力列表与帮助输出还会附带 `command: ...` 行与 FFmpeg 官方文档链接——你可以直接复制命令用 `ffmpeg` 手动复现（传 `--quiet` 或 `--json` 时隐藏 `running:` 行）。

---

## 5. 为什么装完了 `ffmpeg` 还是找不到？

对照常见踩坑（很多人第一次都会遇到）：

### 坑 1：`install` 时传了 `--no-env` / `--no-current` 或漏了 `--apply`
**原因**：默认 `install` 只是预览（dry-run），不会写入任何文件；若传入 `--no-env` 或 `--no-current`，则不会写 PATH/shim。
**解决**：执行 `omf install --release release.json --apply`（或 `omf one-install`）；若只缺 PATH，再执行 `omf env set --apply` 并开新终端。

### 坑 2：跑了 `env set` 还是不行
**原因**：没加 `--apply`，那只是预览（输出 `applied=false`）。
**解决**：`omf env set --apply`，确认输出 `applied=true`。

### 坑 3：`env set --apply` 成功了，当前终端还是找不到
**原因**：当前终端的 PATH 是启动时快照，不会自动更新。
**解决**：**开新终端**；Linux 也可 `source ~/.profile`。

### 坑 4：`ffmpeg` 报「没有那个文件或目录 / No such file or directory」
例如：
```
/home/you/.local/bin/ffmpeg: 行 3: /home/you/.local/share/onemoreffmpeg/current/bin/ffmpeg: 没有那个文件或目录
```
**原因**：shim 在，但它指向的 `current/bin/ffmpeg` 不存在——也就是 **current 缺失或损坏**（通常因为安装没真正完成）。
**解决**：
```bash
omf doctor                 # 若 current_exists: false，说明没装好
omf resolve --json > release.json && omf download --release release.json && omf install --release release.json --apply  # 重新装
omf env set --apply        # 确保 PATH 接好
# 开新终端再试
```

### 坑 5：`install --apply` 好像「卡住」了
**原因**：它在**下载**几十 MB 的压缩包，网速慢时要等一会儿，不是死机。
**解决**：耐心等。**不要 Ctrl+C / Ctrl+Z**——中途打断会留下「pending journal」（未完成事务），让状态变乱。

### 坑 6：doctor 显示 `1 pending journals`
**原因**：有一次写操作被中断（比如坑 5 里 Ctrl+Z 停掉了安装）。
**解决**：
```bash
omf journal list                       # 看是哪条
omf journal rollback --journal <id> --apply   # 回滚它
omf install --release release.json --apply --force  # 再干净地装一次
```

---

## 6. 常见错误码速查

| 报错 | 含义 | 怎么办 |
|---|---|---|
| `OMF-E3001: provider id is not registered` | 自定义 provider 未登记 | 默认用 official（无需登记）；若用自定义，先 `provider add --id ... --url ... --sha256 ... --apply`。 |
| `OMF-E7001: unsupported variant` | variant 不支持 | 用 `gpl` / `lgpl` / `nonfree`；nonfree 需加 `--allow-nonfree`。 |
| `OMF-E6003: system scope requires elevation` | 用了 `--system` 但未提权 | 普通用户别用 `--system`；确需全局安装请用 sudo/管理员运行。`--authorize-system` 只能用于 dry-run 预览，不能替代提权。 |
| `OMF-E6009: data root is locked` | 另一个 install/env 正在跑 | 等它结束再试。 |
| `doctor healthy=false` | 有检查项没过 | 看具体哪行 false，对照 §5。 |

### provider 怎么选

默认使用内置 **official** provider（FFmpeg-Builds 官方 latest 快照），无需注册：

```bash
omf resolve --json > release.json                 # 默认 gpl/static/x86_64 master 快照
omf resolve --target linux64 --json > release.json # 明确平台
omf download --release release.json
omf install --release release.json --apply
```

- 稳定版（`n9.0` 等）暂不支持（`OMF-E3004`）；非 x86_64 架构不支持（`OMF-E3003`）；
- 系统要求请查看上游 README（resolve 的 warning 会给出链接）。

也可以用你自己的 URL（支持 http/https，适合自建服务器）：

```bash
omf provider add --id my-ffmpeg --url https://example.invalid/ffmpeg.zip --sha256 <64位SHA256> --apply
omf resolve --provider my-ffmpeg --json > release.json
omf download --release release.json
omf install --release release.json --apply
```

---

## 7. 切换 / 卸载 / 回滚

```bash
# 装新版本会自动把 current 切过去
omf resolve --json > release.json && omf download --release release.json && omf install --release release.json --apply

# 卸载当前或指定版本（移入 quarantine，不是真删，可恢复）
omf uninstall --apply                      # 自动定位 active current 或唯一托管安装
omf uninstall --current --unset-env --apply # 卸载并同时清理托管环境变量与 shim
omf one-key-uninstall-ffmpeg               # 一键卸载（别名 one-uninstall，等价于 unset-env + uninstall --apply）

# 看历史事务
omf journal list

# 回滚某次操作（install/uninstall/env 都行）
omf journal rollback --journal <id> --apply

# 环境接错了想重来
omf env unset --apply
omf env set --apply
```

---

## 8. 彻底搞乱了的「自救」流程

```bash
omf doctor                 # 1. 先看现状
omf journal list           # 2. 看有没有 pending
# 3. 有 pending 就回滚掉
omf journal rollback --journal <id> --apply
# 4. 干净重装 + 重接环境
omf install --release release.json --apply --force
omf env unset --apply
omf env set --apply
# 5. 开新终端
ffmpeg -version
omf doctor                 # healthy: true
```

> 实在不行可以删除 data-root 重来，但**先执行 `env unset --apply`**：`env set --apply` 还写过 `~/.local/bin` shim、`~/.profile` 托管块或注册表变量，仅删目录会留下失效条目（见上一节）。清空 data-root 本身：
> Linux `rm -rf ~/.local/share/onemoreffmpeg`，然后从 §2 重新走一遍。

---

## 9. 更新 OneMoreFFmpeg 自己

工具能**自己更新自己**（只更新 CLI 程序，不影响已安装的 FFmpeg）：

```bash
omf update            # 只检查有没有新版，不改动（默认 dry-run）
omf update --apply    # 下载新版、校验 SHA-256、原子替换当前程序
omf update --json     # 机器可读输出；外部程序据此决定是否提示用户
```

- 替换程序时若失败会自动回滚到旧版，不会把工具弄坏；
- Windows 上正在运行的程序不能直接删除，新版本会先原子就位；遗留的 `.old` 备份会在下次运行 `update --apply` 或 `update --recover` 时自动清理（默认 `update` 保持严格只读），且不会干扰进度条显示。

> 下载 FFmpeg 或 CLI 更新包时，如果终端是交互式的会使用 `vbauerster/mpb/v8` 渲染动画进度条（含百分比、速率与 ETA）；在 CI、`--json`、`--quiet` 或输出被重定向（pipe）时改为纯文本阶段日志或不输出，stdout 始终只有 JSON。

## 10. 下一步

- 内置完整教程：`omf --in-detail-usage`
- 进阶教程：[`USAGE.md`](USAGE.md)
- 能力探测与可读标志：[`CAPABILITIES.md`](../reference/CAPABILITIES.md)
- 系统要求与权限模型：[`SYSTEM_REQUIREMENTS.md`](../reference/SYSTEM_REQUIREMENTS.md)
- 全部错误码：[`ERROR_CODES.md`](../reference/ERROR_CODES.md)
- 命令契约：[`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md)

记住最短用法就不会迷路：**`one-install` → 开新终端 → `ffmpeg`**（或分步 `resolve` → `download` → `install --apply` → 开新终端）。