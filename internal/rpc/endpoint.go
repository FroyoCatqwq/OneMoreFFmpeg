package rpc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

// TransportKind identifies the underlying listener/dialer transport.
type TransportKind string

const (
	TransportPipe TransportKind = "pipe"
	TransportUnix TransportKind = "unix"
	TransportHTTP TransportKind = "http"
)

// Endpoint is a parsed local IPC or remote HTTP endpoint.
type Endpoint struct {
	Kind       TransportKind
	Raw        string
	Address    string // pipe path (\\.\pipe\...), unix socket path, or host:port
	BaseURL    string // HTTP base URL used by net/http.Client (e.g. http://localhost or http://127.0.0.1:9455)
	IsLoopback bool
}

// ParseEndpoint parses a user-supplied listen or connect endpoint string.
// Supported forms:
//   - "" or "local": platform default local IPC (Named Pipe on Windows, UDS on Unix)
//   - "pipe://\\.\pipe\name" or "\\.\pipe\name": Windows Named Pipe
//   - "unix:///path/to/omf.sock": Unix Domain Socket
//   - "http://host:port" or "host:port": plaintext TCP HTTP (HTTP/1.1 + h2c)
func ParseEndpoint(raw string) (Endpoint, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, "local") {
		return DefaultLocalEndpoint()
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
			return Endpoint{}, apperrors.New(apperrors.E7005, "pipe endpoint name cannot be empty")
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
			return Endpoint{}, apperrors.New(apperrors.E7005, "unix socket path cannot be empty")
		}
		return Endpoint{
			Kind:       TransportUnix,
			Raw:        trimmed,
			Address:    sockPath,
			BaseURL:    "http://omf.local",
			IsLoopback: true,
		}, nil

	case strings.HasPrefix(lower, "https://"):
		return Endpoint{}, apperrors.New(apperrors.E1001, "HTTPS/TLS 1.3 and HTTP/3 transport will be added in a subsequent v1.4 prerelease; use local IPC or plaintext http:// with --insecure-http for testing")

	case strings.HasPrefix(lower, "http://"):
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" {
			return Endpoint{}, apperrors.New(apperrors.E7005, fmt.Sprintf("invalid http endpoint %q", raw))
		}
		host, port, err := net.SplitHostPort(u.Host)
		if err != nil {
			return Endpoint{}, apperrors.New(apperrors.E7005, fmt.Sprintf("http endpoint %q must include host:port", raw))
		}
		if port == "" {
			return Endpoint{}, apperrors.New(apperrors.E7005, fmt.Sprintf("http endpoint %q must include a port", raw))
		}
		return Endpoint{
			Kind:       TransportHTTP,
			Raw:        trimmed,
			Address:    net.JoinHostPort(host, port),
			BaseURL:    "http://" + net.JoinHostPort(host, port),
			IsLoopback: isLoopbackHost(host),
		}, nil

	default:
		// Bare host:port shorthand for plaintext HTTP.
		host, port, err := net.SplitHostPort(trimmed)
		if err != nil || port == "" {
			return Endpoint{}, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported endpoint %q (expected local, unix://..., pipe://..., or http://host:port)", raw))
		}
		addr := net.JoinHostPort(host, port)
		return Endpoint{
			Kind:       TransportHTTP,
			Raw:        trimmed,
			Address:    addr,
			BaseURL:    "http://" + addr,
			IsLoopback: isLoopbackHost(host),
		}, nil
	}
}

// DefaultLocalEndpoint derives a deterministic local IPC endpoint scoped to
// the current data root so multiple isolated test homes never collide.
func DefaultLocalEndpoint() (Endpoint, error) {
	layout, err := paths.Resolve()
	if err != nil {
		return Endpoint{}, err
	}
	if runtime.GOOS == "windows" {
		sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(layout.DataRoot))))
		pipeName := `\\.\pipe\one-more-ffmpeg-` + hex.EncodeToString(sum[:8])
		return Endpoint{
			Kind:       TransportPipe,
			Raw:        "local",
			Address:    pipeName,
			BaseURL:    "http://omf.local",
			IsLoopback: true,
		}, nil
	}
	sockPath := filepath.Join(layout.DataRoot, "omf.sock")
	return Endpoint{
		Kind:       TransportUnix,
		Raw:        "local",
		Address:    sockPath,
		BaseURL:    "http://omf.local",
		IsLoopback: true,
	}, nil
}

func isLoopbackHost(host string) bool {
	h := strings.TrimSpace(strings.ToLower(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
