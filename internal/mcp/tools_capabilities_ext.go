package mcp

import (
	"context"
	"fmt"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// CapabilitiesOptionsInput queries common FFmpeg CLI options (basic, long, or full).
type CapabilitiesOptionsInput struct {
	Scope   string `json:"scope,omitempty" jsonschema:"Option scope: basic, long (default), or full"`
	Match   string `json:"match,omitempty" jsonschema:"Optional case-insensitive filter over options"`
	NoCache bool   `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg and updating the cache"`
	Detail  string `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where   string `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter"`
	TargetInput
}

// CapabilitiesProfileInput queries the lightweight aggregated FFmpeg build profile.
type CapabilitiesProfileInput struct {
	NoCache bool   `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh bool   `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg and updating the cache"`
	Detail  string `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where   string `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter"`
	TargetInput
}

// CapabilitiesCommonArgsInput queries FFmpeg CLI argument definitions and aliases.
type CapabilitiesCommonArgsInput struct {
	Arg        string `json:"arg,omitempty" jsonschema:"FFmpeg CLI argument or bracket list (e.g. '-crf', '-c:v', '[-bufsize|-crf]'). May be omitted when scope_topic is set to list all options in that scope."`
	ScopeTopic string `json:"scope_topic,omitempty" jsonschema:"Optional FFmpeg help topic or bare component name (e.g. 'encoder=libx264', 'libx264', 'flv', 'scale', 'h264_metadata')"`
	NoCache    bool   `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh    bool   `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg and updating the cache"`
	Detail     string `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where      string `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter"`
	TargetInput
}

// CapabilitiesInspectInput parses compound FFmpeg argument and filtergraph expressions.
type CapabilitiesInspectInput struct {
	Args    []string `json:"args" jsonschema:"Non-empty list of FFmpeg argument tokens to inspect (e.g. ['-c:v', 'libx264', '-vf', 'yadif,crop=640:480'])"`
	NoCache bool     `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh bool     `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg and updating the cache"`
	Detail  string   `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where   string   `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter"`
	TargetInput
}

// CapabilitiesBatchInput runs multiple FFmpeg capability queries concurrently in one call.
type CapabilitiesBatchInput struct {
	Queries    []string `json:"queries,omitempty" jsonschema:"Positional or prefixed batch queries (e.g. ['encoders,decoders', 'encoder=libx264', 'common-args:-crf'])"`
	Lists      []string `json:"lists,omitempty" jsonschema:"Capability list kinds to fetch (e.g. ['encoders', 'formats'])"`
	Topics     []string `json:"topics,omitempty" jsonschema:"Help topics to fetch (e.g. ['encoder=libx264', 'filter=scale'])"`
	Options    []string `json:"options,omitempty" jsonschema:"Common CLI option scopes to fetch: basic, long, or full"`
	CommonArgs []string `json:"common_args,omitempty" jsonschema:"Common-args expressions to look up (e.g. ['-crf', '[-bufsize|-crf]'])"`
	Inspect    []string `json:"inspect,omitempty" jsonschema:"Compound argument/filtergraph expressions to inspect"`
	All        bool     `json:"all,omitempty" jsonschema:"Include the full 19-item capability set probe in the batch"`
	Match      string   `json:"match,omitempty" jsonschema:"Optional case-insensitive substring filter applied across batch items"`
	Flags      string   `json:"flags,omitempty" jsonschema:"Optional comma-separated readable flag labels AND filter for list items"`
	FailFast   bool     `json:"fail_fast,omitempty" jsonschema:"Abort batch on the first failing item instead of collecting per-item errors"`
	CountOnly  bool     `json:"count_only,omitempty" jsonschema:"For list items, return only entry/hardware counts and omit individual entry rows"`
	NoCache    bool     `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh    bool     `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg and updating the cache"`
	Detail     string   `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where      string   `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter"`
	TargetInput
}

func (s *Server) registerCapabilitiesExtendedTools() {
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_options",
		Title:       "List Common FFmpeg CLI Options",
		Description: "Query FFmpeg common CLI options for scope 'basic', 'long' (default), or 'full' with optional substring filtering.",
		Annotations: readOnlyAnnotations("List Common FFmpeg CLI Options", false),
	}, s.handleCapabilitiesOptions)

	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_profile",
		Title:       "Inspect Lightweight FFmpeg Capability Profile",
		Description: "Return a single-call aggregated build profile with FFmpeg version, fingerprint, all 15 capability list counts, hardware encoder/decoder/filter availability, and hwaccels.",
		Annotations: readOnlyAnnotations("Inspect Lightweight FFmpeg Capability Profile", false),
	}, s.handleCapabilitiesProfile)

	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_common_args",
		Title:       "Look Up FFmpeg CLI Arguments",
		Description: "Look up definitions, stream specifiers, aliases, and official documentation links for FFmpeg CLI arguments (e.g. -crf, -c:v, [-bufsize|-crf]), or pass a qualified/bare scope_topic (e.g. libx264, flv, scale, h264_metadata) with optional arg.",
		Annotations: readOnlyAnnotations("Look Up FFmpeg CLI Arguments", false),
	}, s.handleCapabilitiesCommonArgs)

	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_inspect",
		Title:       "Inspect Compound FFmpeg Arguments & Filtergraphs",
		Description: "Parse and analyze compound FFmpeg argument expressions and filter chains (e.g. ['-c:v', 'libx264', '-vf', 'yadif,crop=640:480']) against the installed FFmpeg capabilities.",
		Annotations: readOnlyAnnotations("Inspect Compound FFmpeg Arguments & Filtergraphs", false),
	}, s.handleCapabilitiesInspect)

	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_batch",
		Title:       "Batch Query Multiple FFmpeg Capabilities",
		Description: "Execute up to 32 FFmpeg capability queries (lists, topics, options, common-args, inspect, or all) concurrently in a single tool call to minimize round-trips.",
		Annotations: readOnlyAnnotations("Batch Query Multiple FFmpeg Capabilities", false),
	}, s.handleCapabilitiesBatch)
}

