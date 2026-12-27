package netpolicy

import (
	"crypto/tls"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

const (
	envDisableHTTP3          = "OMF_DISABLE_HTTP3"
	envDisableQUICBufferWarn = "QUIC_GO_DISABLE_RECEIVE_BUFFER_WARNING"
	maxH3HandshakeWait       = 1500 * time.Millisecond
	maxFailedH3Hosts         = 1024
)

func init() {
	suppressQUICReceiveBufferWarning()
}

// suppressQUICReceiveBufferWarning prevents quic-go from printing noisy
// "failed to sufficiently increase receive buffer size" lines via Go's stdlib
// log package on Linux hosts with default net.core.rmem_max (e.g. RHEL/Alma 8
// at 208 kiB). Respects an explicit user value if already set in the environment.
func suppressQUICReceiveBufferWarning() {
	if _, exists := os.LookupEnv(envDisableQUICBufferWarn); !exists {
		_ = os.Setenv(envDisableQUICBufferWarn, "true")
	}
}

// NewRoundTripper constructs an HTTP RoundTripper with HTTP/3 (QUIC) support
// backed by automatic fallback to HTTP/2 and HTTP/1.1.
func NewRoundTripper(timeout time.Duration, explicitProxy string) (http.RoundTripper, error) {
	return NewRoundTripperWithCA(timeout, explicitProxy, "")
}

// NewRoundTripperWithCA constructs an HTTP RoundTripper with HTTP/3 (QUIC)
// support, optional PEM CA bundle, and automatic fallback to HTTP/2 / HTTP/1.1.
// When a proxy is active or the target is plain HTTP / loopback, requests go
// directly through the underlying *http.Transport.
func NewRoundTripperWithCA(timeout time.Duration, explicitProxy, caPath string) (http.RoundTripper, error) {
	return NewRoundTripperWithConfig(timeout, explicitProxy, caPath, true)
}

// NewRoundTripperWithConfig constructs an HTTP RoundTripper with optional PEM
// CA bundle and configurable opportunistic HTTP/3 (QUIC) fallback.
// OMF_DISABLE_HTTP3=1 always disables HTTP/3 regardless of enableHTTP3.
func NewRoundTripperWithConfig(timeout time.Duration, explicitProxy, caPath string, enableHTTP3 bool) (http.RoundTripper, error) {
	base, err := NewTransportWithCA(timeout, explicitProxy, caPath)
	if err != nil {
		return nil, err
	}
	if !enableHTTP3 {
		return base, nil
	}
	return WrapHTTP3Fallback(base, timeout), nil
}

// WrapHTTP3Fallback wraps base (*http.Transport) with an opportunistic HTTP/3
// (QUIC) RoundTripper powered by github.com/quic-go/quic-go/http3.
//
// HTTP/3 is attempted only for direct HTTPS GET/HEAD requests to non-loopback
// hosts when no proxy applies and OMF_DISABLE_HTTP3 is not set. On any QUIC or
// HTTP/3 failure, the host is cached as H3-unsupported for the lifetime of this
// transport and the request falls back transparently to base (HTTP/2 / HTTP/1.1).
func WrapHTTP3Fallback(base *http.Transport, timeout time.Duration) http.RoundTripper {
	if base == nil {
		return http.DefaultTransport
	}
	if isHTTP3Disabled() {
		return base
	}
	suppressQUICReceiveBufferWarning()
	handshake := timeout
	if handshake <= 0 || handshake > maxH3HandshakeWait {
		handshake = maxH3HandshakeWait
	}
	var tlsCfg *tls.Config
	if base.TLSClientConfig != nil {
		tlsCfg = base.TLSClientConfig.Clone()
	} else {
		tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return &http3FallbackTransport{
		base: base,
		h3: &http3.Transport{
			TLSClientConfig: tlsCfg,
			QUICConfig: &quic.Config{
				HandshakeIdleTimeout:  handshake,
				MaxIdleTimeout:        45 * time.Second,
				KeepAlivePeriod:       15 * time.Second,
				MaxIncomingStreams:    128,
				MaxIncomingUniStreams: 64,
				Allow0RTT:             false,
			},
		},
		failedHosts: make(map[string]struct{}),
	}
}

type http3FallbackTransport struct {
	base        *http.Transport
	h3          *http3.Transport
	mu          sync.RWMutex
	failedHosts map[string]struct{}
}

func (t *http3FallbackTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !t.shouldTryHTTP3(req) {
		return t.base.RoundTrip(req)
	}
	resp, err := t.h3.RoundTrip(req)
	if err == nil {
		return resp, nil
	}
	if req.Context() != nil && req.Context().Err() != nil {
		return nil, err
	}
	t.markHostFailed(req.URL.Host)
	return t.base.RoundTrip(req)
}

func (t *http3FallbackTransport) CloseIdleConnections() {
	t.base.CloseIdleConnections()
	t.h3.CloseIdleConnections()
}

// Close releases both idle TCP connections and underlying QUIC/UDP sockets.
func (t *http3FallbackTransport) Close() error {
	t.base.CloseIdleConnections()
	return t.h3.Close()
}

// BaseTransport exposes the underlying *http.Transport so callers wrapping this
// RoundTripper (such as customurl/urlpolicy) can safely clone and customize TLS/CA.
func (t *http3FallbackTransport) BaseTransport() *http.Transport {
	return t.base
}

func (t *http3FallbackTransport) shouldTryHTTP3(req *http.Request) bool {
	if req == nil || req.URL == nil || isHTTP3Disabled() {
		return false
	}
	if !strings.EqualFold(req.URL.Scheme, "https") {
		return false
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if method != "" && method != http.MethodGet && method != http.MethodHead {
		return false
	}
	host := req.URL.Hostname()
	if host == "" || IsLoopbackHost(host) || isKnownNonHTTP3Host(host) {
		return false
	}
	if t.base.Proxy != nil {
		if proxyURL, err := t.base.Proxy(req); err != nil || proxyURL != nil {
			return false
		}
	}
	t.mu.RLock()
	_, failed := t.failedHosts[strings.ToLower(req.URL.Host)]
	t.mu.RUnlock()
	return !failed
}

func (t *http3FallbackTransport) markHostFailed(host string) {
	key := strings.ToLower(strings.TrimSpace(host))
	if key == "" {
		return
	}
	t.mu.Lock()
	if len(t.failedHosts) < maxFailedH3Hosts {
		t.failedHosts[key] = struct{}{}
	}
	t.mu.Unlock()
}

func isHTTP3Disabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(envDisableHTTP3)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// isKnownNonHTTP3Host reports hosts that do not advertise HTTP/3 (QUIC) over
// UDP 443; skipping them avoids burning HandshakeIdleTimeout on every CLI run.
func isKnownNonHTTP3Host(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "api.github.com", "github.com", "uploads.github.com":
		return true
	default:
		return false
	}
}
