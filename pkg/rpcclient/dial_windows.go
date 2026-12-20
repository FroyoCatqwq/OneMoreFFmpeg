//go:build windows

package rpcclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/Microsoft/go-winio"
)

// NewHTTPClientForEndpoint constructs an *http.Client that speaks HTTP/1.1 over
// Windows Named Pipe or TCP.
func NewHTTPClientForEndpoint(ep Endpoint, timeout time.Duration) (*http.Client, error) {
	tr := &http.Transport{
		DisableCompression:  false,
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second,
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
		return nil, fmt.Errorf("unix:// endpoint is not supported on Windows; use local or pipe://")
	default:
		return nil, fmt.Errorf("unsupported transport %q", ep.Kind)
	}
	return &http.Client{Transport: tr, Timeout: timeout}, nil
}
