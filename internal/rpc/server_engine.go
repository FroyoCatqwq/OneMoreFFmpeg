package rpc

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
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
) (*ExecResult, error) {
	format := strings.TrimSpace(rp.Format)
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "ndjson" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "engine-backed RPC requires output_format json or ndjson")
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
		var frames []RawPayload
		for frame, ferr := range framesSeq {
			if ferr != nil {
				return engineErrorExecResult(rp.Command, format, ferr, durMS), nil
			}
			raw, merr := json.Marshal(frame)
			if merr != nil {
				return engineErrorExecResult(rp.Command, format, merr, durMS), nil
			}
			frames = append(frames, RawPayload(raw))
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
		Payload:    RawPayload(bytes.TrimSpace(raw)),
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
			return s.cfg.Engine.Detect(ctx, engine.DetectRequest{
				Options: appdetect.Options{NoCache: noCache},
			})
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

func (s *Server) tryExecuteEngineExec(ctx context.Context, p ExecParams) (*ExecResult, bool, error) {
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
	res, err := s.executeEngineQuery(ctx, engineRenderParams{
		Command:   cmdName,
		Format:    format,
		Detail:    p.Detail,
		Where:     p.Where,
		Limit:     p.Limit,
		Cursor:    p.Cursor,
		TimeoutMS: p.TimeoutMS,
	}, fn)
	return res, true, err
}

func (s *Server) streamCommand(ctx context.Context, p ExecParams, send func([]byte) error) error {
	p.OutputFormat = "ndjson"
	cliArgs, _, err := s.buildCLIArgs(ctx, p, "ndjson")
	if err != nil {
		return err
	}
	execCtx, cancel := context.WithTimeout(ctx, s.effectiveTimeout(p.TimeoutMS))
	defer cancel()

	if cmdName, fn, ok := s.tryResolveEngineNativeQuery(p.Args, p.NoCache); ok {
		data, qerr := fn(execCtx)
		if qerr != nil {
			return sendEngineErrorFrame(send, cmdName, qerr)
		}
		return sendRenderedFrames(send, contractv2.RenderOptions{
			Command:   cmdName,
			Data:      data,
			Format:    contractv2.FormatNDJSON,
			Detail:    p.Detail,
			DetailSet: strings.TrimSpace(p.Detail) != "",
			Where:     p.Where,
			Limit:     p.Limit,
			Cursor:    p.Cursor,
		})
	}

	if s.cfg.Executor == nil {
		return connect.NewError(connect.CodeInvalidArgument, "streaming arbitrary CLI commands requires ServerConfig.Executor")
	}

	lw := &lineStreamWriter{send: send}
	var stderr bytes.Buffer
	exitCode := s.cfg.Executor(execCtx, cliArgs, lw, &stderr)
	if ferr := lw.Flush(); ferr != nil {
		return ferr
	}
	if exitCode != 0 && lw.emitted == 0 {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = "remote command exited non-zero without emitting stream frames"
		}
		return sendEngineErrorFrame(send, p.Args[0], apperrors.New(apperrors.E1007, msg))
	}
	return nil
}

func (s *Server) streamPreflight(ctx context.Context, p PreflightParams, send func([]byte) error) error {
	if err := validatePreflightParams(p); err != nil {
		return err
	}
	if s.cfg.Engine == nil {
		return s.streamCommand(ctx, ExecParams{
			Args:    s.preflightCLIArgs(ctx, p),
			Detail:  p.Detail,
			Where:   p.Where,
			Limit:   p.Limit,
			Cursor:  p.Cursor,
			NoCache: p.NoCache,
		}, send)
	}
	execCtx, cancel := context.WithTimeout(ctx, s.effectiveTimeout(0))
	defer cancel()

	data, err := s.cfg.Engine.Preflight(execCtx, s.preflightRequestFromParams(execCtx, p))
	if err != nil {
		return sendEngineErrorFrame(send, "preflight", err)
	}
	return sendRenderedFrames(send, contractv2.RenderOptions{
		Command:   "preflight",
		Data:      data,
		Format:    contractv2.FormatNDJSON,
		Detail:    p.Detail,
		DetailSet: strings.TrimSpace(p.Detail) != "",
		Where:     p.Where,
		Limit:     p.Limit,
		Cursor:    p.Cursor,
	})
}

func sendRenderedFrames(send func([]byte) error, opts contractv2.RenderOptions) error {
	frames, err := contractv2.RenderStreamFrames(opts)
	if err != nil {
		wrapped := wrapEngineRenderErr(err, contractv2.WhereCommandKey(opts.Command, opts.Data))
		return sendEngineErrorFrame(send, opts.Command, wrapped)
	}
	for frame, ferr := range frames {
		if ferr != nil {
			return sendEngineErrorFrame(send, opts.Command, ferr)
		}
		raw, merr := json.Marshal(frame)
		if merr != nil {
			return merr
		}
		if serr := send(raw); serr != nil {
			return serr
		}
	}
	return nil
}

type lineStreamWriter struct {
	send    func([]byte) error
	buf     bytes.Buffer
	emitted int
	err     error
}

func (w *lineStreamWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	_, _ = w.buf.Write(p)
	for {
		data := w.buf.Bytes()
		idx := bytes.IndexByte(data, '\n')
		if idx < 0 {
			break
		}
		line := bytes.TrimSpace(data[:idx])
		w.buf.Next(idx + 1)
		if len(line) == 0 {
			continue
		}
		if err := w.send(line); err != nil {
			w.err = err
			return 0, err
		}
		w.emitted++
	}
	return len(p), nil
}

func (w *lineStreamWriter) Flush() error {
	if w.err != nil {
		return w.err
	}
	rem := bytes.TrimSpace(w.buf.Bytes())
	w.buf.Reset()
	if len(rem) == 0 {
		return nil
	}
	if err := w.send(rem); err != nil {
		return err
	}
	w.emitted++
	return nil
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
		frame := errorStreamFrame(command, typed, exitCode)
		raw, _ := json.Marshal(frame)
		return &ExecResult{
			ExitCode:   exitCode,
			Format:     "ndjson",
			Frames:     []RawPayload{RawPayload(raw)},
			Stderr:     typed.Error(),
			DurationMS: durMS,
		}
	}
	env := contractv2.NewError(command, string(typed.Code), typed.Message, typed.Details, typed.Cause)
	raw, _ := contractv2.Encode(contractv2.FormatJSON, env)
	return &ExecResult{
		ExitCode:   exitCode,
		Format:     "json",
		Payload:    RawPayload(bytes.TrimSpace(raw)),
		Stderr:     typed.Error(),
		DurationMS: durMS,
	}
}

func sendEngineErrorFrame(send func([]byte) error, command string, err error) error {
	typed := normalizeEngineError(err)
	frame := errorStreamFrame(command, typed, apperrors.ExitCode(typed))
	raw, merr := json.Marshal(frame)
	if merr != nil {
		return merr
	}
	return send(raw)
}

func errorStreamFrame(command string, typed *apperrors.Error, exitCode int) contractv2.StreamFrame {
	return contractv2.StreamFrame{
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
}
