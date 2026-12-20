package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

type engineRenderParams struct {
	Command   string
	Format    string
	Detail    string
	Where     string
	Limit     int
	Cursor    string
	TimeoutMS int
}

func (s *Server) executeEngineQuery(
	ctx context.Context,
	rp engineRenderParams,
	fn func(context.Context) (any, error),
) (*ExecResult, *jsonrpc.Error) {
	format := strings.TrimSpace(rp.Format)
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "ndjson" {
		return nil, &jsonrpc.Error{
			Code:    jsonrpc.CodeInvalidParams,
			Message: "engine-backed RPC requires output_format json or ndjson",
		}
	}

	execCtx, cancel := context.WithTimeout(ctx, s.effectiveTimeout(rp.TimeoutMS))
	defer cancel()

	start := time.Now()
	data, err := fn(execCtx)
	durMS := time.Since(start).Milliseconds()
	if err != nil {
		return engineErrorExecResult(rp.Command, format, err, durMS), nil
	}

	renderOpts := contractv2.RenderOptions{
		Command:   rp.Command,
		Data:      data,
		Detail:    rp.Detail,
		DetailSet: strings.TrimSpace(rp.Detail) != "",
		Where:     rp.Where,
		Limit:     rp.Limit,
		Cursor:    rp.Cursor,
	}

	if format == "ndjson" {
		renderOpts.Format = contractv2.FormatNDJSON
		framesSeq, rerr := contractv2.RenderStreamFrames(renderOpts)
		if rerr != nil {
			wrapped := wrapEngineRenderErr(rerr, contractv2.WhereCommandKey(rp.Command, data))
			return engineErrorExecResult(rp.Command, format, wrapped, durMS), nil
		}
		var frames []json.RawMessage
		for frame, ferr := range framesSeq {
			if ferr != nil {
				return engineErrorExecResult(rp.Command, format, ferr, durMS), nil
			}
			raw, merr := json.Marshal(frame)
			if merr == nil {
				frames = append(frames, json.RawMessage(raw))
			}
		}
		return &ExecResult{
			ExitCode:   0,
			Format:     "ndjson",
			Frames:     frames,
			DurationMS: durMS,
		}, nil
	}

	renderOpts.Format = contractv2.FormatJSON
	raw, rerr := contractv2.RenderSingleBytes(renderOpts)
	if rerr != nil {
		wrapped := wrapEngineRenderErr(rerr, contractv2.WhereCommandKey(rp.Command, data))
		return engineErrorExecResult(rp.Command, format, wrapped, durMS), nil
	}
	return &ExecResult{
		ExitCode:   0,
		Format:     "json",
		Payload:    json.RawMessage(bytes.TrimSpace(raw)),
		DurationMS: durMS,
	}, nil
}

func (s *Server) tryResolveEngineNativeQuery(args []string, noCache bool) (string, func(context.Context) (any, error), bool) {
	if s.cfg.Engine == nil || len(args) != 1 {
		return "", nil, false
	}
	switch strings.TrimSpace(args[0]) {
	case "version":
		return "version", func(ctx context.Context) (any, error) {
			return s.cfg.Engine.Version(ctx)
		}, true
	case "hardware":
		return "hardware", func(ctx context.Context) (any, error) {
			return s.cfg.Engine.Hardware(ctx, engine.HardwareRequest{})
		}, true
	case "detect":
		return "detect", func(ctx context.Context) (any, error) {
			return s.cfg.Engine.Detect(ctx, engine.DetectRequest{})
		}, true
	case "doctor":
		return "doctor", func(ctx context.Context) (any, error) {
			return s.cfg.Engine.Doctor(ctx, engine.DoctorRequest{})
		}, true
	default:
		_ = noCache
		return "", nil, false
	}
}

func (s *Server) tryExecuteEngineExec(ctx context.Context, p ExecParams) (*ExecResult, bool, *jsonrpc.Error) {
	format := strings.TrimSpace(p.OutputFormat)
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "ndjson" {
		return nil, false, nil
	}
	cmdName, fn, ok := s.tryResolveEngineNativeQuery(p.Args, p.NoCache)
	if !ok {
		return nil, false, nil
	}
	res, rpcErr := s.executeEngineQuery(ctx, engineRenderParams{
		Command:   cmdName,
		Format:    format,
		Detail:    p.Detail,
		Where:     p.Where,
		Limit:     p.Limit,
		Cursor:    p.Cursor,
		TimeoutMS: p.TimeoutMS,
	}, fn)
	return res, true, rpcErr
}

