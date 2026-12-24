//go:build !windows

package rpcclient

import (
	"context"
	"fmt"
	"net"
)

func localDialContext(ep Endpoint) (func(ctx context.Context, network, addr string) (net.Conn, error), error) {
	if ep.Kind != TransportUnix {
		return nil, fmt.Errorf("pipe:// endpoint is Windows-only; use local, unix://, https://host:port, h3://host:port, quic://host:port, h2c://host:port, or http://host:port")
	}
	return func(ctx context.Context, _, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "unix", ep.Address)
	}, nil
}
