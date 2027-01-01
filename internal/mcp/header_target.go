package mcp

import (
	"fmt"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// HeaderDefaultFFmpeg overrides the default ffmpeg binary path for a single
	// MCP Streamable HTTP tool call when tool arguments omit explicit target selectors.
	HeaderDefaultFFmpeg = rpcclient.HeaderDefaultFFmpeg
	// HeaderDefaultDir overrides the default FFmpeg directory for a single MCP
	// Streamable HTTP tool call when tool arguments omit explicit target selectors.
	HeaderDefaultDir = rpcclient.HeaderDefaultDir
	// HeaderDefaultInstallationID overrides the default installation ID for a
	// single MCP Streamable HTTP tool call when tool arguments omit explicit selectors.
	HeaderDefaultInstallationID = rpcclient.HeaderDefaultInstallationID
)

// parseHeaderDefaultTarget extracts and validates optional per-request default
// target override headers carried on req.Extra.Header (MCP Streamable HTTP).
// It rejects duplicate conflicting values and mutually exclusive headers with
// OMF-E7001, and rejects control characters, UNC paths, and remote URL schemes
// with OMF-E1001.
func parseHeaderDefaultTarget(req *sdkmcp.CallToolRequest) (engine.DefaultTarget, error) {
	if req == nil || req.Extra == nil || len(req.Extra.Header) == 0 {
		return engine.DefaultTarget{}, nil
	}

	ffmpegPath, err := singleNonConflictingHeader(HeaderDefaultFFmpeg, req.Extra.Header.Values(HeaderDefaultFFmpeg))
	if err != nil {
		return engine.DefaultTarget{}, err
	}
	dirPath, err := singleNonConflictingHeader(HeaderDefaultDir, req.Extra.Header.Values(HeaderDefaultDir))
	if err != nil {
		return engine.DefaultTarget{}, err
	}
	instID, err := singleNonConflictingHeader(HeaderDefaultInstallationID, req.Extra.Header.Values(HeaderDefaultInstallationID))
	if err != nil {
		return engine.DefaultTarget{}, err
	}

	if err := validateLocalTargetPath(HeaderDefaultFFmpeg, ffmpegPath); err != nil {
		return engine.DefaultTarget{}, err
	}
	if err := validateLocalTargetPath(HeaderDefaultDir, dirPath); err != nil {
		return engine.DefaultTarget{}, err
	}
	if err := validateControlFree(HeaderDefaultInstallationID, instID, maxMCPParamStrLen); err != nil {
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
		return engine.DefaultTarget{}, apperrors.New(apperrors.E7001,
			"use at most one of X-OMF-Default-FFmpeg, X-OMF-Default-Dir, or X-OMF-Default-Installation-Id")
	}

	return engine.DefaultTarget{
		InstallationID: instID,
		Dir:            dirPath,
		FFmpegPath:     ffmpegPath,
	}, nil
}

func singleNonConflictingHeader(name string, values []string) (string, error) {
	chosen := ""
	for _, raw := range values {
		if err := validateControlFree(name, raw, maxMCPParamStrLen); err != nil {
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
			return "", apperrors.New(apperrors.E7001,
				fmt.Sprintf("conflicting duplicate HTTP header %s", name))
		}
	}
	return chosen, nil
}

// resolveTargetSpec applies three-tier target resolution for MCP tools:
//  1. Explicit per-call tool arguments (TargetInput)
//  2. Per-request HTTP headers (X-OMF-Default-*)
//  3. Server-level default target (--default-* / OMF_DEFAULT_*)
//
// Invalid or mutually exclusive HTTP headers always fail fast even when tool
// arguments specify an explicit target, preventing silent misconfiguration.
func (s *Server) resolveTargetSpec(req *sdkmcp.CallToolRequest, in TargetInput, commandLabel string) (engine.TargetSpec, error) {
	hdrTarget, err := parseHeaderDefaultTarget(req)
	if err != nil {
		return engine.TargetSpec{}, err
	}
	spec := in.toTargetSpec(commandLabel)
	if !hdrTarget.IsZero() {
		spec = hdrTarget.ApplyTo(spec, "", nil)
	}
	return s.defaultTarget.ApplyTo(spec, "", nil), nil
}
