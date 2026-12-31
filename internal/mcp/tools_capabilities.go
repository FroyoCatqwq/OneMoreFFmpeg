package mcp

import (
	"context"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities/checkargs"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// CapabilitiesListInput queries a single FFmpeg capability list kind.
type CapabilitiesListInput struct {
	Kind    string `json:"kind" jsonschema:"Capability list kind: encoders, decoders, codecs, filters, hwaccels, protocols, bsfs, formats, muxers, demuxers, devices, pix-fmts, layouts, sample-fmts, or buildconf"`
	Match   string `json:"match,omitempty" jsonschema:"Case-insensitive substring filter (and format alias lookup for formats)"`
	Flags   string `json:"flags,omitempty" jsonschema:"Comma-separated readable flag labels AND filter (e.g. Video,Hardware; Video,Software; Input; Output; 10bit; planar)"`
	NoCache bool   `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg and updating the cache"`
	Detail  string `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where   string `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter over capability items (e.g. hardware == 'hardware' or hwaccel == true)"`
	Limit   int    `json:"limit,omitempty" jsonschema:"Optional maximum number of items to return (recommended for large lists like filters or codecs)"`
	Cursor  string `json:"cursor,omitempty" jsonschema:"Optional pagination cursor from a previous response"`
	TargetInput
}

// CapabilitiesTopicInput queries structured help for a single FFmpeg topic.
type CapabilitiesTopicInput struct {
	Topic   string `json:"topic" jsonschema:"FFmpeg help topic such as encoder=libx264, decoder=h264, filter=scale, format=mp4, muxer=matroska, basic, long, or full"`
	Match   string `json:"match,omitempty" jsonschema:"Optional case-insensitive filter over topic options"`
	NoCache bool   `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg and updating the cache"`
	Detail  string `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where   string `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter"`
	TargetInput
}

// CapabilitiesCheckArgsInput validates one or more FFmpeg command strings.
type CapabilitiesCheckArgsInput struct {
	Commands      []string `json:"commands" jsonschema:"Non-empty list of 1 to 16 full or partial FFmpeg commands to validate (e.g. 'ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4')"`
	StaticOnly    bool     `json:"static_only,omitempty" jsonschema:"Run static capability/syntax analysis only without launching a live FFmpeg dry-run probe"`
	VerifyDecode  bool     `json:"verify_decode,omitempty" jsonschema:"After live dry-run encode succeeds, verify the muxed output can be decoded back via ffmpeg -i <tmp> -f null -"`
	ProbeSubtitle string   `json:"probe_subtitle,omitempty" jsonschema:"Synthetic probe subtitle track profile: auto (default), none, text, or bitmap"`
	Concurrency   int      `json:"concurrency,omitempty" jsonschema:"Maximum concurrent command checks (1 to 8)"`
	NoCache       bool     `json:"no_cache,omitempty" jsonschema:"Bypass capability caches during validation"`
	Refresh       bool     `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg capabilities and updating the cache"`
	Detail        string   `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where         string   `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter over check results"`
	Limit         int      `json:"limit,omitempty" jsonschema:"Optional maximum number of results to return"`
	Cursor        string   `json:"cursor,omitempty" jsonschema:"Optional pagination cursor from a previous response"`
	TargetInput
}

func (s *Server) registerCapabilitiesTools() {
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_list",
		Title:       "List FFmpeg Capabilities",
		Description: "Query one FFmpeg capability list (encoders, decoders, codecs, filters, hwaccels, formats, muxers, demuxers, pix-fmts, etc.) with readable flag labels and official ffmpeg.org links. Use match, flags, where, or limit to keep outputs concise.",
		Annotations: readOnlyAnnotations("List FFmpeg Capabilities", false),
	}, s.handleCapabilitiesList)

	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_topic",
		Title:       "Inspect FFmpeg Help Topic",
		Description: "Query structured options, default values, and documentation links for a single FFmpeg help topic (e.g. encoder=libx264, filter=scale, format=mp4, long).",
		Annotations: readOnlyAnnotations("Inspect FFmpeg Help Topic", false),
	}, s.handleCapabilitiesTopic)

	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_check_args",
		Title:       "Validate FFmpeg Command Arguments",
		Description: "Validate 1 to 16 full or partial FFmpeg commands via static capability analysis and sandboxed 2-frame dry-run probes. Side-effecting file-write flags, network protocols, and dangerous filter operators are automatically blocked.",
		Annotations: readOnlyAnnotations("Validate FFmpeg Command Arguments", false),
	}, s.handleCapabilitiesCheckArgs)
}

