package rpcclient

import (
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"golang.org/x/net/http/httpproxy"
)

var tailscaleCGNATPrefix = netip.MustParsePrefix("100.64.0.0/10")

// ProxyFunc matches http.Transport.Proxy.
type ProxyFunc func(*http.Request) (*url.URL, error)

// NoProxy disables HTTP proxying and always connects directly.
func NoProxy(*http.Request) (*url.URL, error) {
	return nil, nil
}

// SmartProxyFromEnvironment bypasses HTTP proxies for loopback, RFC 1918 private
// LANs, IPv6 ULA, link-local addresses, Tailscale CGNAT (100.64.0.0/10), and
// .local / .ts.net hostnames, while delegating public hosts to standard
// HTTP_PROXY / HTTPS_PROXY / NO_PROXY environment variables (evaluated fresh on
// each call, never cached globally).
func SmartProxyFromEnvironment(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	if isDirectBypassHost(req.URL.Hostname()) {
		return nil, nil
	}
	return httpproxy.FromEnvironment().ProxyFunc()(req.URL)
}

func resolveProxyFunc(custom ProxyFunc) ProxyFunc {
	if custom != nil {
		return custom
	}
	return SmartProxyFromEnvironment
}

func endpointUsesProxy(baseURL string, proxyFn ProxyFunc) bool {
	if proxyFn == nil {
		return false
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed == nil {
		return false
	}
	req := &http.Request{URL: parsed}
	proxyURL, err := proxyFn(req)
	return err == nil && proxyURL != nil
}

func isDirectBypassHost(rawHost string) bool {
	host := strings.ToLower(strings.TrimSpace(rawHost))
	host = strings.TrimSuffix(host, ".")
	if host == "" || host == "localhost" ||
		strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".ts.net") {
		return true
	}
	if zoneIdx := strings.IndexByte(host, '%'); zoneIdx > 0 {
		host = host[:zoneIdx]
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsUnspecified() {
		return true
	}
	return tailscaleCGNATPrefix.Contains(addr)
}
