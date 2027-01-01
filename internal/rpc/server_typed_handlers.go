package rpc

import (
	"context"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities/checkargs"
)

const (
	maxRPCCheckArgsCmds = 16
	maxRPCBatchItems    = 32
	maxRPCInspectArgs   = 64
)

func (s *Server) invokeValidate(ctx context.Context, p ValidateParams) (*ExecResult, error) {
	if err := validateTargetAndQueryFields(p.InstallationID, p.Dir, p.FFmpeg, p.Detail, p.Where, p.Cursor, p.OutputFormat); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "validate",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
			Limit:   p.Limit,
			Cursor:  p.Cursor,
		}, func(execCtx context.Context) (any, error) {
			res, verr := s.cfg.Engine.Validate(execCtx, engine.ValidateRequest{
				Target: s.targetSpec(execCtx, p.InstallationID, p.Dir, p.FFmpeg, false, "validate"),
			})
			if verr != nil {
				return nil, verr
			}
			return res.Report, nil
		})
	}
	args := s.appendEffectiveTargetCLIArgs(ctx, []string{"validate"}, p.InstallationID, p.Dir, p.FFmpeg)
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, Limit: p.Limit, Cursor: p.Cursor,
	})
}

func (s *Server) invokeCapabilitiesTopic(ctx context.Context, p CapabilitiesTopicParams) (*ExecResult, error) {
	topic := strings.TrimSpace(p.Topic)
	if topic == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "capabilities topic requires non-empty topic")
	}
	if err := validateControlFree("topic", topic, maxRPCParamStrLen); err != nil {
		return nil, err
	}
	if err := validateControlFree("match", p.Match, maxRPCParamStrLen); err != nil {
		return nil, err
	}
	if err := validateTargetAndQueryFields(p.InstallationID, p.Dir, p.FFmpeg, p.Detail, p.Where, "", p.OutputFormat); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "capabilities",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.CapabilitiesHelp(execCtx, engine.CapabilitiesHelpRequest{
				Base: engine.CapabilitiesRequest{
					Target:  s.targetSpec(execCtx, p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities topic"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				Topic: topic,
				Match: strings.TrimSpace(p.Match),
			})
		})
	}
	args := []string{"capabilities", "topic", topic}
	if m := strings.TrimSpace(p.Match); m != "" {
		args = append(args, "--match", m)
	}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	args = s.appendEffectiveTargetCLIArgs(ctx, args, p.InstallationID, p.Dir, p.FFmpeg)
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesOptions(ctx context.Context, p CapabilitiesOptionsParams) (*ExecResult, error) {
	scope := strings.TrimSpace(p.Scope)
	if scope == "" {
		scope = "long"
	}
	if err := validateControlFree("scope", scope, 32); err != nil {
		return nil, err
	}
	norm := appcaps.NormalizeHelpTopic(scope)
	switch norm {
	case "basic", "long", "full":
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "capabilities options scope must be basic, long, or full")
	}
	return s.invokeCapabilitiesTopic(ctx, CapabilitiesTopicParams{
		Topic:          norm,
		Match:          p.Match,
		InstallationID: p.InstallationID,
		Dir:            p.Dir,
		FFmpeg:         p.FFmpeg,
		OutputFormat:   p.OutputFormat,
		Detail:         p.Detail,
		Where:          p.Where,
		Refresh:        p.Refresh,
		NoCache:        p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesProfile(ctx context.Context, p CapabilitiesProfileParams) (*ExecResult, error) {
	if err := validateTargetAndQueryFields(p.InstallationID, p.Dir, p.FFmpeg, p.Detail, p.Where, "", p.OutputFormat); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "capabilities",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.CapabilitiesProfile(execCtx, engine.CapabilitiesRequest{
				Target:  s.targetSpec(execCtx, p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities profile"),
				Refresh: p.Refresh,
				NoCache: p.NoCache,
			})
		})
	}
	args := []string{"capabilities", "profile"}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	args = s.appendEffectiveTargetCLIArgs(ctx, args, p.InstallationID, p.Dir, p.FFmpeg)
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesCommonArgs(ctx context.Context, p CapabilitiesCommonArgsParams) (*ExecResult, error) {
	rawArg := strings.TrimSpace(p.Arg)
	scopeTopic := strings.TrimSpace(p.ScopeTopic)
	if rawArg == "" && scopeTopic == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "capabilities common_args requires non-empty arg (e.g. -crf or [-bufsize|-crf]) or scope_topic")
	}
	if err := validateControlFree("arg", rawArg, maxRPCParamStrLen); err != nil {
		return nil, err
	}
	if err := validateControlFree("scope_topic", scopeTopic, maxRPCParamStrLen); err != nil {
		return nil, err
	}
	if err := validateTargetAndQueryFields(p.InstallationID, p.Dir, p.FFmpeg, p.Detail, p.Where, "", p.OutputFormat); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "capabilities",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.CapabilitiesCommonArg(execCtx, engine.CapabilitiesCommonArgRequest{
				Base: engine.CapabilitiesRequest{
					Target:  s.targetSpec(execCtx, p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities common-args"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				RawArg:     rawArg,
				ScopeTopic: scopeTopic,
			})
		})
	}
	args := []string{"capabilities", "common-args"}
	if rawArg != "" {
		args = append(args, rawArg)
	}
	if scopeTopic != "" {
		args = append(args, "--help-topic", scopeTopic)
	}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	args = s.appendEffectiveTargetCLIArgs(ctx, args, p.InstallationID, p.Dir, p.FFmpeg)
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesInspect(ctx context.Context, p CapabilitiesInspectParams) (*ExecResult, error) {
	if len(p.Args) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "capabilities inspect requires non-empty args")
	}
	if err := validateStringSlice("args", p.Args, maxRPCInspectArgs, maxRPCParamStrLen); err != nil {
		return nil, err
	}
	if err := validateTargetAndQueryFields(p.InstallationID, p.Dir, p.FFmpeg, p.Detail, p.Where, "", p.OutputFormat); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "capabilities",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.CapabilitiesInspect(execCtx, engine.CapabilitiesInspectRequest{
				Base: engine.CapabilitiesRequest{
					Target:  s.targetSpec(execCtx, p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities inspect"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				Args: append([]string(nil), p.Args...),
			})
		})
	}
	args := s.appendEffectiveTargetCLIArgs(ctx, []string{"capabilities", "inspect"}, p.InstallationID, p.Dir, p.FFmpeg)
	if p.Refresh {
		args = append(args, "--refresh")
	}
	args = append(args, "--")
	args = append(args, p.Args...)
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesBatch(ctx context.Context, p CapabilitiesBatchParams) (*ExecResult, error) {
	if err := validateCapabilitiesBatchParams(p); err != nil {
		return nil, err
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	specs, err := buildBatchSpecsFromRPC(p)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "capabilities",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.CapabilitiesBatch(execCtx, engine.CapabilitiesBatchRequest{
				Base: engine.CapabilitiesRequest{
					Target:  s.targetSpec(execCtx, p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities batch"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				Specs: specs,
				Options: appcaps.BatchOptions{
					Match:     strings.TrimSpace(p.Match),
					Flags:     strings.TrimSpace(p.Flags),
					FailFast:  p.FailFast,
					CountOnly: p.CountOnly,
				},
			})
		})
	}
	return s.executeCommand(ctx, ExecParams{
		Args: s.batchCLIArgsFromRPC(ctx, p), OutputFormat: format, Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesCheckArgs(ctx context.Context, p CapabilitiesCheckArgsParams) (*ExecResult, error) {
	if len(p.Commands) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "capabilities check_args requires at least one command")
	}
	if err := validateStringSlice("commands", p.Commands, maxRPCCheckArgsCmds, maxRPCParamStrLen); err != nil {
		return nil, err
	}
	if err := validateTargetAndQueryFields(p.InstallationID, p.Dir, p.FFmpeg, p.Detail, p.Where, p.Cursor, p.OutputFormat); err != nil {
		return nil, err
	}
	if err := validateControlFree("probe_subtitle", p.ProbeSubtitle, 32); err != nil {
		return nil, err
	}
	probeSubtitle, err := checkargs.NormalizeProbeSubtitle(p.ProbeSubtitle)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
	}
	format, err := resolveTypedRPCOutputFormat(p.OutputFormat)
	if err != nil {
		return nil, err
	}
	cmds := make([]string, 0, len(p.Commands))
	for _, c := range p.Commands {
		if trimmed := strings.TrimSpace(c); trimmed != "" {
			cmds = append(cmds, trimmed)
		}
	}
	if len(cmds) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "capabilities check_args commands must not be empty")
	}
	conc := p.Concurrency
	if conc > 8 {
		conc = 8
	}
	if s.cfg.Engine != nil {
		return s.executeEngineQuery(ctx, engineRenderParams{
			Command: "capabilities",
			Format:  format,
			Detail:  p.Detail,
			Where:   p.Where,
			Limit:   p.Limit,
			Cursor:  p.Cursor,
		}, func(execCtx context.Context) (any, error) {
			return s.cfg.Engine.CapabilitiesCheckArgs(execCtx, engine.CapabilitiesCheckArgsRequest{
				Base: engine.CapabilitiesRequest{
					Target:  s.targetSpec(execCtx, p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities check-args"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				Commands: cmds,
				Options: checkargs.Options{
					StaticOnly:    p.StaticOnly,
					VerifyDecode:  p.VerifyDecode && !p.StaticOnly,
					ProbeSubtitle: probeSubtitle,
					Concurrency:   conc,
				},
			})
		})
	}
	args := []string{"capabilities", "check-args"}
	if p.StaticOnly {
		args = append(args, "--static-only")
	} else if p.VerifyDecode {
		args = append(args, "--verify-decode")
	}
	if probeSubtitle != "" && probeSubtitle != checkargs.ProbeSubtitleAuto {
		args = append(args, "--probe-subtitle", probeSubtitle)
	}
	if conc > 0 {
		args = append(args, "--concurrency", strconv.Itoa(conc))
	}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	args = s.appendEffectiveTargetCLIArgs(ctx, args, p.InstallationID, p.Dir, p.FFmpeg)
	for _, c := range cmds {
		args = append(args, "--cmd", c)
	}
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, Limit: p.Limit, Cursor: p.Cursor, NoCache: p.NoCache,
	})
}
