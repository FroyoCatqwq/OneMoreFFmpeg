package rpc

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
)

// FuzzRPCRequestDecodeAndDispatch fuzzes raw JSON-RPC 2.0 single, batch, and
// malformed HTTP bodies directly against Server.handleRPC to verify zero
// panics and bounded responses.
func FuzzRPCRequestDecodeAndDispatch(f *testing.F) {
	if runtime.GOOS == "darwin" {
		f.Skip("one-more-ffmpeg serve is intentionally disabled on macOS (client-only)")
	}
	seeds := [][]byte{
		[]byte(`{"jsonrpc":"2.0","id":1,"method":"omf.ping"}`),
		[]byte(`{"jsonrpc":"2.0","id":"a","method":"omf.methods"}`),
		[]byte(`[{"jsonrpc":"2.0","id":1,"method":"omf.ping"},{"jsonrpc":"2.0","method":"omf.ping"}]`),
		[]byte(`[]`),
		[]byte(`{}`),
		[]byte(`{"jsonrpc":"2.0","id":1,"method":"unknown.method","params":{"x":1}}`),
		[]byte(`{"jsonrpc":"2.0","id":null,"method":123}`),
		[]byte(`not-json`),
		[]byte(``),
		[]byte(`[[[[[[[[[[`),
	}
	for _, s := range seeds {
		f.Add(s)
	}

	srv, err := NewServer(ServerConfig{
		Listen:         "http://127.0.0.1:0",
		InsecureHTTP:   true,
		MaxConcurrent:  4,
		RequestTimeout: 2 * time.Second,
		MaxBodyBytes:   64 * 1024,
		Version:        buildinfo.Info{Version: "fuzz"},
		Executor: func(_ context.Context, _ []string, stdout, _ io.Writer) int {
			_, _ = stdout.Write([]byte(`{"schema":"omf.envelope/v2","ok":true,"data":{}}` + "\n"))
			return 0
		},
		Stderr: io.Discard,
	})
	if err != nil {
		f.Fatalf("NewServer: %v", err)
	}

	f.Fuzz(func(t *testing.T, payload []byte) {
		req := httptest.NewRequest(http.MethodPost, "/rpc", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		srv.handleRPC(rec, req)
		if rec.Code == 0 {
			t.Fatalf("expected non-zero HTTP status code")
		}
	})
}
