//go:build !windows

package rpcclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

func newLocalTransport(ep Endpoint) (*http.Transport, error) {
	if ep.Kind != TransportUnix {
		return nil, fmt.Errorf("pipe:// endpoint is Windows-only; use local, unix://, https://host:port, or http://host:port")
	}
	return &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", ep.Address)
		},
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second,
	}, nil
}
