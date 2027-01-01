package rpc

import (
	"context"
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

func targetSpecFromRPC(instID, dir, ffmpeg string, requireUsable bool, label string) engine.TargetSpec {
	return engine.TargetSpec{
		InstallationID: strings.TrimSpace(instID),
		Dir:            strings.TrimSpace(dir),
		FFmpegPath:     strings.TrimSpace(ffmpeg),
		RequireUsable:  requireUsable,
		CommandLabel:   label,
	}
}

func appendTargetCLIArgs(args []string, instID, dir, ffmpeg string) []string {
	if id := strings.TrimSpace(instID); id != "" {
		args = append(args, "--installation-id="+id)
	}
	if d := strings.TrimSpace(dir); d != "" {
		args = append(args, "--dir="+d)
	}
	if f := strings.TrimSpace(ffmpeg); f != "" {
		args = append(args, "--ffmpeg="+f)
	}
	return args
}

func validateTargetAndQueryFields(instID, dir, ffmpeg, detail, where, cursor, outFmt string) error {
	for _, pair := range [][2]string{
		{"installation_id", instID},
		{"detail", detail},
		{"cursor", cursor},
		{"output_format", outFmt},
	} {
		if err := validateControlFree(pair[0], pair[1], maxRPCParamStrLen); err != nil {
			return err
		}
	}
	if err := validateRPCLocalPath("dir", dir); err != nil {
		return err
	}
	if err := validateRPCLocalPath("ffmpeg", ffmpeg); err != nil {
		return err
	}
	return validateControlFree("where", where, maxRPCWhereExprLen)
}

func validateStringSlice(field string, values []string, maxLen, maxItemLen int) error {
	if len(values) > maxLen {
		return connect.NewError(connect.CodeInvalidArgument, fmt.Sprintf("%s exceeds maximum item count (%d)", field, maxLen))
	}
	for _, v := range values {
		if err := validateControlFree(field, v, maxItemLen); err != nil {
			return err
		}
	}
	return nil
}

func validateCapabilitiesBatchParams(p CapabilitiesBatchParams) error {
	if err := validateTargetAndQueryFields(p.InstallationID, p.Dir, p.FFmpeg, p.Detail, p.Where, "", p.OutputFormat); err != nil {
		return err
	}
	for _, pair := range [][2]string{{"match", p.Match}, {"flags", p.Flags}} {
		if err := validateControlFree(pair[0], pair[1], maxRPCParamStrLen); err != nil {
			return err
		}
	}
	for _, sl := range []struct {
		name string
		vals []string
	}{
		{"queries", p.Queries},
		{"lists", p.Lists},
		{"topics", p.Topics},
		{"options", p.Options},
		{"common_args", p.CommonArgs},
		{"inspect", p.Inspect},
	} {
		if err := validateStringSlice(sl.name, sl.vals, maxRPCBatchItems, maxRPCParamStrLen); err != nil {
			return err
		}
	}
	return nil
}

func buildBatchSpecsFromRPC(p CapabilitiesBatchParams) ([]appcaps.BatchSpec, error) {
	var specs []appcaps.BatchSpec
	if p.All {
		specs = append(specs, appcaps.BatchSpec{Query: "all", Kind: "all", Target: "all"})
	}
	for _, raw := range p.Lists {
		items, err := appcaps.ParseBatchListSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range p.Topics {
		items, err := appcaps.ParseBatchTopicSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range p.Options {
		items, err := appcaps.ParseBatchOptionsSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range p.CommonArgs {
		items, err := appcaps.ParseBatchCommonArgsSpec(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range p.Inspect {
		items, err := appcaps.ParseBatchInspectSpec(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	if len(p.Queries) > 0 {
		items, err := appcaps.ParseBatchSpecs(p.Queries)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	if len(specs) == 0 {
		return nil, fmt.Errorf("capabilities batch requires at least one query (queries, lists, topics, options, common_args, inspect, or all)")
	}
	if len(specs) > maxRPCBatchItems {
		return nil, fmt.Errorf("capabilities batch exceeds maximum expanded queries (%d)", maxRPCBatchItems)
	}
	return specs, nil
}

func (s *Server) batchCLIArgsFromRPC(ctx context.Context, p CapabilitiesBatchParams) []string {
	args := []string{"capabilities", "batch"}
	if p.All {
		args = append(args, "--all")
	}
	if p.FailFast {
		args = append(args, "--fail-fast")
	}
	if p.CountOnly {
		args = append(args, "--count-only")
	}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	if m := strings.TrimSpace(p.Match); m != "" {
		args = append(args, "--match", m)
	}
	if fl := strings.TrimSpace(p.Flags); fl != "" {
		args = append(args, "--flags", fl)
	}
	for _, v := range p.Lists {
		args = append(args, "--list", v)
	}
	for _, v := range p.Topics {
		args = append(args, "--topic", v)
	}
	for _, v := range p.Options {
		args = append(args, "--options", v)
	}
	for _, v := range p.CommonArgs {
		args = append(args, "--common-args", v)
	}
	for _, v := range p.Inspect {
		args = append(args, "--inspect", v)
	}
	args = s.appendEffectiveTargetCLIArgs(ctx, args, p.InstallationID, p.Dir, p.FFmpeg)
	args = append(args, p.Queries...)
	return args
}

func (s *Server) preflightRequestFromParams(ctx context.Context, p PreflightParams) engine.PreflightRequest {
	return engine.PreflightRequest{
		Target:         s.targetSpec(ctx, p.InstallationID, p.Dir, p.FFmpeg, true, "preflight"),
		All:            p.All,
		Scope:          strings.TrimSpace(p.Scope),
		MediaTypes:     append([]string(nil), p.MediaTypes...),
		Codec:          strings.TrimSpace(p.Codec),
		Codecs:         p.Codecs.Slice(),
		Decoders:       append([]string(nil), p.Decoders...),
		HWAccels:       append([]string(nil), p.HWAccels...),
		Filters:        append([]string(nil), p.Filters...),
		Format:         strings.TrimSpace(p.Format),
		SubtitleMode:   strings.TrimSpace(p.SubtitleMode),
		SubtitleFormat: strings.TrimSpace(p.SubtitleFormat),
		Input:          strings.TrimSpace(p.Input),
		StatusFilters:  append([]string(nil), p.StatusFilters...),
		TagFilters:     append([]string(nil), p.TagFilters...),
		VerifyPlay:     p.VerifyPlay,
		SkipHardware:   p.SkipHardware,
		Refresh:        p.Refresh,
		NoCache:        p.NoCache,
	}
}

func (s *Server) preflightCLIArgs(ctx context.Context, p PreflightParams) []string {
	args := []string{"preflight"}
	if p.All {
		args = append(args, "--all")
	}
	for _, kv := range [][2]string{
		{"--scope", p.Scope},
		{"--codec", p.Codec},
		{"--codecs", p.Codecs.Joined()},
		{"--format", p.Format},
		{"--subtitle-mode", p.SubtitleMode},
		{"--subtitle-format", p.SubtitleFormat},
		{"--input", p.Input},
	} {
		if v := strings.TrimSpace(kv[1]); v != "" {
			args = append(args, kv[0], v)
		}
	}
	for _, sl := range []struct {
		flag string
		vals []string
	}{
		{"--media-type", p.MediaTypes},
		{"--decoder", p.Decoders},
		{"--hwaccel", p.HWAccels},
		{"--filter", p.Filters},
		{"--status", p.StatusFilters},
		{"--tag", p.TagFilters},
	} {
		if len(sl.vals) > 0 {
			args = append(args, sl.flag, strings.Join(sl.vals, ","))
		}
	}
	if p.VerifyPlay {
		args = append(args, "--verify-play")
	}
	if p.SkipHardware {
		args = append(args, "--no-hardware")
	}
	if p.Refresh {
		args = append(args, "--refresh")
	}
	return s.appendEffectiveTargetCLIArgs(ctx, args, p.InstallationID, p.Dir, p.FFmpeg)
}
