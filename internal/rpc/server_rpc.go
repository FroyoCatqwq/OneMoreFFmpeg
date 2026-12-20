package rpc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

func (s *Server) dispatchSingleRaw(ctx context.Context, raw []byte) *jsonrpc.Response {
	msg, err := jsonrpc.DecodeMessage(raw)
	if err != nil {
		return &jsonrpc.Response{
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeParseError,
				Message: "invalid JSON-RPC 2.0 message: " + err.Error(),
			},
		}
	}
	req, ok := msg.(*jsonrpc.Request)
	if !ok {
		return &jsonrpc.Response{
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeInvalidRequest,
				Message: "expected JSON-RPC 2.0 request object",
			},
		}
	}
	if strings.TrimSpace(req.Method) == "" {
		if !req.ID.IsValid() {
			return nil
		}
		return &jsonrpc.Response{
			ID: req.ID,
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeInvalidRequest,
				Message: "method is required",
			},
		}
	}

	if !s.acquireSlot(ctx) {
		if !req.ID.IsValid() {
			return nil
		}
		return &jsonrpc.Response{
			ID: req.ID,
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeInternalError,
				Message: "request cancelled while waiting for concurrency slot",
			},
		}
	}
	defer s.releaseSlot()

	result, rpcErr := s.invokeMethod(ctx, req.Method, req.Params)
	if !req.ID.IsValid() {
		// JSON-RPC 2.0 notification: no response emitted.
		return nil
	}
	if rpcErr != nil {
		return &jsonrpc.Response{ID: req.ID, Error: rpcErr}
	}
	encodedResult, err := json.Marshal(result)
	if err != nil {
		return &jsonrpc.Response{
			ID: req.ID,
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeInternalError,
				Message: "marshal result failed: " + err.Error(),
			},
		}
	}
	return &jsonrpc.Response{
		ID:     req.ID,
		Result: json.RawMessage(encodedResult),
	}
}

func (s *Server) invokeSimpleQuery(ctx context.Context, cmdName string, rawParams json.RawMessage) (any, *jsonrpc.Error) {
	var p SimpleQueryParams
	if err := decodeParams(rawParams, &p); err != nil {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
	}
	if _, fn, ok := s.tryResolveEngineNativeQuery([]string{cmdName}, p.NoCache); ok {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: cmdName,
			Format:  "json",
			Detail:  p.Detail,
			Where:   p.Where,
		}, fn)
	}
	return s.executeCommand(ctx, ExecParams{
		Args:         []string{cmdName},
		OutputFormat: "json",
		Detail:       p.Detail,
		Where:        p.Where,
		NoCache:      p.NoCache,
	})
}

