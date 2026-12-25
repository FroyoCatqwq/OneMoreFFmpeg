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

	"github.com/fxamacker/cbor/v2"
	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
)

const maxClientParamsBytes = 32 * 1024 * 1024 // 32 MiB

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

func warnIfDeprecatedPrefix(ctx context.Context, c *rpc.Client) {
	if c == nil {
		return
	}
	if notice := c.Endpoint().DeprecationNotice(); notice != "" {
		_, _ = fmt.Fprintln(stderrFrom(ctx), notice)
	}
}

func warnIfDeprecatedHTTP11(ctx context.Context, c *rpc.Client) {
	if c == nil {
		return
	}
	if c.NegotiatedProtocol() != "http/1.1" && c.LastDeprecationWarning() == "" {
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
