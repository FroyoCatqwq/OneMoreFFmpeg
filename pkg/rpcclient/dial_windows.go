//go:build windows

package rpcclient

import (
	"context"
	"fmt"
	"net"

	"github.com/Microsoft/go-winio"
)

func localDialContext(ep Endpoint) (func(ctx context.Context, network, addr string) (net.Conn, error), error) {
	if ep.Kind != TransportPipe {
		return nil, fmt.Errorf("unix:// endpoint is not supported on Windows; use local or pipe://")
	}
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		return winio.DialPipeContext(ctx, ep.Address)
	}, nil
}
