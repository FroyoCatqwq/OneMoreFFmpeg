# v1.2.9（2026-12-10，正式版）

唯一受支持版本；CLI JSON 外部契约（20 个命令 / 18 个 `/v1` schema）保持冻结兼容。

## 本次变更

### `capabilities common-args` 常用 FFmpeg 参数精准查询与 `--help-topic` 支持
- **新增 `capabilities common-args <-arg>` 子命令（免 `--` 直接带 `-` 传入）**：
  - 在 `internal/cli/root.go` 与 `internal/cli/capabilities.go` 中为 `capabilities common-args` 增加参数预分拣，用户可直接执行 `capabilities common-args -bufsize`、`capabilities common-args -crf`、`capabilities common-args -c:v`、`capabilities common-args -c`、`capabilities common-args -b:v`、`capabilities common-args -ac` 等查询，不会被命令行解析器误判为未知 flag 或 `--config`；
  - 严格执行**单个带 `-` 参数表达式**校验：未传参数、遗漏前导 `-`（如 `bufsize`）、或传入多参数/含空格复合表达式（如 `-vf yadif`，暂不解析滤镜值）时返回 `OMF-E7001` 并明确提示传入单个以 `-` 开头的具体参数。
- **多源分级检索、流限定符拆解与滤镜局部参数去噪**：
  - 优先查询 `-h long`，若命中编码器/上下文专属参数（如 `-bufsize`、`-crf`、`-preset`、`-probesize`、`-flags`）或码控桥接参数（如 `-b:v`、`-profile`、`-g`）则自动读取带缓存的 `-h full`，按组件 `Section` 分组返回定义、类型、范围/默认值与枚举 `values[]`；
  - 默认自动过滤 `-h full` 中不带前导 `-` 的滤镜局部选项（避免 `bandpass b`、`avectorscope ac` 污染 `-b:v` / `-ac` 等 CLI 参数结果），仅当通过 `--help-topic filter=<name>` 显式限定滤镜作用域时才匹配滤镜内部选项；
  - 自动拆解并解释流限定符（`:v`、`:a:0`、`:s` 等）及常见别名（`-vcodec`↔`-c:v`、`-vf`↔`-filter:v`、`-vb`↔`-b:v`、`-ab`↔`-b:a` 等），按分区映射精准的 `ffmpeg.org` 文档页面与锚点（如 `#Codec-Options`、`#Video-Options`、`#Audio-Options`、`#libx264`）。
- **双向打通 `--help-topic` 查询**：
  - 支持 `capabilities common-args -crf --help-topic encoder=libx264` 将查询限制在指定主题作用域；
  - 支持 `capabilities --help-topic common-args=-bufsize` 与 `capabilities topic common-args=-bufsize` 查询单参数（仅传 `common-args` 未带 `=-<arg>` 时返回 `OMF-E2005` 提示补充具体参数）。
  - JSON 输出复用冻结契约 `onemoreffmpeg.capability-help/v1`，通过可选 `omitempty` 字段（`query`、`normalized_arg`、`stream_specifier`、`stream_target`、`aliases`）完全保持向后兼容。

## 安装

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.9/one-more-ffmpeg-v1.2.9-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.9/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.9-linux-amd64
./one-more-ffmpeg-v1.2.9-linux-amd64 one-install
```

Windows 下载 `one-more-ffmpeg-v1.2.9-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 验证

- **WSL2 Arch Linux（`go test -count=1 ./...`）**：全部 34 个含测试包（含 `cmd/one-more-ffmpeg` 中新增 `common_args.txtar` 脚本测试）通过；
- **竞争检测（`go test -race -count=1`）**：`internal/feature/capabilities`、`internal/cli`、`cmd/one-more-ffmpeg` 通过；
- **Fuzz 与静态检查**：`go vet ./...` 通过；`FuzzValidateHelpTopic`、`FuzzParseList`、`FuzzSafeAssetName`、`FuzzNormalizeJSONInput` 各 5s 无崩溃通过；`golangci-lint run ./...` 在全部新增与改动源码上 0 问题；
- **端到端 E2E 测试**：基于 `dist/one-more-ffmpeg-linux-amd64` 运行 `pytest`（56 通过，2 个网络/Windows 注册表门禁跳过）与 Robot Framework（5/5 通过）；实测真实 FFmpeg 的 `-bufsize`、`-crf`、`-c:v`、`-b:v`、`-ac`、`-pix_fmt`、`-flags`、`-preset`、`--help-topic`；并验证 `dist/one-more-ffmpeg-windows-amd64.exe` 错误契约退出码。
