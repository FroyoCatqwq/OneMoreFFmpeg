package cli

import (
	"fmt"
	"strings"
)

const detailedUsage = `OneMoreFFmpeg - detailed usage

BASICS
  one-more-ffmpeg <command>               concise human-readable output (default)
  one-more-ffmpeg --json <command>        [DEPRECATED] legacy v1 JSON output on stdout (onemoreffmpeg.result/v1;
                                          scheduled for gradual removal in v1.4.x; migrate to --output-format json)
  one-more-ffmpeg --output-format FMT <cmd>
                                          v2 structured/human pipeline: text|json|ndjson|cbor|cbor-seq
                                          (omf.*/v2; --detail compact|standard|full; --limit N; --cursor C; --output FILE)
  one-more-ffmpeg --output-format json|ndjson [--detail compact|standard|full] --where EXPR <cmd>
                                          [EXPERIMENTAL] dynamic expr-lang filter over active JSON/NDJSON output fields
                                          across compact, standard, and full detail levels (supports nested subfields,
                                          truthy expressions like verify_commands, pipes |, optional chaining ?.,
                                          nil coalescing ??, predicates any/all/filter/map; text/cbor/cbor-seq/--json
                                          are not supported)
  one-more-ffmpeg --compact <command>     dense, line-oriented output for external tools (jq, head, less, more, rg, grep, awk, cut)
  one-more-ffmpeg --raw <command>         include raw FFmpeg output fields (omitted by default;
                                          pix-fmts/sample-fmts/layouts always render full tables:
                                          explained by default, or FFmpeg native raw table with --raw)
  one-more-ffmpeg --proxy URL <cmd>       use http(s):// or socks5(h):// proxy (or ONE_MORE_FFMPEG_PROXY /
                                          HTTP_PROXY / HTTPS_PROXY / ALL_PROXY)
  one-more-ffmpeg --github-mirror M <cmd> GitHub download acceleration: auto (default: direct then gh-proxy),
                                          gh-proxy (gh-proxy first), off (direct only), or https:// mirror URL
  one-more-ffmpeg <command> --help        per-command help (also: --help <command>, help <command>)
  one-more-ffmpeg <command> --usage       per-command detailed usage (also: --usage <command>, --in-detail-usage)
  one-more-ffmpeg --usage                 this full guide (alias: --in-detail-usage)
  one-more-ffmpeg version                 build/runtime information

FFMPEG COMMAND LOGGING
  - Executed ffmpeg/ffprobe/ffplay command lines are hidden by default to keep
    human output clean.
  - Enable logging (--log-level info|debug|trace, or config log.level=debug|trace)
    to print every executed (and cached capability) FFmpeg command to stderr so
    you can copy, paste, and reproduce it directly with FFmpeg.
  - Under --json, stderr stays clean unless --log-level is enabled, while
    'command_line' in capability JSON payloads carries the reproducible command.
  - Pass --quiet to suppress all non-error logs and download progress bars.

DISCOVERY & CAPABILITIES
  detect                                  all discovered installations (PATH, env, common & managed dirs)
  detect --dir C:\ffmpeg                  one explicit directory or executable path
  detect --scan --roots D:\tools          recursive scan of explicit roots (root/drive scan requires Admin/root)
  validate [--dir PATH|--ffmpeg EXE|--installation-id ID]
                                          auto-discovers when omitted; interactive prompt if multiple
                                          (non-interactive/CI/--json lists candidates + hint)
  capabilities                            all 19 capability probes (auto-discovers installation)
  capabilities all                        explicit full capability probe
  capabilities <kind> [--match Q] [--flags F]
                                          single list with readable flags & official ffmpeg.org docs link:
                                          encoders, decoders, codecs, filters, hwaccels, protocols,
                                          bsfs, formats, muxers, demuxers, devices, pix-fmts, layouts,
                                          sample-fmts, buildconf (formats --match resolves mkv/jpg/png/jxl/...
                                          aliases with codec hints; --flags supports comma AND filters like
                                          Video,Timeline, V->V, I,O,8-8-8, planar,32bit)
  capabilities list <kind> [--match Q] [--flags F]
                                          generic single-list query (same as --only <kind>)
  capabilities options [basic|long|full] [--scope basic|long|full] [--match Q]
                                          query and parse common FFmpeg CLI options (alias: common;
                                          default: long; maps to https://ffmpeg.org/ffmpeg-all.html#Options)
  capabilities common-args <-arg | [-args1|-args2]> [--help-topic <topic>] [--json]
                                          query one FFmpeg arg or bracket list (must start with '-',
                                          e.g. -bufsize, [-bufsize|-crf], [-c:v|-b:v|-ac])
  capabilities topic <topic> [--match Q]  query one FFmpeg help topic with readable option flags,
                                          indented enum/flag values & anchored ffmpeg.org docs link
                                          (alias: help-topic; same as --help-topic)
                                          e.g. basic, long, full, formats, format=mp4, format=mkv,
                                          encoder=libopenh264, filter=scale, muxer=mp4, bsf=...,
                                          protocol=..., common-args=-bufsize
  capabilities --help-topic encoder=libx264 [--match Q] --json
                                          runs only '-hide_banner -h encoder=libx264' (schema capability-help/v1)
  capabilities inspect <ffmpeg-expr...>   parse compound FFmpeg arguments & filter chains
                                          (alias: expr; e.g. -vf yadif,crop=640:480,fps=15:round=down,
                                          -c:v libx264 -b:v 512k -f mp4; schema capability-inspect/v1)
  capabilities batch [query...] [--list K] [--topic T] [--options S] [--common-args A] [--inspect E] [--all] [--match Q] [--flags F] [--fail-fast]
                                          execute multiple capability queries concurrently
                                          (e.g. encoders,decoders encoder=libx264,decoder=wmv3
                                          "inspect:-vf yadif,crop=640:480"; schema capability-batch/v1)
  capabilities check-args [cmd...] [--cmd C]... [--static-only] [--concurrency N]
                                          validate full or partial FFmpeg commands concurrently via
                                          static capability analysis + live FFmpeg dry-run probe,
                                          pointing out errors and suggested fixes (alias: check;
                                          schema capability-check-args/v1)
  hardware [--include-virtual] [--no-runtime-probe] [--json]
                                          probe host CPU/SIMD, memory, GPUs (discrete vs
                                          integrated), and acceleration runtimes (schema hardware/v1)
  preflight [--all | --scope hardware|all] [--media-type video,audio,image,subtitle]
            [--codec E] [--codecs E1,E2|all] [--decoder D] [--hwaccel H] [--filter F]
            [--format FMT (--codec E|--codecs E1+E2,E3|--all)]
            [--subtitle-mode soft|burn|both|none] [--subtitle-format auto|srt|ass|vtt|pgs|dvdsub|dvbsub]
            [--input PATH] [--chunk-size-mib 4]
            [--status supported,verified,declared_but_failed,not_declared,skipped]
            [--tag hwaccel,video,audio,image,subtitle,decoder,filter,encoder,format]
            [--smb-max-rtt-ms 150] [--smb-max-jitter-ms 80] [--smb-min-mbps 5]
            [--verify-play]
            [--no-hardware] [--refresh|--no-cache] [--json]
                                          10-frame short-chain FFmpeg probes (declared vs
                                          runnable) + ffprobe/decode round-trip verification (optional
                                          --verify-play ffplay check); requires explicit targets; emits
                                          stderr wait notices after 2s (use --log-level info|debug for
                                          full ffmpeg/ffprobe/ffplay/system command traces)

PROVIDERS / DOWNLOAD / INSTALL
  provider list --json                    built-in official & martin-riedl + your custom providers
  provider add --id my --url https://.../ffmpeg.zip --sha256 <64hex> --apply
      Direct mode (default): one archive URL + SHA-256 pin ('official', 'martin-riedl', and 'custom' ids are reserved).
  provider add --id mydir --mode directory --name ffmpeg --url https://host/ffmpeg --apply
      Directory mode: plain static hosting; resolves latest.txt or --release-line
      and builds file names + checksum.sha256 by the documented convention.
  resolve [--provider official|martin-riedl|ID] [--track daily|stable] [--release-line master|stable|n9.1] --json > release.json
      --provider official (Windows/Linux default): https://github.com/FFmpeg-Builds/FFmpeg-Builds
      (win64|linux64|linuxarm64; daily master snapshot or experimental stable nX.Y lines).
      --provider martin-riedl (macOS 14+ Apple Silicon default; optional on Linux with --allow-nonfree):
      https://ffmpeg.martin-riedl.de/ (separate ffmpeg/ffprobe/ffplay archives, daily or stable).
      --track stable is experimental; daily and stable builds can be switched between but cannot coexist.
      --provider my resolves a custom URL registered via provider add.
  download --release release.json --json
  install --release release.json --json   preview (no writes)
  install --release release.json --apply --emit-trio-lock
                                          install and add ffmpeg + one-more-ffmpeg to PATH/env
                                          (--no-env to skip env; --no-current skips pointer + env;
                                          --system requires Admin/root)
  uninstall [--current|--root DIR|--installation-id ID|--release FILE|--provider P --release-tag T]
            [--unset-env] [--purge] [--apply] [--json]
                                          defaults to current or sole managed install (dry-run by default);
                                          --installation-id accepts IDs from both detect and install;
                                          --purge permanently deletes instead of moving to quarantine
  upgrade [--save-old] [--dry-run|--check] [--force] [--no-env] [--json]
                                          upgrade managed FFmpeg to the latest release (applies by default);
                                          deletes previous version after switch unless --save-old is set;
                                          inherits provider/variant/linkage/target from current install

ONE-KEY
  one-key-install-ffmpeg [--dry-run] [--no-env] [--emit-trio-lock] [--force] [--system] [--json]
      (aliases: one-install, one-key-install)
      resolves, downloads, installs FFmpeg and configures PATH/env in one step.
  one-key-uninstall-ffmpeg [--root DIR|--installation-id ID] [--purge] [--dry-run] [--no-env] [--system] [--json]
      (aliases: one-uninstall, one-key-uninstall)
      cleans managed PATH/env (preserved if another current install remains) and removes the target FFmpeg install.

SHELL COMPLETION (bash, zsh, fish, pwsh, powershell ONLY; cmd is NOT supported)
  completion install [--shell <shell>] [--path <file>] [--dry-run]
      auto-detects the current shell and installs an idempotent dynamic completion hook.
  completion update [--shell <shell>] [--path <file>] [--dry-run]
      refreshes all already-installed shell completion hooks (also runs automatically after update --apply).
  completion detect
      prints the detected active shell and target profile/completion file path.
  completion <bash|zsh|fish|pwsh|powershell>
      outputs the dynamic completion script (queries --generate-shell-completion live on Tab).
  completion uninstall [--shell <shell>] [--path <file>] [--dry-run]
      removes the managed completion hook.

ENVIRONMENT / HEALTH
  env status --json                       current pointer, PATH, variables
  env set --json                          dry-run plan
  env set --apply --json                  Windows HKCU env / Linux shims + shell profiles
  env unset --apply --json
  env rollback --journal <id> --apply --json
  --release FILE accepts UTF-8/UTF-16 JSON; PowerShell 7: Out-File -Encoding utf8
  doctor [--strict] --json                health report; exit 0 by default, or 1 with --strict when unhealthy
  journal list --json                     all transactions and pending ids
  journal rollback --journal <id> --apply --json
                                          install/uninstall/env rollback (default dry-run)

SELF-UPDATE / OUTPUT
  update [--prerelease|--channel stable|prerelease] --json
                                          check for a newer CLI (read-only dry-run; stable builds follow
                                          stable by default, prerelease builds follow prerelease+stable)
  update [--prerelease] --apply [--no-completion-refresh] --json
                                          download, verify SHA-256, replace this binary, and refresh
                                          installed shell completions automatically
  update --recover --json                 recover from an update interrupted by a crash
      --check and --apply are mutually exclusive; --prerelease and --channel stable are
      mutually exclusive; --recover cannot combine with any other update flag;
      windows/amd64, linux/amd64, linux/arm64, darwin/arm64; data schema update/v1.
  --log-level info|debug|trace            show executed FFmpeg commands & diagnostics on stderr
  --quiet                                 only errors (overrides --log-level; hides progress)
  Download/update progress: TTY shows animated bar (ETA), CI/pipes show plain
      stage lines, --json and --quiet suppress it; progress never writes to stdout.

SAFETY
  - Install/uninstall/rollback/provider add/update are dry-run by default (upgrade, one-key-*, and completion install|uninstall apply by default).
  - download and capabilities cache can write without --apply.
  - install/uninstall/env writes are journaled; use journal rollback to restore.
  - uninstall moves managed directories to <data-root>/quarantine by default (--purge deletes permanently).
  - upgrade installs, verifies, and switches current BEFORE deleting the previous version (--save-old keeps it).
  - Windows uses directory junction for current; pointer_file is the fallback.
  - Linux writes shims in ~/.local/bin (or /usr/local/bin for --system) and updates
    ~/.profile, ~/.bashrc, ~/.zshrc, ~/.config/fish/conf.d/onemoreffmpeg.fish
    (or /etc/profile.d/onemoreffmpeg.sh + /etc/fish/conf.d/onemoreffmpeg.fish);
    --no-shell-rc skips profile updates.
  - Windows updates HKCU (or HKLM for --system, requires Administrator) PATH with
    both <data-root>\current\bin and the one-more-ffmpeg binary directory for cmd,
    Windows PowerShell 5 and PowerShell 7.
  - data root: ONE_MORE_FFMPEG_HOME, else %LOCALAPPDATA%\\OneMoreFFmpeg (Windows)
    or $XDG_DATA_HOME/onemoreffmpeg / ~/.local/share/onemoreffmpeg (Linux).

FULL DOCUMENTATION
  docs/guides/INSTALL.md                  installation (manual binary + checksum)
  docs/guides/HOWTO.md                    beginner guide (start here)
  docs/guides/USAGE.md                    tutorial
  docs/reference/CAPABILITIES.md          capability probes, readable flags & docs links
  docs/reference/WHERE_EXPRESSIONS.md     dynamic --where (expr-lang) syntax & field reference
  docs/reference/CLI_SCHEMA.md            frozen JSON contract & schema reference
  docs/reference/man/one-more-ffmpeg.1    man page: man ./docs/reference/man/one-more-ffmpeg.1
  docs/development/E2E_TESTING.md         Windows/Linux e2e and CI
`

