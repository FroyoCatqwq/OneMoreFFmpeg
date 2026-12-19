# 新手上手指南（HOWTO）

> **文档定位**：零基础分步上手教程 · **适用版本**：`v1.4.0-pre4`（稳定版 `v1.3.5`） · **相关文档**：[`INSTALL.md`](INSTALL.md) · [`USAGE.md`](USAGE.md) · [`MIGRATION.md`](MIGRATION.md) · [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md) · [`CONFIGURATION.md`](../reference/CONFIGURATION.md)
>
> 照着「最短正确流程」走一遍即可用上 `ffmpeg`；如果遇到「装完了却 `ffmpeg: command not found`」，请直接跳到下文 **§7 为什么装完了 ffmpeg 还是找不到**。

## 1. 先搞清楚：这个工具是什么

OneMoreFFmpeg **不是 FFmpeg 本身**，而是一个「FFmpeg 安装管理器 + 能力探测引擎」。它帮你：

1. 从内置官方源（Windows/Linux 默认 `official` FFmpeg-Builds、macOS 默认 `martin-riedl`，支持 `daily` 快照与实验性 `--track stable` 稳定版）或你自己的 URL **下载** FFmpeg 压缩包并校验 SHA-256；
2. **安装**到一个带版本号的隔离目录；
3. 把 `ffmpeg` / `ffprobe` / `ffplay` 与 `one-more-ffmpeg` **接进你的 PATH**；
4. 随时**查询 FFmpeg 支持的编码器/滤镜/封装格式、诊断一条 FFmpeg 参数或滤镜链是否正确**；
5. 以后可以**一键升级、切换版本、卸载、回滚**。

装好之后，你敲的 `ffmpeg` 才是真正的 FFmpeg。

> **Releases 里该下哪个文件？**
> [GitHub Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) 同时提供：
> - **裸二进制**（以 `v1.4.0-pre4` 为例：`one-more-ffmpeg-v1.4.0-pre4-windows-amd64.exe` / `linux-amd64` / `linux-arm64` / `darwin-arm64`；稳定版将版本号替换为 `v1.3.5`）：开箱即用，
> 且直接兼容 `one-more-ffmpeg update` 自更新（最推荐）；
> - **便携压缩包**（`.zip` / `.tar.gz`）：除可执行文件与 `LICENSE`、`README.md`、`THIRD_PARTY_NOTICES.md`、`config.example.toml` 外，
> 完整打包离线文档 `docs/`（`USAGE.md`、`HOWTO.md`、`CONFIGURATION.md`、`CHANGELOG.md`、`SERIES_CHANGELOG.md`）与 `man/one-more-ffmpeg.1`，
> 并附带 `SHA256SUMS.txt` 与 SPDX 2.3 SBOM（`*.spdx.json`）。

### 必须先懂的 5 个词

