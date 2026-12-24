package rpcclient

import (
	"maps"
	"net/http"
	"strings"
	"sync"
)

// headerRoundTripper injects optional Authorization Bearer token and custom
// headers on outgoing requests, and records HTTP/1.1 deprecation signals
// returned by the server (Deprecation / Warning / X-OMF-Deprecated-Protocol).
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
	outReq := req
	if h.authToken != "" || len(h.headers) > 0 {
		outReq = req.Clone(req.Context())
		for k, v := range h.headers {
			if strings.TrimSpace(k) != "" && outReq.Header.Get(k) == "" {
				outReq.Header.Set(k, v)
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
