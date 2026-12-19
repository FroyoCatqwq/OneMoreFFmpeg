package cli

import (
	"fmt"
	"strings"
)

const detailedUsage = `OneMoreFFmpeg - detailed usage

BASICS & STRUCTURED OUTPUT (v2)
  one-more-ffmpeg <command>               concise human-readable output (default)
  one-more-ffmpeg --output-format FMT <cmd>
                                          v2 structured output pipeline: text|json|ndjson|cbor|cbor-seq
                                          (omf.*/v2; --detail compact|standard|full; --limit N; --cursor C; --output FILE)
  one-more-ffmpeg --output-format json|ndjson [--detail compact|standard|full] --where EXPR <cmd>
                                          [EXPERIMENTAL] expr-lang predicate filter over active JSON/NDJSON output
                                          (filters matching items or gates the whole document; does NOT extract fields —
                                          use --detail or pipe to jq for field projection; supports truthy checks like
                                          verify_commands, pipes |, ?., ??, and any/all/filter/map)
  one-more-ffmpeg --compact <command>     dense, line-oriented output for external tools (jq, head, less, rg, grep, awk, cut)
  one-more-ffmpeg --raw <command>         include raw FFmpeg output fields (omitted by default;
                                          pix-fmts/sample-fmts/layouts always render full tables:
                                          explained by default, or FFmpeg native raw table with --raw)
  one-more-ffmpeg --proxy URL <cmd>       use http(s):// or socks5(h):// proxy (auto-detects Windows/macOS OS system
                                          proxy and Linux HTTP_PROXY/HTTPS_PROXY/ALL_PROXY/NO_PROXY; set
                                          OMF_NO_SYSTEM_PROXY=1 to bypass OS proxy lookup)
  one-more-ffmpeg --github-mirror M <cmd> GitHub download acceleration:
                                          auto (default: direct GitHub + fastest dynamically-probed mirror pool node),
                                          fast (probe dynamic mirror pool first, then direct GitHub),
                                          off (direct GitHub only), or https:// mirror URL(s)
  one-more-ffmpeg <command> [sub] --help  per-command/subcommand help (also: --help <command> [sub], help <command>)
  one-more-ffmpeg <command> [sub] --usage per-command/subcommand detailed usage (alias: --in-detail-usage)
  one-more-ffmpeg --usage                 this full guide (alias: --in-detail-usage)
  one-more-ffmpeg version                 build/runtime information

FFMPEG COMMAND LOGGING
  - Executed ffmpeg/ffprobe/ffplay command lines are hidden by default to keep human output clean.
  - Enable logging (--log-level info|debug|trace) to print every
    executed (and cached capability) FFmpeg command to stderr for direct copy-paste reproduction.
  - Under --output-format json|ndjson|cbor|cbor-seq, stderr stays clean unless --log-level is enabled.
  - Pass --quiet to suppress all non-error logs and download progress bars.

DISCOVERY, CAPABILITIES & PREFLIGHT
  detect                                  all discovered installations (PATH, env, common & managed dirs)
  detect --dir C:\ffmpeg                  one explicit directory or executable path
  detect --scan --roots D:\tools          recursive scan of explicit roots (root/drive scan requires Admin/root)
  validate [--dir PATH|--ffmpeg EXE|--installation-id ID]
                                          auto-discovers when omitted; interactive prompt if multiple
  capabilities                            all 19 capability probes (auto-discovers installation)
  capabilities all                        explicit full capability probe
  capabilities <kind> [--match Q] [--flags F]
                                          single list with readable flags & official ffmpeg.org docs link:
                                          encoders, decoders, codecs, filters, hwaccels, protocols,
                                          bsfs, formats, muxers, demuxers, devices, pix-fmts, layouts,
                                          sample-fmts, buildconf (formats --match resolves mkv/jpg/png/jxl/...
                                          aliases with codec hints; --flags supports comma AND filters)
  capabilities list <kind> [--match Q] [--flags F]
                                          generic single-list query (same as --only <kind>)
  capabilities options [basic|long|full] [--scope basic|long|full] [--match Q]
                                          query and parse common FFmpeg CLI options (alias: common; default: long)
  capabilities common-args <-arg | [-args1|-args2]> [--help-topic <topic>]
                                          query one FFmpeg arg or bracket list (e.g. -bufsize, [-bufsize|-crf])
  capabilities topic <topic> [--match Q]  query one FFmpeg help topic with readable option flags & ffmpeg.org link
                                          (e.g. basic, long, full, formats, format=mp4, encoder=libx264, filter=scale)
  capabilities inspect <ffmpeg-expr...>   parse compound FFmpeg arguments & filter chains (alias: expr)
  capabilities batch [query...] [--list K] [--topic T] [--options S] [--common-args A] [--inspect E] [--all] [--fail-fast]
                                          execute multiple capability queries concurrently
  capabilities check-args [cmd...] [--cmd C]... [--static-only] [--concurrency N]
                                          validate full or partial FFmpeg commands concurrently (static + live dry-run)
  hardware [--include-virtual] [--no-runtime-probe]
                                          probe host CPU/SIMD, memory, GPUs, and acceleration runtimes
  preflight [--all | --scope hardware|all] [--media-type video,audio,image,subtitle]
            [--codec E] [--codecs E1,E2|all] [--decoder D] [--hwaccel H] [--filter F]
            [--format FMT (--codec E|--codecs E1+E2,E3|--all)]
            [--subtitle-mode soft|burn|both|none] [--subtitle-format auto|srt|ass|vtt|pgs|dvdsub|dvbsub]
            [--input PATH] [--chunk-size-mib 4]
            [--status supported,verified,declared_but_failed,not_declared,skipped]
            [--tag hwaccel,video,audio,image,subtitle,decoder,filter,encoder,format]
            [--verify-play] [--no-hardware] [--refresh|--no-cache]
                                          10-frame short-chain FFmpeg probes (declared vs runnable) + round-trip check

PROVIDERS, DOWNLOAD & LIFECYCLE
  provider list                           built-in official & martin-riedl + custom providers
  provider add --id my --url https://.../ffmpeg.zip --sha256 <64hex> --apply
  provider add --id mydir --mode directory --name ffmpeg --url https://host/ffmpeg --apply
  provider remove --id my --apply
  resolve [--provider official|martin-riedl|ID] [--track daily|stable] [--release-line master|stable|n9.1]
          [--output-format json > release.json]
                                          resolve latest (or pinned) FFmpeg release metadata & asset manifest
  download [--release release.json | --provider ID] [--track daily|stable] [--dir DIR] [--min-speed KIB]
                                          download with HTTP Range resume, dynamic mirror failover, SHA-256 verification
  install [--release release.json] [--artifact ARCHIVE] [--apply] [--force] [--no-current] [--no-env] [--emit-trio-lock] [--system]
                                          install into managed root and configure PATH/env (dry-run by default)
  uninstall [--current|--root DIR|--installation-id ID|--release FILE|--provider P --release-tag T]
            [--unset-env] [--purge] [--apply]
                                          remove managed install (dry-run by default; quarantine unless --purge)
  upgrade [--track daily|stable] [--save-old] [--dry-run|--check] [--force] [--no-env]
                                          upgrade active managed FFmpeg (applies by default)
  one-key-install-ffmpeg [--dry-run] [--no-env] [--emit-trio-lock] [--force] [--system]
                                          aliases: one-install, one-key-install (resolve + download + install + env)
  one-key-uninstall-ffmpeg [--root DIR|--installation-id ID] [--purge] [--dry-run] [--no-env] [--system]
                                          aliases: one-uninstall, one-key-uninstall (clean env + remove install)

SHELL COMPLETION (bash, zsh, fish, pwsh, powershell ONLY; cmd is NOT supported)
  completion install [--shell S] [--path FILE] [--dry-run]   auto-detect shell & install dynamic completion hook
  completion update [--shell S] [--path FILE] [--dry-run]    refresh all already-installed completion hooks
  completion detect                                          show detected shell & target profile path
  completion <bash|zsh|fish|pwsh|powershell>                 print dynamic completion script
  completion uninstall [--shell S] [--path FILE] [--dry-run] remove managed completion hook

ENVIRONMENT, HEALTH & SELF-UPDATE
  env status                              current pointer, PATH, ONE_MORE_FFMPEG_DIR, FFMPEG_DIR
  env set [--apply] [--no-path] [--no-variables] [--no-shell-rc] [--system]
  env unset [--apply] [--system]
  env rollback --journal <id> [--apply]
  doctor [--strict]                       health report; exit 0 by default, or 1 (OMF-E6006) with --strict when unhealthy
  journal list                            all recorded install/uninstall/env transactions
  journal rollback --journal <id> [--apply]
  update [--check|--apply|--recover] [--prerelease|--channel stable|prerelease] [--no-completion-refresh]
                                          self-update one-more-ffmpeg CLI binary (dry-run by default)

SAFETY & DATA ROOT
  - install/uninstall/env/rollback/provider add|remove/update are dry-run by default;
    upgrade, one-key-*, and completion install|update|uninstall apply by default.
  - Data root: ONE_MORE_FFMPEG_HOME, else %LOCALAPPDATA%\OneMoreFFmpeg (Windows)
    or $XDG_DATA_HOME/onemoreffmpeg / ~/.local/share/onemoreffmpeg (Linux/macOS).

ONLINE DOCUMENTATION
  https://froyocatqwq.github.io/OneMoreFFmpeg/
  docs/guides/HOWTO.md                    beginner quickstart
  docs/guides/USAGE.md                    full tutorial
  docs/reference/CAPABILITIES.md          capability probes & readable flags
  docs/reference/WHERE_EXPRESSIONS.md     dynamic --where (expr-lang) reference
  docs/reference/CLI_SCHEMA.md            v2 JSON/NDJSON/CBOR contract reference
`

