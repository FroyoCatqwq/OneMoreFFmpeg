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

// MCPProtocolVersion identifies OneMoreFFmpeg's pure read-only MCP Streamable HTTP mode
// (started via `one-more-ffmpeg mcp serve --listen ...`, with Connect-RPC disabled).
const MCPProtocolVersion = "omf.mcp/streamable-http"

// TransportKind identifies the underlying listener/dialer transport.
type TransportKind string

const (
	TransportPipe  TransportKind = "pipe"
	TransportUnix  TransportKind = "unix"
	TransportHTTP  TransportKind = "http"
	TransportHTTPS TransportKind = "https"
)

// Endpoint is a parsed local IPC or remote HTTPS/QUIC/HTTP endpoint.
// Canonical network prefixes are https://, quic://, and http://; legacy aliases
// (h3://, h2://, h2c://) are normalized and recorded in DeprecatedPrefix.
type Endpoint struct {
	Kind             TransportKind
	Raw              string
	Address          string // pipe path (\\.\pipe\...), unix socket path, or host:port
	BaseURL          string // standard HTTP(S) base URL (https:// or http://) for net/http and external tools
	IsLoopback       bool
	ForceProtocol    string // optional strict wire protocol ("h3" for quic:///h3://, "h2c" for h2c://)
	CanonicalScheme  string // normalized scheme: "https", "quic", "http", "pipe", or "unix"
	DeprecatedPrefix string // non-empty when parsed from a deprecated alias ("h3://", "h2://", "h2c://")
}

// CanonicalEndpoint returns the normalized endpoint string using canonical
// prefixes (https://, quic://, http://, or local IPC path).
func (e Endpoint) CanonicalEndpoint() string {
	switch e.CanonicalScheme {
	case "https", "quic", "http":
		if e.Address != "" {
			return e.CanonicalScheme + "://" + e.Address
		}
	}
	return e.Raw
}

// HTTPURL returns a standard https:// or http:// URL suitable for Postman,
// browsers, curl, and other HTTP clients (empty for local IPC endpoints).
func (e Endpoint) HTTPURL() string {
	switch e.Kind {
	case TransportHTTPS:
		if e.Address != "" {
			return "https://" + e.Address
		}
	case TransportHTTP:
		if e.Address != "" {
			return "http://" + e.Address
		}
	}
	return ""
}

// DeprecationNotice returns a human-readable OMF-W1010 warning if this endpoint
// was parsed from a deprecated prefix alias (h3://, h2://, h2c://).
func (e Endpoint) DeprecationNotice() string {
	if e.DeprecatedPrefix == "" {
		return ""
	}
	canonical := e.CanonicalEndpoint()
	hint := ""
	switch e.DeprecatedPrefix {
	case "h2c://":
		hint = " (use http:// with default h2c negotiation, or add --disable-http1 for strict h2c)"
	case "h3://":
		hint = fmt.Sprintf(" (standard HTTPS URL for Postman/browsers: %s)", e.HTTPURL())
	case "h2://":
		hint = " (use https:// for TLS 1.3 HTTP/3 + HTTP/2)"
	}
	return fmt.Sprintf("DEPRECATION WARNING [OMF-W1010]: RPC endpoint prefix %q is deprecated and normalized to %q%s",
		e.DeprecatedPrefix, canonical, hint)
}

