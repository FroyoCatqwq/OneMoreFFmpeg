# OneMoreFFmpeg 踩坑实录、修复笔记与版本吐槽录（v1.2.0 ~ 持续更新）

> **定位**：这不是冷冰冰的正式 Changelog，而是 OneMoreFFmpeg 从 **`v1.2.0`** 一路打怪升级至今的**真实工程血泪史 + 根因修复复盘 + 忍无可忍的开发者吐槽**。
> **约定**：以后每升级一个版本，就在本文末尾（或对应版本节）**记一次坑、写一次解法、痛快骂一次**——既留给未来的自己防复发，也让后来者知道那些看似“多余”的防御代码背后究竟死过多少脑细胞。
> **安全红线**：本文只骂技术、协议、OS、上游工具链和以前的自己，绝不记录任何私钥、密码、内网 IP 或个人隐私路径。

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

## v1.4.0-pre1 ~ pre2 — 契约 v2 全面落地、动态全量 JSON `--where` 重构与全平台验证

### 遇到的艰难与问题
1. **`schemaForCommandV2` 没按点号切分 + `completion` 漏拦 `--output-format`**：`v1.4.0-pre1` 跑全命令随机 E2E 时立刻抓出两个漏网之鱼——子命令名 `provider.list` 用空白切分认不出 `provider` 前缀，直接掉进了默认信封；`rejectPlainTextUnderJSON` 只检查了 `--json`，碰到 `completion bash --output-format cbor` 直接放行吐了一屏纯文本。
2. **刚写完 JSON Schema 校验器，第一刀先砍到自己**：接入 `jsonschema/v6` 运行时校验器后，自己手写的 `vectors_v2.json` 黄金向量顺手塞了 `timestamp`/`has_more` 还把流帧的 `item` 写成了 `data`、`seq` 从 `0` 起算，一跑单测当场被自己的 Schema 全部拦红。
3. **`PipeSafeWriter` 吞掉 TTY 检测导致 CBOR 直接刷屏**：`root.go` 把 `opts.Stdout` 包进 `*output.PipeSafeWriter`，结果 `v2_output.go` 裸写 `w.(*os.File)` 永远返回 `false`，导致在交互式终端里敲 `--output-format cbor-seq` 直接往终端吐二进制乱码。
4. **`--where` 旧版静态投影字段与真实输出 JSON 脱节**：此前为 `--where` 单独维护的扁平过滤环境与 `hardware` 等复合命令实际输出的 JSON 结构不一致（例如用户想查 `any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends` 或 `cpu.physical_cores >= 8`，却被迫只能写 GPU 子项字段）；`preflight --format` 也曾漏投影 `format_probes`，且数组字段写成 `encoders == ['libx264']` 悄悄返回 0 条。
5. **大文件与 E2E 单体迅速膨胀**：`contractv2/projectors.go`（823 行）、`cli/v2_output.go`（653 行）与早期单体 `test_contract_v2_e2e.py` 越写越长，维护与定位失败成本明显抬高。

### 怎么修的
- **动态全量 JSON `--where` 引擎（方案 A）**：新增 `internal/core/contractv2/filter_dynamic.go`，将 `--where` 直接绑定到命令实际序列化的完整 JSON（`--detail full`）字段树（带 `int64` 数字归一化）；明确 `--where` **仅限 `--output-format json|ndjson`**，未传 `--detail` 自动默认 `full`，显式传 `compact|standard` 或在 `text`/`cbor`/`cbor-seq`/旧版 `--json` 使用均返回 `OMF-E1001`（人类模式专注 `--match`/`--flags`/`--status`）。`hardware` 等复合命令同时支持完整文档路径（不匹配时 JSON 返回显式 `"data": null`，NDJSON 返回 0 条 `item`）与 GPU 单条简写；`FormatWhereHint` 自动提示数组字段使用 `'val' in field`。
- **契约 v2 全覆盖与 TTY 防护**：补齐 8 个扩展投影器与 `preflight` `format_probes` 投影，新增 Draft 2020-12 JSON Schema、RFC 8610 CDDL 与跨语言黄金向量；新增 `output.IsTerminalOutput` 穿透 `PipeSafeWriter` 在成功/失败双路径拦截 TTY 二进制 CBOR；修复 `demuxers` 媒体类型误判；为 `--output-format`/`--detail`/`--limit`/`--where` 补齐 5-Shell 动态补全。
- **模块化拆分与双环境验证**：将 `projectors.go` 拆分为 `projectors_{core,capabilities,preflight}.go`，将 `v2_output.go` 拆分为 `v2_output.go` + `v2_project_{single,stream}.go`，将 E2E 拆为 6 个聚焦 Python 3.15 模块（65/65 全绿），并在 Windows 与 WSL2 Arch Linux（`bash` + `fish`）完成交叉编译实测；全仓文档（`--usage`、`--help`、man 页、`WHERE_EXPRESSIONS.md` 及所有指南）统一对齐 `v1.4.0-pre2`。

### 想骂 / 看啥不爽
- **正式 JSON Schema 校验器真是治“手写顺手拍脑袋”的神药！** 加上 `additionalProperties: false` 后连 `Envelope[T].Data` 的 `omitzero` 吞掉 `"data": null` 都第一时间抓了出来（改用 `contractv2.NullJSONData` 彻底解决）。
- **包装 `io.Writer` 之后千万别再裸写 `w.(*os.File)`！** 还有 **`--where` 必须直接面向用户眼前看到的真实 JSON 字段树**，另起一套扁平字段表只会让用户一边对着 `jq` 输出一边怀疑人生。

---

## v1.4.0-pre3 — 实验性 `--where` 全命令全档位动态过滤、v1 弃用标注与专用测试套件

### 遇到的艰难与问题
1. **子字段与非布尔真值被 `expr.AsBool()` 误杀**：用户跑 `preflight --codecs h263p+libmp3lame --format avi --output-format json --detail full --where "verify_commands"` 时，`verify_commands` 是结构体切片，`expr.AsBool()` 直接报错 `expected bool, but got []interface {}`。
2. **`--where` 强绑 `--detail full` 与 9 命令白名单太死板**：`version`、`env status`、`capabilities all` 等命令被硬编码白名单挡在门外，且用户无法在 `--detail compact` / `standard` 下直接过滤对应档位输出的字段。
3. **动态错误提示在 30+ 字段载荷下触发 `OMF-E9001`**：`capabilities all` 顶层字段过多，把全量可用字段塞进 `error.cause` 后超过了 `contracts.ErrorObjectFieldsAreValid` 的长度上限，导致原本的 `OMF-E1001` 被错误降级为 `OMF-E9001`。
4. **Python E2E 未把 `go` 加入 `PATH`**：`fake_trio` fixture 需要现场调用 `go build`，单独跑 `pytest` 而不把 `mise` 管理的 Go 目录放到 `PATH` 会直接 `FileNotFoundError`。

### 怎么修的
- **全面实验性 `--where` 重构**：在 CLI、`--usage`、补全、man 页与文档中统一标注 `--where` 为 **`[EXPERIMENTAL]`**；移除 `expr.AsBool()` 改用 `isTruthy` 支持任意真值与嵌套子字段（如 `verify_commands`、`verify_commands[0].tool`、`any(verify_commands, .phase == 'decode')`）；放开 `--detail compact|standard|full` 三档支持（默认 `compact`）并彻底移除 9 命令硬编码白名单，所有 v2 命令均按当前 `--detail` 实际投影 JSON 动态编译求值；`BuildDynamicWhereHint` 封顶 `<= 420` 字节，彻底杜绝 `OMF-E9001`。
- **历史 v1 弃用标注**：将 `--json`（`onemoreffmpeg.result/v1`）与 `--lae-compat` 在 `--help`、`--usage`、文档中统一标注为 **`[DEPRECATED]`**（继续向后兼容，计划在 `v1.4.x` 逐步退场）。
- **专用 `--where` 测试套件与权威依赖**：Go 侧引入 `pgregory.net/rapid` 与 `github.com/google/go-cmp/cmp` 新增 `filter_where_comprehensive_test.go`；Python 3.15 E2E 侧引入 `deepdiff` 与 `jsonschema` 新增 `test_where_experimental_e2e.py`，全面覆盖管道 `|`、`?.`、`??`、`let`、切片、集合函数与真实 FFmpeg `preflight --where "verify_commands"`。

