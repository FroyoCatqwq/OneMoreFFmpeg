package cli

import (
	"context"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appmcp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/mcp"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	urfave "github.com/urfave/cli/v3"
)

func mcpCommand(version buildinfo.Info) *urfave.Command {
	return &urfave.Command{
		Name:  "mcp",
		Usage: "[EXPERIMENTAL] Read-only Model Context Protocol (MCP) server for AI assistants (stdio or Streamable HTTP)",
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
		Usage: "[EXPERIMENTAL] Run read-only MCP server over stdio (default) or Streamable HTTP (--listen, pure read-only without Connect-RPC)",
		Flags: append([]urfave.Flag{
			&urfave.StringFlag{
				Name:  "request-timeout",
				Value: "60s",
				Usage: "per-tool execution timeout (Go duration, e.g. 30s, 2m)",
			},
			&urfave.StringFlag{
				Name:  "listen",
				Usage: "enable pure read-only MCP Streamable HTTP on this endpoint (empty = stdio): local, unix:///path, pipe://name, https://host:port, quic://host:port, or http://host:port (requires --insecure-http)",
			},
			&urfave.StringFlag{
				Name:  "mcp-path",
				Value: appmcp.DefaultMCPPath,
				Usage: "HTTP route path for MCP Streamable HTTP (default: /mcp; requires --listen)",
			},
			&urfave.BoolFlag{
				Name:  "stateless",
				Usage: "run MCP Streamable HTTP in stateless mode without Mcp-Session-Id (SEP-2567; requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "response-format",
				Value: "sse",
				Usage: "MCP Streamable HTTP POST response format: sse (text/event-stream, default) or json (application/json; requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "session-timeout",
				Value: "30m",
				Usage: "idle timeout for stateful MCP HTTP sessions (Go duration, e.g. 30m, 1h; requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "stream-keepalive",
				Value: "15s",
				Usage: "SSE keep-alive comment interval for long tool calls behind reverse proxies/ngrok/frp (Go duration; requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "allowed-hosts",
				Usage: "comma-separated Host header allowlist for reverse proxies/tunnels (e.g. '*.ngrok-free.app,mcp.example.com' or '*'; loopback always allowed; requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "trusted-origins",
				Usage: "comma-separated trusted browser Origins for Cross-Origin Protection (e.g. 'http://localhost:6274'; requires --listen)",
			},
			&urfave.BoolFlag{
				Name:  "insecure-http",
				Usage: "explicitly allow plaintext http:// MCP Streamable HTTP listener (for localhost behind ngrok/frp or LAN testing; requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "tls-cert",
				Usage: "path to PEM TLS certificate file for https:// MCP listener (requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "tls-key",
				Usage: "path to PEM TLS private key file for https:// MCP listener (requires --listen)",
			},
			&urfave.BoolFlag{
				Name:  "tls-self-signed",
				Usage: "generate an ephemeral self-signed ECDSA P-256 TLS 1.3 certificate for https:// MCP testing (requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "tls-ca-out",
				Usage: "write generated self-signed PEM certificate to this path (requires --listen)",
			},
			&urfave.BoolFlag{
				Name:  "disable-http3",
				Usage: "disable UDP/QUIC HTTP/3 listener on https:// MCP server (requires --listen)",
			},
			&urfave.BoolFlag{
				Name:  "disable-http2",
				Usage: "disable HTTP/2 (and h2c) listener on MCP HTTP server (requires --listen)",
			},
			&urfave.BoolFlag{
				Name:  "disable-http1",
				Usage: "disable HTTP/1.1 listener on MCP HTTP server (requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "auth-token",
				Usage: "require Bearer token authentication on MCP Streamable HTTP (prefer env OMF_MCP_TOKEN or OMF_RPC_TOKEN; requires --listen)",
			},
			&urfave.IntFlag{
				Name:  "max-concurrent",
				Value: 16,
				Usage: "maximum concurrent MCP HTTP POST tool executions (requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "idle-timeout",
				Usage: "optional auto-shutdown after HTTP inactivity (Go duration, e.g. 10m; requires --listen)",
			},
			&urfave.StringFlag{
				Name:  "ready-file",
				Usage: "atomically write JSON readiness metadata (endpoint, mcp_url, mcp_mode, pid, auth_required) once bound (requires --listen)",
			},
		}, defaultTargetFlags()...),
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

			defaultTarget, err := resolveDefaultTargetFromCmd(cmd)
			if err != nil {
				return err
			}

			mcpLogger := buildMCPLogger(ctx, cmd)
			srv, err := appmcp.NewServer(appmcp.Config{
				Engine:         engineFrom(ctx),
				Version:        version,
				RequestTimeout: reqTimeout,
				DefaultTarget:  defaultTarget,
				Logger:         mcpLogger,
			})
			if err != nil {
				return err
			}

			sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stop()

			listen := strings.TrimSpace(cmd.String("listen"))
			if listen == "" {
				if err := rejectMCPHTTPOnlyFlagsInStdioMode(cmd); err != nil {
					return err
				}
				in := io.NopCloser(stdinFrom(ctx))
				out := nopWriteCloser{Writer: cmd.Writer}
				return srv.RunIO(sigCtx, in, out)
			}
			return runMCPStreamableHTTP(sigCtx, mcpHTTPServeOptions{
				baseCtx:       ctx,
				cmd:           cmd,
				version:       version,
				srv:           srv,
				logger:        mcpLogger,
				listen:        listen,
				reqTimeout:    reqTimeout,
				defaultTarget: defaultTarget,
			})
		},
	}
}