| 词 | 含义 |
|---|---|
| **data-root** | 所有下载/安装/记录的「家目录」。Linux / macOS：`~/.local/share/onemoreffmpeg`；Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`。 |
| **current** | 一个指向「当前启用版本」的链接。`ffmpeg` 命令最终就是指向 `current/bin/ffmpeg`。**没有 current，ffmpeg 就用不了。** |
| **PATH / shim** | 让终端能找到 `ffmpeg` 与 `one-more-ffmpeg` 的机制。Linux/macOS 在 `~/.local/bin` 放转发脚本（shim）并更新 `~/.profile`/`~/.bashrc`/`~/.zshrc`/`~/.zprofile`/fish 配置；Windows 改用户 PATH 并为带版本后缀的 exe 创建原生 NTFS 硬链接 `one-more-ffmpeg.exe`（非 NTFS 回退 `one-more-ffmpeg.cmd`，避免 PowerShell 经 `cmd.exe` 解析 `|` 等特殊字符）。**`install --apply` 与 `one-install` 默认会自动完成这一步（传 `--no-env` 可跳过），也可单独执行 `env set --apply`。** |
| **dry-run** | 常规写操作（`install`/`uninstall`/`env`/`journal rollback`/`provider add`/`update`）**默认只预览、不改动**，必须加 `--apply` 才真正执行；`upgrade`、一键命令 `one-install` / `one-uninstall` 与 `completion install|uninstall` 默认直接生效，传 `--dry-run` 预览。 |
| **journal** | 每次写操作的流水记录，出了问题可以 `journal rollback` 回滚。 |

> 一句话记住最省事用法：直接运行 **`omf one-install`**（`one-key-install-ffmpeg` 的别名，默认完成解析、下载、安装、建立 `current` 与多 Shell PATH/env 配置；支持 `--proxy` 与 `--github-mirror gh-proxy` 加速），
> 然后**开新终端**即可使用 `ffmpeg` 和 `one-more-ffmpeg`。
> 如需分步可控流程：**`resolve` → `download` → `install --apply`（自动建 `current` 并配好 PATH/env，加 `--no-env` 则手动 `env set --apply`）→ 开新终端 → `ffmpeg` 可用**。

---

## 2. 最短正确流程（Linux / macOS）

假设你已经从 [Releases](https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases) 下载了对应平台的裸二进制：`one-more-ffmpeg-v1.4.0-pre4-linux-amd64`、
`one-more-ffmpeg-v1.4.0-pre4-linux-arm64` 或 macOS 14+ Apple Silicon 的 `one-more-ffmpeg-v1.4.0-pre4-darwin-arm64`（稳定版将版本号替换为 `v1.3.5`）。下面用 `omf` 代指这个文件。

```bash
# 0) 赋予执行权限，改个短名字（可选）
chmod +x one-more-ffmpeg-v1.4.0-pre4-linux-amd64
alias omf=./one-more-ffmpeg-v1.4.0-pre4-linux-amd64

# 1) 确认能跑
omf version
# 期望：OneMoreFFmpeg 1.4.0-pre3 (...) linux/amd64 ...

# 推荐捷径（一键安装）：一条命令完成解析、下载、安装并写 bash/zsh/fish PATH/shim
omf one-install
# 如需走代理或优先使用 gh-proxy 加速：
# omf --proxy socks5://127.0.0.1:1080 one-install
# omf --github-mirror gh-proxy one-install
# 如需拉取实验性上游稳定版（与 daily 互斥）：
# omf one-install --track stable

# 或标准分步流程：解析默认内置来源（Linux 默认 official，macOS 默认 martin-riedl），自动匹配当前平台 target。
omf resolve --output-format json > release.json
omf download --release release.json
omf install --release release.json --apply
# 期望最后几行：
#   root: /home/you/.local/share/onemoreffmpeg/apps/official/...
#   current: symlink          <-- 看到 current 不是 missing 就对了
#   installation: inst-...
#   env: applied=true journal=journal-...
#   open a new shell to use ffmpeg and one-more-ffmpeg
# （若 install 时加了 --no-env，可再单独执行 omf env set --apply）

# 2) （可选但强烈推荐）一键安装当前 Shell 的动态 Tab 自动补全（支持 bash / zsh / fish / pwsh）
omf completion install

# 3) 关键：打开一个【新终端】（或执行 source ~/.profile / ~/.bashrc / ~/.zshrc）
#    当前这个终端不会立刻看到新 PATH 和补全！

# 4) 在新终端里验证
ffmpeg -version
# 期望：ffmpeg version ... （成功！）

# 5) 体检，应全绿
one-more-ffmpeg doctor
# healthy: true
```

> 实验性稳定版可通过 `--track stable`（或 `--release-line n9.1` 等）安装；
>
> `daily` 与 `stable` 轨道**严格互斥、不可共存**——已装对立轨道时 `one-install`/`install` 会在下载前报错 `OMF-E7001`，请改用 `omf upgrade --track stable`（或 `--track daily`）切换。

---

## 3. 最短正确流程（Windows）

下载 `one-more-ffmpeg-v1.4.0-pre4-windows-amd64.exe`（稳定版为 `v1.3.5`），在 PowerShell 里：

```powershell
# 改个短名字（可选）
Rename-Item .\one-more-ffmpeg-v1.4.0-pre4-windows-amd64.exe omf.exe

.\omf.exe version
# 推荐一键安装（自动下载、校验、建 current 并把 ffmpeg 与 one-more-ffmpeg 写入 HKCU 用户 PATH）：
.\omf.exe one-install
# 可选：一键为 PowerShell 5.1 / PowerShell 7 开启 Tab 动态补全（不支持 cmd）
.\omf.exe completion install