func (s *Server) tryStreamEngineExec(ctx context.Context, w io.Writer, p ExecParams) bool {
	cmdName, fn, ok := s.tryResolveEngineNativeQuery(p.Args, p.NoCache)
	if !ok {
		return false
	}
	data, err := fn(ctx)
	if err != nil {
		writeEngineStreamErrorFrame(w, cmdName, err)
		return true
	}
	frames, rerr := contractv2.RenderStreamFrames(contractv2.RenderOptions{
		Command:   cmdName,
		Data:      data,
		Format:    contractv2.FormatNDJSON,
		Detail:    p.Detail,
		DetailSet: strings.TrimSpace(p.Detail) != "",
		Where:     p.Where,
		Limit:     p.Limit,
		Cursor:    p.Cursor,
	})
	if rerr != nil {
		wrapped := wrapEngineRenderErr(rerr, contractv2.WhereCommandKey(cmdName, data))
		writeEngineStreamErrorFrame(w, cmdName, wrapped)
		return true
	}
	_ = contractv2.EncodeStream(w, contractv2.FormatNDJSON, frames)
	return true
}

func wrapEngineRenderErr(err error, whereKey string) error {
	if _, ok := errors.AsType[*contractv2.WhereError](err); ok {
		return apperrors.New(apperrors.E1001, contractv2.CompactWhereErrorMessage(err.Error())).
			WithCause(contractv2.WhereErrorCause(err, whereKey))
	}
	return apperrors.New(apperrors.E1001, contractv2.CompactWhereErrorMessage(err.Error()))
}

func normalizeEngineError(err error) *apperrors.Error {
	if ambig, ok := errors.AsType[*engine.AmbiguousInstallationsError](err); ok {
		return apperrors.New(apperrors.E7001, ambig.Error()).WithDetails(map[string]any{
			"count":         len(ambig.Candidates),
			"installations": engine.ToInstallationChoices(ambig.Candidates),
			"hint":          "specify --installation-id <id>, --dir <path>, or --ffmpeg <exe>",
		})
	}
	return apperrors.From(err)
}

func engineErrorExecResult(command, format string, err error, durMS int64) *ExecResult {
	typed := normalizeEngineError(err)
	exitCode := apperrors.ExitCode(typed)
	if format == "ndjson" {
		frame := contractv2.StreamFrame{
			Type:     contractv2.FrameError,
			Seq:      1,
			Schema:   contractv2.SchemaError,
			Command:  command,
			ExitCode: new(exitCode),
			Error: &contractv2.ErrorPayload{
				Code:    string(typed.Code),
				Message: typed.Message,
				Details: typed.Details,
				Cause:   typed.Cause,
			},
		}
		raw, _ := json.Marshal(frame)
		return &ExecResult{
			ExitCode:   exitCode,
			Format:     "ndjson",
			Frames:     []json.RawMessage{json.RawMessage(raw)},
			Stderr:     typed.Error(),
			DurationMS: durMS,
		}
	}
	env := contractv2.NewError(command, string(typed.Code), typed.Message, typed.Details, typed.Cause)
	raw, _ := contractv2.Encode(contractv2.FormatJSON, env)
	return &ExecResult{
		ExitCode:   exitCode,
		Format:     "json",
		Payload:    json.RawMessage(bytes.TrimSpace(raw)),
		Stderr:     typed.Error(),
		DurationMS: durMS,
	}
}

func writeEngineStreamErrorFrame(w io.Writer, command string, err error) {
	typed := normalizeEngineError(err)
	exitCode := apperrors.ExitCode(typed)
	frames := func(yield func(contractv2.StreamFrame, error) bool) {
		yield(contractv2.StreamFrame{
			Type:     contractv2.FrameError,
			Seq:      1,
			Schema:   contractv2.SchemaError,
			Command:  command,
			ExitCode: new(exitCode),
			Error: &contractv2.ErrorPayload{
				Code:    string(typed.Code),
				Message: typed.Message,
				Details: typed.Details,
				Cause:   typed.Cause,
			},
		}, nil)
	}
	_ = contractv2.EncodeStream(w, contractv2.FormatNDJSON, frames)
}
