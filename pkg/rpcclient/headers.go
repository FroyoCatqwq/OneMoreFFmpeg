package rpcclient

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
)

const (
	// HeaderDefaultFFmpeg overrides the default ffmpeg binary path for a single
	// RPC or MCP Streamable HTTP call when request parameters omit explicit selectors.
	HeaderDefaultFFmpeg = "X-OMF-Default-FFmpeg"
	// HeaderDefaultDir overrides the default FFmpeg directory for a single
	// RPC or MCP Streamable HTTP call when request parameters omit explicit selectors.
	HeaderDefaultDir = "X-OMF-Default-Dir"
	// HeaderDefaultInstallationID overrides the default installation ID for a
	// single RPC or MCP Streamable HTTP call when request parameters omit explicit selectors.
	HeaderDefaultInstallationID = "X-OMF-Default-Installation-Id"
	// HeaderRequestID propagates a caller-chosen correlation ID across RPC calls.
	HeaderRequestID = "X-Request-Id"
)

// DefaultTarget configures a client-wide or per-request default FFmpeg target
// sent via X-OMF-Default-* HTTP headers. At most one selector field may be set.
type DefaultTarget struct {
	InstallationID string
	Dir            string
	FFmpeg         string
}

// IsZero reports whether all selector fields are empty after trimming whitespace.
func (t DefaultTarget) IsZero() bool {
	return strings.TrimSpace(t.InstallationID) == "" &&
		strings.TrimSpace(t.Dir) == "" &&
		strings.TrimSpace(t.FFmpeg) == ""
}

// Validate checks raw (untrimmed) fields for NUL/CR/LF control characters and
// verifies that at most one selector is populated.
func (t DefaultTarget) Validate() error {
	if err := validateHeaderValue(HeaderDefaultInstallationID, t.InstallationID); err != nil {
		return err
	}
	if err := validateHeaderValue(HeaderDefaultDir, t.Dir); err != nil {
		return err
	}
	if err := validateHeaderValue(HeaderDefaultFFmpeg, t.FFmpeg); err != nil {
		return err
	}
	count := 0
	if strings.TrimSpace(t.InstallationID) != "" {
		count++
	}
	if strings.TrimSpace(t.Dir) != "" {
		count++
	}
	if strings.TrimSpace(t.FFmpeg) != "" {
		count++
	}
	if count > 1 {
		return errors.New("rpcclient: DefaultTarget allows at most one of InstallationID, Dir, or FFmpeg")
	}
	return nil
}

// Headers returns the canonical X-OMF-Default-* header map for t, or nil if empty.
func (t DefaultTarget) Headers() (map[string]string, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	if v := strings.TrimSpace(t.InstallationID); v != "" {
		return map[string]string{HeaderDefaultInstallationID: v}, nil
	}
	if v := strings.TrimSpace(t.Dir); v != "" {
		return map[string]string{HeaderDefaultDir: v}, nil
	}
	if v := strings.TrimSpace(t.FFmpeg); v != "" {
		return map[string]string{HeaderDefaultFFmpeg: v}, nil
	}
	return nil, nil
}

type (
	ctxDefaultTargetKey   struct{}
	ctxRequestIDKey       struct{}
	ctxDefaultTargetValue struct {
		target DefaultTarget
		set    bool
	}
)

// WithDefaultTarget attaches a per-request default FFmpeg target override to ctx.
// When present on an outgoing request, any client-wide X-OMF-Default-* headers
// are stripped before applying this override (passing a zero DefaultTarget
// suppresses the client-wide default target for that single request).
func WithDefaultTarget(ctx context.Context, target DefaultTarget) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxDefaultTargetKey{}, ctxDefaultTargetValue{target: target, set: true})
}

// WithRequestID attaches a per-request X-Request-Id header value to ctx.
func WithRequestID(ctx context.Context, requestID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxRequestIDKey{}, requestID)
}

func validateHeaderValue(name, raw string) error {
	for i := range len(raw) {
		b := raw[i]
		if b == 0 || b == '\r' || b == '\n' {
			return fmt.Errorf("rpcclient: %s contains disallowed control characters", name)
		}
	}
	return nil
}

func isDefaultTargetHeaderKey(k string) bool {
	trimmed := strings.TrimSpace(k)
	return strings.EqualFold(trimmed, HeaderDefaultFFmpeg) ||
		strings.EqualFold(trimmed, HeaderDefaultDir) ||
		strings.EqualFold(trimmed, HeaderDefaultInstallationID)
}

