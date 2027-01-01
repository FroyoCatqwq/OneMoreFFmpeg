package rpcclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectgzip"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
)

var (
	_ API         = (*Client)(nil)
	_ TypedCaller = (*Client)(nil)
)

// Config configures a Connect-RPC v2 Client.
type Config struct {
	Endpoint               Endpoint
	Timeout                time.Duration
	Codec                  string // "json" (default), "cbor", or "ndjson"
	TLSConfig              *tls.Config
	CAFile                 string
	ExpectedTLSFingerprint string // optional SHA-256 leaf cert pin (matches ReadyInfo.TLSFingerprint)
	InsecureSkipVerify     bool
	DisableHTTP3           bool
	DisableHTTP2           bool
	DisableHTTP1           bool
	Proxy                  ProxyFunc                                      // optional HTTP proxy resolver (nil defaults to SmartProxyFromEnvironment)
	AuthToken              string                                         // optional Bearer token sent via Authorization header
	Headers                map[string]string                              // optional extra HTTP headers sent on every request
	DefaultTarget          DefaultTarget                                  // optional client-wide X-OMF-Default-* target override (at most one selector)
	OnDeprecation          func(proto, warning string)                    // optional callback invoked when server returns HTTP/1.1 deprecation headers (OMF-W1009)
	OnDeprecatedPrefix     func(prefix, canonicalEndpoint, notice string) // optional callback invoked when Endpoint was parsed from a deprecated alias (OMF-W1010)
	MaxRetries             int                                            // transient transport retry count for unary RPCs (0 = disabled)
	RetryDelay             time.Duration                                  // base backoff delay when MaxRetries > 0
	MaxRetryDelay          time.Duration                                  // max backoff delay when MaxRetries > 0
	HTTPClient             *http.Client                                   // optional custom HTTP client (overrides default transport)
	ConnectTransport       connect.Transport
}

// Client calls a OneMoreFFmpeg Connect-RPC v2 server over local IPC (Named Pipe / UDS),
// plaintext HTTP/1.1+h2c, or TLS 1.3 with automatic HTTP/3 -> HTTP/2 -> HTTP/1.1 fallback.
type Client struct {
	ep             Endpoint
	http           *http.Client
	fallback       *FallbackRoundTripper
	headerRT       *headerRoundTripper
	connectAuth    string
	connectHeaders map[string]string
	connect        *connect.Client
	retryPolicy    retrypolicy.RetryPolicy[any]
	capsMu         sync.RWMutex
	caps           *ServerCapabilities
}

type transientTransportError struct {
	err error
}

func (e *transientTransportError) Error() string { return e.err.Error() }
func (e *transientTransportError) Unwrap() error { return e.err }

// New constructs a Connect-RPC v2 Client from Config.
func New(cfg Config) (*Client, error) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	codecName := strings.ToLower(strings.TrimSpace(cfg.Codec))
	if codecName == "" {
		codecName = CodecJSON
	}
	if codecName != CodecJSON && codecName != CodecCBOR && codecName != CodecNDJSON {
		return nil, fmt.Errorf("unsupported Connect-RPC codec %q (use %q, %q, or %q)", codecName, CodecJSON, CodecCBOR, CodecNDJSON)
	}
	mergedHeaders, err := mergeClientHeaders(cfg.Headers, cfg.DefaultTarget)
	if err != nil {
		return nil, err
	}

	var hc *http.Client
	var fb *FallbackRoundTripper
	var hdrRT *headerRoundTripper
	tr := cfg.ConnectTransport
	if tr == nil {
		hc = cfg.HTTPClient
		if hc == nil {
			var err error
			hc, fb, err = NewHTTPClientWithOptions(cfg.Endpoint, TransportOptions{
				Timeout:                timeout,
				TLSConfig:              cfg.TLSConfig,
				CAFile:                 cfg.CAFile,
				ExpectedTLSFingerprint: cfg.ExpectedTLSFingerprint,
				InsecureSkipVerify:     cfg.InsecureSkipVerify,
				DisableHTTP3:           cfg.DisableHTTP3,
				DisableHTTP2:           cfg.DisableHTTP2,
				DisableHTTP1:           cfg.DisableHTTP1,
				Proxy:                  cfg.Proxy,
			})
			if err != nil {
				return nil, err
			}
		} else {
			cp := *hc
			hc = &cp
		}
		hdrRT = wrapHeaderRoundTripper(hc.Transport, cfg.AuthToken, mergedHeaders, cfg.OnDeprecation)
		hc.Transport = hdrRT
		tr = connecthttp.NewTransport(
			hc,
			cfg.Endpoint.BaseURL,
			connecthttp.WithCodecs(ConnectCodecs()...),
			connecthttp.WithSendCodec(codecName),
			connecthttp.WithCompressors(connectgzip.New()),
			connecthttp.WithSendGzip(),
		)
	}

	var rp retrypolicy.RetryPolicy[any]
	if cfg.MaxRetries > 0 {
		baseDelay := cfg.RetryDelay
		if baseDelay <= 0 {
			baseDelay = 50 * time.Millisecond
		}
		maxDelay := cfg.MaxRetryDelay
		if maxDelay < baseDelay {
			maxDelay = baseDelay * 8
		}
		rp = retrypolicy.NewBuilder[any]().
			WithMaxRetries(cfg.MaxRetries).
			WithBackoff(baseDelay, maxDelay).
			HandleIf(func(_ any, err error) bool {
				if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return false
				}
				_, ok := errors.AsType[*transientTransportError](err)
				return ok
			}).
			Build()
	}

	if cfg.OnDeprecatedPrefix != nil && cfg.Endpoint.DeprecatedPrefix != "" {
		cfg.OnDeprecatedPrefix(cfg.Endpoint.DeprecatedPrefix, cfg.Endpoint.CanonicalEndpoint(), cfg.Endpoint.DeprecationNotice())
	}

	var connectAuth string
	var connectHeaders map[string]string
	if hdrRT == nil {
		connectAuth = strings.TrimSpace(cfg.AuthToken)
		connectHeaders = mergedHeaders
	}
	return &Client{
		ep:             cfg.Endpoint,
		http:           hc,
		fallback:       fb,
		headerRT:       hdrRT,
		connectAuth:    connectAuth,
		connectHeaders: connectHeaders,
		connect:        connect.NewClient(tr),
		retryPolicy:    rp,
	}, nil
}

