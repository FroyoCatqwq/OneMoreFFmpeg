package cli_test

import (
	"bytes"
	"context"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

func TestClientPingAndMethodsExplicitTextFormatAndHTTP11Deprecation(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("serve is disabled on macOS (client-only)")
	}
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Stderr:       &bytes.Buffer{},
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-done)
	}()

	waitCtx, waitCancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer waitCancel()
	ready, err := rpcclient.WaitReadyFile(waitCtx, readyPath)
	require.NoError(t, err)

	// 1. Explicit `--output-format text` on `client ping` must output human text, not JSON.
	var out, errOut bytes.Buffer
	code := cli.Run(t.Context(), cli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "--output-format", "text", "client", "--endpoint", ready.Endpoint, "ping"},
		Stdout:  &out,
		Stderr:  &errOut,
		Version: buildinfo.Info{Version: "1.4.10-test"},
	})
	require.Equal(t, 0, code, errOut.String())
	require.Contains(t, out.String(), "status: ready")
	require.False(t, strings.HasPrefix(strings.TrimSpace(out.String()), "{"), "expected text output, got JSON: %s", out.String())

	// 2. Explicit `--output-format text` on `client methods` with `--disable-http2` must output human text AND emit OMF-W1009 warning.
	out.Reset()
	errOut.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "--output-format", "text", "client", "--endpoint", ready.Endpoint, "--disable-http2", "methods"},
		Stdout:  &out,
		Stderr:  &errOut,
		Version: buildinfo.Info{Version: "1.4.10-test"},
	})
	require.Equal(t, 0, code, errOut.String())
	require.Contains(t, out.String(), "/omf.v2.Service/CapabilitiesProfile")
	require.False(t, strings.HasPrefix(strings.TrimSpace(out.String()), "{"), "expected text output, got JSON: %s", out.String())
	require.Contains(t, errOut.String(), "OMF-W1009")
}