func buildMCPLogger(ctx context.Context, cmd *urfave.Command) *slog.Logger {
	if quietEnabled(cmd) {
		return nil
	}
	lvl, ok := stringFlagFromChain(cmd, "log-level")
	if !ok {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(lvl)) {
	case "debug", "trace":
		return slog.New(slog.NewTextHandler(stderrFrom(ctx), &slog.HandlerOptions{
			Level: slog.LevelDebug,
		}))
	default:
		return nil
	}
}

type mcpHTTPServeOptions struct {
	baseCtx       context.Context
	cmd           *urfave.Command
	version       buildinfo.Info
	srv           *appmcp.Server
	logger        *slog.Logger
	listen        string
	reqTimeout    time.Duration
	defaultTarget engine.DefaultTarget
}

func runMCPStreamableHTTP(sigCtx context.Context, opts mcpHTTPServeOptions) error {
	cmd := opts.cmd
	sessionTimeout, err := parseOptionalDuration(cmd.String("session-timeout"), 30*time.Minute)
	if err != nil {
		return apperrors.New(apperrors.E7005, "invalid --session-timeout: "+err.Error())
	}
	keepAlive, err := parseOptionalDuration(cmd.String("stream-keepalive"), 15*time.Second)
	if err != nil {
		return apperrors.New(apperrors.E7005, "invalid --stream-keepalive: "+err.Error())
	}
	idleTimeout, err := parseOptionalDuration(cmd.String("idle-timeout"), 0)
	if err != nil {
		return apperrors.New(apperrors.E7005, "invalid --idle-timeout: "+err.Error())
	}

	insecureHTTP := cmd.Bool("insecure-http")
	if !insecureHTTP {
		if envVal := strings.TrimSpace(os.Getenv("OMF_INSECURE_HTTP")); envVal != "" {
			if parsed, err := strconv.ParseBool(envVal); err == nil && parsed {
				insecureHTTP = true
			}
		}
	}

	jsonResponse, err := parseMCPResponseFormat(cmd.String("response-format"))
	if err != nil {
		return err
	}

	ep, err := rpc.ParseEndpoint(opts.listen)
	if err != nil {
		return err
	}
	listenHost := ""
	if ep.Kind == rpc.TransportHTTP || ep.Kind == rpc.TransportHTTPS {
		if h, _, splitErr := net.SplitHostPort(ep.Address); splitErr == nil {
			listenHost = h
		}
	}

	authToken := resolveMCPAuthToken(cmd)
	explicitHosts := appmcp.ParseCommaList(cmd.String("allowed-hosts"))
	allowedHosts, err := appmcp.ResolveEffectiveAllowedHosts(explicitHosts, listenHost)
	if err != nil {
		return err
	}
	trustedOrigins := appmcp.ParseCommaList(cmd.String("trusted-origins"))

	mcpHandler, err := opts.srv.StreamableHTTPHandler(appmcp.StreamableHTTPConfig{
		Stateless:       cmd.Bool("stateless"),
		JSONResponse:    jsonResponse,
		SessionTimeout:  sessionTimeout,
		StreamKeepAlive: keepAlive,
		AuthToken:       authToken,
		AllowedHosts:    allowedHosts,
		TrustedOrigins:  trustedOrigins,
		MaxConcurrent:   cmd.Int("max-concurrent"),
		Logger:          opts.logger,
	})
	if err != nil {
		return err
	}

	httpSrv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:          opts.listen,
		InsecureHTTP:    insecureHTTP,
		TLSCertFile:     strings.TrimSpace(cmd.String("tls-cert")),
		TLSKeyFile:      strings.TrimSpace(cmd.String("tls-key")),
		TLSSelfSigned:   cmd.Bool("tls-self-signed"),
		TLSCAOut:        strings.TrimSpace(cmd.String("tls-ca-out")),
		DisableHTTP3:    cmd.Bool("disable-http3"),
		DisableHTTP2:    cmd.Bool("disable-http2"),
		DisableHTTP1:    cmd.Bool("disable-http1"),
		AuthToken:       authToken,
		MaxConcurrent:   cmd.Int("max-concurrent"),
		RequestTimeout:  opts.reqTimeout,
		IdleTimeout:     idleTimeout,
		ReadyFile:       strings.TrimSpace(cmd.String("ready-file")),
		Version:         opts.version,
		Engine:          engineFrom(opts.baseCtx),
		DefaultTarget:   opts.defaultTarget,
		Stderr:          stderrFrom(opts.baseCtx),
		DisableRPC:      true,
		MCPHandler:      mcpHandler,
		MCPPath:         strings.TrimSpace(cmd.String("mcp-path")),
		MCPStateless:    cmd.Bool("stateless"),
		MCPJSONResponse: jsonResponse,
		MCPAllowedHosts: allowedHosts,
		MCPAuthHandled:  authToken != "",
	})
	if err != nil {
		return err
	}
	return httpSrv.Serve(sigCtx)
}

