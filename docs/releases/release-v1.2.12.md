# v1.2.12（2026-12-13，正式版）

唯一受支持版本；CLI JSON 外部契约扩展至 **21 个命令 / 19 个 `/v1` schema**（新增 `upgrade` 与 `onemoreffmpeg.upgrade/v1`，其余既有契约保持完全兼容）。

## 本次变更

### 1. 完善 `uninstall` 与 `uninstall --installation-id`
- **双 ID 无缝识别**：修复 `uninstall --installation-id`（及 `one-key-uninstall-ffmpeg --installation-id`）此前仅匹配 `install.json` ID 而无法识别 `detect` 输出的 `inst-...` 指纹 ID 的问题；现同时识别 `detect` 与 `install` 报告的 ID，并反向同步兼容 `validate` / `capabilities --installation-id`。
- **明确边界与候选提示**：传入受管目录 `<data-root>/apps` 之外的外部 FFmpeg ID 时明确返回 `OMF-E6007` 拒绝删除；未找到时返回 `OMF-E1002` 并附带受管安装候选清单。
- **新增 `--purge` 彻底删除**：默认仍安全移入 `quarantine`（支持 `journal rollback`），传入 `--purge --apply`（或 `one-uninstall --purge`）在原子清理 `current` 后彻底删除目录释放空间，并自动清理 `<data-root>/apps` 下空父目录。
- **保护激活环境与动态补全**：卸载非 `current` 的历史版本且仍有另一激活 `current` 版本时，`--unset-env` / `one-uninstall` 自动保留当前 PATH/shim；为 `--installation-id` 新增动态 Shell Tab 补全。

### 2. 新增 `upgrade`（受管 FFmpeg 自更新）
- **直接升级并清理旧版**：`one-more-ffmpeg upgrade` 默认直接执行，自动继承当前受管安装的 `provider` / `variant` / `linkage` / `target`（也可显式传参覆盖），严格按 **下载校验 → 解压验证新三件套 → 原子切换 `current` 并刷新环境 → 彻底删除上一版本目录** 顺序执行；任一步失败均不会破坏现有 FFmpeg。
- **保留上一版本（`--save-old`）**：传入 `one-more-ffmpeg upgrade --save-old` 可在切换至新版本后完整保留上一版本目录，后续随时可用 `detect` 查看并用 `uninstall --installation-id <id> --apply` 卸载。
- **检查与只读预览**：支持 `upgrade --check` / `upgrade --dry-run` 只读检查与预览，以及同 SHA-256 资产自动识别 `already up to date`。
- **结构化 JSON 契约**：新增 `onemoreffmpeg.upgrade/v1` schema 与 golden 示例 `docs/reference/schemas/examples/upgrade.example.json`。

## 安装

```bash
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.12/one-more-ffmpeg-v1.2.12-linux-amd64
curl -LO https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases/download/v1.2.12/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt --ignore-missing
chmod +x one-more-ffmpeg-v1.2.12-linux-amd64
./one-more-ffmpeg-v1.2.12-linux-amd64 one-install
./one-more-ffmpeg-v1.2.12-linux-amd64 completion install
```

Windows 下载 `one-more-ffmpeg-v1.2.12-windows-amd64.exe` 并按 `SHA256SUMS.txt` 校验。

## 升级与卸载示例

```bash
# 检查并升级 FFmpeg（默认升级后删除上一版本）
one-more-ffmpeg upgrade --check
one-more-ffmpeg upgrade

# 升级 FFmpeg 但保留上一版本
one-more-ffmpeg upgrade --save-old

# 按 detect 或 install 输出的 ID 卸载指定受管版本
one-more-ffmpeg detect
one-more-ffmpeg uninstall --installation-id inst-... --apply
one-more-ffmpeg uninstall --installation-id inst-... --purge --apply   # 彻底删除
```

## 验证

- **全量单元测试（`go test -count=1 ./...`）**：全部 35 个包通过（含 `cmd/one-more-ffmpeg` `testscript` 与 `contracts` JSON Schema / golden 示例冻结校验）；
- **并发竞争检测（`go test -race -count=1`）**：`app`、`cli`、`install`、`detect`、`completion`、`contracts` 全部通过，0 data races；
- **交叉静态检查与端到端 E2E**：Windows + Linux (`GOOS=linux GOARCH=amd64`) `go vet ./...` 通过；Windows 产物 `pytest` E2E（55 passed, 1 skipped）全量通过，覆盖 `upgrade`、`upgrade --save-old`、`detect` ID 卸载与 `--purge`。
