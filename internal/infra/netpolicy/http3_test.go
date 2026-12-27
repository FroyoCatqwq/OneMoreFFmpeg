package netpolicy

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestHTTP3FallbackSkipsLoopbackAndProxy(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	base := srv.Client().Transport.(*http.Transport).Clone()
	rt := WrapHTTP3Fallback(base, 2*time.Second)
	client := &http.Client{Transport: rt, Timeout: 5 * time.Second}

	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("expected loopback HTTPS fallback to succeed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	h3rt, ok := rt.(*http3FallbackTransport)
	if !ok {
		t.Fatalf("expected *http3FallbackTransport, got %T", rt)
	}
	defer h3rt.CloseIdleConnections()

	// Proxy-enabled requests must bypass HTTP/3.
	proxiedBase, err := NewTransport(2*time.Second, "http://127.0.0.1:10808")
	if err != nil {
		t.Fatalf("NewTransport proxy: %v", err)
	}
	proxiedRT := WrapHTTP3Fallback(proxiedBase, 2*time.Second).(*http3FallbackTransport)
	defer proxiedRT.CloseIdleConnections()

	req, _ := http.NewRequest(http.MethodGet, "https://example.com/file.tar.xz", nil)
	if proxiedRT.shouldTryHTTP3(req) {
		t.Fatalf("expected proxied request to bypass HTTP/3")
	}

	// Non-GET/HEAD requests must bypass HTTP/3.
	postReq, _ := http.NewRequest(http.MethodPost, "https://example.com/upload", nil)
	directBase, _ := NewTransport(2*time.Second, "")
	directBase.Proxy = nil
	directRT := WrapHTTP3Fallback(directBase, 2*time.Second).(*http3FallbackTransport)
	defer directRT.CloseIdleConnections()
	if directRT.shouldTryHTTP3(postReq) {
		t.Fatalf("expected POST request to bypass HTTP/3")
	}
	if !directRT.shouldTryHTTP3(req) {
		t.Fatalf("expected direct HTTPS GET request to attempt HTTP/3")
	}

	// Negative host cache suppresses subsequent HTTP/3 attempts.
	directRT.markHostFailed(req.URL.Host)
	if directRT.shouldTryHTTP3(req) {
		t.Fatalf("expected host marked failed to bypass HTTP/3")
	}

	// Known non-HTTP/3 GitHub hosts must skip UDP handshake attempts.
	ghReq, _ := http.NewRequest(http.MethodGet, "https://api.github.com/repos/FFmpeg-Builds/FFmpeg-Builds/releases/tags/latest", nil)
	if directRT.shouldTryHTTP3(ghReq) {
		t.Fatalf("expected api.github.com to bypass HTTP/3")
	}
}

func TestHTTP3SuppressesQUICBufferWarning(t *testing.T) {
	if got := os.Getenv(envDisableQUICBufferWarn); got != "true" {
		t.Fatalf("expected %s=true by default, got %q", envDisableQUICBufferWarn, got)
	}
}

func TestHTTP3DisabledByEnv(t *testing.T) {
	t.Setenv(envDisableHTTP3, "1")
	base, err := NewTransport(2*time.Second, "")
	if err != nil {
		t.Fatalf("NewTransport: %v", err)
	}
	rt := WrapHTTP3Fallback(base, 2*time.Second)
	if rt != base {
		t.Fatalf("expected OMF_DISABLE_HTTP3=1 to return base transport directly")
	}
}

func TestHTTP3FallbackCloseAndBoundedFailedHosts(t *testing.T) {
	base, err := NewTransport(2*time.Second, "")
	if err != nil {
		t.Fatalf("NewTransport: %v", err)
	}
	rt, ok := WrapHTTP3Fallback(base, 2*time.Second).(*http3FallbackTransport)
	if !ok {
		t.Fatalf("expected *http3FallbackTransport")
	}
	if rt.BaseTransport() != base {
		t.Fatalf("BaseTransport() did not return underlying *http.Transport")
	}
	for i := range maxFailedH3Hosts + 250 {
		rt.markHostFailed(fmt.Sprintf("host-%d.example:443", i))
	}
	rt.mu.RLock()
	n := len(rt.failedHosts)
	rt.mu.RUnlock()
	if n != maxFailedH3Hosts {
		t.Fatalf("expected failedHosts capped at %d, got %d", maxFailedH3Hosts, n)
	}
	if err := rt.Close(); err != nil {
		t.Fatalf("Close() returned error: %v", err)
	}
}
