package mcp_test

import (
	"context"
	"encoding/json"
	"testing"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	appmcp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/mcp"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func connectTestSession(t *testing.T, eng engine.Service) *sdkmcp.ClientSession {
	t.Helper()
	srv, err := appmcp.NewServer(appmcp.Config{
		Engine:  eng,
		Version: eng.BuildInfo(),
	})
	require.NoError(t, err)

	serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
	serverSession, err := srv.MCPServer().Connect(t.Context(), serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = serverSession.Close()
	})

	client := sdkmcp.NewClient(&sdkmcp.Implementation{
		Name:    "omf-mcp-test-client",
		Version: "1.0.0",
	}, nil)
	clientSession, err := client.Connect(t.Context(), clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = clientSession.Close()
	})
	return clientSession
}

func decodeToolEnvelope(t *testing.T, res *sdkmcp.CallToolResult) map[string]any {
	t.Helper()
	require.NotNil(t, res)
	require.NotEmpty(t, res.Content)
	tc, ok := res.Content[0].(*sdkmcp.TextContent)
	require.True(t, ok, "expected TextContent, got %T", res.Content[0])
	var env map[string]any
	require.NoError(t, json.Unmarshal([]byte(tc.Text), &env))
	return env
}

func TestListToolsAreStrictlyReadOnly(t *testing.T) {
	stub := enginetest.NewStub()
	session := connectTestSession(t, stub)

	listRes, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)

	expected := map[string]bool{
		"ffmpeg_version":                  false,
		"ffmpeg_detect":                   false,
		"ffmpeg_validate":                 false,
		"ffmpeg_hardware_profile":         false,
		"ffmpeg_doctor":                   false,
		"ffmpeg_capabilities_list":        false,
		"ffmpeg_capabilities_topic":       false,
		"ffmpeg_capabilities_options":     false,
		"ffmpeg_capabilities_profile":     false,
		"ffmpeg_capabilities_common_args": false,
		"ffmpeg_capabilities_inspect":     false,
		"ffmpeg_capabilities_batch":       false,
		"ffmpeg_capabilities_check_args":  false,
		"ffmpeg_preflight":                false,
	}
	require.Len(t, listRes.Tools, len(expected))

	for _, tool := range listRes.Tools {
		_, ok := expected[tool.Name]
		require.True(t, ok, "unexpected tool registered: %s", tool.Name)
		expected[tool.Name] = true

		require.NotEmpty(t, tool.Description)
		require.NotNil(t, tool.InputSchema)
		require.NotNil(t, tool.Annotations, "tool %s missing annotations", tool.Name)
		assert.True(t, tool.Annotations.ReadOnlyHint, "tool %s must be ReadOnlyHint=true", tool.Name)
		assert.True(t, tool.Annotations.IdempotentHint, "tool %s must be IdempotentHint=true", tool.Name)
		require.NotNil(t, tool.Annotations.DestructiveHint)
		assert.False(t, *tool.Annotations.DestructiveHint, "tool %s must be DestructiveHint=false", tool.Name)
		require.NotNil(t, tool.Annotations.OpenWorldHint)
		assert.False(t, *tool.Annotations.OpenWorldHint, "tool %s must be OpenWorldHint=false", tool.Name)
	}
	for name, seen := range expected {
		assert.True(t, seen, "missing expected tool %s", name)
	}
}

