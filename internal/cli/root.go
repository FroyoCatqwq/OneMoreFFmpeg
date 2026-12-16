package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/config"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

type RunOptions struct {
	Args        []string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	Interactive *bool
	Version     buildinfo.Info
}

type configContextKey struct{}
type stderrContextKey struct{}
type stdinContextKey struct{}
type interactiveContextKey struct{}
type cmdLogInfoContextKey struct{}

func logFFmpegCommand(ctx context.Context, msg, cmdline string) {
	if cmdline == "" {
		return
	}
	logging.LogProbe(ctx, msg, "tool", "ffmpeg", "command", cmdline)
}

func toolNameFromExecutable(executable string) string {
	base := strings.ToLower(filepath.Base(strings.TrimSpace(executable)))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if base == "" {
		return "ffmpeg"
	}
	return base
}

func hasLogLevelFlag(args []string) bool {
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		if name == "--log-level" || name == "-log-level" {
			return true
		}
		if takesValue[name] && !hasEquals {
			index++
		}
	}
	return false
}

func withConfig(ctx context.Context, cfg config.Config) context.Context {
	return context.WithValue(ctx, configContextKey{}, cfg)
}

func withStderr(ctx context.Context, stderr io.Writer) context.Context {
	return context.WithValue(ctx, stderrContextKey{}, stderr)
}

func withStdin(ctx context.Context, stdin io.Reader) context.Context {
	return context.WithValue(ctx, stdinContextKey{}, stdin)
}

func withInteractive(ctx context.Context, interactive *bool) context.Context {
	if interactive == nil {
		return ctx
	}
	return context.WithValue(ctx, interactiveContextKey{}, *interactive)
}

// stderrFrom returns the caller-supplied stderr so non-fatal warnings from
// download/install obey the same output contract as the rest of the CLI.
func stderrFrom(ctx context.Context) io.Writer {
	if w, ok := ctx.Value(stderrContextKey{}).(io.Writer); ok && w != nil {
		return w
	}
	return os.Stderr
}

func stdinFrom(ctx context.Context) io.Reader {
	if r, ok := ctx.Value(stdinContextKey{}).(io.Reader); ok && r != nil {
		return r
	}
	return os.Stdin
}

func interactiveOverrideFrom(ctx context.Context) (bool, bool) {
	v, ok := ctx.Value(interactiveContextKey{}).(bool)
	return v, ok
}

func configFrom(ctx context.Context) config.Config {
	if cfg, ok := ctx.Value(configContextKey{}).(config.Config); ok {
		return cfg
	}
	return config.Default()
}

// networkConfigFor resolves effective network settings in precedence order:
// CLI flag (--proxy / --github-mirror) > ONE_MORE_FFMPEG_* env > config.toml > defaults.
func networkConfigFor(ctx context.Context, cmd *urfave.Command) (config.NetworkConfig, error) {
	netCfg := configFrom(ctx).Network
	if envProxy := strings.TrimSpace(os.Getenv("ONE_MORE_FFMPEG_PROXY")); envProxy != "" {
		netCfg.Proxy = envProxy
	}
	if envMirror := strings.TrimSpace(os.Getenv("ONE_MORE_FFMPEG_GITHUB_MIRROR")); envMirror != "" {
		netCfg.GitHubMirror = envMirror
	}
	if isFlagSetInChain(cmd, "proxy") {
		netCfg.Proxy = strings.TrimSpace(stringFlagInChain(cmd, "proxy"))
	}
	if isFlagSetInChain(cmd, "github-mirror") {
		netCfg.GitHubMirror = strings.TrimSpace(stringFlagInChain(cmd, "github-mirror"))
	}
	if _, err := netpolicy.ValidateProxyURL(netCfg.Proxy); err != nil {
		return config.NetworkConfig{}, err
	}
	if err := netpolicy.ValidateGitHubMirror(netCfg.GitHubMirror); err != nil {
		return config.NetworkConfig{}, err
	}
	return netCfg, nil
}

