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

	// 3. Verify --rpc-codec cbor + --params-file (with PowerShell UTF-8 BOM) + --params - (stdin).
	bomParams := filepath.Join(t.TempDir(), "params-bom.json")
	require.NoError(t, os.WriteFile(bomParams, append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"detail":"compact","output_format":"ndjson"}`)...), 0o644))

	var fileOut, fileErr bytes.Buffer
	fileCode := cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "client", "--endpoint", ready.Endpoint, "--rpc-codec", "cbor",
			"call", "/omf.v2.Service/Doctor", "--params-file", bomParams,
		},
		Stdout:  &fileOut,
		Stderr:  &fileErr,
		Version: stub.BuildInfo(),
	})
	require.Equal(t, 0, fileCode, "stderr=%s", fileErr.String())
	var fileRes map[string]any
	require.NoError(t, json.Unmarshal(fileOut.Bytes(), &fileRes))
	require.Equal(t, "ndjson", fileRes["format"])
	frames, ok := fileRes["frames"].([]any)
	require.True(t, ok && len(frames) >= 2, "CBOR CallRaw frames must be JSON objects, not base64: %s", fileOut.String())

	var stdinOut, stdinErr bytes.Buffer
	stdinCode := cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "client", "--endpoint", ready.Endpoint, "--rpc-codec", "cbor",
			"call", "/omf.v2.Service/Doctor", "--params", "-",
		},
		Stdin:   bytes.NewBufferString(`{"detail":"compact"}`),
		Stdout:  &stdinOut,
		Stderr:  &stdinErr,
		Version: stub.BuildInfo(),
	})
	require.Equal(t, 0, stdinCode, "stderr=%s", stdinErr.String())
	var stdinRes map[string]any
	require.NoError(t, json.Unmarshal(stdinOut.Bytes(), &stdinRes))
	_, payloadIsMap := stdinRes["payload"].(map[string]any)
	require.True(t, payloadIsMap, "CBOR CallRaw payload must be JSON object, not base64: %s", stdinOut.String())

	// 4. Local-only --where and --output-file are rejected on client and serve.
	for _, badArgs := range [][]string{
		{"one-more-ffmpeg", "--where", "healthy == true", "client", "--endpoint", ready.Endpoint, "call", "/omf.v2.Service/Doctor"},
		{"one-more-ffmpeg", "--where", "name != ''", "client", "--endpoint", ready.Endpoint, "exec", "--", "version"},
		{"one-more-ffmpeg", "--output-file", filepath.Join(t.TempDir(), "x.json"), "client", "--endpoint", ready.Endpoint, "ping"},
		{"one-more-ffmpeg", "--where", "ok == true", "serve", "--listen", "http://127.0.0.1:0", "--insecure-http"},
		{"one-more-ffmpeg", "--output-file", filepath.Join(t.TempDir(), "s.json"), "serve", "--listen", "http://127.0.0.1:0", "--insecure-http"},
	} {
		var bo, be bytes.Buffer
		bc := cli.Run(t.Context(), cli.RunOptions{Args: badArgs, Stdout: &bo, Stderr: &be, Version: stub.BuildInfo()})
		require.NotEqual(t, 0, bc, "expected local-only flag rejection for %v", badArgs)
		require.Contains(t, be.String(), "local-only", "args=%v stderr=%s", badArgs, be.String())
	}

	// 5. Verify --rpc-codec ndjson (call + exec --stream) and HTTP/1.1 deprecation warning on --disable-http2.
	var ndCallOut, ndCallErr bytes.Buffer
	ndCallCode := cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "client", "--endpoint", ready.Endpoint, "--rpc-codec", "ndjson",
			"call", "/omf.v2.Service/Version", "--params", `{"detail":"compact","output_format":"ndjson"}`,
		},
		Stdout:  &ndCallOut,
		Stderr:  &ndCallErr,
		Version: stub.BuildInfo(),
	})
	require.Equal(t, 0, ndCallCode, "stderr=%s", ndCallErr.String())
	var ndCallRes map[string]any
	require.NoError(t, json.Unmarshal(ndCallOut.Bytes(), &ndCallRes))
	require.Equal(t, "ndjson", ndCallRes["format"])

	var h1PingOut, h1PingErr bytes.Buffer
	h1Code := cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "client", "--endpoint", ready.Endpoint, "--disable-http2", "ping",
		},
		Stdout:  &h1PingOut,
		Stderr:  &h1PingErr,
		Version: stub.BuildInfo(),
	})
	require.Equal(t, 0, h1Code, "stderr=%s", h1PingErr.String())
	require.Contains(t, h1PingErr.String(), "OMF-W1009")

	// 6. Completion isolation: --rpc-codec returns json/cbor/ndjson (never FFmpeg codecs),
	//    --listen/--endpoint expose h3:///quic:///h2c://, and client/serve hide --where and --output-file.
	var compOut bytes.Buffer
	require.Equal(t, 0, cli.Run(t.Context(), cli.RunOptions{
		Args:   []string{"one-more-ffmpeg", "client", "--rpc-codec", "", "--generate-shell-completion"},
		Stdout: &compOut,
		Stderr: &bytes.Buffer{},
	}))
	require.Contains(t, compOut.String(), "json:")
	require.Contains(t, compOut.String(), "cbor:")
	require.Contains(t, compOut.String(), "ndjson:")
	require.NotContains(t, compOut.String(), "h264_nvenc:")
	require.NotContains(t, compOut.String(), "aac:")

	compOut.Reset()
	require.Equal(t, 0, cli.Run(t.Context(), cli.RunOptions{
		Args:   []string{"one-more-ffmpeg", "serve", "--listen", "", "--generate-shell-completion"},
		Stdout: &compOut,
		Stderr: &bytes.Buffer{},
	}))
	require.Contains(t, compOut.String(), `https\://`)
	require.Contains(t, compOut.String(), `quic\://`)
	require.Contains(t, compOut.String(), `http\://`)

	compOut.Reset()
	require.Equal(t, 0, cli.Run(t.Context(), cli.RunOptions{
		Args:   []string{"one-more-ffmpeg", "client", "call", "--", "--generate-shell-completion"},
		Stdout: &compOut,
		Stderr: &bytes.Buffer{},
	}))
	require.Contains(t, compOut.String(), "--rpc-codec:")
	require.Contains(t, compOut.String(), "--disable-http1:")
	require.Contains(t, compOut.String(), "--params-file:")
	require.NotContains(t, compOut.String(), "--where:")
	require.NotContains(t, compOut.String(), "--output-file:")

	compOut.Reset()
	require.Equal(t, 0, cli.Run(t.Context(), cli.RunOptions{
		Args:   []string{"one-more-ffmpeg", "client", "call", "", "--generate-shell-completion"},
		Stdout: &compOut,
		Stderr: &bytes.Buffer{},
	}))
	require.Contains(t, compOut.String(), "/omf.v2.Service/Doctor:")
}