### 想骂 / 看啥不爽
- **`expr-lang` 混用 `??` 和 `==` 必须加括号**（`(nested?.missing ?? 'fallback') == 'fallback'`），不然优先级会把右半边一起吞进 `??`，踩完立刻写进 `WHERE_EXPRESSIONS.md` 和属性测试。

---

## v1.4.0-pre4 — 动态镜像测速池、跨平台代理、帮助/补全大改、彻底告别 v1 与 GitHub Pages 零告警上线

### 遇到的艰难与问题
1. **硬编码 GitHub 镜像水土不服 + OS 系统代理盲区**：不同地区、不同运营商的网络下写死镜像列表动不动 502 或超时；Windows 用户开了系统代理（`Internet Settings` / WinHTTP）却没手动配 `HTTPS_PROXY` 环境变量时，直连 GitHub 照样卡死。
2. **`--help` / `--usage` / Shell 自动补全历史欠账集中爆发**：带值参数（如 `--dir <TAB>`、`--path <TAB>`）漏写值补全分支会错误穿透出子命令和其他参数；`completion` 命令树暴露了它本身禁用的全局参数（`--output-format`/`--where`/`--proxy`/`--github-mirror`）；单位置参数子命令重复提示位置参数；`capabilities common-args -bufsize --help|--usage` 被错误重写。
3. **正式移除 v1 `--json` 与 `--lae-compat` 触发 129 文件全仓大迁徙 + Linux 专属暗雷**：从生产代码到 Go 单测、`txtar`、Python E2E、Robot、BATS、Syrupy 快照、外部调用示例和全部文档都要彻底清干净；Windows 193 项 Pytest E2E 全绿后，切到 Arch Linux WSL2 一跑，当场抓出藏在 `@pytest.mark.skipif(os.name == "nt")` 里的 `test_env_real_e2e.py:86` 还写死着 `onemoreffmpeg.error/v1`。
4. **GitHub Pages 首秀 404 + 24 条 Zensical 链接告警**：站点刚接上时因 Pages 源未切到 GitHub Actions 返回 404；全量检查文档站又暴露出 24 条跨 `docs/` 外链与中文标题锚点告警。

### 怎么修的
- **动态镜像测速池 + 跨平台代理识别**：彻底删除硬编码镜像列表，改为运行时从上游公开节点源动态发现并并发测速排序（`--github-mirror auto|fast|off|<urls>`，`mise run mirror-probe`）；Windows 自动识别 `Internet Settings`/WinHTTP 系统代理，macOS 自动识别 `scutil --proxy`，Linux（`sysproxy_other.go`）严格只读取标准代理环境变量（`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`）。
- **帮助/用法/补全大改 + 全命令树审计**：重写 `completion*.go`、`usage.go`、`root_args.go`，新增 `internal/cli/help_usage_completion_audit_test.go` 自动审计全部 30+ 命令与子命令；正式移除 v1 `--json`、`--lae-compat` 与 `LAE_FFMPEG_DIR`，全栈升级到 Go 1.27.5、Python 3.15.3 及最新依赖，并新增 `mise run deps-check` 自动监测上游版本更新。
- **文档与网页端零告警 + Windows / Arch Linux WSL2 双端实测**：修复全部 24 条 Zensical 告警（`zensical build --clean` 0 warnings），Sybil 文档实测 40 篇文档 / 11 个实时 CLI 示例 0 失败；在 Arch Linux WSL2 原生 ext4 环境下跑通 100% Go 单测 + 196 项 Pytest E2E + 14 项 Robot Framework 并修掉 `test_env_real_e2e.py` 的 v1 残余后推送 `master` 发布 `v1.4.0-pre4`。

### 想骂 / 看啥不爽
- **永远别以为 Windows E2E 全绿就等于 Linux 也全绿！** `@pytest.mark.skipif(os.name == "nt")` 下面藏着一行 `onemoreffmpeg.error/v1`，要不是老老实实在 Arch Linux WSL2 上真跑一遍，推上 CI 立刻当场红给你看。
- **硬编码 GitHub 镜像清单根本活不过一周**：昨天还 170 ms 飞快的节点明天就 502，动态发现 + 并发测速才是长久之计。
- **Shell 补全靠人肉抽查一两个子命令纯属幸存者偏差**：不写全命令树自动化审计单测把 30 多个命令/子命令挨个过一遍，永远有角落偷偷漏出不该出现的参数。

---

## v1.4.0-pre5 — 告别 TOML、动态属性测试底座、统一 IPC/HTTP JSON-RPC 2.0 与跨秒时钟背刺

### 遇到的艰难与问题
1. **静态测试覆盖盲区与老代码包袱**：早期用例把命令、参数和 `--where` 表达式写死在测试里，换一种组合就容易漏出边界 bug；同时废弃的 TOML 配置（`--config` / `OMF_CONFIG`）与部分历史代码还在仓库里占位置。
2. **本地 IPC 与跨主机 RPC 统一难题**：既要支持本机免端口通信（Windows Named Pipe / Linux UDS），又要支持跨用户、跨主机、浏览器和其他客户端连接，还得兼顾并发限流、客户端中途断连、防递归调用以及 macOS 平台限制。
3. **文档越写越密且链接失修**：随着版本迭代，多篇文档出现大段不换行文字和冗余链接，读起来费劲，部分外链和章节路径也已失效。
4. **GitHub Actions 跨秒边界偶发翻车**：`b23d31c` 推上 CI 后，1,108 个 Go 测试通过了 1,107 个，唯独 `TestDynamicCLIDocumentWhereComplementAndNDJSONEquivalence/hardware` 报红——`rapid` 抽中了 `collected_at == '2026-12-19T16:04:36Z'`，正向与反向 `!(pred)` 两次 CLI 调用恰好跨过整秒，导致两边同时返回 `matched=true`。