var commandUsageAliases = map[string]string{
	"one-install":       "one-key-install-ffmpeg",
	"one-key-install":   "one-key-install-ffmpeg",
	"one-uninstall":     "one-key-uninstall-ffmpeg",
	"one-key-uninstall": "one-key-uninstall-ffmpeg",
}

// commandSubcommands lists valid subcommands (including aliases) per parent
// command so normalizeHelpArgs and extractCommandPath never mistake arbitrary
// positional arguments for subcommands.
var commandSubcommands = map[string]map[string]string{
	"capabilities": {
		"all":             "all",
		"list":            "list",
		"topic":           "topic",
		"help-topic":      "topic",
		"options":         "options",
		"common":          "options",
		"common-args":     "common-args",
		"inspect":         "inspect",
		"expr":            "inspect",
		"batch":           "batch",
		"check-args":      "check-args",
		"check":           "check-args",
		"encoders":        "encoders",
		"decoders":        "decoders",
		"codecs":          "codecs",
		"filters":         "filters",
		"hwaccels":        "hwaccels",
		"protocols":       "protocols",
		"bsfs":            "bsfs",
		"formats":         "formats",
		"muxers":          "muxers",
		"demuxers":        "demuxers",
		"devices":         "devices",
		"pix-fmts":        "pix-fmts",
		"pixel-formats":   "pix-fmts",
		"pixel_formats":   "pix-fmts",
		"layouts":         "layouts",
		"channel-layouts": "layouts",
		"channel_layouts": "layouts",
		"sample-fmts":     "sample-fmts",
		"sample-formats":  "sample-fmts",
		"sample_formats":  "sample-fmts",
		"buildconf":       "buildconf",
	},
	"provider": {
		"list":   "list",
		"add":    "add",
		"remove": "remove",
	},
	"env": {
		"status":   "status",
		"set":      "set",
		"unset":    "unset",
		"rollback": "rollback",
	},
	"journal": {
		"list":     "list",
		"rollback": "rollback",
	},
	"completion": {
		"bash":               "bash",
		"zsh":                "zsh",
		"fish":               "fish",
		"pwsh":               "pwsh",
		"pwsh7":              "pwsh",
		"powershell7":        "pwsh",
		"powershell-7":       "pwsh",
		"pwsh-7":             "pwsh",
		"powershell":         "powershell",
		"powershell5":        "powershell",
		"powershell-5":       "powershell",
		"winps":              "powershell",
		"windows-powershell": "powershell",
		"install":            "install",
		"update":             "update",
		"refresh":            "update",
		"uninstall":          "uninstall",
		"detect":             "detect",
	},
	"client": {
		"ping":    "ping",
		"methods": "methods",
		"call":    "call",
		"exec":    "exec",
	},
}

