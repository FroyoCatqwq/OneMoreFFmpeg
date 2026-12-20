package rpcclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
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

// TransportOptions configures TLS 1.3 and HTTP/3 -> HTTP/2 -> HTTP/1.1 fallback.
type TransportOptions struct {
	Timeout            time.Duration
	TLSConfig          *tls.Config
	CAFile             string
	InsecureSkipVerify bool
	DisableHTTP3       bool
	DisableHTTP2       bool
}

// FallbackRoundTripper implements automatic HTTP/3 -> HTTP/2 -> HTTP/1.1
// protocol selection for HTTPS endpoints without ever replaying non-idempotent
// POST bodies mid-stream.
type FallbackRoundTripper struct {
	baseURL string
	tcp     *http.Transport
	h3      *http3.Transport

	mu          sync.RWMutex
	probeOnce   sync.Once
	useH3       bool
	lastProto   string
	h3Disabled  bool
	h2Disabled  bool
	initialized bool
}

// NewHTTPClientForEndpoint constructs an *http.Client with default options.
func NewHTTPClientForEndpoint(ep Endpoint, timeout time.Duration) (*http.Client, error) {
	hc, _, err := NewHTTPClientWithOptions(ep, TransportOptions{Timeout: timeout})
	return hc, err
}

// NewHTTPClientWithOptions constructs an *http.Client and optional FallbackRoundTripper
// supporting Named Pipe, Unix Domain Socket, plaintext HTTP/1.1+h2c, and TLS 1.3
// with automatic HTTP/3 -> HTTP/2 -> HTTP/1.1 fallback.
func NewHTTPClientWithOptions(ep Endpoint, opts TransportOptions) (*http.Client, *FallbackRoundTripper, error) {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	switch ep.Kind {
	case TransportPipe, TransportUnix:
		tr, err := newLocalTransport(ep)
		if err != nil {
			return nil, nil, err
		}
		return &http.Client{Transport: tr, Timeout: timeout}, nil, nil

	case TransportHTTP:
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		protocols := new(http.Protocols)
		protocols.SetHTTP1(true)
		if !opts.DisableHTTP2 {
			protocols.SetUnencryptedHTTP2(true)
		}
		tr := &http.Transport{
			DialContext:         dialer.DialContext,
			MaxIdleConns:        32,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     30 * time.Second,
			Protocols:           protocols,
		}
		return &http.Client{Transport: tr, Timeout: timeout}, nil, nil

	case TransportHTTPS:
		tlsCfg, err := buildClientTLSConfig(opts)
		if err != nil {
			return nil, nil, err
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		tcpTLS := tlsCfg.Clone()
		tcpProtocols := new(http.Protocols)
		tcpProtocols.SetHTTP1(true)
		if !opts.DisableHTTP2 {
			tcpProtocols.SetHTTP2(true)
		}
		tcpTr := &http.Transport{
			DialContext:         dialer.DialContext,
			TLSClientConfig:     tcpTLS,
			ForceAttemptHTTP2:   !opts.DisableHTTP2,
			Protocols:           tcpProtocols,
			MaxIdleConns:        32,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     30 * time.Second,
		}

		h3Disabled := opts.DisableHTTP3 || isEnvHTTP3Disabled()
		var h3Tr *http3.Transport
		if !h3Disabled {
			h3TLS := tlsCfg.Clone()
			h3Tr = &http3.Transport{
				TLSClientConfig: h3TLS,
				QUICConfig: &quic.Config{
					HandshakeIdleTimeout: defaultH3ProbeTimeout,
					MaxIdleTimeout:       30 * time.Second,
				},
			}
		}

		fb := &FallbackRoundTripper{
			baseURL:    ep.BaseURL,
			tcp:        tcpTr,
			h3:         h3Tr,
			h3Disabled: h3Disabled,
			h2Disabled: opts.DisableHTTP2,
		}
		return &http.Client{Transport: fb, Timeout: timeout}, fb, nil

	default:
		return nil, nil, fmt.Errorf("unsupported transport %q", ep.Kind)
	}
}

func (f *FallbackRoundTripper) negotiate(ctx context.Context) {
	f.probeOnce.Do(func() {
		f.mu.Lock()
		f.initialized = true
		if f.h3Disabled || f.h3 == nil {
			f.useH3 = false
			f.mu.Unlock()
			return
		}
		f.mu.Unlock()

		probeCtx, cancel := context.WithTimeout(ctx, defaultH3ProbeTimeout)
		defer cancel()
		probeReq, err := http.NewRequestWithContext(probeCtx, http.MethodGet, f.baseURL+"/healthz", nil)
		if err != nil {
			return
		}
		resp, err := f.h3.RoundTrip(probeReq)
		if err != nil {
			f.mu.Lock()
			f.useH3 = false
			f.mu.Unlock()
			return
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 500 {
			f.mu.Lock()
			f.useH3 = true
			f.lastProto = "h3"
			f.mu.Unlock()
		}
	})
}

func (f *FallbackRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	f.negotiate(req.Context())

	f.mu.RLock()
	tryH3 := f.useH3 && f.h3 != nil
	f.mu.RUnlock()

	if tryH3 {
		resp, err := f.h3.RoundTrip(req)
		if err == nil {
			f.recordProto("h3")
			return resp, nil
		}
		// Never replay non-idempotent POST bodies mid-stream; only demote and retry
		// idempotent GET/HEAD requests on QUIC transport errors.
		if req.Context().Err() != nil {
			return nil, err
		}
		method := strings.ToUpper(strings.TrimSpace(req.Method))
		if method != http.MethodGet && method != http.MethodHead {
			f.demoteH3()
			return nil, err
		}
		f.demoteH3()
	}

	resp, err := f.tcp.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	f.recordProto(normalizeHTTPProto(resp.Proto))
	return resp, nil
}

func (f *FallbackRoundTripper) demoteH3() {
	f.mu.Lock()
	f.useH3 = false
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

// NegotiatedProtocol returns the latest active wire protocol ("h3", "h2", or "http/1.1").
func (f *FallbackRoundTripper) NegotiatedProtocol() string {
	if f == nil {
		return ""
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.lastProto != "" {
		return f.lastProto
	}
	if f.useH3 {
		return "h3"
	}
	if f.h2Disabled {
		return "http/1.1"
	}
	return "h2"
}

func (f *FallbackRoundTripper) CloseIdleConnections() {
	if f.tcp != nil {
		f.tcp.CloseIdleConnections()
	}
	if f.h3 != nil {
		f.h3.CloseIdleConnections()
	}
}

func (f *FallbackRoundTripper) Close() {
	if f.tcp != nil {
		f.tcp.CloseIdleConnections()
	}
	if f.h3 != nil {
		_ = f.h3.Close()
	}
}

func normalizeHTTPProto(proto string) string {
	switch strings.ToUpper(strings.TrimSpace(proto)) {
	case "HTTP/3.0", "HTTP/3":
		return "h3"
	case "HTTP/2.0", "HTTP/2":
		return "h2"
	case "HTTP/1.1":
		return "http/1.1"
	default:
		return strings.ToLower(strings.TrimSpace(proto))
	}
}

func buildClientTLSConfig(opts TransportOptions) (*tls.Config, error) {
	var cfg *tls.Config
	if opts.TLSConfig != nil {
		cfg = opts.TLSConfig.Clone()
	} else {
		cfg = &tls.Config{}
	}
	if cfg.MinVersion < tls.VersionTLS13 {
		cfg.MinVersion = tls.VersionTLS13
	}
	if opts.InsecureSkipVerify {
		cfg.InsecureSkipVerify = true //nolint:gosec // Explicit caller opt-in (--tls-insecure-skip-verify) for local self-signed testing.
	}
	if caFile := strings.TrimSpace(opts.CAFile); caFile != "" {
		// #nosec G304 -- loads user-configured TLS CA certificate for RPC client
		pemBytes, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read CA certificate %s: %w", caFile, err)
		}
		pool := cfg.RootCAs
		if pool == nil {
			pool, _ = x509.SystemCertPool()
			if pool == nil {
				pool = x509.NewCertPool()
			}
		}
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("parse PEM CA certificate %s failed", caFile)
		}
		cfg.RootCAs = pool
	}
	return cfg, nil
}

func isEnvHTTP3Disabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(envDisableHTTP3)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
