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
		Usage: "[EXPERIMENTAL] Run Connect-RPC v2 server over local IPC (h2c over Named Pipe / UDS), plaintext http:// (h2c default + HTTP/1.1 Upgrade: h2c; HTTP/1.1 deprecated), or TLS 1.3 https:// / quic:// (Linux & Windows; macOS is client-only)",
		Flags: append([]urfave.Flag{
			&urfave.StringFlag{
				Name:  "listen",
				Value: "local",
				Usage: "listen endpoint: local (Named Pipe/UDS), unix:///path, pipe://name, https://host:port (TLS 1.3 H3+H2), quic://host:port (strict QUIC H3), or http://host:port (h2c default + HTTP/1.1 Upgrade: h2c; requires --insecure-http; legacy aliases h3://, h2://, h2c:// normalized with OMF-W1010)",
			},
			&urfave.BoolFlag{
				Name:  "insecure-http",
				Usage: "explicitly allow plaintext HTTP TCP server (development/LAN testing only; DO NOT expose on public internet)",
			},
			&urfave.StringFlag{
				Name:  "tls-cert",
				Usage: "path to PEM TLS certificate file for https:// server",
			},
			&urfave.StringFlag{
				Name:  "tls-key",
				Usage: "path to PEM TLS private key file for https:// server",
			},
			&urfave.BoolFlag{
				Name:  "tls-self-signed",
				Usage: "generate an ephemeral self-signed ECDSA P-256 TLS 1.3 certificate for https:// testing",
			},
			&urfave.StringFlag{
				Name:  "tls-ca-out",
				Usage: "write generated self-signed PEM certificate to this path so clients can trust it via --tls-ca",
			},
			&urfave.BoolFlag{
				Name:  "disable-http3",
				Usage: "disable UDP/QUIC HTTP/3 listener on https:// server (serve TCP HTTP/2 only)",
			},
			&urfave.BoolFlag{
				Name:  "disable-http2",
				Usage: "[DEPRECATED] disable HTTP/2 (and h2c) listener (forces deprecated HTTP/1.1; will be removed in a future release)",
			},
			&urfave.BoolFlag{
				Name:  "disable-http1",
				Usage: "disable deprecated HTTP/1.1 listener (serve HTTP/3 + HTTP/2 or h2c only)",
			},
			&urfave.StringFlag{
				Name:  "auth-token",
				Usage: "require Bearer token authentication on /omf.v2.Service/* (prefer env OMF_RPC_TOKEN to avoid shell history exposure)",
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
				Usage: "atomically write JSON readiness metadata (endpoint, pid, transport, protocols, codecs) once bound",
			},
		}, defaultTargetFlags()...),
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectLocalOnlyRPCFlags(cmd); err != nil {
				return err
			}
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

			authToken := strings.TrimSpace(cmd.String("auth-token"))
			if authToken == "" {
				authToken = strings.TrimSpace(os.Getenv("OMF_RPC_TOKEN"))
			}
			defaultTarget, err := resolveDefaultTargetFromCmd(cmd)
			if err != nil {
				return err
			}

			srv, err := rpc.NewServer(rpc.ServerConfig{
				Listen:         cmd.String("listen"),
				InsecureHTTP:   insecureHTTP,
				TLSCertFile:    strings.TrimSpace(cmd.String("tls-cert")),
				TLSKeyFile:     strings.TrimSpace(cmd.String("tls-key")),
				TLSSelfSigned:  cmd.Bool("tls-self-signed"),
				TLSCAOut:       strings.TrimSpace(cmd.String("tls-ca-out")),
				DisableHTTP3:   cmd.Bool("disable-http3"),
				DisableHTTP2:   cmd.Bool("disable-http2"),
				DisableHTTP1:   cmd.Bool("disable-http1"),
				AuthToken:      authToken,
				MaxConcurrent:  cmd.Int("max-concurrent"),
				RequestTimeout: reqTimeout,
				IdleTimeout:    idleTimeout,
				ReadyFile:      strings.TrimSpace(cmd.String("ready-file")),
				Version:        version,
				Engine:         eng,
				Executor:       execFn,
				DefaultTarget:  defaultTarget,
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
