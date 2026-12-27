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
				Target: s.targetSpec(p.InstallationID, p.Dir, p.FFmpeg, false, "validate"),
			})
			if verr != nil {
				return nil, verr
			}
			return res.Report, nil
		})
	}
	args := s.appendEffectiveTargetCLIArgs([]string{"validate"}, p.InstallationID, p.Dir, p.FFmpeg)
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
					Target:  s.targetSpec(p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities topic"),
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
	args = s.appendEffectiveTargetCLIArgs(args, p.InstallationID, p.Dir, p.FFmpeg)
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesCommonArgs(ctx context.Context, p CapabilitiesCommonArgsParams) (*ExecResult, error) {
	rawArg := strings.TrimSpace(p.Arg)
	if rawArg == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "capabilities common_args requires non-empty arg (e.g. -crf or [-bufsize|-crf])")
	}
	if err := validateControlFree("arg", rawArg, maxRPCParamStrLen); err != nil {
		return nil, err
	}
	if err := validateControlFree("scope_topic", p.ScopeTopic, maxRPCParamStrLen); err != nil {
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
					Target:  s.targetSpec(p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities common-args"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				RawArg:     rawArg,
				ScopeTopic: strings.TrimSpace(p.ScopeTopic),
			})
		})
	}
	args := []string{"capabilities", "common-args", rawArg}
	if st := strings.TrimSpace(p.ScopeTopic); st != "" {
		args = append(args, "--help-topic", st)
	}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	args = s.appendEffectiveTargetCLIArgs(args, p.InstallationID, p.Dir, p.FFmpeg)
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
					Target:  s.targetSpec(p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities inspect"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				Args: append([]string(nil), p.Args...),
			})
		})
	}
	args := s.appendEffectiveTargetCLIArgs([]string{"capabilities", "inspect"}, p.InstallationID, p.Dir, p.FFmpeg)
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
					Target:  s.targetSpec(p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities batch"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				Specs: specs,
				Options: appcaps.BatchOptions{
					Match:    strings.TrimSpace(p.Match),
					Flags:    strings.TrimSpace(p.Flags),
					FailFast: p.FailFast,
				},
			})
		})
	}
	return s.executeCommand(ctx, ExecParams{
		Args: s.batchCLIArgsFromRPC(p), OutputFormat: format, Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
	})
}

func (s *Server) invokeCapabilitiesCheckArgs(ctx context.Context, p CapabilitiesCheckArgsParams) (*ExecResult, error) {
	if len(p.Commands) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "capabilities check_args requires at least one command")
	}
	if err := validateStringSlice("commands", p.Commands, maxRPCCheckArgsCmds, maxRPCWhereExprLen); err != nil {
		return nil, err
	}
	if err := validateTargetAndQueryFields(p.InstallationID, p.Dir, p.FFmpeg, p.Detail, p.Where, p.Cursor, p.OutputFormat); err != nil {
		return nil, err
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
					Target:  s.targetSpec(p.InstallationID, p.Dir, p.FFmpeg, true, "capabilities check-args"),
					Refresh: p.Refresh,
					NoCache: p.NoCache,
				},
				Commands: cmds,
				Options: checkargs.Options{
					StaticOnly:   p.StaticOnly,
					VerifyDecode: p.VerifyDecode && !p.StaticOnly,
					Concurrency:  conc,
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
	if conc > 0 {
		args = append(args, "--concurrency", strconv.Itoa(conc))
	}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	args = s.appendEffectiveTargetCLIArgs(args, p.InstallationID, p.Dir, p.FFmpeg)
	for _, c := range cmds {
		args = append(args, "--cmd", c)
	}
	return s.executeCommand(ctx, ExecParams{
		Args: args, OutputFormat: format, Detail: p.Detail, Where: p.Where, Limit: p.Limit, Cursor: p.Cursor, NoCache: p.NoCache,
	})
}
