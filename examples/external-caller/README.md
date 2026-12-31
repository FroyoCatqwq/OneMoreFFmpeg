# 外部调用示例

> **文档定位**：下游程序调用 OneMoreFFmpeg CLI 的最小可运行示例 · **契约版本**：`v1.4.12`（`omf.*/v2`，`--output-format json|ndjson|cbor|cbor-seq`） · **集成规范**：[`docs/guides/INTEGRATION.md`](../../docs/guides/INTEGRATION.md)

下游项目应通过**调用 CLI 可执行文件 + `--output-format json`** 集成 OneMoreFFmpeg，不直接 import Go 内部包。本目录提供两种零第三方依赖的参考脚本：

- [`call_omf.py`](call_omf.py) — Python 3（仅标准库）
- [`call_omf.ps1`](call_omf.ps1) — PowerShell 7

## 快速运行

```bash
OMF_BINARY=/path/to/one-more-ffmpeg python call_omf.py
```

```powershell
$env:OMF_BINARY = "C:\path\one-more-ffmpeg.exe"; ./call_omf.ps1
```

## 核心约定速览

- 始终传 `--output-format json`（需要完整字段时加 `--detail full`）：stdout 仅输出 `omf.<domain>/v2` 或 `omf.error/v2`，日志与进度仅走 stderr；
- 按退出码（`0` 成功 / `2` 用法与契约错误 / `1` 运行期错误 / `130` 取消）及错误 `error.code` 分支，勿解析人类文本；
- 推荐序列：`version --output-format json` → `doctor --output-format json --detail full`（检查 `data.healthy`）→ `detect --output-format json --detail full` → `capabilities --dir <root> --only encoders --no-cache --output-format json`。

完整契约细则与只读/写入语义见 [`INTEGRATION.md`](../../docs/guides/INTEGRATION.md)、
[`CLI_SCHEMA.md`](../../docs/reference/CLI_SCHEMA.md) 与 [`ERROR_CODES.md`](../../docs/reference/ERROR_CODES.md)。
