# Provider 解析细则

> 状态：v1.2.14 现行；默认 **official**（FFmpeg-Builds latest 快照）+ 可选自定义 URL provider。
> CLI 输出见 [`CLI_SCHEMA.md`](CLI_SCHEMA.md)；错误码见 [`ERROR_CODES.md`](ERROR_CODES.md)

---

## 1. 输入与规范化

`resolve` 默认使用内置 `official`（FFmpeg-Builds `latest`），也可传入已登记的自定义 provider ID（direct 或 directory 模式）：

| 字段 | 规则 |
|---|---|
| `provider` | 默认 `official`；小写、去首尾空格；非 `official` 时查 `providers.toml` |
| `channel` | 固定 `daily`；传 `stable` 返回 `OMF-E3004` |
| `target` | 默认当前平台；仅 `win64` / `linux64`，其它 `OMF-E3003` |
| `variant` | 默认 `gpl`；`gpl` / `lgpl` / `nonfree` |
| `linkage` | 默认 `static`；`static` / `shared` |
| `release-line` | `official` 默认 `master`（`n*` 稳定分支暂不支持）；自定义 direct 模式拒绝并返 `OMF-E7001`；directory 模式接受稳定版本或快照 build id |
| `release-tag` | 不接受，返回 `OMF-E7001` |
| `allow-nonfree` | nonfree 变体必填，缺失 `OMF-E7001` |

## 2. 自定义 direct 模式解析流程

1. 查 `providers.toml`：`provider id is not registered` → `OMF-E3001`；
2. 校验登记的 `asset_url`（支持 `http`/`https`，禁止 userinfo）与 `asset_sha256`（64 hex）；
3. 若登记了 `checksums_url`：校验 URL 合法性后按最多 `MaxRedirects`（默认 5）次重定向（阻止 `https -> http` 降级）与 4 MiB 上限拉取文件，查找目标摘要行并计算文件自身 SHA-256 填入 `checksums_sha256`；拉取失败或摘要不一致直接返回错误；
4. 组装 `onemoreffmpeg.release/v1` pin（`provider=<id>`、`repository=custom`、`channel=daily`、`release_tag=direct-<sha16>`、`pinned_at=<now>`）；
5. 运行时字段级校验（非法 → `OMF-E7003`），然后输出；**不下载资产**。

## 3. 校验来源

- **官方来源（`official`）**：从 GitHub Releases API 返回的目标资产原生 **`digest`** 字段（`sha256:...`）读取目标资产 SHA-256（不再依赖独立的 `checksums.sha256` 文件）；
- **自定义 direct 模式**：登记的 `asset_sha256` 为必需 pin；若配置 `checksums_url` 则同时拉取并验证一致，不一致或拉取失败返回错误；
- **自定义 directory 模式**：按静态目录命名规则组装资产 URL，并从目录内 `checksum.sha256` 拉取校验值。

## 4. 下载与 pin 的关系

`download --release <pin.json>` 与 `install --release <pin.json>` 只消费 `onemoreffmpeg.release/v1` 中的 `asset_url` + `asset_sha256`，与 pin 的生成方式无关。因此即便将来有其它来源，只要产出同 schema 的 pin 就能被消费。

## 5. 安全约束

- 官方 GitHub API 控制平面强制严格 HTTPS（仅 loopback 允许 HTTP 测试）；自定义来源允许 `http`/`https`，禁止 userinfo（`user:pass@host`），重定向链全程阻止 `https -> http` 降级；
- checksums 文件读取限 4 MiB（directory 模式单文件上限 2 MiB），防止内存耗尽；
- 资产名经 `SafeAssetName` 校验（无路径分隔符、无 `..`）；
- 所有路径写入受 `internal/infra/lock` 的 OS 级跨进程锁保护。

## 6. 与旧版的区别

- 旧的 btbn / bnqdzj-nonfree 内置 provider、ffmpeg.org 官网版本列表与 `release list`/`release install` 命令已移除；
- v1.1.2 新增的 **official** provider 是直接按 FFmpeg-Builds 官方推荐的 `latest` release 解析资产，**不是**恢复旧的内置来源或版本目录；
- `--release-line` 用于 `official` 选择 line（默认 `master`；`n*` 稳定版暂不支持）以及自定义 `directory` 模式显式指定稳定版本或快照 build id（自定义 `direct` 模式拒绝并返回 `OMF-E7001`）；`--release-tag`/`--snapshot` 未恢复。

详见 [`PROVIDERS.md`](PROVIDERS.md) 的当前来源模型。
