# OneMoreFFmpeg 完整使用手册（USAGE）

> **文档定位**：按功能域拆分的正式与进阶使用手册 · **适用版本**：`v1.4.0-pre10`（大功能冻结；稳定版 `v1.3.5`）
> **快捷帮助**：`one-more-ffmpeg --usage` · `one-more-ffmpeg <cmd> --usage` · `man ./docs/reference/man/one-more-ffmpeg.1`

> **⚠️ 从 `v1.3` 或更早版本升级/重装到 `v1.4` 提醒**：
> 升级或重装到 `v1.4` 时，**除卸载旧版外，必须彻底清理 OneMoreFFmpeg 数据目录**（Windows：`%LOCALAPPDATA%\OneMoreFFmpeg`；Linux/macOS：`~/.local/share/onemoreffmpeg` 或 `$XDG_DATA_HOME/onemoreffmpeg`），详见 [`MIGRATION.md`](MIGRATION.md)。

---

## 1. 按功能模块查阅详细手册

为了避免长文难以定位，完整手册按 4 大功能域拆分：

| 功能手册 | 覆盖命令与主题 |
|---|---|
| [**1. 安装、升级、环境与事务管理**](usage/INSTALL_UPGRADE_ENV.md) | `one-install` / `one-uninstall` / `install` / `upgrade` / `uninstall` / `--speed-test` / `--overwrite-system-ffmpeg` / `env` / `completion` / `journal` / `doctor` / `update` |
| [**2. 发现校验、下载与渠道管理**](usage/DETECT_AND_PROVIDERS.md) | `detect` / `validate` / `resolve` / `download` / `provider list\|add\|remove`（`official`、`martin-riedl`、`direct`/`directory` 自定义 URL） |
| [**3. 能力探测、硬件画像与短链预检**](usage/CAPABILITIES_HARDWARE_PREFLIGHT.md) | `capabilities`（19 项摘要、15 类单列表、`options`/`common-args`/`topic`/`inspect`/`batch`/`check-args`）、L1/L2 Zstd 缓存、`hardware`、`preflight` |
| [**4. 契约 v2、动态过滤（`--where`）、RPC 与 MCP**](usage/CONTRACT_WHERE_RPC_MCP.md) | `--output-format json\|ndjson\|cbor\|cbor-seq`、`--detail`/`--limit`/`--output-file`、`--where`、`serve` / `client` / `pkg/rpcclient`、`mcp serve` |

---

## 2. 全局通用规则速查

1. **零配置启动**：旧版 `config.toml` 已移除，所有运行参数由 CLI 标志与环境变量控制；仅自定义渠道保存在 `<DataRoot>/providers.toml`。
2. **输出通道严格分离**：stdout 仅承载契约 v2（`omf.*/v2`）结构化数据或人类可读结果；日志（`--log-level info|debug|trace`）与进度条始终写 stderr。
3. **dry-run 安全边界**：常规写操作默认只预览，必须显式 `--apply`；`upgrade`、`one-install`、`one-uninstall`、`completion install|uninstall` 默认生效，可传 `--dry-run` 预览。
4. **DataRoot 位置**：由 `ONE_MORE_FFMPEG_HOME` 控制；未设置时 Windows 为 `%LOCALAPPDATA%\OneMoreFFmpeg`，Linux/macOS 为 `$XDG_DATA_HOME/onemoreffmpeg` 或 `~/.local/share/onemoreffmpeg`。
5. **许可证边界**：`nonfree` 构建必须显式传 `--allow-nonfree` 且仅限本机使用。

---

## 3. 权威契约与参考入口

- 全量命令与自动生成参数表：[`CLI_REFERENCE.md`](../reference/CLI_REFERENCE.md)
- 契约 v2 Schema 与字段定义：[`CLI_SCHEMA.md`](../reference/CLI_SCHEMA.md) · [`WHERE_EXPRESSIONS.md`](../reference/WHERE_EXPRESSIONS.md)
- 错误码与退出码注册表：[`ERROR_CODES.md`](../reference/ERROR_CODES.md)
- 网络通信与 Connect-RPC v2 专篇：[`RPC_AND_NETWORKING.md`](../reference/RPC_AND_NETWORKING.md)
