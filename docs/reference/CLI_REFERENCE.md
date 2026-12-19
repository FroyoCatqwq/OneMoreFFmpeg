<!-- 本文件由 cmd/omf-docgen（基于 urfave/cli-docs/v3）自动生成，请勿手工修改。 -->

# CLI 全量命令与参数参考（自动生成）

> 本文档直接从 Go 源码中的 `internal/cli` 命令树自动提取，涵盖全部全局选项、子命令、别名与实验性/废弃标注。

# NAME

one-more-ffmpeg - Manage FFmpeg discovery, download, installation and environment

# SYNOPSIS

one-more-ffmpeg

```
[--compact]
[--cursor]=[value]
[--detail]=[value]
[--github-mirror]=[value]
[--in-detail-usage|--usage]
[--limit]=[value]
[--log-level]=[value]
[--no-cache]
[--output-format]=[value]
[--output]=[value]
[--proxy]=[value]
[--quiet]
[--raw]
[--where]=[value]
```

**Usage**:

```
one-more-ffmpeg [GLOBAL OPTIONS] [command [COMMAND OPTIONS]] [ARGUMENTS...]
```

# GLOBAL OPTIONS

**--compact**: emit dense, line-oriented output for external tools (jq, head, less, rg, grep, awk, cut) (default: false)

**--cursor**="": pagination cursor for list/stream outputs

**--detail**="": projection detail level: compact|standard|full (default: compact; all levels supported with experimental --where)

**--github-mirror**="": GitHub download acceleration: auto (default: direct + dynamic mirror pool), fast (probe mirror pool first), off, or https:// mirror URL(s)

**--in-detail-usage, --usage**: print the detailed usage guide (global, or scoped to a top-level command) (default: false)

**--limit**="": maximum items to return for list/stream outputs (default: 0)

**--log-level**="": error|warn|info|debug|trace

**--no-cache**: bypass local probe and capability caches (default: false)

**--output**="": write output atomically to file (recommended for binary cbor/cbor-seq)

**--output-format**="": output format: text|json|ndjson|cbor|cbor-seq (experimental --where supports json|ndjson across compact|standard|full)

**--proxy**="": HTTP/HTTPS/SOCKS5 proxy URL (auto-detects OS system proxy on Windows/macOS and HTTP_PROXY/HTTPS_PROXY/ALL_PROXY on Linux)

**--quiet**: only log errors (default: false)

**--raw**: include raw FFmpeg output fields (omitted by default) (default: false)

**--where**="": [EXPERIMENTAL] expr-lang predicate filter (not field projection; pipe to jq to select fields) over active JSON/NDJSON output (compact|standard|full; item fields filter arrays, top-level fields gate the whole document)


# COMMANDS

## version

show build and runtime information

## detect

discover existing FFmpeg trio installations (read-only)

