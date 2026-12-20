package mcp

import (
	"context"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// DetectInput configures read-only FFmpeg installation discovery.
type DetectInput struct {
	Dir        string `json:"dir,omitempty" jsonschema:"Optional explicit directory or ffmpeg executable path to probe"`
	NoPath     bool   `json:"no_path,omitempty" jsonschema:"Skip searching PATH entries"`
	NoEnv      bool   `json:"no_env,omitempty" jsonschema:"Skip ONE_MORE_FFMPEG_DIR and FFMPEG_DIR environment variables"`
	NoCommon   bool   `json:"no_common,omitempty" jsonschema:"Skip standard OS install directories"`
	NoValidate bool   `json:"no_validate,omitempty" jsonschema:"Skip running ffmpeg validation probes on discovered binaries"`
	Detail     string `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where      string `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter (e.g. status == 'healthy')"`
	Limit      int    `json:"limit,omitempty" jsonschema:"Optional maximum number of installations to return"`
	Cursor     string `json:"cursor,omitempty" jsonschema:"Optional pagination cursor from a previous response"`
}

// HardwareInput configures host CPU/SIMD, GPU, and runtime probing.
type HardwareInput struct {
	IncludeVirtual   bool   `json:"include_virtual,omitempty" jsonschema:"Include software/virtual GPU adapters such as Microsoft Basic Render Driver or llvmpipe"`
	SkipRuntimeProbe bool   `json:"skip_runtime_probe,omitempty" jsonschema:"Skip dynamic NVML, CUDA, VAAPI, and Vulkan shared-library runtime probes"`
	Detail           string `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where            string `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter over GPUs (e.g. vendor == 'nvidia')"`
	Limit            int    `json:"limit,omitempty" jsonschema:"Optional maximum number of GPUs to return"`
	Cursor           string `json:"cursor,omitempty" jsonschema:"Optional pagination cursor from a previous response"`
}

// DoctorInput configures read-only health diagnostics.
type DoctorInput struct {
	Strict bool   `json:"strict,omitempty" jsonschema:"When true, return an error result (OMF-E6006) if any health check fails"`
	Detail string `json:"detail,omitempty" jsonschema:"Output detail level: compact (default), standard, or full"`
	Where  string `json:"where,omitempty" jsonschema:"Optional expr-lang predicate filter over checks (e.g. ok == false)"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Optional maximum number of checks to return"`
	Cursor string `json:"cursor,omitempty" jsonschema:"Optional pagination cursor from a previous response"`
}

func (s *Server) registerCoreTools() {
	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_detect",
		Title:       "Detect FFmpeg Installations",
		Description: "Discover FFmpeg installations across PATH, managed OneMoreFFmpeg installs, environment variables, and common directories (read-only; never scans arbitrary disks or network mounts).",
		Annotations: readOnlyAnnotations("Detect FFmpeg Installations", false),
	}, s.handleDetect)

	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_hardware_profile",
		Title:       "Inspect Host Hardware Profile",
		Description: "Probe host OS, CPU/SIMD instruction sets, memory, discrete/integrated GPUs, Linux render-node permissions, and dynamic NVML/CUDA/VAAPI/Vulkan acceleration runtimes.",
		Annotations: readOnlyAnnotations("Inspect Host Hardware Profile", false),
	}, s.handleHardware)

	sdkmcp.AddTool(s.sdk, &sdkmcp.Tool{
		Name:        "ffmpeg_doctor",
		Title:       "Run FFmpeg Environment Diagnostics",
		Description: "Run read-only diagnostics on managed FFmpeg installations, current symlink/junction pointer, PATH configuration, and runtime baseline.",
		Annotations: readOnlyAnnotations("Run FFmpeg Environment Diagnostics", false),
	}, s.handleDoctor)
}

func (s *Server) handleDetect(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in DetectInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	if err := validateControlFree("dir", in.Dir, maxMCPParamStrLen); err != nil {
		return toolErrorResult("detect", err)
	}
	q := renderQuery{
		Command: "detect",
		Detail:  in.Detail,
		Where:   in.Where,
		Limit:   in.Limit,
		Cursor:  in.Cursor,
	}
	if err := q.validate(); err != nil {
		return toolErrorResult("detect", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.Detect(execCtx, engine.DetectRequest{
		Options: detect.Options{
			Dir:        strings.TrimSpace(in.Dir),
			NoPath:     in.NoPath,
			NoEnv:      in.NoEnv,
			NoCommon:   in.NoCommon,
			NoValidate: in.NoValidate,
		},
	})
	if err != nil {
		return toolErrorResult("detect", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleHardware(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in HardwareInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	q := renderQuery{
		Command: "hardware",
		Detail:  in.Detail,
		Where:   in.Where,
		Limit:   in.Limit,
		Cursor:  in.Cursor,
	}
	if err := q.validate(); err != nil {
		return toolErrorResult("hardware", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.Hardware(execCtx, engine.HardwareRequest{
		IncludeVirtual:   in.IncludeVirtual,
		SkipRuntimeProbe: in.SkipRuntimeProbe,
	})
	if err != nil {
		return toolErrorResult("hardware", err)
	}
	return renderToolResult(q, data)
}

func (s *Server) handleDoctor(
	ctx context.Context,
	_ *sdkmcp.CallToolRequest,
	in DoctorInput,
) (*sdkmcp.CallToolResult, map[string]any, error) {
	q := renderQuery{
		Command: "doctor",
		Detail:  in.Detail,
		Where:   in.Where,
		Limit:   in.Limit,
		Cursor:  in.Cursor,
	}
	if err := q.validate(); err != nil {
		return toolErrorResult("doctor", err)
	}

	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.Doctor(execCtx, engine.DoctorRequest{
		Strict: in.Strict,
	})
	if err != nil {
		return toolErrorResult("doctor", err)
	}
	return renderToolResult(q, data)
}