func parseMCPResponseFormat(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "sse":
		return false, nil
	case "json":
		return true, nil
	default:
		return false, apperrors.New(apperrors.E7005,
			"invalid --response-format "+raw+": expected sse or json")
	}
}

func resolveMCPAuthToken(cmd *urfave.Command) string {
	if tok := strings.TrimSpace(cmd.String("auth-token")); tok != "" {
		return tok
	}
	if tok := strings.TrimSpace(os.Getenv("OMF_MCP_TOKEN")); tok != "" {
		return tok
	}
	return strings.TrimSpace(os.Getenv("OMF_RPC_TOKEN"))
}

func rejectMCPHTTPOnlyFlagsInStdioMode(cmd *urfave.Command) error {
	httpOnlyFlags := []string{
		"mcp-path", "stateless", "response-format", "session-timeout",
		"stream-keepalive", "allowed-hosts", "trusted-origins",
		"insecure-http", "tls-cert", "tls-key", "tls-self-signed", "tls-ca-out",
		"disable-http3", "disable-http2", "disable-http1",
		"auth-token", "max-concurrent", "idle-timeout", "ready-file",
	}
	for _, name := range httpOnlyFlags {
		if cmd.IsSet(name) {
			return apperrors.New(apperrors.E7001,
				"--"+name+" requires --listen to start MCP Streamable HTTP mode (omit it for stdio mode)")
		}
	}
	return nil
}

func rejectMCPIncompatibleFlags(cmd *urfave.Command) error {
	if v2FormatEnabled(cmd) {
		return apperrors.New(apperrors.E7001,
			`--output-format is not supported with mcp serve; MCP uses JSON-RPC 2.0 frames`)
	}
	if whereExpr, ok := stringFlagFromChain(cmd, "where"); ok && whereExpr != "" {
		return apperrors.New(apperrors.E7001,
			`--where is not supported with mcp serve; pass "where" inside MCP tool arguments instead`)
	}
	if outFile, ok := stringFlagFromChain(cmd, "output-file"); ok && outFile != "" {
		return apperrors.New(apperrors.E7001,
			`--output-file is not supported with mcp serve; MCP communicates over stdio or Streamable HTTP`)
	}
	return nil
}

type nopWriteCloser struct {
	io.Writer
}

func (nopWriteCloser) Close() error { return nil }
