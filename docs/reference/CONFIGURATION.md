# OneMoreFFmpeg TOML 配置参考（已废弃 / `onemoreffmpeg.config/v1`）

> **废弃公告（`v1.4.0-pre4` 起）**：TOML 配置文件功能（`--config` / `-c` 与 `<data-root>/config.toml`）现已标记为 **`[DEPRECATED]`**，**计划在下一个预览版中正式移除**，并在未来版本中以全新设计重新引入。过渡期间请优先使用 CLI 参数与环境变量（`ONE_MORE_FFMPEG_PROXY`、`ONE_MORE_FFMPEG_GITHUB_MIRROR`、`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`、`OMF_DISABLE_HTTP3`、`OMF_SMB_*`）。
>
> **文档定位**：TOML 1.1 配置项参考（已废弃，将于下一预览版移除） · **适用版本**：`v1.3.x`（`v1.4.0-pre4` 过渡保留） · **配置模板**：仓库根目录 `config.example.toml`

## 1. 配置文件发现与覆盖优先级

OneMoreFFmpeg 采用**零配置启动**原则：找不到默认配置文件时静默使用内置默认值，不会在启动时刷屏提示。

1. **文件加载顺序**：
   - 显式传入 `--config <PATH>` / `-c <PATH>`（路径不存在、不可读或为目录时返回 `OMF-E7007`）；
   - 否则若 `<data-root>/config.toml` 存在则自动加载（不存在不报错）；
   - 均不存在时使用内置默认值。
2. **字段生效优先级（高 → 低）**：
   1. 显式 CLI 标志（例如 `--proxy`、`--log-level`、`--verify-play`、`--compact=false`）
   2. 对应环境变量（`ONE_MORE_FFMPEG_PROXY`、`ONE_MORE_FFMPEG_GITHUB_MIRROR`、`OMF_DISABLE_HTTP3`、`OMF_SMB_MAX_RTT_MS`、`OMF_SMB_MAX_JITTER_MS`、`OMF_SMB_MIN_MBPS`、`HTTP_PROXY`/`HTTPS_PROXY`/`ALL_PROXY`/`NO_PROXY`）
   3. `config.toml` 中的配置值
   4. 内置默认值
3. **严格校验与安全边界**：
   - 语法为 TOML 1.1，文件上限 `1 MiB`，`schema = "onemoreffmpeg.config/v1"` 必填（缺失或不匹配返回 `OMF-E7003`）；
   - 启用严格未知键检查：任何未定义字段返回 `OMF-E7004`；类型或范围越界返回 `OMF-E7005`；
   - `--allow-nonfree` 属于许可证与安全边界，**禁止**写入 `config.toml`，必须每次通过 CLI 显式传入。

---

## 2. 配置节完整说明

### `[log]` — 日志与可复现命令追踪（仅写 `stderr`）

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `level` | string | `"info"` | `error` \| `warn` \| `info` \| `debug` \| `trace`；设为 `debug`/`trace` 时在 `stderr` 打印完整可复现的 `ffmpeg`/`ffprobe`/`ffplay` 与硬件/SMB 探针命令（含缓存命中阶段） |
| `json` | bool | `false` | `true` 使用 `slog` JSON handler；`false` 使用 `tint` 人类可读文本 |
| `color` | string | `"auto"` | `auto` \| `always` \| `never` |

### `[output]` — 输出格式默认项

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `compact` | bool | `false` | `true` 时默认启用紧凑无空行输出（等同全局 `--compact`，便于对接 `ripgrep`/`awk`）；CLI `--compact=false` 可临时关闭 |

### `[network]` — 网络传输、代理、镜像与 HTTP/3

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `timeout` | duration | `"30s"` | 单次连接/TLS/响应头超时（`>0` 且 `<= 5m`；大文件下载不限制总 body 时长） |
| `max_attempts` | int | `3` | 幂等 `GET`/`HEAD` 总尝试次数（含首次，`1..10`） |
| `github_api` | string | `"https://api.github.com"` | 须为 `https://`（仅允许 `localhost`/`127.0.0.1`/`::1` 回环 `http://` 用于本地测试） |
| `proxy` | string | `""` | `http://`/`https://`/`socks5://`/`socks5h://`；留空时继承系统代理环境变量 |
| `github_mirror` | string | `"auto"` | `auto`（直连失败自动回退动态镜像测速池）\| `fast`（优先动态测速最快节点）\| `off` \| 逗号分隔的 `https://` 镜像前缀 |
| `ca_path` | string | `""` | 私密 CA PEM 证书包路径（透传至 `resolve`/`download`/`install`/`upgrade`/`update`） |
| `http3` | bool | `true` | 直连 HTTPS 优先尝试 HTTP/3（QUIC）并在失败时自动回退 HTTP/2 / HTTP/1.1；环境变量 `OMF_DISABLE_HTTP3=1` 始终优先生效 |

