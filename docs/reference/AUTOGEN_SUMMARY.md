# 代码同步权威参考（自动生成）

> 本文件由 `cogapp`、`cmd/omf-docgen`（`google/jsonschema-go`）与 `jsonschema-markdown` 自动从 Go 源码同步生成。
> 刷新命令：`uv run --python 3.15 --with-requirements docs/requirements-docs.txt cog -r docs/reference/AUTOGEN_SUMMARY.md`
> CI 防漂移校验：`uv run --python 3.15 --with-requirements docs/requirements-docs.txt cog --check docs/reference/AUTOGEN_SUMMARY.md`

## 1. 全量错误码与警告码注册表（源：`internal/core/errors/registry.go`）

<!-- [[[cog
import subprocess, cog
out = subprocess.check_output(
    ["go", "run", "./cmd/omf-docgen", "--mode", "error-codes"],
    text=True,
    encoding="utf-8",
)
cog.out(out)
]]] -->
| 编号 | 常量名 | 类别 | 退出码 | 默认说明 |
| --- | --- | --- | ---: | --- |
| `OMF-E1001` | `DIR_MISSING` | 错误 | `1` | explicit directory does not exist |
| `OMF-E1002` | `BINARY_MISSING` | 错误 | `1` | ffmpeg/ffprobe/ffplay missing |
| `OMF-E1003` | `VERSION_MISMATCH` | 错误 | `1` | trio versions do not match |
| `OMF-E1004` | `INSTALLATION_UNUSABLE` | 错误 | `1` | installation cannot be used |
| `OMF-E1005` | `PERMISSION_DENIED` | 错误 | `1` | permission denied |
| `OMF-E1006` | `PROCESS_TIMEOUT` | 错误 | `1` | process timeout |
| `OMF-E1007` | `PROCESS_FAILED` | 错误 | `1` | process exited non-zero |
| `OMF-E1008` | `SCAN_LIMIT_EXCEEDED` | 错误 | `1` | scan limit exceeded |
| `OMF-E1009` | `SCAN_ROOT_INVALID` | 错误 | `1` | scan root invalid or unreadable |
| `OMF-E1010` | `SYMLINK_LOOP` | 错误 | `1` | symlink loop detected |
| `OMF-E1011` | `CANCELED` | 错误 | `130` | user canceled |
| `OMF-E1012` | `EXEC_FAILED` | 错误 | `1` | process could not be started |
| `OMF-E2001` | `CAPABILITY_COMMAND_FAILED` | 错误 | `1` | capability command failed |
| `OMF-E2002` | `CAPABILITY_PARSE_FAILED` | 错误 | `1` | capability output cannot be parsed |
| `OMF-E2003` | `CAPABILITY_CACHE_READ` | 错误 | `1` | capability cache read failed |
| `OMF-E2004` | `CAPABILITY_CACHE_WRITE` | 错误 | `1` | capability cache write failed |
| `OMF-E2005` | `HELP_TOPIC_REJECTED` | 错误 | `2` | help topic not allowed |
| `OMF-E2006` | `OUTPUT_LIMIT_EXCEEDED` | 错误 | `1` | stdout limit exceeded |
| `OMF-E3001` | `PROVIDER_UNKNOWN` | 错误 | `2` | provider id not registered |
| `OMF-E3002` | `RELEASE_NOT_FOUND` | 错误 | `1` | release or tag not found |
| `OMF-E3003` | `ASSET_NOT_FOUND` | 错误 | `1` | matching asset not found |
| `OMF-E3004` | `CHANNEL_UNSUPPORTED` | 错误 | `2` | provider does not support channel |
| `OMF-E3005` | `CHECKSUMS_FILE_MISSING` | 错误 | `1` | trusted checksums file missing |
| `OMF-E3006` | `GITHUB_RATE_LIMITED` | 错误 | `1` | GitHub API rate limited |
| `OMF-E3007` | `GITHUB_API_FAILED` | 错误 | `1` | GitHub API failed |
| `OMF-E3008` | `CUSTOM_URL_INVALID` | 错误 | `2` | custom URL invalid or not https |
| `OMF-E3009` | `CUSTOM_SHA256_REQUIRED` | 错误 | `2` | custom direct asset requires SHA-256 |
| `OMF-E3010` | `RELEASE_NOT_PINNED` | 错误 | `1` | release result still uses latest |
| `OMF-E4001` | `DOWNLOAD_FAILED` | 错误 | `1` | download failed |
| `OMF-E4002` | `CHECKSUM_MISMATCH` | 错误 | `1` | asset SHA-256 mismatch |
| `OMF-E4003` | `REDIRECT_LIMIT` | 错误 | `1` | redirect limit exceeded |
| `OMF-E4004` | `DOWNLOAD_SIZE_LIMIT` | 错误 | `1` | download size limit exceeded |
| `OMF-E4005` | `TEMP_WRITE_FAILED` | 错误 | `1` | temporary file write failed |
| `OMF-E4006` | `DOWNLOAD_CANCELED` | 错误 | `130` | download canceled |
| `OMF-E5001` | `ARCHIVE_UNSUPPORTED` | 错误 | `1` | archive format unsupported |
| `OMF-E5002` | `ARCHIVE_UNSAFE_PATH` | 错误 | `1` | archive path is unsafe |
| `OMF-E5003` | `INSTALL_DIR_CONFLICT` | 错误 | `1` | install directory conflict |
| `OMF-E5004` | `CURRENT_SWITCH_FAILED` | 错误 | `1` | current pointer switch failed |
| `OMF-E5005` | `ROLLBACK_FAILED` | 错误 | `1` | rollback failed |
| `OMF-E5006` | `EXECUTABLE_BUSY` | 错误 | `1` | executable is busy |
| `OMF-E5007` | `QUARANTINE_FAILED` | 错误 | `1` | quarantine failed |
| `OMF-E5008` | `INSTALL_VALIDATION_FAILED` | 错误 | `1` | post-install validation failed |
| `OMF-E5009` | `IO_FAILED` | 错误 | `1` | file or directory operation failed |
| `OMF-E6001` | `ENV_READ_FAILED` | 错误 | `1` | environment read failed |
| `OMF-E6002` | `ENV_WRITE_FAILED` | 错误 | `1` | environment write failed |
| `OMF-E6003` | `SYSTEM_SCOPE_DENIED` | 错误 | `2` | system scope denied or not elevated |
| `OMF-E6004` | `SHELL_RC_DENIED` | 错误 | `2` | shell rc not allowed |
| `OMF-E6005` | `JOURNAL_FAILED` | 错误 | `1` | journal operation failed |
| `OMF-E6006` | `DOCTOR_UNHEALTHY` | 错误 | `1` | doctor detected unrecoverable state |
| `OMF-E6007` | `NON_MANAGED_FILE` | 错误 | `1` | file is not managed by OneMoreFFmpeg |
| `OMF-E6008` | `WM_SETTINGCHANGE_FAILED` | 错误 | `1` | WM_SETTINGCHANGE broadcast failed |
| `OMF-E6009` | `TRANSACTION_LOCKED` | 错误 | `1` | data root is locked by another transaction |
| `OMF-E7001` | `CLI_USAGE` | 错误 | `2` | invalid command usage |
| `OMF-E7002` | `TOML_PARSE_FAILED` | 错误 | `2` | TOML 1.1 syntax error |
| `OMF-E7003` | `SCHEMA_MISMATCH` | 错误 | `2` | schema mismatch |
| `OMF-E7004` | `UNKNOWN_KEY` | 错误 | `2` | unknown key rejected |
| `OMF-E7005` | `INVALID_VALUE` | 错误 | `2` | invalid value |
| `OMF-E7006` | `JSON_OUTPUT_FAILED` | 错误 | `1` | stdout JSON serialization failed |
| `OMF-E7007` | `CONFIG_PATH_INVALID` | 错误 | `2` | config path invalid or unreadable |
| `OMF-E9001` | `INTERNAL_INVARIANT` | 错误 | `1` | internal invariant failed |
| `OMF-E9002` | `INTERNAL_PANIC` | 错误 | `1` | panic caught at boundary |
| `OMF-E9003` | `INTERNAL_UNEXPECTED` | 错误 | `1` | unexpected internal error |
| `OMF-E9004` | `CONTEXT_CANCELED` | 错误 | `130` | context canceled |
| `OMF-W1001` | `FFPLAY_MISSING` | 警告 | `0` | ffplay missing |
| `OMF-W1002` | `CAPABILITY_PARSE_WARNING` | 警告 | `0` | capability parse warning |
| `OMF-W1003` | `CACHE_STALE` | 警告 | `0` | cache stale or unusable |
| `OMF-W1004` | `NETWORK_DRIVE_SKIPPED` | 警告 | `0` | network drive skipped |
| `OMF-W1005` | `ENV_NOT_EFFECTIVE_CURRENT_PROCESS` | 警告 | `0` | new PATH not effective in current process |
| `OMF-W1006` | `NONFREE_BINARY` | 警告 | `0` | nonfree binary compliance warning |
| `OMF-W1007` | `CACHE_WRITE_FAILED` | 警告 | `0` | cache write failed |
| `OMF-W1008` | `INSECURE_PLAINTEXT_HTTP` | 警告 | `0` | plaintext HTTP RPC server running without TLS encryption |
| `OMF-W1009` | `DEPRECATED_HTTP11` | 警告 | `0` | HTTP/1.1 RPC transport is deprecated and will be removed in a future release; migrate to HTTP/3 (QUIC), HTTP/2, or h2c |
| `OMF-W1010` | `DEPRECATED_RPC_PREFIX` | 警告 | `0` | deprecated RPC endpoint prefix alias was normalized to canonical https://, quic://, or http:// |
| `OMF-W1011` | `UNAUTHENTICATED_MCP_HTTP` | 警告 | `0` | MCP Streamable HTTP server running without Bearer token authentication on non-loopback or reverse-proxy Host allowlist |
<!-- [[[end]]] -->

