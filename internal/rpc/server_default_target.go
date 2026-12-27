package rpc

import (
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
)

func (s *Server) targetSpec(instID, dir, ffmpeg string, requireUsable bool, label string) engine.TargetSpec {
	spec := targetSpecFromRPC(instID, dir, ffmpeg, requireUsable, label)
	return s.cfg.DefaultTarget.ApplyTo(spec, "", nil)
}

func (s *Server) appendEffectiveTargetCLIArgs(args []string, instID, dir, ffmpeg string) []string {
	spec := s.targetSpec(instID, dir, ffmpeg, false, "")
	return appendTargetCLIArgs(args, spec.InstallationID, spec.Dir, spec.FFmpegPath)
}

func (s *Server) applyDefaultTargetToExecArgs(args []string) []string {
	if s.cfg.DefaultTarget.IsZero() || len(args) == 0 {
		return args
	}
	switch strings.TrimSpace(args[0]) {
	case "validate", "capabilities", "preflight":
	default:
		return args
	}
	if execArgsHaveExplicitTarget(args) {
		return args
	}
	extra := s.cfg.DefaultTarget.ResolveCLIArgs("", nil)
	if len(extra) == 0 {
		return args
	}
	out := make([]string, 0, len(args)+len(extra))
	if sepIdx := slices.Index(args, "--"); sepIdx >= 0 {
		out = append(out, args[:sepIdx]...)
		out = append(out, extra...)
		out = append(out, args[sepIdx:]...)
		return out
	}
	out = append(out, args...)
	out = append(out, extra...)
	return out
}

func execArgsHaveExplicitTarget(args []string) bool {
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		name, _, _ := splitFlagToken(arg)
		switch name {
		case "installation-id", "dir", "ffmpeg":
			return true
		}
	}
	return false
}
