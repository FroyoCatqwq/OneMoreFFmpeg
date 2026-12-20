package rpc

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/stretchr/testify/require"
)

func newTestRPCServer(t *testing.T, exec CommandExecutor, mutate func(*ServerConfig)) *Server {
	t.Helper()
	if runtime.GOOS == "darwin" {
		t.Skip("one-more-ffmpeg serve is intentionally disabled on macOS (client-only)")
	}
	cfg := ServerConfig{
		Listen:         "http://127.0.0.1:0",
		InsecureHTTP:   true,
		MaxConcurrent:  4,
		RequestTimeout: 2 * time.Second,
		MaxBodyBytes:   64 * 1024,
		Version:        buildinfo.Info{Version: "test-edge"},
		Executor:       exec,
		Stderr:         io.Discard,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	srv, err := NewServer(cfg)
	require.NoError(t, err)
	return srv
}

func TestRPCProtocolMethodGuardsAndCORS(t *testing.T) {
	srv := newTestRPCServer(t, func(_ context.Context, _ []string, stdout, _ io.Writer) int {
		_, _ = stdout.Write([]byte(`{"schema":"omf.envelope/v2","ok":true,"data":{}}` + "\n"))
		return 0
	}, nil)

	t.Run("GET /rpc returns 405 with Allow POST", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/rpc", nil)
		rec := httptest.NewRecorder()
		srv.withCORS(srv.handleRPC)(rec, req)
		require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
		require.Equal(t, http.MethodPost, rec.Header().Get("Allow"))
		require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("POST /healthz returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
		rec := httptest.NewRecorder()
		srv.withCORS(srv.handleHealthz)(rec, req)
		require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	})

	t.Run("OPTIONS preflight returns 204 with CORS headers", func(t *testing.T) {
		for _, path := range []string{"/rpc", "/stream", "/healthz"} {
			req := httptest.NewRequest(http.MethodOptions, path, nil)
			rec := httptest.NewRecorder()
			srv.withCORS(srv.handleRPC)(rec, req)
			require.Equal(t, http.StatusNoContent, rec.Code)
			require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
			require.Contains(t, rec.Header().Get("Access-Control-Allow-Methods"), "POST")
		}
	})
}

func TestRPCNotificationAndBatchBoundaries(t *testing.T) {
	srv := newTestRPCServer(t, func(_ context.Context, _ []string, stdout, _ io.Writer) int {
		_, _ = stdout.Write([]byte(`{"schema":"omf.envelope/v2","ok":true,"data":{}}` + "\n"))
		return 0
	}, nil)

	t.Run("single notification returns 204 No Content", func(t *testing.T) {
		body := `{"jsonrpc":"2.0","method":"omf.ping"}`
		req := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(body))
		rec := httptest.NewRecorder()
		srv.handleRPC(rec, req)
		require.Equal(t, http.StatusNoContent, rec.Code)
		require.Empty(t, rec.Body.String())
	})

	t.Run("all-notification batch returns 204 No Content", func(t *testing.T) {
		body := `[{"jsonrpc":"2.0","method":"omf.ping"},{"jsonrpc":"2.0","method":"omf.methods"}]`
		req := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(body))
		rec := httptest.NewRecorder()
		srv.handleRPC(rec, req)
		require.Equal(t, http.StatusNoContent, rec.Code)
	})

	t.Run("mixed batch omits notification and returns responses for IDs", func(t *testing.T) {
		body := `[{"jsonrpc":"2.0","id":1,"method":"omf.ping"},{"jsonrpc":"2.0","method":"omf.ping"},{"jsonrpc":"2.0","id":2,"method":"omf.methods"}]`
		req := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(body))
		rec := httptest.NewRecorder()
		srv.handleRPC(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		var items []map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &items))
		require.Len(t, items, 2)
	})

	t.Run("empty batch returns 400 Invalid Request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(`[]`))
		rec := httptest.NewRecorder()
		srv.handleRPC(rec, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
		require.Contains(t, rec.Body.String(), "empty JSON-RPC batch")
	})

	t.Run("64-item batch succeeds and 65-item batch is rejected", func(t *testing.T) {
		makeBatch := func(n int) string {
			items := make([]string, n)
			for i := range n {
				items[i] = `{"jsonrpc":"2.0","id":` + string(rune('1'+i%9)) + `,"method":"omf.ping"}`
			}
			return "[" + strings.Join(items, ",") + "]"
		}

		req64 := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(makeBatch(64)))
		rec64 := httptest.NewRecorder()
		srv.handleRPC(rec64, req64)
		require.Equal(t, http.StatusOK, rec64.Code)
		var resp64 []json.RawMessage
		require.NoError(t, json.Unmarshal(rec64.Body.Bytes(), &resp64))
		require.Len(t, resp64, 64)

		req65 := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(makeBatch(65)))
		rec65 := httptest.NewRecorder()
		srv.handleRPC(rec65, req65)
		require.Equal(t, http.StatusBadRequest, rec65.Code)
		require.Contains(t, rec65.Body.String(), "exceeds limit")
	})
}

