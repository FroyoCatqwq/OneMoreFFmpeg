# CLI JSON 示例

> 状态：v1.3.4 正式版契约基准。命令集、`data.schema` 集与退出码映射由
> `internal/core/contracts/freeze_test.go` 与 `internal/core/contracts/audit_contract_test.go` 守护。
> 配套：[`../CLI_SCHEMA.md`](../CLI_SCHEMA.md)、[`../ERROR_CODES.md`](../ERROR_CODES.md)、
> [`contract.schema.json`](contract.schema.json)（机器可读 JSON Schema）

本目录存放 CLI JSON 的 **v1 示例**，用于：

- 固定 stdout 字段形状；
- 作为 Go struct / validator 的 golden test 基准；
- 作为 [`contract.schema.json`](contract.schema.json)（JSON Schema Draft 2020-12）的校验对象，由 `TestGoldenExamplesValidateAgainstJSONSchema` 用 `santhosh-tekuri/jsonschema` 执行；
- 供 LAE / VideoDamage / CodecPilot 等外部调用方参考。

注意：

- 这些是示例，不是完整 JSON Schema Draft 文件；
- 字段名和类型以 `CLI_SCHEMA.md` 为准；
- 错误码以 `ERROR_CODES.md` 为准；
- **全部 23 个冻结命令均已实现**（含 `env.*` / `doctor` / `uninstall` / `upgrade` / `journal.list|rollback` / `capabilities` 单列表、单 topic、`inspect`、`batch` 与 `check-args` / `hardware` / `preflight` / `update` / `one-key-install-ffmpeg` / `one-key-uninstall-ffmpeg`），
  24 个 `data.schema` 全为 `/v1`（含 `capability-inspect/v1`、`capability-batch/v1`、`capability-check-args/v1`、`hardware/v1`、`preflight/v1`）；命令集与 schema 集由 `internal/core/contracts/freeze_test.go` 守护。
- `provider-resolve.example.json` 使用自定义 direct 模式真实可达的完整 pin 组合（`provider=my-ffmpeg`、`repository=custom`、`release_tag=direct-<sha16>` + `release_id` + `published_at` + `asset_sha256`）；示例中的 SHA-256 仍是占位值，真实解析来自官方 GitHub API `digest`、目录模式 `checksum.sha256` 或直链 `--sha256` pin。
- release / artifact / provider-list / provider-add 示例已由 `internal/core/contracts` 做字段级校验（HTTPS、SHA-256、RFC 3339、枚举、nonfree 不可再分发）。

文件（共 29 份）：

- [`examples/version.example.json`](examples/version.example.json)
- [`examples/update.example.json`](examples/update.example.json)
- [`examples/detect.example.json`](examples/detect.example.json)
- [`examples/validate.example.json`](examples/validate.example.json)
- [`examples/capabilities.example.json`](examples/capabilities.example.json)
- [`examples/capability-list.example.json`](examples/capability-list.example.json)
- [`examples/capability-help.example.json`](examples/capability-help.example.json)
- [`examples/capabilities-inspect.example.json`](examples/capabilities-inspect.example.json)
- [`examples/capabilities-batch.example.json`](examples/capabilities-batch.example.json)
- [`examples/capabilities-check-args.example.json`](examples/capabilities-check-args.example.json)
- [`examples/hardware.example.json`](examples/hardware.example.json)
- [`examples/preflight.example.json`](examples/preflight.example.json)
- [`examples/provider-list.example.json`](examples/provider-list.example.json)
- [`examples/provider-add.example.json`](examples/provider-add.example.json)
- [`examples/provider-resolve.example.json`](examples/provider-resolve.example.json)
- [`examples/artifact.example.json`](examples/artifact.example.json)
- [`examples/install.example.json`](examples/install.example.json)
- [`examples/env-status.example.json`](examples/env-status.example.json)
- [`examples/env-set.example.json`](examples/env-set.example.json)
- [`examples/env-unset.example.json`](examples/env-unset.example.json)
- [`examples/env-rollback.example.json`](examples/env-rollback.example.json)
- [`examples/doctor.example.json`](examples/doctor.example.json)
- [`examples/error.example.json`](examples/error.example.json)
- [`examples/uninstall.example.json`](examples/uninstall.example.json)
- [`examples/upgrade.example.json`](examples/upgrade.example.json)
- [`examples/journal-list.example.json`](examples/journal-list.example.json)
- [`examples/journal-action.example.json`](examples/journal-action.example.json)
- [`examples/one-key-install-ffmpeg.example.json`](examples/one-key-install-ffmpeg.example.json)
- [`examples/one-key-uninstall-ffmpeg.example.json`](examples/one-key-uninstall-ffmpeg.example.json)

24 个 `data.schema` 与 23 个冻结命令现在**每个都有对应样例**，`internal/core/contracts` 的
`TestValidateExamples`、`TestGoldenExamplesCoverEveryFrozenCommand` 与 `TestAuditP1_SchemasReadmeMatchesFrozenCounts` 会逐个核对，缺一份或计数漂移即失败。