// Endpoint returns the parsed and normalized endpoint metadata for this client.
func (c *Client) Endpoint() Endpoint {
	if c == nil {
		return Endpoint{}
	}
	return c.ep
}

// NegotiatedProtocol returns the active wire protocol ("h3", "h2", "h2c", "http/1.1", "pipe", "unix").
func (c *Client) NegotiatedProtocol() string {
	switch c.ep.Kind {
	case TransportPipe:
		return "pipe"
	case TransportUnix:
		return "unix"
	}
	if c.fallback != nil {
		return c.fallback.NegotiatedProtocol()
	}
	if c.ep.Kind == TransportHTTP {
		return "h2c"
	}
	return string(c.ep.Kind)
}

// Close releases idle HTTP and QUIC/HTTP3 connections held by the client.
func (c *Client) Close() {
	if c.fallback != nil {
		c.fallback.Close()
		return
	}
	if c.http != nil {
		c.http.CloseIdleConnections()
	}
}

func (c *Client) callUnary(ctx context.Context, spec connect.Spec, req, res any) error {
	callCtx, syncResp, err := c.prepareConnectContext(ctx)
	if err != nil {
		return wrapConnectErr(spec, c.ep.Raw, err)
	}
	defer syncResp()
	doOnce := func() (any, error) {
		err := c.connect.CallUnary(callCtx, spec, req, res)
		if err == nil {
			return res, nil
		}
		if cerr, ok := errors.AsType[*connect.Error](err); ok {
			if cerr.Code() == connect.CodeUnavailable {
				return nil, &transientTransportError{err: &WireError{Code: cerr.Code(), Message: cerr.Message()}}
			}
			return nil, &WireError{Code: cerr.Code(), Message: cerr.Message()}
		}
		return nil, &transientTransportError{err: fmt.Errorf("rpc request %s to %s failed: %w", spec.Procedure, c.ep.Raw, err)}
	}
	if c.retryPolicy == nil {
		_, err := doOnce()
		if te, ok := errors.AsType[*transientTransportError](err); ok {
			return te.Unwrap()
		}
		return err
	}
	_, err = failsafe.With(c.retryPolicy).WithContext(callCtx).Get(doOnce)
	if te, ok := errors.AsType[*transientTransportError](err); ok {
		return te.Unwrap()
	}
	return err
}

