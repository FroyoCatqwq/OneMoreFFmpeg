package rpcclient

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
)

// ParseEndpoint parses a pipe://, unix://, https://host:port, http://host:port,
// or bare host:port endpoint. For "" or "local", pass a non-empty localDataRoot.
func ParseEndpoint(raw, localDataRoot string) (Endpoint, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "local") {
		if strings.TrimSpace(localDataRoot) == "" {
			return Endpoint{}, errors.New("local endpoint requires a non-empty data root")
		}
		return DefaultLocalEndpoint(localDataRoot), nil
	}

	if strings.HasPrefix(trimmed, `\\.\pipe\`) {
		return Endpoint{
			Kind:            TransportPipe,
			Raw:             trimmed,
			Address:         trimmed,
			BaseURL:         "http://omf.local",
			IsLoopback:      true,
			CanonicalScheme: "pipe",
		}, nil
	}

	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "pipe://"):
		addr := strings.TrimPrefix(trimmed, trimmed[:len("pipe://")])
		if !strings.HasPrefix(addr, `\\.\pipe\`) {
			addr = `\\.\pipe\` + strings.TrimLeft(addr, `/\`)
		}
		if addr == `\\.\pipe\` {
			return Endpoint{}, errors.New("pipe endpoint name cannot be empty")
		}
		return Endpoint{
			Kind:            TransportPipe,
			Raw:             trimmed,
			Address:         addr,
			BaseURL:         "http://omf.local",
			IsLoopback:      true,
			CanonicalScheme: "pipe",
		}, nil

	case strings.HasPrefix(lower, "unix://"):
		sockPath := strings.TrimPrefix(trimmed, trimmed[:len("unix://")])
		if sockPath == "" {
			return Endpoint{}, errors.New("unix socket path cannot be empty")
		}
		return Endpoint{
			Kind:            TransportUnix,
			Raw:             trimmed,
			Address:         sockPath,
			BaseURL:         "http://omf.local",
			IsLoopback:      true,
			CanonicalScheme: "unix",
		}, nil

	case strings.HasPrefix(lower, "https://"):
		return parseNetworkEndpoint(raw, trimmed, "https", TransportHTTPS, "", "https", "")

	case strings.HasPrefix(lower, "quic://"):
		return parseNetworkEndpoint(raw, "https://"+trimmed[len("quic://"):], "https", TransportHTTPS, "h3", "quic", "")

	case strings.HasPrefix(lower, "h3://"):
		return parseNetworkEndpoint(raw, "https://"+trimmed[len("h3://"):], "https", TransportHTTPS, "h3", "quic", "h3://")

	case strings.HasPrefix(lower, "h2://"):
		return parseNetworkEndpoint(raw, "https://"+trimmed[len("h2://"):], "https", TransportHTTPS, "", "https", "h2://")

	case strings.HasPrefix(lower, "http://"):
		return parseNetworkEndpoint(raw, trimmed, "http", TransportHTTP, "", "http", "")

	case strings.HasPrefix(lower, "h2c://"):
		return parseNetworkEndpoint(raw, "http://"+trimmed[len("h2c://"):], "http", TransportHTTP, "h2c", "http", "h2c://")

	default:
		host, port, err := net.SplitHostPort(trimmed)
		if err != nil || port == "" {
			return Endpoint{}, fmt.Errorf("unsupported endpoint %q (expected local, unix://..., pipe://..., https://host:port, quic://host:port, or http://host:port)", raw)
		}
		addr := net.JoinHostPort(host, port)
		return Endpoint{
			Kind:            TransportHTTP,
			Raw:             trimmed,
			Address:         addr,
			BaseURL:         "http://" + addr,
			IsLoopback:      IsLoopbackHost(host),
			CanonicalScheme: "http",
		}, nil
	}
}

func parseNetworkEndpoint(raw, trimmed, scheme string, kind TransportKind, forceProto, canonicalScheme, deprecatedPrefix string) (Endpoint, error) {
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return Endpoint{}, fmt.Errorf("invalid %s endpoint %q", scheme, raw)
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		return Endpoint{}, fmt.Errorf("%s endpoint %q must include host:port", scheme, raw)
	}
	if port == "" {
		return Endpoint{}, fmt.Errorf("%s endpoint %q must include a port", scheme, raw)
	}
	addr := net.JoinHostPort(host, port)
	return Endpoint{
		Kind:             kind,
		Raw:              strings.TrimSpace(raw),
		Address:          addr,
		BaseURL:          scheme + "://" + addr,
		IsLoopback:       IsLoopbackHost(host),
		ForceProtocol:    forceProto,
		CanonicalScheme:  canonicalScheme,
		DeprecatedPrefix: deprecatedPrefix,
	}, nil
}

// DefaultLocalEndpoint derives a deterministic Named Pipe (Windows) or Unix
// Domain Socket (Linux/macOS) endpoint scoped to dataRoot.
func DefaultLocalEndpoint(dataRoot string) Endpoint {
	clean := filepath.Clean(dataRoot)
	if runtime.GOOS == "windows" {
		sum := sha256.Sum256([]byte(strings.ToLower(clean)))
		pipeName := `\\.\pipe\one-more-ffmpeg-` + hex.EncodeToString(sum[:8])
		return Endpoint{
			Kind:            TransportPipe,
			Raw:             "local",
			Address:         pipeName,
			BaseURL:         "http://omf.local",
			IsLoopback:      true,
			CanonicalScheme: "pipe",
		}
	}
	return Endpoint{
		Kind:            TransportUnix,
		Raw:             "local",
		Address:         filepath.Join(clean, "omf.sock"),
		BaseURL:         "http://omf.local",
		IsLoopback:      true,
		CanonicalScheme: "unix",
	}
}

// IsLoopbackHost reports whether host is localhost or a loopback IP address.
func IsLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