func isKnownSubcommand(parent, sub string) bool {
	canonicalParent := strings.ToLower(strings.TrimSpace(parent))
	if mapped, ok := commandUsageAliases[canonicalParent]; ok {
		canonicalParent = mapped
	}
	subs, ok := commandSubcommands[canonicalParent]
	if !ok {
		return false
	}
	_, exists := subs[strings.ToLower(strings.TrimSpace(sub))]
	return exists
}

var commandUsageSections = map[string]string{
	"version": `  one-more-ffmpeg version [--output-format json|ndjson|cbor|cbor-seq] [--detail compact|standard|full]
      Print OneMoreFFmpeg build version, commit, build time, Go version, OS/arch.
      v2 Schema: omf.version/v2`,
	"detect": `  one-more-ffmpeg detect [--dir PATH] [--scan --roots DIR,...] [--no-path] [--no-env] [--no-common] [--no-validate]
      Discover FFmpeg installations across PATH, env vars (ONE_MORE_FFMPEG_DIR, FFMPEG_DIR), common dirs, and managed installs.
      --dir PATH                probe one explicit directory or executable path
      --scan --roots D:\tools   recursive scan of explicit roots (root/drive scan requires Admin/root)
      v2 Schema: omf.detect/v2`,
	"validate": `  one-more-ffmpeg validate [--dir PATH | --ffmpeg EXE | --installation-id ID]
      Validate an FFmpeg installation (version, license, trio binaries, SHA-256 fingerprint).
      Auto-discovers when omitted; prompts interactively if multiple (structured output lists candidates + hint).
      v2 Schema: omf.validate/v2`,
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
        one-more-ffmpeg capabilities check-args --cmd "ffmpeg -i in.mp4 -c:v flv out.mp4"
      Flags: --dir, --ffmpeg, --installation-id, --cache-dir, --refresh, --no-cache, --match, --flags, --only, --help-topic
      v2 Schema: omf.capabilities/v2`,
	"capabilities check-args": `  one-more-ffmpeg capabilities check-args [cmd...] [--cmd C]... [--static-only] [--concurrency N]
      Alias: capabilities check
      Validate full or partial FFmpeg command(s) concurrently via static capability analysis + live FFmpeg dry-run probe.
      Examples:
        one-more-ffmpeg capabilities check-args --cmd "ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4"
        one-more-ffmpeg capabilities check-args --static-only --cmd "-vf yadif,crop=640:480,round=down"
      v2 Schema: omf.capabilities/v2`,
	"capabilities inspect": `  one-more-ffmpeg capabilities inspect <ffmpeg-expr...>
      Alias: capabilities expr
      Parse and analyze compound FFmpeg arguments and filter chains against the active FFmpeg build.
      Examples:
        one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,fps=15:round=down
        one-more-ffmpeg capabilities inspect -c:v libx264 -b:v 512k -f mp4
      v2 Schema: omf.capabilities/v2`,
	"capabilities batch": `  one-more-ffmpeg capabilities batch [query...] [--list K] [--topic T] [--options S] [--common-args A] [--inspect E] [--all] [--match Q] [--flags F] [--fail-fast]
      Execute multiple capability queries concurrently in a single invocation.
      Examples:
        one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,format=mp4
        one-more-ffmpeg capabilities batch --list encoders --topic filter=scale --common-args "[-bufsize|-crf]"
      v2 Schema: omf.capabilities/v2`,
	"capabilities common-args": `  one-more-ffmpeg capabilities common-args <-arg | [-args1|-args2]> [--help-topic <topic>]
      Query one FFmpeg argument or bracket list (each argument must start with '-').
      Examples:
        one-more-ffmpeg capabilities common-args -bufsize
        one-more-ffmpeg capabilities common-args "[-bufsize|-crf]"
        one-more-ffmpeg capabilities common-args -crf --help-topic encoder=libx264
      v2 Schema: omf.capabilities/v2`,
	"capabilities topic": `  one-more-ffmpeg capabilities topic <topic> [--match Q]
      Alias: capabilities help-topic
      Query help for one FFmpeg topic with readable flags and anchored ffmpeg.org documentation links.
      Examples:
        one-more-ffmpeg capabilities topic encoder=libx264
        one-more-ffmpeg capabilities topic format=mp4 --match faststart
      v2 Schema: omf.capabilities/v2`,
	"capabilities options": `  one-more-ffmpeg capabilities options [basic|long|full] [--scope basic|long|full] [--match Q]
      Alias: capabilities common
      Query and parse common FFmpeg CLI options (default scope: long).
      Examples:
        one-more-ffmpeg capabilities options long --match pix_fmt
        one-more-ffmpeg capabilities options basic
      v2 Schema: omf.capabilities/v2`,
	"capabilities list": `  one-more-ffmpeg capabilities list <kind> [--match Q] [--flags F]
      Query a single capability list (encoders, decoders, codecs, filters, hwaccels, protocols, bsfs, formats, muxers, demuxers, devices, pix-fmts, layouts, sample-fmts, buildconf).
      Example:
        one-more-ffmpeg capabilities list filters --flags Video,Timeline
      v2 Schema: omf.capabilities/v2`,
	"hardware": `  one-more-ffmpeg hardware [--include-virtual] [--no-runtime-probe]
      Probe host CPU/SIMD, memory, GPUs (discrete vs integrated vs virtual),
      render-node rw permissions (Linux), and dynamic NVML/CUDA/VAAPI/Vulkan runtimes.
      --include-virtual         include software/virtual adapters (e.g. Basic Render Driver, llvmpipe)
      --no-runtime-probe        skip dynamic shared-library runtime probes
      v2 Schema: omf.hardware/v2`,
	"preflight": `  one-more-ffmpeg preflight <targets> [flags]
      Run 10-frame short-chain FFmpeg probes (declared vs genuinely runnable)
      for video/audio/image/subtitle encoders, decoders, hwaccels, filters, and output format compatibility.
      Explicit targets are REQUIRED (bare 'preflight' and bare 'preflight --format <fmt>' return OMF-E7001).
      Key Flags:
        --all | --scope hardware|all   probe all declared non-experimental encoders or hardware-only targets
        --media-type <types>           filter encoder media types: video, audio, image, subtitle
        --codec <enc> / --codecs <e1,e2|all>  specific encoder(s); use '+' with --format (e.g. libx264+aac)
        --format <fmt>                 output container/image format (MUST be paired with --codec/--codecs/--all)
        --subtitle-mode <mode>         soft (default) | burn | both | none
        --subtitle-format <fmt>        auto | srt | ass | vtt | pgs | dvdsub | dvbsub
        --input <path>                 optional local or authenticated SMB2/SMB3 media file
        --status <statuses>            supported, verified, declared_but_failed, not_declared, skipped
        --tag <tags>                   hwaccel, video, audio, image, subtitle, decoder, filter, encoder, format
        --verify-play                  verify muxed outputs with headless ffplay playback
        --decoder / --hwaccel / --filter  targeted decoder, hwaccel, or filter probes
        --no-hardware / --refresh / --no-cache
      Examples:
        one-more-ffmpeg preflight --all --media-type video,audio
        one-more-ffmpeg preflight --scope hardware --output-format json
        one-more-ffmpeg preflight --format mp4 --codecs libx264+aac --verify-play
      v2 Schema: omf.preflight/v2`,
	"provider": `  one-more-ffmpeg provider <list|add|remove> [flags]
      Manage built-in official, martin-riedl, and custom FFmpeg download providers.
      provider list
      provider add --id my --url https://.../ffmpeg.zip --sha256 <64hex> --apply
      provider add --id mydir --mode directory --name ffmpeg --url https://host/ffmpeg --apply
      provider remove --id my --apply
      Note: provider add/remove are dry-run by default; pass --apply to write.
      v2 Schema: omf.provider/v2`,
	"provider list": `  one-more-ffmpeg provider list
      List built-in (official, martin-riedl) and configured custom FFmpeg providers.
      v2 Schema: omf.provider/v2`,
	"provider add": `  one-more-ffmpeg provider add --id <id> --url <https://...> [--sha256 <64hex> | --mode directory --name <name>] [--apply]
      Register a custom FFmpeg provider (dry-run by default; pass --apply to save).
      v2 Schema: omf.provider/v2`,
	"provider remove": `  one-more-ffmpeg provider remove --id <id> [--apply]
      Remove a custom FFmpeg provider from providers.toml (dry-run by default; pass --apply to save).
      v2 Schema: omf.provider/v2`,
	"resolve": `  one-more-ffmpeg resolve [--provider official|martin-riedl|ID] [--track daily|stable] [--release-line master|stable|n9.1] [--variant gpl|lgpl|nonfree] [--linkage static|shared] [--target TARGET] [--allow-nonfree]
      Resolve the latest (or pinned) FFmpeg release metadata and download asset manifest.
      Default: official on Windows/Linux (win64|linux64|linuxarm64), martin-riedl on macOS 14+ Apple Silicon (macos-arm64).
      v2 Schema: omf.release/v2`,
	"download": `  one-more-ffmpeg download [--release release.json | --provider ID] [--track daily|stable] [--dir DIR] [--max-bytes N] [--min-speed KIB] [--proxy URL] [--github-mirror auto|fast|off|URL]
      Download an FFmpeg archive (and companion archives) with HTTP Range resume, dynamic mirror pool failover, and SHA-256 verification.
      --release FILE            offline release JSON (raw or resolve --output-format json; UTF-8/UTF-16)
      --dir DIR                 absolute download directory
      --min-speed KIB           sustained speed floor in KiB/s before mirror switch (default 512; 0 disables)
      --github-mirror MODE      auto (default) | fast (probe dynamic mirror pool first) | off | https://...
      v2 Schema: omf.artifact/v2`,
	"install": `  one-more-ffmpeg install [--release release.json] [--track daily|stable] [--artifact ARCHIVE] [--apply] [--force] [--min-speed KIB] [--no-current] [--no-env] [--emit-trio-lock] [--system]
      Install a downloaded FFmpeg archive into the managed root and configure PATH/env.
      Dry-run by default; pass --apply to write. Journaled for rollback via 'journal rollback'.
      v2 Schema: omf.install/v2`,
	"uninstall": `  one-more-ffmpeg uninstall [--current|--root DIR|--installation-id ID|--release FILE|--provider P --release-tag T] [--unset-env] [--purge] [--apply]
      Remove a managed FFmpeg installation (defaults to current or sole managed install).
      Dry-run by default; moves to <data-root>/quarantine unless --purge is set.
      v2 Schema: omf.uninstall/v2`,
	"upgrade": `  one-more-ffmpeg upgrade [--track daily|stable] [--release-line master|stable|n9.1] [--save-old] [--dry-run|--check] [--force] [--min-speed KIB] [--no-env]
      Upgrade the active managed FFmpeg installation to the latest release (applies by default).
      Installs, verifies, and switches current BEFORE removing the previous version (--save-old keeps it).
      v2 Schema: omf.upgrade/v2`,
	"one-key-install-ffmpeg": `  one-more-ffmpeg one-key-install-ffmpeg [--provider official|martin-riedl|ID] [--track daily|stable] [--release-line master|stable|n9.1] [--dry-run] [--no-env] [--emit-trio-lock] [--force] [--min-speed KIB] [--system]
      Aliases: one-install, one-key-install
      Resolves, downloads, verifies, installs FFmpeg, and configures PATH/env in one step (applies by default).
      v2 Schema: omf.install/v2`,
	"one-key-uninstall-ffmpeg": `  one-more-ffmpeg one-key-uninstall-ffmpeg [--root DIR|--installation-id ID] [--purge] [--dry-run] [--no-env] [--system]
      Aliases: one-uninstall, one-key-uninstall
      Cleans managed PATH/env (preserved if another current install remains) and removes the target install (applies by default).
      v2 Schema: omf.uninstall/v2`,
	"completion": `  one-more-ffmpeg completion <install|update|detect|uninstall|bash|zsh|fish|pwsh|powershell> [flags]
      Dynamic shell completion for bash, zsh, fish, pwsh, and Windows PowerShell 5 (cmd is NOT supported).
      completion install [--shell S] [--path FILE] [--dry-run]   auto-detect shell & install hook
      completion update [--shell S] [--path FILE] [--dry-run]    refresh all already-installed completion hooks
      completion detect                                          show detected shell & profile path
      completion <bash|zsh|fish|pwsh|powershell>                 print dynamic completion script
      completion uninstall [--shell S] [--path FILE] [--dry-run] remove managed completion hook`,
	"completion install": `  one-more-ffmpeg completion install [bash|zsh|fish|pwsh|powershell] [--shell S] [--path FILE] [--dry-run]
      Auto-detect the active shell and install an idempotent dynamic completion hook.`,
	"completion update": `  one-more-ffmpeg completion update [bash|zsh|fish|pwsh|powershell] [--shell S] [--path FILE] [--dry-run]
      Alias: completion refresh
      Refresh all already-installed shell completion hooks (also runs automatically after update --apply).`,
	"completion uninstall": `  one-more-ffmpeg completion uninstall [bash|zsh|fish|pwsh|powershell] [--shell S] [--path FILE] [--dry-run]
      Remove the managed dynamic completion hook from the active or selected shell profile.`,
	"completion detect": `  one-more-ffmpeg completion detect
      Print the detected active shell, detection source, and target completion profile path.`,
	"env": `  one-more-ffmpeg env <status|set|unset|rollback> [flags]
      Inspect or manage FFmpeg PATH, shims, shell profiles, ONE_MORE_FFMPEG_DIR, and FFMPEG_DIR.
      env status
      env set [--apply] [--no-path] [--no-variables] [--no-shell-rc] [--system]
      env unset [--apply] [--system]
      env rollback --journal <id> [--apply]
      v2 Schema: omf.env/v2`,
	"env status": `  one-more-ffmpeg env status
      Inspect current pointer, PATH membership, shims, and ONE_MORE_FFMPEG_DIR / FFMPEG_DIR variables.
      v2 Schema: omf.env/v2`,
	"env set": `  one-more-ffmpeg env set [--apply] [--no-path] [--no-variables] [--no-shell-rc] [--system] [--authorize-system]
      Configure PATH, shims, shell profiles, and ONE_MORE_FFMPEG_DIR / FFMPEG_DIR (dry-run by default).
      v2 Schema: omf.env/v2`,
	"env unset": `  one-more-ffmpeg env unset [--apply] [--no-path] [--no-variables] [--no-shell-rc] [--system] [--authorize-system]
      Remove managed PATH entries, shims, shell profile blocks, and variables (dry-run by default).
      v2 Schema: omf.env/v2`,
	"env rollback": `  one-more-ffmpeg env rollback --journal <id> [--apply]
      Roll back a recorded env set/unset transaction by journal ID (dry-run by default).
      v2 Schema: omf.env/v2`,
	"doctor": `  one-more-ffmpeg doctor [--strict]
      Run health diagnostics on managed FFmpeg installations, current pointer, PATH, and config.
      Exits 0 by default, or non-zero (OMF-E6006) with --strict when unhealthy.
      v2 Schema: omf.doctor/v2`,
	"journal": `  one-more-ffmpeg journal <list|rollback> [flags]
      Inspect recorded install/uninstall/env transactions or roll back a previous transaction.
      journal list
      journal rollback --journal <id> [--apply]
      v2 Schema: omf.journal/v2`,
	"journal list": `  one-more-ffmpeg journal list
      List all recorded install, uninstall, and env transactions and pending IDs.
      v2 Schema: omf.journal/v2`,
	"journal rollback": `  one-more-ffmpeg journal rollback --journal <id> [--apply]
      Roll back an install, uninstall, or env transaction by journal ID (dry-run by default).
      v2 Schema: omf.journal/v2`,
	"update": `  one-more-ffmpeg update [--check|--apply|--recover] [--prerelease|--channel stable|prerelease] [--no-completion-refresh]
      Self-update the one-more-ffmpeg CLI binary (read-only dry-run by default).
      --prerelease / --channel  select stable or prerelease+stable release channel
      --apply                   download, verify SHA-256, replace this binary, and refresh installed shell completions
      --no-completion-refresh   skip automatic shell completion refresh after --apply
      --recover                 recover from an interrupted update
      v2 Schema: omf.update/v2`,
	"serve": `  one-more-ffmpeg serve [--listen local|unix://...|pipe://...|http://host:port] [--insecure-http]
                        [--max-concurrent N] [--request-timeout 60s] [--idle-timeout DURATION] [--ready-file PATH]
      [EXPERIMENTAL] Start the unified local IPC (Named Pipe / Unix socket) or plaintext HTTP/1.1+h2c JSON-RPC 2.0 server (Linux & Windows; macOS is client-only).
      Plaintext TCP HTTP requires --insecure-http (or OMF_INSECURE_HTTP=1) and must NOT be exposed on the public internet.
      Endpoints: POST /rpc (JSON-RPC 2.0 single/batch), POST /stream (live NDJSON), GET /healthz (CORS enabled for external clients).
      Protocol: omf.rpc/v1`,
	"client": `  one-more-ffmpeg client [--endpoint local|unix://...|pipe://...|http://host:port] [--timeout 30s] <ping|methods|call|exec>
      [EXPERIMENTAL] Call a running OneMoreFFmpeg local IPC or HTTP JSON-RPC 2.0 server (supported on Windows, Linux, and macOS).
      client ping                             Check server health and metadata
      client methods                          List supported JSON-RPC 2.0 methods
      client call <method> [--params JSON]    Invoke any JSON-RPC 2.0 method
      client exec [--stream] -- <args...>     Execute a OneMoreFFmpeg command remotely`,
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

func formatDetailedUsagePath(cmdPath []string) (string, bool) {
	if len(cmdPath) == 0 {
		return detailedUsage, true
	}
	canonicalParent, parentSection, ok := resolveUsageCommand(cmdPath[0])
	if !ok {
		return "", false
	}
	if len(cmdPath) >= 2 {
		if subs, hasSubs := commandSubcommands[canonicalParent]; hasSubs {
			if canonicalSub, valid := subs[strings.ToLower(strings.TrimSpace(cmdPath[1]))]; valid {
				key := canonicalParent + " " + canonicalSub
				if subSection, hasDedicated := commandUsageSections[key]; hasDedicated {
					return fmt.Sprintf("OneMoreFFmpeg - detailed usage: %s\n\n%s\n\nRun 'one-more-ffmpeg %s --help' for the complete flag reference, or 'one-more-ffmpeg --usage' for all commands.\n",
						key, subSection, key), true
				}
				return fmt.Sprintf("OneMoreFFmpeg - detailed usage: %s\n\n%s\n\nRun 'one-more-ffmpeg %s --help' for the complete flag reference, or 'one-more-ffmpeg --usage' for all commands.\n",
					key, parentSection, key), true
			}
		}
	}
	return fmt.Sprintf("OneMoreFFmpeg - detailed usage: %s\n\n%s\n\nRun 'one-more-ffmpeg %s --help' for the complete flag reference, or 'one-more-ffmpeg --usage' for all commands.\n",
		canonicalParent, parentSection, canonicalParent), true
}