**--dir**="": explicit FFmpeg trio directory or executable path

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--no-validate**: skip running ffmpeg validation commands (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

## validate

validate one FFmpeg installation (read-only)

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": validate a previously detected installation id

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--no-validate**: skip running ffmpeg validation commands (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

## capabilities

query FFmpeg capabilities from a detected or specified installation

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter list entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--help-topic**="": query only one FFmpeg help topic: basic|common|long|full|formats|format=<name>|decoder=<name>|encoder=<name>|filter=<name>|muxer=<name>|demuxer=<name>|bsf=<name>|protocol=<name>|common-args=-<arg>|common-args=[-<arg1>|-<arg2>]

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter list entries or help options by case-insensitive substring

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--only**="": run and output only one list: formats|muxers|demuxers|devices|decoders|encoders|codecs|filters|hwaccels|protocols|bsfs|pixel_formats|channel_layouts|sample_formats|buildconf

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### all

run all FFmpeg capability probes

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### list

query one capability list: formats|muxers|demuxers|devices|decoders|encoders|codecs|filters|hwaccels|protocols|bsfs|pixel_formats|channel_layouts|sample_formats|buildconf

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### topic, help-topic

query help for one FFmpeg topic (e.g. basic, long, full, formats, format=mp4, encoder=libx264, filter=scale)

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter parsed options by case-insensitive substring (section, name, type, flags, description, or enum values)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

**--topic**="": help topic: basic|common|long|full|formats|format=<name>|decoder=<name>|encoder=<name>|filter=<name>|muxer=<name>|demuxer=<name>|bsf=<name>|protocol=<name>|common-args=-<arg>|common-args=[-<arg1>|-<arg2>]

### options, common

query and parse common FFmpeg CLI options (basic, long, or full; default: long)

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter parsed options by case-insensitive substring (section, name, type, flags, description, or enum values)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--scope**="": common option scope: basic|long|full (default: long)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### common-args

query one FFmpeg argument or bracket list (e.g. -bufsize or [-bufsize|-crf])

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--help-topic, --topic**="": limit parameter lookup to a specific FFmpeg help topic (e.g. encoder=libx264, format=mp4, formats, long, full)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### inspect, expr

inspect compound FFmpeg arguments and filter chains (e.g. -vf yadif,crop=640:480)

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### batch

run multiple capability queries in one command (lists, topics, options, common-args, inspect, all)

**--all**: include the full capability set probe in the batch (default: false)

**--cache-dir**="": capability cache directory

**--common-args**="": common-args query expression (repeatable, e.g. -crf or [-bufsize|-crf])

**--dir**="": explicit FFmpeg trio directory or executable path

**--fail-fast**: abort the batch on the first failing item instead of collecting per-item errors (default: false)

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter list entries in the batch by readable flag text or FFmpeg flag code

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--inspect**="": compound FFmpeg argument/filter expression to inspect (repeatable, e.g. "-vf yadif,crop=640:480")

**--installation-id**="": capabilities target installation id

**--list**="": comma-separated capability list kind(s) (repeatable, e.g. encoders,decoders)

**--match**="": filter list/topic/options entries in the batch by case-insensitive substring

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--options**="": comma-separated option scope(s): basic|long|full (repeatable)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

**--topic**="": comma-separated help topic(s) (repeatable, e.g. encoder=libx264,decoder=wmv3)

### check-args, check

validate full or partial FFmpeg command(s) via capabilities + live dry-run probe, with fix suggestions (concurrent)

**--cache-dir**="": capability cache directory

**--cmd**="": FFmpeg command or argument snippet to check (repeatable for concurrent checking)

**--concurrency**="": maximum concurrent command checks (default: min(CPU, 8)) (default: 0)

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--static-only**: skip live FFmpeg dry-run probe and run static capability analysis only (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### encoders

list supported encoders

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### decoders

list supported decoders

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### codecs

list supported codecs

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### filters

list supported filters

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### formats

list supported file formats (muxers and demuxers)

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### muxers

list supported muxers

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### demuxers

list supported demuxers

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### devices

list supported devices

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### hwaccels

list supported hardware acceleration methods

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### protocols

list supported protocols

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### bsfs

list supported bitstream filters

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### pix-fmts, pixel-formats, pixel_formats

list supported pixel formats

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### layouts, channel-layouts, channel_layouts

list supported channel layouts

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### sample-fmts, sample-formats, sample_formats

list supported sample formats

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

### buildconf

list FFmpeg build configuration flags

**--cache-dir**="": capability cache directory

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--flags**="": filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--installation-id**="": capabilities target installation id

**--match**="": filter entries by case-insensitive substring (name or description)

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

## hardware

probe host CPU/SIMD, memory, GPUs (discrete vs integrated), and acceleration runtimes

**--include-virtual**: include virtual/software renderers (e.g. Microsoft Basic Render Driver, llvmpipe) (default: false)

**--no-runtime-probe**: skip dynamic NVML/CUDA/VAAPI/Vulkan shared-library probes (default: false)

## preflight

run short-chain FFmpeg probes (declared vs runnable) and output format compatibility checks

**--all**: probe all declared non-experimental encoders (video, audio, image, subtitle) + hwaccels; with --format, probes all matching-media encoders (default: false)

**--cache-dir**="": capability cache directory

**--chunk-size-mib**="": chunk size in MiB for SMB/large input staged reads (default: 4) (default: 4)

**--codec**="": single real FFmpeg encoder to probe (video/audio/image/subtitle, e.g. h264_nvenc, h261, aac, png)

**--codecs, --encoder**="": multiple real FFmpeg encoders (comma-separated or repeatable; supports '+' combos with --format and 'all')

**--decoder**="": targeted decoder name(s) to probe (repeatable or comma-separated)

**--dir**="": explicit FFmpeg trio directory or executable path

**--ffmpeg**="": explicit ffmpeg executable path (alternative to --dir)

**--filter**="": targeted filter name(s) to probe (repeatable or comma-separated)

**--format**="": output container/format or image extension (e.g. mp4, matroska, webm, webp, jpg, png, mp3, srt); requires --codec/--codecs/--all

**--hwaccel**="": targeted hwaccel backend(s) to probe (repeatable or comma-separated)

**--include-network**: include network Windows drives in default roots (requires --scan) (default: false)

**--include-removable**: include removable Windows drives in default roots (requires --scan) (default: false)

**--input**="": optional local or authenticated SMB2/SMB3 media file (mapped drive or Windows UNC; SMB1 and unmounted smb:// are rejected)

**--installation-id**="": capabilities target installation id

**--max-depth**="": maximum scan depth (default: 8)

**--max-files**="": maximum files visited per scan (default: 200000)

**--media-type**="": filter encoder media types (comma-separated or repeatable): video, audio, image, subtitle

**--no-cache**: do not read or write capability cache (default: false)

**--no-common**: skip common directory discovery (default: false)

**--no-env**: skip environment variable discovery (default: false)

**--no-hardware**: skip host hardware probing before running short-chain FFmpeg checks (default: false)

**--no-path**: skip PATH discovery (default: false)

**--probe-timeout**="": per-process probe timeout in seconds (default: 5)

**--recursive**: recursively scan --dir for ffmpeg-like binaries (default: false)

**--refresh**: ignore existing capability cache (default: false)

**--roots**="": comma-separated scan roots; requires --scan

**--scan**: explicitly scan configured/default roots (default: false)

**--scope**="": optional preset scope: hardware (all declared hwaccels & HW encoders) | all (same as --all)

**--smb-max-jitter-ms**="": maximum allowed SMB probe jitter in ms before forbidding SMB reads (default: 80, env: OMF_SMB_MAX_JITTER_MS) (default: 0)

**--smb-max-rtt-ms**="": maximum allowed SMB P95 probe latency in ms before forbidding SMB reads (default: 150, env: OMF_SMB_MAX_RTT_MS) (default: 0)

**--smb-min-mbps**="": minimum required SMB probe read throughput in MiB/s (default: 5, env: OMF_SMB_MIN_MBPS) (default: 0)

**--status**="": filter results by status (comma-separated or repeatable): supported, verified, declared_but_failed, not_declared, skipped

**--subtitle-format**="": synthetic subtitle fixture format: auto (default) | srt | ass | vtt | pgs | dvdsub | dvbsub

**--subtitle-mode**="": subtitle verification mode for format probes: soft (default) | burn | both | none

**--tag**="": filter results by tag (comma-separated or repeatable): hwaccel, video, audio, image, subtitle, decoder, filter, encoder, format

**--timeout**="": discovery/scan budget in seconds (detect only requires >= --probe-timeout) (default: 10)

**--verify-play**: additionally verify muxed format outputs with headless ffplay playback (requires ffplay binary) (default: false)

## provider

inspect and register FFmpeg release providers

### list

list registered custom providers (offline)

### add

register a custom direct-asset provider

**--apply**: actually write providers.toml (default is dry-run) (default: false)

**--checksums-url**="": optional https checksums url

**--dry-run**: force a preview without writing providers.toml (default: false)

**--id**="": provider id (lowercase)

**--license-hint**="": gpl|lgpl|nonfree|custom

**--mode**="": direct (default, --sha256 required) | directory (URL base, checksum.sha256 + naming convention) (default: direct)

**--name**="": software name in artifact file names (directory mode, e.g. ffmpeg)

**--sha256**="": asset sha256 pin (64 hex)

**--url**="": https asset url

## resolve

resolve one provider release into a pinned asset

**--allow-nonfree**: accept nonfree binaries (local use only) (default: false)

**--linkage**="": static|shared (default: static)

**--provider**="": provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id

**--release-line**="": release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1)

**--target**="": win64|linux64|linuxarm64|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform)

**--track**="": release track: daily (default) | stable (experimental; mutually exclusive with daily; switch via upgrade --track)

**--variant**="": gpl|lgpl|nonfree (default: gpl)

## download

download and verify one pinned asset

**--allow-nonfree**: accept nonfree binaries (local use only) (default: false)

**--dir**="": download directory (absolute)

**--linkage**="": static|shared (default: static)

**--max-bytes**="": per-asset size limit (default: 0)

**--min-speed**="": minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables) (default: 0)

**--provider**="": provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id

**--release**="": offline release JSON (skips resolve)

**--release-line**="": release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1)

