package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	urfave "github.com/urfave/cli/v3"
)

func clientCommand() *urfave.Command {
	commonFlags := []urfave.Flag{
		&urfave.StringFlag{
			Name:  "endpoint",
			Value: "local",
			Usage: "server endpoint: local, unix:///path, pipe://name, https://host:port, or http://host:port (env: OMF_RPC_ENDPOINT)",
		},
		&urfave.StringFlag{
			Name:  "timeout",
			Value: "30s",
			Usage: "client request timeout (Go duration, e.g. 10s, 1m)",
		},
		&urfave.StringFlag{
			Name:  "codec",
			Value: "json",
			Usage: "Connect-RPC v2 wire codec: json (default) or cbor",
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
			Usage: "disable HTTP/3 (QUIC) and connect over TCP HTTP/2 -> HTTP/1.1",
		},
		&urfave.BoolFlag{
			Name:  "disable-http2",
			Usage: "disable HTTP/2 (connect over HTTP/1.1 only when HTTP/3 is unavailable)",
		},
	}

	return &urfave.Command{
		Name:  "client",
		Usage: "[EXPERIMENTAL] Call a running OneMoreFFmpeg Connect-RPC v2 server over local IPC, HTTP, or HTTPS (H3->H2->H1.1)",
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
				Usage: "JSON object passed as request payload",
			},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if cmd.NArg() != 1 {
				return apperrors.New(apperrors.E7001, "client call requires exactly one <procedure> argument")
			}
			method := strings.TrimSpace(cmd.Args().First())
			var params any
			if raw := strings.TrimSpace(cmd.String("params")); raw != "" {
				if !json.Valid([]byte(raw)) {
					return apperrors.New(apperrors.E7005, "--params must be valid JSON")
				}
				params = json.RawMessage(raw)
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
			_, err = fmt.Fprintf(cmd.Writer, "%s\n", string(rawRes))
			return err
		},
	}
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
			remoteArgs := cmd.Args().Slice()
			if len(remoteArgs) == 0 {
				return apperrors.New(apperrors.E7001, "client exec requires remote command arguments (e.g. client exec -- version)")
			}
			c, err := newRPCClientFromCmd(cmd)
			if err != nil {
				return err
			}
			defer c.Close()

			rootFmt := strings.TrimSpace(cmd.Root().String("output-format"))
			p := rpc.ExecParams{
				Args:         remoteArgs,
				OutputFormat: rootFmt,
				Detail:       strings.TrimSpace(cmd.Root().String("detail")),
				Where:        strings.TrimSpace(cmd.Root().String("where")),
				Limit:        cmd.Root().Int("limit"),
				Cursor:       strings.TrimSpace(cmd.Root().String("cursor")),
				NoCache:      cmd.Root().Bool("no-cache"),
			}
			if cmd.Bool("stream") || rootFmt == "ndjson" {
				return c.ExecStream(ctx, p, func(line []byte) error {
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
				if _, werr := fmt.Fprintf(cmd.Writer, "%s\n", string(res.Payload)); werr != nil {
					return werr
				}
			} else if len(res.Frames) > 0 {
				for _, f := range res.Frames {
					if _, werr := fmt.Fprintf(cmd.Writer, "%s\n", string(f)); werr != nil {
						return werr
					}
				}
			} else if res.Text != "" {
				if _, werr := fmt.Fprint(cmd.Writer, res.Text); werr != nil {
					return werr
				}
			}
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
		Codec:              strings.TrimSpace(cmd.String("codec")),
		CAFile:             strings.TrimSpace(cmd.String("tls-ca")),
		InsecureSkipVerify: cmd.Bool("tls-insecure-skip-verify"),
		DisableHTTP3:       cmd.Bool("disable-http3"),
		DisableHTTP2:       cmd.Bool("disable-http2"),
	})
}

func emitRawJSON(cmd *urfave.Command, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.Writer, "%s\n", string(raw))
	return err
}
