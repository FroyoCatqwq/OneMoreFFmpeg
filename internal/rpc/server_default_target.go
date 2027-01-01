package rpc

import (
	"context"
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

type headerDefaultTargetContextKey struct{}

func withHeaderDefaultTarget(ctx context.Context, dt engine.DefaultTarget) context.Context {
	if dt.IsZero() {
		return ctx
	}
	return context.WithValue(ctx, headerDefaultTargetContextKey{}, dt)
}

func headerDefaultTargetFromContext(ctx context.Context) engine.DefaultTarget {
	if ctx == nil {
		return engine.DefaultTarget{}
	}
	if dt, ok := ctx.Value(headerDefaultTargetContextKey{}).(engine.DefaultTarget); ok {
		return dt
	}
	return engine.DefaultTarget{}
}

// withValidatedConnectHeaderTarget reads and validates per-request
// X-OMF-Default-* headers from Connect-RPC v2 server CallInfo (covering
// HTTP/1.1, H2C, HTTPS, QUIC, and connectinprocess transports) without
// affecting /healthz or /mcp routes.
func withValidatedConnectHeaderTarget(ctx context.Context) (context.Context, error) {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok || info == nil {
		return ctx, nil
	}
	hdr := info.RequestHeader()
	if hdr == nil || hdr.Len() == 0 {
		return ctx, nil
	}
	dt, err := parseRPCHeaderDefaultTarget(hdr.Values)
	if err != nil {
		return ctx, err
	}
	return withHeaderDefaultTarget(ctx, dt), nil
}

// parseRPCHeaderDefaultTarget validates optional per-request X-OMF-Default-*
// headers. It rejects conflicting duplicates, mutually exclusive selectors,
// control characters (checked before trimming), mixed-slash UNC paths, remote
// URL schemes, "--", and help/usage/completion flag smuggling.
func parseRPCHeaderDefaultTarget(valuesFn func(string) []string) (engine.DefaultTarget, error) {
	if valuesFn == nil {
		return engine.DefaultTarget{}, nil
	}
	ffmpegPath, err := singleNonConflictingRPCHeader(rpcclient.HeaderDefaultFFmpeg, valuesFn(rpcclient.HeaderDefaultFFmpeg))
	if err != nil {
		return engine.DefaultTarget{}, err
	}
	dirPath, err := singleNonConflictingRPCHeader(rpcclient.HeaderDefaultDir, valuesFn(rpcclient.HeaderDefaultDir))
	if err != nil {
		return engine.DefaultTarget{}, err
	}
	instID, err := singleNonConflictingRPCHeader(rpcclient.HeaderDefaultInstallationID, valuesFn(rpcclient.HeaderDefaultInstallationID))
	if err != nil {
		return engine.DefaultTarget{}, err
	}

	if err := validateRPCHeaderTargetValue(rpcclient.HeaderDefaultFFmpeg, ffmpegPath, true); err != nil {
		return engine.DefaultTarget{}, err
	}
	if err := validateRPCHeaderTargetValue(rpcclient.HeaderDefaultDir, dirPath, true); err != nil {
		return engine.DefaultTarget{}, err
	}
	if err := validateRPCHeaderTargetValue(rpcclient.HeaderDefaultInstallationID, instID, false); err != nil {
		return engine.DefaultTarget{}, err
	}

	count := 0
	if ffmpegPath != "" {
		count++
	}
	if dirPath != "" {
		count++
	}
	if instID != "" {
		count++
	}
	if count > 1 {
		return engine.DefaultTarget{}, connect.NewError(connect.CodeInvalidArgument,
			"use at most one of X-OMF-Default-FFmpeg, X-OMF-Default-Dir, or X-OMF-Default-Installation-Id")
	}
	return engine.DefaultTarget{
		InstallationID: instID,
		Dir:            dirPath,
		FFmpegPath:     ffmpegPath,
	}, nil
}

func singleNonConflictingRPCHeader(name string, values []string) (string, error) {
	chosen := ""
	for _, raw := range values {
		if err := validateControlFree(name, raw, maxRPCParamStrLen); err != nil {
			return "", err
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if chosen == "" {
			chosen = trimmed
			continue
		}
		if trimmed != chosen {
			return "", connect.NewError(connect.CodeInvalidArgument,
				fmt.Sprintf("conflicting duplicate HTTP header %s", name))
		}
	}
	return chosen, nil
}

func validateRPCHeaderTargetValue(name, val string, isPath bool) error {
	if val == "" {
		return nil
	}
	if val == "--" {
		return connect.NewError(connect.CodeInvalidArgument,
			fmt.Sprintf("%s value must not be \"--\" over RPC", name))
	}
	if isRPCHelpOrUsageFlag(val) {
		return connect.NewError(connect.CodeInvalidArgument,
			fmt.Sprintf("%s value must not be a help/usage/completion flag over RPC", name))
	}
	if isPath {
		return validateRPCLocalPath(name, val)
	}
	return nil
}

// targetSpec resolves FFmpeg target selection with strict 3-tier precedence:
//  1. Explicit request parameters (instID / dir / ffmpeg)
//  2. Per-request X-OMF-Default-* HTTP headers on ctx
//  3. Server-level --default-* / OMF_DEFAULT_* configuration
func (s *Server) targetSpec(ctx context.Context, instID, dir, ffmpeg string, requireUsable bool, label string) engine.TargetSpec {
	spec := targetSpecFromRPC(instID, dir, ffmpeg, requireUsable, label)
	if hdr := headerDefaultTargetFromContext(ctx); !hdr.IsZero() {
		spec = hdr.ApplyTo(spec, "", nil)
	}
	return s.cfg.DefaultTarget.ApplyTo(spec, "", nil)
}

func (s *Server) appendEffectiveTargetCLIArgs(ctx context.Context, args []string, instID, dir, ffmpeg string) []string {
	spec := s.targetSpec(ctx, instID, dir, ffmpeg, false, "")
	return appendTargetCLIArgs(args, spec.InstallationID, spec.Dir, spec.FFmpegPath)
}

func (s *Server) effectiveDefaultTargetExecFlag(ctx context.Context) string {
	spec := s.targetSpec(ctx, "", "", "", false, "")
	switch {
	case spec.InstallationID != "":
		return "--installation-id=" + spec.InstallationID
	case spec.Dir != "":
		return "--dir=" + spec.Dir
	case spec.FFmpegPath != "":
		return "--ffmpeg=" + spec.FFmpegPath
	default:
		return ""
	}
}

func (s *Server) applyDefaultTargetToExecArgs(ctx context.Context, args []string) []string {
	if len(args) == 0 {
		return args
	}
	switch strings.TrimSpace(args[0]) {
	case "validate", "capabilities", "preflight":
	default:
		return args
	}
	hasExplicit, sepIdx := scanExecTargetArgs(args)
	if hasExplicit {
		return args
	}
	extra := s.effectiveDefaultTargetExecFlag(ctx)
	if extra == "" {
		return args
	}
	out := make([]string, 0, len(args)+1)
	if sepIdx >= 0 {
		out = append(out, args[:sepIdx]...)
		out = append(out, extra)
		out = append(out, args[sepIdx:]...)
		return out
	}
	out = append(out, args...)
	out = append(out, extra)
	return out
}

// scanExecTargetArgs walks Exec/ExecStream arguments using the same value-flag
// skipping rules as validateRPCExecArgs so flag operands such as `--match --`
// or `--match --dir` are never misclassified as `--` delimiters or target flags.
func scanExecTargetArgs(args []string) (hasExplicitTarget bool, dashDashIdx int) {
	dashDashIdx = -1
	for i := 1; i < len(args); i++ {
		trimmed := strings.TrimSpace(args[i])
		if trimmed == "--" {
			dashDashIdx = i
			break
		}
		if !strings.HasPrefix(trimmed, "-") || trimmed == "-" {
			continue
		}
		exactDoubleDash := strings.HasPrefix(trimmed, "--") && !strings.HasPrefix(trimmed, "---")
		name, _, hasEq := splitFlagToken(trimmed)
		switch name {
		case "installation-id", "dir", "ffmpeg":
			hasExplicitTarget = true
		}
		if exactDoubleDash && !hasEq && rpcExecValueFlags[name] && i+1 < len(args) {
			i++
		}
	}
	return hasExplicitTarget, dashDashIdx
}