**--target**="": win64|linux64|linuxarm64|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform)

**--track**="": release track: daily (default) | stable (experimental; mutually exclusive with daily; switch via upgrade --track)

**--variant**="": gpl|lgpl|nonfree (default: gpl)

## install

extract a downloaded archive and configure PATH for ffmpeg & one-more-ffmpeg (dry-run by default)

**--allow-nonfree**: accept nonfree binaries (local use only) (default: false)

**--apply**: actually install and configure PATH/env (default is dry-run) (default: false)

**--artifact**="": downloaded archive path (absolute)

**--authorize-system**: permit system-scope dry-run preview when not elevated (default: false)

**--emit-trio-lock**: write ffmpeg-trio.lock inside the install directory (default: false)

**--force**: replace an existing install directory (default: false)

**--linkage**="": static|shared (default: static)

**--min-speed**="": minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables) (default: 0)

**--no-current**: do not update the current pointer (also skips env updates) (default: false)

**--no-env**: skip PATH, variable, shim and shell rc updates (default: false)

**--no-path**: do not modify PATH during environment setup (default: false)

**--no-shell-rc**: do not update shell profiles on POSIX (default: false)

**--no-variables**: do not set ONE_MORE_FFMPEG_* variables (default: false)

**--provider**="": provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id