func (s *Server) handleCapabilitiesOptions(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in CapabilitiesOptionsInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "capabilities options")
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	for _, pair := range [][2]string{{"scope", in.Scope}, {"match", in.Match}} {
		if err := validateControlFree(pair[0], pair[1], maxMCPParamStrLen); err != nil {
			return toolErrorResult("capabilities", err)
		}
	}
	scope := strings.TrimSpace(in.Scope)
	if scope == "" {
		scope = "long"
	}
	norm := capabilities.NormalizeHelpTopic(scope)
	switch norm {
	case "basic", "long", "full":
	default:
		return toolErrorResult("capabilities", apperrors.New(apperrors.E2005, "scope must be basic, long, or full"))
	}
	q := renderQuery{Command: "capabilities", Detail: in.Detail, Where: in.Where}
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
		Topic: norm,
		Match: strings.TrimSpace(in.Match),
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleCapabilitiesProfile(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in CapabilitiesProfileInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "capabilities profile")
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	q := renderQuery{Command: "capabilities", Detail: in.Detail, Where: in.Where}
	if err := q.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.CapabilitiesProfile(execCtx, engine.CapabilitiesRequest{
		Target:  target,
		Refresh: in.Refresh,
		NoCache: in.NoCache,
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleCapabilitiesCommonArgs(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in CapabilitiesCommonArgsInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "capabilities common-args")
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	for _, pair := range [][2]string{{"arg", in.Arg}, {"scope_topic", in.ScopeTopic}} {
		if err := validateControlFree(pair[0], pair[1], maxMCPParamStrLen); err != nil {
			return toolErrorResult("capabilities", err)
		}
	}
	rawArg := strings.TrimSpace(in.Arg)
	scopeTopic := strings.TrimSpace(in.ScopeTopic)
	if rawArg == "" && scopeTopic == "" {
		return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, "arg or scope_topic is required (e.g. arg='-crf' or scope_topic='libx264')"))
	}
	q := renderQuery{Command: "capabilities", Detail: in.Detail, Where: in.Where}
	if err := q.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.CapabilitiesCommonArg(execCtx, engine.CapabilitiesCommonArgRequest{
		Base: engine.CapabilitiesRequest{
			Target:  target,
			Refresh: in.Refresh,
			NoCache: in.NoCache,
		},
		RawArg:     rawArg,
		ScopeTopic: scopeTopic,
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleCapabilitiesInspect(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in CapabilitiesInspectInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "capabilities inspect")
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	if len(in.Args) == 0 {
		return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, "args must contain at least one FFmpeg expression token"))
	}
	if err := validateStringSlice("args", in.Args, maxMCPInspectArgs, maxMCPParamStrLen); err != nil {
		return toolErrorResult("capabilities", err)
	}
	q := renderQuery{Command: "capabilities", Detail: in.Detail, Where: in.Where}
	if err := q.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.CapabilitiesInspect(execCtx, engine.CapabilitiesInspectRequest{
		Base: engine.CapabilitiesRequest{
			Target:  target,
			Refresh: in.Refresh,
			NoCache: in.NoCache,
		},
		Args: append([]string(nil), in.Args...),
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleCapabilitiesBatch(
	ctx context.Context,
	req *sdkmcp.CallToolRequest,
	in CapabilitiesBatchInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	specs, err := validateAndBuildMCPBatchSpecs(in)
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	target, err := s.resolveTargetSpec(req, in.TargetInput, "capabilities batch")
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	q := renderQuery{Command: "capabilities", Detail: in.Detail, Where: in.Where}
	if err := q.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.CapabilitiesBatch(execCtx, engine.CapabilitiesBatchRequest{
		Base: engine.CapabilitiesRequest{
			Target:  target,
			Refresh: in.Refresh,
			NoCache: in.NoCache,
		},
		Specs: specs,
		Options: capabilities.BatchOptions{
			Match:     strings.TrimSpace(in.Match),
			Flags:     strings.TrimSpace(in.Flags),
			FailFast:  in.FailFast,
			CountOnly: in.CountOnly,
		},
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}

func validateAndBuildMCPBatchSpecs(in CapabilitiesBatchInput) ([]capabilities.BatchSpec, error) {
	if err := in.validate(); err != nil {
		return nil, err
	}
	for _, pair := range [][2]string{{"match", in.Match}, {"flags", in.Flags}} {
		if err := validateControlFree(pair[0], pair[1], maxMCPParamStrLen); err != nil {
			return nil, err
		}
	}
	for _, sl := range []struct {
		name string
		vals []string
	}{
		{"queries", in.Queries},
		{"lists", in.Lists},
		{"topics", in.Topics},
		{"options", in.Options},
		{"common_args", in.CommonArgs},
		{"inspect", in.Inspect},
	} {
		if err := validateStringSlice(sl.name, sl.vals, maxMCPBatchItems, maxMCPParamStrLen); err != nil {
			return nil, err
		}
	}

	var specs []capabilities.BatchSpec
	if in.All {
		specs = append(specs, capabilities.BatchSpec{Query: "all", Kind: "all", Target: "all"})
	}
	for _, raw := range in.Lists {
		items, err := capabilities.ParseBatchListSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range in.Topics {
		items, err := capabilities.ParseBatchTopicSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range in.Options {
		items, err := capabilities.ParseBatchOptionsSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range in.CommonArgs {
		items, err := capabilities.ParseBatchCommonArgsSpec(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range in.Inspect {
		items, err := capabilities.ParseBatchInspectSpec(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	if len(in.Queries) > 0 {
		items, err := capabilities.ParseBatchSpecs(in.Queries)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	if len(specs) == 0 {
		return nil, apperrors.New(apperrors.E1001, "at least one batch query is required (queries, lists, topics, options, common_args, inspect, or all)")
	}
	if len(specs) > maxMCPBatchItems {
		return nil, apperrors.New(apperrors.E1001, fmt.Sprintf("batch exceeds maximum expanded queries (%d)", maxMCPBatchItems))
	}
	return specs, nil
}
