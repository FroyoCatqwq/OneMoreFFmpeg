package rpc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func liveExecutor() rpc.CommandExecutor {
	nonInteractive := false
	info := buildinfo.New("v1.4.0-pre5-test", "", "")
	return func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return appcli.Run(ctx, appcli.RunOptions{
			Args:        args,
			Stdout:      stdout,
			Stderr:      stderr,
			Interactive: &nonInteractive,
			Version:     info,
		})
	}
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
			Executor:     liveExecutor(),
		})
		require.Error(t, err)
		require.Contains(t, err.Error(), "macOS")
		return
	}
	_, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: false,
		Executor:     liveExecutor(),
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "--insecure-http")

	_, err = rpc.NewServer(rpc.ServerConfig{
		Listen:       "https://127.0.0.1:9455",
		InsecureHTTP: true,
		Executor:     liveExecutor(),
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
		Version:      buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:     liveExecutor(),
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

	// 1. Start Local IPC server (Named Pipe on Windows, UDS on Linux).
	localReady := filepath.Join(home, "local-ready.json")
	var localStderr bytes.Buffer
	localSrv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:    "local",
		ReadyFile: localReady,
		Version:   buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:  liveExecutor(),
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

	// 2. Start open Plaintext HTTP server (no auth; cross-client / CORS enabled).
	httpReady := filepath.Join(home, "http-ready.json")
	var httpStderr bytes.Buffer
	httpSrv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    httpReady,
		Version:      buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:     liveExecutor(),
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

	// Connect both clients without any auth credentials.
	localClient, err := rpc.NewClient(rpc.ClientConfig{Endpoint: localInfo.Endpoint})
	require.NoError(t, err)
	defer localClient.Close()

	httpClient, err := rpc.NewClient(rpc.ClientConfig{Endpoint: httpInfo.Endpoint})
	require.NoError(t, err)
	defer httpClient.Close()

	// Ping & Methods on both transports.
	lp, err := localClient.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, lp.OK)

	hp, err := httpClient.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, hp.OK)

	methods, err := httpClient.Methods(t.Context())
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(methods), 8)

	// CORS preflight check for browser/third-party external clients.
	optReq, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, httpInfo.Endpoint+"/rpc", nil)
	require.NoError(t, err)
	optResp, err := http.DefaultClient.Do(optReq)
	require.NoError(t, err)
	_ = optResp.Body.Close()
	require.Equal(t, http.StatusNoContent, optResp.StatusCode)
	require.Equal(t, "*", optResp.Header.Get("Access-Control-Allow-Origin"))

	// Parity: omf.exec version on Local IPC vs Plaintext HTTP.
	localVer, err := localClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}, Detail: "full"})
	require.NoError(t, err)
	require.Equal(t, 0, localVer.ExitCode, "payload=%s stderr=%s", string(localVer.Payload), localVer.Stderr)

	httpVer, err := httpClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}, Detail: "full"})
	require.NoError(t, err)
	require.Equal(t, 0, httpVer.ExitCode)
	require.JSONEq(t, string(localVer.Payload), string(httpVer.Payload))

	// Live NDJSON streaming over POST /stream on both Local IPC and HTTP.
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

	// Recursive serve/client and --output must be rejected.
	_, err = httpClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"serve"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "-32602")

	_, err = httpClient.Exec(t.Context(), rpc.ExecParams{Args: []string{"version", "--output", "evil.json"}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "-32602")

	// JSON-RPC 2.0 Batch + Notification check via raw third-party HTTP client (no auth).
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
		Version:      buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:     liveExecutor(),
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

func TestDynamicRPCRapidPropertyTests(t *testing.T) {
	skipServeOnDarwin(t)
	readyPath := filepath.Join(t.TempDir(), "rapid-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		MaxConcurrent: 8,
		ReadyFile:     readyPath,
		Version:       buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:      liveExecutor(),
		Stderr:        io.Discard,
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

	// Concurrent burst test.
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			p, perr := cl.Ping(t.Context())
			require.NoError(t, perr)
			require.True(t, p.OK)
		})
	}
	wg.Wait()

	// Rapid property test: random detail levels, valid/invalid methods, and malformed JSON bodies.
	rapid.Check(t, func(rt *rapid.T) {
		mode := rapid.SampledFrom([]string{"version_parity", "unknown_method", "malformed_json"}).Draw(rt, "mode")
		switch mode {
		case "version_parity":
			detail := rapid.SampledFrom([]string{"compact", "standard", "full"}).Draw(rt, "detail")
			res, rerr := cl.Exec(context.Background(), rpc.ExecParams{
				Args:   []string{"version"},
				Detail: detail,
			})
			if rerr != nil {
				rt.Fatalf("rpc version failed: %v", rerr)
			}
			if res.ExitCode != 0 {
				rt.Fatalf("rpc version exit=%d", res.ExitCode)
			}
			var directOut, directErr bytes.Buffer
			code := liveExecutor()(context.Background(), []string{"one-more-ffmpeg", "--output-format", "json", "--detail", detail, "version"}, &directOut, &directErr)
			if code != 0 {
				rt.Fatalf("direct version exit=%d", code)
			}
			var gotMap, wantMap map[string]any
			if err := json.Unmarshal(res.Payload, &gotMap); err != nil {
				rt.Fatalf("invalid rpc payload json: %v", err)
			}
			if err := json.Unmarshal(directOut.Bytes(), &wantMap); err != nil {
				rt.Fatalf("invalid direct payload json: %v", err)
			}
			if gotMap["schema"] != wantMap["schema"] || gotMap["ok"] != wantMap["ok"] {
				rt.Fatalf("mismatch rpc=%v direct=%v", gotMap, wantMap)
			}

		case "unknown_method":
			m := "omf.nonexistent." + rapid.StringMatching(`[a-z0-9_]{1,16}`).Draw(rt, "method")
			_, rerr := cl.CallRaw(context.Background(), m, nil)
			if rerr == nil || !strings.Contains(rerr.Error(), "-32601") {
				rt.Fatalf("expected -32601 for unknown method %q, got %v", m, rerr)
			}

		case "malformed_json":
			garbage := rapid.StringOfN(rapid.Rune(), 1, 64, 64).Draw(rt, "garbage")
			if json.Valid([]byte(garbage)) {
				garbage = "{" + garbage
			}
			resp, herr := http.Post(info.Endpoint+"/rpc", "application/json", strings.NewReader(garbage))
			if herr != nil {
				rt.Fatalf("http post failed: %v", herr)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if !json.Valid(body) {
				rt.Fatalf("expected valid JSON-RPC error response for garbage %q, got %q", garbage, string(body))
			}
		}
	})
}