### 怎么修的
- **移除废弃 TOML + 动态命令树与 AST 属性测试**：彻底清理旧 TOML 配置链路与未使用的旧代码（`golangci-lint` 保持 `0 issues`）；落地 Go `rapid` + Python `Hypothesis` + `Faker` 动态属性测试，运行时从命令树和真实 JSON 输出动态生成 `--where` 表达式并验证补集律、交集律与 JSON/NDJSON 等价性。
- **统一 IPC / 明文 HTTP JSON-RPC 2.0（`serve` / `client`）**：优先复用成熟库（`modelcontextprotocol/go-sdk/jsonrpc`、`Microsoft/go-winio`），落地 `internal/rpc` 与 `serve`/`client` 命令，提供 `/healthz`、`/rpc`（支持单请求、Batch 批处理与 Notification）、`/stream`（实时 NDJSON 推流）及 CORS；明文 HTTP 强制 `--insecure-http` 并输出 `OMF-W1008` 安全警告，macOS 明确收口为仅客户端，并补齐高并发与中途断连测试。
- **根治跨秒时间戳假阳性**：在 Go（`isVolatileDocumentField`）与 Python（`_is_volatile_field`）动态属性测试中过滤 `*_at`、时间戳与耗时等易变字段，避免跨进程补集律被系统时钟跳秒误伤。
- **文档全量重整 + 网络通信专篇**：重排精简文档并多处分词分句，修复失效链接、统一 `master` 为文档站默认分支，并新增 `docs/reference/RPC_AND_NETWORKING.md` 专篇讲透网络通信与 RPC 细节（同时将 `serve`/`client` 标注为 `[EXPERIMENTAL]`）。
- **CLI 参数分组面向对象重构 + `CLI_REFERENCE.md` 去重（`flag_groups.go` / `omf-docgen`）**：基于 Go 1.27 `iter.Seq` + `FlagGroup` 接口 / `FlagSet` 组合器重构全局与命令参数，移除子命令对全局 `--no-cache` 的 25 处重复声明，将 `--scan`/`--recursive`/`--max-depth` 等深度扫描参数收口为 `detect` 专属，并重写 `omf-docgen` 的 Markdown 渲染器自动折叠父子继承参数，将 `CLI_REFERENCE.md` 从 1,681 行压缩至约 613 行。
- **`--where` 递归随机 AST 生成器 + 全命令/全参数 100% 覆盖测试**：在 Go（`rapid` + `where_pbt_gen_test.go` + `all_commands_flags_pbt_test.go`）和 Python E2E（`Hypothesis` `st.recursive` + `Faker`）两侧彻底移除写死的 `--where` 表达式与坏用例列表，改为实时自省 JSON 字段与类型并递归合成任意布尔 AST（校验 AND/OR/补集/双重否定/德摩根律、分页一致性及 `OMF-E1001` 容错），同时动态遍历整棵 CLI 命令树强制断言 100% 命令与 100% 全局/子命令参数覆盖。

### 想骂 / 看啥不爽
- **动态属性测试最会挑时间搞心态：`collected_at` 跨秒边界！** 本地跑几轮全绿，推上 GitHub Actions 偏偏卡在整秒交替那一瞬间，把 `pred` 和 `!(pred)` 劈进两秒里——吐槽归吐槽，这种隐藏的时序假设早点被 CI 炸出来其实是好事。
- **macOS 做本地/局域网服务端处处是坑**：Sequoia+ 本地网络隐私弹窗、未签名二进制应用防火墙拦截、104 字节 UDS `sun_path` 上限、多用户 IPC 隔离，与其硬刚不如干脆让 macOS 专心当客户端。
- **这版推完代码又差点忘了更新 `DEVLOG_AND_RANTS.md`**：以后每次里程碑和重要修复提交前，先检查这篇再 `git push`！

---

## v1.4.0-pre6 — 工程质量棘轮门禁、RPC 协议边界与探测能力专项深测

### 遇到的艰难与问题
1. **代码规模膨胀与隐性技术债**：随着功能增多，单文件行数、函数体长度和圈复杂度容易在不知不觉中失控；同时 `go.mod` 新增了 5 个测试/工具依赖，但对应的第三方许可证文件没有自动同步校验，容易在发版前漏掉合规项。
2. **两处 v1.3 遗留测试与两个测试盲区**：`audit_contract_test.go` 与 `test_audit_matrix_e2e.py` 还留着 v1.3 时期的 NDJSON 占位逻辑；同时 `cmd/omf-docgen` 和动态 `--where` / RPC 解码路径缺少专门的单测与 fuzz 覆盖。
3. **RPC 边界协议与三大高频探测命令还不够“虐”**：`serve`/`client` 的 JSON-RPC 2.0 Notification（`204`）、64/65 条 Batch 临界点、`timeout_ms` 超时回收槽位、`/stream` 畸形/超大请求体防护，以及 `capabilities common-args`（OR/AND 组合组）、`check-args`（并发 Unicode 路径）和 `preflight`（定向编解码/封装/字幕/`--where`）都需要端到端高压实测。

### 怎么修的
- **工程门禁一次补齐**：新增基于 Go AST 的 `code_health_test.go` 棘轮门禁（一次扫描 276 个 Go 文件、1,639 个函数）与 `license_sync_test.go`（强校验 47 个直接依赖与 `THIRD_PARTY_NOTICES.md`、`third_party/licenses/` 一一对应），补齐 5 份缺失许可证并全部接入 CI。
- **清旧债 + 补盲区**：彻底清理 v1.3 占位测试，新增 `cmd/omf-docgen/main_test.go` 以及 `FuzzDynamicWhereExpression`、`FuzzRPCRequestDecodeAndDispatch` 两个 Fuzzer（全仓 11 个 fuzz 目标）。
- **专项加压 RPC、网络策略与能力/预检探测**：新增 `internal/rpc/server_protocol_edge_test.go` 与 `test/e2e/test_rpc_network_and_probing_e2e.py`（全仓增至 29 个 pytest 模块），覆盖 HTTP 方法/CORS、Notification、Batch 64/65 边界、`timeout_ms` 取消与槽位释放、`/stream` 防护、`--github-mirror`/`--proxy` 负例拦截，以及 `common-args`/`check-args`/`preflight` 全矩阵 E2E。

### 想骂 / 看啥不爽
- **`uv run --project test/e2e` 的环境坑**：本地直接跑 `--project` 会落回根目录 `.venv` 导致缺 `httpx`，必须显式 `--with-requirements test/e2e/requirements.txt` 才稳——顺手记进工作流备忘，省得下次再踩。
- **这次发 `pre6` 前老老实实先把 `DEVLOG_AND_RANTS.md` 和 `CHANGELOG.md` 写齐了**，总算没再被提醒忘更新日志！

---

## v1.4.0-pre7 ~ pre8 — 核心引擎解耦、实验性 Connect-RPC v2 + TLS 1.3 HTTP/3 回退与 macOS CI 排雷

### 遇到的艰难与问题
1. **核心引擎与 CLI / RPC 长期耦合**：早期 RPC 只能把请求拼成 CLI 参数字符串在进程内转调，文件规模也逼近棘轮上限；同时用户希望在 `v1.4` 大版本引入 `connectrpc/connect-go` 并支持 TLS 1.3 下 HTTP/3 → HTTP/2 → HTTP/1.1 自动回退。
2. **Windows `:0` 随机端口双栈监听踩中 Hyper-V/WSL2 UDP 排除段**：测试 `https://127.0.0.1:0` 时 TCP 能绑上，同端口 UDP 却被 Windows 保留端口段直接拒掉，导致 HTTP/3 监听失败。
3. **GitHub Actions `macos-15` 在 `Bats e2e (POSIX)` 无故报 `exit 128`**：`git clone https://github.com/bats-core/bats-core.git` 在无 TTY 的 macOS Runner 上触发 `fatal: could not read Username for 'https://github.com': Device not configured`；同时 `release.yml` 预览版 Release Notes 底部文档链接仍硬编码指向 `blob/stable/...`，导致 `1.4` 预览版日志链接 404。
4. **文档站跟随 `master` 分支但多篇文档滞后**：`zensical.toml` 还写着 `v1.4.0-pre5` 和“网络通信与 JSON-RPC 2.0”，多篇指南/参考页版本号与 `RPC_AND_NETWORKING.md` 里的 Go 示例字段名（`Config`/`CAFile`/`tls_sha256`）也出现漂移。

