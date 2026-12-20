package rpc

import (
	"context"
	"io"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

const ProtocolVersion = rpcclient.ProtocolVersion

// CommandExecutor executes an in-process OneMoreFFmpeg CLI command with
// caller-supplied stdout/stderr writers and returns the CLI exit code.
type CommandExecutor func(ctx context.Context, args []string, stdout, stderr io.Writer) int

// Protocol type aliases backed by the public pkg/rpcclient contract so external
// Go callers (e.g. CodecPilot) share exact wire types with internal/rpc.
type (
	ReadyInfo              = rpcclient.ReadyInfo
	PingResult             = rpcclient.PingResult
	MethodInfo             = rpcclient.MethodInfo
	ExecParams             = rpcclient.ExecParams
	ExecResult             = rpcclient.ExecResult
	CapabilitiesListParams = rpcclient.CapabilitiesListParams
	SimpleQueryParams      = rpcclient.SimpleQueryParams
	PreflightParams        = rpcclient.PreflightParams
)

// MethodCatalog returns the built-in RPC methods supported by the server.
func MethodCatalog() []MethodInfo {
	return rpcclient.MethodCatalog()
}
