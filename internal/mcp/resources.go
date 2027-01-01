package mcp

import (
	"bytes"
	"context"
	"encoding/json/v2"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	resourceServerInfoURI      = "omf://server/info"
	resourceHardwareProfileURI = "omf://hardware/profile"
	resourceDoctorStatusURI    = "omf://doctor/status"
)

func (s *Server) registerReadOnlyResources() {
	s.sdk.AddResource(&sdkmcp.Resource{
		URI:         resourceServerInfoURI,
		Name:        "omf-server-info",
		Title:       "OneMoreFFmpeg MCP Server & SIMD Metadata",
		Description: "Read-only metadata describing OneMoreFFmpeg version, mandatory SIMD baseline, active vector kernels, and MCP read-only tool count.",
		MIMEType:    "application/json",
	}, s.handleServerInfoResource)

	s.sdk.AddResource(&sdkmcp.Resource{
		URI:         resourceHardwareProfileURI,
		Name:        "omf-hardware-profile",
		Title:       "Host Hardware & GPU Profile (Compact)",
		Description: "Live compact OneMoreFFmpeg Data Contract v2 hardware profile (CPU/SIMD, RAM, GPUs, acceleration runtimes).",
		MIMEType:    "application/json",
	}, s.handleHardwareResource)

	s.sdk.AddResource(&sdkmcp.Resource{
		URI:         resourceDoctorStatusURI,
		Name:        "omf-doctor-status",
		Title:       "FFmpeg Environment & SIMD Doctor Status (Compact)",
		Description: "Live compact OneMoreFFmpeg Data Contract v2 environment and SIMD health diagnostics.",
		MIMEType:    "application/json",
	}, s.handleDoctorResource)
}

func (s *Server) handleServerInfoResource(ctx context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	ver, err := s.eng.Version(execCtx)
	if err != nil {
		return nil, err
	}
	prof := simd.ActiveProfile()
	doc := map[string]any{
		"name":                      ver.Name,
		"version":                   ver.Version,
		"go_version":                ver.GoVersion,
		"os":                        ver.OS,
		"arch":                      ver.Arch,
		"read_only":                 true,
		"tool_count":                14,
		"resource_count":            3,
		"header_target_headers":     []string{HeaderDefaultFFmpeg, HeaderDefaultDir, HeaderDefaultInstallationID},
		"rpc_protocol":              "omf.rpc/v2",
		"simd_baseline":             prof.Baseline,
		"simd_profile":              prof,
		"default_target_configured": !s.defaultTarget.IsZero(),
		"default_target_kind":       s.defaultTarget.Kind(),
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return textResourceResult(req.Params.URI, string(raw)), nil
}

func (s *Server) handleHardwareResource(ctx context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.Hardware(execCtx, engine.HardwareRequest{})
	if err != nil {
		return nil, err
	}
	text, err := renderCompactResourceJSON("hardware", data)
	if err != nil {
		return nil, err
	}
	return textResourceResult(req.Params.URI, text), nil
}

func (s *Server) handleDoctorResource(ctx context.Context, req *sdkmcp.ReadResourceRequest) (*sdkmcp.ReadResourceResult, error) {
	execCtx, cancel := s.withRequestTimeout(ctx)
	defer cancel()

	data, err := s.eng.Doctor(execCtx, engine.DoctorRequest{})
	if err != nil {
		return nil, err
	}
	text, err := renderCompactResourceJSON("doctor", data)
	if err != nil {
		return nil, err
	}
	return textResourceResult(req.Params.URI, text), nil
}

func renderCompactResourceJSON(command string, data any) (string, error) {
	env, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
		Command:   command,
		Data:      data,
		Format:    contractv2.FormatJSON,
		Detail:    string(contractv2.DetailCompact),
		DetailSet: true,
	})
	if err != nil {
		return "", err
	}
	raw, err := contractv2.Encode(contractv2.FormatJSON, env)
	if err != nil {
		return "", err
	}
	return string(bytes.TrimSpace(raw)), nil
}

func textResourceResult(uri, text string) *sdkmcp.ReadResourceResult {
	return &sdkmcp.ReadResourceResult{
		Contents: []*sdkmcp.ResourceContents{
			{
				URI:      uri,
				MIMEType: "application/json",
				Text:     text,
			},
		},
	}
}