var commandUsageAliases = map[string]string{
	"one-install":       "one-key-install-ffmpeg",
	"one-key-install":   "one-key-install-ffmpeg",
	"one-uninstall":     "one-key-uninstall-ffmpeg",
	"one-key-uninstall": "one-key-uninstall-ffmpeg",
}

var commandUsageSections = map[string]string{
	"version": `  one-more-ffmpeg version [--json]
      Print OneMoreFFmpeg build version, commit, build time, Go version, OS/arch.
      Schema: onemoreffmpeg.version/v1`,
	"detect": `  one-more-ffmpeg detect [--dir PATH] [--scan --roots DIR,...] [--no-path] [--no-env] [--no-common] [--no-validate] [--json]
      Discover FFmpeg installations across PATH, env vars, common directories, and managed installs.
      --dir PATH                probe one explicit directory or executable path
      --scan --roots D:\tools   recursive scan of explicit roots (root/drive scan requires Admin/root)
      Schema: onemoreffmpeg.detect/v1`,
	"validate": `  one-more-ffmpeg validate [--dir PATH | --ffmpeg EXE | --installation-id ID] [--json]
      Validate an FFmpeg installation (version, license, trio binaries, SHA-256 fingerprint).
      Auto-discovers when omitted; prompts interactively if multiple (CI/--json lists candidates + hint).
      Schema: onemoreffmpeg.validate/v1`,
	"capabilities": `  one-more-ffmpeg capabilities [all | <kind> | list <kind> | topic <topic> | options [basic|long|full] | common-args <expr> | inspect <expr...> | batch ... | check-args ...]
      Probe FFmpeg capabilities with readable flag labels, ffmpeg.org doc links, and disk caching.
      Kinds: encoders, decoders, codecs, filters, hwaccels, protocols, bsfs, formats, muxers, demuxers,
             devices, pix-fmts, layouts, sample-fmts, buildconf
      Examples:
        one-more-ffmpeg capabilities encoders --match nvenc
        one-more-ffmpeg capabilities topic encoder=libopenh264
        one-more-ffmpeg capabilities common-args [-bufsize|-crf]
        one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,fps=15:round=down
        one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,format=mp4
        one-more-ffmpeg capabilities check-args --cmd "ffmpeg -i in.mp4 -c:v flv out.mp4" --cmd "-vf yadif,crop=640:480,round=down"
      Flags: --dir, --ffmpeg, --installation-id, --cache-dir, --refresh, --no-cache, --match, --flags, --only, --help-topic
      Schemas: capabilities/v1, capability-list/v1, capability-help/v1, capability-options/v1,
               capability-common-args/v1, capability-inspect/v1, capability-batch/v1, capability-check-args/v1`,
	"hardware": `  one-more-ffmpeg hardware [--include-virtual] [--no-runtime-probe] [--json]
      Probe host CPU/SIMD, memory, GPUs (discrete vs integrated vs virtual),
      render-node rw permissions (Linux), and dynamic NVML/CUDA/VAAPI/Vulkan runtimes.
      --include-virtual         include software/virtual adapters (e.g. Basic Render Driver, llvmpipe)
      --no-runtime-probe        skip dynamic shared-library runtime probes
      Schema: onemoreffmpeg.hardware/v1`,
	"preflight": `  one-more-ffmpeg preflight <targets> [flags]
      Run 10-frame short-chain FFmpeg probes (declared vs genuinely runnable)
      for video/audio/image/subtitle encoders, decoders, hwaccels, filters, and output format compatibility.
      Format probes auto-attach compatible companion audio/subtitle streams for multi-stream containers and
      verify real playability via ffprobe (stream/codec/frame count) + ffmpeg full decode round-trip.
      Probes running >2s automatically emit stderr wait reminders (silenced by --quiet; --json stdout stays clean).
      Explicit targets are REQUIRED (bare 'preflight' and bare 'preflight --format <fmt>' return OMF-E7001).
      Flags:
        --all                          probe ALL declared non-experimental encoders (video/audio/image/subtitle)
                                       + hwaccels; with --format, probes all encoders matching the format's media type
        --media-type <types>           filter encoder media types (comma-separated): video, audio, image, subtitle
        --scope hardware|all           optional preset scope: hardware (HW only) | all (same as --all)
        --codec <encoder>              single real FFmpeg encoder (e.g. h264_nvenc, h261, libvvenc, aac, png, dvdsub)
        --codecs <e1,e2|all>           multiple real FFmpeg encoders (alias: --encoder);
                                       use '+' with --format for combined mux probes (e.g. mpeg1video+mp2, flv+aac)
        --format <fmt>                 output format/muxer or image/container extension
                                       (e.g. mp4, matroska, mkv, webm, webp, jpg, png, mp3, srt, image2);
                                       MUST be paired with --codec, --codecs, or --all
        --subtitle-mode <mode>         subtitle verification mode: soft (default) | burn | both | none
        --subtitle-format <fmt>        synthetic subtitle fixture: auto | srt | ass | vtt | pgs | dvdsub | dvbsub
        --input <path>                 optional local or authenticated SMB2/SMB3 media file (mapped drive or
                                       Windows UNC \\server\share\...; chunked staging for <=64MiB SMB; 2s clip
                                       extraction for >64MiB; 1-frame decode health check; SMB1, guest/anonymous,
                                       unmounted smb://, and poor/unstable SMB links are strictly rejected)
        --chunk-size-mib <N>           chunk size in MiB for SMB/large input staging (1..64, default: 4)
        --status <statuses>            filter results by status (comma-separated): supported, verified,
                                       declared_but_failed, not_declared, skipped
        --tag <tags>                   filter results by tag (comma-separated): hwaccel, video, audio,
                                       image, subtitle, decoder, filter, encoder, format
        --smb-max-rtt-ms <ms>          max allowed SMB P95 probe RTT in ms (default: 150, env: OMF_SMB_MAX_RTT_MS)
        --smb-max-jitter-ms <ms>       max allowed SMB probe jitter in ms (default: 80, env: OMF_SMB_MAX_JITTER_MS)
        --smb-min-mbps <MiB/s>         min required SMB probe throughput in MiB/s (default: 5, env: OMF_SMB_MIN_MBPS)
        --verify-play                  additionally verify muxed format outputs with headless ffplay playback
        --decoder <d1,d2>              targeted decoder probe(s)
        --hwaccel <h1,h2>              targeted hwaccel initialization probe(s)
        --filter <f1,f2>               targeted video/audio/hardware filter probe(s)
        --no-hardware                  skip host hardware probe before running FFmpeg checks
        --refresh / --no-cache         bypass or disable the 10-minute preflight disk cache
      Examples:
        one-more-ffmpeg preflight --all
        one-more-ffmpeg preflight --all --media-type video,audio
        one-more-ffmpeg preflight --scope hardware
        one-more-ffmpeg preflight --codecs h261,h263,mpeg1video,mpeg2video,libvvenc
        one-more-ffmpeg preflight --format mp4 --codecs libx264+aac,mpeg1video+mp2,flv+aac
        one-more-ffmpeg preflight --format mp4 --all --media-type video,audio --verify-play
        one-more-ffmpeg preflight --format rm --all
        one-more-ffmpeg preflight --format jpg --all
        one-more-ffmpeg --log-level info preflight --format mp4 --codec libx264
      Schema: onemoreffmpeg.preflight/v1`,
	"provider": `  one-more-ffmpeg provider <list|add|remove> [flags]
      Manage built-in official, martin-riedl, and custom FFmpeg download providers.
      provider list --json
      provider add --id my --url https://.../ffmpeg.zip --sha256 <64hex> --apply
      provider add --id mydir --mode directory --name ffmpeg --url https://host/ffmpeg --apply
      provider remove --id my --apply
      Note: provider add/remove are dry-run by default; pass --apply to write.`,
	"resolve": `  one-more-ffmpeg resolve [--provider official|martin-riedl|ID] [--track daily|stable] [--release-line master|stable|n9.1] [--variant gpl|lgpl|nonfree] [--linkage static|shared] [--target TARGET] [--allow-nonfree] [--json]
      Resolve the latest (or pinned) FFmpeg release metadata and download asset manifest.
      Default: official on Windows/Linux (win64|linux64|linuxarm64), martin-riedl on macOS 14+ Apple Silicon (macos-arm64).
      --track stable is experimental (resolves upstream stable releases; daily and stable cannot coexist when installed).
      Schema: onemoreffmpeg.release/v1`,
	"download": `  one-more-ffmpeg download [--release release.json | --provider ID] [--track daily|stable] [--dir DIR] [--max-bytes N] [--min-speed KIB] [--proxy URL] [--github-mirror M] [--json]
      Download an FFmpeg archive (and any companion archives for multi-archive providers like martin-riedl) with HTTP Range resume, slow-speed mirror failover, and SHA-256 verification.
      --release FILE            offline release JSON (accepts UTF-8/UTF-16; skips resolve)
      --dir DIR                 absolute download directory
      --min-speed KIB           sustained speed floor in KiB/s before mirror switch (default 512; 0 disables)
      Schema: onemoreffmpeg.artifact/v1`,
	"install": `  one-more-ffmpeg install [--release release.json] [--track daily|stable] [--artifact ARCHIVE] [--apply] [--force] [--min-speed KIB] [--no-current] [--no-env] [--emit-trio-lock] [--system] [--json]
      Install a downloaded FFmpeg archive into the managed root and configure PATH/env.
      Skips re-downloading/re-extracting when the latest managed release is already installed (use --force to reinstall).
      Switching between daily and stable tracks installs & verifies the new track first, then automatically removes the opposing track.
      Dry-run by default; pass --apply to write. Journaled for rollback via 'journal rollback'.
      Schema: onemoreffmpeg.install/v1`,
	"uninstall": `  one-more-ffmpeg uninstall [--current|--root DIR|--installation-id ID|--release FILE|--provider P --release-tag T] [--unset-env] [--purge] [--apply] [--json]
      Remove a managed FFmpeg installation (defaults to current or sole managed install).
      Dry-run by default; moves to <data-root>/quarantine unless --purge is set.
      Schema: onemoreffmpeg.uninstall/v1`,
	"upgrade": `  one-more-ffmpeg upgrade [--track daily|stable] [--release-line master|stable|n9.1] [--save-old] [--dry-run|--check] [--force] [--min-speed KIB] [--no-env] [--json]
      Upgrade the active managed FFmpeg installation to the latest release (applies by default).
      Installs, verifies, and switches current BEFORE removing the previous version (--save-old keeps it on the same track; forbidden across opposing daily/stable tracks).
      Schema: onemoreffmpeg.upgrade/v1`,
	"one-key-install-ffmpeg": `  one-more-ffmpeg one-key-install-ffmpeg [--provider official|martin-riedl|ID] [--track daily|stable] [--release-line master|stable|n9.1] [--dry-run] [--no-env] [--emit-trio-lock] [--force] [--min-speed KIB] [--system] [--json]
      Aliases: one-install, one-key-install
      Resolves, downloads, verifies, installs FFmpeg, and configures PATH/env in one step (applies by default).
      Switching between daily and stable tracks automatically removes the opposing track after verification and env setup succeed.
      Skips re-downloading/re-extracting when the latest managed release is already installed (use --force to reinstall).
      Schema: onemoreffmpeg.install/v1`,
	"one-key-uninstall-ffmpeg": `  one-more-ffmpeg one-key-uninstall-ffmpeg [--root DIR|--installation-id ID] [--purge] [--dry-run] [--no-env] [--system] [--json]
      Aliases: one-uninstall, one-key-uninstall
      Cleans managed PATH/env (preserved if another current install remains) and removes the target install (applies by default).
      Schema: onemoreffmpeg.one-key-uninstall/v1`,
	"completion": `  one-more-ffmpeg completion <install|update|detect|uninstall|bash|zsh|fish|pwsh|powershell> [flags]
      Dynamic shell completion for bash, zsh, fish, pwsh, and Windows PowerShell 5 (cmd is NOT supported).
      completion install [--shell S] [--path FILE] [--dry-run]   auto-detect shell & install hook
      completion update [--shell S] [--path FILE] [--dry-run]    refresh all already-installed completion hooks
      completion detect                                          show detected shell & profile path
      completion <bash|zsh|fish|pwsh|powershell>                 print dynamic completion script
      completion uninstall [--shell S] [--path FILE] [--dry-run] remove managed completion hook`,
	"env": `  one-more-ffmpeg env <status|set|unset|rollback> [flags]
      Inspect or manage FFmpeg PATH, shims, shell profiles, and ONE_MORE_FFMPEG_* variables.
      env status --json
      env set [--apply] [--no-path] [--no-variables] [--lae-compat] [--no-shell-rc] [--system]
      env unset [--apply] [--system]
      env rollback --journal <id> [--apply]`,
	"doctor": `  one-more-ffmpeg doctor [--strict] [--json]
      Run health diagnostics on managed FFmpeg installations, current pointer, PATH, and config.
      Exits 0 by default, or non-zero (OMF-E6006) with --strict when unhealthy.
      Schema: onemoreffmpeg.doctor/v1`,
	"journal": `  one-more-ffmpeg journal <list|rollback> [flags]
      Inspect recorded install/uninstall/env transactions or roll back a previous transaction.
      journal list --json
      journal rollback --journal <id> [--apply] [--json]`,
	"update": `  one-more-ffmpeg update [--check|--apply|--recover] [--prerelease|--channel stable|prerelease] [--no-completion-refresh] [--json]
      Self-update the one-more-ffmpeg CLI binary (read-only dry-run by default).
      --prerelease / --channel  select stable or prerelease+stable release channel
      --apply                   download, verify SHA-256, replace this binary, and refresh installed shell completions
      --no-completion-refresh   skip automatic shell completion refresh after --apply
      --recover                 recover from an interrupted update
      Schema: onemoreffmpeg.update/v1`,
}

func resolveUsageCommand(name string) (canonical, section string, ok bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return "", "", false
	}
	if mapped, found := commandUsageAliases[lower]; found {
		lower = mapped
	}
	if sec, found := commandUsageSections[lower]; found {
		return lower, sec, true
	}
	return "", "", false
}

func formatDetailedUsage(target string) (string, bool) {
	if strings.TrimSpace(target) == "" {
		return detailedUsage, true
	}
	canonical, section, ok := resolveUsageCommand(target)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("OneMoreFFmpeg - detailed usage: %s\n\n%s\n\nRun 'one-more-ffmpeg %s --help' for the complete flag reference, or 'one-more-ffmpeg --usage' for all commands.\n",
		canonical, section, canonical), true
}
