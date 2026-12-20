//go:build !windows

package rpcclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

// NewHTTPClientForEndpoint constructs an *http.Client that speaks HTTP/1.1 over
// Unix Domain Socket or TCP.
func NewHTTPClientForEndpoint(ep Endpoint, timeout time.Duration) (*http.Client, error) {
	tr := &http.Transport{
		DisableCompression:  false,
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second,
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
		return nil, fmt.Errorf("pipe:// endpoint is Windows-only; use local, unix://, or http://host:port")
	default:
		return nil, fmt.Errorf("unsupported transport %q", ep.Kind)
	}
	return &http.Client{Transport: tr, Timeout: timeout}, nil
}