**--release**="": offline release JSON (skips resolve)

**--release-line**="": release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1)

**--system**: write system-level environment scope (requires Administrator/root) (default: false)

**--target**="": win64|linux64|linuxarm64|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform)

**--track**="": release track: daily (default) | stable (experimental; mutually exclusive with daily; switch via upgrade --track)

**--variant**="": gpl|lgpl|nonfree (default: gpl)

## env

inspect or update managed environment and PATH

### status

show current pointer, PATH and key variables

### set

add current/bin to user PATH and set FFmpeg variables

**--apply**: actually write (default is dry-run) (default: false)

**--authorize-system**: explicit user consent for system scope when not already elevated (default: false)

**--no-path**: do not touch PATH (default: false)

**--no-shell-rc**: do not touch ~/.profile (Linux) (default: false)

**--no-variables**: do not touch FFmpeg variables (default: false)

**--system**: write system scope (HKLM / /usr/local/bin + /etc/profile.d); requires elevation (default: false)

### unset

remove managed PATH entries and variables

**--apply**: actually write (default is dry-run) (default: false)

**--authorize-system**: explicit user consent for system scope when not already elevated (default: false)

**--no-path**: do not touch PATH (default: false)

**--no-shell-rc**: do not touch ~/.profile (Linux) (default: false)

