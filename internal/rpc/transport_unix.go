//go:build !windows && !darwin

package rpc

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// ListenEndpoint binds a net.Listener for the given Unix Domain Socket or TCP HTTP endpoint.
func ListenEndpoint(ep Endpoint) (net.Listener, string, func(), error) {
	switch ep.Kind {
	case TransportUnix:
		if err := os.MkdirAll(filepath.Dir(ep.Address), 0o755); err != nil {
			return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("create socket dir failed: %v", err))
		}
		// Remove stale socket file if present and not actively accepting connections.
		if _, statErr := os.Stat(ep.Address); statErr == nil {
			conn, dialErr := net.DialTimeout("unix", ep.Address, 250*time.Millisecond)
			if dialErr == nil {
				_ = conn.Close()
				return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("unix socket %s is already in use", ep.Address))
			}
			_ = os.Remove(ep.Address)
		}
		ln, err := net.Listen("unix", ep.Address)
		if err != nil {
			return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("listen unix %s failed: %v", ep.Address, err))
		}
		// Allow other local users on the same host to connect when the socket is placed
		// in a shared directory (e.g. unix:///tmp/omf.sock).
		_ = os.Chmod(ep.Address, 0o666)
		cleanup := func() {
			_ = os.Remove(ep.Address)
		}
		return ln, "unix://" + ep.Address, cleanup, nil

	case TransportHTTP:
		ln, err := net.Listen("tcp", ep.Address)
		if err != nil {
			return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("listen tcp %s failed: %v", ep.Address, err))
		}
		return ln, "http://" + ln.Addr().String(), func() {}, nil

	case TransportPipe:
		return nil, "", nil, apperrors.New(apperrors.E1001, "pipe:// endpoint is Windows-only; use local or unix://")

	default:
		return nil, "", nil, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported transport %q", ep.Kind))
	}
}

// NewHTTPClientForEndpoint constructs an *http.Client that speaks HTTP/1.1 over UDS or TCP.
func NewHTTPClientForEndpoint(ep Endpoint, timeout time.Duration) (*http.Client, error) {
	tr := &http.Transport{
		DisableCompression: false,
		MaxIdleConns:       16,
		IdleConnTimeout:    30 * time.Second,
	}
	switch ep.Kind {
	case TransportUnix:
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", ep.Address)
		}
	case TransportHTTP:
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		tr.DialContext = dialer.DialContext
	case TransportPipe:
		return nil, apperrors.New(apperrors.E1001, "pipe:// endpoint is Windows-only; use local or unix://")
	default:
		return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported transport %q", ep.Kind))
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}
