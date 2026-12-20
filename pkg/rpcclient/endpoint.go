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

// ErrUnsupportedHTTPS is returned when an https:// endpoint is passed before TLS support lands.
var ErrUnsupportedHTTPS = errors.New("HTTPS/TLS 1.3 and HTTP/3 transport will be added in a subsequent v1.4 prerelease; use local IPC or plaintext http:// with --insecure-http for testing")

// ParseEndpoint parses a pipe://, unix://, http://host:port, or bare host:port endpoint.
// For "" or "local", pass a non-empty localDataRoot (or use DefaultLocalEndpoint).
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
			Kind:       TransportPipe,
			Raw:        trimmed,
			Address:    trimmed,
			BaseURL:    "http://omf.local",
			IsLoopback: true,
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
			Kind:       TransportPipe,
			Raw:        trimmed,
			Address:    addr,
			BaseURL:    "http://omf.local",
			IsLoopback: true,
		}, nil

	case strings.HasPrefix(lower, "unix://"):
		sockPath := strings.TrimPrefix(trimmed, trimmed[:len("unix://")])
		if sockPath == "" {
			return Endpoint{}, errors.New("unix socket path cannot be empty")
		}
		return Endpoint{
			Kind:       TransportUnix,
			Raw:        trimmed,
			Address:    sockPath,
			BaseURL:    "http://omf.local",
			IsLoopback: true,
		}, nil

	case strings.HasPrefix(lower, "https://"):
		return Endpoint{}, ErrUnsupportedHTTPS

	case strings.HasPrefix(lower, "http://"):
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" {
			return Endpoint{}, fmt.Errorf("invalid http endpoint %q", raw)
		}
		host, port, err := net.SplitHostPort(u.Host)
		if err != nil {
			return Endpoint{}, fmt.Errorf("http endpoint %q must include host:port", raw)
		}
		if port == "" {
			return Endpoint{}, fmt.Errorf("http endpoint %q must include a port", raw)
		}
		addr := net.JoinHostPort(host, port)
		return Endpoint{
			Kind:       TransportHTTP,
			Raw:        trimmed,
			Address:    addr,
			BaseURL:    "http://" + addr,
			IsLoopback: IsLoopbackHost(host),
		}, nil

	default:
		host, port, err := net.SplitHostPort(trimmed)
		if err != nil || port == "" {
			return Endpoint{}, fmt.Errorf("unsupported endpoint %q (expected local, unix://..., pipe://..., or http://host:port)", raw)
		}
		addr := net.JoinHostPort(host, port)
		return Endpoint{
			Kind:       TransportHTTP,
			Raw:        trimmed,
			Address:    addr,
			BaseURL:    "http://" + addr,
			IsLoopback: IsLoopbackHost(host),
		}, nil
	}
}

// DefaultLocalEndpoint derives a deterministic Named Pipe (Windows) or Unix
// Domain Socket (Linux/macOS) endpoint scoped to dataRoot.
func DefaultLocalEndpoint(dataRoot string) Endpoint {
	clean := filepath.Clean(dataRoot)
	if runtime.GOOS == "windows" {
		sum := sha256.Sum256([]byte(strings.ToLower(clean)))
		pipeName := `\\.\pipe\one-more-ffmpeg-` + hex.EncodeToString(sum[:8])
		return Endpoint{
			Kind:       TransportPipe,
			Raw:        "local",
			Address:    pipeName,
			BaseURL:    "http://omf.local",
			IsLoopback: true,
		}
	}
	return Endpoint{
		Kind:       TransportUnix,
		Raw:        "local",
		Address:    filepath.Join(clean, "omf.sock"),
		BaseURL:    "http://omf.local",
		IsLoopback: true,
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