func TestHighConcurrencyMixedBurstAndBackpressure(t *testing.T) {
	skipServeOnDarwin(t)
	const maxConcurrent = 4
	var active atomic.Int32
	var maxObserved atomic.Int32

	countedExec := func(ctx context.Context, args []string, stdout, _ io.Writer) int {
		cur := active.Add(1)
		for {
			prev := maxObserved.Load()
			if cur <= prev || maxObserved.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer active.Add(-1)

		select {
		case <-time.After(15 * time.Millisecond):
		case <-ctx.Done():
			return 130
		}
		if strings.Contains(strings.Join(args, " "), "ndjson") {
			_, _ = io.WriteString(stdout, "{\"type\":\"meta\",\"seq\":1}\n{\"type\":\"item\",\"seq\":2,\"item\":{\"ok\":true}}\n{\"type\":\"end\",\"seq\":3,\"count\":1,\"exit_code\":0}\n")
		} else {
			_, _ = io.WriteString(stdout, `{"schema":"omf.version/v2","ok":true,"command":"version","data":{"name":"OneMoreFFmpeg"}}`)
		}
		return 0
	}

	readyPath := filepath.Join(t.TempDir(), "conc-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		MaxConcurrent: maxConcurrent,
		ReadyFile:     readyPath,
		Version:       buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:      countedExec,
		Stderr:        io.Discard,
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

	// 40 concurrent mixed requests across multiple independent clients.
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i := range 40 {
		wg.Go(func() {
			cl, cerr := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint, Timeout: 10 * time.Second})
			if cerr != nil {
				errs <- cerr
				return
			}
			defer cl.Close()

			switch i % 3 {
			case 0:
				res, rerr := cl.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}})
				if rerr != nil {
					errs <- fmt.Errorf("exec %d: %w", i, rerr)
				} else if res.ExitCode != 0 {
					errs <- fmt.Errorf("exec %d exit=%d", i, res.ExitCode)
				}
			case 1:
				var count int
				serr := cl.ExecStream(t.Context(), rpc.ExecParams{Args: []string{"version"}}, func(_ []byte) error {
					count++
					return nil
				})
				if serr != nil {
					errs <- fmt.Errorf("stream %d: %w", i, serr)
				} else if count < 3 {
					errs <- fmt.Errorf("stream %d frames=%d", i, count)
				}
			case 2:
				p, perr := cl.Ping(t.Context())
				if perr != nil || !p.OK {
					errs <- fmt.Errorf("ping %d: %v", i, perr)
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		require.NoError(t, e)
	}
	require.LessOrEqual(t, int(maxObserved.Load()), maxConcurrent, "server must enforce --max-concurrent semaphore")
	require.GreaterOrEqual(t, int(maxObserved.Load()), 2, "concurrent executions should actually overlap")
}

func TestMidFlightClientDisconnectAndCancellation(t *testing.T) {
	skipServeOnDarwin(t)
	started := make(chan struct{}, 8)
	cancelled := make(chan struct{}, 8)

	slowExec := func(ctx context.Context, args []string, stdout, _ io.Writer) int {
		if strings.Contains(strings.Join(args, " "), "fast") {
			_, _ = io.WriteString(stdout, `{"schema":"omf.version/v2","ok":true,"command":"version","data":{"fast":true}}`)
			return 0
		}
		started <- struct{}{}
		if strings.Contains(strings.Join(args, " "), "ndjson") {
			_, _ = io.WriteString(stdout, "{\"type\":\"meta\",\"seq\":1}\n")
		}
		select {
		case <-ctx.Done():
			cancelled <- struct{}{}
			return 130
		case <-time.After(10 * time.Second):
			return 0
		}
	}

	readyPath := filepath.Join(t.TempDir(), "cancel-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		MaxConcurrent: 2,
		ReadyFile:     readyPath,
		Version:       buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:      slowExec,
		Stderr:        io.Discard,
	})
	require.NoError(t, err)

	srvCtx, cancelSrv := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(srvCtx) }()
	defer func() {
		cancelSrv()
		require.NoError(t, <-done)
	}()

	info := waitReadyFile(t, readyPath)
	cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint, Timeout: 10 * time.Second})
	require.NoError(t, err)
	defer cl.Close()

	// 1. Cancel a buffered /rpc call mid-flight.
	rpcCtx, cancelRPC := context.WithCancel(t.Context())
	rpcErrCh := make(chan error, 1)
	go func() {
		_, rerr := cl.Exec(rpcCtx, rpc.ExecParams{Args: []string{"slow-rpc"}})
		rpcErrCh <- rerr
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("slow rpc never started")
	}
	cancelRPC()
	require.Error(t, <-rpcErrCh)
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not propagate client disconnect/cancellation to /rpc executor")
	}

	// 2. Cancel a live /stream call mid-flight after receiving the first frame.
	streamCtx, cancelStream := context.WithCancel(t.Context())
	streamErrCh := make(chan error, 1)
	go func() {
		streamErrCh <- cl.ExecStream(streamCtx, rpc.ExecParams{Args: []string{"slow-stream"}}, func(_ []byte) error {
			cancelStream()
			return context.Canceled
		})
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("slow stream never started")
	}
	require.Error(t, <-streamErrCh)
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("server did not propagate client disconnect/cancellation to /stream executor")
	}

	// 3. Verify concurrency slots were fully released and server handles fresh requests immediately.
	res, err := cl.Exec(t.Context(), rpc.ExecParams{Args: []string{"fast"}})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
}