### 怎么修的
- **先解耦再切协议栈**：抽离 `internal/engine.Service` 与 `internal/engine/enginetest`，通过 AST 门禁 `architecture_boundary_test.go` 强制单向依赖；随后引入 `connectrpc.com/connect/v2 v2.2.0` 与零 `internal/` 依赖公开客户端包 `pkg/rpcclient`，实现 11 个 `/omf.v2.Service/*` Procedure、JSON/CBOR 双线编码、TLS 1.3 HTTP/3→H2→H1.1 幂等回退，以及 Go/Python 双端恶劣网络故障注入测试；Windows `:0` 端口改用 UDP-first 双栈绑定避开保留段。
- **根治 CI 脆弱依赖与预览版死链**：将 `.github/workflows/e2e.yml` 的 `bats-core` 拉取从 `git clone` 改为带 `--retry 5 --retry-all-errors` 的锁定 Tag Tarball 下载（彻底摆脱 git credential helper）；修正 `.github/workflows/release.yml` 按 `prerelease`/`stable` 通道自动切换 `blob/master` 与 `blob/stable`。
- **重写网络通信详尽手册并全站对齐**：基于源码逐字段核对，重写 `docs/reference/RPC_AND_NETWORKING.md`（补齐 5 种拓扑、Connect 5 字节流式帧协议、11 个 Procedure 契约、6 种语言/工具可运行示例与排错 FAQ），同步更新 `zensical.toml`、全部指南/参考/开发文档与 `man` 手册至 `v1.4.0-pre8`。

### 想骂 / 看啥不爽
- **macOS Runner 上 `git clone` 一个公开仓库居然也能弹窗要 Username！** 以后 CI 里拉第三方开源工具一律直接下锁定 Tag 的 release tarball + `curl --retry`，省心十倍。
- **文档示例不对照真实 Go struct 核对就会偷偷漂移**：刚重构完 `pkg/rpcclient`，文档里差点留着旧的 `rpcclient.Options` 和 `tls_fingerprint`——幸好发 `pre8` 前逐行照着代码重写了一遍！

---

## v1.4.0-pre9 — PowerShell 引号地狱、CBOR 双连击、安全加固与 Windows ↔ WSL2 双向 H3 实机大考

### 遇到的艰难与问题
1. **Windows PowerShell 5.1 传 JSON 给原生 `.exe` 直接扒光双引号**：在 PS 5.1 里把 `--params '{"detail":"compact"}'` 传给 `one-more-ffmpeg`（甚至连 `curl.exe -d` 都一样），PowerShell 会在拼装命令行时静默剥掉内部双引号，用户不得不反复试探 `''compact''` 却踩中 `OMF-E1001` / `OMF-E7005`。
2. **`--codec` 与 `--output` 撞名导致补全串台与静默忽略**：`client --codec` 与 `preflight --codec` 重名，Tab 补全直接给 RPC 客户端吐出 `h264_nvenc / aac / ac3`；根级 `--output` / `--where` 也被无差别继承到 `client` / `serve`，既误导补全又在执行时静默忽略。
3. **实机联调连抓两颗 CBOR 暗雷**：
   - 雷 #1：`CallRaw` 把 CBOR 响应解进 `any`，`ExecResult.Payload`（`json.RawMessage` / `[]byte`）被 CBOR 按 byte string 解出后再 `json.Marshal` 竟然变成了 Base64 字符串！
   - 雷 #2：双向 Windows → WSL2 实测 `CapabilitiesList` 传 `limit: 3` 时，`CallRaw` 先把 JSON 解进 `any` 导致整数 `3` 变成 `float64(3)`，CBOR 编成浮点后被服务端 `int` 字段直接拒收！
4. **RPC 与 `check-args` 存在潜在命令滥用面**：早期 `Exec` 只拦了 `args[0] == "serve"|"client"` 和 `--output`，存在前导标志绕过（`--quiet serve`）、单横杠 `-output` 绕过、远程调用 `install`/`env`/`provider` 等写操作、以及 `check-args` 实测探针直接透传 `-report`/`-progress`/`-f tee`/`movie=` 的隐患。

### 怎么修的
- **命名收口与传参重构**：`client --codec` → `--rpc-codec`、根级 `--output` → `--output-file`；隔离 `serve`/`client` 补全树并补齐 9 个 Unary Procedure 补全；给 `client call` 加上 `--params-file`（自动剥离 PS 5.1 UTF-8 BOM）与 `--params -`（stdin 管道），并在文档重点推荐 Postman / resterm（附 `.http` 模板）。
- **彻底解决 CBOR 双连击**：抽出 `pkg/rpcclient/client_raw.go`，`CallRaw` 对所有已知 Procedure 在请求与响应两端均解码为强类型结构体（未知 Procedure 走 `UseNumber()` 整数归一化），同时顺手给类型化 RPC 补齐实验性 `output_format: "ndjson"` 与 `installation_id`，放开 `--where` 对 `cbor`/`cbor-seq` 的支持并锁定 CLI `--where` 为本机专用。
- **全面安全加固与双向实机验证**：新增 `internal/rpc/server_security.go`（严格只读命令白名单、单/双横杠危险标志与控制字符拦截、SSRF 输入协议拦截）与 `internal/feature/capabilities/check_args_security.go`（拦截写盘/外连 FFmpeg 选项）；完成 Windows ↔ WSL2 Arch Linux 双向 4 套实机联调（明文 HTTP/1.1+h2c 与 TLS 1.3 真实 QUIC HTTP/3 → H2 → H1.1 全过）。

### 想骂 / 看啥不爽
- **Windows PowerShell 5.1 的原生参数双引号剥离机制简直是人类文明的绊脚石！** 连系统自带的 `curl.exe -d '{"k":"v"}'` 都能被它啃成非法 JSON，难怪用户试五遍都要抓狂——加上 `--params -` 和 `--params-file` 以后终于不用再跟 PS 5.1 拼引号了！
- **Go 的 `encoding/json` 把 `any` 里的整数默认解成 `float64`，遇上严格区分 int/float 的 CBOR 就是天然双杀！** 幸好做了 Windows → WSL2 真机双向联调把这颗雷提前踩爆，不然发出去又得返工。

---

## v1.4.0-pre10 — 大功能冻结：MCP stdio、Zstd/L1 缓存、原生 CBOR RawPayload 与全仓 encoding/json/v2 迁移

### 遇到的艰难与问题
1. **大功能收口前的全量审计隐患**：在完成子包拆分、Zstd/L1 缓存池、MCP stdio 服务端与原生 CBOR `RawPayload` 四步大改造后，逐文件审计发现 4 处细节问题：`pkg/rpcclient` 在 `MaxRetries == 0` 路径未解包内部 `transientTransportError`；`server_engine.go` NDJSON 帧序列化报错被静默忽略；RPC 端 `validateRPCInputPath` 漏了 `smb://`/`cifs://`/UNC 路径拦截（MCP 端已拦）；仓库根目录还残留了临时输出文件 `half-owner-reduce`。
2. **`encoding/json` v1 → `encoding/json/v2` 的隐性语义陷阱**：全仓剩余 37 个生产文件切向 Go 1.27 原生 `encoding/json/v2` 时，有两个容易踩坑的语义差异——v2 默认不对 `map` 键排序（会影响 `capabilities/cache.go` 里用 `json.Marshal(warning.Details)` 生成的去重键稳定性），且默认区分字段大小写（外部 `system_profiler` JSON 需保留宽容度）；同时 `server_http.go` 若先 `Marshal` 再 `w.Write` 会触发 `gosec` G705 污点告警。
3. **动态镜像源实测翻车与硬编码陷阱**：实测发现 `git.hiwiki.org/zh-CN/mirrors` 挂在阿里云 ESA 后不管客户端有没有传 `Accept-Encoding: br` 都强制吐 Brotli，Go `net/http` 只自动解 `gzip` 导致直接解析失败；老 `api.akams.cn/github` 域名已经 DNS 挂掉，活站 `https://github.akams.cn/` 是 Next.js 静态应用，镜像列表藏在 `/_next/static/chunks/*.js` 里；而之前写死兜底的 `gh-proxy.com`/`gh-proxy.org` 实测速度反而比直连还慢。

