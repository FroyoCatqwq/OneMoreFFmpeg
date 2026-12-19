//go:build darwin

package rpc

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// ListenEndpoint is disabled on macOS: macOS is client-only due to Local Network
// Privacy (Sequoia+), unsigned binary Application Firewall restrictions, 104-byte
// UDS sun_path limits, and per-user IPC isolation.
func ListenEndpoint(_ Endpoint) (net.Listener, string, func(), error) {
	return nil, "", nil, apperrors.New(apperrors.E1001,
		"one-more-ffmpeg serve is not supported on macOS (client-only platform); run serve on Linux or Windows and connect with one-more-ffmpeg client")
}

// NewHTTPClientForEndpoint constructs an *http.Client on macOS for connecting to
// remote HTTP or local Unix Domain Socket servers.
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
		return nil, apperrors.New(apperrors.E1001, "pipe:// endpoint is Windows-only; use http://host:port to connect to a remote server")
	default:
		return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported transport %q", ep.Kind))
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}
