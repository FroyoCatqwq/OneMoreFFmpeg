package rpc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/jsontext"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

func (s *Server) newConnectServer() *connect.Server {
	srv := connect.NewServer()
	srv.Register(
		registerUnary(rpcclient.SpecPing, s, func(ctx context.Context, _ *PingRequest) (*PingResult, error) {
			p := s.pingPayload(httpProtoFromContext(ctx))
			return &p, nil
		}),
		registerUnary(rpcclient.SpecMethods, s, func(_ context.Context, _ *MethodsRequest) (*MethodsResult, error) {
			return &MethodsResult{
				Protocol: ProtocolVersion,
				Methods:  MethodCatalog(),
			}, nil
		}),
		registerUnary(rpcclient.SpecVersion, s, func(ctx context.Context, req *SimpleQueryParams) (*ExecResult, error) {
			return s.invokeSimpleQuery(ctx, "version", *req)
		}),
		registerUnary(rpcclient.SpecHardware, s, func(ctx context.Context, req *SimpleQueryParams) (*ExecResult, error) {
			return s.invokeSimpleQuery(ctx, "hardware", *req)
		}),
		registerUnary(rpcclient.SpecDetect, s, func(ctx context.Context, req *DetectParams) (*ExecResult, error) {
			return s.invokeDetect(ctx, *req)
		}),
		registerUnary(rpcclient.SpecDoctor, s, func(ctx context.Context, req *SimpleQueryParams) (*ExecResult, error) {
			return s.invokeSimpleQuery(ctx, "doctor", *req)
		}),
		registerUnary(rpcclient.SpecValidate, s, func(ctx context.Context, req *ValidateParams) (*ExecResult, error) {
			return s.invokeValidate(ctx, *req)
		}),
		registerUnary(rpcclient.SpecCapabilitiesList, s, func(ctx context.Context, req *CapabilitiesListParams) (*ExecResult, error) {
			return s.invokeCapabilitiesList(ctx, *req)
		}),
		registerUnary(rpcclient.SpecCapabilitiesTopic, s, func(ctx context.Context, req *CapabilitiesTopicParams) (*ExecResult, error) {
			return s.invokeCapabilitiesTopic(ctx, *req)
		}),
		registerUnary(rpcclient.SpecCapabilitiesOptions, s, func(ctx context.Context, req *CapabilitiesOptionsParams) (*ExecResult, error) {
			return s.invokeCapabilitiesOptions(ctx, *req)
		}),
		registerUnary(rpcclient.SpecCapabilitiesProfile, s, func(ctx context.Context, req *CapabilitiesProfileParams) (*ExecResult, error) {
			return s.invokeCapabilitiesProfile(ctx, *req)
		}),
		registerUnary(rpcclient.SpecCapabilitiesCommonArgs, s, func(ctx context.Context, req *CapabilitiesCommonArgsParams) (*ExecResult, error) {
			return s.invokeCapabilitiesCommonArgs(ctx, *req)
		}),
		registerUnary(rpcclient.SpecCapabilitiesInspect, s, func(ctx context.Context, req *CapabilitiesInspectParams) (*ExecResult, error) {
			return s.invokeCapabilitiesInspect(ctx, *req)
		}),
		registerUnary(rpcclient.SpecCapabilitiesBatch, s, func(ctx context.Context, req *CapabilitiesBatchParams) (*ExecResult, error) {
			return s.invokeCapabilitiesBatch(ctx, *req)
		}),
		registerUnary(rpcclient.SpecCapabilitiesCheckArgs, s, func(ctx context.Context, req *CapabilitiesCheckArgsParams) (*ExecResult, error) {
			return s.invokeCapabilitiesCheckArgs(ctx, *req)
		}),
		registerUnary(rpcclient.SpecPreflight, s, func(ctx context.Context, req *PreflightParams) (*ExecResult, error) {
			return s.invokePreflight(ctx, *req)
		}),
		registerUnary(rpcclient.SpecExec, s, func(ctx context.Context, req *ExecParams) (*ExecResult, error) {
			return s.executeCommand(ctx, *req)
		}),
		registerServerStream(rpcclient.SpecExecStream, s, func(ctx context.Context, req *ExecParams, send func([]byte) error) error {
			return s.streamCommand(ctx, *req, send)
		}),
		registerServerStream(rpcclient.SpecPreflightStream, s, func(ctx context.Context, req *PreflightParams, send func([]byte) error) error {
			return s.streamPreflight(ctx, *req, send)
		}),
	)
	return srv
}

