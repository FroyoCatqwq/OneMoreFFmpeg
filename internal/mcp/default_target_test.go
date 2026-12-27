package mcp_test

import (
	"context"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	appmcp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/mcp"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMCPServerDefaultTargetInjectionAndOverride(t *testing.T) {
	stub := enginetest.NewStub()
	var capTargets []engine.TargetSpec
	var valTargets []engine.TargetSpec
	var pfTargets []engine.TargetSpec

	stub.OnCapabilitiesList = func(_ context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
		capTargets = append(capTargets, req.Base.Target)
		return model.CapabilityListData{
			Schema:  model.CapabilityListSchema,
			Kind:    req.Kind,
			Entries: []model.CapabilityEntry{{Name: "libx264", Flags: "Video"}},
		}, nil
	}
	stub.OnValidate = func(_ context.Context, req engine.ValidateRequest) (engine.ValidateResult, error) {
		valTargets = append(valTargets, req.Target)
		return engine.ValidateResult{
			Report: model.ValidateData{Schema: model.ValidateSchema, InstallationID: "inst-1", Status: "healthy", Usable: true},
		}, nil
	}
	stub.OnPreflight = func(_ context.Context, req engine.PreflightRequest) (model.PreflightData, error) {
		pfTargets = append(pfTargets, req.Target)
		return model.PreflightData{
			Schema:         model.PreflightSchema,
			InstallationID: "inst-1",
			Scope:          "auto",
		}.Normalize(), nil
	}

	// Mutually exclusive default target fails fast.
	_, err := appmcp.NewServer(appmcp.Config{
		Engine:        stub,
		Version:       stub.BuildInfo(),
		DefaultTarget: engine.DefaultTarget{Dir: "/a", FromEnv: true},
	})
	require.Error(t, err)

	srv, err := appmcp.NewServer(appmcp.Config{
		Engine:        stub,
		Version:       stub.BuildInfo(),
		DefaultTarget: engine.DefaultTarget{FFmpegPath: "/srv/default/ffmpeg"},
	})
	require.NoError(t, err)

	serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
	serverSession, err := srv.MCPServer().Connect(t.Context(), serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })

	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "mcp-default-target-test", Version: "1.0"}, nil)
	session, err := client.Connect(t.Context(), clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	// 1. Omitted target arguments inherit server DefaultTarget across validate, capabilities_list, preflight.
	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_capabilities_list",
		Arguments: map[string]any{"kind": "encoders"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	res, err = session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_validate",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	res, err = session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_preflight",
		Arguments: map[string]any{"codec": "libx264"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	// 2. Explicit per-call dir overrides server DefaultTarget.
	res, err = session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_capabilities_list",
		Arguments: map[string]any{"kind": "encoders", "dir": "/override/dir"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	require.Len(t, capTargets, 2)
	assert.Equal(t, "/srv/default/ffmpeg", capTargets[0].FFmpegPath)
	assert.Empty(t, capTargets[0].Dir)
	assert.Equal(t, "/override/dir", capTargets[1].Dir)
	assert.Empty(t, capTargets[1].FFmpegPath)

	require.Len(t, valTargets, 1)
	assert.Equal(t, "/srv/default/ffmpeg", valTargets[0].FFmpegPath)
	require.Len(t, pfTargets, 1)
	assert.Equal(t, "/srv/default/ffmpeg", pfTargets[0].FFmpegPath)
}