### 怎么修的
- **全仓生产代码 100% 迁移至 `encoding/json/v2` + `encoding/json/jsontext`**：37/37 个生产 Go 文件彻底移除 `encoding/json` v1 导入；借助 Go 1.27 中 `json.RawMessage` 与 `jsontext.Value` 的类型别名等价特性，`pkg/rpcclient` 对外 API 零破坏兼容；`warningKey` 显式加 `json.Deterministic(true)`，`probe_darwin_parse.go` 显式加 `json.MatchCaseInsensitiveNames(true)`，`raw_payload.go` / `client_raw.go` 改用 `jsontext.NewDecoder` 原生解析 64 位精确整数并拦截重复键与超深嵌套，`/healthz` 改用 `json.MarshalWrite` 保持 `golangci-lint` 0 issues。
- **彻底动态化镜像发现 + 真实吞吐测速 + 受控系统三件套覆盖**：引入纯 Go 的 `andybalholm/brotli v1.3.0` 解码 Hiwiki（71 节点），动态解析 Akams Next.js Chunk（86 节点，合并去重 94 活节点）并清空硬编码 `DefaultGitHubMirrors`；新增 `--speed-test`（128 KiB Range GET 真实吞吐测速选优）与 `--overwrite-system-ffmpeg`（强制 `--system --authorize-system` + OS 提权校验 + Journal 备份回滚 + 受保护目录需 `--force`）。
- **一次性修复 4 处审计缺陷并进入功能冻结**：统一解包 `transientTransportError`、补全 NDJSON 序列化错误处理、对齐 RPC 与 MCP 的 UNC/SMB/CIFS 拦截并补充回归测试、删除 `half-owner-reduce`，同步刷新 `omf-docgen` / `cog` 文档并在 `CHANGELOG.md` 声明自 `v1.4.0-pre10` 起进入大功能冻结。

### 想骂 / 看啥不爽
- **Go 1.27 把 `encoding/json.RawMessage` 直接做成 `jsontext.Value` 的类型别名真是神来之笔**，本来还担心公开包 `pkg/rpcclient.Caller.CallRaw` 改签名会破坏下游，结果编译器直接报“duplicate case”提醒我俩是同一个类型——顺理成章把全仓生产代码 v1 彻底清零！
- **某些 CDN（点名阿里云 ESA）你明明没在请求头里声明支持 `br`，它还理直气壮给你硬塞 `Content-Encoding: br`！** 还好引入纯 Go 的 `andybalholm/brotli` 之后一行 `brotli.NewReader` 直接拿下，顺便把老硬编码镜像站一锅端了。

---

## v1.4.0 — 正式版发布：探针缓存加速、零 Token 透传、Linux 跨用户 FHS 权限与 PVE 实机闭环

### 遇到的艰难与问题
1. **1-vCPU 环境下 `detect` / `capabilities` 重复冷启动耗时高**：在 PVE openEuler 22.03 单核 VM 上冷探测耗时约 4 秒；同时必须严守缓存边界——`validate` / `preflight` / `doctor` 等实时校验命令绝不能缓存，否则会掩盖二进制损坏或运行环境变更。
2. **`root` 执行 `one-install --system` 后普通用户无权访问 FFmpeg**：初测在 openEuler 22.03 上发现 `root` 默认落盘 `/root/.local/share/onemoreffmpeg`，而 `/root` 权限为 `0550 root:root`，导致 `/usr/local/bin/ffmpeg` shim 对 `omf_nosudo` 直接报 `Permission denied`。
3. **PVE 复测抓出 `client` 侧 CBOR / CBOR-Seq 输出漏网之鱼**：`client call`、`client ping` 与 `client exec` 在 `--output-format cbor` / `cbor-seq` 下曾直接回退输出 JSON（首字节 `0x7b`），未真正编码为 RFC 8949 / RFC 8742 二进制。
4. **Shell 探测边界与 `--output-format` / `--compact` 易混淆**：部分环境下 `/bin/sh` 软链指向 `bash` 或存在 `cmd`，需要严格进程树识别并明确拒绝 `sh`/`cmd`；同时 `--output-format`（协议）、`--detail`（语义档位）与 `--compact`（面向 `jq`/`jid` 的单行紧凑 JSON）在帮助文案与文档中需要清晰区分。

### 怎么修的
- **分层缓存与实时边界**：新增 `internal/feature/detect/probe_cache.go`（按二进制指纹与 `mtime` 校验防击穿，纯只读冷探测零写入），实测单核 VM 上 `detect` 热查加速 **192×**、`capabilities` 加速 **71×**；`validate`/`preflight`/`doctor` 保持实时执行并支持 `--no-cache` 强制绕过。
- **Linux/POSIX `--system` FHS 权限闭环**：`internal/infra/paths` 将 POSIX `--system` 默认根目录调整至 `/usr/local/share/onemoreffmpeg`（`ONE_MORE_FFMPEG_HOME` 仍优先覆盖），发布链路自动设为 `0755`、私有元数据目录保持 `0750`、绝不修改 `/root` 权限；在 openEuler 22.03 上验证 `omf_nosudo` 跨用户运行全命令 100% 通过。
- **全面移除 `GITHUB_TOKEN` / `GH_TOKEN` 透传、收紧 Shell 探测并修复 `client` CBOR/CBOR-Seq**：彻底删除 GitHub Token 环境变量读取逻辑（限流提示 `OMF-E3006` 稍后重试）；严格拒绝 `cmd`/`sh` 返回 `OMF-E7005`；修复 `internal/cli/client.go` 的 `writeClientJSONOrCBOR` 同时覆盖 `cbor` 与 `cbor-seq` 并复用至 `emitRawJSON`；更新帮助文案、重新生成 `CLI_REFERENCE.md` / man 页并完成全站文档审计对齐至 `v1.4.0` 正式版。

### 想骂 / 看啥不爽
- **真机 / 虚拟机复测永远值回票价**：单元测试全绿不代表多用户 Linux 权限和管道二进制流没坑——PVE 单核 openEuler VM 一轮三账号实测直接挖出 `/root` `0550` 跨用户权限问题，第二轮复测又顺手把 `client call --output-format cbor-seq` 吐 JSON 的暗雷踩爆，发 `v1.4.0` 正式版心里踏实多了！

---

## v1.4.1 — 修复 check-args 自相矛盾容器建议、新增 --verify-decode 解码回环与恢复 preflight auto 默认档

### 遇到的艰难与问题
1. **`check-args` 遇 `-c:v rv20 -f matroska` 竟反手推荐 `.mkv / -f matroska`**：旧版 `diagnoseProbeStderr` 对所有 `format_codec_mismatch` 写死了一句推荐 `.mkv / -f matroska`，遇到本来就在用 Matroska 却报错的编码器（如 RealVideo `rv20`）直接自相矛盾。
2. **「封装退出码 0 但根本解不回来」的伪成功盲区**：像 `ffmpeg -i in.mp4 -c:v rv20 -f avi out.avi`，FFmpeg 编码写盘能退出 0，但 AVI 容器里缺合法 FourCC/extradata，真拿去解码直接崩；只看编码探针退出码会误判为 `valid=true`。
3. **裸跑 `preflight` 返回 `OMF-E7001` 体验割裂**：实际用户和上层工具调用 `one-more-ffmpeg preflight` 或 Connect-RPC `Preflight{}` 时普遍期望零参数就能先跑出一份“硬件 + 常用软编基线”的快速体检，而且 `pkg/rpcclient.PreflightParams` 当时还缺了 `Scope` 和 `All` 字段。

