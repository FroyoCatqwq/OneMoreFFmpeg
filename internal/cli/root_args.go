package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli/render"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	urfave "github.com/urfave/cli/v3"
)

// takesValue is the single source of truth for "which flag eats the next
// argument". Both wantsV2OutputFormat (v2_output.go) and hasInDetailUsage must agree, or a
// flag value equal to --in-detail-usage is misread as the usage request.
var takesValue = map[string]bool{
	"--log-level": true,
	"--dir":       true, "--roots": true, "--max-depth": true, "--max-files": true,
	"--timeout": true, "--probe-timeout": true,
	"--provider": true, "--track": true, "--target": true, "--variant": true,
	"--linkage": true,
	"--release": true, "--artifact": true, "--root": true, "--journal": true,
	"--id": true, "--url": true, "--sha256": true, "--checksums-url": true,
	"--license-hint": true, "--mode": true, "--name": true,
	"--max-bytes": true, "--min-speed": true, "--only": true, "--release-line": true, "--release-tag": true,
	"--installation-id": true, "--help-topic": true, "--cache-dir": true,
	"--ffmpeg": true, "--match": true, "--flags": true, "--topic": true, "--scope": true,
	"--proxy": true, "--github-mirror": true,
	"--shell": true, "--path": true, "--channel": true,
	"--list": true, "--options": true, "--common-args": true, "--inspect": true,
	"--cmd": true, "--concurrency": true, "--probe-subtitle": true,
	"--codec": true, "--codecs": true, "--encoder": true, "--decoder": true,
	"--hwaccel": true, "--filter": true, "--format": true, "--media-type": true,
	"--subtitle-mode": true, "--subtitle-format": true,
	"--input": true, "--chunk-size-mib": true,
	"--status": true, "--tag": true,
	"--smb-max-rtt-ms": true, "--smb-max-jitter-ms": true, "--smb-min-mbps": true,
	"--output-format": true, "--detail": true, "--where": true,
	"--limit": true, "--cursor": true, "--output-file": true,
	"--listen": true, "--max-concurrent": true,
	"--request-timeout": true, "--idle-timeout": true, "--ready-file": true,
	"--tls-cert": true, "--tls-key": true, "--tls-ca-out": true, "--tls-ca": true,
	"--endpoint": true, "--rpc-codec": true, "--auth-token": true, "--params": true, "--params-file": true,
	"--mcp-path": true, "--response-format": true, "--session-timeout": true,
	"--stream-keepalive": true, "--allowed-hosts": true, "--trusted-origins": true,
	"--default-ffmpeg": true, "--default-dir": true, "--default-installation-id": true,
}

func isHelpToken(arg string) bool {
	return matchesBoolFlag(arg, "--help", "-h", "-help")
}

func isUsageToken(arg string) bool {
	return matchesBoolFlag(arg, "--in-detail-usage", "-in-detail-usage", "--usage", "-usage")
}

func isHelpOrUsageToken(arg string) bool {
	return isHelpToken(arg) || isUsageToken(arg)
}

func shouldSkipFlagValue(args []string, index int, name string, hasEquals bool) bool {
	if !takesValue[name] || hasEquals || index+1 >= len(args) {
		return false
	}
	// Never let a value-taking flag swallow an explicit help/usage flag such as
	// `--input --usage` or `--format --help`. Callers who genuinely need a
	// literal value named `--usage` can pass `--input=--usage` or place it after `--`.
	if isHelpOrUsageToken(args[index+1]) {
		return false
	}
	return true
}

func matchesBoolFlag(arg string, names ...string) bool {
	name, rawVal, hasEquals := strings.Cut(arg, "=")
	for _, want := range names {
		if name != want {
			continue
		}
		if !hasEquals {
			return true
		}
		v, err := strconv.ParseBool(strings.TrimSpace(rawVal))
		return err == nil && v
	}
	return false
}

// hasInDetailUsage detects --usage / --in-detail-usage before `--`, even when
// typed right after a value-taking flag (e.g. `preflight --input --usage`).
func hasInDetailUsage(args []string) bool {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if isUsageToken(arg) {
			return true
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		if shouldSkipFlagValue(args, index, name, hasEquals) {
			index++
		}
	}
	return false
}

// extractCommandPath extracts the top-level command and optional subcommand
// tokens from args (skipping flags, flag values, and help/usage tokens).
func extractCommandPath(args []string) []string {
	var path []string
	for index := 1; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if isHelpOrUsageToken(arg) {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			name, _, hasEquals := strings.Cut(arg, "=")
			if shouldSkipFlagValue(args, index, name, hasEquals) {
				index++
			}
			continue
		}
		if arg == "help" || arg == "h" {
			continue
		}
		if len(path) == 0 {
			path = append(path, arg)
			continue
		}
		if len(path) == 1 && render.IsKnownSubcommand(path[0], arg) {
			path = append(path, arg)
		}
		break
	}
	return path
}