### `[download]` — 资产下载限制

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `max_bytes` | int64 | `536870912` (512 MiB) | 单个资产硬上限（`1 .. 8589934592` / 8 GiB） |
| `max_redirects` | int | `5` | 允许跟踪的重定向次数（`0..20`） |
| `dir` | string | `""` | 留空使用 `<data-root>/downloads`；非空须为绝对路径 |
| `min_speed_kib` | int64 | `512` | 持续下载速率低于该阈值（KiB/s）时自动保留 `.part` 切换下一镜像并 HTTP `Range` 续传；全部镜像均低速时告警继续完成；`0` 关闭慢速切换（范围 `0..1048576`，CLI `--min-speed` 优先） |

### `[cache]` — 能力探测与预检磁盘缓存

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `dir` | string | `""` | 留空使用 `<data-root>/cache`；非空须为绝对路径（CLI `--cache-dir` 优先） |
| `enabled` | bool | `true` | `false` 时默认关闭能力与预检缓存（等同 `--no-cache`） |

### `[capabilities]` — 能力探测与并发参数校验

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `probe_timeout` | duration | `""` | 覆盖单条 FFmpeg 探测超时（非空时须在 `1s..5m`；留空使用内置默认） |
| `concurrency` | int | `0` | `capabilities check-args` 最大并发数（`0` = 自动 `min(CPU, 8)`；范围 `0..32`） |

### `[preflight]` — 短链预检默认参数

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `timeout` | duration | `"8s"` | 单条短链探针超时（`1s..2m`；CLI `--probe-timeout` 优先） |
| `max_parallel` | int | `0` | 最大并发探针数（`0` = 自动 `clamp(CPU, 4..10)`；范围 `0..32`） |
| `verify_play` | bool | `false` | `true` 时默认启用无头 `ffplay` 实播校验（等同 `--verify-play`） |
| `subtitle_mode` | string | `"soft"` | `soft` \| `burn` \| `both` \| `none` |
| `subtitle_format` | string | `"auto"` | `auto` \| `srt` \| `ass` \| `vtt` \| `pgs` \| `dvdsub` \| `dvbsub` |
| `chunk_size_mib` | int | `4` | SMB/大文件 `--input` 分片读取块大小（`1..64` MiB） |
| `no_hardware` | bool | `false` | `true` 时默认跳过主机硬件画像探测（等同 `--no-hardware`） |

### `[preflight.smb]` — SMB2/SMB3 网络质量门禁阈值

> 注意：无论阈值如何调整，SMB1 协议、未认证 Guest 会话与未挂载 `smb://` 始终被硬拦截。优先级：`--smb-*` > `OMF_SMB_*` > `[preflight.smb]` > 内置默认值。

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `max_rtt_ms` | float | `150` | 允许的最大 P95 探测延迟（ms，须 `>= 0`；`0` 使用默认 150） |
| `max_jitter_ms` | float | `80` | 允许的最大 RFC 样本间抖动（ms，须 `>= 0`；`0` 使用默认 80） |
| `min_mbps` | float | `5` | 要求的最低顺序读吞吐（MiB/s，须 `>= 0`；`0` 使用默认 5） |

### `[update]` — CLI 自更新默认策略

| 键名 | 类型 | 默认值 | 允许范围 / 说明 |
|---|---|---|---|
| `channel` | string | `""` | `""`（自动：正式版跟踪正式版，预览版跟踪预览版+正式版）\| `"stable"` \| `"prerelease"` |
| `refresh_completions` | bool | `true` | `update --apply` 成功后是否自动刷新已安装的 Shell 自动补全（CLI `--no-completion-refresh` 优先） |
