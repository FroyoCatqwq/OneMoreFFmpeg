# OneMoreFFmpeg v1.3.0-pre4 (Prerelease)

> ⚠️ **Prerelease Notice**: `v1.3.0-pre4` is a preview build on `feat/v1.3`. Both `hardware` and `preflight` remain marked `[experimental]` until `v1.3.0` graduates to stable. Install/upgrade via `one-more-ffmpeg update --prerelease --apply`.

## Highlights / 本次更新亮点

### 1. Self-Update Automatically Refreshes Installed Shell Completions（自更新自动刷新 Shell 自动补全）
- Added **`one-more-ffmpeg completion update`** (alias `refresh`): scans the 5 supported shells (`bash`, `zsh`, `fish`, `pwsh`, `powershell`) and refreshes **only** shells that already have a managed `# >>> OneMoreFFmpeg completion >>>` hook (or dedicated fish completion file), leaving untouched shells clean.
- **`one-more-ffmpeg update --apply`** now invokes the newly replaced executable (`completion update --quiet`) right after atomic binary replacement so shell hooks stay aligned with the new CLI version and prints the active shell's `reload:` command (pass `--no-completion-refresh` to opt out).
- Updated dynamic completion candidates to include `completion update`, `preflight --all`, `preflight --media-type`, and common image/container formats (`jpg`, `png`, `mkv`, `mp3`, `srt`, etc.).

### 2. Explicit Required Targets & True `--all` Probing for `preflight`（强制显式目标参数与 `--all` 全量探测）
- **Removed partial default `auto` scope**: bare `one-more-ffmpeg preflight` and bare `one-more-ffmpeg preflight --format <fmt>` (without `--codec`/`--codecs`/`--all`) now fail fast with **`OMF-E7001`** and actionable usage examples (`--scope auto` is rejected with `OMF-E7005`; `--scope hardware` remains available for hardware-only scans).
- **`one-more-ffmpeg preflight --all`** probes **all** declared non-experimental encoders across `video`, `audio`, `image`, and `subtitle` plus all declared `hwaccels` (with CPU-scaled parallelism of 4–10 workers, completing 230+ probes in ~2.5s on modern hosts).
- Added **`--media-type video,audio,image,subtitle`** (repeatable or comma-separated) to select any combination of encoder media types.

### 3. Media-Aware Format Filtering & Image/Container Extension Mapping（按格式媒体类型精准筛选与扩展名解析）
- Added `internal/feature/preflight/format_resolve.go`:
  - Dynamically resolves image extensions (`jpg`, `jpeg`, `png`, `bmp`, `tiff`, `exr`, `qoi`, `jxl`, etc.) via FFmpeg's declared `image2` `Common extensions` (with `-update 1` and strict codec-family verification so `image2` never produces false positives for mismatched codecs like PNG-in-`.jpg`).
  - Resolves common container extensions (`mkv`/`mka`/`mks` → `matroska`, `ts`/`m2ts` → `mpegts`, `m4a` → `ipod`/`mp4`, `vtt` → `webvtt`, etc.).
  - Dynamically classifies formats via FFmpeg `MimeType` and `MuxerDefaults`: image formats test **only** image encoders, audio formats test **only** audio encoders, subtitle formats test **only** subtitle encoders, and video/multi-stream containers test `video + audio + subtitle` (overridable via `--media-type`).
- Clean terminal output: `preflight --format <fmt> --all` displays `supported` entries cleanly and folds incompatible/unavailable entries into a concise summary line (`--raw` and `--json` preserve every entry).

### 4. Adaptive Constrained-Codec Probing（特殊条件编码器自适应探测与动态重试）
- Added `internal/feature/preflight/adaptive.go`:
  - Built-in specification profiles for codecs with strict resolution, frame-rate, pixel-format, sample-rate, channel-layout, or bitmap-subtitle constraints: `h261`, `h263`, `h263p`, `mpeg1video`, `mpeg2video` (`mpeg2_qsv`/`mpeg2_vaapi`), `dvvideo`, `dnxhd`, `xface`, `vbn`, `ljpeg`, `g726`/`g726le`, `g723_1`, `libopencore_amrnb`, `libvo_amrwbenc`/`g722`, `nellymoser`, `roq_dpcm`, and bitmap subtitles (`dvdsub`, `dvbsub`, `xsub` via an embedded zero-dependency 2×2 PGS `.sup` sample + 4-color `dvdsub` pipeline for `xsub`).
  - Dynamic retry engine: when an unknown encoder fails on default inputs, parses FFmpeg `stderr` and `-h encoder=<name>` for valid dimensions, frame rates, pixel formats, sample rates, channel layouts, or bitmap subtitle constraints and automatically retries once.
  - Prints active codec constraints as a concise `note:` line (and `hint` in JSON) when a constrained encoder succeeds, and marks native-DSD-only encoders (`dsd_msbf`) as `skipped`.
- Fixed `isExperimentalEncoder` to match decoded human-readable capability flags (`"Audio, Experimental"`) so experimental encoders are accurately excluded from `--all`.

## Quick Examples / 快速示例

```bash
# Refresh installed shell completions (also runs automatically after update --apply)
one-more-ffmpeg completion update

# Probe ALL declared non-experimental encoders (video+audio+image+subtitle) + hwaccels
one-more-ffmpeg preflight --all
one-more-ffmpeg preflight --all --media-type video,audio

# Adaptive constrained-codec verification (H.261, H.263, MPEG-1/2, DV, DNxHD, bitmap subtitles)
one-more-ffmpeg preflight --codecs h261,h263,mpeg1video,mpeg2video,dvvideo,dnxhd,dvdsub,dvbsub,xsub

# Output format compatibility (extensions + media-aware --all + multi-stream '+' combos)
one-more-ffmpeg preflight --format mp4 --codecs mpeg1video+mp2,libx264+aac,flv+aac
one-more-ffmpeg preflight --format mp4 --all --media-type video,audio
one-more-ffmpeg preflight --format webp --all
one-more-ffmpeg preflight --format jpg --all
one-more-ffmpeg preflight --format png --codec png
one-more-ffmpeg preflight --format mp3 --all
one-more-ffmpeg preflight --format srt --all
```

## Verification Summary
- `go test -count=1 ./...` — 37/37 packages PASS
- `go test -race` (`completion`, `hardware`, `preflight`, `cli`) — 0 data races
- `go vet` (Windows + Linux `amd64`), `golangci-lint ./internal/...`, `govulncheck`, `actionlint`, `goreleaser check` — 0 issues
- Python modular E2E (`pytest test/e2e`) — 66 passed, 5 skipped; Robot Framework — 5/5 PASS
- Live verified on Windows 11 (RTX 4060 + Radeon 610M) and WSL2 Arch Linux (`CGO_ENABLED=0` + `purego` `/dev/dxg`)

Full Changelog: [CHANGELOG.md](https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/feat/v1.3/docs/releases/CHANGELOG.md)
