package cli

const detailedUsage = `OneMoreFFmpeg - detailed usage

BASICS
  one-more-ffmpeg <command>               concise human-readable output (default)
  one-more-ffmpeg --json <command>        machine-readable JSON output on stdout
  one-more-ffmpeg --raw <command>         include raw FFmpeg output fields (omitted by default;
                                          pix-fmts/sample-fmts/layouts always render full tables:
                                          explained by default, or FFmpeg native raw table with --raw)
  one-more-ffmpeg --proxy URL <cmd>       use http(s):// or socks5(h):// proxy (or ONE_MORE_FFMPEG_PROXY /
                                          HTTP_PROXY / HTTPS_PROXY / ALL_PROXY)
  one-more-ffmpeg --github-mirror M <cmd> GitHub download acceleration: auto (default: direct then gh-proxy),
                                          gh-proxy (gh-proxy first), off (direct only), or https:// mirror URL
  one-more-ffmpeg <command> --help        per-command help
  one-more-ffmpeg --in-detail-usage       this guide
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
                                          sample-fmts, buildconf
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
                                          e.g. basic, long, full, formats, format=mp4,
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
  hardware [--include-virtual] [--no-runtime-probe] [--json]
                                          [experimental] probe host CPU/SIMD, memory, GPUs (discrete vs
                                          integrated), and acceleration runtimes (schema hardware/v1)
  preflight [--scope auto|hardware|all] [--prefer balanced|speed|quality] [--codecs LIST]
            [--encoder E] [--decoder D] [--hwaccel H] [--filter F]
            [--muxer M [--audio-encoder A]] [--no-hardware] [--refresh|--no-cache] [--json]
                                          [experimental] short-chain FFmpeg probes (declared vs runnable),
                                          container x codec compatibility, and expr-lang hardware
                                          acceleration recommendations (schema preflight/v1)

PROVIDERS / DOWNLOAD / INSTALL
  provider list --json                    built-in official + your custom providers
  provider add --id my --url https://.../ffmpeg.zip --sha256 <64hex> --apply
      Direct mode (default): one archive URL + SHA-256 pin ('official' and 'custom' ids are reserved).
  provider add --id mydir --mode directory --name ffmpeg --url https://host/ffmpeg --apply
      Directory mode: plain static hosting; resolves latest.txt or --release-line
      and builds file names + checksum.sha256 by the documented convention.
  resolve --json > release.json           default: official FFmpeg-Builds latest
      --provider official (default) uses https://github.com/FFmpeg-Builds/FFmpeg-Builds
      latest release; defaults: gpl, static, master snapshot, x86_64 only.
      Stable lines (n9.0 ...) are not supported yet. Check the upstream README
      for OS requirements (a warning with the link is emitted).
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
  update [--prerelease] --apply --json    download, verify SHA-256, replace this binary
  update --recover --json                 recover from an update interrupted by a crash
      --check and --apply are mutually exclusive; --prerelease and --channel stable are
      mutually exclusive; --recover cannot combine with any other update flag;
      amd64 only; data schema update/v1.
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
  docs/reference/CLI_SCHEMA.md            frozen JSON contract & schema reference
  docs/reference/man/one-more-ffmpeg.1    man page: man ./docs/reference/man/one-more-ffmpeg.1
  docs/development/E2E_TESTING.md         Windows/Linux e2e and CI
`