## 2. Data Contract v2 契约标识符清单（源：`internal/core/contractv2/schema.go`）

<!-- [[[cog
import subprocess, cog
out = subprocess.check_output(
    ["go", "run", "./cmd/omf-docgen", "--mode", "v2-schemas"],
    text=True,
    encoding="utf-8",
)
cog.out(out)
]]] -->
| 序号 | Data Contract v2 标识符 |
| ---: | --- |
| 1 | `omf.artifact/v2` |
| 2 | `omf.capabilities/v2` |
| 3 | `omf.detect/v2` |
| 4 | `omf.doctor/v2` |
| 5 | `omf.env/v2` |
| 6 | `omf.envelope/v2` |
| 7 | `omf.error/v2` |
| 8 | `omf.hardware/v2` |
| 9 | `omf.install/v2` |
| 10 | `omf.journal/v2` |
| 11 | `omf.preflight/v2` |
| 12 | `omf.provider/v2` |
| 13 | `omf.release/v2` |
| 14 | `omf.server/v2` |
| 15 | `omf.stream/v2` |
| 16 | `omf.uninstall/v2` |
| 17 | `omf.update/v2` |
| 18 | `omf.upgrade/v2` |
| 19 | `omf.validate/v2` |
| 20 | `omf.version/v2` |
<!-- [[[end]]] -->

