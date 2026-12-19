//go:build windows

package rpc

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/Microsoft/go-winio"
)

// ListenEndpoint binds a net.Listener for the given local IPC or TCP HTTP endpoint.
func ListenEndpoint(ep Endpoint) (net.Listener, string, func(), error) {
	switch ep.Kind {
	case TransportPipe:
		// Owner + SYSTEM full control, Authenticated Users read/write so other local
		// users on the same Windows host can connect to a running omf server.
		cfg := &winio.PipeConfig{
			SecurityDescriptor: "D:P(A;;GA;;;OW)(A;;GA;;;SY)(A;;GRGW;;;AU)",
			MessageMode:        false,
			InputBufferSize:    64 * 1024,
			OutputBufferSize:   64 * 1024,
		}
		ln, err := winio.ListenPipe(ep.Address, cfg)
		if err != nil {
			return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("listen named pipe %s failed: %v", ep.Address, err))
		}
		return ln, "pipe://" + ep.Address, func() {}, nil

	case TransportHTTP:
		ln, err := net.Listen("tcp", ep.Address)
		if err != nil {
			return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("listen tcp %s failed: %v", ep.Address, err))
		}
		return ln, "http://" + ln.Addr().String(), func() {}, nil

	case TransportUnix:
		return nil, "", nil, apperrors.New(apperrors.E1001, "unix:// endpoint is not supported on Windows; use local or pipe://")

	default:
		return nil, "", nil, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported transport %q", ep.Kind))
	}
}

// NewHTTPClientForEndpoint constructs an *http.Client that speaks HTTP/1.1 (and h2c on TCP)
// over Named Pipe or TCP.
func NewHTTPClientForEndpoint(ep Endpoint, timeout time.Duration) (*http.Client, error) {
	tr := &http.Transport{
		DisableCompression: false,
		MaxIdleConns:       16,
		IdleConnTimeout:    30 * time.Second,
	}
	switch ep.Kind {
	case TransportPipe:
		tr.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return winio.DialPipeContext(ctx, ep.Address)
		}
	case TransportHTTP:
		dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
		tr.DialContext = dialer.DialContext
	case TransportUnix:
		return nil, apperrors.New(apperrors.E1001, "unix:// endpoint is not supported on Windows; use local or pipe://")
	default:
		return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported transport %q", ep.Kind))
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}, nil
}
