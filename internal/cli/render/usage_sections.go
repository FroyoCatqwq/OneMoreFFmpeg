package render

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
	"mcp": {
		"serve": "serve",
	},
}

var commandUsageSections = map[string]string{
	"version": `  one-more-ffmpeg version [--output-format json|ndjson|cbor|cbor-seq] [--detail compact|standard|full]
      Print OneMoreFFmpeg build version, commit, build time, Go version, OS/arch.
      v2 Schema: omf.version/v2`,
	"detect": `  one-more-ffmpeg detect [--dir PATH] [--scan --roots DIR,...] [--no-path] [--no-env] [--no-common] [--no-managed] [--isolated] [--no-validate]
      Discover FFmpeg installations across PATH, env vars (ONE_MORE_FFMPEG_DIR, FFMPEG_DIR), managed installs, and common dirs.
      --dir PATH                probe one explicit directory or executable path
      --isolated                portable isolation mode (skip host env vars and OS common dirs; also via OMF_ISOLATED=1)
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
	"capabilities check-args": `  one-more-ffmpeg capabilities check-args [cmd...] [--cmd C]... [--static-only] [--verify-decode] [--probe-subtitle auto|none|text|bitmap] [--concurrency N]
      Alias: capabilities check
      Validate full or partial FFmpeg command(s) concurrently via static capability/topology analysis + 1:1 synthetic live dry-run probe.
      Place OMF flags (--output-format, --detail, --where, etc.) BEFORE -- (placing them after -- fails with OMF-E7001).
      --verify-decode   decode the dry-run output back to null to catch muxed-but-undecodable container/codec bugs
      --probe-subtitle  synthetic probe subtitle track profile: auto (default), none, text (.srt), or bitmap (PGS .sup)
      Examples:
        one-more-ffmpeg capabilities check-args --cmd "ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4"
        one-more-ffmpeg capabilities check-args --verify-decode --cmd "ffmpeg -i in.mp4 -c:v rv20 -f avi out.avi"
        one-more-ffmpeg capabilities check-args --probe-subtitle bitmap --cmd "ffmpeg -i in.mkv -filter_complex '[0:s:0]format=rgba[s];[0:v][s]overlay[v]' -map '[v]' out.mp4"
        one-more-ffmpeg capabilities check-args --static-only --cmd "-vf yadif,crop=640:480,round=down"
      v2 Schema: omf.capabilities/v2`,
	"capabilities inspect": `  one-more-ffmpeg capabilities inspect <ffmpeg-expr...>
      Alias: capabilities expr
      Parse and analyze compound FFmpeg arguments and filter chains against the active FFmpeg build.
      Examples:
        one-more-ffmpeg capabilities inspect -vf yadif,crop=640:480,fps=15:round=down
        one-more-ffmpeg capabilities inspect -c:v libx264 -b:v 512k -f mp4
      v2 Schema: omf.capabilities/v2`,
	"capabilities batch": `  one-more-ffmpeg capabilities batch [query...] [--list K] [--topic T] [--options S] [--common-args A] [--inspect E] [--all] [--match Q] [--flags F] [--fail-fast] [--count-only]
      Execute multiple capability queries concurrently in a single invocation.
      --count-only  for list items, return only entry/hardware counts without individual rows
      Examples:
        one-more-ffmpeg capabilities batch encoders,decoders encoder=libx264,format=mp4
        one-more-ffmpeg capabilities batch --list encoders,filters --count-only --output-format json
        one-more-ffmpeg capabilities batch --list encoders --topic filter=scale --common-args "[-bufsize|-crf]"
      v2 Schema: omf.capabilities/v2`,
	"capabilities profile": `  one-more-ffmpeg capabilities profile [--dir DIR | --ffmpeg PATH | --installation-id ID] [--refresh] [--no-cache]
      Return a lightweight aggregated build profile (version, fingerprint, all 15 capability list counts, hardware presence, and hwaccels) in a single call.
      Examples:
        one-more-ffmpeg capabilities profile --output-format json
        one-more-ffmpeg capabilities profile --output-format json --detail full
      v2 Schema: omf.capabilities/v2`,
	"capabilities common-args": `  one-more-ffmpeg capabilities common-args [<-arg | [-args1|-args2]>] [--help-topic <topic|component>]
      Query one FFmpeg argument, bracket list, or component scope (accepts qualified topics like encoder=libx264 or bare component names like libx264, flv, scale, h264_metadata).
      When --help-topic is provided, arg may be omitted to list all options in the resolved scope(s), and leading '-' is optional.
      Examples:
        one-more-ffmpeg capabilities common-args -bufsize
        one-more-ffmpeg capabilities common-args "[-bufsize|-crf]"
        one-more-ffmpeg capabilities common-args -crf --help-topic libx264
        one-more-ffmpeg capabilities common-args --help-topic flv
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
      Bare 'preflight' defaults to --scope auto (hardware + common software baseline encoders).
      Bare 'preflight --format <fmt>' without --codec/--codecs/--all still returns OMF-E7001.
      Key Flags:
        --all | --scope auto|hardware|all  auto (default), hardware-only, or all declared non-experimental targets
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
	"download": `  one-more-ffmpeg download [--release release.json | --provider ID] [--track daily|stable] [--dir DIR] [--max-bytes N] [--min-speed KIB] [--speed-test] [--proxy URL] [--github-mirror auto|fast|off|URL]
      Download an FFmpeg archive (and companion archives) with HTTP Range resume, dynamic mirror pool failover, and SHA-256 verification.
      --release FILE            offline release JSON (raw or resolve --output-format json; UTF-8/UTF-16)
      --dir DIR                 absolute download directory
      --min-speed KIB           sustained speed floor in KiB/s before mirror switch (default 512; 0 disables)
      --speed-test              probe live GitHub mirrors and direct connection by real 128 KiB Range GET throughput before downloading
      --github-mirror MODE      auto (default) | fast (probe dynamic mirror pool first) | off | https://...
      v2 Schema: omf.artifact/v2`,
	"install": `  one-more-ffmpeg install [--release release.json] [--track daily|stable] [--artifact ARCHIVE] [--apply] [--force] [--min-speed KIB] [--speed-test] [--no-current] [--no-env] [--emit-trio-lock] [--system] [--authorize-system] [--overwrite-system-ffmpeg]
      Install a downloaded FFmpeg archive into the managed root and configure PATH/env.
      Dry-run by default; pass --apply to write. Journaled for rollback via 'journal rollback'.
      --speed-test              probe live mirrors by throughput before downloading
      --overwrite-system-ffmpeg replace system-level ffmpeg/ffprobe/ffplay after backup (requires --system --authorize-system + Administrator/root)
      v2 Schema: omf.install/v2`,
	"uninstall": `  one-more-ffmpeg uninstall [--current|--root DIR|--installation-id ID|--release FILE|--provider P --release-tag T] [--unset-env] [--purge] [--apply]
      Remove a managed FFmpeg installation (defaults to current or sole managed install).
      Dry-run by default; moves to <data-root>/quarantine unless --purge is set.
      v2 Schema: omf.uninstall/v2`,
	"upgrade": `  one-more-ffmpeg upgrade [--track daily|stable] [--release-line master|stable|n9.1] [--save-old] [--dry-run|--check] [--force] [--min-speed KIB] [--speed-test] [--no-env] [--system] [--authorize-system] [--overwrite-system-ffmpeg]
      Upgrade the active managed FFmpeg installation to the latest release (applies by default).
      Installs, verifies, and switches current BEFORE removing the previous version (--save-old keeps it).
      --speed-test              probe live mirrors by throughput before downloading
      --overwrite-system-ffmpeg replace system-level ffmpeg/ffprobe/ffplay after backup (requires --system --authorize-system + Administrator/root)
      v2 Schema: omf.upgrade/v2`,
	"one-key-install-ffmpeg": `  one-more-ffmpeg one-key-install-ffmpeg [--provider official|martin-riedl|ID] [--track daily|stable] [--release-line master|stable|n9.1] [--dry-run] [--speed-test] [--no-env] [--emit-trio-lock] [--force] [--min-speed KIB] [--system] [--authorize-system] [--overwrite-system-ffmpeg]
      Aliases: one-install, one-key-install
      Resolves, downloads, verifies, installs FFmpeg, and configures PATH/env in one step (applies by default).
      --speed-test              probe live mirrors by throughput before downloading
      --overwrite-system-ffmpeg replace system-level ffmpeg/ffprobe/ffplay after backup (requires --system --authorize-system + Administrator/root)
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
	"serve": `  one-more-ffmpeg serve [--listen local|unix://...|pipe://...|https://host:port|quic://host:port|http://host:port] [--insecure-http]
                        [--tls-cert PATH --tls-key PATH | --tls-self-signed [--tls-ca-out PATH]]
                        [--disable-http3] [--disable-http1] [--disable-http2] [--auth-token TOKEN]
                        [--default-ffmpeg PATH | --default-dir DIR | --default-installation-id ID | --default-from-env]
                        [--max-concurrent N] [--request-timeout 60s] [--idle-timeout DURATION] [--ready-file PATH]
      [EXPERIMENTAL] Start the Connect-RPC v2 server over local IPC (h2c over Named Pipe / Unix socket), plaintext http://
      (h2c default + automatic RFC 7540 HTTP/1.1 Upgrade: h2c), or TLS 1.3 https:// / quic:// (Linux & Windows; macOS is client-only).
      Canonical prefixes are https://, quic://, and http:// (legacy aliases h3://, h2://, h2c:// are normalized with OMF-W1010).
      HTTP/1.1 is DEPRECATED (OMF-W1009) and retained for compatibility; pass --disable-http1 to enforce strict h2c/H2/H3.
      Plaintext TCP HTTP requires --insecure-http (or OMF_INSECURE_HTTP=1) and must NOT be exposed on the public internet.
      Optional default target: set --default-ffmpeg / --default-dir / --default-installation-id / --default-from-env (or OMF_DEFAULT_*)
      so requests omitting target fields do not hit OMF-E7001 on multi-FFmpeg hosts; per-request X-OMF-Default-FFmpeg / X-OMF-Default-Dir /
      X-OMF-Default-Installation-Id headers are also supported (payload fields > HTTP header > server default; feature: rpc-header-target).
      Optional Bearer auth: set --auth-token or OMF_RPC_TOKEN to protect /omf.v2.Service/* (GET /healthz stays unauthenticated).
      Endpoints: POST /omf.v2.Service/* (19 Connect-RPC v2 unary & server-streaming procedures, JSON/CBOR/NDJSON + Accept: application/x-ndjson), GET /healthz.
      Protocol: omf.rpc/v2`,
	"client": `  one-more-ffmpeg client [--endpoint local|unix://...|pipe://...|https://host:port|quic://host:port|http://host:port] [--timeout 30s]
                         [--rpc-codec json|cbor|ndjson] [--auth-token TOKEN] [--tls-ca PATH] [--tls-insecure-skip-verify]
                         [--disable-http3] [--disable-http1] [--disable-http2] <ping|methods|call|exec>
      [EXPERIMENTAL] Call a running OneMoreFFmpeg Connect-RPC v2 server over local IPC (h2c), http:// (h2c default), or https:// / quic:// (Windows, Linux, and macOS).
      Legacy prefixes h3://, h2://, and h2c:// are accepted as deprecated aliases (OMF-W1010) and normalized automatically.
      Note: --where and --output-file are local-only; pass "where" / "output_format" inside the RPC payload.
      On PowerShell, prefer --params-file, stdin (--params -), or API tools like Postman / resterm to avoid quote stripping.
      client ping                                              Check server health, negotiated HTTP protocol, and metadata
      client methods                                           List all 19 supported Connect-RPC v2 procedures
      client call <method> [--params JSON|- | --params-file F] Invoke any Connect-RPC v2 unary procedure (e.g. /omf.v2.Service/Hardware)
      client exec [--stream] -- <args...>                      Execute a read-only OneMoreFFmpeg command remotely (unary or server-streaming)`,
	"mcp": `  one-more-ffmpeg mcp serve [--request-timeout 60s] [--listen http://127.0.0.1:8080 --insecure-http | https://host:port ...]
      [EXPERIMENTAL] Run a strictly read-only Model Context Protocol (MCP) server over stdio (default) or pure Streamable HTTP (--listen).
      Tools (14): ffmpeg_version, ffmpeg_detect, ffmpeg_validate, ffmpeg_hardware_profile, ffmpeg_doctor,
                  ffmpeg_capabilities_list, ffmpeg_capabilities_topic, ffmpeg_capabilities_options,
                  ffmpeg_capabilities_profile, ffmpeg_capabilities_common_args, ffmpeg_capabilities_inspect,
                  ffmpeg_capabilities_batch, ffmpeg_capabilities_check_args, ffmpeg_preflight.
      Resources (3): omf://server/info, omf://hardware/profile, omf://doctor/status.
      Connect-RPC (/omf.v2.Service/*) is NEVER exposed by mcp serve.`,
	"mcp serve": `  one-more-ffmpeg mcp serve [--request-timeout 60s]
                            [--default-ffmpeg PATH | --default-dir DIR | --default-installation-id ID | --default-from-env]
                            [--listen local|unix://...|pipe://...|https://host:port|quic://host:port|http://host:port]
                            [--mcp-path /mcp] [--stateless] [--response-format sse|json] [--session-timeout 30m] [--stream-keepalive 15s]
                            [--allowed-hosts HOSTS] [--trusted-origins ORIGINS] [--auth-token TOKEN]
                            [--insecure-http] [--tls-cert PATH --tls-key PATH | --tls-self-signed [--tls-ca-out PATH]]
                            [--max-concurrent 16] [--idle-timeout DURATION] [--ready-file PATH]
      [EXPERIMENTAL] Start the read-only MCP server over stdio (default when --listen is omitted) or Streamable HTTP (--listen).
      Default target flags (--default-ffmpeg/--default-dir/--default-installation-id/--default-from-env or OMF_DEFAULT_*) work in both stdio and HTTP modes.
      Streamable HTTP also supports per-request X-OMF-Default-FFmpeg / X-OMF-Default-Dir / X-OMF-Default-Installation-Id headers (tool args > header > server default).
      Streamable HTTP defaults to stateful mode (Mcp-Session-Id, 30m idle timeout) with SSE keep-alive for ngrok/frp/proxies.
      Binding an explicit non-loopback LAN IP auto-allows that IP's Host header; wildcard 0.0.0.0/:: and ngrok/frp tunnels still require --allowed-hosts (or localhost Host rewrite) plus --auth-token / OMF_MCP_TOKEN.
      Mutating operations (install, uninstall, upgrade, env, rollback, provider edits) and Connect-RPC endpoints are never exposed.`,
}
