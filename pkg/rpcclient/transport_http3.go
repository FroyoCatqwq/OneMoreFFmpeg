package rpcclient

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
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
	defaultH3ProbeTimeout    = 1500 * time.Millisecond
)

func init() {
	if _, exists := os.LookupEnv(envDisableQUICBufferWarn); !exists {
		_ = os.Setenv(envDisableQUICBufferWarn, "true")
	}
}

// TransportOptions configures TLS 1.3, QUIC/HTTP/3, HTTP/2, h2c, and deprecated HTTP/1.1 fallback.
type TransportOptions struct {
	Timeout                time.Duration
	TLSConfig              *tls.Config
	CAFile                 string
	ExpectedTLSFingerprint string
	InsecureSkipVerify     bool
	DisableHTTP3           bool
	DisableHTTP2           bool
	DisableHTTP1           bool
	Proxy                  ProxyFunc
}

// FallbackRoundTripper implements automatic protocol selection:
//   - HTTPS: HTTP/3 (QUIC) -> HTTP/2 -> HTTP/1.1 (deprecated; skipped when DisableHTTP1 or ForceProtocol=="h3").
//   - Plaintext HTTP: h2c (unencrypted HTTP/2) -> HTTP/1.1 (deprecated; skipped when DisableHTTP1 or ForceProtocol=="h2c").
//
// Non-idempotent POST bodies are never replayed mid-stream.
type FallbackRoundTripper struct {
	baseURL    string
	isHTTPS    bool
	forceProto string
	tcp        *http.Transport // HTTPS TCP (h2/h1.1) or plaintext HTTP/1.1 fallback
	h2c        *http.Transport // plaintext prior-knowledge h2c transport
	h3         *http3.Transport

	mu          sync.RWMutex
	probeOnce   sync.Once
	useH3       bool
	useH2C      bool
	lastProto   string
	h3Disabled  bool
	h2Disabled  bool
	h1Disabled  bool
	initialized bool
}

// NewHTTPClientForEndpoint constructs an *http.Client with default options.
func NewHTTPClientForEndpoint(ep Endpoint, timeout time.Duration) (*http.Client, error) {
	hc, _, err := NewHTTPClientWithOptions(ep, TransportOptions{Timeout: timeout})
	return hc, err
}

func defaultClientQUICConfig() *quic.Config {
	return &quic.Config{
		HandshakeIdleTimeout:  defaultH3ProbeTimeout,
		MaxIdleTimeout:        45 * time.Second,
		KeepAlivePeriod:       15 * time.Second,
		MaxIncomingStreams:    256,
		MaxIncomingUniStreams: 128,
		Allow0RTT:             false,
	}
}

// NewHTTPClientWithOptions constructs an *http.Client and optional FallbackRoundTripper
// supporting Named Pipe (h2c), Unix Domain Socket (h2c), plaintext h2c -> HTTP/1.1 (deprecated),
// and TLS 1.3 with automatic HTTP/3 (QUIC) -> HTTP/2 -> HTTP/1.1 (deprecated) fallback.
func NewHTTPClientWithOptions(ep Endpoint, opts TransportOptions) (*http.Client, *FallbackRoundTripper, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	switch ep.Kind {
	case TransportPipe, TransportUnix:
		return newLocalIPCClient(ep, opts, timeout)

	case TransportHTTP:
		return newPlaintextHTTPClient(ep, opts, timeout)

	case TransportHTTPS:
		return newHTTPSClient(ep, opts, timeout)

	default:
		return nil, nil, fmt.Errorf("unsupported transport %q", ep.Kind)
	}
}

func newHTTPSClient(ep Endpoint, opts TransportOptions, timeout time.Duration) (*http.Client, *FallbackRoundTripper, error) {
	tlsCfg, err := buildClientTLSConfig(opts)
	if err != nil {
		return nil, nil, err
	}
	forceH3 := ep.ForceProtocol == "h3"
	proxyFn := resolveProxyFunc(opts.Proxy)
	h3Disabled := opts.DisableHTTP3 || isEnvHTTP3Disabled()
	if forceH3 && h3Disabled {
		return nil, nil, fmt.Errorf("QUIC/HTTP/3 endpoint %s conflicts with --disable-http3 / OMF_DISABLE_HTTP3", ep.Raw)
	}
	// UDP QUIC/HTTP/3 bypasses HTTP proxies; when a proxy is configured for this
	// public HTTPS endpoint and strict quic:// was not forced, prefer TCP through the proxy.
	if !forceH3 && !h3Disabled && endpointUsesProxy(ep.BaseURL, proxyFn) {
		h3Disabled = true
	}

	var tcpTr *http.Transport
	if !forceH3 && (!opts.DisableHTTP2 || !opts.DisableHTTP1) {
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		tcpTLS := tlsCfg.Clone()
		tcpProtocols := new(http.Protocols)
		if !opts.DisableHTTP1 {
			tcpProtocols.SetHTTP1(true)
		}
		if !opts.DisableHTTP2 {
			tcpProtocols.SetHTTP2(true)
		}
		tcpTr = &http.Transport{
			Proxy:               proxyFn,
			DialContext:         dialer.DialContext,
			TLSClientConfig:     tcpTLS,
			ForceAttemptHTTP2:   !opts.DisableHTTP2,
			Protocols:           tcpProtocols,
			MaxIdleConns:        32,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     30 * time.Second,
		}
	}

	var h3Tr *http3.Transport
	if !h3Disabled {
		h3TLS := tlsCfg.Clone()
		h3Tr = &http3.Transport{
			TLSClientConfig: h3TLS,
			QUICConfig:      defaultClientQUICConfig(),
		}
	}
	if h3Tr == nil && tcpTr == nil {
		return nil, nil, fmt.Errorf("no transport protocols enabled for %s (HTTP/3, HTTP/2, and HTTP/1.1 are all disabled)", ep.Raw)
	}

	fb := &FallbackRoundTripper{
		baseURL:    ep.BaseURL,
		isHTTPS:    true,
		forceProto: ep.ForceProtocol,
		tcp:        tcpTr,
		h3:         h3Tr,
		h3Disabled: h3Disabled,
		h2Disabled: opts.DisableHTTP2,
		h1Disabled: opts.DisableHTTP1,
	}
	if forceH3 || tcpTr == nil {
		fb.useH3 = true
		fb.lastProto = "h3"
	}
	return &http.Client{Transport: fb, Timeout: timeout}, fb, nil
}