func registerUnary[Req, Resp any](
	spec connect.Spec,
	s *Server,
	fn func(context.Context, *Req) (*Resp, error),
) connect.Method {
	return connect.Method{
		Spec: spec,
		Handler: func(ctx context.Context, _ connect.Spec, stream connect.ServerStream) error {
			s.touchActivity()
			var hdrErr error
			ctx, hdrErr = withValidatedConnectHeaderTarget(ctx)
			if hdrErr != nil {
				return hdrErr
			}
			var req Req
			if err := stream.Receive(&req); err != nil {
				return err
			}
			if !s.acquireSlot(ctx) {
				return connect.NewError(connect.CodeCanceled, "request cancelled while waiting for concurrency slot")
			}
			defer s.releaseSlot()

			resp, err := fn(ctx, &req)
			if err != nil {
				return err
			}
			return stream.Send(resp)
		},
	}
}

func registerServerStream[Req any](
	spec connect.Spec,
	s *Server,
	fn func(context.Context, *Req, func([]byte) error) error,
) connect.Method {
	return connect.Method{
		Spec: spec,
		Handler: func(ctx context.Context, _ connect.Spec, stream connect.ServerStream) error {
			s.touchActivity()
			var hdrErr error
			ctx, hdrErr = withValidatedConnectHeaderTarget(ctx)
			if hdrErr != nil {
				return hdrErr
			}
			var req Req
			if err := stream.Receive(&req); err != nil {
				return err
			}
			if !s.acquireSlot(ctx) {
				return connect.NewError(connect.CodeCanceled, "request cancelled while waiting for concurrency slot")
			}
			defer s.releaseSlot()

			if err := stream.SendHeaders(); err != nil {
				return err
			}
			return fn(ctx, &req, func(frame []byte) error {
				trimmed := bytes.TrimSpace(frame)
				if len(trimmed) == 0 {
					return nil
				}
				return stream.Send(&StreamFrameMessage{Frame: RawPayload(bytes.Clone(trimmed))})
			})
		},
	}
}

func (s *Server) invokeSimpleQuery(ctx context.Context, cmdName string, p SimpleQueryParams) (*ExecResult, error) {
	if err := validateSimpleQueryParams(p); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	if s.cfg.Engine != nil {
		var fn func(context.Context) (any, error)
		switch cmdName {
		case "version":
			fn = func(execCtx context.Context) (any, error) { return s.cfg.Engine.Version(execCtx) }
		case "hardware":
			fn = func(execCtx context.Context) (any, error) {
				return s.cfg.Engine.Hardware(execCtx, engine.HardwareRequest{
					IncludeVirtual:   p.IncludeVirtual,
					SkipRuntimeProbe: p.SkipRuntimeProbe,
				})
			}
		case "doctor":
			fn = func(execCtx context.Context) (any, error) {
				return s.cfg.Engine.Doctor(execCtx, engine.DoctorRequest{Strict: p.Strict})
			}
		}
		if fn != nil {
			return s.executeEngineQuery(ctx, engineRenderParams{
				Command: cmdName,
				Format:  format,
				Detail:  p.Detail,
				Where:   p.Where,
				Limit:   p.Limit,
				Cursor:  p.Cursor,
			}, fn)
		}
	}
	args := []string{cmdName}
	switch cmdName {
	case "hardware":
		if p.IncludeVirtual {
			args = append(args, "--include-virtual")
		}
		if p.SkipRuntimeProbe {
			args = append(args, "--no-runtime-probe")
		}
	case "doctor":
		if p.Strict {
			args = append(args, "--strict")
		}
	}
	return s.executeCommand(ctx, ExecParams{
		Args:         args,
		OutputFormat: format,
		Detail:       p.Detail,
		Where:        p.Where,
		Limit:        p.Limit,
		Cursor:       p.Cursor,
		NoCache:      p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesList(ctx context.Context, p CapabilitiesListParams) (*ExecResult, error) {
	if err := validateCapabilitiesListParams(p); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	if s.cfg.Engine != nil {
		kind := strings.TrimSpace(p.Kind)
		target := s.targetSpec(ctx, p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities")
		if kind == "" {
			return s.executeEngineQuery(ctx, engineRenderParams{
				Command: "capabilities",
				Format:  format,
				Detail:  p.Detail,
				Where:   p.Where,
				Limit:   p.Limit,
				Cursor:  p.Cursor,
			}, func(execCtx context.Context) (any, error) {
				return s.cfg.Engine.CapabilitiesAll(execCtx, engine.CapabilitiesRequest{
					Target:  target,
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				})
			})
		}
		target.CommandLabel = "capabilities " + kind
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "capabilities",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
			Limit:   p.Limit,
			Cursor:  p.Cursor,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.CapabilitiesList(execCtx, engine.CapabilitiesListRequest{
				Base: engine.CapabilitiesRequest{
					Target:  target,
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				Kind:        kind,
				Match:       strings.TrimSpace(p.Match),
				FlagsFilter: strings.TrimSpace(p.Flags),
			})
		})
	}
	args := []string{"capabilities"}
	if kind := strings.TrimSpace(p.Kind); kind != "" {
		args = append(args, kind)
	}
	if m := strings.TrimSpace(p.Match); m != "" {
		args = append(args, "--match", m)
	}
	if fl := strings.TrimSpace(p.Flags); fl != "" {
		args = append(args, "--flags", fl)
	}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	args = s.appendEffectiveTargetCLIArgs(ctx, args, p.InstallationID, p.Dir, p.FFmpeg)
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, Limit: p.Limit, Cursor: p.Cursor, NoCache: p.NoCache,
	})
}

func (s *Server) invokePreflight(ctx context.Context, p PreflightParams) (*ExecResult, error) {
	if err := validatePreflightParams(p); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "preflight",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
			Limit:   p.Limit,
			Cursor:  p.Cursor,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.Preflight(execCtx, s.preflightRequestFromParams(execCtx, p))
		})
	}
	args := s.preflightCLIArgs(ctx, p)
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, Limit: p.Limit, Cursor: p.Cursor, NoCache: p.NoCache,
	})
}