**--no-variables**: do not touch FFmpeg variables (default: false)

**--system**: write system scope (HKLM / /usr/local/bin + /etc/profile.d); requires elevation (default: false)

### rollback

restore the previous env state from a journal id

**--apply**: actually roll back (default is dry-run) (default: false)

**--journal**="": journal id

## doctor

check current pointer, trio, PATH and journals (read-only)

**--strict**: exit non-zero (OMF-E6006) when the report is unhealthy (default: false)

## uninstall

remove one managed installation (defaults to current or sole install; dry-run by default)

**--apply**: actually delete (default is dry-run) (default: false)

**--current**: uninstall the active current installation (default: false)

**--installation-id**="": installation_id reported by detect or install

**--provider**="": provider id (with --release-tag)

**--purge**: permanently delete the installation instead of moving it to quarantine (cannot be rolled back) (default: false)

**--release**="": release JSON used to locate the install directory

**--release-tag**="": release tag (with --provider)

**--root**="": installation root under <data-root>/apps

**--unset-env**: also unset managed PATH, variables and shims (skipped when another current install remains) (default: false)

## upgrade

upgrade managed FFmpeg to the latest release (deletes old version unless --save-old)

**--allow-nonfree**: accept nonfree binaries (local use only) (default: false)

**--artifact**="": downloaded archive path (absolute)

**--authorize-system**: permit system-scope dry-run preview when not elevated (default: false)

**--check**: only check whether a newer FFmpeg release is available (no changes) (default: false)

**--dry-run**: preview upgrade without downloading, installing, or deleting the previous version (default: false)

**--emit-trio-lock**: write ffmpeg-trio.lock inside the new install directory (default: false)

**--force**: reinstall even if the latest release matches the current asset sha256 (default: false)

**--installation-id**="": installation_id (from detect or install) to upgrade from

**--linkage**="": static|shared (default: static)

**--min-speed**="": minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables) (default: 0)

**--no-env**: skip PATH, variable, shim and shell rc refresh (default: false)

**--no-path**: do not modify PATH during environment refresh (default: false)

**--no-shell-rc**: do not update shell profile on Unix (default: false)

**--no-variables**: do not update ONE_MORE_FFMPEG_* variables (default: false)

**--provider**="": provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id

**--release**="": offline release JSON (skips online resolve)

**--release-line**="": release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1)

**--root**="": explicit managed installation root to upgrade from (defaults to current or sole install)

**--save-old**: keep the previous FFmpeg installation directory instead of deleting it (default: false)

**--system**: write system environment scope (requires elevation) (default: false)

**--target**="": win64|linux64|linuxarm64|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform)

**--track**="": release track: daily (default) | stable (experimental; mutually exclusive with daily; switch via upgrade --track)

**--variant**="": gpl|lgpl|nonfree (default: gpl)

## one-key-install-ffmpeg, one-install, one-key-install

resolve, download, install FFmpeg and configure environment in one command

**--allow-nonfree**: accept nonfree binaries (local use only) (default: false)

**--artifact**="": downloaded archive path (absolute)

**--authorize-system**: permit system-scope dry-run preview when not elevated (default: false)

**--dry-run**: preview changes without downloading, installing, or modifying environment (default: false)

**--emit-trio-lock**: write ffmpeg-trio.lock inside the install directory (default: false)

**--force**: replace an existing install directory (default: false)

**--linkage**="": static|shared (default: static)

**--min-speed**="": minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables) (default: 0)

**--no-env**: skip PATH, variable, shim and shell rc updates (default: false)

**--no-path**: do not modify PATH during environment setup (default: false)

**--no-shell-rc**: do not update shell profile on Unix (default: false)

**--no-variables**: do not set ONE_MORE_FFMPEG_* variables (default: false)

**--provider**="": provider id: official (Windows/Linux default), martin-riedl (macOS default, optional on Linux with --allow-nonfree), or custom id