func TestRPCPerRequestTimeoutCancelsExecutorAndReleasesSlot(t *testing.T) {
	var canceled atomic.Bool
	srv := newTestRPCServer(t, func(ctx context.Context, _ []string, stdout, _ io.Writer) int {
		select {
		case <-ctx.Done():
			canceled.Store(true)
			return 124
		case <-time.After(3 * time.Second):
			_, _ = stdout.Write([]byte(`{"ok":true}` + "\n"))
			return 0
		}
	}, func(cfg *ServerConfig) {
		cfg.MaxConcurrent = 1
		cfg.RequestTimeout = 150 * time.Millisecond
	})

	body := `{"jsonrpc":"2.0","id":1,"method":"omf.exec","params":{"args":["version"],"timeout_ms":100}}`
	req := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.handleRPC(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, canceled.Load(), "executor context must be canceled on timeout")

	// Verify concurrency slot was released by running omf.ping immediately after.
	pingReq := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"omf.ping"}`))
	pingRec := httptest.NewRecorder()
	srv.handleRPC(pingRec, pingReq)
	require.Equal(t, http.StatusOK, pingRec.Code)
	require.Contains(t, pingRec.Body.String(), `"ready"`)
}

func TestRPCStreamValidationAndOversizedBody(t *testing.T) {
	srv := newTestRPCServer(t, func(_ context.Context, _ []string, stdout, _ io.Writer) int {
		_, _ = stdout.Write([]byte(`{"type":"meta","seq":1,"schema":"omf.version/v2","command":"version"}` + "\n"))
		_, _ = stdout.Write([]byte(`{"type":"end","seq":2,"count":0,"exit_code":0}` + "\n"))
		return 0
	}, func(cfg *ServerConfig) {
		cfg.MaxBodyBytes = 1024
	})

	t.Run("GET /stream returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/stream", nil)
		rec := httptest.NewRecorder()
		srv.handleStream(rec, req)
		require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	})

	t.Run("malformed JSON on /stream returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/stream", strings.NewReader(`{bad`))
		rec := httptest.NewRecorder()
		srv.handleStream(rec, req)
		require.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("oversized body on /rpc returns 413", func(t *testing.T) {
		big := bytes.Repeat([]byte("a"), 2048)
		req := httptest.NewRequest(http.MethodPost, "/rpc", bytes.NewReader(big))
		rec := httptest.NewRecorder()
		srv.handleRPC(rec, req)
		require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	})
}

func TestParseEndpointInvalidInputs(t *testing.T) {
	invalid := []string{
		"ftp://127.0.0.1:8080",
		"https://127.0.0.1:8443",
		"http://",
		"unix://",
		"pipe://",
	}
	for _, raw := range invalid {
		_, err := ParseEndpoint(raw)
		require.Error(t, err, "expected ParseEndpoint(%q) to fail", raw)
	}
}