## 3. Data Contract v2 Envelope 字段表（源：`internal/core/contractv2/schema/envelope_v2.schema.json`）

<!-- [[[cog
import json, cog, jsonschema_markdown
from pathlib import Path

def normalize_empty_props(node):
    if isinstance(node, dict):
        props = node.get("properties")
        if isinstance(props, dict):
            for k, v in props.items():
                if v == {}:
                    props[k] = {"type": "object", "description": "任意 JSON 值（依具体命令契约而定）"}
                else:
                    normalize_empty_props(v)
        for v in node.values():
            normalize_empty_props(v)
    elif isinstance(node, list):
        for item in node:
            normalize_empty_props(item)

schema = json.loads(Path("internal/core/contractv2/schema/envelope_v2.schema.json").read_text(encoding="utf-8"))
normalize_empty_props(schema)
cog.out(jsonschema_markdown.generate(schema, footer=False))
]]] -->
# OneMoreFFmpeg Data Contract v2 Envelope

JSON Schema missing a description, provide it using the `description` key in the root of the JSON document.

### Type: `object`

> ⚠️ Additional properties are not allowed.

| Property | Type | Required | Possible values | Conditional | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ----------- | ---------- | ------- | ----------- | -------- |
| schema | `string` | ✅ | [`^omf\.[a-z]+/v2$`](https://regex101.com/?regex=%5Eomf%5C.%5Ba-z%5D%2B%2Fv2%24) |  |  |  |  |  |
| schema | `const` |  | `omf.error/v2` | **If** ok = False |  |  |  |  |
| ok | `boolean` | ✅ | boolean |  |  |  |  |  |
| command | `string` | ✅ | Length: `string >= 1` |  |  |  |  |  |
| detail | `string` |  | `compact` `standard` `full` |  |  |  |  |  |
| data | `object` |  | object |  |  |  | 任意 JSON 值（依具体命令契约而定） |  |
| error | `object` |  | object |  |  |  |  |  |
| error.code | `string` | ✅ | [`^OMF-E[0-9]{4}$`](https://regex101.com/?regex=%5EOMF-E%5B0-9%5D%7B4%7D%24) |  |  |  |  |  |
| error.message | `string` | ✅ | Length: `string >= 1` |  |  |  |  |  |
| error.details | `object` |  | object |  |  |  |  |  |
| error.cause | `string` |  | string |  |  |  |  |  |
| warnings | `array` |  | object |  |  |  |  |  |
| warnings[].code | `string` | ✅ | Length: `string >= 1` |  |  |  |  |  |
| warnings[].message | `string` | ✅ | Length: `string >= 1` |  |  |  |  |  |
| warnings[].details | `object` |  | object |  |  |  |  |  |
| cursor | `string` |  | string |  |  |  |  |  |
<!-- [[[end]]] -->

## 4. Data Contract v2 StreamFrame 字段表（源：`internal/core/contractv2/schema/stream_frame_v2.schema.json`）

<!-- [[[cog
import json, cog, jsonschema_markdown
from pathlib import Path
schema = json.loads(Path("internal/core/contractv2/schema/stream_frame_v2.schema.json").read_text(encoding="utf-8"))
normalize_empty_props(schema)
cog.out(jsonschema_markdown.generate(schema, footer=False))
]]] -->
# OneMoreFFmpeg Data Contract v2 Stream Frame

JSON Schema missing a description, provide it using the `description` key in the root of the JSON document.

### Type: `object`

> ⚠️ Additional properties are not allowed.

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| type | `string` | ✅ | `meta` `item` `end` `error` |  |  |  |  |
| seq | `integer` | ✅ | `1 <= x ` |  |  |  |  |
| schema | `string` |  | [`^omf\.[a-z]+/v2$`](https://regex101.com/?regex=%5Eomf%5C.%5Ba-z%5D%2B%2Fv2%24) |  |  |  |  |
| command | `string` |  | Length: `string >= 1` |  |  |  |  |
| detail | `string` |  | `compact` `standard` `full` |  |  |  |  |
| item | `object` |  | object |  |  | 任意 JSON 值（依具体命令契约而定） |  |
| count | `integer` |  | `0 <= x ` |  |  |  |  |
| cursor | `string` |  | string |  |  |  |  |
| exit_code | `integer` |  | integer |  |  |  |  |
| error | `object` |  | object |  |  |  |  |
| error.code | `string` | ✅ | [`^OMF-E[0-9]{4}$`](https://regex101.com/?regex=%5EOMF-E%5B0-9%5D%7B4%7D%24) |  |  |  |  |
| error.message | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| error.details | `object` |  | object |  |  |  |  |
| error.cause | `string` |  | string |  |  |  |  |
<!-- [[[end]]] -->

## 5. Go 结构体反射 JSON Schema（源：`google/jsonschema-go` -> `contractv2.Envelope`）

<!-- [[[cog
import subprocess, cog
raw = subprocess.check_output(
    ["go", "run", "./cmd/omf-docgen", "--mode", "go-schema"],
    text=True,
    encoding="utf-8",
)
cog.out("```json\n" + raw + "```\n")
]]] -->
```json
{
  "type": "object",
  "properties": {
    "schema": {
      "type": "string"
    },
    "ok": {
      "type": "boolean"
    },
    "command": {
      "type": "string"
    },
    "detail": {
      "type": "string"
    },
    "data": {
      "type": "object",
      "additionalProperties": true
    },
    "error": {
      "type": [
        "null",
        "object"
      ],
      "properties": {
        "code": {
          "type": "string"
        },
        "message": {
          "type": "string"
        },
        "details": {
          "type": "object",
          "additionalProperties": true
        },
        "cause": {
          "type": "string"
        }
      },
      "required": [
        "code",
        "message"
      ],
      "additionalProperties": false
    },
    "warnings": {
      "type": [
        "null",
        "array"
      ],
      "items": {
        "type": "object",
        "properties": {
          "code": {
            "type": "string"
          },
          "message": {
            "type": "string"
          },
          "details": {
            "type": "object",
            "additionalProperties": true
          }
        },
        "required": [
          "code",
          "message"
        ],
        "additionalProperties": false
      }
    },
    "cursor": {
      "type": "string"
    }
  },
  "title": "OneMoreFFmpeg Data Contract v2 Envelope (Go 结构体反射生成)",
  "description": "由 github.com/google/jsonschema-go 直接从 internal/core/contractv2.Envelope[map[string]any] 反射生成的 Draft 2020-12 JSON Schema。",
  "required": [
    "schema",
    "ok",
    "command"
  ],
  "additionalProperties": false
}
```
<!-- [[[end]]] -->