func TestAllTwelveToolsOverInMemoryTransport(t *testing.T) {
	stub := enginetest.NewStub()
	stub.OnCapabilitiesList = func(_ context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
		return model.CapabilityListData{
			Schema:         model.CapabilityListSchema,
			InstallationID: "inst-stub-1",
			Kind:           req.Kind,
			Entries: []model.CapabilityEntry{
				{Name: "libx264", Flags: "V....D", Description: "H.264 encoder"},
				{Name: "aac", Flags: "A....D", Description: "AAC encoder"},
			},
		}, nil
	}
	stub.OnCapabilitiesHelp = func(_ context.Context, req engine.CapabilitiesHelpRequest) (model.CapabilityHelpData, error) {
		return model.CapabilityHelpData{
			Schema:         model.CapabilityHelpSchema,
			InstallationID: "inst-stub-1",
			Topic:          req.Topic,
			Found:          true,
			Options: []model.HelpOption{
				{Name: "crf", Type: "float", Description: "Select the quality for constant quality mode"},
			},
		}, nil
	}
	stub.OnCapabilitiesCommonArg = func(_ context.Context, req engine.CapabilitiesCommonArgRequest) (model.CapabilityHelpData, error) {
		return model.CapabilityHelpData{
			Schema:         model.CapabilityHelpSchema,
			InstallationID: "inst-stub-1",
			Topic:          "common-args:" + req.RawArg,
			Found:          true,
			Options: []model.HelpOption{
				{Name: "crf", Type: "float", Description: "Constant rate factor"},
			},
		}, nil
	}
	stub.OnCapabilitiesInspect = func(_ context.Context, req engine.CapabilitiesInspectRequest) (model.CapabilityInspectData, error) {
		return model.CapabilityInspectData{
			Schema:         model.CapabilityInspectSchema,
			InstallationID: "inst-stub-1",
			Expression:     "-c:v libx264",
			Found:          true,
			Items:          []model.InspectItem{{Kind: "option", Raw: "-c:v", Found: true}},
		}, nil
	}
	stub.OnCapabilitiesBatch = func(_ context.Context, req engine.CapabilitiesBatchRequest) (model.CapabilityBatchData, error) {
		return model.CapabilityBatchData{
			Schema:         model.CapabilityBatchSchema,
			InstallationID: "inst-stub-1",
			Total:          len(req.Specs),
			Succeeded:      len(req.Specs),
		}, nil
	}
	stub.OnCapabilitiesCheckArgs = func(_ context.Context, req engine.CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error) {
		return model.CapabilityCheckArgsData{
			Schema:         model.CapabilityCheckArgsSchema,
			InstallationID: "inst-stub-1",
			Total:          len(req.Commands),
			Valid:          len(req.Commands),
			Results: []model.CheckArgsCommandResult{
				{Command: req.Commands[0], Valid: true, ProbeStatus: "passed"},
			},
		}, nil
	}

	session := connectTestSession(t, stub)

	cases := []struct {
		name           string
		args           map[string]any
		wantSchema     string
		wantDetail     string
		checkDataField string
	}{
		{
			name:           "ffmpeg_version",
			args:           map[string]any{"detail": "full"},
			wantSchema:     "omf.version/v2",
			wantDetail:     "full",
			checkDataField: "version",
		},
		{
			name:           "ffmpeg_detect",
			args:           map[string]any{"where": "status == 'healthy'", "no_cache": true},
			wantSchema:     "omf.detect/v2",
			wantDetail:     "compact",
			checkDataField: "installations",
		},
		{
			name:           "ffmpeg_validate",
			args:           map[string]any{"detail": "standard"},
			wantSchema:     "omf.validate/v2",
			wantDetail:     "standard",
			checkDataField: "status",
		},
		{
			name:           "ffmpeg_hardware_profile",
			args:           map[string]any{"skip_runtime_probe": true},
			wantSchema:     "omf.hardware/v2",
			wantDetail:     "compact",
			checkDataField: "gpus",
		},
		{
			name:           "ffmpeg_doctor",
			args:           map[string]any{"detail": "standard"},
			wantSchema:     "omf.doctor/v2",
			wantDetail:     "standard",
			checkDataField: "healthy",
		},
		{
			name:           "ffmpeg_capabilities_list",
			args:           map[string]any{"kind": "encoders", "limit": 1},
			wantSchema:     "omf.capabilities/v2",
			wantDetail:     "compact",
			checkDataField: "items",
		},
		{
			name:           "ffmpeg_capabilities_topic",
			args:           map[string]any{"topic": "encoder=libx264"},
			wantSchema:     "omf.capabilities/v2",
			wantDetail:     "compact",
			checkDataField: "topic",
		},
		{
			name:           "ffmpeg_capabilities_options",
			args:           map[string]any{"scope": "long"},
			wantSchema:     "omf.capabilities/v2",
			wantDetail:     "compact",
			checkDataField: "topic",
		},
		{
			name:           "ffmpeg_capabilities_profile",
			args:           map[string]any{"detail": "standard"},
			wantSchema:     "omf.capabilities/v2",
			wantDetail:     "standard",
			checkDataField: "counts",
		},
		{
			name:           "ffmpeg_capabilities_common_args",
			args:           map[string]any{"arg": "-crf", "scope_topic": "encoder=libx264"},
			wantSchema:     "omf.capabilities/v2",
			wantDetail:     "compact",
			checkDataField: "found",
		},
		{
			name:           "ffmpeg_capabilities_inspect",
			args:           map[string]any{"args": []string{"-c:v", "libx264"}},
			wantSchema:     "omf.capabilities/v2",
			wantDetail:     "compact",
			checkDataField: "found",
		},
		{
			name:           "ffmpeg_capabilities_batch",
			args:           map[string]any{"lists": []string{"encoders"}, "topics": []string{"encoder=libx264"}},
			wantSchema:     "omf.capabilities/v2",
			wantDetail:     "compact",
			checkDataField: "total",
		},
		{
			name:           "ffmpeg_capabilities_check_args",
			args:           map[string]any{"commands": []string{"ffmpeg -i in.mp4 -c:v libx264 out.mp4"}, "static_only": true, "verify_decode": true},
			wantSchema:     "omf.capabilities/v2",
			wantDetail:     "compact",
			checkDataField: "results",
		},
		{
			name:           "ffmpeg_preflight",
			args:           map[string]any{"codec": "libx264", "detail": "full"},
			wantSchema:     "omf.preflight/v2",
			wantDetail:     "full",
			checkDataField: "checks",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
				Name:      tc.name,
				Arguments: tc.args,
			})
			require.NoError(t, err)
			assert.False(t, res.IsError, "tool %s unexpectedly failed: %+v", tc.name, res.Content)
			assert.NotNil(t, res.StructuredContent, "tool %s should populate StructuredContent", tc.name)

			env := decodeToolEnvelope(t, res)
			assert.Equal(t, tc.wantSchema, env["schema"])
			assert.Equal(t, true, env["ok"])
			assert.Equal(t, tc.wantDetail, env["detail"])

			dataMap, ok := env["data"].(map[string]any)
			require.True(t, ok, "expected object data in %s", tc.name)
			assert.Contains(t, dataMap, tc.checkDataField)
		})
	}
}

