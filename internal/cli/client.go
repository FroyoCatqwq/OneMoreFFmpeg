package cli

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/fxamacker/cbor/v2"
	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
)

const maxClientParamsBytes = 32 * 1024 * 1024 // 32 MiB

func clientCommand() *urfave.Command {
	commonFlags := []urfave.Flag{
		&urfave.StringFlag{
			Name:  "endpoint",
			Value: "local",
			Usage: "server endpoint: local, unix:///path, pipe://name, https://host:port, h3://host:port, quic://host:port, h2c://host:port, or http://host:port (env: OMF_RPC_ENDPOINT)",
		},
		&urfave.StringFlag{
			Name:  "timeout",
			Value: "30s",
			Usage: "client request timeout (Go duration, e.g. 10s, 1m)",
		},
		&urfave.StringFlag{
			Name:  "rpc-codec",
			Value: "json",
			Usage: "Connect-RPC v2 wire codec: json (default), cbor, or ndjson",
		},
		&urfave.StringFlag{
			Name:  "tls-ca",
			Usage: "path to PEM CA certificate file to trust for https:// server",
		},
		&urfave.BoolFlag{
			Name:  "tls-insecure-skip-verify",
			Usage: "skip TLS certificate verification (development self-signed testing only)",
		},
		&urfave.BoolFlag{
			Name:  "disable-http3",
			Usage: "disable HTTP/3 (QUIC) and connect over TCP HTTP/2",
		},
		&urfave.BoolFlag{
			Name:  "disable-http2",
			Usage: "[DEPRECATED] disable HTTP/2 / h2c (forces deprecated HTTP/1.1 fallback; will be removed in a future release)",
		},
		&urfave.BoolFlag{
			Name:  "disable-http1",
			Usage: "disable deprecated HTTP/1.1 fallback (strictly require HTTP/3, HTTP/2, or h2c)",
		},
	}

	return &urfave.Command{
		Name:  "client",
		Usage: "[EXPERIMENTAL] Call a running OneMoreFFmpeg Connect-RPC v2 server over local IPC (h2c), h2c/HTTP, or TLS 1.3 QUIC/HTTP/3 -> HTTP/2",
		Flags: commonFlags,
		Commands: []*urfave.Command{
			clientPingCommand(),
			clientMethodsCommand(),
			clientCallCommand(),
			clientExecCommand(),
		},
	}
}

func clientPingCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "ping",
		Usage: "Check server health, negotiated protocol, and metadata via /omf.v2.Service/Ping",
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectLocalOnlyRPCFlags(cmd); err != nil {
				return err
			}
			c, err := newRPCClientFromCmd(cmd)
			if err != nil {
				return err
			}
			defer c.Close()
			res, err := c.Ping(ctx)
			if err != nil {
				return err
			}
			if res.HTTPProtocol == "" {
				res.HTTPProtocol = c.NegotiatedProtocol()
			}
			warnIfDeprecatedHTTP11(ctx, c)
			if _, wantV2 := wantsV2OutputFormat(cmd.Root().Args().Slice()); wantV2 || cmd.Root().String("output-format") != "" {
				return emitRawJSON(cmd, res)
			}
			_, err = fmt.Fprintf(cmd.Writer, "status: %s\nendpoint: %s\ntransport: %s\nprotocol: %s\nhttp: %s\nversion: %s\n",
				res.Status, res.Endpoint, res.Transport, res.Protocol, res.HTTPProtocol, res.Version)
			return err
		},
	}
}

func clientMethodsCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "methods",
		Usage: "List Connect-RPC v2 procedures exported by the server",
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectLocalOnlyRPCFlags(cmd); err != nil {
				return err
			}
			c, err := newRPCClientFromCmd(cmd)
			if err != nil {
				return err
			}
			defer c.Close()
			methods, err := c.Methods(ctx)
			if err != nil {
				return err
			}
			if cmd.Root().String("output-format") != "" {
				return emitRawJSON(cmd, map[string]any{
					"protocol": rpc.ProtocolVersion,
					"methods":  methods,
				})
			}
			for _, m := range methods {
				ro := "rw"
				if m.ReadOnly {
					ro = "ro"
				}
				if _, err := fmt.Fprintf(cmd.Writer, "%-24s [%s] %-34s %s\n", m.Name, ro, m.Procedure, m.Description); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func clientCallCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "call",
		Usage:     "Invoke any unary Connect-RPC v2 procedure by name, alias, or full path",
		ArgsUsage: "<procedure>",
		Flags: []urfave.Flag{
			&urfave.StringFlag{
				Name:  "params",
				Usage: "JSON object passed as request payload, or '-' to read JSON from stdin (on PowerShell prefer --params-file or stdin)",
			},
			&urfave.StringFlag{
				Name:  "params-file",
				Usage: "read JSON object request payload from a UTF-8 file (recommended on PowerShell to avoid quote stripping)",
			},
		},
		ShellComplete: completeClientCallArgs,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectLocalOnlyRPCFlags(cmd); err != nil {
				return err
			}
			if cmd.NArg() != 1 {
				return apperrors.New(apperrors.E7001, "client call requires exactly one <procedure> argument")
			}
			method := strings.TrimSpace(cmd.Args().First())
			params, err := loadClientCallParams(ctx, cmd)
			if err != nil {
				return err
			}
			c, err := newRPCClientFromCmd(cmd)
			if err != nil {
				return err
			}
			defer c.Close()
			rawRes, err := c.CallRaw(ctx, method, params)
			if err != nil {
				return err
			}
			warnIfDeprecatedHTTP11(ctx, c)
			return writeClientJSONOrCBOR(cmd, rawRes)
		},
	}
}

func completeClientCallArgs(ctx context.Context, cmd *urfave.Command) {
	state, _ := completionStateFrom(ctx)
	_, last := completionLastArgsCtx(ctx, cmd)
	if strings.HasPrefix(last, "-") {
		printCommandFlagsCompletion(cmd, last, state.usedFlags)
		return
	}
	if cmd.NArg() == 0 {
		methods := rpc.MethodCatalog()
		items := make([][2]string, 0, len(methods))
		for _, m := range methods {
			if m.Streaming {
				continue
			}
			items = append(items, [2]string{m.Procedure, m.Description})
		}
		printCompletionItems(cmd, last, items)
		return
	}
	printCommandFlagsCompletion(cmd, "", state.usedFlags)
}

func loadClientCallParams(ctx context.Context, cmd *urfave.Command) (any, error) {
	rawInline := strings.TrimSpace(cmd.String("params"))
	paramsFile := strings.TrimSpace(cmd.String("params-file"))
	if rawInline != "" && paramsFile != "" {
		return nil, apperrors.New(apperrors.E7001, "specify at most one of --params or --params-file")
	}
	var payload []byte
	switch {
	case paramsFile != "":
		info, err := os.Stat(paramsFile)
		if err != nil {
			return nil, apperrors.New(apperrors.E7005, "failed to read --params-file").WithCause(err.Error())
		}
		if info.IsDir() {
			return nil, apperrors.New(apperrors.E7005, "--params-file must point to a JSON file, not a directory")
		}
		if info.Size() > maxClientParamsBytes {
			return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("--params-file exceeds %d bytes", maxClientParamsBytes))
		}
		// #nosec G304 -- reads user-specified --params-file JSON payload for RPC call
		b, err := os.ReadFile(paramsFile)
		if err != nil {
			return nil, apperrors.New(apperrors.E7005, "failed to read --params-file").WithCause(err.Error())
		}
		payload = b
	case rawInline == "-":
		b, err := io.ReadAll(io.LimitReader(stdinFrom(ctx), maxClientParamsBytes+1))
		if err != nil {
			return nil, apperrors.New(apperrors.E7005, "failed to read --params from stdin").WithCause(err.Error())
		}
		if len(b) > maxClientParamsBytes {
			return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("stdin --params exceeds %d bytes", maxClientParamsBytes))
		}
		payload = b
	case rawInline != "":
		payload = []byte(rawInline)
	default:
		return nil, nil
	}

	// Strip optional UTF-8 BOM (common when files are written by Windows PowerShell 5.1).
	payload = bytes.TrimSpace(bytes.TrimPrefix(payload, []byte{0xEF, 0xBB, 0xBF}))
	if len(payload) == 0 {
		return nil, nil
	}
	if !jsontext.Value(payload).IsValid() {
		return nil, apperrors.New(apperrors.E7005, "--params must be valid JSON").
			WithDetails(map[string]any{
				"hint": "on PowerShell, native quoting strips double quotes; pass --params-file payload.json, pipe JSON to --params -, or test with Postman/resterm",
			})
	}
	return jsontext.Value(payload), nil
}

func clientExecCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "exec",
		Usage:     "Execute a OneMoreFFmpeg command on the server (pass args after --)",
		ArgsUsage: "-- <command> [args...]",
		Flags: []urfave.Flag{
			&urfave.BoolFlag{
				Name:  "stream",
				Usage: "server-stream live NDJSON frames over /omf.v2.Service/ExecStream",
			},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectLocalOnlyRPCFlags(cmd); err != nil {
				return err
			}
			remoteArgs := cmd.Args().Slice()
			if len(remoteArgs) == 0 {
				return apperrors.New(apperrors.E7001, "client exec requires remote command arguments (e.g. client exec -- version)")
			}
			c, err := newRPCClientFromCmd(cmd)
			if err != nil {
				return err
			}
			defer c.Close()

			rootFmt := strings.ToLower(strings.TrimSpace(cmd.Root().String("output-format")))
			rpcFmt := rootFmt
			switch rpcFmt {
			case "cbor":
				rpcFmt = "json"
			case "cbor-seq":
				rpcFmt = "ndjson"
			}
			p := rpc.ExecParams{
				Args:         remoteArgs,
				OutputFormat: rpcFmt,
				Detail:       strings.TrimSpace(cmd.Root().String("detail")),
				Limit:        cmd.Root().Int("limit"),
				Cursor:       strings.TrimSpace(cmd.Root().String("cursor")),
				NoCache:      cmd.Root().Bool("no-cache"),
			}
			if cmd.Bool("stream") || rootFmt == "ndjson" || rootFmt == "cbor-seq" {
				if rootFmt == "cbor-seq" && output.IsTerminalOutput(cmd.Writer) {
					return apperrors.New(apperrors.E1001, "refusing to write binary cbor-seq directly to an interactive terminal; pipe stdout to a consumer")
				}
				return c.ExecStream(ctx, p, func(line []byte) error {
					if rootFmt == "cbor-seq" {
						return writeClientCBORItem(cmd.Writer, line)
					}
					_, werr := fmt.Fprintf(cmd.Writer, "%s\n", string(line))
					return werr
				})
			}
			if p.OutputFormat == "" {
				p.OutputFormat = "json"
			}
			res, err := c.Exec(ctx, p)
			if err != nil {
				return err
			}
			if len(res.Payload) > 0 {
				if werr := writeClientJSONOrCBOR(cmd, res.Payload); werr != nil {
					return werr
				}
			} else if len(res.Frames) > 0 {
				for _, f := range res.Frames {
					if rootFmt == "cbor-seq" {
						if werr := writeClientCBORItem(cmd.Writer, f); werr != nil {
							return werr
						}
						continue
					}
					if _, werr := fmt.Fprintf(cmd.Writer, "%s\n", string(f)); werr != nil {
						return werr
					}
				}
			} else if res.Text != "" {
				if _, werr := fmt.Fprint(cmd.Writer, res.Text); werr != nil {
					return werr
				}
			}
			warnIfDeprecatedHTTP11(ctx, c)
			if res.ExitCode != 0 {
				return apperrors.New(apperrors.E1001, fmt.Sprintf("remote command exited with code %d", res.ExitCode))
			}
			return nil
		},
	}
}

