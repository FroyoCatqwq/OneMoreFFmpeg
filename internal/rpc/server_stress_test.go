package rpc_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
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

// TestRPCServerSustainedStressAndGoroutineStability hammers the live JSON-RPC
// 2.0 + /stream server with 120 concurrent mixed requests (unary, batch,
// streaming with early breaks, healthz) via pkg/rpcclient + failsafe-go retry,
// verifying semaphore enforcement, zero errors, and post-shutdown goroutine cleanup.
func TestRPCServerSustainedStressAndGoroutineStability(t *testing.T) {
	skipServeOnDarwin(t)
	runtime.GC()
	baselineGoroutines := runtime.NumGoroutine()

	const (
		maxConcurrent = 6
		totalTasks    = 120
	)
	var active, peak atomic.Int32
	stressExec := func(ctx context.Context, args []string, stdout, _ io.Writer) int {
		cur := active.Add(1)
		for {
			prev := peak.Load()
			if cur <= prev || peak.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer active.Add(-1)

		select {
		case <-time.After(4 * time.Millisecond):
		case <-ctx.Done():
			return 130
		}
		if strings.Contains(strings.Join(args, " "), "ndjson") {
			for i := 1; i <= 5; i++ {
				if ctx.Err() != nil {
					return 130
				}
				_, _ = fmt.Fprintf(stdout, "{\"type\":\"item\",\"seq\":%d,\"item\":{\"idx\":%d}}\n", i, i)
			}
			_, _ = io.WriteString(stdout, "{\"type\":\"end\",\"seq\":6,\"count\":5,\"exit_code\":0}\n")
		} else {
			_, _ = io.WriteString(stdout, `{"schema":"omf.version/v2","ok":true,"command":"version","data":{"stress":true}}`)
		}
		return 0
	}

	readyPath := filepath.Join(t.TempDir(), "stress-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		MaxConcurrent: maxConcurrent,
		ReadyFile:     readyPath,
		Version:       buildinfo.Info{Version: "v1.4.0-stress"},
		Executor:      stressExec,
		Stderr:        io.Discard,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()

	info := waitReadyFile(t, readyPath)
	ep, err := rpcclient.ParseEndpoint(info.Endpoint, "")
	require.NoError(t, err)

	client, err := rpcclient.New(rpcclient.Config{
		Endpoint:   ep,
		Timeout:    15 * time.Second,
		MaxRetries: 2,
		RetryDelay: 10 * time.Millisecond,
	})
	require.NoError(t, err)

	var wg sync.WaitGroup
	errs := make(chan error, totalTasks)
	for i := range totalTasks {
		wg.Go(func() {
			switch i % 4 {
			case 0:
				res, rerr := client.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"version"}})
				if rerr != nil || res.ExitCode != 0 {
					errs <- fmt.Errorf("exec %d: err=%v res=%+v", i, rerr, res)
				}
			case 1:
				var frames int
				for _, ferr := range client.StreamFrames(t.Context(), rpcclient.ExecParams{Args: []string{"version"}}) {
					if ferr != nil {
						errs <- fmt.Errorf("stream %d: %w", i, ferr)
						return
					}
					frames++
					if i%8 == 1 && frames == 2 {
						break // test early-break iterator cancellation under load
					}
				}
				if frames < 2 {
					errs <- fmt.Errorf("stream %d yielded only %d frames", i, frames)
				}
			case 2:
				batch := `[
					{"jsonrpc":"2.0","id":1,"method":"omf.ping"},
					{"jsonrpc":"2.0","method":"omf.ping"},
					{"jsonrpc":"2.0","id":2,"method":"omf.version","params":{"detail":"compact"}}
				]`
				resp, herr := http.Post(info.Endpoint+"/rpc", "application/json", strings.NewReader(batch))
				if herr != nil {
					errs <- fmt.Errorf("batch %d: %w", i, herr)
					return
				}
				var items []json.RawMessage
				decErr := json.NewDecoder(resp.Body).Decode(&items)
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusOK || decErr != nil || len(items) != 2 {
					errs <- fmt.Errorf("batch %d: status=%d len=%d err=%v", i, resp.StatusCode, len(items), decErr)
				}
			case 3:
				p, perr := client.Ping(t.Context())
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

	require.LessOrEqual(t, int(peak.Load()), maxConcurrent, "concurrency ceiling exceeded")
	require.GreaterOrEqual(t, int(peak.Load()), 2, "expected overlapping concurrent execution")

	client.Close()
	cancel()
	require.NoError(t, <-done)

	// Allow HTTP keep-alive goroutines to settle and verify no sustained goroutine leak.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		if runtime.NumGoroutine() <= baselineGoroutines+12 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	after := runtime.NumGoroutine()
	require.LessOrEqual(t, after, baselineGoroutines+12, "possible goroutine leak: before=%d after=%d", baselineGoroutines, after)
}
