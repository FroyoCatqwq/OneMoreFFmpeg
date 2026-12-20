//go:build !windows && !darwin

package rpc

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// ListenEndpoint binds a net.Listener for the given Unix Domain Socket or TCP HTTP/HTTPS endpoint.
func ListenEndpoint(ep Endpoint) (net.Listener, string, func(), error) {
	switch ep.Kind {
	case TransportUnix:
		if err := os.MkdirAll(filepath.Dir(ep.Address), 0o700); err != nil {
			return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("create socket dir failed: %v", err))
		}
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
		_ = os.Chmod(ep.Address, 0o600)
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

	case TransportHTTPS:
		ln, err := net.Listen("tcp", ep.Address)
		if err != nil {
			return nil, "", nil, apperrors.New(apperrors.E1001, fmt.Sprintf("listen tls tcp %s failed: %v", ep.Address, err))
		}
		return ln, "https://" + ln.Addr().String(), func() {}, nil

	case TransportPipe:
		return nil, "", nil, apperrors.New(apperrors.E1001, "pipe:// endpoint is Windows-only; use local or unix://")

	default:
		return nil, "", nil, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported transport %q", ep.Kind))
	}
}
