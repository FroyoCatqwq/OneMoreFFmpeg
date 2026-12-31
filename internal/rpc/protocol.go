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
	ReadyInfo                    = rpcclient.ReadyInfo
	PingRequest                  = rpcclient.PingRequest
	PingResult                   = rpcclient.PingResult
	MethodsRequest               = rpcclient.MethodsRequest
	MethodsResult                = rpcclient.MethodsResult
	MethodInfo                   = rpcclient.MethodInfo
	ExecParams                   = rpcclient.ExecParams
	ExecResult                   = rpcclient.ExecResult
	RawPayload                   = rpcclient.RawPayload
	StreamFrameMessage           = rpcclient.StreamFrameMessage
	CapabilitiesListParams       = rpcclient.CapabilitiesListParams
	SimpleQueryParams            = rpcclient.SimpleQueryParams
	DetectParams                 = rpcclient.DetectParams
	PreflightParams              = rpcclient.PreflightParams
	ValidateParams               = rpcclient.ValidateParams
	CapabilitiesTopicParams      = rpcclient.CapabilitiesTopicParams
	CapabilitiesOptionsParams    = rpcclient.CapabilitiesOptionsParams
	CapabilitiesProfileParams    = rpcclient.CapabilitiesProfileParams
	CapabilitiesCommonArgsParams = rpcclient.CapabilitiesCommonArgsParams
	CapabilitiesInspectParams    = rpcclient.CapabilitiesInspectParams
	CapabilitiesBatchParams      = rpcclient.CapabilitiesBatchParams
	CapabilitiesCheckArgsParams  = rpcclient.CapabilitiesCheckArgsParams
)

// MethodCatalog returns the built-in Connect-RPC v2 procedures supported by the server.
func MethodCatalog() []MethodInfo {
	return rpcclient.MethodCatalog()
}
