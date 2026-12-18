# 外部集成指南

> **文档定位**：下游程序调用 OneMoreFFmpeg CLI 的契约速查 · **契约版本**：`/v1`（23 命令 / 24 Schema） · **详细规范**：[`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md) · [`ERROR_CODES.md`](../reference/ERROR_CODES.md)

下游项目（如 **LiveArchiveEncoder / LiveArchiveEncoder-VideoDamage**）应通过**调用 CLI 可执行文件**集成 OneMoreFFmpeg，而非 import Go 内部包。

完整可运行示例见 [`examples/external-caller/`](../../examples/external-caller/)（[`call_omf.py`](../../examples/external-caller/call_omf.py) / [`call_omf.ps1`](../../examples/external-caller/call_omf.ps1)）：

```bash
OMF_BINARY=/path/to/one-more-ffmpeg python examples/external-caller/call_omf.py
```

## 1. 必须遵守的契约要点

1. **始终传 `--json`**：
   - stdout 仅输出单个 JSON 信封——成功为 `onemoreffmpeg.result/v1`（`{schema, ok:true, command, data:{schema,...}}`），
     失败为 `onemoreffmpeg.error/v1`（`{schema, ok:false, code, message, details, cause?}`）；
   - 日志与进度条仅写 stderr（`--json` 下默认不渲染动画，不污染 stdout）。
2. **按退出码与 `code` 分支**：`0` 成功 / `2` 用法与契约错误 / `1` 运行期错误 / `130` 取消；切勿解析人类可读文本。
3. **只读与写入语义**：
   - **严格只读**：
     - `version`、`detect`、`validate`、`provider list`、`resolve`、`doctor`、`env status`、`journal list`、`hardware`、`update`（默认检查）；
     - `capabilities` 与 `preflight` 传 `--no-cache` 时严格只读。
   - **默认 dry-run（需 `--apply`）**：`install`、`uninstall`、`env set|unset|rollback`、`journal rollback`、`provider add`、`update`（另提供 `--recover`）。
   - **直接生效（支持 `--dry-run`）**：`upgrade`（支持 `--check`/`--save-old`）、`one-install` / `one-uninstall`；`download` 直接写下载缓存。
   - **纯文本命令**：`completion` 不支持 `--json`（传入返回 `OMF-E1001`）。
4. **`doctor` 退出码**：默认即便 `data.healthy=false` 也返回 `0`；需健康状态驱动退出码时加 `--strict`。
5. **自更新协作**：`update --json` 返回 `onemoreffmpeg.update/v1`（含 `update_available`、`latest_version`、`changelog_url`、`release_url`），下游可据此提示用户，是否执行 `update --apply` 交由用户决定。

## 2. 推荐调用序列

```text
version --json                                                # 1. 确认二进制可用与版本
doctor --json                                                 # 2. 检查 data.healthy；异常时提示用户安装或修复环境
detect --json                                                 # 3. 获取 installation.root_dir
capabilities --dir <root> --only encoders --no-cache --json   # 4. 读取编码器等能力用于决策
update --json                                                 # 5. 可选：检查 CLI 更新
```

下游无需了解 `<data-root>` 布局、`current` 指针或 journal 细节；CI 通过 `internal/core/contracts/freeze_test.go` 持续守护命令集、Schema 与退出码冻结。
