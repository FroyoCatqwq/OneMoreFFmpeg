package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
	urfave "github.com/urfave/cli/v3"
)

type RunOptions struct {
	Args        []string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	Interactive *bool
	Version     buildinfo.Info
}

func Run(ctx context.Context, opts RunOptions) (code int) {
	ignoreBrokenPipeSignal()
	if opts.Stdin == nil {
		opts.Stdin = os.Stdin
	}
	if opts.Stdout == nil {
		opts.Stdout = os.Stdout
	}
	pipeOut := output.NewPipeSafeWriter(opts.Stdout)
	opts.Stdout = pipeOut
	if opts.Stderr == nil {
		opts.Stderr = os.Stderr
	}
	if len(opts.Args) == 0 {
		opts.Args = []string{"one-more-ffmpeg"}
	}
	// Hard-reject unsupported CPU microarchitectures (< x86-64-v2), i386,
	// Linux glibc < 2.28 / musl, and Windows builds older than 10 1809 / Server 2019.
	if err := platform.CheckRuntimeBaseline(); err != nil {
		writeRunFailure(opts.Stdout, opts.Stderr, opts.Args, err)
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
		if _, hasV2 := wantsV2OutputFormat(opts.Args); hasV2 || wantsJSON(opts.Args) {
			// stdout is structured-only by contract. Help/usage text has no
			// envelope, so the combination is refused with a valid error
			// envelope rather than dumping plain text onto stdout.
			err := apperrors.New(apperrors.E1001,
				"help/usage writes plain text; drop --json/--output-format")
			writeRunFailure(opts.Stdout, opts.Stderr, opts.Args, err)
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
			writeRunFailure(opts.Stdout, opts.Stderr, opts.Args,
				apperrors.New(apperrors.E9002, "panic recovered").WithCause(sanitizePanic(recovered)))
			code = 1
		}
	}()

	cmd, err := New(opts)
	if err != nil {
		writeRunFailure(opts.Stdout, opts.Stderr, opts.Args, err)
		return apperrors.ExitCode(err)
	}
	ctx = withStderr(ctx, opts.Stderr)
	ctx = withStdin(ctx, opts.Stdin)
	ctx = withInteractive(ctx, opts.Interactive)
	if generatingCompletion {
		ctx = withCompletionState(ctx, compState)
	}
	runCtx, pipeClosed, stopPipeWatch := output.WatchStdoutPipe(ctx, pipeOut)
	defer stopPipeWatch()
	if err := cmd.Run(runCtx, opts.Args); err != nil {
		if pipeOut.Broken() || pipeClosed() || errors.Is(err, errBrokenPipe) || output.IsBrokenPipe(err) {
			return 0
		}
		writeRunFailure(opts.Stdout, opts.Stderr, opts.Args, err)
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
		Metadata:                        map[string]any{},
		Flags: []urfave.Flag{
			&urfave.BoolFlag{Name: "json", Usage: "[DEPRECATED] write legacy v1 JSON to stdout (onemoreffmpeg.result/v1; scheduled for gradual removal in v1.4.x; prefer --output-format json)"},
			&urfave.StringFlag{Name: "output-format", Usage: "output format: text|json|ndjson|cbor|cbor-seq (experimental --where supports json|ndjson across compact|standard|full)"},
			&urfave.StringFlag{Name: "detail", Usage: "projection detail level: compact|standard|full (default: compact; all levels supported with experimental --where)"},
			&urfave.StringFlag{Name: "where", Usage: "[EXPERIMENTAL] dynamic expr-lang filter against active JSON/NDJSON output fields (compact|standard|full; supports nested subfields, truthy selectors, pipes, optional chaining)"},
			&urfave.IntFlag{Name: "limit", Usage: "maximum items to return for list/stream outputs"},
			&urfave.StringFlag{Name: "cursor", Usage: "pagination cursor for list/stream outputs"},
			&urfave.StringFlag{Name: "output", Usage: "write output atomically to file (recommended for binary cbor/cbor-seq)"},
			&urfave.BoolFlag{Name: "no-cache", Usage: "bypass local probe and capability caches"},
			&urfave.BoolFlag{Name: "compact", Usage: "emit dense, line-oriented output for external tools (jq, head, less, rg, grep, awk, cut)"},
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
			if r := cmd.Root(); r != nil {
				if r.Metadata == nil {
					r.Metadata = map[string]any{}
				}
				r.Metadata["config"] = cfg
			}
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