func mergeClientHeaders(base map[string]string, dt DefaultTarget) (map[string]string, error) {
	dtHeaders, err := dt.Headers()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(base)+len(dtHeaders))
	seenDefaultKey := ""
	seenDefaultVal := ""
	for k, v := range base {
		trimmedKey := strings.TrimSpace(k)
		if trimmedKey == "" {
			continue
		}
		if isDefaultTargetHeaderKey(trimmedKey) {
			if err := validateHeaderValue(trimmedKey, v); err != nil {
				return nil, err
			}
			trimmedVal := strings.TrimSpace(v)
			if trimmedVal == "" {
				continue
			}
			if len(dtHeaders) > 0 {
				return nil, fmt.Errorf("rpcclient: Config.DefaultTarget conflicts with explicit %s header in Config.Headers", trimmedKey)
			}
			canon := http.CanonicalHeaderKey(trimmedKey)
			if seenDefaultKey != "" && (seenDefaultKey != canon || seenDefaultVal != trimmedVal) {
				return nil, fmt.Errorf("rpcclient: conflicting default target headers in Config.Headers (%s)", trimmedKey)
			}
			seenDefaultKey = canon
			seenDefaultVal = trimmedVal
			continue
		}
		out[trimmedKey] = v
	}
	if seenDefaultKey != "" {
		out[seenDefaultKey] = seenDefaultVal
	}
	maps.Copy(out, dtHeaders)
	return out, nil
}

func hasNonEmptyHTTPDefaultTargetHeader(hdr http.Header) bool {
	for k, vals := range hdr {
		if !isDefaultTargetHeaderKey(k) {
			continue
		}
		for _, v := range vals {
			if strings.TrimSpace(v) != "" {
				return true
			}
		}
	}
	return false
}

func hasNonEmptyConnectDefaultTargetHeader(hdr *connect.Header) bool {
	if hdr == nil {
		return false
	}
	for k, vals := range hdr.All() {
		if !isDefaultTargetHeaderKey(k) {
			continue
		}
		for _, v := range vals {
			if strings.TrimSpace(v) != "" {
				return true
			}
		}
	}
	return false
}

func copyConnectHeader(dst, src *connect.Header) {
	if dst == nil || src == nil {
		return
	}
	for k := range dst.All() {
		dst.Delete(k)
	}
	for k, vals := range src.All() {
		dst.SetValues(k, slices.Clone(vals))
	}
}

func (c *Client) prepareConnectContext(ctx context.Context) (context.Context, func(), error) {
	if c.headerRT != nil {
		return ctx, func() {}, nil
	}
	return applyConnectTransportHeaders(ctx, c.connectAuth, c.connectHeaders)
}