// extractTopLevelCommand returns the first positional command token from args
// (skipping global flag values and help/usage flags), or "" when none exists.
func extractTopLevelCommand(args []string) string {
	path := extractCommandPath(args)
	if len(path) == 0 {
		return ""
	}
	return path[0]
}

// normalizeHelpArgs rewrites any help invocation—whether leading
// (`one-more-ffmpeg --help <cmd> [subcmd]`) or trailing after an incomplete
// value-taking flag (`one-more-ffmpeg preflight --scope hardware --input --help`)—
// into `one-more-ffmpeg [cmd [subcmd]] --help` so urfave/cli never swallows
// `--help` as a flag value and always prints the targeted command's help.
func normalizeHelpArgs(args []string) []string {
	if len(args) <= 2 {
		return args
	}
	var cmdTokens []string
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if isHelpOrUsageToken(arg) {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			name, _, hasEquals := strings.Cut(arg, "=")
			if shouldSkipFlagValue(args, i, name, hasEquals) {
				i++
			}
			continue
		}
		if len(cmdTokens) == 0 {
			if _, _, ok := render.ResolveUsageCommand(arg); !ok {
				return args
			}
			cmdTokens = append(cmdTokens, arg)
			continue
		}
		if len(cmdTokens) == 1 && render.IsKnownSubcommand(cmdTokens[0], arg) {
			cmdTokens = append(cmdTokens, arg)
		}
	}
	out := make([]string, 0, 1+len(cmdTokens)+1)
	out = append(out, args[0])
	out = append(out, cmdTokens...)
	out = append(out, "--help")
	return out
}

// hasHelpFlag detects --help/-h requested before `--`, even when placed right
// after a value-taking flag (e.g. `preflight --input --help`).
// Combined with --json it must be refused so stdout stays JSON-only.
func hasHelpFlag(args []string) bool {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if isHelpToken(arg) {
			return true
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		if shouldSkipFlagValue(args, index, name, hasEquals) {
			index++
		}
	}
	return false
}

// hasHelpSubcommand detects urfave's built-in `help` (and alias `h`) command at
// any command level. urfave registers a `help` subcommand on EVERY command that
// has children, so `--json provider help`, `--json h`, etc. all dump plain text
// to stdout. Scan the whole argv (skipping flag values and anything after `--`)
// for a bare `help` or `h` token.
func hasHelpSubcommand(args []string) bool {
	for index := 1; index < len(args); index++ { // skip argv[0] (program name)
		arg := args[index]
		if arg == "--" {
			return false // everything after is a positional arg, not a command
		}
		if arg == "help" || arg == "h" {
			return true
		}
		if strings.HasPrefix(arg, "-") {
			name, _, hasEquals := strings.Cut(arg, "=")
			if shouldSkipFlagValue(args, index, name, hasEquals) {
				index++ // this flag consumes the next token as its value
			}
		}
		// Keep scanning: `help` may follow a parent command (provider help,
		// env set help, ...). Returning early here used to miss those.
	}
	return false
}

// rejectPlainTextUnderJSON guards parent/plain-text commands whose action
// prints human-readable help or completion scripts. Under --output-format such
// output has no structured envelope.
func rejectPlainTextUnderJSON(cmd *urfave.Command) error {
	if v2FormatEnabled(cmd) {
		return apperrors.New(apperrors.E1001,
			"help/usage writes plain text; drop --output-format")
	}
	return nil
}

// rejectOfflineResolveFlags rejects provider flags that are silently ignored
// when an offline --release file is supplied. Failing fast avoids download and
// install acting on a source the caller did not intend.
func rejectOfflineResolveFlags(cmd *urfave.Command) error {
	if strings.TrimSpace(cmd.String("release")) == "" {
		return nil
	}
	for _, name := range []string{"provider", "track", "target", "variant", "linkage", "release-line"} {
		if cmd.IsSet(name) {
			return apperrors.New(apperrors.E1001, "--release cannot be combined with provider resolve flags").
				WithDetails(map[string]any{"flag": "--" + name})
		}
	}
	return nil
}

func sanitizePanic(recovered any) string {
	// Only a bounded type label is safe on the wire. Do not include the value:
	// panic payloads are arbitrary and may carry credentials.
	return fmt.Sprintf("panic of type %T", recovered)
}
