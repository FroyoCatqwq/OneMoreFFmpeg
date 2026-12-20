package rpc

import (
	"errors"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

// TransportKind and Endpoint are aliased from pkg/rpcclient.
type (
	TransportKind = rpcclient.TransportKind
	Endpoint      = rpcclient.Endpoint
)

const (
	TransportPipe = rpcclient.TransportPipe
	TransportUnix = rpcclient.TransportUnix
	TransportHTTP = rpcclient.TransportHTTP
)

// ParseEndpoint parses a user-supplied listen or connect endpoint string and
// maps validation failures into structured OMF error codes.
func ParseEndpoint(raw string) (Endpoint, error) {
	layout, err := paths.Resolve()
	dataRoot := ""
	if err == nil {
		dataRoot = layout.DataRoot
	}
	ep, parseErr := rpcclient.ParseEndpoint(raw, dataRoot)
	if parseErr != nil {
		if errors.Is(parseErr, rpcclient.ErrUnsupportedHTTPS) {
			return Endpoint{}, apperrors.New(apperrors.E1001, parseErr.Error())
		}
		return Endpoint{}, apperrors.New(apperrors.E7005, parseErr.Error())
	}
	return ep, nil
}

// DefaultLocalEndpoint derives a deterministic local IPC endpoint scoped to
// the current data root so multiple isolated test homes never collide.
func DefaultLocalEndpoint() (Endpoint, error) {
	layout, err := paths.Resolve()
	if err != nil {
		return Endpoint{}, err
	}
	return rpcclient.DefaultLocalEndpoint(layout.DataRoot), nil
}