func (f *FallbackRoundTripper) negotiate(ctx context.Context) {
	f.probeOnce.Do(func() {
		f.mu.Lock()
		f.initialized = true
		if f.forceProto == "h3" || (f.isHTTPS && f.tcp == nil) {
			f.useH3 = f.h3 != nil
			f.mu.Unlock()
			return
		}
		if f.forceProto == "h2c" || (!f.isHTTPS && f.tcp == nil) {
			f.useH2C = f.h2c != nil
			f.mu.Unlock()
			return
		}
		if f.isHTTPS {
			if f.h3Disabled || f.h3 == nil {
				f.useH3 = false
				f.mu.Unlock()
				return
			}
			f.mu.Unlock()
			f.probeTransport(ctx, f.h3, true, "h3")
			return
		}
		if f.h2Disabled || f.h2c == nil {
			f.useH2C = false
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()
		f.probeTransport(ctx, f.h2c, false, "h2c")
	})
}

func (f *FallbackRoundTripper) probeTransport(ctx context.Context, rt http.RoundTripper, isH3 bool, protoName string) {
	probeCtx, cancel := context.WithTimeout(ctx, defaultH3ProbeTimeout)
	defer cancel()
	probeReq, err := http.NewRequestWithContext(probeCtx, http.MethodGet, f.baseURL+"/healthz", nil)
	if err != nil {
		return
	}
	resp, err := rt.RoundTrip(probeReq)
	if err != nil {
		f.mu.Lock()
		if isH3 {
			f.useH3 = false
		} else {
			f.useH2C = false
		}
		f.mu.Unlock()
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	_ = resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 500 {
		f.mu.Lock()
		if isH3 {
			f.useH3 = true
		} else {
			f.useH2C = true
		}
		f.lastProto = protoName
		f.mu.Unlock()
	}
}

func (f *FallbackRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	f.negotiate(req.Context())

	f.mu.RLock()
	tryH3 := f.isHTTPS && f.useH3 && f.h3 != nil
	tryH2C := !f.isHTTPS && f.useH2C && f.h2c != nil
	f.mu.RUnlock()

	if tryH3 {
		resp, err := f.h3.RoundTrip(req)
		if err == nil {
			f.recordProto("h3")
			return resp, nil
		}
		if f.tcp == nil || req.Context().Err() != nil {
			return nil, err
		}
		method := strings.ToUpper(strings.TrimSpace(req.Method))
		f.demotePrimary()
		if method != http.MethodGet && method != http.MethodHead {
			return nil, err
		}
	}

	if tryH2C {
		resp, err := f.h2c.RoundTrip(req)
		if err == nil {
			f.recordProto("h2c")
			return resp, nil
		}
		if f.tcp == nil || req.Context().Err() != nil {
			return nil, err
		}
		method := strings.ToUpper(strings.TrimSpace(req.Method))
		f.demotePrimary()
		if method != http.MethodGet && method != http.MethodHead {
			return nil, err
		}
	}

	if f.tcp == nil {
		return nil, fmt.Errorf("no fallback TCP transport configured for %s", f.baseURL)
	}
	resp, err := f.tcp.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	f.recordProto(normalizeHTTPProto(resp.Proto))
	return resp, nil
}

func (f *FallbackRoundTripper) demotePrimary() {
	f.mu.Lock()
	if f.isHTTPS {
		f.useH3 = false
	} else {
		f.useH2C = false
	}
	f.mu.Unlock()
}

func (f *FallbackRoundTripper) recordProto(proto string) {
	if proto == "" {
		return
	}
	f.mu.Lock()
	f.lastProto = proto
	f.mu.Unlock()
}

// NegotiatedProtocol returns the latest active wire protocol ("h3", "h2", "h2c", or "http/1.1").
func (f *FallbackRoundTripper) NegotiatedProtocol() string {
	if f == nil {
		return ""
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.lastProto != "" {
		return f.lastProto
	}
	if f.isHTTPS {
		if f.useH3 {
			return "h3"
		}
		if f.h2Disabled {
			return "http/1.1"
		}
		return "h2"
	}
	if f.useH2C || !f.h2Disabled {
		return "h2c"
	}
	return "http/1.1"
}

func (f *FallbackRoundTripper) CloseIdleConnections() {
	if f.tcp != nil {
		f.tcp.CloseIdleConnections()
	}
	if f.h2c != nil {
		f.h2c.CloseIdleConnections()
	}
	if f.h3 != nil {
		f.h3.CloseIdleConnections()
	}
}

func (f *FallbackRoundTripper) Close() {
	if f.tcp != nil {
		f.tcp.CloseIdleConnections()
	}
	if f.h2c != nil {
		f.h2c.CloseIdleConnections()
	}
	if f.h3 != nil {
		_ = f.h3.Close()
	}
}