// Ping invokes /omf.v2.Service/Ping.
func (c *Client) Ping(ctx context.Context) (*PingResult, error) {
	var res PingResult
	if err := c.callUnary(ctx, SpecPing, &PingRequest{}, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Methods invokes /omf.v2.Service/Methods.
func (c *Client) Methods(ctx context.Context) ([]MethodInfo, error) {
	var res MethodsResult
	if err := c.callUnary(ctx, SpecMethods, &MethodsRequest{}, &res); err != nil {
		return nil, err
	}
	return res.Methods, nil
}

// Exec invokes /omf.v2.Service/Exec.
func (c *Client) Exec(ctx context.Context, p ExecParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecExec, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Version invokes /omf.v2.Service/Version.
func (c *Client) Version(ctx context.Context, p SimpleQueryParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecVersion, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Hardware invokes /omf.v2.Service/Hardware.
func (c *Client) Hardware(ctx context.Context, p SimpleQueryParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecHardware, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Detect invokes /omf.v2.Service/Detect.
func (c *Client) Detect(ctx context.Context, p DetectParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecDetect, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Doctor invokes /omf.v2.Service/Doctor.
func (c *Client) Doctor(ctx context.Context, p SimpleQueryParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecDoctor, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// CapabilitiesList invokes /omf.v2.Service/CapabilitiesList.
func (c *Client) CapabilitiesList(ctx context.Context, p CapabilitiesListParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecCapabilitiesList, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Preflight invokes /omf.v2.Service/Preflight.
func (c *Client) Preflight(ctx context.Context, p PreflightParams) (*ExecResult, error) {
	var res ExecResult
	if err := c.callUnary(ctx, SpecPreflight, &p, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// Call invokes any unary Connect-RPC v2 procedure by name/alias and decodes its result into out.
func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	raw, err := c.CallRaw(ctx, method, params)
	if err != nil {
		return err
	}
	if out != nil && len(raw) > 0 {
		if err := jsonv2.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode RPC result for %s failed: %w", method, err)
		}
	}
	return nil
}

// CallRaw invokes any unary Connect-RPC v2 procedure and returns the raw JSON response payload.
func (c *Client) CallRaw(ctx context.Context, method string, params any) (jsontext.Value, error) {
	spec, _ := ResolveSpec(method)
	if spec.StreamType != connect.StreamTypeUnary {
		return nil, fmt.Errorf("procedure %s is streaming; use StreamFrames or PreflightStream", spec.Procedure)
	}
	reqVal, err := decodeCallRawRequest(spec, params)
	if err != nil {
		return nil, err
	}
	// Decode into the strongly-typed response struct when known so RawPayload
	// fields (Payload, Frames) preserve exact wire fidelity across JSON and
	// native CBOR codecs.
	if target := newResponseTarget(spec); target != nil {
		if err := c.callUnary(ctx, spec, reqVal, target); err != nil {
			return nil, err
		}
		raw, err := jsonv2.Marshal(target)
		if err != nil {
			return nil, fmt.Errorf("marshal raw RPC result: %w", err)
		}
		return jsontext.Value(raw), nil
	}
	var resVal any
	if err := c.callUnary(ctx, spec, reqVal, &resVal); err != nil {
		return nil, err
	}
	raw, err := jsonv2.Marshal(normalizeDynamicCBOR(resVal))
	if err != nil {
		return nil, fmt.Errorf("marshal raw RPC result: %w", err)
	}
	return jsontext.Value(raw), nil
}

// ExecStream calls /omf.v2.Service/ExecStream and invokes onFrame for each frame.
func (c *Client) ExecStream(ctx context.Context, p ExecParams, onFrame func(line []byte) error) error {
	for line, err := range c.StreamFrames(ctx, p) {
		if err != nil {
			return err
		}
		if err := onFrame(line); err != nil {
			return err
		}
	}
	return nil
}

// StreamFrames returns a Go 1.27 push iterator over /omf.v2.Service/ExecStream.
func (c *Client) StreamFrames(ctx context.Context, p ExecParams) iter.Seq2[[]byte, error] {
	p.OutputFormat = "ndjson"
	return c.serverStreamFrames(ctx, SpecExecStream, &p)
}

// PreflightStream returns a Go 1.27 push iterator over /omf.v2.Service/PreflightStream.
func (c *Client) PreflightStream(ctx context.Context, p PreflightParams) iter.Seq2[[]byte, error] {
	return c.serverStreamFrames(ctx, SpecPreflightStream, &p)
}

func (c *Client) serverStreamFrames(ctx context.Context, spec connect.Spec, req any) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		streamCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		streamCtx, syncResp, hdrErr := c.prepareConnectContext(streamCtx)
		if hdrErr != nil {
			yield(nil, wrapConnectErr(spec, c.ep.Raw, hdrErr))
			return
		}
		defer syncResp()

		stream, err := c.connect.CallServerStream(streamCtx, spec, req)
		if err != nil {
			yield(nil, wrapConnectErr(spec, c.ep.Raw, err))
			return
		}
		defer func() { _ = stream.Close() }()

		for {
			var msg StreamFrameMessage
			if err := stream.Receive(&msg); err != nil {
				if errors.Is(err, io.EOF) {
					return
				}
				yield(nil, wrapConnectErr(spec, c.ep.Raw, err))
				return
			}
			line := bytes.TrimSpace(msg.Frame)
			if len(line) == 0 {
				continue
			}
			if !yield(bytes.Clone(line), nil) {
				return
			}
		}
	}
}

func wrapConnectErr(spec connect.Spec, rawEP string, err error) error {
	if cerr, ok := errors.AsType[*connect.Error](err); ok {
		return &WireError{Code: cerr.Code(), Message: cerr.Message()}
	}
	return fmt.Errorf("rpc stream %s to %s failed: %w", spec.Procedure, rawEP, err)
}
