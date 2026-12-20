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

func newLocalTransport(ep Endpoint) (*http.Transport, error) {
	if ep.Kind != TransportPipe {
		return nil, fmt.Errorf("unix:// endpoint is not supported on Windows; use local or pipe://")
	}
	return &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return winio.DialPipeContext(ctx, ep.Address)
		},
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     30 * time.Second,
	}, nil
}