func TestAbruptRawTCPDisconnectHalfClosedAndOversizedBody(t *testing.T) {
	skipServeOnDarwin(t)
	readyPath := filepath.Join(t.TempDir(), "tcp-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		MaxBodyBytes: 1024,
		ReadyFile:    readyPath,
		Version:      buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:     liveExecutor(),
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
	hostPort := strings.TrimPrefix(info.Endpoint, "http://")

	// 1. Abrupt TCP close after truncated HTTP request line.
	conn1, err := net.DialTimeout("tcp", hostPort, 2*time.Second)
	require.NoError(t, err)
	_, _ = conn1.Write([]byte("POST /rpc HTTP/1.1\r\nHost: localhost\r\n"))
	_ = conn1.Close()

	// 2. Half-closed body: promise Content-Length: 4096, send 12 bytes, then close.
	conn2, err := net.DialTimeout("tcp", hostPort, 2*time.Second)
	require.NoError(t, err)
	_, _ = conn2.Write([]byte("POST /rpc HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: 4096\r\n\r\n{\"jsonrpc\":"))
	_ = conn2.Close()

	// 3. Oversized body (> MaxBodyBytes=1024) must return 413 JSON-RPC error cleanly.
	huge := `{"jsonrpc":"2.0","id":1,"method":"omf.ping","params":{"pad":"` + strings.Repeat("A", 2048) + `"}}`
	resp, err := http.Post(info.Endpoint+"/rpc", "application/json", strings.NewReader(huge))
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)
	require.True(t, json.Valid(body), "oversized body should still return valid JSON-RPC error: %s", string(body))

	// 4. Server must remain completely healthy afterward.
	cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint})
	require.NoError(t, err)
	defer cl.Close()
	p, err := cl.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, p.OK)
}

func TestGracefulShutdownDrainsInFlightRequests(t *testing.T) {
	skipServeOnDarwin(t)
	started := make(chan struct{}, 1)
	slowExec := func(_ context.Context, _ []string, stdout, _ io.Writer) int {
		started <- struct{}{}
		time.Sleep(150 * time.Millisecond)
		_, _ = io.WriteString(stdout, `{"schema":"omf.version/v2","ok":true,"command":"version","data":{"drained":true}}`)
		return 0
	}

	readyPath := filepath.Join(t.TempDir(), "drain-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      buildinfo.Info{Version: "v1.4.0-pre5-test"},
		Executor:     slowExec,
		Stderr:       io.Discard,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	info := waitReadyFile(t, readyPath)
	cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint, Timeout: 5 * time.Second})
	require.NoError(t, err)
	defer cl.Close()

	resCh := make(chan *rpc.ExecResult, 1)
	errCh := make(chan error, 1)
	go func() {
		r, rerr := cl.Exec(context.Background(), rpc.ExecParams{Args: []string{"version"}})
		resCh <- r
		errCh <- rerr
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("in-flight request never started")
	}

	// Trigger graceful shutdown while request is mid-flight.
	cancel()

	require.NoError(t, <-errCh)
	res := <-resCh
	require.NotNil(t, res)
	require.Equal(t, 0, res.ExitCode)
	require.NoError(t, <-done)
}
