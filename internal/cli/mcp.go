package cli

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appmcp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/mcp"
	urfave "github.com/urfave/cli/v3"
)

func mcpCommand(version buildinfo.Info) *urfave.Command {
	return &urfave.Command{
		Name:  "mcp",
		Usage: "[EXPERIMENTAL] Read-only Model Context Protocol (MCP) server for AI assistants",
		Action: func(_ context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			return urfave.ShowSubcommandHelp(cmd)
		},
		Commands: []*urfave.Command{
			mcpServeCommand(version),
		},
	}
}

func mcpServeCommand(version buildinfo.Info) *urfave.Command {
	return &urfave.Command{
		Name:  "serve",
		Usage: "[EXPERIMENTAL] Run read-only MCP server over stdio (JSON-RPC 2.0 NDJSON; stdout is protocol-only)",
		Flags: []urfave.Flag{
			&urfave.StringFlag{
				Name:  "request-timeout",
				Value: "60s",
				Usage: "per-tool execution timeout (Go duration, e.g. 30s, 2m)",
			},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectMCPIncompatibleFlags(cmd); err != nil {
				return err
			}
			if cmd.NArg() > 0 {
				return apperrors.New(apperrors.E7001, "mcp serve does not accept positional arguments").
					WithDetails(map[string]any{"args": cmd.Args().Slice()})
			}
			reqTimeout, err := parseOptionalDuration(cmd.String("request-timeout"), 60*time.Second)
			if err != nil {
				return apperrors.New(apperrors.E7005, "invalid --request-timeout: "+err.Error())
			}

			var mcpLogger *slog.Logger
			if !quietEnabled(cmd) {
				if lvl, ok := stringFlagFromChain(cmd, "log-level"); ok {
					switch strings.ToLower(strings.TrimSpace(lvl)) {
					case "debug", "trace":
						mcpLogger = slog.New(slog.NewTextHandler(stderrFrom(ctx), &slog.HandlerOptions{
							Level: slog.LevelDebug,
						}))
					}
				}
			}

			srv, err := appmcp.NewServer(appmcp.Config{
				Engine:         engineFrom(ctx),
				Version:        version,
				RequestTimeout: reqTimeout,
				Logger:         mcpLogger,
			})
			if err != nil {
				return err
			}

			sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stop()

			in := io.NopCloser(stdinFrom(ctx))
			out := nopWriteCloser{Writer: cmd.Writer}
			return srv.RunIO(sigCtx, in, out)
		},
	}
}

func rejectMCPIncompatibleFlags(cmd *urfave.Command) error {
	if v2FormatEnabled(cmd) {
		return apperrors.New(apperrors.E7001,
			`--output-format is not supported with mcp serve; stdout is reserved exclusively for MCP JSON-RPC 2.0 frames`)
	}
	if whereExpr, ok := stringFlagFromChain(cmd, "where"); ok && whereExpr != "" {
		return apperrors.New(apperrors.E7001,
			`--where is not supported with mcp serve; pass "where" inside MCP tool arguments instead`)
	}
	if outFile, ok := stringFlagFromChain(cmd, "output-file"); ok && outFile != "" {
		return apperrors.New(apperrors.E7001,
			`--output-file is not supported with mcp serve; MCP communicates over stdio`)
	}
	return nil
}

type nopWriteCloser struct {
	io.Writer
}

func (nopWriteCloser) Close() error { return nil }