func TestToolErrorsAndAmbiguousTargetMapping(t *testing.T) {
	stub := enginetest.NewStub()
	stub.OnDoctor = func(_ context.Context, req engine.DoctorRequest) (model.DoctorData, error) {
		if req.Strict {
			return model.DoctorData{Schema: model.DoctorSchema, Healthy: false},
				apperrors.New(apperrors.E6006, "doctor detected an unhealthy state")
		}
		return model.DoctorData{Schema: model.DoctorSchema, Healthy: false}, nil
	}
	stub.OnCapabilitiesList = func(_ context.Context, _ engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
		return model.CapabilityListData{}, &engine.AmbiguousInstallationsError{
			CommandLabel: "capabilities encoders",
			Candidates: []model.Installation{
				{ID: "inst-a", Version: "n9.0", FFmpeg: "/a/ffmpeg"},
				{ID: "inst-b", Version: "n9.1", FFmpeg: "/b/ffmpeg"},
			},
		}
	}

	session := connectTestSession(t, stub)

	t.Run("doctor strict unhealthy returns OMF-E6006 tool error", func(t *testing.T) {
		res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
			Name:      "ffmpeg_doctor",
			Arguments: map[string]any{"strict": true},
		})
		require.NoError(t, err)
		assert.True(t, res.IsError)
		env := decodeToolEnvelope(t, res)
		assert.Equal(t, "omf.error/v2", env["schema"])
		assert.Equal(t, false, env["ok"])
		errObj := env["error"].(map[string]any)
		assert.Equal(t, "OMF-E6006", errObj["code"])
	})

	t.Run("ambiguous installation maps to OMF-E7001 with candidate details", func(t *testing.T) {
		res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
			Name:      "ffmpeg_capabilities_list",
			Arguments: map[string]any{"kind": "encoders"},
		})
		require.NoError(t, err)
		assert.True(t, res.IsError)
		env := decodeToolEnvelope(t, res)
		errObj := env["error"].(map[string]any)
		assert.Equal(t, "OMF-E7001", errObj["code"])
		details := errObj["details"].(map[string]any)
		assert.EqualValues(t, 2, details["count"])
	})

	t.Run("invalid where expression returns OMF-E1001 with hint", func(t *testing.T) {
		res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
			Name:      "ffmpeg_detect",
			Arguments: map[string]any{"where": "nonexistent_field == 123"},
		})
		require.NoError(t, err)
		assert.True(t, res.IsError)
		env := decodeToolEnvelope(t, res)
		errObj := env["error"].(map[string]any)
		assert.Equal(t, "OMF-E1001", errObj["code"])
		assert.NotEmpty(t, errObj["cause"])
	})
}
