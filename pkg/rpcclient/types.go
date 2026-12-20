// Package rpcclient provides a reusable, zero-CGO JSON-RPC 2.0 and NDJSON
// streaming client for talking to a running OneMoreFFmpeg server over Windows
// Named Pipes, Unix Domain Sockets, or HTTP/1.1+h2c.
//
// External callers (such as CodecPilot or automation tools) can import this
// package directly without depending on internal/ packages.
package rpcclient

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
)

// ProtocolVersion identifies the JSON-RPC 2.0 wire protocol supported by OneMoreFFmpeg.
const ProtocolVersion = "omf.rpc/v1"

// TransportKind identifies the underlying listener/dialer transport.
type TransportKind string

const (
	TransportPipe TransportKind = "pipe"
	TransportUnix TransportKind = "unix"
	TransportHTTP TransportKind = "http"
)

// Endpoint is a parsed local IPC or remote HTTP endpoint.
type Endpoint struct {
	Kind       TransportKind
	Raw        string
	Address    string // pipe path (\\.\pipe\...), unix socket path, or host:port
	BaseURL    string // HTTP base URL used by net/http.Client (e.g. http://omf.local or http://127.0.0.1:9455)
	IsLoopback bool
}

// ReadyInfo is written atomically to --ready-file once the server listener is ready.
type ReadyInfo struct {
	Protocol  string        `json:"protocol"`
	Version   string        `json:"version"`
	Transport TransportKind `json:"transport"`
	Endpoint  string        `json:"endpoint"`
	PID       int           `json:"pid"`
	StartedAt string        `json:"started_at"`
}

// PingResult is returned by omf.ping and GET /healthz.
type PingResult struct {
	OK         bool          `json:"ok"`
	Status     string        `json:"status"`
	Protocol   string        `json:"protocol"`
	Version    string        `json:"version"`
	Transport  TransportKind `json:"transport"`
	Endpoint   string        `json:"endpoint"`
	ServerTime string        `json:"server_time"`
}

// MethodInfo describes a single RPC method exported by the server.
type MethodInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"read_only"`
}

// ExecParams are the parameters for omf.exec and POST /stream.
type ExecParams struct {
	Args         []string `json:"args"`
	OutputFormat string   `json:"output_format,omitempty"` // default: "json" (or "ndjson" for /stream)
	Detail       string   `json:"detail,omitempty"`
	Where        string   `json:"where,omitempty"`
	Limit        int      `json:"limit,omitempty"`
	Cursor       string   `json:"cursor,omitempty"`
	NoCache      bool     `json:"no_cache,omitempty"`
	TimeoutMS    int      `json:"timeout_ms,omitempty"`
}

// ExecResult is returned by omf.exec and convenience methods.
type ExecResult struct {
	ExitCode   int               `json:"exit_code"`
	Format     string            `json:"format"`
	Payload    json.RawMessage   `json:"payload,omitempty"`
	Frames     []json.RawMessage `json:"frames,omitempty"`
	Text       string            `json:"text,omitempty"`
	Stderr     string            `json:"stderr,omitempty"`
	DurationMS int64             `json:"duration_ms"`
}

// CapabilitiesListParams are parameters for omf.capabilities.list.
type CapabilitiesListParams struct {
	Kind    string `json:"kind,omitempty"`
	Dir     string `json:"dir,omitempty"`
	FFmpeg  string `json:"ffmpeg,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Where   string `json:"where,omitempty"`
	Limit   int    `json:"limit,omitempty"`
	Cursor  string `json:"cursor,omitempty"`
	NoCache bool   `json:"no_cache,omitempty"`
}

// SimpleQueryParams are parameters for omf.version, omf.hardware, omf.detect, omf.doctor.
type SimpleQueryParams struct {
	Detail  string `json:"detail,omitempty"`
	Where   string `json:"where,omitempty"`
	NoCache bool   `json:"no_cache,omitempty"`
}

// PreflightParams are parameters for omf.preflight.
type PreflightParams struct {
	Format  string `json:"format,omitempty"`
	Codecs  string `json:"codecs,omitempty"`
	Input   string `json:"input,omitempty"`
	Dir     string `json:"dir,omitempty"`
	FFmpeg  string `json:"ffmpeg,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Where   string `json:"where,omitempty"`
	NoCache bool   `json:"no_cache,omitempty"`
}

// WireError represents a JSON-RPC 2.0 error returned by the remote server.
type WireError struct {
	Code    int64
	Message string
}

func (e *WireError) Error() string {
	return fmt.Sprintf("rpc error (%d): %s", e.Code, e.Message)
}

// Caller defines unary JSON-RPC 2.0 operations against a OneMoreFFmpeg server.
type Caller interface {
	Ping(ctx context.Context) (*PingResult, error)
	Methods(ctx context.Context) ([]MethodInfo, error)
	Exec(ctx context.Context, p ExecParams) (*ExecResult, error)
	Call(ctx context.Context, method string, params any, out any) error
	CallRaw(ctx context.Context, method string, params any) (json.RawMessage, error)
}

// StreamCaller defines live NDJSON streaming operations against POST /stream.
type StreamCaller interface {
	ExecStream(ctx context.Context, p ExecParams, onFrame func(line []byte) error) error
	StreamFrames(ctx context.Context, p ExecParams) iter.Seq2[[]byte, error]
}

// API is the unified client contract implemented by *Client and internal wrappers.
type API interface {
	Caller
	StreamCaller
	Close()
}

// CallTyped invokes method and decodes its JSON result into a typed value T.
func CallTyped[T any](ctx context.Context, c Caller, method string, params any) (T, error) {
	var out T
	if err := c.Call(ctx, method, params, &out); err != nil {
		return out, err
	}
	return out, nil
}

// MethodCatalog returns the built-in RPC methods supported by the server.
func MethodCatalog() []MethodInfo {
	return []MethodInfo{
		{Name: "omf.ping", Description: "Health and server metadata check", ReadOnly: true},
		{Name: "omf.methods", Description: "List supported JSON-RPC 2.0 methods", ReadOnly: true},
		{Name: "omf.exec", Description: "Execute a OneMoreFFmpeg CLI command in-process and return structured v2 output", ReadOnly: false},
		{Name: "omf.version", Description: "Query OneMoreFFmpeg build and runtime metadata", ReadOnly: true},
		{Name: "omf.hardware", Description: "Query detected CPU/GPU/RAM hardware profile", ReadOnly: true},
		{Name: "omf.detect", Description: "Discover installed FFmpeg builds", ReadOnly: true},
		{Name: "omf.doctor", Description: "Run environment and installation health diagnostics", ReadOnly: true},
		{Name: "omf.capabilities.list", Description: "Query FFmpeg capability list (encoders, decoders, filters, etc.)", ReadOnly: true},
		{Name: "omf.preflight", Description: "Run FFmpeg preflight compatibility checks", ReadOnly: true},
	}
}
