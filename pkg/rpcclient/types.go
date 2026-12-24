// Package rpcclient provides a reusable, zero-CGO Connect-RPC v2 client
// supporting JSON and CBOR codecs over Windows Named Pipes, Unix Domain Sockets,
// plaintext HTTP/1.1+h2c, and TLS 1.3 with automatic HTTP/3 -> HTTP/2 -> HTTP/1.1 fallback.
//
// External callers (such as CodecPilot or automation tools) can import this
// package directly without depending on internal/ packages.
package rpcclient

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"iter"

	"connectrpc.com/connect/v2"
)

// ProtocolVersion identifies the Connect-RPC v2 wire protocol supported by OneMoreFFmpeg.
const ProtocolVersion = "omf.rpc/v2"

// TransportKind identifies the underlying listener/dialer transport.
type TransportKind string

const (
	TransportPipe  TransportKind = "pipe"
	TransportUnix  TransportKind = "unix"
	TransportHTTP  TransportKind = "http"
	TransportHTTPS TransportKind = "https"
)

// Endpoint is a parsed local IPC or remote HTTP/HTTPS/QUIC/H2C endpoint.
type Endpoint struct {
	Kind          TransportKind
	Raw           string
	Address       string // pipe path (\\.\pipe\...), unix socket path, or host:port
	BaseURL       string // HTTP(S) base URL used by net/http.Client
	IsLoopback    bool
	ForceProtocol string // optional strict wire protocol ("h3" for h3:///quic://, "h2c" for h2c://)
}

// ReadyInfo is written atomically to --ready-file once the server listener is ready.
type ReadyInfo struct {
	Protocol            string        `json:"protocol"`
	Version             string        `json:"version"`
	Transport           TransportKind `json:"transport"`
	Endpoint            string        `json:"endpoint"`
	Protocols           []string      `json:"protocols,omitempty"`
	DeprecatedProtocols []string      `json:"deprecated_protocols,omitempty"`
	Codecs              []string      `json:"codecs,omitempty"`
	AuthRequired        bool          `json:"auth_required,omitempty"`
	TLSFingerprint      string        `json:"tls_sha256,omitempty"`
	PID                 int           `json:"pid"`
	StartedAt           string        `json:"started_at"`
}

// PingRequest is the request message for /omf.v2.Service/Ping.
type PingRequest struct{}

// PingResult is returned by /omf.v2.Service/Ping and GET /healthz.
type PingResult struct {
	OK                  bool          `json:"ok"`
	Status              string        `json:"status"`
	Protocol            string        `json:"protocol"`
	Version             string        `json:"version"`
	Transport           TransportKind `json:"transport"`
	Endpoint            string        `json:"endpoint"`
	Protocols           []string      `json:"protocols,omitempty"`
	DeprecatedProtocols []string      `json:"deprecated_protocols,omitempty"`
	Codecs              []string      `json:"codecs,omitempty"`
	AuthRequired        bool          `json:"auth_required,omitempty"`
	HTTPProtocol        string        `json:"http_protocol,omitempty"`
	ServerTime          string        `json:"server_time"`
}

// MethodsRequest is the request message for /omf.v2.Service/Methods.
type MethodsRequest struct{}

// MethodsResult is returned by /omf.v2.Service/Methods.
type MethodsResult struct {
	Protocol string       `json:"protocol"`
	Methods  []MethodInfo `json:"methods"`
}

// MethodInfo describes a single Connect-RPC v2 procedure exported by the server.
type MethodInfo struct {
	Name        string `json:"name"`
	Procedure   string `json:"procedure"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"read_only"`
	Streaming   bool   `json:"streaming,omitempty"`
}

// ExecParams are the parameters for /omf.v2.Service/Exec and /omf.v2.Service/ExecStream.
type ExecParams struct {
	Args         []string `json:"args"`
	OutputFormat string   `json:"output_format,omitempty"` // default: "json" (or "ndjson" for ExecStream)
	Detail       string   `json:"detail,omitempty"`
	Where        string   `json:"where,omitempty"`
	Limit        int      `json:"limit,omitempty"`
	Cursor       string   `json:"cursor,omitempty"`
	NoCache      bool     `json:"no_cache,omitempty"`
	TimeoutMS    int      `json:"timeout_ms,omitempty"`
}

// ExecResult is returned by unary command procedures.
type ExecResult struct {
	ExitCode   int          `json:"exit_code"`
	Format     string       `json:"format"`
	Payload    RawPayload   `json:"payload,omitzero"`
	Frames     []RawPayload `json:"frames,omitempty"`
	Text       string       `json:"text,omitempty"`
	Stderr     string       `json:"stderr,omitempty"`
	DurationMS int64        `json:"duration_ms"`
}

// StreamFrameMessage wraps a single streamed frame emitted by server-streaming RPCs.
type StreamFrameMessage struct {
	Frame RawPayload `json:"frame"`
}