// applyConnectTransportHeaders propagates client-wide headers/AuthToken and
// per-request WithDefaultTarget/WithRequestID context overrides into a fresh
// child Connect CallInfo when Client uses a custom ConnectTransport (bypassing
// headerRoundTripper). Caller-owned CallInfo.RequestHeader() is never mutated;
// the returned sync callback copies response headers/trailers/metadata back to
// callerInfo after the call completes.
func applyConnectTransportHeaders(
	ctx context.Context,
	authToken string,
	headers map[string]string,
) (context.Context, func(), error) {
	dtVal, hasDT := ctx.Value(ctxDefaultTargetKey{}).(ctxDefaultTargetValue)
	hasDTOverride := hasDT && dtVal.set
	reqID, hasReqID := ctx.Value(ctxRequestIDKey{}).(string)

	var dtHeaders map[string]string
	if hasDTOverride {
		var err error
		dtHeaders, err = dtVal.target.Headers()
		if err != nil {
			return ctx, nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
	}
	if hasReqID {
		if err := validateHeaderValue(HeaderRequestID, reqID); err != nil {
			return ctx, nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
	}
	if authToken == "" && len(headers) == 0 && !hasDTOverride && !hasReqID {
		return ctx, func() {}, nil
	}

	callerInfo, hasCallerInfo := connect.CallInfoForClientContext(ctx)
	callCtx, childInfo := connect.NewClientContext(ctx)
	dst := childInfo.RequestHeader()
	if hasCallerInfo && callerInfo != nil {
		copyConnectHeader(dst, callerInfo.RequestHeader())
	}
	reqHasDefaultTarget := hasNonEmptyConnectDefaultTargetHeader(dst)

	for k, v := range headers {
		if strings.TrimSpace(k) == "" {
			continue
		}
		if (hasDTOverride || reqHasDefaultTarget) && isDefaultTargetHeaderKey(k) {
			continue
		}
		if dst.Get(k) == "" {
			dst.Set(k, v)
		}
	}
	if hasDTOverride {
		dst.Delete(HeaderDefaultFFmpeg)
		dst.Delete(HeaderDefaultDir)
		dst.Delete(HeaderDefaultInstallationID)
		for k, v := range dtHeaders {
			dst.Set(k, v)
		}
	}
	if hasReqID {
		if trimmedID := strings.TrimSpace(reqID); trimmedID != "" {
			dst.Set(HeaderRequestID, trimmedID)
		}
	}
	if authToken != "" && dst.Get("Authorization") == "" {
		dst.Set("Authorization", "Bearer "+authToken)
	}

	syncResp := func() {}
	if hasCallerInfo && callerInfo != nil {
		syncResp = func() {
			copyConnectHeader(callerInfo.ResponseHeader(), childInfo.ResponseHeader())
			copyConnectHeader(callerInfo.ResponseTrailer(), childInfo.ResponseTrailer())
			callerInfo.Spec = childInfo.Spec
			callerInfo.PeerAddr = childInfo.PeerAddr
			callerInfo.Protocol = childInfo.Protocol
			callerInfo.Codec = childInfo.Codec
			callerInfo.RequestEncoding = childInfo.RequestEncoding
			callerInfo.ResponseEncoding = childInfo.ResponseEncoding
			callerInfo.SendStats = childInfo.SendStats
			callerInfo.ReceiveStats = childInfo.ReceiveStats
			callerInfo.TransportInfo = childInfo.TransportInfo
		}
	}
	return callCtx, syncResp, nil
}

// headerRoundTripper injects optional Authorization Bearer token, client-wide
// headers, and per-request context overrides (WithDefaultTarget / WithRequestID)
// on outgoing requests, and records HTTP/1.1 deprecation signals returned by the
// server (Deprecation / Warning / X-OMF-Deprecated-Protocol).
type headerRoundTripper struct {
	base          http.RoundTripper
	authToken     string
	headers       map[string]string
	onDeprecation func(proto, warning string)

	mu              sync.RWMutex
	lastDeprecation string
}

func wrapHeaderRoundTripper(
	base http.RoundTripper,
	authToken string,
	headers map[string]string,
	onDeprecation func(proto, warning string),
) *headerRoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	var cloned map[string]string
	if len(headers) > 0 {
		cloned = maps.Clone(headers)
	}
	return &headerRoundTripper{
		base:          base,
		authToken:     strings.TrimSpace(authToken),
		headers:       cloned,
		onDeprecation: onDeprecation,
	}
}

func (h *headerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	dtVal, hasDT := ctx.Value(ctxDefaultTargetKey{}).(ctxDefaultTargetValue)
	hasDTOverride := hasDT && dtVal.set
	reqID, hasReqID := ctx.Value(ctxRequestIDKey{}).(string)

	var dtHeaders map[string]string
	if hasDTOverride {
		var err error
		dtHeaders, err = dtVal.target.Headers()
		if err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
	}
	if hasReqID {
		if err := validateHeaderValue(HeaderRequestID, reqID); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
	}

	outReq := req
	if h.authToken != "" || len(h.headers) > 0 || hasDTOverride || hasReqID {
		outReq = req.Clone(ctx)
		reqHasDefaultTarget := hasNonEmptyHTTPDefaultTargetHeader(outReq.Header)
		for k, v := range h.headers {
			if strings.TrimSpace(k) == "" {
				continue
			}
			if (hasDTOverride || reqHasDefaultTarget) && isDefaultTargetHeaderKey(k) {
				continue
			}
			if outReq.Header.Get(k) == "" {
				outReq.Header.Set(k, v)
			}
		}
		if hasDTOverride {
			for k := range outReq.Header {
				if isDefaultTargetHeaderKey(k) {
					delete(outReq.Header, k)
				}
			}
			for k, v := range dtHeaders {
				outReq.Header.Set(k, v)
			}
		}
		if hasReqID {
			if trimmedID := strings.TrimSpace(reqID); trimmedID != "" {
				outReq.Header.Set(HeaderRequestID, trimmedID)
			}
		}
		if h.authToken != "" && outReq.Header.Get("Authorization") == "" {
			outReq.Header.Set("Authorization", "Bearer "+h.authToken)
		}
	}

	resp, err := h.base.RoundTrip(outReq)
	if err != nil || resp == nil {
		return resp, err
	}

	if depProto := strings.TrimSpace(resp.Header.Get("X-OMF-Deprecated-Protocol")); depProto != "" {
		warnText := strings.TrimSpace(resp.Header.Get("Warning"))
		if warnText == "" {
			warnText = "deprecated RPC protocol: " + depProto
		}
		h.mu.Lock()
		h.lastDeprecation = warnText
		h.mu.Unlock()
		if h.onDeprecation != nil {
			h.onDeprecation(depProto, warnText)
		}
	}
	return resp, nil
}

func (h *headerRoundTripper) LastDeprecationWarning() string {
	if h == nil {
		return ""
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.lastDeprecation
}
