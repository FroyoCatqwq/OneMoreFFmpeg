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
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

func liveEngine() engine.Service {
	return engine.Default(buildinfo.New("v1.4.0-connect-test", "", ""))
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

func TestPlaintextHTTPRequiresInsecureOptInAndHTTPSRequiresTLS(t *testing.T) {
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
		Listen: "https://127.0.0.1:0",
		Engine: liveEngine(),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "--tls-cert")
}

func TestNonLoopbackPlaintextEmitsSecurityWarning(t *testing.T) {
	skipServeOnDarwin(t)
	readyPath := filepath.Join(t.TempDir(), "ready.json")
	var stderrBuf bytes.Buffer
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://0.0.0.0:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      buildinfo.Info{Version: "v1.4.0-connect-test"},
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

func TestLocalIPCAndPlaintextHTTPParityAndCodecs(t *testing.T) {
	skipServeOnDarwin(t)
	home := t.TempDir()
	t.Setenv("ONE_MORE_FFMPEG_HOME", home)

	// 1. Local IPC server (Named Pipe on Windows, UDS on Linux).
	localReady := filepath.Join(home, "local-ready.json")
	localSrv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:    "local",
		ReadyFile: localReady,
		Version:   buildinfo.Info{Version: "v1.4.0-connect-test"},
		Engine:    liveEngine(),
		Stderr:    io.Discard,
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
	require.Equal(t, rpc.ProtocolVersion, localInfo.Protocol)
	if runtime.GOOS == "windows" {
		require.Equal(t, rpc.TransportPipe, localInfo.Transport)
	} else {
		require.Equal(t, rpc.TransportUnix, localInfo.Transport)
	}

	// 2. Plaintext HTTP/h2c server.
	httpReady := filepath.Join(home, "http-ready.json")
	httpSrv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    httpReady,
		Version:      buildinfo.Info{Version: "v1.4.0-connect-test"},
		Engine:       liveEngine(),
		Stderr:       io.Discard,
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

	httpJSONClient, err := rpc.NewClient(rpc.ClientConfig{Endpoint: httpInfo.Endpoint, Codec: rpcclient.CodecJSON})
	require.NoError(t, err)
	defer httpJSONClient.Close()

	httpCBORClient, err := rpc.NewClient(rpc.ClientConfig{Endpoint: httpInfo.Endpoint, Codec: rpcclient.CodecCBOR})
	require.NoError(t, err)
	defer httpCBORClient.Close()

	for name, cl := range map[string]*rpc.Client{
		"local-json": localClient,
		"http-json":  httpJSONClient,
		"http-cbor":  httpCBORClient,
	} {
		p, perr := cl.Ping(t.Context())
		require.NoError(t, perr, name)
		require.True(t, p.OK, name)
		require.Equal(t, rpc.ProtocolVersion, p.Protocol, name)
	}

	methods, err := httpJSONClient.Methods(t.Context())
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(methods), 11)

	optReq, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, httpInfo.Endpoint+rpcclient.SpecPing.Procedure, nil)
	require.NoError(t, err)
	optResp, err := http.DefaultClient.Do(optReq)
	require.NoError(t, err)
	_ = optResp.Body.Close()
	require.Equal(t, http.StatusNoContent, optResp.StatusCode)
	require.Equal(t, "*", optResp.Header.Get("Access-Control-Allow-Origin"))
	require.Contains(t, optResp.Header.Get("Access-Control-Allow-Headers"), "Connect-Protocol-Version")

	localVer, err := localClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}, Detail: "full"})
	require.NoError(t, err)
	require.Equal(t, 0, localVer.ExitCode)

	httpJSONVer, err := httpJSONClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}, Detail: "full"})
	require.NoError(t, err)
	require.JSONEq(t, string(localVer.Payload), string(httpJSONVer.Payload))

	httpCBORVer, err := httpCBORClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}, Detail: "full"})
	require.NoError(t, err)
	require.JSONEq(t, string(localVer.Payload), string(httpCBORVer.Payload))

	for name, cl := range map[string]*rpc.Client{"local": localClient, "http-json": httpJSONClient, "http-cbor": httpCBORClient} {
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

	_, err = httpJSONClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"serve"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid_argument")

	_, err = httpJSONClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version", "--output", "evil.json"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid_argument")
}

func TestIdleTimeoutAutoShutdown(t *testing.T) {
	skipServeOnDarwin(t)
	readyPath := filepath.Join(t.TempDir(), "idle-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		IdleTimeout:  350 * time.Millisecond,
		ReadyFile:    readyPath,
		Version:      buildinfo.Info{Version: "v1.4.0-connect-test"},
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