// CapabilitiesListParams are parameters for /omf.v2.Service/CapabilitiesList.
type CapabilitiesListParams struct {
	Kind           string `json:"kind,omitempty"`
	Match          string `json:"match,omitempty"`
	Flags          string `json:"flags,omitempty"`
	InstallationID string `json:"installation_id,omitempty"`
	Dir            string `json:"dir,omitempty"`
	FFmpeg         string `json:"ffmpeg,omitempty"`
	OutputFormat   string `json:"output_format,omitempty"` // "json" (default) or experimental "ndjson"
	Detail         string `json:"detail,omitempty"`
	Where          string `json:"where,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Cursor         string `json:"cursor,omitempty"`
	Refresh        bool   `json:"refresh,omitempty"`
	NoCache        bool   `json:"no_cache,omitempty"`
}

// SimpleQueryParams are parameters for Version, Hardware, Detect, and Doctor procedures.
type SimpleQueryParams struct {
	OutputFormat     string `json:"output_format,omitempty"` // "json" (default) or experimental "ndjson"
	Detail           string `json:"detail,omitempty"`
	Where            string `json:"where,omitempty"`
	Limit            int    `json:"limit,omitempty"`
	Cursor           string `json:"cursor,omitempty"`
	NoCache          bool   `json:"no_cache,omitempty"`
	IncludeVirtual   bool   `json:"include_virtual,omitempty"`    // Hardware: include virtual/software GPUs
	SkipRuntimeProbe bool   `json:"skip_runtime_probe,omitempty"` // Hardware: skip NVML/CUDA/VAAPI/Vulkan probes
	NoValidate       bool   `json:"no_validate,omitempty"`        // Detect: skip validation probes
	Strict           bool   `json:"strict,omitempty"`             // Doctor: return OMF-E6006 when unhealthy
}

// PreflightParams are parameters for Preflight and PreflightStream procedures.
type PreflightParams struct {
	All            bool     `json:"all,omitempty"`
	Scope          string   `json:"scope,omitempty"`
	MediaTypes     []string `json:"media_types,omitempty"`
	Codec          string   `json:"codec,omitempty"`
	Codecs         string   `json:"codecs,omitempty"`
	Decoders       []string `json:"decoders,omitempty"`
	HWAccels       []string `json:"hwaccels,omitempty"`
	Filters        []string `json:"filters,omitempty"`
	Format         string   `json:"format,omitempty"`
	SubtitleMode   string   `json:"subtitle_mode,omitempty"`
	SubtitleFormat string   `json:"subtitle_format,omitempty"`
	Input          string   `json:"input,omitempty"`
	StatusFilters  []string `json:"status_filters,omitempty"`
	TagFilters     []string `json:"tag_filters,omitempty"`
	VerifyPlay     bool     `json:"verify_play,omitempty"`
	SkipHardware   bool     `json:"skip_hardware,omitempty"`
	InstallationID string   `json:"installation_id,omitempty"`
	Dir            string   `json:"dir,omitempty"`
	FFmpeg         string   `json:"ffmpeg,omitempty"`
	OutputFormat   string   `json:"output_format,omitempty"` // "json" (default) or experimental "ndjson"
	Detail         string   `json:"detail,omitempty"`
	Where          string   `json:"where,omitempty"`
	Limit          int      `json:"limit,omitempty"`
	Cursor         string   `json:"cursor,omitempty"`
	Refresh        bool     `json:"refresh,omitempty"`
	NoCache        bool     `json:"no_cache,omitempty"`
}

// WireError represents a Connect-RPC v2 error returned by the remote server.
type WireError struct {
	Code    connect.Code
	Message string
}

func (e *WireError) Error() string {
	return fmt.Sprintf("rpc error (%s): %s", e.Code.String(), e.Message)
}

// Caller defines unary Connect-RPC v2 operations against a OneMoreFFmpeg server.
type Caller interface {
	Ping(ctx context.Context) (*PingResult, error)
	Methods(ctx context.Context) ([]MethodInfo, error)
	Exec(ctx context.Context, p ExecParams) (*ExecResult, error)
	Call(ctx context.Context, method string, params any, out any) error
	CallRaw(ctx context.Context, method string, params any) (jsontext.Value, error)
}

// StreamCaller defines live server-streaming operations over Connect-RPC v2.
type StreamCaller interface {
	ExecStream(ctx context.Context, p ExecParams, onFrame func(line []byte) error) error
	StreamFrames(ctx context.Context, p ExecParams) iter.Seq2[[]byte, error]
	PreflightStream(ctx context.Context, p PreflightParams) iter.Seq2[[]byte, error]
}

// API is the unified client contract implemented by *Client and internal wrappers.
type API interface {
	Caller
	StreamCaller
	NegotiatedProtocol() string
	Close()
}

// CallTyped invokes a Connect-RPC v2 procedure and decodes its result into T.
func CallTyped[T any](ctx context.Context, c Caller, method string, params any) (T, error) {
	var out T
	if err := c.Call(ctx, method, params, &out); err != nil {
		return out, err
	}
	return out, nil
}