# 或分步执行：
# .\omf.exe resolve --output-format json | Out-File -Encoding utf8 release.json
# .\omf.exe download --release release.json
# .\omf.exe install --release release.json --apply

# 关键：【关掉当前 PowerShell，开一个新的】
ffmpeg -version                              # 新窗口里验证
one-more-ffmpeg doctor                       # healthy: true
```

> Windows 不需要 `source`，但**必须开新终端**才能看到新 PATH 与 Tab 补全。

---

## 4. 每个命令到底干了什么

| 命令 | 作用 | 会改东西吗 |
|---|---|---|
| `version` | 看版本与构建信息 | 否 |
| `resolve` / `download` | 解析官方或自定义来源版本元数据 / 按 release 下载并校验 SHA-256（幂等 GET/HEAD 自动退避重试） | `resolve` 否；`download` 直接写下载缓存 |
| `install --apply` | 从 release/artifact 校验+解压+建立 current，并默认配置多 Shell PATH/env（传 `--no-env` 或 `--no-current` 可跳过环境写入） | 是（默认 dry-run） |
| `upgrade` | 自动继承当前安装来源与变体升级 FFmpeg，先校验切换新版本再删旧版本（`--save-old` 保留旧版，`--check`/`--dry-run` 预览） | 是（默认 apply） |
| `env set --apply` | 单独接 PATH / 写 shim / 写多 Shell profile 与环境变量 | 是（默认 dry-run） |
| `completion install` / `update` / `detect` / `uninstall` | 自动检测并安装/刷新/卸载全命令树动态自动补全（支持 `bash`/`zsh`/`fish`/`pwsh`/`powershell`，拒绝 `cmd`；`update --apply` 也会自动刷新已安装的补全） | `install`/`update`/`uninstall` 是（默认 apply，支持 `--dry-run`）；`detect` 否 |
| `doctor` | 体检，看哪里没接好（`--strict` 在不健康时退出码 1） | 否 |
| `env status` | 看 current / PATH / 变量现状 | 否 |
| `detect` / `validate` | 扫描系统里**已有的**与受管目录下的 FFmpeg（自动去重 POSIX shim 与 junction） / 校验指定安装 | 否 |
| `uninstall --apply` | 把某版本移入 quarantine（支持 `--installation-id` 同时识别 `detect`/`install` ID、省略定位时自动匹配 `current` 或唯一安装、`--unset-env` 清理环境、`--purge` 彻底删除） | 是（默认 dry-run） |
| `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` | 一键安装 / 一键卸载（别名 `one-install`/`one-key-install`、`one-uninstall`/`one-key-uninstall`，组合 download+install+env，默认直接生效，加 `--dry-run` 预览；一键卸载支持 `--purge`） | 是（默认 apply） |
| `journal list` / `journal rollback --apply` | 看流水 / 回滚（支持 `install`、未 `--purge` 的 `uninstall`、`env-set`、`env-unset`） | rollback 是 |
| `provider list` / `provider add --apply` | 看 / 添加自定义 provider（直链模式或目录模式） | add 是（默认 dry-run） |
| `capabilities` / `capabilities <kind>` / `options` / `common-args` / `topic` | 检查 FFmpeg 19 项能力（含 `formats`）、常用参数（单参数、`[-a|-b]` 与 `[-a,-b]` 多参数，含 `-s`/`-i` 等隐藏参数内置兜底）与组件/格式选项（完整可读标志、`pix-fmts`/`sample-fmts`/`layouts` 默认输出解释表格且 `--raw` 输出原生表、枚举可选值与带锚点官方文档链接，默认走缓存） | 否（只读，写缓存文件） |
| `capabilities inspect` | 解析一整段复合 FFmpeg 参数与滤镜链（如 `-vf yadif,crop=640:480,fps=15:round=down -c:v libx264 -f mp4`），自动校验滤镜选项并在写错参数时反查正确所属滤镜给出修正建议 | 否（只读，写缓存文件） |
| `capabilities batch` | 并发批量查询多个能力（列表、主题、常用参数、复合表达式、全量），自动去重并按顺序返回结果（支持 `--fail-fast`） | 否（只读，写缓存文件） |
| `capabilities check-args` | 并发校验一条或多条完整/部分 FFmpeg 命令（静态能力分析 + 默认安全短链实测，`--static-only` 跳过实测），指出错误并给出修正命令（别名 `check`，支持位置参数与可重复 `--cmd`/`--concurrency`） | 否（只读，写缓存文件） |
| `hardware` | 探测本机 CPU/SIMD、平台基线（`x86-64-v*`/`glibc`/Windows build/macOS 版本）、内存、核显/独显（Windows 经 WDDM `D3DKMT` 识别过滤 IDDCX 间接显示并按物理 PCI BDF / LUID 去重，自动过滤虚拟 GPU 且输出 `confidence`/`evidence`）与 NVML/CUDA/VAAPI/Vulkan/VideoToolbox 运行库，自动推导候选加速后端（支持 `--include-virtual`/`--no-runtime-probe`） | 否 |
| `preflight` | 10 帧高噪 YUY2 视频 / 0.4s 高音音频短链实测与可选 `--input` 本地/认证 SMB2-3（含 Windows UNC 与网络质量门禁、1 帧解码体检、分级内容指纹缓存）预检；支持 `--status`/`--tag` 过滤、`verified` 真支持标识、`verification_stage`、`verify_stages` 追踪、音频封面图、多格式软/硬字幕、可选 `--verify-play` 与即时清理 | 否（只读，写缓存文件） |
| `update` / `update --apply` / `update --recover` | 检查新版（严格只读，支持 `--prerelease` / `--channel stable|prerelease`，附更新日志与 Release 链接） / 自更新本程序 / 崩溃恢复 | apply/recover 是（默认 dry-run） |

> **按需查看可复现系统探测与 FFmpeg 指令**：默认不展示底层 `ffmpeg`/`ffprobe`/`ffplay` 及系统探测日志以保持终端清爽；
>
> 如需查看并手动复现 `capabilities`、`hardware`、`preflight` 实际执行的全部系统探测与 `ffmpeg`/`ffprobe`/`ffplay` 指令（含工具名、阶段、退出码与耗时），
> 传入 `--log-level info` 或 `--log-level debug`（日志走 stderr，JSON 模式下可选字段 `command_line` 始终可用）。

---

## 5. 常用能力查询、命令诊断与批量查询

装好 FFmpeg 之后，你可以直接用 `one-more-ffmpeg capabilities` 查编解码器、滤镜、参数含义，甚至直接检查一整段 FFmpeg 命令写得对不对：

```bash
# 1) 总览与单列表查询
one-more-ffmpeg capabilities                                # 19 项能力摘要
one-more-ffmpeg capabilities formats --match mp4            # 查看 mp4 封装/解封装支持
one-more-ffmpeg capabilities encoders --match h264          # 查看所有 H.264 编码器（含硬件编码器）
one-more-ffmpeg capabilities pix-fmts                       # 默认直接输出解释后的完整像素格式表
one-more-ffmpeg capabilities pix-fmts --raw                 # 加 --raw 看 FFmpeg 原始表

