package cli

import (
	"context"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	urfave "github.com/urfave/cli/v3"
)

func serveCommand(version buildinfo.Info) *urfave.Command {
	return &urfave.Command{
		Name:  "serve",
		Usage: "[EXPERIMENTAL] Run local IPC (Named Pipe / Unix socket) or plaintext HTTP JSON-RPC 2.0 server (Linux & Windows; macOS is client-only)",
		Flags: []urfave.Flag{
			&urfave.StringFlag{
				Name:  "listen",
				Value: "local",
				Usage: "listen endpoint: local (default Named Pipe/UDS), unix:///path, pipe://name, or http://host:port (requires --insecure-http)",
			},
			&urfave.BoolFlag{
				Name:  "insecure-http",
				Usage: "explicitly allow plaintext HTTP TCP server (development/LAN testing only; DO NOT expose on public internet)",
			},
			&urfave.IntFlag{
				Name:  "max-concurrent",
				Value: 16,
				Usage: "maximum concurrent RPC requests",
			},
			&urfave.StringFlag{
				Name:  "request-timeout",
				Value: "60s",
				Usage: "per-request execution timeout (Go duration, e.g. 30s, 2m)",
			},
			&urfave.StringFlag{
				Name:  "idle-timeout",
				Usage: "optional auto-shutdown after inactivity (Go duration, e.g. 5m; disabled when empty)",
			},
			&urfave.StringFlag{
				Name:  "ready-file",
				Usage: "atomically write JSON readiness metadata (endpoint, pid, transport) once bound",
			},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if cmd.NArg() > 0 {
				return apperrors.New(apperrors.E7001, "serve does not accept positional arguments").
					WithDetails(map[string]any{"args": cmd.Args().Slice()})
			}

			insecureHTTP := cmd.Bool("insecure-http")
			if !insecureHTTP {
				if envVal := strings.TrimSpace(os.Getenv("OMF_INSECURE_HTTP")); envVal != "" {
					if parsed, err := strconv.ParseBool(envVal); err == nil && parsed {
						insecureHTTP = true
					}
				}
			}

			reqTimeout, err := parseOptionalDuration(cmd.String("request-timeout"), 60*time.Second)
			if err != nil {
				return apperrors.New(apperrors.E7005, "invalid --request-timeout: "+err.Error())
			}
			idleTimeout, err := parseOptionalDuration(cmd.String("idle-timeout"), 0)
			if err != nil {
				return apperrors.New(apperrors.E7005, "invalid --idle-timeout: "+err.Error())
			}

			eng := engineFrom(ctx)
			nonInteractive := false
			execFn := func(execCtx context.Context, args []string, stdout, stderr io.Writer) int {
				return Run(execCtx, RunOptions{
					Args:        args,
					Stdout:      stdout,
					Stderr:      stderr,
					Interactive: &nonInteractive,
					Version:     version,
					Engine:      eng,
				})
			}

			srv, err := rpc.NewServer(rpc.ServerConfig{
				Listen:         cmd.String("listen"),
				InsecureHTTP:   insecureHTTP,
				MaxConcurrent:  cmd.Int("max-concurrent"),
				RequestTimeout: reqTimeout,
				IdleTimeout:    idleTimeout,
				ReadyFile:      strings.TrimSpace(cmd.String("ready-file")),
				Version:        version,
				Engine:         eng,
				Executor:       execFn,
				Stderr:         stderrFrom(ctx),
			})
			if err != nil {
				return err
			}

			sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stop()
			return srv.Serve(sigCtx)
		},
	}
}

func parseOptionalDuration(raw string, fallback time.Duration) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "0" {
		return fallback, nil
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil {
		return 0, err
	}
	if d < 0 {
		return 0, apperrors.New(apperrors.E7005, "duration must be non-negative")
	}
	return d, nil
}