func (s *Server) invokeMethod(ctx context.Context, method string, rawParams json.RawMessage) (any, *jsonrpc.Error) {
	switch method {
	case "omf.ping":
		return s.pingPayload(), nil
	case "omf.methods":
		return map[string]any{
			"protocol": ProtocolVersion,
			"methods":  MethodCatalog(),
		}, nil
	case "omf.exec":
		var p ExecParams
		if err := decodeParams(rawParams, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		return s.executeCommand(ctx, p)
	case "omf.version":
		return s.invokeSimpleQuery(ctx, "version", rawParams)
	case "omf.hardware":
		return s.invokeSimpleQuery(ctx, "hardware", rawParams)
	case "omf.detect":
		return s.invokeSimpleQuery(ctx, "detect", rawParams)
	case "omf.doctor":
		return s.invokeSimpleQuery(ctx, "doctor", rawParams)
	case "omf.capabilities.list":
		return s.invokeCapabilitiesList(ctx, rawParams)
	case "omf.preflight":
		return s.invokePreflight(ctx, rawParams)
	default:
		return nil, &jsonrpc.Error{
			Code:    jsonrpc.CodeMethodNotFound,
			Message: fmt.Sprintf("unknown method %q", method),
		}
	}
}

func (s *Server) invokeCapabilitiesList(ctx context.Context, rawParams json.RawMessage) (any, *jsonrpc.Error) {
	var p CapabilitiesListParams
	if err := decodeParams(rawParams, &p); err != nil {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
	}
	if s.cfg.Engine != nil {
		kind := strings.TrimSpace(p.Kind)
		if kind == "" {
			return s.executeEngineQuery(ctx, engineRenderParams{
				Command: "capabilities",
				Format:  "json",
				Detail:  p.Detail,
				Where:   p.Where,
				Limit:   p.Limit,
				Cursor:  p.Cursor,
			}, func(execCtx context.Context) (any, error) {
				return s.cfg.Engine.CapabilitiesAll(execCtx, engine.CapabilitiesRequest{
					Target:  engine.TargetSpec{Dir: p.Dir, FFmpegPath: p.FFmpeg, RequireUsable: true, CommandLabel: "capabilities"},
					NoCache: p.NoCache,
				})
			})
		}
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "capabilities",
			Format:  "json",
			Detail:  p.Detail,
			Where:   p.Where,
			Limit:   p.Limit,
			Cursor:  p.Cursor,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.CapabilitiesList(execCtx, engine.CapabilitiesListRequest{
				Base: engine.CapabilitiesRequest{
					Target:  engine.TargetSpec{Dir: p.Dir, FFmpegPath: p.FFmpeg, RequireUsable: true, CommandLabel: "capabilities " + kind},
					NoCache: p.NoCache,
				},
				Kind: kind,
			})
		})
	}
	args := []string{"capabilities"}
	if kind := strings.TrimSpace(p.Kind); kind != "" {
		args = append(args, kind)
	}
	if p.Dir != "" {
		args = append(args, "--dir", p.Dir)
	}
	if p.FFmpeg != "" {
		args = append(args, "--ffmpeg", p.FFmpeg)
	}
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: "json", Detail: p.Detail, Where: p.Where, Limit: p.Limit, Cursor: p.Cursor, NoCache: p.NoCache,
	})
}

func (s *Server) invokePreflight(ctx context.Context, rawParams json.RawMessage) (any, *jsonrpc.Error) {
	var p PreflightParams
	if err := decodeParams(rawParams, &p); err != nil {
		return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
	}
	if s.cfg.Engine != nil {
		var codecs []string
		for part := range strings.SplitSeq(p.Codecs, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				codecs = append(codecs, trimmed)
			}
		}
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "preflight",
			Format:  "json",
			Detail:  p.Detail,
			Where:   p.Where,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.Preflight(execCtx, engine.PreflightRequest{
				Target:  engine.TargetSpec{Dir: p.Dir, FFmpegPath: p.FFmpeg, RequireUsable: true, CommandLabel: "preflight"},
				Format:  strings.TrimSpace(p.Format),
				Codecs:  codecs,
				Input:   strings.TrimSpace(p.Input),
				NoCache: p.NoCache,
			})
		})
	}
	args := []string{"preflight"}
	if p.Format != "" {
		args = append(args, "--format", p.Format)
	}
	if p.Codecs != "" {
		args = append(args, "--codecs", p.Codecs)
	}
	if p.Input != "" {
		args = append(args, "--input", p.Input)
	}
	if p.Dir != "" {
		args = append(args, "--dir", p.Dir)
	}
	if p.FFmpeg != "" {
		args = append(args, "--ffmpeg", p.FFmpeg)
	}
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: "json", Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
	})
}

func decodeParams(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid params: %w", err)
	}
	return nil
}

