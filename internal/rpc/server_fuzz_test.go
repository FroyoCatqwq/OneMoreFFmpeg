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
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

// FuzzRPCRequestDecodeAndDispatch fuzzes raw Connect-RPC v2 HTTP request bodies
// directly against Server.Handler() to verify zero panics and bounded responses.
func FuzzRPCRequestDecodeAndDispatch(f *testing.F) {
	if runtime.GOOS == "darwin" {
		f.Skip("one-more-ffmpeg serve is intentionally disabled on macOS (client-only)")
	}
	seeds := [][]byte{
		[]byte(`{}`),
		[]byte(`{"args":["version"]}`),
		[]byte(`{"args":["serve"]}`),
		[]byte(`{"args":["version","--output","bad.json"]}`),
		[]byte(`[]`),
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
	h := srv.Handler()

	f.Fuzz(func(t *testing.T, payload []byte) {
		procs := []string{
			rpcclient.SpecExec.Procedure,
			rpcclient.SpecValidate.Procedure,
			rpcclient.SpecCapabilitiesTopic.Procedure,
			rpcclient.SpecCapabilitiesCommonArgs.Procedure,
			rpcclient.SpecCapabilitiesInspect.Procedure,
			rpcclient.SpecCapabilitiesBatch.Procedure,
			rpcclient.SpecCapabilitiesCheckArgs.Procedure,
		}
		proc := procs[0]
		if len(payload) > 0 {
			proc = procs[int(payload[0])%len(procs)]
		}
		req := httptest.NewRequest(http.MethodPost, proc, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if len(payload)%2 == 1 {
			req.Header.Set("Accept", "application/x-ndjson")
		}
		req.Header.Set("X-Request-Id", string(payload))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == 0 {
			t.Fatalf("expected non-zero HTTP status code")
		}
		_ = hasValidBearerToken(string(payload), []byte("fuzz-secret"))
		_ = isValidRequestID(string(payload))
	})
}