// ReadyInfo is written atomically to --ready-file once the server listener is ready.
type ReadyInfo struct {
	Protocol                string        `json:"protocol"`
	Version                 string        `json:"version"`
	Transport               TransportKind `json:"transport"`
	Endpoint                string        `json:"endpoint"`
	HTTPURL                 string        `json:"http_url,omitempty"`
	MCPURL                  string        `json:"mcp_url,omitempty"`
	MCPMode                 string        `json:"mcp_mode,omitempty"`
	Protocols               []string      `json:"protocols,omitempty"`
	DeprecatedProtocols     []string      `json:"deprecated_protocols,omitempty"`
	H2CUpgrade              bool          `json:"h2c_upgrade,omitempty"`
	Codecs                  []string      `json:"codecs,omitempty"`
	Features                []string      `json:"features,omitempty"`
	SIMDBaseline            string        `json:"simd_baseline,omitempty"`
	AuthRequired            bool          `json:"auth_required,omitempty"`
	DefaultTargetConfigured bool          `json:"default_target_configured,omitempty"`
	DefaultTargetKind       string        `json:"default_target_kind,omitempty"`
	TLSFingerprint          string        `json:"tls_sha256,omitempty"`
	PID                     int           `json:"pid"`
	StartedAt               string        `json:"started_at"`
}

// IsMCPOnly reports whether this server runs in pure read-only MCP Streamable
// HTTP mode (Connect-RPC /omf.v2.Service/* procedures disabled).
func (r ReadyInfo) IsMCPOnly() bool {
	return r.Protocol == MCPProtocolVersion
}

// PingRequest is the request message for /omf.v2.Service/Ping.
type PingRequest struct{}

// PingResult is returned by /omf.v2.Service/Ping and GET /healthz.
type PingResult struct {
	OK                      bool          `json:"ok"`
	Status                  string        `json:"status"`
	Protocol                string        `json:"protocol"`
	Version                 string        `json:"version"`
	Transport               TransportKind `json:"transport"`
	Endpoint                string        `json:"endpoint"`
	HTTPURL                 string        `json:"http_url,omitempty"`
	MCPURL                  string        `json:"mcp_url,omitempty"`
	MCPMode                 string        `json:"mcp_mode,omitempty"`
	Protocols               []string      `json:"protocols,omitempty"`
	DeprecatedProtocols     []string      `json:"deprecated_protocols,omitempty"`
	H2CUpgrade              bool          `json:"h2c_upgrade,omitempty"`
	Codecs                  []string      `json:"codecs,omitempty"`
	Features                []string      `json:"features,omitempty"`
	SIMDBaseline            string        `json:"simd_baseline,omitempty"`
	AuthRequired            bool          `json:"auth_required,omitempty"`
	DefaultTargetConfigured bool          `json:"default_target_configured,omitempty"`
	DefaultTargetKind       string        `json:"default_target_kind,omitempty"`
	HTTPProtocol            string        `json:"http_protocol,omitempty"`
	ServerTime              string        `json:"server_time"`
}

