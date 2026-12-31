# OneMoreFFmpeg CLI JSON contract v1 (envelope + data schemas)

Machine-readable shape of onemoreffmpeg.result/v1 and onemoreffmpeg.error/v1 and all 24 /v1 data schemas (aligned with v1.3.4). Golden examples under examples/ must validate against this schema. Field-level semantics still live in CLI_SCHEMA.md; this schema locks structure and types only.

### Type: `object(?)`


---

# Definitions

## warning

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| code | `string` | ✅ | [`^OMF-W[0-9]{4}$`](https://regex101.com/?regex=%5EOMF-W%5B0-9%5D%7B4%7D%24) |  |  |  |  |
| message | `string` | ✅ | string |  |  |  |  |
| details | `object` |  | object |  |  |  |  |

## stringMap

No description provided for this model.

#### Type: `object`

## result

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Conditional | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ----------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.result/v1` |  |  |  |  |  |
| ok | `const` | ✅ | `True` |  |  |  |  |  |
| command | `string` | ✅ | Length: `string >= 1` |  |  |  |  |  |
| data | `object` | ✅ | object |  |  |  |  |  |
| data | `object` |  | [version](#version) | Complex condition |  |  |  |  |
| data | `object` |  | [detect](#detect) | Complex condition |  |  |  |  |
| data | `object` |  | [validate](#validate) | Complex condition |  |  |  |  |
| data | `object` |  | [capabilities](#capabilities) | Complex condition |  |  |  |  |
| data | `object` |  | [capabilityList](#capabilitylist) | Complex condition |  |  |  |  |
| data | `object` |  | [capabilityHelp](#capabilityhelp) | Complex condition |  |  |  |  |
| data | `object` |  | [capabilityInspect](#capabilityinspect) | Complex condition |  |  |  |  |
| data | `object` |  | [capabilityBatch](#capabilitybatch) | Complex condition |  |  |  |  |
| data | `object` |  | [capabilityCheckArgs](#capabilitycheckargs) | Complex condition |  |  |  |  |
| data | `object` |  | [providerList](#providerlist) | Complex condition |  |  |  |  |
| data | `object` |  | [providerAdd](#provideradd) | Complex condition |  |  |  |  |
| data | `object` |  | [release](#release) | Complex condition |  |  |  |  |
| data | `object` |  | [artifact](#artifact) | Complex condition |  |  |  |  |
| data | `object` |  | [install](#install) | Complex condition |  |  |  |  |
| data | `object` |  | [uninstall](#uninstall) | Complex condition |  |  |  |  |
| data | `object` |  | [envStatus](#envstatus) | Complex condition |  |  |  |  |
| data | `object` |  | [envSet](#envset) | Complex condition |  |  |  |  |
| data | `object` |  | [doctor](#doctor) | Complex condition |  |  |  |  |
| data | `object` |  | [journalList](#journallist) | Complex condition |  |  |  |  |
| data | `object` |  | [journalAction](#journalaction) | Complex condition |  |  |  |  |
| data | `object` |  | [update](#update) | Complex condition |  |  |  |  |
| data | `object` |  | [upgrade](#upgrade) | Complex condition |  |  |  |  |
| data | `object` |  | [hardware](#hardware) | Complex condition |  |  |  |  |
| data | `object` |  | [preflight](#preflight) | Complex condition |  |  |  |  |
| data.schema | `string` | ✅ | [`^onemoreffmpeg\.[a-z-]+/v1$`](https://regex101.com/?regex=%5Eonemoreffmpeg%5C.%5Ba-z-%5D%2B%2Fv1%24) |  |  |  |  |  |

## error

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.error/v1` |  |  |  |  |
| ok | `const` | ✅ | `False` |  |  |  |  |
| code | `string` | ✅ | [`^OMF-[EW][0-9]{4}$`](https://regex101.com/?regex=%5EOMF-%5BEW%5D%5B0-9%5D%7B4%7D%24) |  |  |  |  |
| message | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| details | `object` | ✅ | object |  |  |  |  |
| cause | `string` |  | string |  |  |  |  |

## version

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.version/v1` |  |  |  |  |
| name | `string` | ✅ | string |  |  |  |  |
| version | `string` | ✅ | string |  |  |  |  |
| go_version | `string` | ✅ | string |  |  |  |  |
| os | `string` | ✅ | string |  |  |  |  |
| arch | `string` | ✅ | string |  |  |  |  |
| git_commit | `string` |  | string |  |  |  |  |
| build_time | `string` |  | string |  |  |  |  |

## detect

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.detect/v1` |  |  |  |  |
| installations | `array` | ✅ | array |  |  |  |  |
| errors | `array` |  | array |  |  |  |  |

## validate

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.validate/v1` |  |  |  |  |
| installation_id | `string` | ✅ | string |  |  |  |  |
| status | `string` | ✅ | string |  |  |  |  |
| checks | `array` |  | array |  |  |  |  |
| warnings | `array` |  | array |  |  |  |  |

## capabilities

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.capabilities/v1` |  |  |  |  |
| installation_id | `string` | ✅ | string |  |  |  |  |
| fingerprint | `string` | ✅ | string |  |  |  |  |
| commands | `object` | ✅ | object |  |  |  |  |
| version | `object` | ✅ | object |  |  |  |  |
| license | `object` | ✅ | object |  |  |  |  |
| installation_fingerprint | `string` |  | string |  |  |  |  |
| created_at | `string` |  | string |  |  |  |  |
| cache_hit | `boolean` |  | boolean |  |  |  |  |
| formats | `array` |  | array |  |  |  |  |
| muxers | `array` |  | array |  |  |  |  |
| demuxers | `array` |  | array |  |  |  |  |
| devices | `array` |  | array |  |  |  |  |
| decoders | `array` |  | array |  |  |  |  |
| encoders | `array` |  | array |  |  |  |  |
| codecs | `array` |  | array |  |  |  |  |
| filters | `array` |  | array |  |  |  |  |
| hwaccels | `array` |  | array |  |  |  |  |
| protocols | `array` |  | array |  |  |  |  |
| bsfs | `array` |  | array |  |  |  |  |
| pixel_formats | `array` |  | array |  |  |  |  |
| channel_layouts | `array` |  | array |  |  |  |  |
| sample_formats | `array` |  | array |  |  |  |  |
| buildconf | `array` |  | array |  |  |  |  |
| help | `object` |  | object |  |  |  |  |
| warnings | `array` |  | array |  |  |  |  |

## capabilityList

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.capability-list/v1` |  |  |  |  |
| kind | `string` | ✅ | string |  |  |  |  |
| entries | `array` | ✅ | array |  |  |  |  |
| installation_id | `string` |  | string |  |  |  |  |
| fingerprint | `string` |  | string |  |  |  |  |
| total_entries | `integer` |  | `0 <= x ` |  |  |  |  |
| unfiltered_total | `integer` |  | `0 <= x ` |  |  |  |  |
| match | `string` |  | string |  |  |  |  |
| match_hints | `array` |  | string |  |  |  |  |
| flags_filter | `string` |  | string |  |  |  |  |
| command | `string` |  | string |  |  |  |  |
| command_line | `string` |  | string |  |  |  |  |
| docs_url | `string` |  | string |  |  |  |  |
| cache_hit | `boolean` |  | boolean |  |  |  |  |
| warnings | `array` |  | array |  |  |  |  |

## capabilityHelp

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.capability-help/v1` |  |  |  |  |
| installation_id | `string` | ✅ | string |  |  |  |  |
| fingerprint | `string` | ✅ | string |  |  |  |  |
| topic | `string` | ✅ | string |  |  |  |  |
| command | `string` | ✅ | string |  |  |  |  |
| found | `boolean` | ✅ | boolean |  |  |  |  |
| options | `array` | ✅ | object |  |  |  |  |
| options[].section | `string` |  | string |  |  |  |  |
| options[].name | `string` | ✅ | string |  |  |  |  |
| options[].type | `string` |  | string |  |  |  |  |
| options[].flags | `string` |  | string |  |  |  |  |
| options[].description | `string` |  | string |  |  |  |  |
| options[].default | `string` |  | string |  |  |  |  |
| options[].min | `string` |  | string |  |  |  |  |
| options[].max | `string` |  | string |  |  |  |  |
| options[].values | `array` |  | object |  |  |  |  |
| options[].values[].name | `string` | ✅ | string |  |  |  |  |
| options[].values[].value | `string` |  | string |  |  |  |  |
| options[].values[].flags | `string` |  | string |  |  |  |  |
| options[].values[].description | `string` |  | string |  |  |  |  |
| command_line | `string` |  | string |  |  |  |  |
| docs_url | `string` |  | string |  |  |  |  |
| stdout_sha256 | `string` |  | string |  |  |  |  |
| summary | `string` |  | string |  |  |  |  |
| capabilities | `array` |  | array |  |  |  |  |
| match | `string` |  | string |  |  |  |  |
| query | `string` |  | string |  |  |  |  |
| queries | `array` |  | string |  |  |  |  |
| normalized_arg | `string` |  | string |  |  |  |  |
| stream_specifier | `string` |  | string |  |  |  |  |
| stream_target | `string` |  | string |  |  |  |  |
| aliases | `array` |  | string |  |  |  |  |
| total_options | `integer` |  | integer |  |  |  |  |
| raw | `string` |  | string |  |  |  |  |
| supported_pixel_formats | `array` |  | string |  |  |  |  |
| supported_framerates | `array` |  | string |  |  |  |  |
| supported_hw_devices | `array` |  | string |  |  |  |  |
| supported_sample_rates | `array` |  | string |  |  |  |  |
| supported_sample_formats | `array` |  | string |  |  |  |  |
| supported_channel_layouts | `array` |  | string |  |  |  |  |
| muxer_defaults | `object` |  | object |  |  |  |  |
| cache_hit | `boolean` |  | boolean |  |  |  |  |
| warnings | `array` |  | array |  |  |  |  |

## capabilityInspect

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.capability-inspect/v1` |  |  |  |  |
| installation_id | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| fingerprint | `string` | ✅ | [`^[0-9a-f]{64}$`](https://regex101.com/?regex=%5E%5B0-9a-f%5D%7B64%7D%24) |  |  |  |  |
| expression | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| found | `boolean` | ✅ | boolean |  |  |  |  |
| items | `array` | ✅ | object |  |  |  |  |
| items[].kind | `string` | ✅ | `filtergraph` `component` `flag` |  |  |  |  |
| items[].raw | `string` | ✅ | string |  |  |  |  |
| items[].flag | `string` |  | string |  |  |  |  |
| items[].base_flag | `string` |  | string |  |  |  |  |
| items[].stream_specifier | `string` |  | string |  |  |  |  |
| items[].stream_target | `string` |  | string |  |  |  |  |
| items[].value | `string` |  | string |  |  |  |  |
| items[].found | `boolean` | ✅ | boolean |  |  |  |  |
| items[].summary | `string` |  | string |  |  |  |  |
| items[].docs_url | `string` |  | string |  |  |  |  |
| items[].flag_help | `object` |  | [capabilityHelp](#capabilityhelp) |  |  |  |  |
| items[].component_topic | `string` |  | string |  |  |  |  |
| items[].component_help | `object` |  | [capabilityHelp](#capabilityhelp) |  |  |  |  |
| items[].list_kind | `string` |  | string |  |  |  |  |
| items[].list_entry | `object` |  | object |  |  |  |  |
| items[].list_entry.name | `string` | ✅ | string |  |  |  |  |
| items[].list_entry.flags | `string` |  | string |  |  |  |  |
| items[].list_entry.description | `string` |  | string |  |  |  |  |
| items[].list_entry.raw | `string` |  | string |  |  |  |  |
| items[].filters | `array` |  | object |  |  |  |  |
| items[].filters[].chain_index | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| items[].filters[].index | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| items[].filters[].raw | `string` | ✅ | string |  |  |  |  |
| items[].filters[].inputs | `array` |  | string |  |  |  |  |
| items[].filters[].outputs | `array` |  | string |  |  |  |  |
| items[].filters[].name | `string` | ✅ | string |  |  |  |  |
| items[].filters[].found | `boolean` | ✅ | boolean |  |  |  |  |
| items[].filters[].summary | `string` |  | string |  |  |  |  |
| items[].filters[].docs_url | `string` |  | string |  |  |  |  |
| items[].filters[].params | `array` |  | object |  |  |  |  |
| items[].filters[].params[].raw | `string` | ✅ | string |  |  |  |  |
| items[].filters[].params[].key | `string` |  | string |  |  |  |  |
| items[].filters[].params[].value | `string` |  | string |  |  |  |  |
| items[].filters[].params[].position | `integer` |  | `1 <= x ` |  |  |  |  |
| items[].filters[].params[].matched | `boolean` | ✅ | boolean |  |  |  |  |
| items[].filters[].params[].option | `object` |  | object |  |  |  |  |
| items[].filters[].params[].note | `string` |  | string |  |  |  |  |
| items[].filters[].options_count | `integer` |  | `0 <= x ` |  |  |  |  |
| items[].filters[].hint | `string` |  | string |  |  |  |  |
| items[].filters[].help | `object` |  | [capabilityHelp](#capabilityhelp) |  |  |  |  |
| items[].warnings | `array` |  | [warning](#warning) |  |  |  |  |
| warnings | `array` | ✅ | [warning](#warning) |  |  |  |  |
| docs_url | `string` |  | string |  |  |  |  |
| cache_hit | `boolean` |  | boolean |  |  |  |  |

## capabilityBatch

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.capability-batch/v1` |  |  |  |  |
| installation_id | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| fingerprint | `string` | ✅ | [`^[0-9a-f]{64}$`](https://regex101.com/?regex=%5E%5B0-9a-f%5D%7B64%7D%24) |  |  |  |  |
| total | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| succeeded | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| failed | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| items | `array` | ✅ | object |  |  |  |  |
| items[].index | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| items[].query | `string` | ✅ | string |  |  |  |  |
| items[].kind | `string` | ✅ | `all` `list` `topic` `options` `common-args` `inspect` |  |  |  |  |
| items[].target | `string` | ✅ | string |  |  |  |  |
| items[].ok | `boolean` | ✅ | boolean |  |  |  |  |
| items[].cache_hit | `boolean` |  | boolean |  |  |  |  |
| items[].all | `object` |  | [capabilities](#capabilities) |  |  |  |  |
| items[].list | `object` |  | [capabilityList](#capabilitylist) |  |  |  |  |
| items[].help | `object` |  | [capabilityHelp](#capabilityhelp) |  |  |  |  |
| items[].inspect | `object` |  | [capabilityInspect](#capabilityinspect) |  |  |  |  |
| items[].error | `object` |  | object |  |  |  |  |
| items[].error.code | `string` | ✅ | [`^OMF-E[0-9]{4}$`](https://regex101.com/?regex=%5EOMF-E%5B0-9%5D%7B4%7D%24) |  |  |  |  |
| items[].error.message | `string` | ✅ | string |  |  |  |  |
| items[].error.details | `object` |  | object |  |  |  |  |
| items[].error.cause | `string` |  | string |  |  |  |  |
| warnings | `array` | ✅ | [warning](#warning) |  |  |  |  |

## capabilityCheckArgs

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.capability-check-args/v1` |  |  |  |  |
| installation_id | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| fingerprint | `string` | ✅ | [`^[0-9a-f]{64}$`](https://regex101.com/?regex=%5E%5B0-9a-f%5D%7B64%7D%24) |  |  |  |  |
| concurrency | `integer` | ✅ | `1 <= x ` |  |  |  |  |
| total | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| valid | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| invalid | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| results | `array` | ✅ | object |  |  |  |  |
| results[].index | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| results[].command | `string` | ✅ | string |  |  |  |  |
| results[].mode | `string` | ✅ | `full` `partial` |  |  |  |  |
| results[].valid | `boolean` | ✅ | boolean |  |  |  |  |
| results[].static_valid | `boolean` | ✅ | boolean |  |  |  |  |
| results[].probe_status | `string` | ✅ | `passed` `failed` `skipped` |  |  |  |  |
| results[].probe_input_mode | `string` |  | `real_input` `synthetic` `mixed` `lavfi` `none` |  |  |  |  |
| results[].probe_command | `string` |  | string |  |  |  |  |
| results[].probe_duration_ms | `integer` |  | `0 <= x ` |  |  |  |  |
| results[].probe_stderr | `string` |  | string |  |  |  |  |
| results[].raw_probe_stderr | `string` |  | string |  |  |  |  |
| results[].suggested_command | `string` |  | string |  |  |  |  |
| results[].cache_hit | `boolean` |  | boolean |  |  |  |  |
| results[].diagnostics | `array` | ✅ | object |  |  |  |  |
| results[].diagnostics[].severity | `string` | ✅ | `error` `warning` `info` |  |  |  |  |
| results[].diagnostics[].code | `string` | ✅ | string |  |  |  |  |
| results[].diagnostics[].token | `string` |  | string |  |  |  |  |
| results[].diagnostics[].message | `string` | ✅ | string |  |  |  |  |
| results[].diagnostics[].suggestion | `string` |  | string |  |  |  |  |
| results[].diagnostics[].candidates | `array` |  | string |  |  |  |  |
| results[].diagnostics[].docs_url | `string` |  | string |  |  |  |  |
| warnings | `array` | ✅ | [warning](#warning) |  |  |  |  |
| static_only | `boolean` |  | boolean |  |  |  |  |

## providerList

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.provider-list/v1` |  |  |  |  |
| providers | `array` | ✅ | array |  |  |  |  |

## providerAdd

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.provider-add/v1` |  |  |  |  |
| id | `string` | ✅ | string |  |  |  |  |
| status | `string` | ✅ | string |  |  |  |  |
| url | `string` |  | string |  |  |  |  |
| sha256 | `string` |  | string |  |  |  |  |

## release

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.release/v1` |  |  |  |  |
| provider | `string` | ✅ | string |  |  |  |  |
| channel | `string` | ✅ | string |  |  |  |  |
| release_tag | `string` | ✅ | string |  |  |  |  |
| asset_name | `string` | ✅ | string |  |  |  |  |
| asset_sha256 | `string` | ✅ | string |  |  |  |  |
| repository | `string` |  | string |  |  |  |  |
| release_id | `string` |  | string |  |  |  |  |
| published_at | `string` |  | string |  |  |  |  |
| pinned_at | `string` |  | string |  |  |  |  |
| asset_url | `string` |  | string |  |  |  |  |
| checksums_url | `string` |  | string |  |  |  |  |
| checksums_sha256 | `string` |  | string |  |  |  |  |
| companion_assets | `array` |  | object |  |  |  |  |
| companion_assets[].name | `string` | ✅ | string |  |  |  |  |
| companion_assets[].asset_name | `string` | ✅ | string |  |  |  |  |
| companion_assets[].asset_url | `string` | ✅ | string |  |  |  |  |
| companion_assets[].asset_sha256 | `string` | ✅ | string |  |  |  |  |
| companion_assets[].checksums_url | `string` |  | string |  |  |  |  |
| companion_assets[].optional | `boolean` |  | boolean |  |  |  |  |
| variant | `string` |  | string |  |  |  |  |
| linkage | `string` |  | string |  |  |  |  |
| target | `string` |  | string |  |  |  |  |
| license_hint | `string` |  | string |  |  |  |  |
| redistributable | `boolean` |  | boolean |  |  |  |  |
| warnings | `array` |  | array |  |  |  |  |

## artifact

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.artifact/v1` |  |  |  |  |
| artifact_id | `string` | ✅ | string |  |  |  |  |
| asset_name | `string` | ✅ | string |  |  |  |  |
| asset_sha256 | `string` | ✅ | string |  |  |  |  |
| verified | `boolean` | ✅ | boolean |  |  |  |  |
| provider | `string` |  | string |  |  |  |  |
| release_tag | `string` |  | string |  |  |  |  |
| local_path | `string` |  | string |  |  |  |  |
| companion_paths | `object` |  | object |  |  |  |  |
| downloaded_at | `string` |  | string |  |  |  |  |
| warnings | `array` |  | array |  |  |  |  |

## install

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.install/v1` |  |  |  |  |
| installation_id | `string` | ✅ | string |  |  |  |  |
| root_dir | `string` | ✅ | string |  |  |  |  |
| current_pointer | `string` |  | string |  |  |  |  |
| provider | `string` |  | string |  |  |  |  |
| repository | `string` |  | string |  |  |  |  |
| channel | `string` |  | string |  |  |  |  |
| release_tag | `string` |  | string |  |  |  |  |
| asset_sha256 | `string` |  | string |  |  |  |  |
| license_hint | `string` |  | string |  |  |  |  |
| redistributable | `boolean` |  | boolean |  |  |  |  |
| binaries | `object` |  | object |  |  |  |  |
| lock_path | `string` |  | string |  |  |  |  |
| journal_id | `string` |  | string |  |  |  |  |
| dry_run | `boolean` |  | boolean |  |  |  |  |
| already_installed | `boolean` |  | boolean |  |  |  |  |
| removed_opposing_tracks | `array` |  | string |  |  |  |  |

## uninstall

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.uninstall/v1` |  |  |  |  |
| root_dir | `string` | ✅ | string |  |  |  |  |
| dry_run | `boolean` | ✅ | boolean |  |  |  |  |
| applied | `boolean` | ✅ | boolean |  |  |  |  |
| installation_id | `string` |  | string |  |  |  |  |
| purged | `boolean` |  | boolean |  |  |  |  |
| journal_id | `string` |  | string |  |  |  |  |

## envStatus

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.env-status/v1` |  |  |  |  |
| current_type | `string` | ✅ | string |  |  |  |  |
| current_target | `string` |  | string |  |  |  |  |
| path_contains_current | `boolean` |  | boolean |  |  |  |  |
| resolved_ffmpeg | `string` |  | string |  |  |  |  |
| variables | `object` |  | object |  |  |  |  |
| warnings | `array` |  | array |  |  |  |  |

## envSet

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.env-set/v1` |  |  |  |  |
| dry_run | `boolean` | ✅ | boolean |  |  |  |  |
| applied | `boolean` | ✅ | boolean |  |  |  |  |
| operations | `array` |  | array |  |  |  |  |
| journal_id | `string` |  | string |  |  |  |  |
| rollback_supported | `boolean` |  | boolean |  |  |  |  |
| warnings | `array` |  | [warning](#warning) |  |  |  |  |

## doctor

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.doctor/v1` |  |  |  |  |
| healthy | `boolean` | ✅ | boolean |  |  |  |  |
| checks | `array` | ✅ | object |  |  |  |  |
| checks[].name | `string` | ✅ | string |  |  |  |  |
| checks[].ok | `boolean` | ✅ | boolean |  |  |  |  |
| checks[].detail | `string` | ✅ | string |  |  |  |  |
| warnings | `array` |  | [warning](#warning) |  |  |  |  |
| journal_pending | `array` |  | array |  |  |  |  |

## journalList

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.journal-list/v1` |  |  |  |  |
| records | `array` | ✅ | array |  |  |  |  |
| pending | `array` |  | array |  |  |  |  |

## journalAction

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.journal-action/v1` |  |  |  |  |
| journal_id | `string` | ✅ | string |  |  |  |  |
| action | `string` | ✅ | string |  |  |  |  |
| applied | `boolean` |  | boolean |  |  |  |  |
| detail | `string` |  | string |  |  |  |  |

## update

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.update/v1` |  |  |  |  |
| current_version | `string` | ✅ | string |  |  |  |  |
| latest_version | `string` | ✅ | string |  |  |  |  |
| update_available | `boolean` | ✅ | boolean |  |  |  |  |
| applied | `boolean` | ✅ | boolean |  |  |  |  |
| channel | `string` |  | `stable` `prerelease` |  |  |  |  |
| prerelease | `boolean` |  | boolean |  |  |  |  |
| asset_name | `string` |  | string |  |  |  |  |
| release_url | `string` |  | string |  |  |  |  |
| changelog_url | `string` |  | string |  |  |  |  |
| recovered | `string` |  | string |  |  |  |  |
| operations | `array` |  | string |  |  |  |  |

## upgrade

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.upgrade/v1` |  |  |  |  |
| provider | `string` | ✅ | string |  |  |  |  |
| previous_root_dir | `string` | ✅ | string |  |  |  |  |
| new_root_dir | `string` | ✅ | string |  |  |  |  |
| new_release_tag | `string` | ✅ | string |  |  |  |  |
| new_asset_sha256 | `string` | ✅ | string |  |  |  |  |
| current_pointer | `string` | ✅ | string |  |  |  |  |
| update_available | `boolean` | ✅ | boolean |  |  |  |  |
| up_to_date | `boolean` | ✅ | boolean |  |  |  |  |
| save_old | `boolean` | ✅ | boolean |  |  |  |  |
| old_removed | `boolean` | ✅ | boolean |  |  |  |  |
| dry_run | `boolean` | ✅ | boolean |  |  |  |  |
| applied | `boolean` | ✅ | boolean |  |  |  |  |
| repository | `string` |  | string |  |  |  |  |
| previous_channel | `string` |  | string |  |  |  |  |
| new_channel | `string` |  | string |  |  |  |  |
| track_switched | `boolean` |  | boolean |  |  |  |  |
| previous_installation_id | `string` |  | string |  |  |  |  |
| previous_release_tag | `string` |  | string |  |  |  |  |
| previous_asset_sha256 | `string` |  | string |  |  |  |  |
| new_installation_id | `string` |  | string |  |  |  |  |
| new_asset_name | `string` |  | string |  |  |  |  |
| removed_opposing_tracks | `array` |  | string |  |  |  |  |
| journal_id | `string` |  | string |  |  |  |  |
| install_journal_id | `string` |  | string |  |  |  |  |
| lock_path | `string` |  | string |  |  |  |  |

## hardware

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.hardware/v1` |  |  |  |  |
| collected_at | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| host | `object` | ✅ | object |  |  |  |  |
| host.os | `string` | ✅ | string |  |  |  |  |
| host.arch | `string` | ✅ | string |  |  |  |  |
| host.platform | `string` |  | string |  |  |  |  |
| host.platform_version | `string` |  | string |  |  |  |  |
| host.kernel_version | `string` |  | string |  |  |  |  |
| host.x64_level | `string` |  | string |  |  |  |  |
| host.glibc_version | `string` |  | string |  |  |  |  |
| host.windows_build | `integer` |  | integer |  |  |  |  |
| host.macos_version | `string` |  | string |  |  |  |  |
| host.wsl | `boolean` |  | boolean |  |  |  |  |
| host.container | `boolean` |  | boolean |  |  |  |  |
| host.mount_fs | `string` |  | string |  |  |  |  |
| host.mount_noexec | `boolean` |  | boolean |  |  |  |  |
| cpu | `object` | ✅ | object |  |  |  |  |
| cpu.vendor | `string` |  | string |  |  |  |  |
| cpu.brand | `string` |  | string |  |  |  |  |
| cpu.physical_cores | `integer` | ✅ | `1 <= x ` |  |  |  |  |
| cpu.logical_cores | `integer` | ✅ | `1 <= x ` |  |  |  |  |
| cpu.cache_l2_kb | `integer` |  | `0 <= x ` |  |  |  |  |
| cpu.cache_l3_kb | `integer` |  | `0 <= x ` |  |  |  |  |
| cpu.hybrid | `boolean` |  | boolean |  |  |  |  |
| cpu.simd | `array` | ✅ | string |  |  |  |  |
| memory | `object` | ✅ | object |  |  |  |  |
| memory.total_mb | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| memory.available_mb | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| gpus | `array` | ✅ | object |  |  |  |  |
| gpus[].index | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| gpus[].name | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| gpus[].vendor | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| gpus[].vendor_id | `string` |  | string |  |  |  |  |
| gpus[].device_id | `string` |  | string |  |  |  |  |
| gpus[].kind | `string` | ✅ | `discrete` `integrated` `virtual` `unknown` |  |  |  |  |
| gpus[].confidence | `string` |  | `high` `medium` `low` |  |  |  |  |
| gpus[].evidence | `string` |  | string |  |  |  |  |
| gpus[].source | `string` |  | string |  |  |  |  |
| gpus[].dedicated_vram_mb | `integer` |  | `0 <= x ` |  |  |  |  |
| gpus[].shared_mem_mb | `integer` |  | `0 <= x ` |  |  |  |  |
| gpus[].driver_version | `string` |  | string |  |  |  |  |
| gpus[].render_node | `string` |  | string |  |  |  |  |
| gpus[].bus_info | `string` |  | string |  |  |  |  |
| gpus[].accessible | `boolean` |  | boolean |  |  |  |  |
| gpus[].access_note | `string` |  | string |  |  |  |  |
| runtimes | `array` | ✅ | object |  |  |  |  |
| runtimes[].name | `string` | ✅ | string |  |  |  |  |
| runtimes[].library | `string` | ✅ | string |  |  |  |  |
| runtimes[].available | `boolean` | ✅ | boolean |  |  |  |  |
| runtimes[].version | `string` |  | string |  |  |  |  |
| runtimes[].detail | `string` |  | string |  |  |  |  |
| candidate_backends | `array` | ✅ | string |  |  |  |  |
| warnings | `array` | ✅ | [warning](#warning) |  |  |  |  |
| experimental | `boolean` |  | boolean |  |  |  |  |

## preflight

No description provided for this model.

#### Type: `object`

| Property | Type | Required | Possible values | Deprecated | Default | Description | Examples |
| -------- | ---- | -------- | --------------- | ---------- | ------- | ----------- | -------- |
| schema | `const` | ✅ | `onemoreffmpeg.preflight/v1` |  |  |  |  |
| installation_id | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| fingerprint | `string` | ✅ | [`^[0-9a-f]{64}$`](https://regex101.com/?regex=%5E%5B0-9a-f%5D%7B64%7D%24) |  |  |  |  |
| scope | `string` | ✅ | `auto` `hardware` `all` `targeted` `format` |  |  |  |  |
| collected_at | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| summary | `object` | ✅ | object |  |  |  |  |
| summary.total | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| summary.supported | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| summary.verified | `integer` |  | `0 <= x ` |  |  |  |  |
| summary.declared_but_failed | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| summary.not_declared | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| summary.skipped | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| checks | `array` | ✅ | object |  |  |  |  |
| checks[].kind | `string` | ✅ | `encoder` `decoder` `hwaccel` `filter` |  |  |  |  |
| checks[].name | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| checks[].media_type | `string` |  | string |  |  |  |  |
| checks[].codec_family | `string` |  | string |  |  |  |  |
| checks[].backend | `string` |  | string |  |  |  |  |
| checks[].declared | `boolean` | ✅ | boolean |  |  |  |  |
| checks[].status | `string` | ✅ | `supported` `declared_but_failed` `not_declared` `skipped` |  |  |  |  |
| checks[].verification_stage | `string` |  | `smoke_tested` `input_decode_verified` `output_verified` `playback_verified` `failed` `not_declared` `skipped` |  |  |  |  |
| checks[].verified | `boolean` |  | boolean |  |  |  |  |
| checks[].verify_stages | `array` |  | string |  |  |  |  |
| checks[].verify_commands | `array` |  | object |  |  |  |  |
| checks[].verify_commands[].tool | `string` | ✅ | string |  |  |  |  |
| checks[].verify_commands[].phase | `string` | ✅ | string |  |  |  |  |
| checks[].verify_commands[].command_line | `string` | ✅ | string |  |  |  |  |
| checks[].failure_reason | `string` |  | string |  |  |  |  |
| checks[].hint | `string` |  | string |  |  |  |  |
| checks[].command_line | `string` |  | string |  |  |  |  |
| checks[].exit_code | `integer` |  | integer |  |  |  |  |
| checks[].duration_ms | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| checks[].stderr_summary | `string` |  | string |  |  |  |  |
| checks[].raw_stderr | `string` |  | string |  |  |  |  |
| format_probes | `array` | ✅ | object |  |  |  |  |
| format_probes[].format | `string` | ✅ | Length: `string >= 1` |  |  |  |  |
| format_probes[].encoders | `array` | ✅ | Length: `string >= 1` |  |  |  |  |
| format_probes[].media_types | `array` |  | string |  |  |  |  |
| format_probes[].encoder_details | `array` |  | object |  |  |  |  |
| format_probes[].encoder_details[].name | `string` | ✅ | string |  |  |  |  |
| format_probes[].encoder_details[].media_type | `string` |  | string |  |  |  |  |
| format_probes[].encoder_details[].codec_family | `string` |  | string |  |  |  |  |
| format_probes[].codec_key | `string` |  | string |  |  |  |  |
| format_probes[].declared | `boolean` | ✅ | boolean |  |  |  |  |
| format_probes[].status | `string` | ✅ | `supported` `declared_but_failed` `not_declared` `skipped` |  |  |  |  |
| format_probes[].verification_stage | `string` |  | `smoke_tested` `input_decode_verified` `output_verified` `playback_verified` `failed` `not_declared` `skipped` |  |  |  |  |
| format_probes[].verified | `boolean` |  | boolean |  |  |  |  |
| format_probes[].verify_stages | `array` |  | string |  |  |  |  |
| format_probes[].verify_commands | `array` |  | object |  |  |  |  |
| format_probes[].verify_commands[].tool | `string` | ✅ | string |  |  |  |  |
| format_probes[].verify_commands[].phase | `string` | ✅ | string |  |  |  |  |
| format_probes[].verify_commands[].command_line | `string` | ✅ | string |  |  |  |  |
| format_probes[].failure_reason | `string` |  | string |  |  |  |  |
| format_probes[].hint | `string` |  | string |  |  |  |  |
| format_probes[].command_line | `string` |  | string |  |  |  |  |
| format_probes[].exit_code | `integer` |  | integer |  |  |  |  |
| format_probes[].duration_ms | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| format_probes[].stderr_summary | `string` |  | string |  |  |  |  |
| format_probes[].raw_stderr | `string` |  | string |  |  |  |  |
| warnings | `array` | ✅ | [warning](#warning) |  |  |  |  |
| experimental | `boolean` |  | boolean |  |  |  |  |
| fingerprint_strength | `string` |  | `params_only` `full_sha256` `sampled_sha256` `stat_only` |  |  |  |  |
| subtitle_mode | `string` |  | string |  |  |  |  |
| subtitle_format | `string` |  | string |  |  |  |  |
| input_source | `object` |  | object |  |  |  |  |
| input_source.path | `string` | ✅ | string |  |  |  |  |
| input_source.source_type | `string` | ✅ | `local` `smb` |  |  |  |  |
| input_source.size_bytes | `integer` | ✅ | `0 <= x ` |  |  |  |  |
| input_source.smb_dialect | `string` |  | string |  |  |  |  |
| input_source.remote_share | `string` |  | string |  |  |  |  |
| input_source.mount_point | `string` |  | string |  |  |  |  |
| input_source.authenticated | `boolean` |  | boolean |  |  |  |  |
| input_source.transfer_mode | `string` | ✅ | string |  |  |  |  |
| input_source.chunk_size_bytes | `integer` |  | `0 <= x ` |  |  |  |  |
| input_source.chunks_read | `integer` |  | `0 <= x ` |  |  |  |  |
| input_source.staged_bytes | `integer` |  | `0 <= x ` |  |  |  |  |
| input_source.transfer_ms | `integer` |  | `0 <= x ` |  |  |  |  |
| input_source.detected_streams | `array` |  | string |  |  |  |  |
| input_source.video_decode_ok | `boolean` |  | boolean |  |  |  |  |
| input_source.audio_decode_ok | `boolean` |  | boolean |  |  |  |  |
| input_source.decode_reason | `string` |  | string |  |  |  |  |
| input_source.decode_error | `string` |  | string |  |  |  |  |
| input_source.decode_hint | `string` |  | string |  |  |  |  |
| input_source.smb_health | `object` |  | object |  |  |  |  |
| input_source.smb_health.samples | `integer` |  | `0 <= x ` |  |  |  |  |
| input_source.smb_health.failed_samples | `integer` |  | `0 <= x ` |  |  |  |  |
| input_source.smb_health.avg_rtt_ms | `number` |  | `0 <= x ` |  |  |  |  |
| input_source.smb_health.p95_rtt_ms | `number` |  | `0 <= x ` |  |  |  |  |
| input_source.smb_health.jitter_ms | `number` |  | `0 <= x ` |  |  |  |  |
| input_source.smb_health.throughput_mbps | `number` |  | `0 <= x ` |  |  |  |  |
| input_source.smb_health.healthy | `boolean` |  | boolean |  |  |  |  |
| status_filter | `array` |  | string |  |  |  |  |
| tag_filter | `array` |  | string |  |  |  |  |
| unfiltered_total | `integer` |  | `0 <= x ` |  |  |  |  |
| cache_hit | `boolean` |  | boolean |  |  |  |  |
| hardware_summary | `object` |  | object |  |  |  |  |
| hardware_summary.os | `string` | ✅ | string |  |  |  |  |
| hardware_summary.arch | `string` | ✅ | string |  |  |  |  |
| hardware_summary.wsl | `boolean` |  | boolean |  |  |  |  |
| hardware_summary.physical_cores | `integer` | ✅ | `1 <= x ` |  |  |  |  |
| hardware_summary.logical_cores | `integer` | ✅ | `1 <= x ` |  |  |  |  |
| hardware_summary.simd | `array` | ✅ | string |  |  |  |  |
| hardware_summary.gpu_vendors | `array` | ✅ | string |  |  |  |  |
| hardware_summary.discrete_gpus | `array` | ✅ | string |  |  |  |  |
| hardware_summary.integrated_gpus | `array` | ✅ | string |  |  |  |  |
| hardware_summary.candidate_backends | `array` | ✅ | string |  |  |  |  |


---

Markdown generated with [jsonschema-markdown](https://github.com/elisiariocouto/jsonschema-markdown).