func (s *Server) buildCLIArgs(ctx context.Context, p ExecParams, defaultFormat string) ([]string, string, error) {
	if err := validateRPCExecArgs(p.Args); err != nil {
		return nil, "", err
	}
	if err := validateControlFree("detail", p.Detail, 64); err != nil {
		return nil, "", err
	}
	if err := validateControlFree("where", p.Where, maxRPCWhereExprLen); err != nil {
		return nil, "", err
	}
	if err := validateControlFree("cursor", p.Cursor, 256); err != nil {
		return nil, "", err
	}

	format := strings.ToLower(strings.TrimSpace(p.OutputFormat))
	if format == "" {
		format = defaultFormat
	}
	switch format {
	case "json", "ndjson", "text":
	default:
		return nil, "", connect.NewError(connect.CodeInvalidArgument, fmt.Sprintf("unsupported RPC output_format %q (use json, ndjson, or text)", format))
	}

	hasFlag := func(name string) bool {
		for _, a := range p.Args {
			if a == "--" {
				return false
			}
			if a == name || strings.HasPrefix(a, name+"=") {
				return true
			}
		}
		return false
	}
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
	execArgs := s.applyDefaultTargetToExecArgs(ctx, p.Args)
	if err := validateRPCExecArgs(execArgs); err != nil {
		return nil, "", err
	}
	args = append(args, execArgs...)
	return args, format, nil
}

func (s *Server) executeCommand(ctx context.Context, p ExecParams) (*ExecResult, error) {
	cliArgs, format, err := s.buildCLIArgs(ctx, p, "json")
	if err != nil {
		return nil, err
	}
	if res, handled, engErr := s.tryExecuteEngineExec(ctx, p); handled {
		return res, engErr
	}
	if s.cfg.Executor == nil {
		return nil, connect.NewError(connect.CodeInvalidArgument,
			fmt.Sprintf("command %q requires a CLI executor; use a typed RPC procedure or configure ServerConfig.Executor", p.Args[0]))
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
		if len(rawOut) > 0 && jsontext.Value(rawOut).IsValid() {
			res.Payload = RawPayload(bytes.Clone(rawOut))
		} else {
			res.Text = string(rawOut)
		}
	case "ndjson":
		sc := bufio.NewScanner(bytes.NewReader(rawOut))
		sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) > 0 && jsontext.Value(line).IsValid() {
				res.Frames = append(res.Frames, RawPayload(bytes.Clone(line)))
			}
		}
	default:
		res.Text = stdout.String()
	}
	return res, nil
}