### 怎么修的
- **动态容器建议引擎（`probe_verify.go`）**：提取显式 `-f <muxer>` 与输出后缀，建立常见编码器到原生容器的映射（`rv10`/`rv20`→`rm`、`wmv1`/`wmv2`→`asf`、`flv`→`flv` 等），遇到已是 Matroska 时绝不再推 `.mkv`，并自动生成替换 `-f` 与扩展名的 `suggested_command`；同时用 `decodeVerifyInput` 结构体收口参数数量，一次性通过 AST `code_health_test`（8 参数上限）门禁。
- **可选两段式解码回环（`--verify-decode` / MCP `verify_decode`）**：编码探针退出 0 后对落盘临时文件追加 `ffmpeg -hide_banner -loglevel error -xerror -i <outFile> -f null -` 校验，拦截空文件与回读失败并产出 `decode_roundtrip_failed`；对 `null`/`md5`/`pcm_*` 等 sink 自动标 `skipped`，同步贯通 `contractv2` 与 `--where`（`decode_status` / `decode_duration_ms`）。
- **按方案 B 恢复 `preflight --scope auto` 为零参数默认**：恢复 `auto` 预设（硬件全量 + 10 个常用软编基线，极简 FFmpeg 回退最多 4 个非实验编码器），缓存键升至 `preflight-v10`，保留裸 `--format <fmt>` 的 `OMF-E7001` 护栏，补齐 `pkg/rpcclient.PreflightParams` 的 `Scope`/`All` 与服务端安全校验，并在 Windows 11 与 WSL2 Arch Linux（`-race` + 真实 FFmpeg + E2E）双平台实测闭环。

### 想骂 / 看啥不爽
- **RealVideo `rv20` 塞进 AVI 能 exit 0 却解不出来，FFmpeg 真是“写的时候笑嘻嘻，读的时候报错急”！** 还好 `--verify-decode` 做成可选开关，既不拖慢默认静态+编码探针速度，又能在需要严格验证容器可播性时一抓一个准。

---

## v1.4.2 — NDJSON RPC 全链路、QUIC/HTTP/3/h2c 强化、HTTP/1.1 正式弃用与双向 32 并发压测

### 遇到的艰难与问题
1. **RPC 侧 NDJSON 线编码与原生流缺位，且 `DecodeStream` 暗藏整包读取**：原先 Connect-RPC v2 仅注册了 `json` / `cbor` 两种线编码，外部 HTTP 调用方无法通过 `Accept: application/x-ndjson` 直接消费逐帧刷盘的原始 NDJSON 流；同时 `contractv2.DecodeStream(FormatNDJSON)` 内部用了 `io.ReadAll`，并非真正增量解码。
2. **明文 `http://` 与本机 IPC 实际落回 HTTP/1.1，且严格协议端点丢失前缀**：未拆出独立 `h2c` 传输时 Go 客户端默认走 HTTP/1.1；引入 `quic://` / `h3://` / `h2c://` 后，`--ready-file` 一度硬编码输出 `https://`/`http://`，丢失严格协议前缀。
3. **两处潜伏的跨平台测试陷阱**：WSL2 宿主机挂了 `HTTPS_PROXY` 时，Go 标准库 `http.ProxyFromEnvironment` 的全局 `sync.Once` 缓存污染了 `ALL_PROXY` 测试；宿主机装有两份 FFmpeg 时，`test_where_experimental_e2e.py` 未传 `--installation-id` 触发 `OMF-E7001`。

### 怎么修的
- **NDJSON 端到端补全**：在 `pkg/rpcclient` 新增 `CodecNDJSON`（`application/ndjson` / `application/connect+ndjson`），在 `internal/rpc/server_ndjson.go` 落地 `Accept: application/x-ndjson` 逐帧 `json.MarshalWrite` + `http.Flusher` 直出流（含受限 gzip 解压、413 限流、`Connect-Timeout-Ms` 与 `ExecStream` 非零退出兜底错误帧），并将 `contractv2.DecodeStream(FormatNDJSON)` 改为 `bufio.Reader` 增量解码。
- **QUIC / HTTP/3 / `h2c` 强化与 HTTP/1.1 弃用（`OMF-W1009`）**：新增 `h3://` / `quic://` / `h2c://` 严格端点并保留绑定前缀；拆分 `server_listen.go`、`transport_h2c.go`、`transport_tls.go` 使全仓文件保持 `< 450` 行；明文与本机 IPC 优先协商 `h2c`；为 HTTP/1.1 注册 `OMF-W1009` 警告码、标准 `Deprecation`/`Warning`/`X-OMF-Deprecated-Protocol` 响应头与 `--disable-http1` 开关。
- **依赖升级、根因修复与全量双端验证**：升级 `go-pretty/v6 v6.10.0`、`tidwall/pretty v1.4.0`、`rumdl>=0.4.4`、`hypothesis>=6.177.4`；将 `netpolicy.ProxyFromEnvironment` 切换至 `httpproxy.FromEnvironment()` 消除全局缓存污染；完成 Windows 11 ↔ WSL2 Arch Linux 双向 32 并发风暴压测（`h3` 最高 `840.8 req/s`、`h2c` `769.2 req/s`、`-race` 0 竞态）、51 包单测、5 项 Fuzz、17 模块 Python E2E（102 passed）与全站文档逐篇审计。

### 想骂 / 看啥不爽
- **Go 标准库 `http.ProxyFromEnvironment` 的隐藏 `sync.Once` 真是经典老坑**：单测里明明用 `t.Setenv("HTTPS_PROXY", "")` 清了环境，结果只要进程启动时宿主机带了代理变量，整个测试进程都会死死记住旧代理，换 `x/net/http/httpproxy` 才算彻底清爽！

---

## v1.4.3 — Connect-RPC v2 17 接口扩容、Bearer 鉴权、MCP 12 工具全对齐与跨 OS 双向全链路验证

### 遇到的艰难与问题
1. **下游调用 `pkg/rpcclient` 发现多处“补齐后才丝滑”的缺口**：原先 Connect-RPC v2 仅暴露 11 个接口，下游（如 CodecPilot）调 `validate`/`topic`/`common-args`/`inspect`/`batch`/`check-args` 仍需绕道 `Exec`；且 `Ping` 接口直接传空字符串给 `pingPayload("")`，导致外部 RPC 客户端拿到空的 `http_protocol` 字段（而 `/healthz` 是有值的）。
2. **MCP stdio 仅有 7 个工具，AI Agent 查 `version`/`validate`/`common-args`/`inspect`/`batch` 能力不对称**：大模型在复杂命令排错时无法通过一次 `ffmpeg_capabilities_batch` 并发查完多组能力，也无法做只读 `ffmpeg_validate`。
3. **跨 OS（Win11 ↔ WSL2）双向压测中的实机细节**：宿主机同时存在两份 FFmpeg（官方受管 + PATH 历史版）时，未指定 `installation_id` 会严格触发 `OMF-E7001` 消歧提示；`--disable-http1` 下如果客户端未开启 H2 ALPN，TLS 握手即被直接拒绝，验证了协议封锁确实生效。

