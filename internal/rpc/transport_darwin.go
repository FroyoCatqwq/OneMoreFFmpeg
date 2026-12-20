//go:build darwin

package rpc

import (
	"net"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// ListenEndpoint is disabled on macOS: macOS is client-only due to Local Network
// Privacy (Sequoia+), unsigned binary Application Firewall restrictions, 104-byte
// UDS sun_path limits, and per-user IPC isolation.
func ListenEndpoint(_ Endpoint) (net.Listener, string, func(), error) {
	return nil, "", nil, apperrors.New(apperrors.E1001,
		"one-more-ffmpeg serve is not supported on macOS (client-only platform); run serve on Linux or Windows and connect with one-more-ffmpeg client")
}