func newRPCClientFromCmd(cmd *urfave.Command) (*rpc.Client, error) {
	endpoint := strings.TrimSpace(cmd.String("endpoint"))
	if !cmd.IsSet("endpoint") {
		if envEP := strings.TrimSpace(os.Getenv("OMF_RPC_ENDPOINT")); envEP != "" {
			endpoint = envEP
		}
	}
	timeout, err := parseOptionalDuration(cmd.String("timeout"), 30*time.Second)
	if err != nil {
		return nil, apperrors.New(apperrors.E7005, "invalid --timeout: "+err.Error())
	}
	return rpc.NewClient(rpc.ClientConfig{
		Endpoint:           endpoint,
		Timeout:            timeout,
		Codec:              strings.TrimSpace(cmd.String("rpc-codec")),
		CAFile:             strings.TrimSpace(cmd.String("tls-ca")),
		InsecureSkipVerify: cmd.Bool("tls-insecure-skip-verify"),
		DisableHTTP3:       cmd.Bool("disable-http3"),
		DisableHTTP2:       cmd.Bool("disable-http2"),
		DisableHTTP1:       cmd.Bool("disable-http1"),
	})
}

func warnIfDeprecatedHTTP11(ctx context.Context, c *rpc.Client) {
	if c == nil || c.NegotiatedProtocol() != "http/1.1" {
		return
	}
	_, _ = fmt.Fprintln(stderrFrom(ctx),
		"DEPRECATION WARNING [OMF-W1009]: negotiated deprecated HTTP/1.1 RPC transport (will be removed in a future release); migrate server/client to HTTP/3 (QUIC), HTTP/2, or h2c")
}

func writeClientJSONOrCBOR(cmd *urfave.Command, rawJSON []byte) error {
	rootFmt := strings.ToLower(strings.TrimSpace(cmd.Root().String("output-format")))
	if rootFmt == "cbor" || rootFmt == "cbor-seq" {
		if output.IsTerminalOutput(cmd.Writer) {
			return apperrors.New(apperrors.E1001, fmt.Sprintf("refusing to write binary %s directly to an interactive terminal; pipe stdout to a consumer", rootFmt))
		}
		return writeClientCBORItem(cmd.Writer, rawJSON)
	}
	_, err := fmt.Fprintf(cmd.Writer, "%s\n", string(rawJSON))
	return err
}

func writeClientCBORItem(w io.Writer, rawJSON []byte) error {
	var v any
	if err := json.Unmarshal(rawJSON, &v); err != nil {
		return apperrors.New(apperrors.E9002, "failed to decode RPC JSON payload for CBOR output").WithCause(err.Error())
	}
	em, err := cbor.CoreDetEncOptions().EncMode()
	if err != nil {
		return err
	}
	encoded, err := em.Marshal(v)
	if err != nil {
		return apperrors.New(apperrors.E9002, "failed to encode RPC payload as CBOR").WithCause(err.Error())
	}
	_, err = w.Write(encoded)
	return err
}

func rejectLocalOnlyRPCFlags(cmd *urfave.Command) error {
	if whereExpr, ok := stringFlagFromChain(cmd, "where"); ok && whereExpr != "" {
		return apperrors.New(apperrors.E7001,
			`--where is local-only and cannot be used with serve/client; pass "where" in the RPC request payload instead`)
	}
	if outFile, ok := stringFlagFromChain(cmd, "output-file"); ok && outFile != "" {
		return apperrors.New(apperrors.E7001,
			`--output-file is local-only and not supported with serve/client; redirect stdout instead`)
	}
	return nil
}

func emitRawJSON(cmd *urfave.Command, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeClientJSONOrCBOR(cmd, raw)
}
