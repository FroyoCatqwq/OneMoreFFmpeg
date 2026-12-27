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

// CapabilitiesCommonArgsInput queries FFmpeg CLI argument definitions and aliases.
type CapabilitiesCommonArgsInput struct {
	Arg        string `json:"arg" jsonschema:"FFmpeg CLI argument with leading '-' or bracket list (e.g. '-crf', '-c:v', or '[-bufsize|-crf]')"`
	ScopeTopic string `json:"scope_topic,omitempty" jsonschema:"Optional FFmpeg help topic scope for encoder/muxer private AVOptions (e.g. 'encoder=libx264')"`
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
	NoCache    bool     `json:"no_cache,omitempty" jsonschema:"Bypass both L1 memory and L2 disk cache"`
	Refresh    bool     `json:"refresh,omitempty" jsonschema:"Force re-probing FFmpeg and updating the cache"`
	Detail     string   `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where      string   `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter"`
	TargetInput
}

func (s *Server) registerCapabilitiesExtendedTools() {
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_capabilities_common_args",
		Title:       "Look Up FFmpeg CLI Arguments",
		Description: "Look up definitions, stream specifiers, aliases, and official documentation links for one or more FFmpeg CLI arguments (e.g. -crf, -c:v, [-bufsize|-crf]).",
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

func (s *Server) handleCapabilitiesCommonArgs(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in CapabilitiesCommonArgsInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}
	for _, pair := range [][2]string{{"arg", in.Arg}, {"scope_topic", in.ScopeTopic}} {
		if err := validateControlFree(pair[0], pair[1], maxMCPParamStrLen); err != nil {
			return toolErrorResult("capabilities", err)
		}
	}
	rawArg := strings.TrimSpace(in.Arg)
	if rawArg == "" {
		return toolErrorResult("capabilities", apperrors.New(apperrors.E1001, "arg is required (e.g. -crf or [-bufsize|-crf])"))
	}
	q := renderQuery{Command: "capabilities", Detail: in.Detail, Where: in.Where}
	if err := q.validate(); err != nil {
		return toolErrorResult("capabilities", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.CapabilitiesCommonArg(execCtx, engine.CapabilitiesCommonArgRequest{
		Base: engine.CapabilitiesRequest{
			Target:  s.targetSpec(in.TargetInput, "capabilities common-args"),
			Refresh: in.Refresh,
			NoCache: in.NoCache,
		},
		RawArg:     rawArg,
		ScopeTopic: strings.TrimSpace(in.ScopeTopic),
	})
	if err != nil {
		return toolErrorResult("capabilities", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleCapabilitiesInspect(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in CapabilitiesInspectInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := in.validate(); err != nil {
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
			Target:  s.targetSpec(in.TargetInput, "capabilities inspect"),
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
	_ *sdkmcp.CallToolRequest,
	in CapabilitiesBatchInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	specs, err := validateAndBuildMCPBatchSpecs(in)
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
			Target:  s.targetSpec(in.TargetInput, "capabilities batch"),
			Refresh: in.Refresh,
			NoCache: in.NoCache,
		},
		Specs: specs,
		Options: capabilities.BatchOptions{
			Match:    strings.TrimSpace(in.Match),
			Flags:    strings.TrimSpace(in.Flags),
			FailFast: in.FailFast,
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