// IsMCPOnly reports whether the probed server runs in pure read-only MCP
// Streamable HTTP mode (Connect-RPC /omf.v2.Service/* procedures disabled).
func (p PingResult) IsMCPOnly() bool {
	return p.Protocol == MCPProtocolVersion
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

// SimpleQueryParams are parameters for Version, Hardware, and Doctor procedures.
type SimpleQueryParams struct {
	OutputFormat     string `json:"output_format,omitempty"` // "json" (default) or experimental "ndjson"
	Detail           string `json:"detail,omitempty"`
	Where            string `json:"where,omitempty"`
	Limit            int    `json:"limit,omitempty"`
	Cursor           string `json:"cursor,omitempty"`
	NoCache          bool   `json:"no_cache,omitempty"`
	IncludeVirtual   bool   `json:"include_virtual,omitempty"`    // Hardware: include virtual/software GPUs
	SkipRuntimeProbe bool   `json:"skip_runtime_probe,omitempty"` // Hardware: skip NVML/CUDA/VAAPI/Vulkan probes
	Strict           bool   `json:"strict,omitempty"`             // Doctor: return OMF-E6006 when unhealthy
}

// PreflightParams are parameters for Preflight and PreflightStream procedures.
type PreflightParams struct {
	All            bool       `json:"all,omitempty"`
	Scope          string     `json:"scope,omitempty"`
	MediaTypes     []string   `json:"media_types,omitempty"`
	Codec          string     `json:"codec,omitempty"`
	Codecs         StringList `json:"codecs,omitempty"`
	Decoders       []string   `json:"decoders,omitempty"`
	HWAccels       []string   `json:"hwaccels,omitempty"`
	Filters        []string   `json:"filters,omitempty"`
	Format         string     `json:"format,omitempty"`
	SubtitleMode   string     `json:"subtitle_mode,omitempty"`
	SubtitleFormat string     `json:"subtitle_format,omitempty"`
	Input          string     `json:"input,omitempty"`
	StatusFilters  []string   `json:"status_filters,omitempty"`
	TagFilters     []string   `json:"tag_filters,omitempty"`
	VerifyPlay     bool       `json:"verify_play,omitempty"`
	SkipHardware   bool       `json:"skip_hardware,omitempty"`
	InstallationID string     `json:"installation_id,omitempty"`
	Dir            string     `json:"dir,omitempty"`
	FFmpeg         string     `json:"ffmpeg,omitempty"`
	OutputFormat   string     `json:"output_format,omitempty"` // "json" (default) or experimental "ndjson"
	Detail         string     `json:"detail,omitempty"`
	Where          string     `json:"where,omitempty"`
	Limit          int        `json:"limit,omitempty"`
	Cursor         string     `json:"cursor,omitempty"`
	Refresh        bool       `json:"refresh,omitempty"`
	NoCache        bool       `json:"no_cache,omitempty"`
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

// TypedCaller exposes the full decoupled Connect-RPC v2 surface (19 procedures,
// raw NDJSON streaming, and dynamic capability discovery) so external consumers
// can depend on a small stable interface that adapts across OMF server versions.
type TypedCaller interface {
	API
	Endpoint() Endpoint
	DiscoverCapabilities(ctx context.Context) (*ServerCapabilities, error)
	RefreshCapabilities(ctx context.Context) (*ServerCapabilities, error)
	SupportsMethod(ctx context.Context, nameOrProcedure string) (bool, error)
	SupportsFeature(ctx context.Context, feature string) (bool, error)
	StreamRawNDJSON(ctx context.Context, method string, params any) iter.Seq2[[]byte, error]
	Version(ctx context.Context, p SimpleQueryParams) (*ExecResult, error)
	Hardware(ctx context.Context, p SimpleQueryParams) (*ExecResult, error)
	Detect(ctx context.Context, p DetectParams) (*ExecResult, error)
	Doctor(ctx context.Context, p SimpleQueryParams) (*ExecResult, error)
	Validate(ctx context.Context, p ValidateParams) (*ExecResult, error)
	CapabilitiesList(ctx context.Context, p CapabilitiesListParams) (*ExecResult, error)
	CapabilitiesTopic(ctx context.Context, p CapabilitiesTopicParams) (*ExecResult, error)
	CapabilitiesOptions(ctx context.Context, p CapabilitiesOptionsParams) (*ExecResult, error)
	CapabilitiesProfile(ctx context.Context, p CapabilitiesProfileParams) (*ExecResult, error)
	CapabilitiesCommonArgs(ctx context.Context, p CapabilitiesCommonArgsParams) (*ExecResult, error)
	CapabilitiesInspect(ctx context.Context, p CapabilitiesInspectParams) (*ExecResult, error)
	CapabilitiesBatch(ctx context.Context, p CapabilitiesBatchParams) (*ExecResult, error)
	CapabilitiesCheckArgs(ctx context.Context, p CapabilitiesCheckArgsParams) (*ExecResult, error)
	Preflight(ctx context.Context, p PreflightParams) (*ExecResult, error)
}

// CallTyped invokes a Connect-RPC v2 procedure and decodes its result into T.
func CallTyped[T any](ctx context.Context, c Caller, method string, params any) (T, error) {
	var out T
	if err := c.Call(ctx, method, params, &out); err != nil {
		return out, err
	}
	return out, nil
}