func Run(ctx context.Context, opts RunOptions) (code int) {
	ignoreBrokenPipeSignal()
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if len(opts.Args) == 0 {
		opts.Args = []string{"one-more-ffmpeg"}
	}
	// Hard-reject unsupported CPU microarchitectures (< x86-64-v2), i386,
	// Linux glibc < 2.28 / musl, and Windows builds older than 10 1809 / Server 2019.
	if err := platform.CheckRuntimeBaseline(); err != nil {
		writeFailure(opts.Stdout, opts.Stderr, wantsJSON(opts.Args), err)
		return apperrors.ExitCode(err)
	}
	generatingCompletion := hasGenerateShellCompletion(opts.Args)
	var compState completionState
	if generatingCompletion {
		opts.Args, compState = prepareCompletionArgs(opts.Args)
	} else {
		opts.Args = rewriteCapabilitiesCommonArgs(opts.Args)
	}
	// urfave registers a built-in `help` subcommand that writes plain text to
	// root.Writer (stdout), bypassing the flag-based help checks and the
	// per-command rejectPlainTextUnderJSON guard. Treat it as a plain-text
	// request too, so `--json help [cmd]` cannot emit an envelope-less text
	// dump on stdout.
	plainTextRequest := !generatingCompletion && (hasInDetailUsage(opts.Args) || hasHelpFlag(opts.Args) || hasHelpSubcommand(opts.Args))
	if plainTextRequest {
		if wantsJSON(opts.Args) {
			// stdout is JSON-only by contract. Help/usage text has no JSON
			// envelope, so the combination is refused with a valid error
			// envelope rather than dumping plain text onto stdout.
			err := apperrors.New(apperrors.E1001,
				"help/usage writes plain text; drop --json (stdout stays JSON-only)")
			writeFailure(opts.Stdout, opts.Stderr, true, err)
			return apperrors.ExitCode(err)
		}
		if hasInDetailUsage(opts.Args) {
			target := extractTopLevelCommand(opts.Args)
			text, ok := formatDetailedUsage(target)
			if !ok {
				err := apperrors.New(apperrors.E7001, "unknown command").WithDetails(map[string]any{"command": target})
				writeFailure(opts.Stdout, opts.Stderr, false, err)
				return apperrors.ExitCode(err)
			}
			if wantsCompact(opts.Args) {
				text = output.CompactHumanOutput(text)
			}
			if _, err := fmt.Fprint(opts.Stdout, text); err != nil && !output.IsBrokenPipe(err) {
				writeFailure(opts.Stdout, opts.Stderr, false, apperrors.New(apperrors.E7006, "stdout write failed").WithCause(err.Error()))
				return 1
			}
			return 0
		}
		if hasHelpFlag(opts.Args) {
			opts.Args = normalizeHelpArgs(opts.Args)
		}
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			// The raw panic value can contain URLs, headers or tokens. Keep the
			// stable code/message on the wire and put only a short, sanitized
			// type hint in cause. Full detail belongs to controlled logs, never
			// to the external JSON/error contract.
			writeFailure(opts.Stdout, opts.Stderr, wantsJSON(opts.Args),
				apperrors.New(apperrors.E9002, "panic recovered").WithCause(sanitizePanic(recovered)))
			code = 1
		}
	}()

	cmd, err := New(opts)
	if err != nil {
		writeFailure(opts.Stdout, opts.Stderr, wantsJSON(opts.Args), err)
		return apperrors.ExitCode(err)
	}
	ctx = withStderr(ctx, opts.Stderr)
	ctx = withStdin(ctx, opts.Stdin)
	ctx = withInteractive(ctx, opts.Interactive)
	if generatingCompletion {
		ctx = withCompletionState(ctx, compState)
	}
	if err := cmd.Run(ctx, opts.Args); err != nil {
		if errors.Is(err, errBrokenPipe) || output.IsBrokenPipe(err) {
			return 0
		}
		writeFailure(opts.Stdout, opts.Stderr, wantsJSON(opts.Args), err)
		return apperrors.ExitCode(err)
	}
	return 0
}

// v0.6.x: the first-use banner is gone. Start-up prints nothing beyond the
// command's own output; the same guidance lives in --in-detail-usage and
// docs/guides/HOWTO.md, where it is read on purpose instead of on every run.

