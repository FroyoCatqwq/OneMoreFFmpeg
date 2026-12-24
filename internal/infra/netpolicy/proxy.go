package netpolicy

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"golang.org/x/net/http/httpproxy"
)

// ValidateProxyURL validates an optional proxy URL. Empty input means "use
// environment proxy settings". Supported schemes are http, https, socks5 and
// socks5h (matching Go's net/http.Transport native proxy support).
// Credentials in userinfo are permitted because authenticated proxies are
// common, and are never echoed back in error messages.
func ValidateProxyURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed == nil || parsed.Host == "" || parsed.Hostname() == "" {
		return nil, apperrors.New(apperrors.E7005, "proxy url is invalid; expected http(s):// or socks5(h)://host:port")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https", "socks5", "socks5h":
		return parsed, nil
	default:
		return nil, apperrors.New(apperrors.E7005, "proxy scheme must be http, https, socks5, or socks5h")
	}
}

// ProxyFromEnvironment extends http.ProxyFromEnvironment with ALL_PROXY /
// all_proxy fallback (commonly set to socks5:// or socks5h:// on Linux/macOS/Windows)
// while respecting NO_PROXY / no_proxy and skipping loopback hosts.
func ProxyFromEnvironment(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	u, err := httpproxy.FromEnvironment().ProxyFunc()(req.URL)
	if err != nil || u != nil {
		return u, err
	}
	host := req.URL.Hostname()
	if host == "" || IsLoopbackHost(host) {
		return nil, nil
	}
	allProxy := strings.TrimSpace(firstEnv("ALL_PROXY", "all_proxy"))
	if allProxy == "" {
		return DetectSystemProxy(req)
	}
	if bypassNoProxy(host, effectivePort(req.URL), firstEnv("NO_PROXY", "no_proxy")) {
		return nil, nil
	}
	if !strings.Contains(allProxy, "://") {
		allProxy = "http://" + allProxy
	}
	parsed, err := ValidateProxyURL(allProxy)
	if err != nil {
		return nil, err
	}
	return parsed, nil
}

// NewProxyFunc returns a Transport.Proxy callback using explicitProxy when
// non-empty, or ProxyFromEnvironment otherwise.
func NewProxyFunc(explicitProxy string) (func(*http.Request) (*url.URL, error), error) {
	parsed, err := ValidateProxyURL(explicitProxy)
	if err != nil {
		return nil, err
	}
	if parsed == nil {
		return ProxyFromEnvironment, nil
	}
	return http.ProxyURL(parsed), nil
}

// NewTransport constructs an http.Transport with phase timeouts and proxy
// support for http, https, socks5, and socks5h.
func NewTransport(timeout time.Duration, explicitProxy string) (*http.Transport, error) {
	return NewTransportWithCA(timeout, explicitProxy, "")
}

// NewTransportWithCA constructs an http.Transport with phase timeouts, proxy
// support, and an optional PEM CA bundle appended to the system cert pool.
func NewTransportWithCA(timeout time.Duration, explicitProxy, caPath string) (*http.Transport, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	proxyFn, err := NewProxyFunc(explicitProxy)
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{
		Proxy:                 proxyFn,
		DialContext:           (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if err := ApplyCAPath(tr, caPath); err != nil {
		return nil, err
	}
	return tr, nil
}

// ApplyCAPath appends PEM certificates from caPath onto tr.TLSClientConfig.RootCAs
// (merging with the system trust store) and enforces TLS >= 1.2. Empty caPath is a no-op.
func ApplyCAPath(tr *http.Transport, caPath string) error {
	trimmed := strings.TrimSpace(caPath)
	if tr == nil || trimmed == "" {
		return nil
	}
	// #nosec G304 -- loads user-configured custom CA bundle PEM from SSL_CERT_FILE/flag
	pemBytes, err := os.ReadFile(trimmed)
	if err != nil {
		return apperrors.New(apperrors.E7007, "CA file cannot be read").WithCause(err.Error())
	}
	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pemBytes) {
		return apperrors.New(apperrors.E7007, "CA file contains no valid certificates")
	}
	var tlsCfg *tls.Config
	if tr.TLSClientConfig != nil {
		tlsCfg = tr.TLSClientConfig.Clone()
	} else {
		tlsCfg = &tls.Config{}
	}
	if tlsCfg.MinVersion < tls.VersionTLS12 {
		tlsCfg.MinVersion = tls.VersionTLS12
	}
	tlsCfg.InsecureSkipVerify = false
	tlsCfg.RootCAs = pool
	tr.TLSClientConfig = tlsCfg
	return nil
}

// NewHTTPClient constructs an http.Client with a whole-request timeout and
// HTTP/HTTPS/SOCKS5 proxy support. Do not use this for large streaming body
// downloads where only connection-phase timeouts should apply; use NewTransport
// directly instead.
func NewHTTPClient(timeout time.Duration, explicitProxy string) (*http.Client, error) {
	return NewHTTPClientWithCA(timeout, explicitProxy, "")
}

// NewHTTPClientWithCA constructs an http.Client with whole-request timeout,
// proxy support, and an optional PEM CA bundle.
func NewHTTPClientWithCA(timeout time.Duration, explicitProxy, caPath string) (*http.Client, error) {
	return NewHTTPClientWithConfig(timeout, explicitProxy, caPath, true)
}

// NewHTTPClientWithConfig constructs an http.Client with whole-request timeout,
// proxy support, an optional PEM CA bundle, and configurable HTTP/3 fallback.
func NewHTTPClientWithConfig(timeout time.Duration, explicitProxy, caPath string, enableHTTP3 bool) (*http.Client, error) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	tr, err := NewRoundTripperWithConfig(timeout, explicitProxy, caPath, enableHTTP3)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: tr,
	}, nil
}

func effectivePort(u *url.URL) string {
	if u == nil {
		return ""
	}
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	default:
		return ""
	}
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func bypassNoProxy(host, port, noProxy string) bool {
	if strings.TrimSpace(noProxy) == "" {
		return false
	}
	lowerHost := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	ip := net.ParseIP(lowerHost)
	for raw := range strings.SplitSeq(noProxy, ",") {
		entry := strings.ToLower(strings.TrimSpace(raw))
		if entry == "" {
			continue
		}
		if entry == "*" {
			return true
		}
		if ip != nil && strings.Contains(entry, "/") {
			if _, cidr, err := net.ParseCIDR(entry); err == nil && cidr.Contains(ip) {
				return true
			}
			continue
		}
		entryHost, entryPort := entry, ""
		if h, p, err := net.SplitHostPort(entry); err == nil {
			entryHost, entryPort = h, p
		}
		if entryPort != "" && entryPort != port {
			continue
		}
		entryHost = strings.TrimSuffix(entryHost, ".")
		if entryHost == "" {
			continue
		}
		if ip != nil {
			if entryIP := net.ParseIP(entryHost); entryIP != nil && entryIP.Equal(ip) {
				return true
			}
			continue
		}
		if strings.HasPrefix(entryHost, "*.") {
			entryHost = entryHost[1:]
		}
		if strings.HasPrefix(entryHost, ".") {
			trimmed := strings.TrimPrefix(entryHost, ".")
			if lowerHost == trimmed || strings.HasSuffix(lowerHost, entryHost) {
				return true
			}
			continue
		}
		if lowerHost == entryHost || strings.HasSuffix(lowerHost, "."+entryHost) {
			return true
		}
	}
	return false
}