**--release**="": offline release JSON (skips resolve)

**--release-line**="": release line: master (daily default), stable (latest nX.Y, experimental), or explicit version (e.g. n9.1 / 9.1)

**--system**: write system environment scope (requires elevation) (default: false)

**--target**="": win64|linux64|linuxarm64|macos-arm64 (install/upgrade require current host platform; resolve/download allow cross-platform)

**--track**="": release track: daily (default) | stable (experimental; mutually exclusive with daily; switch via upgrade --track)

**--variant**="": gpl|lgpl|nonfree (default: gpl)

## one-key-uninstall-ffmpeg, one-uninstall, one-key-uninstall

unset environment and uninstall the active managed FFmpeg in one command

**--authorize-system**: permit system-scope dry-run preview when not elevated (default: false)

**--dry-run**: preview environment cleanup and uninstall without modifying files (default: false)

**--installation-id**="": installation_id reported by detect or install

**--no-env**: skip removing PATH, variables, shims and shell rc entries (default: false)

**--no-path**: do not modify PATH during cleanup (default: false)

**--no-shell-rc**: do not update shell profile on Unix (default: false)

**--no-variables**: do not unset ONE_MORE_FFMPEG_* variables (default: false)

**--purge**: permanently delete the installation instead of moving it to quarantine (cannot be rolled back) (default: false)

**--root**="": explicit installation root under <data-root>/apps (defaults to current or sole install)

**--system**: remove system environment scope (requires elevation) (default: false)

## journal

inspect and roll back install/environment transactions

### list

list transaction journals

### rollback

roll back one install/uninstall/env transaction

**--apply**: actually roll back (default is dry-run) (default: false)

**--journal**="": journal id

## update

check for a newer OneMoreFFmpeg and optionally self-update (default: dry-run)

**--apply**: actually download and install the update (default: false)

**--channel**="": release channel: stable or prerelease (default: auto; stable builds follow stable, prerelease builds follow prerelease+stable)

**--check**: only check for updates without applying (default) (default: false)

**--no-completion-refresh**: skip automatic refresh of installed shell completions after --apply (default: false)

**--prerelease**: include preview/prerelease builds (e.g. v1.2.14-pre1) alongside stable releases (default: false)

**--recover**: recover from a self-update interrupted by a crash (default: false)

## serve

[EXPERIMENTAL] Run local IPC (Named Pipe / Unix socket) or plaintext HTTP JSON-RPC 2.0 server (Linux & Windows; macOS is client-only)

**--idle-timeout**="": optional auto-shutdown after inactivity (Go duration, e.g. 5m; disabled when empty)

**--insecure-http**: explicitly allow plaintext HTTP TCP server (development/LAN testing only; DO NOT expose on public internet) (default: false)

**--listen**="": listen endpoint: local (default Named Pipe/UDS), unix:///path, pipe://name, or http://host:port (requires --insecure-http) (default: local)

**--max-concurrent**="": maximum concurrent RPC requests (default: 16)

**--ready-file**="": atomically write JSON readiness metadata (endpoint, pid, transport) once bound

**--request-timeout**="": per-request execution timeout (Go duration, e.g. 30s, 2m) (default: 60s)

## client

[EXPERIMENTAL] Call a running OneMoreFFmpeg local IPC or HTTP JSON-RPC 2.0 server

**--endpoint**="": server endpoint: local, unix:///path, pipe://name, or http://host:port (env: OMF_RPC_ENDPOINT) (default: local)

**--timeout**="": client request timeout (Go duration, e.g. 10s, 1m) (default: 30s)

### ping

Check server health and metadata via omf.ping

### methods

List RPC methods exported by the server

### call

Invoke any JSON-RPC 2.0 method by name

**--params**="": JSON object passed as JSON-RPC 2.0 params

### exec

Execute a OneMoreFFmpeg command on the server (pass args after --)

**--stream**: stream live NDJSON frames over POST /stream instead of buffered JSON-RPC (default: false)