func New(opts RunOptions) (*urfave.Command, error) {
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	root := &urfave.Command{
		Name:                            "one-more-ffmpeg",
		Usage:                           "Manage FFmpeg discovery, download, installation and environment",
		HideVersion:                     true,
		EnableShellCompletion:           true,
		ConfigureShellCompletionCommand: configureCompletionCommand,
		Writer:                          opts.Stdout,
		ErrWriter:                       opts.Stderr,
		Flags: []urfave.Flag{
			&urfave.BoolFlag{Name: "json", Usage: "write machine-readable JSON to stdout"},
			&urfave.BoolFlag{Name: "compact", Usage: "emit dense, grep-friendly output for external tools (jq, ripgrep, awk) (preview)"},
			&urfave.BoolFlag{Name: "raw", Usage: "include raw FFmpeg output fields (omitted by default)"},
			&urfave.StringFlag{Name: "config", Aliases: []string{"c"}, Usage: "TOML config path"},
			&urfave.StringFlag{Name: "proxy", Usage: "HTTP/HTTPS/SOCKS5 proxy URL (e.g. http://127.0.0.1:7890 or socks5://127.0.0.1:1080)"},
			&urfave.StringFlag{Name: "github-mirror", Usage: "GitHub download acceleration: auto (default), gh-proxy, off, or https:// mirror URL"},
			&urfave.StringFlag{Name: "log-level", Usage: "error|warn|info|debug|trace"},
			&urfave.BoolFlag{Name: "quiet", Usage: "only log errors"},
			&urfave.BoolFlag{Name: "in-detail-usage", Aliases: []string{"usage"}, Usage: "print the detailed usage guide (global, or scoped to a top-level command)"},
		},
		Commands: []*urfave.Command{
			versionCommand(opts.Version),
			detectCommand(),
			validateCommand(),
			capabilitiesCommand(),
			hardwareCommand(),
			preflightCommand(),
			providerCommand(),
			resolveCommand(),
			downloadCommand(),
			installCommand(),
			envCommand(),
			doctorCommand(),
			uninstallCommand(),
			upgradeCommand(),
			oneKeyInstallCommand(),
			oneKeyUninstallCommand(),
			journalCommand(),
			updateCommand(opts.Version),
		},
		Before: func(ctx context.Context, cmd *urfave.Command) (context.Context, error) {
			cfg, configPath, err := loadConfig(cmd)
			if err != nil {
				return ctx, err
			}
			if level := cmd.String("log-level"); level != "" {
				cfg.Log.Level = level
			}
			if cmd.Bool("quiet") || hasGenerateShellCompletion(opts.Args) {
				cfg.Log.Level = "error"
			}
			if cmd.IsSet("proxy") {
				if _, err := netpolicy.ValidateProxyURL(strings.TrimSpace(cmd.String("proxy"))); err != nil {
					return ctx, err
				}
			}
			if cmd.IsSet("github-mirror") {
				if err := netpolicy.ValidateGitHubMirror(strings.TrimSpace(cmd.String("github-mirror"))); err != nil {
					return ctx, err
				}
			}
			logger, err := logging.New(opts.Stderr, cfg.Log)
			if err != nil {
				return ctx, err
			}
			logger.Debug("configuration loaded",
				"config", configPath,
				"log_level", cfg.Log.Level,
				"log_json", cfg.Log.JSON,
			)
			ctx = withConfig(ctx, cfg)
			ctx = logging.WithLogger(ctx, logger)
			// Executed FFmpeg commands stay hidden by default; only show them via
			// the structured logger when logging is enabled (--log-level
			// info|debug|trace or config log.level=debug|trace), never under --quiet.
			explicitLog := cmd.IsSet("log-level") || hasLogLevelFlag(opts.Args)
			quiet := wantsQuiet(opts.Args) || quietEnabled(cmd)
			logAtInfo := !quiet && explicitLog && cfg.Log.Level == "info"
			ctx = context.WithValue(ctx, cmdLogInfoContextKey{}, logAtInfo)
			ctx = logging.WithVerboseCommands(ctx, logAtInfo)
			ctx = ffexec.WithCommandReporter(ctx, func(executable string, args []string) {
				tool := toolNameFromExecutable(executable)
				cmdline := ffexec.FormatCommand(executable, args)
				logging.LogProbe(ctx, "exec "+tool, "tool", tool, "command", cmdline)
			})
			ctx = ffexec.WithCommandResultReporter(ctx, func(runCtx context.Context, res ffexec.Result, runErr error) {
				tool := toolNameFromExecutable(res.Executable)
				phase := ffexec.CommandPhaseFrom(runCtx)
				attrs := []any{
					"tool", tool,
					"exit_code", res.ExitCode,
					"duration_ms", res.DurationMs,
				}
				if phase != "" {
					attrs = append(attrs, "phase", phase)
				}
				if runErr != nil {
					attrs = append(attrs, "error", runErr.Error())
				}
				logging.LogProbe(runCtx, "exec "+tool+" done", attrs...)
			})
			return ctx, nil
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if cmd.NArg() > 0 {
				return apperrors.New(apperrors.E7001, "unknown command").WithDetails(map[string]any{"args": cmd.Args().Slice()})
			}
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			return urfave.ShowRootCommandHelp(cmd)
		},
		OnUsageError: func(ctx context.Context, cmd *urfave.Command, err error, isSubcommand bool) error {
			return apperrors.New(apperrors.E7001, "invalid command usage").WithCause(err.Error())
		},
		ExitErrHandler: func(ctx context.Context, cmd *urfave.Command, err error) {
			// Errors are handled by Run so tests and hosts never call os.Exit.
		},
	}
	var configure func(*urfave.Command)
	configure = func(command *urfave.Command) {
		command.Writer = root.Writer
		command.ErrWriter = root.ErrWriter
		command.OnUsageError = root.OnUsageError
		command.ExitErrHandler = root.ExitErrHandler
		command.ShellComplete = smartShellComplete(command.ShellComplete)
		for _, sub := range command.Commands {
			configure(sub)
		}
	}
	root.ShellComplete = smartShellComplete(root.ShellComplete)
	for _, sub := range root.Commands {
		configure(sub)
	}
	return root, nil
}