# 2) 查具体参数或组件选项（附带官方文档锚点链接；多参数同时支持 `|` 与 `,` 分隔）
one-more-ffmpeg capabilities common-args -crf               # 查单个参数（必须带前导 '-'）
one-more-ffmpeg capabilities common-args -s                 # 支持 -s/-i/-aq/-vsync 等隐藏 CLI 参数内置兜底
one-more-ffmpeg capabilities common-args "[-bufsize|-crf]"  # 一次对比多个参数（也支持 "[-bufsize,-crf]"）
one-more-ffmpeg capabilities topic encoder=libx264          # 查 libx264 全部专属选项与枚举值
one-more-ffmpeg capabilities topic format=mp4               # 自动合并查 mp4 的 muxer + demuxer 选项

# 3) 诊断复合 FFmpeg 参数与滤镜链（inspect）
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,fps=15:round=down -c:v libx264 -f mp4 -pix_fmt yuv420p
# 如果不小心把 fps 的参数写到了 crop 里，会自动标错并反查给出修正写法：
one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480:round=down

# 4) 一次并发批量查多个能力（batch）
one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,decoder=wmv3 "inspect:-vf yadif,crop=640:480"
```

---

## 6. 开启 5-Shell 动态自动补全（Tab 补全）

支持的 Shell：**`bash`、`zsh`、`fish`、`pwsh`（PowerShell 7+）、`powershell`（Windows PowerShell 5.1）**。不支持 `cmd`。

```bash
one-more-ffmpeg completion detect     # 先看看自动识别到了哪个 Shell 与配置文件
one-more-ffmpeg completion install    # 一键写入幂等补全钩子（加 --dry-run 可先预览）
one-more-ffmpeg completion update     # 刷新全部已安装补全的 Shell 配置文件（别名 refresh）
one-more-ffmpeg completion uninstall  # 不想要时一键干净移除
```

- 补全脚本是**动态的**：按 Tab 时直接向当前 `one-more-ffmpeg` 请求候选项，以后升级新版本不会过时；
- 既能补全全部子命令与标志（如 `capabilities inspect`、`update --prerelease`），也能补全参数值（如 `--track`、`--channel`、`--variant`、`--provider`、`--only`、`--help-topic`、以及本机受管的 `--installation-id`）；
- 安装或刷新补全后，**重新打开终端**即可按 Tab 体验。

---

## 7. 为什么装完了 `ffmpeg` 还是找不到？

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
omf resolve --output-format json > release.json && omf download --release release.json && omf install --release release.json --apply  # 重新装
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

## 8. 常见错误码速查

| 报错 / 警告 | 含义 | 怎么办 |
|---|---|---|
| `OMF-E3001: provider id is not registered` | 自定义 provider 未登记 | 默认用 official（无需登记）；若用自定义，先 `provider add --id ... --url ... --sha256 ... --apply`。 |
| `OMF-E7001` | 参数组合非法（variant 不支持、标志互斥、`daily`/`stable` 对立轨道冲突、`martin-riedl` Linux 缺 `--allow-nonfree`、或 `completion` 在 `cmd` 运行） | 切换轨道请用 `upgrade --track <daily\|stable>`；Linux 用 `martin-riedl` 加 `--allow-nonfree`；补全改用 PowerShell/bash/zsh/fish。 |
| `OMF-E3003` | `install` / `one-install` / `upgrade` 指定的 `--target` 或内置 provider 不匹配当前宿主机平台 | 安装类命令必须匹配当前宿主机 OS/架构；如需跨平台拉取离线归档，请改用 `resolve` / `download`。 |
| `OMF-E2005` | `topic` / `--help-topic` 不在合法主题列表中 | 使用如 `formats`、`format=mp4`、`encoder=libx264`、`filter=scale`、`common-args=-crf`。 |
| `OMF-W1002` | `inspect` 检测到滤镜不支持的参数，或 help topic 未命中 | 查看终端里的 `hint` 提示（例如把 `crop=640:480:round=down` 改为 `crop=640:480,fps=15:round=down`）。 |
| `OMF-E3007` | 当前平台不在受支持的 4 个自更新平台内，或上游 Release 资产解析失败 | `update` 支持 `windows/amd64`、`linux/amd64`、`linux/arm64`、`darwin/arm64`；若网络受限可搭配 `--proxy` 或 `--github-mirror`。 |
| `OMF-E6003: system scope requires elevation` | 用了 `--system` 但未提权 | 普通用户别用 `--system`；确需全局安装请用 sudo/管理员运行。`--authorize-system` 只能用于 dry-run 预览，不能替代提权。 |
| `OMF-E6009: data root is locked` | 另一个 install/env 正在跑 | 等它结束再试。 |
| `doctor healthy=false` | 有检查项没过 | 看具体哪行 false，对照 §7。 |

### provider 怎么选

默认在 Windows / Linux 使用内置 **official** provider（FFmpeg-Builds 官方构建），
在 macOS 14+ Apple Silicon 使用内置 **martin-riedl** provider（GPLv3 静态构建；Linux 亦可选 `--provider martin-riedl --allow-nonfree`），无需注册：

```bash
omf resolve --output-format json > release.json                      # 默认 daily 快照
omf resolve --track stable --output-format json > release-stable.json # 实验性：上游最新稳定版（与 daily 互斥；已装对立轨道时需用 upgrade --track 切换或先 one-uninstall）
omf resolve --target linuxarm64 --output-format json > release.json  # 明确平台（win64/linux64/linuxarm64/macos-arm64）
omf download --release release.json
omf install --release release.json --apply
```

- `daily` 与 `stable` 轨道严格互斥：若已安装对立轨道，`install`/`one-install` 会在下载前直接报错 `OMF-E7001`，请改用 `omf upgrade --track stable`（或 `--track daily`）切换，或先 `omf one-uninstall`；
- `install`/`one-install`/`upgrade` 严格要求 `--target` 与内置 provider 匹配当前宿主机平台（否则在下载前返回 `OMF-E3003`）；

  跨平台下载离线归档请使用 `resolve` + `download`；
- 系统要求请查看上游 README / 页面（resolve 的 warning 会给出链接）。

也可以用你自己的 URL（支持 http/https，适合自建服务器）：

```bash
omf provider add --id my-ffmpeg --url https://example.invalid/ffmpeg.zip --sha256 <64位SHA256> --apply
omf resolve --provider my-ffmpeg --output-format json > release.json
omf download --release release.json
omf install --release release.json --apply
```

---

## 9. 切换 / 升级 / 卸载 / 回滚

```bash
# 升级 FFmpeg（推荐）：自动继承当前来源与变体，先切新再删旧
omf upgrade --check                        # 仅检查是否有新版 FFmpeg
omf upgrade                                # 自更新 FFmpeg 并删除旧版本
omf upgrade --save-old                     # 自更新 FFmpeg 并保留旧版本
omf upgrade --track stable                 # 从 daily 切换到上游稳定版（自动清理旧 daily，跨轨道不可 --save-old）
omf upgrade --track daily                  # 从 stable 切换回每日构建版

