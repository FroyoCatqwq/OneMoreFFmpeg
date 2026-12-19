# OneMoreFFmpeg 踩坑实录、修复笔记与版本吐槽录（v1.2.0 ~ 持续更新）

> **定位**：这不是冷冰冰的正式 Changelog，而是 OneMoreFFmpeg 从 **`v1.2.0`** 一路打怪升级至今的**真实工程血泪史 + 根因修复复盘 + 忍无可忍的开发者吐槽**。
> **约定**：以后每升级一个版本，就在本文末尾（或对应版本节）**记一次坑、写一次解法、痛快骂一次**——既留给未来的自己防复发，也让后来者知道那些看似“多余”的防御代码背后究竟死过多少脑细胞。
> **安全红线**：本文只骂技术、协议、OS、上游工具链和以前的自己，绝不记录任何私钥、密码、内网 IP 或个人隐私路径。

---

## 目录

- [v1.2.0 — 架构大拆解与 Go 1.27 现代化](#v120--架构大拆解与-go-127-现代化)
- [v1.2.1 — 默认值漏填与一键命令初登场](#v121--默认值漏填与一键命令初登场)
- [v1.2.2 — 全仓审计血洗现场：注册表、NTFS Junction 与 `.tar.xz`](#v122--全仓审计血洗现场注册表ntfs-junction-与-tarxz)
- [v1.2.3 ~ v1.2.4 — 256 MiB 字典背刺、`D d kmsgrab` 与多 Shell 折磨](#v123--v124--256-mib-字典背刺d-d-kmsgrab-与多-shell-折磨)
- [v1.2.5 ~ v1.2.8 — Windows 沙盒鬼故事与 FFmpeg 表格考古学](#v125--v128--windows-沙盒鬼故事与-ffmpeg-表格考古学)
- [v1.2.9 ~ v1.2.12 — 5 种 Shell 补全血泪史与双 ID 精神分裂](#v129--v1212--5-种-shell-补全血泪史与双-id-精神分裂)
- [v1.2.13 ~ v1.2.14 — `-buildconf` 引号坑、滤镜幻觉与 CI 日常背刺](#v1213--v1214---buildconf-引号坑滤镜幻觉与-ci-日常背刺)
- [v1.3.0-pre1 ~ pre4 — 零 CGO 硬件探针、推翻重做与上古编码器大赏](#v130-pre1--pre4--零-cgo-硬件探针推翻重做与上古编码器大赏)
- [v1.3.0-pre5 ~ pre7 — `rm` 封装器世纪骗局、`ghw` 刷屏与 `lavapipe` 甩锅](#v130-pre5--pre7--rm-封装器世纪骗局ghw-刷屏与-lavapipe-甩锅)
- [v1.3.0-pre8 ~ pre11 & v1.3.0 正式版 — 吞 `--usage`、10-bit AVS2、`quic-go` 骂街与断管炼狱](#v130-pre8--pre11--v130-正式版--吞---usage10-bit-avs2quic-go-骂街与断管炼狱)
- [v1.3.1 — FFmpeg 藏起 `-s`、Martin Riedl 404 捉迷藏与 macOS `poll(2)` 终极坑王](#v131--ffmpeg-藏起--smartin-riedl-404-捉迷藏与-macos-poll2-终极坑王)
- [v1.3.2 — 轨道互斥没拦截，RHEL 8 竟能拉 macOS 包](#v132--轨道互斥没拦截rhel-8-竟能拉-macos-包)
- [v1.3.3 — 虚拟显示器冒充第二张 RTX 4060 与 PowerShell `.cmd` 垫片管道符惨案](#v133--虚拟显示器冒充第二张-rtx-4060-与-powershell-cmd-垫片管道符惨案)
- [v1.3.4 — 安全审计收口：防篡改回滚、非 NTFS 显式告警与 Go 值拷贝暗坑](#v134--安全审计收口防篡改回滚非-ntfs-显式告警与-go-值拷贝暗坑)
- [v1.3.5 — 为 v1.4 铺路：依赖全量升级、大文件拆分与统一接口收敛](#v135--为-v14-铺路依赖全量升级大文件拆分与统一接口收敛)
- [v1.4.0-pre1 ~ pre2 — 契约 v2 全面落地、单体 E2E 拆分与 JSON Schema 现场抓虫](#v140-pre1--pre2--契约-v2-全面落地单体-e2e-拆分与-json-schema-现场抓虫)
- [v1.4.0-pre3 — 人类视图惨遭绕过、`compact` 先裁后滤与 `expr` 静默吃掉未知字段](#v140-pre3--人类视图惨遭绕过compact-先裁后滤与-expr-静默吃掉未知字段)
- [v1.4.0-pre4 — `PipeSafeWriter` 吞掉 TTY 检测导致 CBOR 刷屏、`preflight --format` 空结果与 `--where` 边界收口](#v140-pre4--pipesafewriter-吞掉-tty-检测导致-cbor-刷屏preflight---format-空结果与---where-边界收口)
- [v1.4.0-pre5 — `encoders == ['libx264']` 数组误区、中文 `--where` 语法手册与全仓文档扫雷](#v140-pre5--encoders--libx264-数组误区中文---where-语法手册与全仓文档扫雷)
- [后续版本追加模板](#后续版本追加模板)

---

## v1.2.0 — 架构大拆解与 Go 1.27 现代化

### 遇到的艰难与问题
1. **循环依赖与锁失控**：早期包边界粘在一起，`platform -> model`、`contracts -> capabilities`、`download/selfupdate -> output` 反向互引，写路径各自加锁容易死锁或竞态。
2. **解压路径穿越与重定向策略漏洞**：纯手写解压路径检查总怕漏掉符号链接逃逸；HTTP 重定向策略的检查顺序若放在回调之后，可能已被绕过降级到不安全目标。
3. **Windows 8.3 短路径 + `GOCOVERDIR` 污染**：Windows 临时目录动辄出现 `RUNNER~1` 这种上古 8.3 短路径导致路径断言翻车；

   `testscript` 并行跑时共享 `GOCOVERDIR` 互相踩覆盖率文件。

### 怎么修的
- 强行把全仓重组成 `internal/{core,infra,app,feature,cli,testutil}` 六层，让 `internal/app` 成为生产路径唯一的 `lock.DataRoot` 持有者。
- 解压沙箱直接上 Go `os.OpenRoot` / `*os.Root`，由内核级句柄约束根目录，彻底封死目录穿越；`netpolicy` 改成重定向前预检 + 回调后二次校验。
- `script_test.go` 按子测试工作目录隔离 `GOCOVERDIR`，Windows 路径测试统一先 `EvalSymlinks`/规范化长路径。

### 想骂 / 看啥不爽
- **都 2026 年了，Windows 的 8.3 短文件名（`PUBLIC~1`、`RUNNER~1`）为什么还没进博物馆？！** 明明是同一个目录，一个 API 给你返回长路径，另一个 API 给你吐短路径，字符串一比对全红。
- Go 标准库 `http.Client.CheckRedirect` 默认行为过于“热情”，不把每一跳重定向都按严苛策略拦一遍，分分钟给你从 HTTPS 跳进 HTTP 或内网地址。

---

## v1.2.1 — 默认值漏填与一键命令初登场

### 遇到的艰难与问题
- 刚重构完就出洋相：用户直接敲 `one-more-ffmpeg resolve`，`official.Request.Normalize()` 忘了在 `Target` 为空时按宿主 OS/Arch 填默认值，当场报错 `OMF-E3003`。
- 同时 `--allow-nonfree` 与 `OMF-W1006` 在 `official.Resolver.Resolve()` 里没透传干净。

### 怎么修的
- `Normalize()` 按 `runtime.GOOS`/`runtime.GOARCH` 自动补齐默认目标，补齐 `--allow-nonfree` 校验透传，并顺手落地实验性 `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg` 与回归测试。

### 想骂 / 看啥不爽
- **永远别信“这个默认值我肯定写过了”的错觉。** 写代码时脑子里补全了默认路径，真敲一行最朴素的裸命令立刻原地翻车。

---

## v1.2.2 — 全仓审计血洗现场：注册表、NTFS Junction 与 `.tar.xz`

### 遇到的艰难与问题
这一版做了一次全仓地毯式安全与可靠性审计，抓出来一串能把人吓出一身冷汗的定时炸弹：
1. **Windows 注册表 `REG_EXPAND_SZ` 变 `REG_SZ` 惨案**：`registryEnvStore.Set` 只拿了 `SET_VALUE` 权限打开注册表键，读不到原有类型，
   直接按 `REG_SZ` 写回 `PATH`——如果用户 `PATH` 里有 `%USERPROFILE%`、`%SystemRoot%`，一写完直接全部失效！
2. **NTFS Junction 字节偏移差 2 字节**：手拼 Win32 `REPARSE_DATA_BUFFER` 时 `PrintNameOffset` 差了 2 字节，加上扩展路径前缀与 Go 1.23+ 对 Junction 的新判定行为，链接解析差点全挂。
3. **`.tar.xz` 双后缀被 `filepath.Ext` 一刀劈断**：`install.Run` 给私有归档命名时只用了 `filepath.Ext()`，碰到 `ffmpeg.tar.xz` 只拿到 `.xz`，解压器直接认不出这是 tar 包。
4. **`env/shell.go` 托管 shim 命令注入绕过**：旧版 `validManagedShimBody` 校验不够严，存在伪造托管脚本绕过校验的风险。
5. **自更新崩溃恢复与 `mpb/v8` 抢终端**：Windows 下替换运行中 `.exe` 必须先改名 `.old`，但崩在半路可能覆盖恢复记录，且进度条没做好终态互斥会乱刷。

### 怎么修的
- 注册表操作必须先 `QUERY_VALUE | SET_VALUE` 读出原值类型并原样保留 `REG_EXPAND_SZ`。
- 修正 `PrintNameOffset` 偏移并统一经 `platform.ResolveLink` 识别 NTFS Junction。
- 归档扩展名识别改为显式匹配 `.tar.xz`/`.tar.gz`/`.tar.zst`/`.zip` 复合后缀，彻底隔离 `extract` 与 `stage` 目录，移除重复回滚块避免把刚恢复的旧版又删了。
- `journal.Write` 全部改走 `fsatomic` 原子写；`selfupdate` 上写前日志（`backup_created`）与 `.update.lock`；`mpb/v8` 补齐终态锁与 `sync.Once` 收尾。

### 想骂 / 看啥不爽
- **Win32 API 建个目录联接（Junction）居然要开发者自己按字节数手动拼 `REPARSE_DATA_BUFFER` 结构体！** 差 2 个字节还不给你报参数错，直接默默造个半残废对象出来坑你。
- **Go 的 `filepath.Ext` 永远只认最后一个点**，全世界 Linux 归档全都是 `.tar.xz` / `.tar.gz` / `.tar.zst`，一不小心顺手用了 `filepath.Ext` 就直接进沟里。
- 吐槽归吐槽，这轮全仓审计真是救了大命——不然 `REG_EXPAND_SZ` 那个坑放出去能把用户 Windows 环境变量炸穿。

---

## v1.2.3 ~ v1.2.4 — 256 MiB 字典背刺、`D d kmsgrab` 与多 Shell 折磨

### 遇到的艰难与问题
1. **Linux `.tar.xz` 莫名报 `OMF-E5001: archive is corrupt`**：文件明明 SHA-256 校验 100% 通过、系统 `tar` 也能解，
   偏偏纯 Go 解压一跑就报错“归档损坏”！深挖才发现上游 `FFmpeg-Builds` 压 `.tar.xz` 时开了 **256 MiB LZMA2 字典**，
   而 `ulikunitz/xz` 默认内存上限锁死在 **128 MiB**！
2. **`ffmpeg -demuxers` 里的毒瘤行 `D d kmsgrab`**：大多数解封装器标志是连续字符（如 `D `、`DE`），唯独设备类解封装器写成了 `D d kmsgrab`——
   `D` 和 `d` 中间插了个空格！普通 `strings.Fields` 解析直接把 demuxer 名字认成了 `"d"`，说明认成了 `"kmsgrab ..."`。
3. **Linux 受管 shim 被 `detect` 当成两份 FFmpeg**：`~/.local/bin/ffmpeg`（受管 POSIX shim）指向 `<data-root>/current/bin/ffmpeg`，结果 `detect` 扫出两份互不认识的 FFmpeg。
4. **帮助 topic 跑全量探测**：`capabilities --help-topic encoder=libx264` 居然把 18 项全量能力全跑了一遍才吐结果。

### 怎么修的
- `ulikunitz/xz` 显式把 `ReaderConfig.DictCap` 拉到 **512 MiB**，立刻丝滑解压上游 256 MiB 字典归档。
- 专门为 `demuxers`/`formats` 解析器按固定前缀列宽识别 `D`/`E`/`d` 标志位，不再无脑按空白劈开。
- `detect` 增加受管 shim 指向识别与 `ResolveLink` 去重；`--help-topic` 短路只执行单条 `ffmpeg -h <topic>`。
- 一口气温柔收编了 `bash`/`zsh`/`fish`/`cmd`/`PowerShell 5`/`PowerShell 7` 环境变量集成，加上 HTTP/SOCKS5 代理与 `gh-proxy` 自动回退。

### 想骂 / 看啥不爽
- **FFmpeg 的 CLI 文本输出完全不是写给程序解析的！** 谁家好人在固定标志列里放 `D d` 中间塞一个空格啊？！就为了区分“Demuxing”和“Is a device”吗？这要是没碰上 `kmsgrab`，谁写正则能想到标志位自己还会劈叉！
- **`ulikunitz/xz` 遇到超过 `DictCap` 的合法 `.xz` 文件，外层报错被包装成“archive is corrupt”**，差点让人以为是下载丢包或者镜像投毒，白白绕了一大圈。

---

## v1.2.5 ~ v1.2.8 — Windows 沙盒鬼故事与 FFmpeg 表格考古学

### 遇到的艰难与问题
1. **Windows 受限沙盒 `ERROR_UNTRUSTED_MOUNT_POINT` 灵异事件**：在受限令牌沙盒里，
   `createJunction` 调用 Win32 `FSCTL_SET_REPARSE_POINT` **返回成功（nil）**，但紧接着一执行 `os.Stat` 遍历这个刚刚建好的 Junction，
   NTFS 反手甩你一脸 `ERROR_UNTRUSTED_MOUNT_POINT`！导致 `platform` 和 `doctor` 在沙盒下全红。
2. **受管目录 3 级路径漏扫 + `NO_PROXY` 端口误杀 + 30 秒整包下载超时**：
   - `detect` 的 `managedDirs()` 只扫 2 级目录，漏掉了真正的 3 级目录 `apps/<provider>/<tag>/<short-sha>/bin`；
   - `NO_PROXY` 里写了 `example.com:8443`，结果连没写端口（默认 443）的 `https://example.com` 都被误判跳过代理；
   - `update --apply` 复用了 30 秒整包超时，网速一慢大二进制直接腰斩。
3. **FFmpeg `-h` 缩进枚举值与无 `-` 滤镜 AVOptions**：FFmpeg 帮助里的 `<int>` 枚举和 `<flags>` 位掩码全靠缩进排版，普通 CLI 选项前面有 `-`，滤镜 AVOptions（比如 `filter=scale`）前面又没有 `-`。
4. **`--raw` 原生表与过滤条件打架**：给 `pix-fmts`/`sample-fmts`/`layouts` 同时传 `--raw` 和 `--match`/`--flags` 时，直接把过滤条件无视了，甩出一整张全量表。

### 怎么修的
- `createJunction` 关闭句柄后**立即 `os.Stat` 自检遍历**，一旦遇到 `ERROR_UNTRUSTED_MOUNT_POINT` 当场清理该残废 Junction，优雅回退至 `os.Symlink` 或 `current.pointer`。
- 修正 3 级受管目录扫描、`NO_PROXY` 默认端口推导，下载客户端把总超时改为仅连接阶段超时。
- 重写 `parseHelpTopic` 支持缩进枚举 `values[]` 与无 `-` 滤镜选项；

  新增 `native_table.go` 让默认人类模式直接渲染解释后的对齐表格，`--raw` 保留原生表且与 `--match`/`--flags` 及缓存完全兼容。

### 想骂 / 看啥不爽
- **Windows NTFS 这个设计堪称年度逆天行为**——“我允许你成功创建这个 Junction，但我禁止任何人（包括你自己）走进这个 Junction，而且创建的时候我偏不报错”。好家伙，建了个纯欣赏用的赛博盆景是吧？
- **FFmpeg 的 `-h` 帮助输出纯属考古现场**：同一个工具里，一会儿带 `-`，一会儿不带 `-`，枚举值全靠数前面几个空格，官方连个 `--json` 输出都不肯给，全靠下游写解析器硬啃。

---

## v1.2.9 ~ v1.2.12 — 5 种 Shell 补全血泪史与双 ID 精神分裂

### 遇到的艰难与问题
1. **5 种 Shell 补全各怀鬼胎**：
   - `urfave/cli/v3` 自带的 PowerShell 补全模板居然不支持 `$commandAst` 子命令补全；
   - Bash 遇到命令名 `one-more-ffmpeg` 里的连字符 `-` 直接把函数名干成语法错误；
   - PowerShell 5.1（`powershell`）和 PowerShell 7+（`pwsh`）的 `$PROFILE` 路径和行为还不完全一样；
   - `capabilities common-args -c:v` 带前导 `-` 和冒号 `:`，标准 flag 解析器一看 `-c:v` 就当成 CLI 自己的未知 flag 直接报错拦截！
2. **`detect` ID 和 `install.json` ID 精神分裂**：
   - `detect` 用路径+二进制哈希算出来一个 `inst-xxx`，`install.json` 里又存着安装时生成的另一个 `inst-yyy`。
   - 用户老老实实复制 `detect` 里的 ID 交给 `uninstall --installation-id`，结果程序一脸无辜地回 `OMF-E1002: not found`！
3. **卸载旧版本误伤现役 `current` 环境**：卸载一个早已不是 `current` 的历史版本时，`uninstall --unset-env` 差点把用户正在用的 PATH/shim 一锅端了。

### 怎么修的
- 重写 5-Shell 动态补全模板（并明文拒绝 `cmd.exe` 等非支持 Shell，直接返回 `OMF-E7005`），为 `common-args` 做前置参数改写允许直接传 `-c:v` / `[-bufsize|-crf]` 免敲 `--`。
- 新增 `internal/app/managed.go` 与 `detect.InstallationIDFor`，让 `uninstall`/`validate`/`capabilities` 同时认双 ID；

  如果传入的是受管目录外的系统 FFmpeg，明确报 `OMF-E6007` 拒绝乱删。
- 卸载非 `current` 版本且另一 `current` 仍健康时自动跳过环境清理；同时落地 `upgrade`（支持默认删旧与 `--save-old`）和 `--purge`。

### 想骂 / 看啥不爽
- **Shell 生态的碎片化真的让人头皮发麻**：
  - `bash`、`zsh`、`fish`、`pwsh`、`powershell` 五个大哥五套补全协议，同一个空格后的空词在不同 Shell 里的传参方式都能不一样；
  - 至于 `cmd.exe`，上古遗迹，坚决不伺候！
- **双 ID 那个坑纯属自己挖的**：两个模块各自算了一套长得一模一样都是 `inst-<16位hex>` 的 ID，用户肉眼根本分不清谁是谁，以后凡是面向用户的 ID 一定要统一入口识别。

---

## v1.2.13 ~ v1.2.14 — `-buildconf` 引号坑、滤镜幻觉与 CI 日常背刺

### 遇到的艰难与问题
1. **`-hide_banner` 的唯一例外与 `-buildconf` 空格分词翻车**：
   - 全仓统一给 FFmpeg 加上 `-hide_banner` 清静输出，唯独 `-buildconf` 一加 `-hide_banner` 就啥也不输出（或者丢掉横幅里的配置块）！
   - `--extra-libs='-lgomp -ldl'` 被 `strings.Fields` 拦腰劈成了 `--extra-libs`（`'-lgomp`）和莫名其妙的 `-ldl'`；

     同行多个 flag 在 `--raw` 里还把整行打印两遍。
2. **滤镜非法参数 `found=true` 幻觉**：跑 `capabilities inspect -vf yadif,crop=640:480:round=down`，
   真实 FFmpeg 会明确报错 `Option 'round' not found on filter 'crop'`，结果我们的 `inspect` 因为 `crop` 滤镜本身存在，竟然美滋滋返回 `found=true`！
3. **GitHub Actions 连环翻车**：
   - `jdx/mise-action@v2` 在 `windows-latest` 莫名炸裂；
   - `astral-sh/setup-uv` 上游根本没发浮动 `@v10` 标签，引用 `@v10` 直接报 action not found；
   - `actionlint` 的 `shellcheck SC2046` 死盯着 `gofmt` 那行不放；
   - 第一次切 GoReleaser 发版忘了传 `--release-notes`，把 GitHub Release 正文发成了大白板！

### 怎么修的
- 19 项探测里显式规定“除 `-buildconf` 外全加 `-hide_banner`”；重写 `splitBuildConfTokens` 引号感知分词与独立原始行拆分。
- `capabilities inspect` 只要有非法参数或位置参数超界，顶层与条目 `found` 一律判 `false` + `OMF-W1002`，并动态跨滤镜反查真正拥有 `round` 的滤镜（给出 `fps=15:round=down` 及 `down = 2` 枚举说明）。
- 删掉多余的 `mise-action`，锁死 `astral-sh/setup-uv@v10.4.2`，用 `git ls-files -z '*.go' | xargs -0 gofmt -l` 过 `shellcheck`，并在 `release.yml` 里焊死“Release Notes 文件存在性 + 发布后非空正文”双门禁。

### 想骂 / 看啥不爽
- **FFmpeg 你能不能统一一下行为？！** 18 个子命令不加 `-hide_banner` 就狂刷半屏废话，偏偏第 19 个 `-buildconf` 不让加 `-hide_banner`，简直专门给写封装器的人下绊子。
- **GitHub Actions 上游标签命名毫无规律可言**：有的 Action 维护 `@v7` 浮动主版本，有的压根没有 `@v10` 只能写 `@v10.4.2`，每次升级依赖都像在拆盲盒。

---

## v1.3.0-pre1 ~ pre4 — 零 CGO 硬件探针、推翻重做与上古编码器大赏

### 遇到的艰难与问题
1. **零 CGO 硬件探测的苦差事**：为了坚持 `CGO_ENABLED=0` 单文件分发，用 `purego` 裸调 NVML/CUDA/VAAPI/Vulkan，Windows 还得裸调 `dxgi.dll` COM 接口，结果遇到 IDDCX 虚拟显示驱动把同一张核显报两遍，必须自己去重。
2. **`pre2` 刚写完的架构在 `pre3` 推翻重构**：
   - `pre2` 兴致勃勃引入 `expr-lang/expr` 写了推荐引擎、`--prefer`、`--muxer` 和固定编码器列表；
   - 真实上手一试发现写死编码器列表毫无意义（用户真正关心的是当前 FFmpeg 构建的真实编码器，如 `h264_nvenc`、`png`、`mov_text`），而且 `preflight` 单文件已经膨胀到 1,219 行！
3. **`pre4` 遭遇“上古编码器奇葩约束大赏” + 自己坑自己**：
   - `h261` 给 `256x256` 直接罢工，只认 `176x144` 和 `352x288` 且卡死帧率；

     `h263`/`mpeg1video`/`mpeg2video`/`dvvideo`/`dnxhd` 全有各自严格尺寸与帧率表；`xface` 只认 `48x48`；

     `g723_1`/`amrnb` 卡死 `8000Hz mono`；
   - `preflight --format jpg` / `png` 直接报 `not_declared`（因为 FFmpeg 叫它 `image2`，不叫 `jpg`/`png`！）；

     `preflight --format webp` 把 `bmp`/`exr`/`fits` 塞进去狂测一堆无意义的失败；
   - 最绷不住的是 `isExperimentalEncoder` 居然默默失效了——因为前面把单字母标志 `X` 解码成了可读英文 `"Audio, Experimental"`，后面判断实验编码器还在傻傻找单字母！
   - 测位图字幕编码器（`dvdsub`/`dvbsub`/`xsub`）没有现成文本源可转，总不能为了预检捆绑一个大视频文件吧？

### 怎么修的
- `pre3` 果断砍掉 `--prefer` 和推荐引擎，暂移出 `expr`（留给 v1.4 `--where`），全面改为动态读取 FFmpeg 真实编码器，
  `--muxer` 改 `--format` 并支持 `+` 多流组合，把 `preflight` 拆成 7 个模块、`hardware` 抽出公共 `runtime_common.go`。
- `pre4` 写了自适应约束画像与动态 stderr 重试引擎（`adaptive.go`），写了格式扩展名动态映射（`format_resolve.go`），修好 `isExperimentalEncoder`，
  甚至在代码里**手搓了一段 ~120 字节的零外部依赖合法 2×2 蓝光 PGS `.sup` 位图字幕二进制**来打通所有位图字幕编码器！

### 想骂 / 看啥不爽
- **H.261、H.263、MPEG-1、G.723.1 这些上个世纪的活化石编解码器，规矩比皇宫还多！** 尺寸差 1 像素不行、帧率不是 `30000/1001` 不行、采样率不是 8000Hz 单声道不行，偏偏 FFmpeg 默认还在列表里挂着它们，一跑 `--all` 就哗啦啦报红。
- **自己坑自己最气人**：在 `capabilities` 里费劲把标志翻译成可读字符串，结果 `preflight` 里还按旧的单字母去匹配 `Experimental`，导致一堆实验编码器混进测试队列！
- 图像格式 `jpg`/`png` 在 FFmpeg 里居然藏在 `image2` 底下，更离谱的是 `image2` 对不相干的编码器还能把裸字节写进 `.png` 文件里然后退出码 0！

---

## v1.3.0-pre5 ~ pre7 — `rm` 封装器世纪骗局、`ghw` 刷屏与 `lavapipe` 甩锅

### 遇到的艰难与问题
拿到真实 Ubuntu 20.04 虚拟机实测后，一下子炸出三个年度名场面：
1. **名场面 1：RealMedia `rm` 封装器世纪大骗局**
   - 跑 `preflight --format rm --all`，FFmpeg 居然对 **64 个**编码器（包括 `libx264`、`libaom-av1`、`libvvenc`、`libx265`！）全部返回 **exit 0**！
   - 打开输出文件用 `ffprobe` 一看——FFmpeg 居然把这些现代编码器的码流静默打标成了 **`rv20`**，产出一个根本放不出来的纯垃圾文件！
2. **名场面 2：`ghw` 在虚拟机里狂喷 `numa_node` 警告**
   - QEMU 虚拟机没有 `/sys/class/drm/card0/device/numa_node`，
     `ghw` 每次调用都直接往 `stderr` 喷 `WARN: failed to read int from file: ...`，把清爽的 CLI 输出搞得脏兮兮的，而且虚拟显卡（VirtIO `0x1af4`）没被认出来，
     导致 `hardware` 显示有 1 张卡而 `preflight` 显示 `gpus=none`。
3. **名场面 3：Mesa `lavapipe` 软 Vulkan 冒充硬件还甩锅像素格式**
   - 虚拟机里装了软件 Vulkan 实现 `lavapipe`，跑 `av1_vulkan` 失败时 FFmpeg 往 stderr 吐出两百多种像素格式转换失败，
     把失败分类器骗成了 `pixel_format_mismatch`（还贴心建议用户加 `-pix_fmt nv12`）——其实根本原因就是 `lavapipe` 不支持 Vulkan Video 硬件编码！
4. **“真出画、真有声、真显示字幕”的校验难题**：光看 FFmpeg 退出码 0 根本靠不住，黑屏、静音、空字幕、坏容器都能退出 0。

### 怎么修的
- 彻底重写格式验证引擎（`verify.go`）：**封装完绝不轻信 exit 0**，
  默认强制走“非空文件 → `ffprobe -count_frames` 校验 `codec_name` 族一致性与真实可读帧数 → `ffmpeg -xerror` 解码回环 + `blackdetect` + `volumedetect` → 软字幕 `go-astisub` 抽取校验 / 位图字幕 `overlay+blackdetect` / 硬字幕 `psnr` 对比像素变化 → 可选 `--verify-play` 无头 `ffplay` 实播”！实测 `rm` 立刻从 64 个假兼容收敛到精准的 **7 个真可播**！
- 给 `ghw` 加上 `WithDisableTopology()`、`WithDisableTools()` 与 `slog.DiscardHandler` 彻底闭嘴；

  补齐 VirtIO/QXL/QEMU/VMware/VirtualBox/Cirrus 虚拟 GPU 厂商 ID。
- 专门识别 `lavapipe` 告警并归因为 `hardware_feature_unsupported`；合成源升级为高噪 YUY2 + 1760Hz 高音正弦波；

  `pre7` 补齐 `capabilities check-args`、零提权 SMB2/3 共享分片抽流、FLAC/MP3 `attached_pic` 封面图及 Release 压缩包内置手册。

### 想骂 / 看啥不爽
- **FFmpeg 的 `rm` muxer 退出码 0 堪称软件工程界的诈骗典范！** 你把 AV1 和 H.266/VVC 塞进上世纪 90 年代的 RealMedia 容器，它既不报错也不警告，
  笑着给你贴个 `rv20` 标签写进磁盘，然后返回 0！**从此立下铁律：FFmpeg 退出码 0 顶多算“它没当场崩溃”，绝对不等于“文件能播”！**
- **第三方库千万别擅自往 `stderr` 写 `WARN:`！** `ghw` 这种底层硬件库在没配置 logger 时默认直喷终端，对需要干净输出（尤其是 `--json` 和管道场景）的 CLI 工具来说简直是灾难。
- Mesa `lavapipe` 在日志里先轻轻飘一句 `WARNING: lavapipe is not a conformant vulkan implementation`，后面紧跟 50 行像素格式报错，纯纯的误导大师。

---

## v1.3.0-pre8 ~ pre11 & v1.3.0 正式版 — 吞 `--usage`、10-bit AVS2、`quic-go` 骂街与断管炼狱

### 遇到的艰难与问题
这一段连续 4 个预览版 + 正式版审计，几乎把跨平台 CLI 的深水区全趟了一遍：
1. **带值标志把 `--usage`/`--help` 当文件名吞了**：`one-more-ffmpeg preflight --scope hardware --input --usage`，`urfave/cli` 直接把 `--usage` 塞给了 `--input`，然后报错“找不到文件 `C:\...\--usage`”。
2. **CCTV-4K AVS2 10-bit 真实素材暴击**：FFmpeg 内置的 `libdavs2` 是 8-bit 版本，解码 10-bit AVS2 时狂刷 `Un-supported bit-depth 10 in this version`，结果报错全算到下游编码器头上成了 `unknown_error`。
3. **超长代码文件与缓存重复抽流**：`pre9` 审计发现缓存命中 `--verify-play` 时还在重复从 SMB 抽流，而且仓库里已经堆出 17 个动辄七八百行的大文件。
4. **RHEL / AlmaLinux 8 最低基线实测连环雷（`pre10`）**：
   - 全新 AlmaLinux 8 默认内核 `net.core.rmem_max=208 kiB`，一运行 `one-install`，
     `quic-go` 直接往终端糊一脸 `failed to sufficiently increase receive buffer size (was: 208 kiB, wanted: 7168 kiB, got: 416 kiB)`；
   - `FFmpeg-Builds` 每日构建发布窗口期间 `releases/tags/latest` 瞬时返回 404，偶发 `upstream not found`；
   - 没有 NVIDIA 驱动的 Linux 跑 `cuda`/`nvenc` 探测，stderr 报 `Cannot load libcuda.so.1`，但 FFmpeg 紧跟着返回 `AVERROR(EPERM) Operation not permitted`，把归因器骗成了 `permission_denied`！
5. **外部管道与 `--flags` 陷阱（`pre11` & `v1.3.0` 审计）**：
   - `capabilities filters --flags Video`、`pix-fmts --flags 8-8-8` 统统返回 `0/N`；

     `formats --flags muxing` 因为子串匹配把 `Demuxing supported` 全捞出来了；
   - `one-more-ffmpeg preflight --all --json | jq '.invalid['` 下游 `jq` 语法错直接秒关管道，
     结果上游 FFmpeg 还在傻跑、`urfave/cli` 写出 `EPIPE`、我们的 `writeFailure` 还往 stderr 补了一刀 `OMF-E7006: stdout JSON write failed`！
   - 正式版前审计又抓出 3 个极隐蔽隐患：Windows `NtQueryInformationFile` 非断管错误误判断管、`preflight` 缓存只看 `size+mtime` 没算内容哈希、`flags_filter` 放过了连续空逗号（`Video,,`）。

### 怎么修的
- 写 `normalizeHelpArgs` 在 CLI 解析前拦截所有 `takesValue` 标志后的 `--help`/`--usage`；安全起见直接砍掉 `check-args --file` 防命令注入。
- `preflight --input` 加入 1 帧视频 / 0.2s 音频快速解码体检，精准归因 `decoder_bitdepth_unsupported` 与 `input_decode_failed`；

  加入 SMB 网络健康门禁（RTT/抖动/吞吐/丢包）与 UNC 路径支持。
- `pre9` 一口气把 17 个超长业务文件无损拆成 48 个 ≤442 行的单一职责模块，拆分输入轻门禁与重抽流，补齐全部 `config.toml` 配置节。
- `pre10` 启动期默认设 `QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING=true` 且对不支持 HTTP/3 的 `github.com` 跳过 QUIC；

  `official` 接入 `retryablehttp` + 每日构建窗口回退；已装最新托管版零下载直接跳过；

  补齐 `.part` 断点续传 + `<512 KiB/s` 自动切镜像 + 纯 Go 并发解压提速；

  修正 `Cannot load libcuda.so.1` 优先级归因为 `missing_runtime`。
- `pre11` & `v1.3.0` 重构 `format_aliases.go`、`flags_filter.go`、全命令 `PipeSafeWriter` + 跨平台只读 `WatchStdoutPipe`、分级内容指纹缓存，
  并把测试体系升级到 `testscript` + `testcontainers-go` + `gotestsum` + `golangci-lint` + `pytest`/`syrupy`/`pyfakefs`/`Faker`/`Robot`/`Bats`，最终 `v1.3.0` 正式转正！

### 想骂 / 看啥不爽
- **`quic-go` 我真的会谢！** 在一台普通默认参数的 AlmaLinux 8 上，我没有 root 改 `sysctl`，你个 HTTP 客户端库凭什么绕过我的日志系统直接 `log.Printf` 往用户终端刷 7 MiB UDP 缓冲区警告？而且 `github.com` 压根不开 HTTP/3，白白去撞什么 UDP！
- **FFmpeg 把“动态库 `libcuda.so.1` 不存在”包装成 `EPERM (Operation not permitted)`**——这是什么反人类错误码映射？！害得诊断逻辑对着一个根本没装显卡驱动的机器提示“请检查 `/dev/nvidia*` 权限”。
- **“子串匹配”永远是坑爹之王**：谁能想到搜 `"muxing"` 会把 `"Demuxing"` 一并匹配进去？写过滤逻辑以后死也不用裸 `strings.Contains` 应付枚举词！
- **写爽一时，重构火葬场**：`pre9` 连拆 17 个大文件拆到怀疑人生，但拆完之后 `v1.3.1` 加功能明显轻松了十倍——教训深刻，单文件超过 450 行就该响警报。

---

## v1.3.1 — FFmpeg 藏起 `-s`、Martin Riedl 404 捉迷藏与 macOS `poll(2)` 终极坑王

### 遇到的艰难与问题
以为 `v1.3.1` 只是个“修 `-s` + 加 ARM64/macOS + 接个新上游”的小版本，结果每一项都精准踩在跨平台硬骨头上：
1. **FFmpeg 8/9 把 `-s` 藏起来了**：用户查 `"-c:v libxvid -b:v 512k -bufsize 1024k -s 640x360"`，
   发现 `-s` 压根识别不到！一跑真实 `ffmpeg -h long`，
   发现 FFmpeg 8/9 根本没把 `-s`（还有 `-i`、`-aq`、`-vq`、`-nostats`、`-nostdin`、`-vsync` 等）印在 `-h long` 常规选项表里！
2. **Martin Riedl 上游的两重“惊喜”**：
   - 人家不是一个大包，而是拆成了 **`ffmpeg.zip` + `ffprobe.zip` + `ffplay.zip`** 三个独立压缩包各自带 `.sha256`；
   - `/redirect/latest/macos/arm64/release/ffmpeg.zip` 实测直接回 **404**，但 `/info/history/macos/arm64/release` 页面里明明白白挂着最新的 `9.1` 正式版！
   - 而且它的 Linux 构建包含 `--enable-nonfree --enable-decklink`，macOS 构建才是纯 GPLv3 可再分发，许可证策略按平台不同。
3. **ARM64 / macOS 上 CI 后的四连暴击**：
   - **第一击**：GitHub Actions 刚推上去，`macos-14` runner 直接报 `The configuration 'macos-14-arm64-us-default' is not supported`——被 GitHub 退休了！
   - **第二击**：原生 `ubuntu-24.04-arm` 一跑就把之前藏着的 `amd64`-only 写死判断全揪了出来（`selfupdate/check.go` 和 `provider/resolve.go`）。
   - **第三击（本版终极 Boss）**：
     - `macos-15` 上所有 Go 测试全过，唯独 `TestWatchStdoutPipeCancelsImmediatelyWhenReaderCloses` 死活超时！排查内核行为发现：在 Linux 上对管道写端调用 `poll(2)` 传 `Events: 0`，读端一关内核立刻置 `POLLERR`；
     - 而在 **macOS (Darwin/XNU)** 上，`poll(2)` 对写端直接装死，根本不报 `POLLERR`/`POLLHUP`！
   - **第四击**：macOS Go 单测 100% 绿了之后，Python E2E 跑了 110 条全过，却被 2 行祖传 `assert data["os"] in ("windows", "linux")` 绊倒在终点线前最后一米！

### 怎么修的
- 新增 `common_args_builtin.go` 兜底隐藏 CLI 参数目录（仅当真实 FFmpeg `-h long`/`-h full` 无命中时生效，绝不覆盖真实 FFmpeg 输出），
  完整识别 `-s`（含分辨率格式校验）、`-i`、`-aq`、`-vsync`（提示改 `-fps_mode`）及动态 `-no<bool_flag>`。
- 新建专用 DOM 解析子包 `internal/feature/provider/martinriedl/parser`（`x/net/html` + `goquery` + `htmlquery`），
  实现 307 重定向 → 404 自动回退历史页 DOM 解析、`versions.txt` 自动查 `--enable-nonfree`、多压缩包 `companion_assets` 原子校验合并安装，
  并落地 `daily`/`stable` 互斥切换。
- CI 从 `macos-14` 切到 `macos-15`；补全 `selfupdate` 与自定义 provider 的 `linuxarm64` / `macos-arm64` 支持；

  新增 `internal/infra/output/pipe_watch_darwin.go` 用 XNU 原生 `kqueue`（`EVFILT_WRITE | EV_CLEAR` + `EV_EOF` + `CloseOnExec`）秒杀 macOS 断管监听；

  修掉 2 行 E2E 的 `("windows", "linux")` 断言，最终 4 平台原生 CI + Release 13 产物 + 11/11 线上外链全部 HTTP 200！

### 想骂 / 看啥不爽
- **FFmpeg 8/9 你把 `-s` 和 `-i` 这种入门第一天就会敲的参数从 `-h long` 里藏起来，到底是为了省那两行字节吗？！** 靠解析 `-h long` 吃饭的工具当场显得像个傻子。
- **macOS XNU 的 `poll(2)` 简直是跨平台 POSIX 最大的骗局之一！** 教科书和 Linux 上都好好的 `poll(fd, Events: 0)`，到了 Darwin 上既不报错也不触发，让你在没有真 Mac 机器时纯靠远程 CI 猜谜。

  以后再有人说“macOS 也是 Unix，代码一套通用”，直接把 `pipe_watch_darwin.go` 糊他脸上！
- **GitHub Actions 下线 `macos-14` 能不能报错说人话**，写个 `The configuration 'macos-14-arm64-us-default' is not supported` 谁一眼看得出是 runner 退休而不是自己 YAML 写错？
- **Martin Riedl 的 `/redirect/latest/macos/arm64/release/ffmpeg.zip` 居然 404**，还好我们没只赌 redirect 接口，老老实实写了 HTML DOM 解析兜底——永远不要把命运绑在第三方站点的单个快捷链接上。
- 顺便骂一句以前的自己：在测试里随手写 `assert data["os"] in ("windows", "linux")` 的时候，怎么就没多打十个字符把 `"darwin"` 捎上呢？害得多等了一轮 6 分钟 CI！

---

## v1.3.2 — RHEL 8 刚发完版就被抓包的“假互斥”与“Linux 狂下 macOS 包”

### 遇到的艰难与问题
刚庆祝完 `v1.3.1` 全平台绿灯发布，还收到一张阳光海滩图准备歇会儿，结果在真实 AlmaLinux / RHEL 8 基线机上一实测，立马被拍回来两个扎心 Bug：
1. **“事后清理”被用户当成“根本没互斥”**：
   - `v1.3.1` 写的是“先下载、再安装、最后把旧轨道删掉”。
   - 结果已经装了 `daily` 的机器上一敲 `one-install --track stable`，啥提示没有直接唰唰开下 61 MiB 压缩包；
   - 敲 `upgrade --track stable` 也一声不吭直接开下，用户看着进度条直接 `Ctrl+C`——从体验上看，这跟压根没做互斥有啥区别？！
2. **Linux x64 主机居然能开下 `macos-arm64` 构建**：`one-install` / `install` / `upgrade` 共用了 `resolve` 的 `--target` 参数，
   但从来没校验 `--target`（以及离线 `--release` JSON 里的 `target`）是不是当前宿主机能跑的架构！结果 RHEL 8 上敲 `one-install --provider martin-riedl --target macos-arm64 --allow-nonfree`，
   它老老实实就开始下 macOS 的 `ffmpeg.zip` 了。
3. **顺手还摸出三个边角料**：
   - 错误文案一不小心写了 218 字符直接撞穿 `contracts.ErrorObjectFieldsAreValid` 的 200 字符硬红线被降级成 `OMF-E9001`；
   - `upgrade` 的 Step 1 漏透传了 `MinSpeedBytesPerSec` 与 `Stage` 回调；
   - `upgrade --track stable --dry-run` 明明不允许 `--save-old` 却还在下面提示 `pass --save-old to keep`！

### 怎么修的
- 新增 `internal/app/target.go`（`HostInstallTarget`、`ValidateHostInstallTarget`、`ValidateHostProvider`），
  在 `install` / `one-install` / `upgrade` 的 CLI 入口和 `app` 层（覆盖在线与离线 `--release`）双层把关，
  异构 `--target` 与不兼容内置 provider 在任何网络请求前直接秒拒 `OMF-E3003`；

  同时保留 `resolve` / `download` 的跨平台能力，并收窄安装/升级命令的 Shell 动态补全范围。
- 新增 `app.CheckTrackConflict` + `InstallRequest.AllowTrackSwitch`：`one-install` / `install` 检测到已装对立轨道时**下载前直接拒绝对立安装（`OMF-E7001`）**，
  明确提示改用 `upgrade --track <daily|stable>` 或先 `one-uninstall`；

  `upgrade` 作为唯一跨轨道切换入口，下载前向 `stderr` 输出 `switching track: <old> -> <new>` 明确预告，修正 `--dry-run` 提示文案并补齐 `MinSpeedBytesPerSec`/`Stage` 透传。
- 把所有跨平台测试 fixture 改用 `app.HostInstallTarget()` 消除写死 `"win64"`/`"linux64"`，扩充 Go 单测 + CLI 集成测试 + E2E 回归测试，并直接推到真实 RHEL 8 虚拟机上按用户原命令逐条验绿。

### 想骂 / 看啥不爽
- **永远不要用“事后悄悄删掉”来糊弄用户的“互斥”预期！** 在终端里没等用户看到任何警告就开始狂拉 60 MiB 压缩包，换谁都会直接按 `Ctrl+C` 骂一句“互斥压根没生效”。安全感永远来自**动手前就把话说明白，或者直接拦下来**！
- **复用 flag 集合（`providerFlags()`）真是把双刃剑**：当初省事让 `resolve`、`download`、`install`、`one-install`、`upgrade` 共用同一套 `--target`，
  结果忘了“能解析/下载跨平台归档”不等于“能把 macOS 的 Mach-O 二进制装进 RHEL 8 里跑”！以后复用 flag 必须逐命令检查语义边界。
- 夸一句自己的契约测试：**`ErrorObjectFieldsAreValid` 的 200 字符上限门禁这次真立功了！** 要不是单测一跑立刻报 `OMF-E9001`，一条啰嗦过头的错误提示就差点溜进正式版里。

---

## v1.3.3 — DXGI 鬼影双显卡与 Windows `.cmd` 垫片吞管道符惨案

### 遇到的艰难与问题
1. **一台笔记本凭空长出两张 RTX 4060**：
   - 用户实测 `one-more-ffmpeg hardware` 与 `hardware --no-runtime-probe`，
     笔记本上明明只有 1 张 `RTX 4060 Laptop GPU` + 1 张 `AMD Radeon 610M`，结果输出 `gpus (3)`——
     同一张 `RTX 4060` 在 `[0]` 和 `[2]` 出现了两次！之前在另一台主机上也见过 `GTX 1660 Ti, GTX 1660 Ti` 重影。
   - 深挖 `D3DKMTQueryAdapterInfo` 才抓到真凶：装了间接显示驱动（IDDCX，例如 GameViewer 虚拟显示器）后，Windows DXGI 会为该虚拟显示器再吐出一个 `IDXGIAdapter1`，
     **原封不动抄来绑定渲染显卡的 `Description`、`VendorID`、`DeviceID` 和 `DedicatedVideoMemory`，既不打 `DXGI_ADAPTER_FLAG_SOFTWARE`，
     又给它分配一个全新 `AdapterLuid`**——仅靠 DXGI 肉眼完全分不出真假！
2. **用户照着自己文档敲命令在 PowerShell 7 / 5.1 里炸了**：
   - 用户把 `USAGE.md` 里的 `one-more-ffmpeg capabilities batch list:encoders,formats topic:format=mp4 "common-args:[-bufsize|-crf]" "inspect:-vf yadif,crop=640:480"` 贴进 PowerShell，
     当场报错 `'-crf]' is not recognized as an internal or external command`！明明加了双引号，
     怎么还冒出 `cmd.exe` 的报错？一查 `Get-Command one-more-ffmpeg` 破案了：以前为了兼容带版本号的二进制名，在同目录生成了 `one-more-ffmpeg.cmd` 垫片；
   - PowerShell 看到参数 `"common-args:[-bufsize|-crf]"` 里没空格，会自作聪明把双引号剥掉再丢给 `cmd.exe /c one-more-ffmpeg.cmd`，结果 `cmd.exe` 把 `|` 当成了管道符，试图去执行一个叫 `-crf]` 的程序！

### 怎么修的
- **Windows WDDM 内核级验明正身（`gdi32.dll` 零 CGO）**：
  - 在 `probe_windows.go` 对每个 DXGI 适配器额外调 `D3DKMTOpenAdapterFromLuid` + `D3DKMTQueryAdapterInfo`（`KMTQAITYPE_ADAPTERTYPE=15` 与 `KMTQAITYPE_ADAPTERADDRESS=6`），
    把 `IndirectDisplayDevice=true` 和纯显示适配器直接定性为 `virtual`（`wddm_indirect_display` / `wddm_display_only`，清零虚假显存并在 `--include-virtual` 中加 `(indirect display)` 后缀），
    同时采信 WDDM `HybridDiscrete`/`HybridIntegrated` 与真实 PCI BDF 地址（`pci:0000:BB:DD.F`）；
  - 修复 `mergeGPUsWithNVML` 不再往虚拟适配器贴驱动号，升级 `deduplicateGPUs` 按真实 PCI/LUID 去重并保留多插槽真双卡与 macOS `spdisplays_pci`。
- **彻底告别 `.cmd` 垫片，换用原生 NTFS 硬链接 `one-more-ffmpeg.exe`**：
  - `env set --apply` / `one-install` 在 NTFS 上直接给带版本号的二进制建原子硬链接 `one-more-ffmpeg.exe`（0 字节开销、不用管理员、不触发 PowerShell `ExecutionPolicy = Restricted`、更不会经过 `cmd.exe`），
    顺手清理旧版受管 `one-more-ffmpeg.cmd`；
  - 用 `NumberOfLinks >= 2` + `os.SameFile` 严格区分受管硬链接与用户独立重命名的 `one-more-ffmpeg.exe`，保留 FAT32/exFAT 的 `.cmd` 降级路径；
  - 同时接入 `update --apply` 同步刷新，并给 `common-args` 方括号列表补上逗号分隔兼容（`[-bufsize,-crf]`），顺手加上真实 `powershell.exe` + `pwsh.exe` 的 E2E 回归测试。

### 想骂 / 看啥不爽
- **微软 DXGI 的 `EnumAdapters1` 你把 IDDCX 虚拟显示器伪装成一张 8 GiB 显存、不带 `SOFTWARE` 标志的物理 RTX 4060 吐出来，
  到底坑了多少软件啊？！** `RenderSupported=false`、`BusNumber=0xFFFFFFFF`、`IndirectDisplayDevice=true` 全藏在 WDK 私有风的 `D3DKMTQueryAdapterInfo` 位掩码里，
  翻遍 `DXGI_ADAPTER_DESC1` 一个字都不提！
- **Windows PowerShell 剥引号 + `.cmd` 垫片经过 `cmd.exe` 二次解析，
  堪称 Windows CLI 生态二十年经典联手背刺！** 用户老老实实写了 `"common-args:[-bufsize|-crf]"`，PowerShell 觉得“没空格我帮你把引号脱了吧”，
  `cmd.exe` 觉得“哟这儿有个裸管道符我帮你开个子进程吧”，最后报错信息里连 `one-more-ffmpeg` 的影子都没有。

  以后在 Windows 上能用原生 `.exe` 硬链接，就一秒都别碰 `.cmd`！

---

## v1.3.4 — 安全审计收口：防篡改回滚、非 NTFS 显式告警与 Go 值拷贝暗坑

### 遇到的艰难与问题
1. **审计一挖一个准：journal 里记录的 Windows 别名路径如果被篡改怎么办？** `v1.3.3` 刚上线原生 `.exe` 硬链接，
   回头做全量代码审计时发现：`rollback` 校验 `win_self_alias_path` 只看了文件名是不是 `one-more-ffmpeg.exe`，没锚定到当前可执行文件目录，也没拦符号链接/Junction，
   更没在删除前再次核验 `NumberOfLinks >= 2 && os.SameFile`；

   新建硬链接也有“先删后建”窗口，理论上可能被恶意篡改的 journal 或竞态拖下水。
2. **非 NTFS 卷静默降级 `.cmd`**：FAT32 / exFAT 上 `os.Link` 失败自动回退 `.cmd` 后，操作摘要里还写着 `alias`，也没有显式提醒用户 PowerShell 下用逗号写法 `[-bufsize,-crf]`。
3. **加完 `OMF-W1005` 告警单元测试直接红了**：`TestWindowsNonNTFSFallbackEmitsWarningAndRollsBack` 断言 `res.Warnings` 非空，
   结果拿到个干干净净的 `[]`！排查两分钟破案：`plan` 是值类型 `envPlan`，构建闭包时把 `plan` 值拷贝了一遍，闭包里 `append(plan.warnings, ...)` 全写进空气副本里了，
   外层的 `plan.warnings` 纹丝不动。

### 怎么修的
- **Windows 受管别名全链路防线**：
  - 在 `rollback_guard.go` 增加 `noSymlinkTargetOrParent` 与 `sameResolvedDir`（特意避开从 `/` 逐级查符号链接，防止在 macOS `/var -> /private/var` 上误伤），
    将 `apply` / `unset` / `rollback` / `SyncWindowsSelfAlias` 严格锚定至 `SelfExecutable` 目录；
  - 所有删除/替换在执行前实时核验文件身份（`.exe` 校验硬链接计数与 `os.SameFile`，`.cmd` 校验受管头），遇用户独立文件立刻以 `OMF-E6007` 中止；
  - 新建硬链接改为原子非覆写 `os.Link`。
- **非 NTFS 显式 `OMF-W1005` 告警 + 指针传递修复**：把 `envPlan` 统一改为 `*envPlan`，
  在 FAT32/exFAT 回退分支更新操作摘要为 `shim ... (non-NTFS .cmd fallback)` 并写入 `OMF-W1005` 警告（在 `onemoreffmpeg.env-set/v1` 向后兼容新增可选 `warnings,omitempty` 字段，并在 CLI 人类输出打印）；补齐确定性单元测试。
- **文档边界对齐**：在 `docs/reference/CUSTOM_URL_SPEC.md` 明确同源 `checksum.sha256` 仅保传输完整性而非发布者认证，并标注多租户服务封装时的 SSRF 入口校验责任。

### 想骂 / 看啥不爽
- **Go 结构体里塞个 slice 字段再按值传给闭包，编译零警告、运行零报错，就是悄悄把 `append` 扔进黑洞！** 好在没偷懒，老老实实补了确定性单元测试一脚踩爆，不然非 NTFS 告警就成了“纸面告警”。

---

## v1.3.5 — 为 v1.4 铺路：依赖全量升级、大文件拆分与统一接口收敛

### 遇到的艰难与问题
1. **大版本开干前先还技术债**：进入 v1.4 前盘点了一遍依赖和代码体积，发现 `official.go`（595 行）、`flags_filter.go`（561 行）、`help.go`（531 行）都已经偏胖，而且只读查询（`detect`/`hardware`/`capabilities`/`preflight`/`doctor`）散落在 `internal/cli/` 直接调 `feature/*`，将来 v1.4 做 Local Server 和 MCP 会被迫复制粘贴业务逻辑。
2. **新库首推即撞 `staticcheck QF1001` 与 `expr` 命名类型坑**：`contractv2_test.go` 里一句 `if !(a && b)` 被 CI 上的 `golangci-lint` 抓出德摩根律告警；`expr-lang/expr` 直接跑在含自定义 `type ProbeState string` 的结构体上时相等比较返回 `false`；Python 侧 `msgspec` 不直接带 `msgspec.cbor`，需组合 `cbor2 + msgspec.convert`。

### 怎么修的
- **全量依赖升级 + 许可证零漏项**：升级 Go / Syft / Python 3.15 全量依赖，引入 `fxamacker/cbor/v2`、`modelcontextprotocol/go-sdk`、`expr-lang/expr` 及 `polars`/`cbor2`/`mcp`/`msgspec`/`polyfactory`/`mimesis`/`pytest-randomly`，同步从 `GOMODCACHE` 补齐 10 份上游许可证文本。
- **架构收敛与大文件拆分**：拆出 `official/upstream.go`、`capabilities/flags_filter_media.go`、`capabilities/help_formats.go`；新增 `app.QueryService` 统一只读查询入口并接入 `cli/detect.go`、`cli/hardware.go`；新增 `provider.ReleaseSource` + `SourceRegistry` 统一构建源接口。
- **面向 v1.4 的 Go 1.27 / Python 3.15 基础包**：落地 `internal/core/contractv2`（实测 CBOR 编码比 JSON 快约 2.15×、内存少约 66%）与 `test/e2e/contract_v2.py`，通过 `FilterEnvProvider` 让 `--where` 表达式直接使用规范 JSON 字段名。

### 想骂 / 看啥不爽
- **`staticcheck QF1001` 德摩根律真是一秒钟都不放过人**：本地跑完单测忘了全量跑一遍 `golangci-lint`，推上 CI 立马被教育了一回——以后任何新包提交前必须先在本地过一遍 `golangci-lint`！

---

## v1.4.0-pre1 ~ pre2 — 契约 v2 全面落地、单体 E2E 拆分与 JSON Schema 现场抓虫

### 遇到的艰难与问题
1. **`schemaForCommandV2` 没按点号切分 + `completion` 漏拦 `--output-format`**：`v1.4.0-pre1` 跑全命令随机 E2E 时立刻抓出两个漏网之鱼——子命令名 `provider.list` 用空白切分认不出 `provider` 前缀，直接掉进了默认信封；`rejectPlainTextUnderJSON` 只检查了 `--json`，碰到 `completion bash --output-format cbor` 直接放行吐了一屏纯文本。
2. **E2E 单体文件迅速膨胀**：全命令（19 个顶层命令 + 38 个子命令）动态随机测试加上 `check-args` 随机 FFmpeg 表达式后，单个 `test_contract_v2_e2e.py` 越写越长，维护和定位失败成本明显抬高。
3. **刚写完 JSON Schema 校验器，第一刀先砍到自己**：`v1.4.0-pre2` 接入 `jsonschema/v6` 运行时校验器后，自己手写的 `vectors_v2.json` 黄金向量顺手塞了 `timestamp`/`has_more` 还把流帧的 `item` 写成了 `data`、`seq` 从 `0` 起算，一跑单测当场被自己的 Schema 全部拦红！另外 Go 的 `fxamacker/cbor/v2` 解码嵌套对象到 `any` 时默认返回 `map[any]any` 而非 `map[string]any`，测试断言也顺便踩了一脚。
4. **本地 pytest 跑错二进制吓人一跳**：刚改完扩展投影器跑 Python E2E，结果满屏 42 个红叉全报 `flag provided but not defined: -output-format`——仔细一看原来 `conftest.py` 认的是 `OMF_BINARY`（我顺手设成了 `OMF_BIN`），pytest 默默跑到了 `dist/` 里尘封已久的 `v1.3.5` 旧二进制上！

### 怎么修的
- **契约 v2 与投影器全覆盖**：`schemaForCommandV2` 改为按空格与 `.` 双切分；`rejectPlainTextUnderJSON` 同步拦截 `--output-format`；`v1.4.0-pre2` 补齐 8 个扩展投影器（`validate`、`provider list/add`、`env status/set`、`journal list`、`capabilities check-args`、`update`），统一剥离冗余内层 `data.schema` 并接入流式帧输出。
- **正式 Schema / CDDL + 跨语言黄金向量**：落地 Draft 2020-12 `envelope_v2.schema.json` / `stream_frame_v2.schema.json`、RFC 8610 `contract_v2.cddl` 与 `go:embed` 运行时校验器，对齐 `vectors_v2.json` 并由 Go 1.27 与 Python 3.15（`orjson` + `cbor2` + `msgspec`）双向验证。
- **测试模块化拆分**：把单体 `test_contract_v2_e2e.py` 拆为 `v2_helpers.py` + `test_contract_v2_{core,capabilities,lifecycle,vectors}_e2e.py`（共 5 个聚焦模块，48 项动态随机 E2E 全绿），并把 `jq`/`ripgrep` 明确为可选手动安装外部工具，保持核心零外部依赖。

### 想骂 / 看啥不爽
- **正式 JSON Schema 校验器真是治“手写顺手拍脑袋”的神药！** 要不是直接用 `jsonschema/v6` 严格锁死 `additionalProperties: false`，测试向量里多塞的 `timestamp` 和写岔的 `data`/`item` 根本发现不了，早晚在跨语言消费端炸雷。
- **环境变量名 `OMF_BIN` vs `OMF_BINARY` 差四个字母，直接让你怀疑人生 10 秒钟**——看到旧版本 `v1.3.5` 报 `flag provided but not defined: -output-format` 那一刻真是又气又好笑。

---

## v1.4.0-pre3 — 人类视图惨遭绕过、`compact` 先裁后滤与 `expr` 静默吃掉未知字段

### 遇到的艰难与问题
1. **`--output-format text` 直接跳过整条 v2 过滤分页管线**：用户真实手测敲出 `one-more-ffmpeg capabilities encoders --output-format text --detail full --where "media_type == 'audio'" --limit 5`，结果哗啦啦吐出 235 条含 `Video` 的编码器——因为 `v2OutputFormat` 遇到 `text` 直接返回 `false`，导致 `--where`/`--limit`/`--cursor`/`--detail`/`--output` 在人类视图下完全失效。
2. **`ProjectSlice` 先投影再过滤，`compact` 直接把 `--where` 干成 0 条**：`ProjectSlice` 先执行 `projector(item, DetailCompact)` 把 `media_type`、`description`、`flags`、`channels` 全裁剪空，再喂给 `filter.Match`，用户在默认 `compact` 下写 `media_type == 'audio'` 永远匹配不到。
3. **`demuxers` 被首字母 `'D'` 误判成 `data` 媒体类型**：`inferCapabilityMediaType` 看到 `flags[0] == 'D'` 就标成 `data`，结果 `"Demuxing supported"` 全员躺枪；同时 `codecs` 里 `"Video codec"` 也没识别出来。
4. **`expr-lang/expr` 无 Schema 编译时静默把未知字段当 `nil`**：用户在 `provider list --where "flag == 'x'"` 填错字段名时，因为没给 `expr.Compile` 传 `expr.Env(schema)`，表达式悄悄求成 `nil == 'x'`（`false`）返回 0 条结果，完全不报错也不提示到底有哪些字段能用。
5. **动态自动补全漏掉 v2 全局标志**：`provider list --output-format <Tab>`、`--detail <Tab>`、`--where <Tab>` 均未注册动态补全，用户根本猜不到有哪些可选值和可用 `expr` 字段。

### 怎么修的
- 新增 `internal/cli/v2_human.go`，把所有列表命令的人类可读 `text` 视图统一接入 `--where`/`--limit`/`--cursor`/`--detail`/`--output` 管线，并与 `--match`、`--flags`、`--compact` 无缝叠加。
- 修正 `ProjectSlice` 为「先基于 `DetailFull` 求值 `--where`，再投影到目标 `DetailLevel`」；重写 `inferCapabilityMediaType` 按 `kind` + 描述文本精确区分 `encoders`/`codecs`/`filters`/`demuxers`。
- 新增 `internal/core/contractv2/filter_meta.go` 作为单一事实源，提供 `WhereFieldGuide`、`FormatWhereHint` 与 `CompileFilterForCommand`（严格 `expr.Env(schema)` 字段校验），未知字段直接报 `OMF-E1001` 并附带全部可用字段与示例；非过滤命令（`version`/`env`/`update` 等）直接拒绝 `--where`。
- 在 `internal/cli/completion_values.go` 注册 `--output-format`、`--detail`、`--limit` 与按子命令自适应的 `--where` 动态补全；新增 Go 单测与 `test/e2e/test_contract_v2_human_and_completion_e2e.py`（64/64 E2E 全绿）。

### 想骂 / 看啥不爽
- **永远不要只测 JSON/CBOR 忘了测默认 `text` 人类视图！** 机器接口写得天花乱坠，人类一敲 `--output-format text --where ... --limit 5` 直接给你吐 235 行，当场社死。
- **`expr.Compile(src, expr.AsBool())` 不给 `expr.Env` 居然对未定义变量默默求成 `nil` 而不报错**——用户打错一个字段名直接 0 结果还没任何提示，简直是 UX 杀手，必须用命令级 Schema 锁死！

---

## v1.4.0-pre4 — `PipeSafeWriter` 吞掉 TTY 检测导致 CBOR 刷屏、`preflight --format` 空结果与 `--where` 边界收口

### 遇到的艰难与问题
- **交互式终端直接吐 CBOR 二进制乱码**：`root.go` 把 `opts.Stdout` 统一包进 `*output.PipeSafeWriter`，结果 `v2_output.go` 里的 `isTerminalWriter` 直接写 `w.(*os.File)` 永远返回 `false`，导致在 PowerShell 里敲 `one-more-ffmpeg provider list --output-format cbor-seq` 直接往终端倒二进制；而且即便拦住了，如果 `writeFailureV2` 没做 TTY 防护，错误信封又会被编成二进制 CBOR 倒回终端。
- **`preflight --format` 在 `--where` 下返回空 `checks: []`**：`PreflightView` 只投影了 `Checks`，把 `FormatProbes` 漏了，结果 `preflight --codecs h263p+libmp3lame --format avi --output-format json --where "verified == true"` 明明 `summary.verified=1`，正文却只剩一个空 `checks: []`。
- **`--where` 与人类视图职责混杂**：人类模式下直接传 `--where` 容易踩 Shell 引号坑（`OMF-E7001: unexpected positional arguments`），而且 `capabilities all/topic/inspect/batch` 等非列表子命令此前也被 `case "capabilities"` 误放行。

### 怎么修的
- 新增 `output.IsTerminalOutput(w)` 穿透 `PipeSafeWriter.Unwrap()` 并使用 `go-isatty` 检测真实终端；在 `writeResultV2` 与 `writeFailureV2` 双路径拦截 TTY 二进制 CBOR 输出，安全改写人类可读 `OMF-E1001` 到 stderr。
- 为 `PreflightView` 新增 `PreflightFormatProbeView` 与 `format_probes` 投影及完整 `FilterEnv()`（同时支持 `verified`/`status`/`kind` 与 `format`/`encoders`/`media_types`/`codec_key`），单包 JSON/CBOR、流式 NDJSON/CBOR-SEQ 与人类视图全部对齐。
- 明确 `--where` 仅在结构化 `--output-format json|ndjson|cbor|cbor-seq` 下生效（人类 `text` 模式与传统 `--json` 显式报错并引导至 `--match`/`--flags`/`--status` 或 `--output-format json`），并将 `--where` 白名单严格收紧至 9 个列表命令。
- 新增专门的 [`docs/reference/WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md) 文档，系统写清 Shell 引号、严格类型、9 个命令全部字段表与排错指南；Go 单测与 Python 3.15 E2E 扩充至 65/65 全绿。

### 想骂 / 看啥不爽
- **包装 `io.Writer` 之后千万别再裸写 `w.(*os.File)`！** 自己辛辛苦苦写了 `unwrapWriter` 给 `IsPipedOutput` 用，隔壁 `v2_output.go` 居然另起炉灶写了个不解包的 `isTerminalWriter`，亲手把 TTY 防护架空了。

---

## v1.4.0-pre5 — `encoders == ['libx264']` 数组误区、中文 `--where` 语法手册与全仓文档扫雷

### 遇到的艰难与问题
- **数组字段语法门槛高且提示不足**：用户实测 `preflight --codecs libx264+aac --format avi --where "format == 'avi' && encoders == ['libx264']"` 时，由于 `encoders` 实际是 `["libx264","aac"]`，整数组相等悄悄返回 0 条；写成 `[libx264]` 或 `encoders == libx264` 又撞上 `unknown name libx264`，旧版 `cause` 提示里既没标出哪些字段是数组，也没给出 `'libx264' in encoders` 示例。
- **全仓文档存在多处版本漂移与过时示例**：`README.md` / `docs/README.md` 仍停留在 `v1.3.4`，`USAGE.md` 残留已被 pre4 废弃的 `--output-format text --where` 写法，`INSTALL.md` / `HOWTO.md` / `MIGRATION.md` 版本号参差不齐，`WHERE_EXPRESSIONS.md` 初版还是英文。

### 怎么修的
- 升级 `internal/core/contractv2/filter_meta.go`：`FormatWhereHint` 自动从命令 Schema 提取 `[]string` 字段并追加 `; list fields (<fields>) use 'val' in field`，`preflight` 补全与报错示例改为 `format == 'avi' && 'libx264' in encoders`。
- 用简体中文彻底重写 [`docs/reference/WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)，把数组 `'x' in field` vs `== ['x']`、字符串函数、可空字段、9 命令完整字段表和 8 类常见报错排坑一次写透。
- 对 `README.md`、`docs/README.md`、`USAGE.md`、`HOWTO.md`、`INSTALL.md`、`MIGRATION.md`、`INTEGRATION.md`、`CHANGELOG.md` 进行全仓扫雷对齐至 `v1.4.0-pre5`，并补齐 Go 单测与 Python 3.15 E2E 断言。

### 想骂 / 看啥不爽
- **别指望用户自己猜 `expr-lang` 的数组成员写法是 `'libx264' in encoders`！** 字段类型是 `[]string` 就应该在文档和 CLI 报错 `cause` 里明明白白贴脸提示，而不是等用户试三次报错才悟出来。

---

## 后续版本追加模板

> 每次发新版（无论是小补丁还是大版本）直接复制下面这段贴在上面，**有坑必记，有气必出**：

```markdown
## vX.Y.Z — <一句话主题>

### 遇到的艰难与问题
- 

### 怎么修的
- 

### 想骂 / 看啥不爽
- 
```