func (s *Server) buildCLIArgs(p ExecParams, defaultFormat string) ([]string, string, *jsonrpc.Error) {
	if len(p.Args) == 0 {
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "args must not be empty"}
	}
	first := strings.TrimSpace(p.Args[0])
	if first == "" {
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "args[0] must not be empty"}
	}
	// Block recursive daemon/client invocations inside the RPC server.
	if first == "serve" || first == "client" {
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: fmt.Sprintf("command %q cannot be invoked recursively over RPC", first)}
	}
	// Block --output file writes via RPC to avoid arbitrary server-side file writes.
	if slices.ContainsFunc(p.Args, func(a string) bool {
		return a == "--output" || strings.HasPrefix(a, "--output=")
	}) {
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "--output file writes are not permitted over RPC"}
	}

	format := strings.TrimSpace(p.OutputFormat)
	if format == "" {
		format = defaultFormat
	}
	switch format {
	case "json", "ndjson", "text":
	default:
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: fmt.Sprintf("unsupported RPC output_format %q (use json, ndjson, or text)", format)}
	}

	hasFlag := func(name string) bool {
		return slices.ContainsFunc(p.Args, func(a string) bool {
			return a == name || strings.HasPrefix(a, name+"=")
		})
	}
	// Global v2 flags must precede the subcommand for urfave/cli/v3 root flag parsing.
	args := []string{"one-more-ffmpeg"}
	if !hasFlag("--output-format") && format != "text" {
		args = append(args, "--output-format", format)
	}
	if p.Detail != "" && !hasFlag("--detail") {
		args = append(args, "--detail", p.Detail)
	}
	if p.Where != "" && !hasFlag("--where") {
		args = append(args, "--where", p.Where)
	}
	if p.Limit > 0 && !hasFlag("--limit") {
		args = append(args, "--limit", fmt.Sprintf("%d", p.Limit))
	}
	if p.Cursor != "" && !hasFlag("--cursor") {
		args = append(args, "--cursor", p.Cursor)
	}
	if p.NoCache && !hasFlag("--no-cache") {
		args = append(args, "--no-cache")
	}
	args = append(args, p.Args...)
	return args, format, nil
}

func (s *Server) executeCommand(ctx context.Context, p ExecParams) (*ExecResult, *jsonrpc.Error) {
	cliArgs, format, rpcErr := s.buildCLIArgs(p, "json")
	if rpcErr != nil {
		return nil, rpcErr
	}
	if res, handled, engErr := s.tryExecuteEngineExec(ctx, p); handled {
		return res, engErr
	}
	if s.cfg.Executor == nil {
		return nil, &jsonrpc.Error{
			Code:    jsonrpc.CodeInvalidParams,
			Message: fmt.Sprintf("command %q requires a CLI executor; use a typed RPC method or configure ServerConfig.Executor", p.Args[0]),
		}
	}
	execCtx, cancel := context.WithTimeout(ctx, s.effectiveTimeout(p.TimeoutMS))
	defer cancel()

	var stdout, stderr bytes.Buffer
	start := time.Now()
	exitCode := s.cfg.Executor(execCtx, cliArgs, &stdout, &stderr)
	durMS := time.Since(start).Milliseconds()

	stderrText := stderr.String()
	if len(stderrText) > maxCapturedStderrBytes {
		stderrText = stderrText[:maxCapturedStderrBytes] + "\n...(truncated)"
	}

	res := &ExecResult{
		ExitCode:   exitCode,
		Format:     format,
		Stderr:     stderrText,
		DurationMS: durMS,
	}

	rawOut := bytes.TrimSpace(stdout.Bytes())
	switch format {
	case "json":
		if len(rawOut) > 0 && json.Valid(rawOut) {
			res.Payload = json.RawMessage(bytes.Clone(rawOut))
		} else {
			res.Text = string(rawOut)
		}
	case "ndjson":
		sc := bufio.NewScanner(bytes.NewReader(rawOut))
		sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) > 0 && json.Valid(line) {
				res.Frames = append(res.Frames, json.RawMessage(bytes.Clone(line)))
			}
		}
	default:
		res.Text = stdout.String()
	}
	return res, nil
}
