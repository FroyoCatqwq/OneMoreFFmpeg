package rpc_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestDynamicRPCRapidPropertyTests(t *testing.T) {
	skipServeOnDarwin(t)
	eng := liveEngine()
	readyPath := filepath.Join(t.TempDir(), "rapid-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		MaxConcurrent: 8,
		ReadyFile:     readyPath,
		Version:       buildinfo.Info{Version: "v1.4.0-pre6-test"},
		Engine:        eng,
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

	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			p, perr := cl.Ping(t.Context())
			require.NoError(t, perr)
			require.True(t, p.OK)
		})
	}
	wg.Wait()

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
			verData, verr := eng.Version(context.Background())
			if verr != nil {
				rt.Fatalf("direct engine version failed: %v", verr)
			}
			directRaw, rerr := contractv2.RenderSingleBytes(contractv2.RenderOptions{
				Command:   "version",
				Data:      verData,
				Format:    contractv2.FormatJSON,
				Detail:    detail,
				DetailSet: true,
			})
			if rerr != nil {
				rt.Fatalf("direct render failed: %v", rerr)
			}
			var gotMap, wantMap map[string]any
			if err := json.Unmarshal(res.Payload, &gotMap); err != nil {
				rt.Fatalf("invalid rpc payload json: %v", err)
			}
			if err := json.Unmarshal(directRaw, &wantMap); err != nil {
				rt.Fatalf("invalid direct payload json: %v", err)
			}
			if gotMap["schema"] != wantMap["schema"] || gotMap["ok"] != wantMap["ok"] {
				rt.Fatalf("mismatch rpc=%v direct=%v", gotMap, wantMap)
			}

		case "unknown_method":
			m := "NonExistent" + rapid.StringMatching(`[a-z0-9_]{1,16}`).Draw(rt, "method")
			_, rerr := cl.CallRaw(context.Background(), m, nil)
			if rerr == nil || !strings.Contains(rerr.Error(), "unimplemented") {
				rt.Fatalf("expected unimplemented for unknown procedure %q, got %v", m, rerr)
			}

		case "malformed_json":
			garbage := rapid.StringOfN(rapid.Rune(), 1, 64, 64).Draw(rt, "garbage")
			if json.Valid([]byte(garbage)) {
				garbage = "{" + garbage
			}
			resp, herr := http.Post(info.Endpoint+"/omf.v2.Service/Ping", "application/json", strings.NewReader(garbage))
			if herr != nil {
				rt.Fatalf("http post failed: %v", herr)
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if !json.Valid(body) {
				rt.Fatalf("expected valid Connect JSON error response for garbage %q, got %q", garbage, string(body))
			}
		}
	})
}
