package rpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/stretchr/testify/require"
)

func liveEngine() engine.Service {
	return engine.Default(buildinfo.New("v1.4.0-pre6-test", "", ""))
}

func waitReadyFile(t *testing.T, path string) rpc.ReadyInfo {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		raw, err := os.ReadFile(path)
		if err == nil && len(bytes.TrimSpace(raw)) > 0 {
			var info rpc.ReadyInfo
			if json.Unmarshal(raw, &info) == nil && info.Endpoint != "" {
				return info
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for ready file %s", path)
	return rpc.ReadyInfo{}
}

func skipServeOnDarwin(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "darwin" {
		t.Skip("one-more-ffmpeg serve is intentionally disabled on macOS (client-only)")
	}
}

func TestPlaintextHTTPRequiresInsecureOptInAndHTTPSDeferred(t *testing.T) {
	if runtime.GOOS == "darwin" {
		_, err := rpc.NewServer(rpc.ServerConfig{
			Listen:       "http://127.0.0.1:0",
			InsecureHTTP: true,
			Engine:       liveEngine(),
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "macOS")
		return
	}
	_, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: false,
		Engine:       liveEngine(),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "--insecure-http")

	_, err = rpc.NewServer(rpc.ServerConfig{
		Listen:       "https://127.0.0.1:9455",
		InsecureHTTP: true,
		Engine:       liveEngine(),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "TLS 1.3")
}

func TestNonLoopbackPlaintextEmitsSecurityWarning(t *testing.T) {
	skipServeOnDarwin(t)
	readyPath := filepath.Join(t.TempDir(), "ready.json")
	var stderrBuf bytes.Buffer
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://0.0.0.0:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      buildinfo.Info{Version: "v1.4.0-pre6-test"},
		Engine:       liveEngine(),
		Stderr:       &stderrBuf,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	_ = waitReadyFile(t, readyPath)
	cancel()
	require.NoError(t, <-done)

	warn := stderrBuf.String()
	require.Contains(t, warn, "SECURITY WARNING [OMF-W1008]")
	require.Contains(t, warn, "DO NOT expose this port on the public internet")
	require.Contains(t, warn, "UNAUTHENTICATED")
}

func TestLocalIPCAndPlaintextHTTPParityAndFeatures(t *testing.T) {
	skipServeOnDarwin(t)
	home := t.TempDir()
	t.Setenv("ONE_MORE_FFMPEG_HOME", home)

	// 1. Start Local IPC server (Named Pipe on Windows, UDS on Linux) backed purely by Core Engine.
	localReady := filepath.Join(home, "local-ready.json")
	var localStderr bytes.Buffer
	localSrv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:    "local",
		ReadyFile: localReady,
		Version:   buildinfo.Info{Version: "v1.4.0-pre6-test"},
		Engine:    liveEngine(),
		Stderr:    &localStderr,
	})
	require.NoError(t, err)

	localCtx, cancelLocal := context.WithCancel(t.Context())
	localDone := make(chan error, 1)
	go func() { localDone <- localSrv.Serve(localCtx) }()
	defer func() {
		cancelLocal()
		require.NoError(t, <-localDone)
	}()

	localInfo := waitReadyFile(t, localReady)
	if runtime.GOOS == "windows" {
		require.Equal(t, rpc.TransportPipe, localInfo.Transport)
	} else {
		require.Equal(t, rpc.TransportUnix, localInfo.Transport)
	}

	// 2. Start open Plaintext HTTP server backed purely by Core Engine (no CLI executor needed).
	httpReady := filepath.Join(home, "http-ready.json")
	var httpStderr bytes.Buffer
	httpSrv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    httpReady,
		Version:      buildinfo.Info{Version: "v1.4.0-pre6-test"},
		Engine:       liveEngine(),
		Stderr:       &httpStderr,
	})
	require.NoError(t, err)

	httpCtx, cancelHTTP := context.WithCancel(t.Context())
	httpDone := make(chan error, 1)
	go func() { httpDone <- httpSrv.Serve(httpCtx) }()
	defer func() {
		cancelHTTP()
		require.NoError(t, <-httpDone)
	}()

	httpInfo := waitReadyFile(t, httpReady)
	require.Equal(t, rpc.TransportHTTP, httpInfo.Transport)

	localClient, err := rpc.NewClient(rpc.ClientConfig{Endpoint: localInfo.Endpoint})
	require.NoError(t, err)
	defer localClient.Close()

	httpClient, err := rpc.NewClient(rpc.ClientConfig{Endpoint: httpInfo.Endpoint})
	require.NoError(t, err)
	defer httpClient.Close()

	lp, err := localClient.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, lp.OK)

	hp, err := httpClient.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, hp.OK)

	methods, err := httpClient.Methods(t.Context())
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(methods), 8)

	optReq, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, httpInfo.Endpoint+"/rpc", nil)
	require.NoError(t, err)
	optResp, err := http.DefaultClient.Do(optReq)
	require.NoError(t, err)
	_ = optResp.Body.Close()
	require.Equal(t, http.StatusNoContent, optResp.StatusCode)
	require.Equal(t, "*", optResp.Header.Get("Access-Control-Allow-Origin"))

	localVer, err := localClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}, Detail: "full"})
	require.NoError(t, err)
	require.Equal(t, 0, localVer.ExitCode, "payload=%s stderr=%s", string(localVer.Payload), localVer.Stderr)

	httpVer, err := httpClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}, Detail: "full"})
	require.NoError(t, err)
	require.Equal(t, 0, httpVer.ExitCode)
	require.JSONEq(t, string(localVer.Payload), string(httpVer.Payload))

	for name, cl := range map[string]*rpc.Client{"local": localClient, "http": httpClient} {
		var frames []map[string]any
		err := cl.ExecStream(t.Context(), rpc.ExecParams{Args: []string{"version"}, Detail: "standard"}, func(line []byte) error {
			var obj map[string]any
			if uerr := json.Unmarshal(line, &obj); uerr != nil {
				return uerr
			}
			frames = append(frames, obj)
			return nil
		})
		require.NoError(t, err, name)
		require.GreaterOrEqual(t, len(frames), 3, name)
		require.Equal(t, "meta", frames[0]["type"], name)
		require.Equal(t, "end", frames[len(frames)-1]["type"], name)
	}

	_, err = httpClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"serve"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "-32602")

	_, err = httpClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version", "--output", "evil.json"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "-32602")

	rawBatch := `[
		{"jsonrpc":"2.0","id":1,"method":"omf.ping"},
		{"jsonrpc":"2.0","method":"omf.ping"},
		{"jsonrpc":"2.0","id":"two","method":"omf.does_not_exist"}
	]`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, httpInfo.Endpoint+"/rpc", strings.NewReader(rawBatch))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var batchOut []map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&batchOut))
	require.Len(t, batchOut, 2, "notification must not emit a response in batch")
}

func TestIdleTimeoutAutoShutdown(t *testing.T) {
	skipServeOnDarwin(t)
	readyPath := filepath.Join(t.TempDir(), "idle-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		IdleTimeout:  350 * time.Millisecond,
		ReadyFile:    readyPath,
		Version:      buildinfo.Info{Version: "v1.4.0-pre6-test"},
		Engine:       liveEngine(),
		Stderr:       io.Discard,
	})
	require.NoError(t, err)

	done := make(chan error, 1)
	go func() { done <- srv.Serve(t.Context()) }()
	_ = waitReadyFile(t, readyPath)

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("server did not shut down after idle timeout")
	}
}
