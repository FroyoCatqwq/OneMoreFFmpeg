package rpc_test

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

func TestRPCPreflightEmptyScopeAndAllForwarding(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	var seen []engine.PreflightRequest
	stub.OnPreflight = func(_ context.Context, req engine.PreflightRequest) (model.PreflightData, error) {
		seen = append(seen, req)
		scope := req.Scope
		if scope == "" && req.All {
			scope = "all"
		} else if scope == "" {
			scope = "auto"
		}
		return model.PreflightData{
			Schema:         model.PreflightSchema,
			InstallationID: "inst-rpc-pf",
			Scope:          scope,
			Checks: []model.PreflightCheck{
				{Kind: "encoder", Name: "libx264", Status: model.PreflightStatusSupported},
			},
			Summary: model.PreflightSummary{Total: 1, Supported: 1},
		}.Normalize(), nil
	}

	readyPath := filepath.Join(t.TempDir(), "pf-scope-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Stderr:       io.Discard,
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

	// 1. Empty PreflightParams{} succeeds and maps to auto scope.
	res, err := cl.Preflight(t.Context(), rpcclient.PreflightParams{Detail: "standard"})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, string(res.Payload), `"scope":"auto"`)

	// 2. Explicit Scope:"hardware" is forwarded to engine.PreflightRequest.
	res, err = cl.Preflight(t.Context(), rpcclient.PreflightParams{Scope: "hardware", Detail: "standard"})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, string(res.Payload), `"scope":"hardware"`)

	// 3. Explicit All:true is forwarded to engine.PreflightRequest.
	res, err = cl.Preflight(t.Context(), rpcclient.PreflightParams{All: true, Detail: "standard"})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Contains(t, string(res.Payload), `"scope":"all"`)

	require.Len(t, seen, 3)
	require.Equal(t, "", seen[0].Scope)
	require.False(t, seen[0].All)
	require.Equal(t, "hardware", seen[1].Scope)
	require.False(t, seen[1].All)
	require.True(t, seen[2].All)

	// 4. Control character in Scope is rejected by security validation.
	_, err = cl.Preflight(t.Context(), rpcclient.PreflightParams{Scope: "hardware\x00"})
	require.Error(t, err)
}
