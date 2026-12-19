package rpc

import (
	"context"
	"encoding/json"
	"io"
)

const ProtocolVersion = "omf.rpc/v1"

// CommandExecutor executes an in-process OneMoreFFmpeg CLI command with
// caller-supplied stdout/stderr writers and returns the CLI exit code.
type CommandExecutor func(ctx context.Context, args []string, stdout, stderr io.Writer) int

// ReadyInfo is written atomically to --ready-file (when configured) once the
// server listener is bound and accepting connections.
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
	Kind    string `json:"kind,omitempty"` // e.g. encoders, decoders, filters, formats, protocols, ...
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
