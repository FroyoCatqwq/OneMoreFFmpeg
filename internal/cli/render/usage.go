package render

import (
	"fmt"
	"strings"
)

const detailedUsage = `OneMoreFFmpeg - detailed usage

BASICS & STRUCTURED OUTPUT (v2)
  one-more-ffmpeg <command>               concise human-readable output (default)
  one-more-ffmpeg --output-format FMT <cmd>
                                          v2 output format: text (default human) | json|ndjson (compact machine JSON for
                                          jq, jid, fx, scripts & CI) | cbor|cbor-seq (binary)
                                          (omf.*/v2; --detail compact|standard|full; --limit N; --cursor C; --output-file FILE)
  one-more-ffmpeg --output-format json|ndjson|cbor|cbor-seq [--detail compact|standard|full] --where EXPR <cmd>
                                          [EXPERIMENTAL, LOCAL-ONLY] expr-lang predicate filter over structured output
                                          (for RPC calls, pass "where" inside the RPC request payload instead of --where;
                                          use --detail or pipe to jq/jid for field projection; supports truthy checks like
                                          verify_commands, pipes |, ?., ??, and any/all/filter/map)
  one-more-ffmpeg --compact <command>     text-only: strip blank lines & extra indentation for line-oriented text tools
                                          (rg, grep, awk, cut, head, less); no-op under --output-format json|ndjson|cbor
                                          (for jq/jid use --output-format json or ndjson; distinct from --detail compact)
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
  capabilities check-args [cmd...] [--cmd C]... [--static-only] [--verify-decode] [--probe-subtitle auto|none|text|bitmap] [--concurrency N]
                                          validate full or partial FFmpeg commands concurrently (static + live dry-run [+ decode])
  hardware [--include-virtual] [--no-runtime-probe]
                                          probe host CPU/SIMD, memory, GPUs, and acceleration runtimes
  preflight [--all | --scope auto|hardware|all] [--media-type video,audio,image,subtitle]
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
  download [--release release.json | --provider ID] [--track daily|stable] [--dir DIR] [--min-speed KIB] [--speed-test]
                                          download with HTTP Range resume, dynamic mirror failover, --speed-test throughput probe, SHA-256 verification
  install [--release release.json] [--artifact ARCHIVE] [--apply] [--force] [--speed-test] [--no-current] [--no-env]
          [--emit-trio-lock] [--system] [--authorize-system] [--overwrite-system-ffmpeg]
                                          install into managed root and configure PATH/env (dry-run by default)
  uninstall [--current|--root DIR|--installation-id ID|--release FILE|--provider P --release-tag T]
            [--unset-env] [--purge] [--apply]
                                          remove managed install (dry-run by default; quarantine unless --purge)
  upgrade [--track daily|stable] [--save-old] [--dry-run|--check] [--force] [--speed-test] [--no-env]
          [--system] [--authorize-system] [--overwrite-system-ffmpeg]
                                          upgrade active managed FFmpeg (applies by default)
  one-key-install-ffmpeg [--dry-run] [--speed-test] [--no-env] [--emit-trio-lock] [--force]
                         [--system] [--authorize-system] [--overwrite-system-ffmpeg]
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

// IsKnownSubcommand reports whether sub is a registered subcommand (or alias)
// under parent.
func IsKnownSubcommand(parent, sub string) bool {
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

// ResolveUsageCommand resolves a command name or alias to its canonical name
// and detailed usage text.
func ResolveUsageCommand(name string) (canonical, section string, ok bool) {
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

// FormatDetailedUsagePath formats the full or per-command detailed usage guide.
func FormatDetailedUsagePath(cmdPath []string) (string, bool) {
	if len(cmdPath) == 0 {
		return detailedUsage, true
	}
	canonicalParent, parentSection, ok := ResolveUsageCommand(cmdPath[0])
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
