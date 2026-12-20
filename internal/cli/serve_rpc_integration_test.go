package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/stretchr/testify/require"
)

// TestCLIServeAndClientIntegrationUsesInjectedEngine proves CLI `serve`, `client`,
// and direct CLI commands share the exact same injected engine.Service cleanly.
func TestCLIServeAndClientIntegrationUsesInjectedEngine(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("one-more-ffmpeg serve is intentionally disabled on macOS (client-only)")
	}
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "cli-serve-ready.json")

	// 1. Direct CLI call with injected StubEngine.
	var directOut, directErr bytes.Buffer
	code := cli.Run(t.Context(), cli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "--output-format", "json", "--detail", "full", "version"},
		Stdout:  &directOut,
		Stderr:  &directErr,
		Version: stub.BuildInfo(),
		Engine:  stub,
	})
	require.Equal(t, 0, code, "stderr=%s", directErr.String())
	require.NoError(t, contractv2.ValidateEnvelopeJSON(directOut.Bytes()))
	require.GreaterOrEqual(t, stub.Calls.Load(), int64(1))

	// 2. Start CLI `serve` with the same StubEngine and query via CLI `client`.
	srvCtx, cancel := context.WithCancel(t.Context())
	var srvOut, srvErr bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- cli.Run(srvCtx, cli.RunOptions{
			Args: []string{
				"one-more-ffmpeg", "serve",
				"--listen", "http://127.0.0.1:0",
				"--insecure-http",
				"--ready-file", readyPath,
			},
			Stdout:  &srvOut,
			Stderr:  &srvErr,
			Version: stub.BuildInfo(),
			Engine:  stub,
		})
	}()
	defer func() {
		cancel()
		require.Equal(t, 0, <-done, "serve stderr=%s", srvErr.String())
	}()

	var ready rpc.ReadyInfo
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(readyPath)
		if err == nil && json.Unmarshal(raw, &ready) == nil && ready.Endpoint != "" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	require.NotEmpty(t, ready.Endpoint, "timed out waiting for CLI serve ready file")

	var clientOut, clientErr bytes.Buffer
	clientCode := cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "--output-format", "json", "--detail", "full",
			"client", "--endpoint", ready.Endpoint, "exec", "--", "version",
		},
		Stdout:  &clientOut,
		Stderr:  &clientErr,
		Version: stub.BuildInfo(),
	})
	require.Equal(t, 0, clientCode, "client stderr=%s", clientErr.String())
	require.JSONEq(t, directOut.String(), clientOut.String())
}