# 或手动分步装新版本（也会自动把 current 切过去）
omf resolve --output-format json > release.json && omf download --release release.json && omf install --release release.json --apply

# 卸载当前或指定版本（默认移入 quarantine，可恢复；加 --purge 彻底删除）
omf uninstall --apply                                       # 自动定位 active current 或唯一托管安装
omf uninstall --current --unset-env --apply                 # 卸载并同时清理托管环境变量与 shim
omf uninstall --installation-id inst-... --apply            # 按 detect 或 install 输出的 ID 精准卸载（支持 Tab 补全）
omf uninstall --installation-id inst-... --purge --apply    # 彻底删除，不进 quarantine
omf one-key-uninstall-ffmpeg                                # 一键卸载（别名 one-uninstall，等价于 unset-env + uninstall --apply）

# 看历史事务
omf journal list

# 回滚某次操作（install/uninstall/env 都行）
omf journal rollback --journal <id> --apply

# 环境接错了想重来
omf env unset --apply
omf env set --apply
```

---

## 10. 彻底搞乱了的「自救」流程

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

> 实在不行可以删除 data-root 重来，
> 但**先执行 `env unset --apply`**（如装过补全也先 `completion uninstall`）：Linux/macOS 的 `env set --apply` 写过 `~/.local/bin` shim 以及 `~/.profile`、`~/.bashrc`、`~/.zshrc`、`~/.zprofile`、`~/.config/fish/conf.d/onemoreffmpeg.fish` 托管块，
> Windows 写过 HKCU 用户 `PATH` 与受管 `one-more-ffmpeg.exe` 硬链接（或旧版 `.cmd`），仅删目录会留下失效条目。清空 data-root 本身：
> Linux / macOS `rm -rf ~/.local/share/onemoreffmpeg`，Windows 删除 `%LOCALAPPDATA%\OneMoreFFmpeg`，然后从 §2 重新走一遍。

---

## 11. 更新 OneMoreFFmpeg 自己

工具能**自己更新自己**（只更新 CLI 程序，不影响已安装的 FFmpeg）：

```bash
omf update                       # 只检查有没有正式新版，不改动（默认 dry-run，附更新日志与 Releases 链接）
omf update --prerelease          # 同时检查预览版（Prerelease）与正式版（或 --channel prerelease）
omf update --apply               # 下载新版、校验 SHA-256、原子替换当前程序
omf update --prerelease --apply  # 升级到最新预览版或正式版（已是预览版时默认自动跟踪）
omf update --recover             # 崩溃中断后的恢复与遗留 .old 清理
omf update --output-format json                # 机器可读输出；外部程序据此决定是否提示用户（含 channel / prerelease / changelog_url / release_url）
```

- 替换程序时若失败会自动回滚到旧版，不会把工具弄坏；
- Windows 上正在运行的程序不能直接删除，新版本会先原子就位；

  遗留的 `.old` 备份会在下次运行 `update --apply` 或 `update --recover` 时自动清理（默认 `update` 保持严格只读），且不会干扰进度条显示；
- `omf update --apply` 升级完成后会自动刷新所有已安装托管块的 Shell 补全配置并给出当前 Shell 的 reload 命令（传 `--no-completion-refresh` 可跳过）；

  也可随时手动运行 `omf completion update`。

> 下载 FFmpeg 或 CLI 更新包时，如果终端是交互式的会使用 `vbauerster/mpb/v8` 渲染动画进度条（含百分比、速率与 ETA）；
>
> 在 CI、结构化输出（`--output-format json|ndjson|cbor|cbor-seq`）、`--quiet` 或输出被重定向（pipe）时改为纯文本阶段日志或不输出，stdout 始终只有 JSON。

---

## 12. v1.4 新特性速览：结构化输出 v2、实验性过滤与分页

从 `v1.4.0-pre4` 起，历史 `--json`（v1 契约）与 `--lae-compat` 已正式移除，全面使用面向脚本与 Agent 的 **v2 输出管线**（`--output-format`、`--detail`、`--where`、`--limit`、`--cursor`、`--output`）。
其中 **`--where` 当前为 `[EXPERIMENTAL]` 实验性功能**，支持在 `--output-format json|ndjson` 下搭配全部三档 `--detail compact|standard|full`（默认 `compact`），对任意 v2 命令的实际输出 JSON/NDJSON 动态过滤（含嵌套子字段与真值表达式；人类 `text` 模式请用 `--match` / `--flags` / `--status`），完整语法见 [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)：

```bash
# 1) 按精简/标准/完整三档输出 v2 JSON（剥离冗余内层 data.schema）
omf version --output-format json --detail compact
omf provider list --output-format json --detail standard

