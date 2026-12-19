# `--where` Expression Reference (`expr-lang`, v1.4+)

`one-more-ffmpeg` uses [expr-lang/expr](https://expr-lang.org/) for server-side boolean filtering via `--where "<expression>"`.

## 1. Core Rules

1. **Structured Output Only**: `--where` is **only** accepted with structured `--output-format`:
   - `json` (`omf.*/v2` single envelope)
   - `ndjson` (`omf.*/v2` streaming frames)
   - `cbor` (RFC 8949 deterministic CBOR; requires `--output <file>` or piped stdout — never dumps raw binary to an interactive TTY)
   - `cbor-seq` (RFC 8742 streaming CBOR sequence; requires `--output <file>` or piped stdout)
2. **Human `text` Mode**: Human-readable `text` mode (the default) **rejects `--where` with `OMF-E1001`**. Use native human flags instead:
   - `--match <substring>` (capabilities lists)
   - `--flags <flag>` (capabilities lists, e.g. `--flags Audio`)
   - `--status <status>` (`preflight`, e.g. `--status verified`)
   - `--detail compact|standard|full`, `--limit N`, `--cursor <token>`, `--output <file>` still work in `text` mode.
3. **Legacy `--json` Flag**: `--where` is rejected under legacy `--json` (`omf.*/v1`) with `OMF-E1001`; switch to `--output-format json`.
4. **Filter-Before-Project**: `--where` always evaluates against the full canonical wire schema **before** `--detail compact|standard` trims fields and before `--limit`/`--cursor` paginates.

---

## 2. Shell Quoting Rules (Important!)

Always wrap the entire `--where` expression in **double quotes** (`"..."`) and use **single quotes** (`'...'`) for string literals inside the expression.

If you omit outer quotes, your shell splits spaces and `&&` before `one-more-ffmpeg` runs, producing `OMF-E7001: unexpected positional arguments`:

```powershell
# WRONG (PowerShell / Bash splits on spaces and &&)
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --where verified == true && kind == 'encoder'

# RIGHT (PowerShell, Bash, Zsh, CMD)
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --where "verified == true && kind == 'format'"
```

---

## 3. Operators & Strict Wire Types

Expressions are compiled against a **strict typed schema** per command (`expr.Env(schema)` + `expr.AsBool()`). Implicit type coercion is disallowed:

| Value Type | Valid Literals | Invalid Examples (fail with `OMF-E1001`) |
| --- | --- | --- |
| `bool` | `true`, `false` (or bare `verified`, `!verified`) | `verified == 1`, `verified == 'ok'`, `verified == ok` |
| `string` | `'audio'`, `'official'` | `status == supported` (unquoted identifier) |
| `int` / `uint64` | `0`, `4096` | `dedicated_vram_mib >= '4096'` |
| `[]string` | `'stable' in channels`, `len(encoders) >= 2` | `channels == 'stable'` |
| nullable `bool` (`hwaccel`, `accessible`) | `hwaccel == true`, `hwaccel != true`, `hwaccel == nil` | `hwaccel == 'true'` |

Common operators:
- Comparison: `==`, `!=`, `<`, `<=`, `>`, `>=`
- Logical: `&&` (and), `||` (or), `!` (not)
- String: `contains`, `startsWith`, `endsWith`, `matches` (regex)
- Membership / length: `'item' in list_field`, `len(list_field) > 0`

---

## 4. Supported Commands (9 List Commands)

### 4.1 `capabilities <kind>` (all 15 kinds)
Applies to: `encoders`, `decoders`, `codecs`, `filters`, `formats`, `muxers`, `demuxers`, `devices`, `hwaccels`, `protocols`, `bsfs`, `pix-fmts`, `layouts`, `sample-fmts`, `buildconf`.

| Field | Type | Notes |
| --- | --- | --- |
| `name` | `string` | Capability identifier (e.g. `aac`, `libx264`, `h264_nvenc`) |
| `kind` | `string` | Kind name (e.g. `encoders`) |
| `media_type` | `string` | `video`, `audio`, `subtitle`, `data`, or `""` |
| `hardware` | `string` | Hardware backend hint (if any) |
| `hwaccel` | `*bool` | `true`, `false`, or `nil` |
| `description` | `string` | Human description from FFmpeg |
| `flags` | `string` | Parsed FFmpeg capability flags |
| `raw_line` | `string` | Raw FFmpeg output line |

```powershell
one-more-ffmpeg capabilities encoders --output-format json --where "media_type == 'audio'" --limit 5
one-more-ffmpeg capabilities encoders --output-format ndjson --where "media_type == 'video' && hwaccel == true"
one-more-ffmpeg capabilities filters --output-format json --where "name startsWith 'scale'"
```

### 4.2 `capabilities check-args`

| Field | Type | Notes |
| --- | --- | --- |
| `index` | `int` | 0-based command index |
| `command` | `string` | Checked FFmpeg command string |
| `valid` | `bool` | Overall validity |
| `static_valid` | `bool` | Static validation result |
| `probe_status` | `string` | Runtime probe status (e.g. `passed`, `failed`, `skipped`) |
| `mode` | `string` | Validation mode |
| `probe_duration_ms` | `int64` | Probe runtime in milliseconds |

```powershell
one-more-ffmpeg capabilities check-args --output-format json --where "valid == false" -- -i in.mp4 out.mp4
```

### 4.3 `preflight` (both `checks` and `format_probes`)

When probing hardware/encoders (`--scope hardware|all`), `--where` filters `checks`. When probing container formats (`--format ... --codecs ...`), `--where` filters `format_probes`.

| Field | Type | Available On | Notes |
| --- | --- | --- | --- |
| `kind` | `string` | both | `encoder`, `hwaccel`, or `format` (for format probes) |
| `name` | `string` | both | Check name, or container format name for format probes |
| `backend` | `string` | checks | Hardware backend (`nvenc`, `qsv`, `vaapi`, etc.; `""` on format probes) |
| `declared` | `bool` | both | Declared by FFmpeg build |
| `verified` | `bool` | both | Passed live probe / round-trip verification |
| `status` | `string` | both | `supported`, `declared_but_failed`, `not_declared`, `skipped` |
| `failure_reason` | `string` | both | Machine-readable failure reason (if failed) |
| `format` | `string` | format_probes | Container format (e.g. `avi`, `mp4`, `mkv`) |
| `encoders` | `[]string` | format_probes | Tested encoders (e.g. `['h263p', 'libmp3lame']`) |
| `media_types` | `[]string` | format_probes | Stream media types (e.g. `['video', 'audio']`) |
| `codec_key` | `string` | format_probes | Canonical codec combo key (e.g. `h263p+mp3`) |

```powershell
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format json --where "verified == true"
one-more-ffmpeg preflight --codecs h263p+libmp3lame --format avi --output-format ndjson --where "format == 'avi' && 'h263p' in encoders"
one-more-ffmpeg preflight --scope hardware --output-format json --where "verified == true && kind == 'encoder'"
```

### 4.4 `detect`

| Field | Type | Notes |
| --- | --- | --- |
| `id` | `string` | Installation ID |
| `version` | `string` | Detected FFmpeg version string |
| `status` | `string` | `ok`, `broken`, etc. |
| `ffmpeg` / `ffprobe` / `ffplay` | `string` | Binary paths |
| `root_dir` | `string` | Installation root directory |
| `sources` | `[]string` | Discovery sources (e.g. `['path']`, `['managed']`) |
| `fingerprint` | `string` | Installation fingerprint |

```powershell
one-more-ffmpeg detect --output-format json --where "status == 'ok' && 'path' in sources"
```

### 4.5 `hardware`

| Field | Type | Notes |
| --- | --- | --- |
| `index` | `int` | GPU index |
| `name` | `string` | GPU model name |
| `vendor` | `string` | `nvidia`, `amd`, `intel`, `apple`, etc. |
| `kind` | `string` | `discrete`, `integrated`, etc. |
| `dedicated_vram_mib` | `uint64` | Dedicated VRAM in MiB |
| `driver_version` | `string` | Driver version |
| `accessible` | `*bool` | Runtime accessibility probe result |

```powershell
one-more-ffmpeg hardware --output-format json --where "vendor == 'nvidia' && dedicated_vram_mib >= 4096"
```

### 4.6 `provider list`

| Field | Type | Notes |
| --- | --- | --- |
| `id` | `string` | Provider ID (`official`, `martin-riedl`, or custom) |
| `repository` | `string` | Source repository / domain |
| `channels` | `[]string` | Supported channels (`daily`, `stable`) |
| `variants` | `[]string` | Supported variants (`gpl`, `lgpl`, `nonfree`) |
| `linkages` | `[]string` | Supported linkages (`static`, `shared`) |
| `redistributable` | `bool` | Whether builds are redistributable |

```powershell
one-more-ffmpeg provider list --output-format json --where "id == 'official' && 'stable' in channels"
```

### 4.7 `journal list`

| Field | Type | Notes |
| --- | --- | --- |
| `id` | `string` | Journal record ID |
| `action` | `string` | Operation (`install`, `uninstall`, `upgrade`, `env.set`, etc.) |
| `status` | `string` | `pending`, `committed`, `rolled_back`, `failed` |
| `target` | `string` | Target path or identifier |
| `created_at` / `updated_at` | `string` | RFC 3339 timestamps |

```powershell
one-more-ffmpeg journal list --output-format json --where "status == 'pending'"
```

### 4.8 `validate` & 4.9 `doctor`

| Field | Type | Notes |
| --- | --- | --- |
| `name` | `string` | Check name |
| `ok` | `bool` | Whether the check passed |
| `detail` | `string` | Check detail message |

```powershell
one-more-ffmpeg doctor --output-format json --where "ok == false"
one-more-ffmpeg validate --output-format json --where "name contains 'ffmpeg'"
```

---

## 5. Commands That Do NOT Support `--where`

All non-list commands explicitly reject `--where` with `OMF-E1001`:
- `capabilities all`, `capabilities topic`, `capabilities options`, `capabilities common-args`, `capabilities inspect`, `capabilities batch`
- `version`, `resolve`, `download`, `install`, `uninstall`, `upgrade`, `one-key-install-ffmpeg`, `one-key-uninstall-ffmpeg`, `update`
- `env status`, `env set`, `env unset`, `env rollback`
- `provider add`
- `journal rollback`, `journal prune`
- `completion *`

---

## 6. Troubleshooting Common Errors

- **`OMF-E7001: unexpected positional arguments`**: You forgot to wrap `--where "..."` in outer double quotes.
- **`OMF-E1001: --where requires structured --output-format`**: You passed `--where` in human `text` mode (or legacy `--json`). Add `--output-format json` (or `ndjson`/`cbor`/`cbor-seq`), or use `--match`/`--flags`/`--status` in text mode.
- **`OMF-E1001: compile filter ... unknown name <x>`**: Check the error's `cause` field (`available fields: ...`) or use tab-completion (`--where <TAB>`).
- **`OMF-E1001: compile filter ... mismatched types bool and int/string`**: Use boolean literals (`true`/`false`), not `1` or `'ok'`.
- **`OMF-E1001: refusing to write raw binary CBOR to an interactive terminal`**: Pass `--output <file>` or pipe stdout when using `--output-format cbor` or `cbor-seq`.
