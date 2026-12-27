package rpc_test

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

// TestRPCDirectEngineTypedMethodsWithoutCLIExecutor proves all typed RPC methods
// execute directly against engine.Service + contractv2 with Executor == nil.
func TestRPCDirectEngineTypedMethodsWithoutCLIExecutor(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()

	readyPath := filepath.Join(t.TempDir(), "engine-only-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Executor:     nil, // explicitly no CLI executor attached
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

	for _, tc := range []struct {
		method string
		params any
		schema string
	}{
		{"omf.version", rpcclient.SimpleQueryParams{Detail: "full"}, contractv2.SchemaVersion},
		{"omf.hardware", rpcclient.SimpleQueryParams{Detail: "standard", Where: `vendor == "nvidia"`}, contractv2.SchemaHardware},
		{"omf.detect", rpcclient.SimpleQueryParams{Detail: "compact"}, contractv2.SchemaDetect},
		{"omf.doctor", rpcclient.SimpleQueryParams{Detail: "standard"}, contractv2.SchemaDoctor},
		{"omf.capabilities.list", rpcclient.CapabilitiesListParams{Kind: "encoders", Detail: "standard"}, contractv2.SchemaCapabilities},
		{"omf.preflight", rpcclient.PreflightParams{Codecs: rpcclient.StringList{"libx264"}, Detail: "standard"}, contractv2.SchemaPreflight},
	} {
		t.Run(tc.method, func(t *testing.T) {
			res, rerr := rpcclient.CallTyped[rpcclient.ExecResult](t.Context(), cl, tc.method, tc.params)
			require.NoError(t, rerr)
			require.Equal(t, 0, res.ExitCode, "stderr=%s payload=%s", res.Stderr, string(res.Payload))
			require.NoError(t, contractv2.ValidateEnvelopeJSON(res.Payload))
			var env map[string]any
			require.NoError(t, json.Unmarshal(res.Payload, &env))
			require.Equal(t, tc.schema, env["schema"])
			require.Equal(t, true, env["ok"])
		})
	}

	require.GreaterOrEqual(t, stub.Calls.Load(), int64(6), "all typed RPCs must hit engine.Service directly")

	// Allowed read-only CLI command outside engine-native fast path fails cleanly when Executor == nil.
	_, err = cl.Exec(t.Context(), rpc.ExecParams{Args: []string{"capabilities", "buildconf"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "requires a CLI executor")

	// Mutating / dangerous CLI commands are rejected over RPC regardless of Executor.
	_, err = cl.Exec(t.Context(), rpc.ExecParams{Args: []string{"install", "--dry-run"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "not permitted over RPC")
}