# 2) 用 [EXPERIMENTAL] --where 过滤编码器、preflight 子字段并分页
omf capabilities encoders --output-format json --detail standard --where "media_type == 'video'" --limit 10
omf preflight --codecs h263p+libmp3lame --format avi --output-format json --detail full --where "verify_commands"

# 3) 流式 NDJSON 输出（每行一个 meta/item/end 帧）或二进制 CBOR 原子写入文件
omf capabilities encoders --output-format ndjson --detail compact --limit 5
omf hardware --output-format cbor --detail full --output ./hardware.cbor
```

> 提示：向交互式终端直接打印二进制 `cbor` / `cbor-seq` 会被自动拦截，请通过管道或 `--output <文件>` 导出。
> 如需在终端配合 `jq` 或 `ripgrep`（`rg`）进一步筛选 JSON/NDJSON，请自行手动安装并加入环境变量 `PATH`。

---

## 13. 下一步

- 内置完整教程：`omf --usage`（或 `omf --in-detail-usage`）；查看单个一级命令用法：`omf capabilities --usage`、`omf --help one-install`
- 完整使用手册：[`USAGE.md`](USAGE.md)
- 迁移与回滚指南（含 `v1.3 → v1.4` 升级必读）：[`MIGRATION.md`](MIGRATION.md)
- `[EXPERIMENTAL]` `--where`（`expr-lang`）全命令动态过滤语法与排错：[`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)
- 能力探测、`inspect` 与 `batch`：[`CAPABILITIES.md`](../reference/CAPABILITIES.md)
- 系统要求与权限模型：[`SYSTEM_REQUIREMENTS.md`](../reference/SYSTEM_REQUIREMENTS.md)
- 全部错误码：[`ERROR_CODES.md`](../reference/ERROR_CODES.md)
- 命令契约：[`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md)

记住最短用法就不会迷路：**`one-install` → `completion install`（可选）→ 开新终端 → `ffmpeg`**（或分步 `resolve` → `download` → `install --apply` → 开新终端）。
