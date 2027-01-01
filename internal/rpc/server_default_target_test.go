package rpc_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRPCServerDefaultTargetPaginationAndLegacyCodecsString(t *testing.T) {
	skipServeOnDarwin(t)

	stub := enginetest.NewStub()
	var seenCapTargets []engine.TargetSpec
	var seenPfReqs []engine.PreflightRequest
	stub.OnCapabilitiesList = func(_ context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
		seenCapTargets = append(seenCapTargets, req.Base.Target)
		return model.CapabilityListData{
			Schema:         model.CapabilityListSchema,
			InstallationID: "inst-default-test",
			Kind:           req.Kind,
			Entries: []model.CapabilityEntry{
				{Name: "libx264", Flags: "Video"},
				{Name: "h264_nvenc", Flags: "Video"},
				{Name: "aac", Flags: "Audio"},
			},
		}, nil
	}
	stub.OnPreflight = func(_ context.Context, req engine.PreflightRequest) (model.PreflightData, error) {
		seenPfReqs = append(seenPfReqs, req)
		return model.PreflightData{
			Schema:         model.PreflightSchema,
			InstallationID: "inst-default-test",
			Scope:          "custom",
			Checks:         []model.PreflightCheck{{Kind: "encoder", Name: "libx264", Status: model.PreflightStatusSupported}},
			Summary:        model.PreflightSummary{Total: 1, Supported: 1},
		}.Normalize(), nil
	}

	var seenExecArgs [][]string
	readyPath := filepath.Join(t.TempDir(), "default-target-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		ReadyFile:     readyPath,
		Version:       stub.BuildInfo(),
		Engine:        stub,
		DefaultTarget: engine.DefaultTarget{Dir: "/srv/default-ffmpeg"},
		Executor: func(_ context.Context, args []string, stdout, _ io.Writer) int {
			seenExecArgs = append(seenExecArgs, append([]string(nil), args...))
			_, _ = io.WriteString(stdout, `{"schema":"omf.capabilities/v2","ok":true,"command":"capabilities","data":{"ok":true}}`)
			return 0
		},
		Stderr: io.Discard,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-done)
	}()

	info := waitReadyFile(t, readyPath)
	cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint})
	require.NoError(t, err)
	defer cl.Close()

	// 1. CapabilitiesList without target uses server DefaultTarget AND dual-writes next_cursor + top-level cursor.
	res1, err := cl.CapabilitiesList(t.Context(), rpcclient.CapabilitiesListParams{
		Kind:   "encoders",
		Limit:  1,
		Detail: "compact",
	})
	require.NoError(t, err)
	decoded, err := rpcclient.DecodeDataWithMeta[map[string]any](res1)
	require.NoError(t, err)
	require.NotEmpty(t, decoded.Cursor, "expected top-level envelope cursor")
	assert.Equal(t, decoded.Cursor, decoded.Data["next_cursor"], "expected next_cursor dual-write in data")

	// 2. Explicit per-request target overrides server DefaultTarget.
	_, err = cl.CapabilitiesList(t.Context(), rpcclient.CapabilitiesListParams{
		Kind:   "encoders",
		FFmpeg: "/custom/ffmpeg",
	})
	require.NoError(t, err)
	require.Len(t, seenCapTargets, 2)
	assert.Equal(t, "/srv/default-ffmpeg", seenCapTargets[0].Dir)
	assert.Empty(t, seenCapTargets[0].FFmpegPath)
	assert.Equal(t, "/custom/ffmpeg", seenCapTargets[1].FFmpegPath)
	assert.Empty(t, seenCapTargets[1].Dir)

	// 3. Preflight accepts []string StringList via SDK AND legacy comma-separated string JSON over raw HTTP.
	_, err = cl.Preflight(t.Context(), rpcclient.PreflightParams{
		Codecs: rpcclient.StringList{"libx264", "aac"},
	})
	require.NoError(t, err)

	rawReq := httptest.NewRequest(
		http.MethodPost,
		rpcclient.SpecPreflight.Procedure,
		strings.NewReader(`{"codecs":"libx264,opus"}`),
	)
	rawReq.Header.Set("Content-Type", "application/json")
	rawRec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rawRec, rawReq)
	require.Equal(t, http.StatusOK, rawRec.Code, rawRec.Body.String())

	require.Len(t, seenPfReqs, 2)
	assert.Equal(t, []string{"libx264", "aac"}, seenPfReqs[0].Codecs)
	assert.Equal(t, "/srv/default-ffmpeg", seenPfReqs[0].Target.Dir)
	assert.Equal(t, []string{"libx264", "opus"}, seenPfReqs[1].Codecs)
	assert.Equal(t, "/srv/default-ffmpeg", seenPfReqs[1].Target.Dir)

	// 4. Exec CLI fallback injects --dir before `--` when omitted, and skips injection when explicit target is present.
	_, err = cl.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "inspect", "--", "-c:v", "libx264"},
	})
	require.NoError(t, err)
	_, err = cl.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "encoders", "--ffmpeg", "/explicit/ffmpeg"},
	})
	require.NoError(t, err)

	require.Len(t, seenExecArgs, 2)
	assert.Contains(t, strings.Join(seenExecArgs[0], " "), "capabilities inspect --dir=/srv/default-ffmpeg -- -c:v libx264")
	assert.NotContains(t, strings.Join(seenExecArgs[1], " "), "/srv/default-ffmpeg")

	// 5. Mutually exclusive DefaultTarget is rejected by NewServer.
	_, badErr := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		Engine:        stub,
		DefaultTarget: engine.DefaultTarget{Dir: "/a", FFmpegPath: "/b/ffmpeg"},
	})
	require.Error(t, badErr)
}