// takesValue is the single source of truth for "which flag eats the next
// argument". Both wantsJSON (json.go) and hasInDetailUsage must agree, or a
// flag value equal to --in-detail-usage is misread as the usage request.
var takesValue = map[string]bool{
	"--config": true, "-c": true, "--log-level": true,
	"--dir": true, "--roots": true, "--max-depth": true, "--max-files": true,
	"--timeout": true, "--probe-timeout": true,
	"--provider": true, "--target": true, "--variant": true,
	"--linkage": true,
	"--release": true, "--artifact": true, "--root": true, "--journal": true,
	"--id": true, "--url": true, "--sha256": true, "--checksums-url": true,
	"--license-hint": true, "--mode": true, "--name": true,
	"--max-bytes": true, "--only": true, "--release-line": true, "--release-tag": true,
	"--installation-id": true, "--help-topic": true, "--cache-dir": true,
	"--ffmpeg": true, "--match": true, "--flags": true, "--topic": true, "--scope": true,
	"--proxy": true, "--github-mirror": true,
	"--shell": true, "--path": true, "--channel": true,
	"--list": true, "--options": true, "--common-args": true, "--inspect": true,
	"--cmd": true, "--concurrency": true,
	"--codec": true, "--codecs": true, "--encoder": true, "--decoder": true,
	"--hwaccel": true, "--filter": true, "--format": true, "--media-type": true,
	"--subtitle-mode": true, "--subtitle-format": true,
	"--input": true, "--chunk-size-mib": true,
	"--status": true, "--tag": true,
	"--smb-max-rtt-ms": true, "--smb-max-jitter-ms": true, "--smb-min-mbps": true,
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

// extractTopLevelCommand returns the first positional command token from args
// (skipping global flag values and help/usage flags), or "" when none exists.
func extractTopLevelCommand(args []string) string {
	for index := 1; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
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
		return arg
	}
	return ""
}

// normalizeHelpArgs rewrites any help invocation—whether leading
// (`one-more-ffmpeg --help <cmd> [subcmd]`) or trailing after an incomplete
// value-taking flag (`one-more-ffmpeg preflight --scope hardware --input --help`)—
// into `one-more-ffmpeg [cmd [subcmd...]] --help` so urfave/cli never swallows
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
			if _, _, ok := resolveUsageCommand(arg); !ok {
				return args
			}
			cmdTokens = append(cmdTokens, arg)
			continue
		}
		// Keep subcommand tokens (e.g. `capabilities check-args`, `provider add`).
		if len(cmdTokens) < 3 {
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

// rejectPlainTextUnderJSON guards parent commands whose action only prints
// human-readable help. Under --json such output has no envelope.
func rejectPlainTextUnderJSON(cmd *urfave.Command) error {
	if jsonEnabled(cmd) {
		return apperrors.New(apperrors.E1001,
			"help/usage writes plain text; drop --json (stdout stays JSON-only)")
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
	for _, name := range []string{"provider", "target", "variant", "linkage", "release-line"} {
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

// loadConfig resolves the config source in this order:
//  1. an explicit --config path (must be readable);
//  2. <data-root>/config.toml when it exists (missing file is not an error);
//  3. built-in defaults.
//
// An unresolvable data root is ignored here: read-only commands such as
// `capabilities --no-cache` must work even without HOME/LOCALAPPDATA.
func loadConfig(cmd *urfave.Command) (config.Config, string, error) {
	if cmd.IsSet("config") {
		path := strings.TrimSpace(cmd.String("config"))
		if path == "" {
			return config.Default(), "", nil
		}
		cfg, err := config.Load(path)
		return cfg, path, err
	}
	path, err := paths.ConfigFile()
	if err != nil {
		typed, ok := apperrors.As(err)
		if ok && typed.Code == apperrors.E9003 {
			return config.Default(), "", nil
		}
		return config.Config{}, "", err
	}
	if _, err := os.Stat(path); err != nil && errors.Is(err, os.ErrNotExist) {
		return config.Default(), "", nil
	}
	cfg, err := config.LoadOptional(path)
	if err != nil {
		return config.Config{}, path, err
	}
	return cfg, path, nil
}
