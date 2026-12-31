package mcp

import (
	"context"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxMCPTargetItems = 64

// PreflightInput configures short-chain FFmpeg capability and container probes.
type PreflightInput struct {
	All            bool     `json:"all,omitempty" jsonschema:"Probe all declared non-experimental encoders"`
	Scope          string   `json:"scope,omitempty" jsonschema:"Probe scope preset: auto (default when no targets are given: hardware + common software baseline encoders), hardware, or all"`
	MediaTypes     []string `json:"media_types,omitempty" jsonschema:"Filter encoder media types: video, audio, image, subtitle"`
	Codec          string   `json:"codec,omitempty" jsonschema:"Single encoder name to probe (e.g. libx264 or h264_nvenc)"`
	Codecs         []string `json:"codecs,omitempty" jsonschema:"List of encoders or '+' combinations for --format (e.g. ['libx264+aac'])"`
	Decoders       []string `json:"decoders,omitempty" jsonschema:"Targeted decoder names to probe"`
	HWAccels       []string `json:"hwaccels,omitempty" jsonschema:"Targeted hwaccel backends to probe (e.g. ['cuda', 'd3d11va'])"`
	Filters        []string `json:"filters,omitempty" jsonschema:"Targeted filter names to probe (e.g. ['scale', 'yadif'])"`
	Format         string   `json:"format,omitempty" jsonschema:"Output container or image format (must be paired with codec, codecs, or all)"`
	SubtitleMode   string   `json:"subtitle_mode,omitempty" jsonschema:"Subtitle test mode: soft, burn, both, or none"`
	SubtitleFormat string   `json:"subtitle_format,omitempty" jsonschema:"Subtitle format: auto, srt, ass, vtt, pgs, dvdsub, or dvbsub"`
	Input          string   `json:"input,omitempty" jsonschema:"Optional local media file path (network URLs and UNC/SMB paths are blocked)"`
	StatusFilters  []string `json:"status_filters,omitempty" jsonschema:"Filter returned checks by status: supported, verified, declared_but_failed, not_declared, skipped"`
	TagFilters     []string `json:"tag_filters,omitempty" jsonschema:"Filter returned checks by tag: hwaccel, video, audio, image, subtitle, decoder, filter, encoder, format"`
	VerifyPlay     bool     `json:"verify_play,omitempty" jsonschema:"Verify muxed outputs with headless ffplay playback"`
	SkipHardware   bool     `json:"skip_hardware,omitempty" jsonschema:"Skip host hardware inventory collection"`
	NoCache        bool     `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh        bool     `json:"refresh,omitempty" jsonschema:"Force re-running probes and updating the cache"`
	Detail         string   `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where          string   `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter over checks (e.g. status == 'supported')"`
	Limit          int      `json:"limit,omitempty" jsonschema:"Optional maximum number of checks to return"`
	Cursor         string   `json:"cursor,omitempty" jsonschema:"Optional pagination cursor from a previous response"`
	TargetInput
}

func (s *Server) registerPreflightTools() {
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_preflight",
		Title:       "Run FFmpeg Short-Chain Preflight Probes",
		Description: "Run 10-frame short-chain FFmpeg probes to verify which encoders, decoders, hwaccels, filters, and container formats actually work on this machine (declared vs genuinely runnable). Calling without explicit targets defaults to scope='auto' (hardware backends/encoders + common software baseline encoders); format probes still require codec, codecs, or all.",
		Annotations: readOnlyAnnotations("Run FFmpeg Short-Chain Preflight Probes", false),
	}, s.handlePreflight)
}

func (s *Server) handlePreflight(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in PreflightInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := validatePreflightInput(in); err != nil {
		return toolErrorResult("preflight", err)
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "preflight")
	if err != nil {
		return toolErrorResult("preflight", err)
	}
	q := renderQuery{
		Command: "preflight",
		Detail:  in.Detail,
		Where:   in.Where,
		Limit:   in.Limit,
		Cursor:  in.Cursor,
	}
	if err := q.validate(); err != nil {
		return toolErrorResult("preflight", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.Preflight(execCtx, engine.PreflightRequest{
		Target:         target,
		All:            in.All,
		Scope:          strings.TrimSpace(in.Scope),
		MediaTypes:     trimNonEmpty(in.MediaTypes),
		Codec:          strings.TrimSpace(in.Codec),
		Codecs:         trimNonEmpty(in.Codecs),
		Decoders:       trimNonEmpty(in.Decoders),
		HWAccels:       trimNonEmpty(in.HWAccels),
		Filters:        trimNonEmpty(in.Filters),
		Format:         strings.TrimSpace(in.Format),
		SubtitleMode:   strings.TrimSpace(in.SubtitleMode),
		SubtitleFormat: strings.TrimSpace(in.SubtitleFormat),
		Input:          strings.TrimSpace(in.Input),
		StatusFilters:  trimNonEmpty(in.StatusFilters),
		TagFilters:     trimNonEmpty(in.TagFilters),
		VerifyPlay:     in.VerifyPlay,
		SkipHardware:   in.SkipHardware,
		Refresh:        in.Refresh,
		NoCache:        in.NoCache,
	})
	if err != nil {
		return toolErrorResult("preflight", err)
	}
	return renderToolResult(q, data)
}

func validatePreflightInput(in PreflightInput) error {
	if err := in.validate(); err != nil {
		return err
	}
	for _, pair := range [][2]string{
		{"scope", in.Scope},
		{"codec", in.Codec},
		{"format", in.Format},
		{"subtitle_mode", in.SubtitleMode},
		{"subtitle_format", in.SubtitleFormat},
	} {
		if err := validateControlFree(pair[0], pair[1], maxMCPParamStrLen); err != nil {
			return err
		}
	}
	if err := validateLocalInputPath(in.Input); err != nil {
		return err
	}
	for _, sliceCheck := range []struct {
		name string
		vals []string
	}{
		{"media_types", in.MediaTypes},
		{"codecs", in.Codecs},
		{"decoders", in.Decoders},
		{"hwaccels", in.HWAccels},
		{"filters", in.Filters},
		{"status_filters", in.StatusFilters},
		{"tag_filters", in.TagFilters},
	} {
		if err := validateStringSlice(sliceCheck.name, sliceCheck.vals, maxMCPTargetItems, 256); err != nil {
			return err
		}
	}
	return nil
}

func trimNonEmpty(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
