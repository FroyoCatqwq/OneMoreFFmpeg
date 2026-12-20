//go:build windows

package rpc

import (
	"fmt"
	"net"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/Microsoft/go-winio"
)

// ListenEndpoint binds a net.Listener for the given local IPC or TCP HTTP/HTTPS endpoint.
func ListenEndpoint(ep Endpoint) (net.Listener, string, func(), error) {
	switch ep.Kind {
	case TransportPipe:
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

	case TransportHTTPS:
		ln, err := net.Listen("tcp", ep.Address)
		if err != nil {
			return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("listen tls tcp %s failed: %v", ep.Address, err))
		}
		return ln, "https://" + ln.Addr().String(), func() {}, nil

	case TransportUnix:
		return nil, "", nil, apperrors.New(apperrors.E1001, "unix:// endpoint is not supported on Windows; use local or pipe://")

	default:
		return nil, "", nil, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported transport %q", ep.Kind))
	}
}