### 怎么修的
- **Connect-RPC v2 扩至 17 接口 + Bearer 鉴权 + 公开 SDK 增强**：补齐 6 个引擎直驱强类型接口与全量参数透传，落地常量时间 Bearer Token 鉴权（`--auth-token` / `OMF_RPC_TOKEN`，`/healthz` 保持免鉴权并暴露 `auth_required`）与 `X-Request-Id` 透传/生成，在 `server_http.go` 中间件透传 `r.Proto` 修复 `/omf.v2.Service/Ping` 的 `http_protocol` 回传，并为 `pkg/rpcclient` 补齐 `WaitReadyFile`、泛型 `DecodeData[T]`/`DecodeEnvelope[T]`/`DecodeStreamFrame`、`StreamRawNDJSON` 与 `OnDeprecation`。
- **MCP stdio 扩至 12 严格只读工具**：新增 `ffmpeg_version`、`ffmpeg_validate`、`ffmpeg_capabilities_common_args`、`ffmpeg_capabilities_inspect`、`ffmpeg_capabilities_batch`，补齐 `no_cache`/`refresh`/`limit`/`cursor` 与 `static_only` 下 `verify_decode` 护栏，增加严格控制字符与上限校验（batch `<=32`、inspect `<=64`）和 `FuzzMCPToolInputValidation`。
- **端到端实机验证**：独立外部 Go 模块模拟下游调用 + 真实 Python/Go MCP SDK 客户端接入，跑通 Windows 11 ↔ WSL2 Arch Linux（含 `-race` 服务端 0 竞态）8 组双向跨 OS 全协议场景、本地 Pipe/UDS `0600`、221 项 pytest E2E、14 项 Robot、5 项 Bats 与四平台交叉编译。

### 想骂 / 看啥不爽
- **`/healthz` 乖乖传了 `r.Proto`，偏偏 `/omf.v2.Service/Ping` 顺手传了个 `""`！** 要不是写了个独立的外部下游模拟器直接盯 `PingResult.HTTPProtocol`，光靠 CLI 里的兜底回退（`res.HTTPProtocol = c.NegotiatedProtocol()`）根本看不出服务端回传漏了这个字段！

---

## v1.4.4 — 统一 RPC 前缀、零弃用 RFC 7540 `Upgrade: h2c` 自动升级与全栈 `x86-64-v2 + AVX` 强制 SIMD

### 遇到的艰难与问题
1. **`golang.org/x/net/http2/h2c` 与 `x/net/http2.Server` 全员已被标记 `Deprecated`**：想实现“客户端发起的 HTTP/1.1 请求自动转换为 `h2c`”，翻开 `go doc` 一看——`x/net/http2/h2c` 和 `x/net/http2.ServeConnOpts` 都已弃用，而 Go 1.27 标准库 `net/http` `SetUnencryptedHTTP2(true)` 原生只认 Prior-Knowledge 魔数 `PRI * HTTP/2.0`，不处理 RFC 7540 §3.2 的 `Upgrade: h2c` 握手。
2. **老牌 SIMD 仓库很多已经停更，且 Go 没有 `GOAMD64=v2+avx` 档位**：核查 `minio/sha256-simd` 与 `minio/simdjson-go` 发现最后发版都停在 2023 年；而 Go 编译器 `GOAMD64` 只有 `v1`/`v2`/`v3`/`v4` 四档，想精确守住 `x86-64-v2 + AVX`（不误杀仅含 AVX 的 Sandy/Ivy Bridge，同时绝不允许无 AVX 老 CPU 编译或启动），必须把编译门禁、启动期 `init()` 检测和热路径向量内核拆得清清楚楚。
3. **Go 1.27 `GOEXPERIMENT=simd`（`simd/archsimd`）在 AMD64 与 ARM64 上方法集有细微差异**：`amd64` 上 `Mask8x16` 有 `ToBits()`，而 `arm64` 上需通过 `Masked()` + `Store()` 落地，交叉编译一眼就揪出差异。

### 怎么修的
- **零弃用包落地 RFC 7540 HTTP/1.1 → `h2c` 自动升级（`internal/rpc/server_h2c_upgrade.go`）**：基于 Go 1.27 原生 `net/http` + 未弃用的 `golang.org/x/net/http2/hpack`，通过共享 `chanListener` + `prefixConn` 将带 `Upgrade: h2c` / `HTTP2-Settings` 的 HTTP/1.1 连接在回复 `101 Switching Protocols` 后无缝合成 Stream 1 并交由原生 `SetUnencryptedHTTP2(true)` 服务端处理；纯 HTTP/1.1 请求继续保留兼容并附带 `OMF-W1009` + `Upgrade: h2c` 提示头。
- **统一 RPC 端点前缀与 `http_url`**：规范前缀收敛为 `https://`、`quic://`、`http://`，`ReadyInfo` / `PingResult` 输出 Postman/浏览器可直接读取的 `http_url`，旧别名 `h3://`/`h2://`/`h2c://` 自动归一化并输出 `OMF-W1010`。
- **全栈 `x86-64-v2 + AVX` + `GOEXPERIMENT=simd` + 活跃库 + Plan 9 汇编**：新增零内部依赖的 `internal/infra/simd`（编译强制 `GOAMD64=v2` + `GOEXPERIMENT=simd`，启动期 `init()` 与 `pkg/rpcclient` 硬阻断缺 AVX/v2 的 CPU），组合 Go 1.27 `simd/archsimd`（AMD64 AVX/AVX2 + ARM64 NEON）、Plan 9 SSE4.2/AVX 汇编（`CRC32Q`、`POPCNTQ`、`VPCMPEQB`/`VPMOVMSKB`）与持续维护的 `bytedance/sonic v1.16.0` 接入缓存、能力解析、NDJSON 校验、MCP 消毒与 `doctor`。
- **真机局域网 Ubuntu 22.04.5（Haswell i5-4690K）全量压测与两枚真实 TLS Bug 修复**：在内网 VM 跑通 52 包 `-race`、222 pytest + 14 Robot + 5 Bats、真实 FFmpeg + 12 MCP 工具 + 3 只读 MCP 资源及 4,000 次 `oha` 跨机压测（8,406–13,200 req/s）；顺手揪出并修复 `--tls-self-signed` 通配符 `0.0.0.0` 漏填宿主机局域网 IP SAN 与 `-5m` `NotBefore` 扛不住 Windows/Linux 8 小时 RTC 时差两个硬核实战坑（现已改为自动枚举宿主机网卡 IP + `-24h` 宽容窗口），并在 `pkg/rpcclient` 落地 `DiscoverCapabilities` 动态自适配与 `ExpectedTLSFingerprint` 常量时间 SHA-256 证书指纹固定。

### 想骂 / 看啥不爽
- **Go 1.27 把 `x/net/http2/h2c` 全家标 `Deprecated` 了，结果 `net/http` 自己还没把 RFC 7540 `Upgrade: h2c` 收进标准库！** 还好靠 `prefixConn` + `hpack` + Go 1.27 原生 `SetUnencryptedHTTP2(true)` 优雅接通，一行弃用 API 都没碰。

---

## v1.4.12 — 分页计数守恒、`check-args` 1:1 多轨合成探针、`DetectParams` 独立拆分、MCP `X-OMF-Default-*` 与 4 轮对抗安全审计