func (s *Server) handleCapabilitiesList(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in CapabilitiesListInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}
	for _, pair := range [][2]string{{"kind", in.Kind}, {"match", in.Match}, {"flags", in.Flags}} {
		if err := validateControlFree(pair[0], pair[1], maxMCPParamStrLen); err != nil {
			return toolErrorResult("capabilities", err)
		}
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, "kind is required (e.g. encoders, decoders, filters, formats)"))
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "capabilities "+kind)
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	q := renderQuery{
		Command: "capabilities",
		Detail:  in.Detail,
		Where:   in.Where,
		Limit:   in.Limit,
		Cursor:  in.Cursor,
	}
	if err := q.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.CapabilitiesList(execCtx, engine.CapabilitiesListRequest{
		Base: engine.CapabilitiesRequest{
			Target:  target,
			Refresh: in.Refresh,
			NoCache: in.NoCache,
		},
		Kind:        kind,
		Match:       strings.TrimSpace(in.Match),
		FlagsFilter: strings.TrimSpace(in.Flags),
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleCapabilitiesTopic(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in CapabilitiesTopicInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "capabilities topic")
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	for _, pair := range [][2]string{{"topic", in.Topic}, {"match", in.Match}} {
		if err := validateControlFree(pair[0], pair[1], maxMCPParamStrLen); err != nil {
			return toolErrorResult("capabilities", err)
		}
	}
	topic := strings.TrimSpace(in.Topic)
	if topic == "" {
		return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, "topic is required (e.g. encoder=libx264, format=mp4, filter=scale)"))
	}
	q := renderQuery{
		Command: "capabilities",
		Detail:  in.Detail,
		Where:   in.Where,
	}
	if err := q.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.CapabilitiesHelp(execCtx, engine.CapabilitiesHelpRequest{
		Base: engine.CapabilitiesRequest{
			Target:  target,
			Refresh: in.Refresh,
			NoCache: in.NoCache,
		},
		Topic: topic,
		Match: strings.TrimSpace(in.Match),
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleCapabilitiesCheckArgs(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in CapabilitiesCheckArgsInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "capabilities check-args")
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	if len(in.Commands) == 0 {
		return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, "commands must contain at least one FFmpeg command string"))
	}
	if err := validateStringSlice("commands", in.Commands, maxMCPCheckCommands, maxMCPParamStrLen); err != nil {
		return toolErrorResult("capabilities", err)
	}
	cleaned := make([]string, 0, len(in.Commands))
	for _, rawCmd := range in.Commands {
		trimmed := strings.TrimSpace(rawCmd)
		if trimmed == "" {
			return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, "commands entries must not be empty"))
		}
		cleaned = append(cleaned, trimmed)
	}
	if err := validateControlFree("probe_subtitle", in.ProbeSubtitle, 32); err != nil {
		return toolErrorResult("capabilities", err)
	}
	probeSubtitle, err := checkargs.NormalizeProbeSubtitle(in.ProbeSubtitle)
	if err != nil {
		return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, err.Error()))
	}
	concurrency := in.Concurrency
	if concurrency < 0 {
		return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, "concurrency must be non-negative"))
	}
	if concurrency > 8 {
		concurrency = 8
	}
	q := renderQuery{
		Command: "capabilities",
		Detail:  in.Detail,
		Where:   in.Where,
		Limit:   in.Limit,
		Cursor:  in.Cursor,
	}
	if err := q.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.CapabilitiesCheckArgs(execCtx, engine.CapabilitiesCheckArgsRequest{
		Base: engine.CapabilitiesRequest{
			Target:  target,
			Refresh: in.Refresh,
			NoCache: in.NoCache,
		},
		Commands: cleaned,
		Options: capabilities.CheckArgsOptions{
			StaticOnly:    in.StaticOnly,
			VerifyDecode:  in.VerifyDecode && !in.StaticOnly,
			ProbeSubtitle: probeSubtitle,
			Concurrency:   concurrency,
		},
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}
