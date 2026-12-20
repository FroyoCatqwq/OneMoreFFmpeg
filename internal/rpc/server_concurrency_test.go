package rpc_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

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
		Version:       buildinfo.Info{Version: "v1.4.0-pre6-test"},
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
		if strings.Contains(strings.Join(args, " "), "version") {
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
		Version:       buildinfo.Info{Version: "v1.4.0-pre6-test"},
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

	rpcCtx, cancelRPC := context.WithCancel(t.Context())
	rpcErrCh := make(chan error, 1)
	go func() {
		_, rerr := cl.Exec(rpcCtx, rpc.ExecParams{Args: []string{"capabilities", "encoders"}})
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

	streamCtx, cancelStream := context.WithCancel(t.Context())
	streamErrCh := make(chan error, 1)
	go func() {
		streamErrCh <- cl.ExecStream(streamCtx, rpc.ExecParams{Args: []string{"capabilities", "decoders"}}, func(_ []byte) error {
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

	res, err := cl.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}})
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
		Version:      buildinfo.Info{Version: "v1.4.0-pre6-test"},
		Engine:       liveEngine(),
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

	conn1, err := net.DialTimeout("tcp", hostPort, 2*time.Second)
	require.NoError(t, err)
	_, _ = conn1.Write([]byte("POST /rpc HTTP/1.1\r\nHost: localhost\r\n"))
	_ = conn1.Close()

	conn2, err := net.DialTimeout("tcp", hostPort, 2*time.Second)
	require.NoError(t, err)
	_, _ = conn2.Write([]byte("POST /rpc HTTP/1.1\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: 4096\r\n\r\n{\"jsonrpc\":"))
	_ = conn2.Close()

	huge := `{"pad":"` + strings.Repeat("A", 2048) + `"}`
	resp, err := http.Post(info.Endpoint+rpcclient.SpecPing.Procedure, "application/json", strings.NewReader(huge))
	require.NoError(t, err)
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	require.GreaterOrEqual(t, resp.StatusCode, 400)
	require.True(t, json.Valid(body), "oversized body should still return valid Connect JSON error: %s", string(body))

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
		Version:      buildinfo.Info{Version: "v1.4.0-pre6-test"},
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

	cancel()

	require.NoError(t, <-errCh)
	res := <-resCh
	require.NotNil(t, res)
	require.Equal(t, 0, res.ExitCode)
	require.NoError(t, <-done)
}