### 遇到的艰难与问题
1. **旧版 `check-args` 对无真实输入命令展开成 2 个独立 `lavfi` 输入，导致多轨 `-filter_complex`（如 `[0:v][0:s:0]overlay`）与负向 `-map -0:a` 全线索引错位**：原先把缺失的 `-i in.mp4` 拆成视频+音频两个 `-f lavfi` 输入后，原来指向 `0:a` 或 `0:s:0` 的流索引瞬间漂移，根本测不准复杂滤镜链。
2. **安全边界藏在细节的角落里**：4 轮零上下文对抗 diff 审查连续挖出几个极刁钻的边缘绕过——FFmpeg 7+ 新增了 `-/<opt>` 从文件读取选项值的语法；Windows 下混合斜杠 `\/` 与 `/\` 也能触发 UNC/NTLM 探测；RPC `Exec` 里如果把值跳过判定写得过宽，攻击者可用单横线 `-dir` 跳过参数检查器再由 `urfave/cli` 吃掉后面的 `--output-file` 或 UNC `--dir`；滤镜链中段 `,` 分隔节点的 `[0:s:0]` 也会漏检字幕需求。
3. **能力列表 0 命中时 `total` 被 `omitzero` 静默吞掉、且 `detect` 把受管安装混在 `common_dir` 里**：下游（如 AI Agent 与桌面端）拿到过滤后 0 命中响应时分不清是“未返回”还是“真为 0”，也不知道原始总量是多少；宿主机多 FFmpeg 场景下也没法单独关闭受管发现或开启便携隔离。

### 怎么修的
- **契约与分页守恒**：`CapabilityListView.Total` 取消 `omitzero` 并新增 `total_unfiltered`（兼容旧 `list-v2` 缓存自动归一化），`CapabilityCheckArgsView` 分页保持 `total == valid + invalid` 并双写 `next_cursor`，抽出独立 `internal/cli/render/human_capabilities.go`。
- **引号感知滤镜拓扑 + 1:1 单文件多轨合成探针**：新增 `filtergraph_topology.go` 与 `probe_synth.go`，完整解析 `;` 多链、`,` 链内中段节点、`openOutputs`/`pendingInputs` pad 遮蔽与负向 `-map -0:a`；用 `singleflight` + 原子 `os.Rename` 按批次复用单文件多轨 `.mkv`（`v:0`+`a:0`+按 `--probe-subtitle auto|none|text|bitmap` 自动/显式合成 SRT/PGS `s:0`），并透明输出 5 态 `probe_input_mode`。
- **`detect` 解耦、RPC `DetectParams` 与远程 MCP 增强**：独立出 `source: "managed"` 与 `--no-managed`/`--isolated`/`OMF_ISOLATED`；将 RPC `Detect` 拆分为独立强类型 `DetectParams`（`server_typed_detect.go`）；CLI 补齐 `--` 后误放 OMF 标志返回 `OMF-E7001`；MCP Streamable HTTP 新增单请求 `X-OMF-Default-*` Header 覆写（`header_target.go`）、显式绑定局域网 IP 自动放行 Host 校验及 `default_target_configured`/`default_target_kind` 可观测字段。
- **纵深安全加固、Debian 12.15 实机排雷与全栈依赖追新**：封死 FFmpeg 7+ `-/<opt>`、`-filter_complex_script`、混合斜杠 UNC（`\/`/`/\`）、RPC `Exec` 精确双横线值判定防走私与 `TrimSpace` 前控制字符拦截；在 Debian 12.15 真机全量 `-race` 跑出历史 `--system` 将 `/etc/fish` 建为 `0750` 导致非 root dry-run `stat` 报 `OMF-E5009` 的真实 Linux 权限坑，随手补齐 FHS 系统目录 `0755` 与系统级 dry-run 权限安全降级；全栈 Go / Python / 文档依赖升级至 0 过期，并清理全站手册过时表述（596 参数槽位、规范 RPC 前缀与自签证书通配 SAN 实况）。

### 想骂 / 看啥不爽
- **FFmpeg 7+ 居然悄悄加了 `-/<option> <file>` 这种“斜杠插在横线后面从本地文件读参数”的神奇语法！** 要不是对抗审计专门盯着 FFmpeg 新版解析器抠细节，谁能想到 `-vcodec` 变成 `-/vcodec /etc/passwd` 就能绕过常规参数名白名单去读宿主机文件！

---

## v1.4.13 — FFmpeg 7.1+/8.x 数组型 `AVOption`、BT.709 合成探针、`rpc-header-target` 与 `pkg/rpcclient` 全量对齐

### 遇到的艰难与问题
1. **FFmpeg 7.1+/8.x 把 `aformat` / `buffersink` 的选项类型改成了 `[<int>     ]` 数组语法，旧正则直接漏光**：下游真实联调发现在 FFmpeg 8.1 上查 `filter=aformat` 竟然解析出 0 个选项，连带导致 `inspect` 和 `check-args` 把合法的 `-af "aformat=channel_layouts=7.1|5.1"` 误判成未知参数。
2. **`testsrc2` 合成视频没有色彩元数据，`zscale` HDR→SDR 和 `colorspace` 滤镜一跑就撞 `code 3074`**：因为合成 `.mkv` 里没标 `bt709` 色彩空间，真实 FFmpeg 看到 `unknown` primaries 直接拒绝做色调映射，还被旧诊断归类成了模糊报错。
3. **Connect-RPC 端与 MCP / `pkg/rpcclient` 存在三处细节错位**：`CapabilitiesCheckArgs` 误用了 `maxRPCWhereExprLen`（1024 B）导致长滤镜链转码命令直接被拒；`pkg/rpcclient` 的 `CallRaw` 映射表漏了 `CapabilitiesOptions`/`CapabilitiesProfile` 导致 CBOR 走泛型失败；MCP 已经支持了 `X-OMF-Default-*` Header 目标覆写，但 Connect-RPC 还没补齐，且 `connectinprocess` 这种自定义 `ConnectTransport` 上下文如果直接往调用方 `CallInfo` 里写头还会跨调用串味。

### 怎么修的
- **数组型 `AVOption` + 缓存升级**：重写 `helpAVOptionDashRe`/`helpAVOptionBareRe` 平衡匹配 `<type>` 与 `[<type>]`（`normalizeHelpOptionType` 自动压缩内部空白填充），缓存版本升至 `capability-commands-v10` 实现自动失效。
- **BT.709 合成探针 + 专用 `colorspace_mismatch`**：给 `probe_synth.go` 合成视频和 `probe.go` 兜底 `lavfi` 全部挂上 `setparams=color_primaries=bt709:color_trc=bt709:colorspace=bt709:range=tv` 及输出色彩标记；抽出 `probe_diag.go` 在 `pixel_format_mismatch` 之前优先识别 `code 3074` / `no path between colorspaces` 输出 `colorspace_mismatch`。
- **RPC / MCP / `pkg/rpcclient` 全面拉齐**：`CapabilitiesCheckArgs` 上限升至 `4096 B`；`serve` 三路径（Connect Unary / Stream / 原始 NDJSON）全量落地 `rpc-header-target`（`401` 先于 `400`、`Exec` 标志感知扫描防误伤 `--match --`、补封 `--generate-shell-completion`）；`pkg/rpcclient` 补齐 17/17 Unary CBOR `CallRaw`、`DefaultTarget`/`WithDefaultTarget`/`WithRequestID` 与子上下文非变异隔离；`internal/rpc.Client` 完整实现 `TypedCaller`；MCP `omf://server/info` 补齐 `resource_count` 与 `header_target_headers`。
- **全新 openSUSE Leap 16.1 真机 VM 实测**：从零装好 `go1.27.5` / `gcc 15.3` / 发行版原生 `ffmpeg-7 7.1.5`（含 `libzimg2`/`zscale`），实机验证真实 FFmpeg 7.1.5、Go `-race`、Python E2E 与 Windows 11 → Leap 16.1 跨机 HTTP/3 + CBOR + Streamable HTTP MCP 全链路通过。

### 想骂 / 看啥不爽
- **FFmpeg 的 `-h filter=aformat` 居然在方括号里塞了 5 个尾部空格打成 `[<int>     ]` 来对齐列宽！** 要不是顺手看了真实 FFmpeg 8.1 原文输出，按常规写 `\[<[^>]+>\]` 直接又要漏掉一半选项。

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
