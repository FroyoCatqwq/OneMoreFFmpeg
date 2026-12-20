package rpc

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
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
	h := srv.Handler()

	t.Run("POST /healthz returns 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	})

	t.Run("GET /healthz returns 200 with PingResult JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		require.Contains(t, rec.Body.String(), `"ready"`)
	})

	t.Run("OPTIONS preflight returns 204 with Connect CORS headers", func(t *testing.T) {
		for _, path := range []string{rpcclient.SpecPing.Procedure, rpcclient.SpecExecStream.Procedure, "/healthz"} {
			req := httptest.NewRequest(http.MethodOptions, path, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			require.Equal(t, http.StatusNoContent, rec.Code)
			require.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
			require.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Connect-Protocol-Version")
		}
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
	h := srv.Handler()

	body := `{"args":["version"],"timeout_ms":100}`
	req := httptest.NewRequest(http.MethodPost, rpcclient.SpecExec.Procedure, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, canceled.Load(), "executor context must be canceled on timeout")

	// Verify concurrency slot was released by running Ping immediately after.
	pingReq := httptest.NewRequest(http.MethodPost, rpcclient.SpecPing.Procedure, strings.NewReader(`{}`))
	pingReq.Header.Set("Content-Type", "application/json")
	pingRec := httptest.NewRecorder()
	h.ServeHTTP(pingRec, pingReq)
	require.Equal(t, http.StatusOK, pingRec.Code)
	require.Contains(t, pingRec.Body.String(), `"ready"`)
}

func TestRPCOversizedAndMalformedRequests(t *testing.T) {
	srv := newTestRPCServer(t, func(_ context.Context, _ []string, stdout, _ io.Writer) int {
		_, _ = stdout.Write([]byte(`{"schema":"omf.envelope/v2","ok":true,"data":{}}` + "\n"))
		return 0
	}, func(cfg *ServerConfig) {
		cfg.MaxBodyBytes = 1024
	})
	h := srv.Handler()

	t.Run("malformed JSON on Exec returns 4xx Connect error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, rpcclient.SpecExec.Procedure, strings.NewReader(`{bad`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.GreaterOrEqual(t, rec.Code, 400)
	})

	t.Run("oversized body returns 4xx error", func(t *testing.T) {
		big := bytes.Repeat([]byte("a"), 2048)
		req := httptest.NewRequest(http.MethodPost, rpcclient.SpecPing.Procedure, bytes.NewReader(big))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.GreaterOrEqual(t, rec.Code, 400)
	})
}

func TestParseEndpointInvalidInputs(t *testing.T) {
	invalid := []string{
		"ftp://127.0.0.1:8080",
		"http://",
		"https://",
		"unix://",
		"pipe://",
	}
	for _, raw := range invalid {
		_, err := ParseEndpoint(raw)
		require.Error(t, err, "expected ParseEndpoint(%q) to fail", raw)
	}
}
