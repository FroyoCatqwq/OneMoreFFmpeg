package mcp

import (
	"context"
	"crypto/subtle"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	// DefaultMCPPath is the default HTTP route path for MCP Streamable HTTP.
	DefaultMCPPath = "/mcp"

	defaultMCPSessionTimeout = 30 * time.Minute
	defaultMCPKeepAlive      = 15 * time.Second
	defaultMCPMaxBodyBytes   = 4 * 1024 * 1024 // 4 MiB
	defaultMCPMaxConcurrent  = 16
)

// StreamableHTTPConfig configures the read-only MCP Streamable HTTP handler.
//
// By default it runs in stateful mode (Mcp-Session-Id with 30m idle timeout),
// returns text/event-stream (SSE) responses with 15s keep-alive comments for
// reverse proxies/tunnels (ngrok, frp, Cloudflare Tunnel, nginx), propagates
// request cancellation on client disconnect, and enforces localhost DNS
// rebinding protection plus Go 1.27 http.CrossOriginProtection.
type StreamableHTTPConfig struct {
	Stateless           bool
	JSONResponse        bool
	SessionTimeout      time.Duration
	StreamKeepAlive     time.Duration
	MaxRequestBodyBytes int64
	AuthToken           string
	AllowedHosts        []string
	TrustedOrigins      []string
	MaxConcurrent       int
	Logger              *slog.Logger
}

// StreamableHTTPHandler builds a self-contained, production-hardened
// http.Handler serving this Server's 14 read-only tools and 3 read-only
// resources over the MCP Streamable HTTP transport.
func (s *Server) StreamableHTTPHandler(cfg StreamableHTTPConfig) (http.Handler, error) {
	allowedHosts, err := normalizeAllowedHosts(cfg.AllowedHosts)
	if err != nil {
		return nil, err
	}

	cop := http.NewCrossOriginProtection()
	for _, rawOrigin := range cfg.TrustedOrigins {
		origin := strings.TrimSpace(rawOrigin)
		if origin == "" {
			continue
		}
		if err := cop.AddTrustedOrigin(origin); err != nil {
			return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("invalid trusted origin %q: %v", origin, err))
		}
	}

	sessionTimeout := cfg.SessionTimeout
	if !cfg.Stateless && sessionTimeout == 0 {
		sessionTimeout = defaultMCPSessionTimeout
	}
	if cfg.Stateless {
		sessionTimeout = 0
	}

	keepAlive := cfg.StreamKeepAlive
	if keepAlive == 0 {
		keepAlive = defaultMCPKeepAlive
	}

	maxBody := cfg.MaxRequestBodyBytes
	if maxBody == 0 {
		maxBody = defaultMCPMaxBodyBytes
	}

	sdkHandler := sdkmcp.NewStreamableHTTPHandler(
		func(*http.Request) *sdkmcp.Server { return s.sdk },
		&sdkmcp.StreamableHTTPOptions{
			Stateless:                    cfg.Stateless,
			JSONResponse:                 cfg.JSONResponse,
			Logger:                       cfg.Logger,
			SessionTimeout:               sessionTimeout,
			DisableLocalhostProtection:   len(allowedHosts) > 0,
			MaxRequestBodyBytes:          maxBody,
			PropagateRequestCancellation: true,
			StreamKeepAlive:              keepAlive,
		},
	)

	var handler http.Handler = sdkHandler

	maxConcurrent := cfg.MaxConcurrent
	if maxConcurrent <= 0 {
		maxConcurrent = defaultMCPMaxConcurrent
	}
	handler = withMCPPostConcurrencyLimit(handler, maxConcurrent)

	if token := strings.TrimSpace(cfg.AuthToken); token != "" {
		expected := []byte(token)
		verifier := func(_ context.Context, actual string, _ *http.Request) (*sdkauth.TokenInfo, error) {
			if subtle.ConstantTimeCompare([]byte(strings.TrimSpace(actual)), expected) != 1 {
				return nil, sdkauth.ErrInvalidToken
			}
			return &sdkauth.TokenInfo{
				UserID: "omf-mcp-bearer",
				Scopes: []string{"mcp:read"},
			}, nil
		}
		handler = withRFC6750BearerHeader(
			sdkauth.RequireBearerToken(verifier, &sdkauth.RequireBearerTokenOptions{
				AllowMissingExpiration: true,
			})(handler),
		)
	}

	handler = cop.Handler(handler)

	if len(allowedHosts) > 0 {
		handler = withAllowedHosts(handler, allowedHosts)
	}

	handler = withMCPProxyResponseHeaders(handler)
	return handler, nil
}

// ResolveEffectiveAllowedHosts combines explicit --allowed-hosts entries with
// an explicit non-loopback, non-unspecified listen host (e.g. a LAN IP in
// `--listen https://192.168.1.115:8443`). Wildcard binds (0.0.0.0 / ::) and
// loopback addresses are NOT auto-added so loopback DNS-rebinding protection
// remains intact unless the operator opts in via --allowed-hosts.
func ResolveEffectiveAllowedHosts(explicit []string, listenHost string) ([]string, error) {
	normalized, err := normalizeAllowedHosts(explicit)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(listenHost) == "" {
		return normalized, nil
	}
	host, err := extractHostname(listenHost)
	if err != nil || host == "" || host == "*" || isLoopbackHostname(host) {
		return normalized, nil
	}
	if addr, parseErr := netip.ParseAddr(host); parseErr == nil && addr.Unmap().IsUnspecified() {
		return normalized, nil
	}
	if !slices.Contains(normalized, host) {
		normalized = append(normalized, host)
	}
	return normalized, nil
}

// ParseCommaList splits a comma-separated CLI flag value into trimmed non-empty items.
func ParseCommaList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func normalizeAllowedHosts(raw []string) ([]string, error) {
	var out []string
	for _, entry := range raw {
		trimmed := strings.ToLower(strings.TrimSpace(entry))
		if trimmed == "" {
			continue
		}
		if strings.ContainsAny(trimmed, " \t\r\n/@\\") {
			return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("invalid allowed host pattern %q", entry))
		}
		if trimmed != "*" {
			if hostOnly, err := extractHostname(trimmed); err == nil && hostOnly != "" {
				trimmed = hostOnly
			}
			trimmed = strings.TrimSuffix(trimmed, ".")
			if trimmed == "" || trimmed == "*." {
				return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("invalid allowed host pattern %q", entry))
			}
		}
		out = append(out, trimmed)
	}
	return out, nil
}

// MatchAllowedHost reports whether reqHost is a loopback host or matches any
// normalized pattern (exact hostname, wildcard subdomain "*.example.com", or "*").
func MatchAllowedHost(reqHost string, patterns []string) bool {
	host, err := extractHostname(reqHost)
	if err != nil || host == "" {
		return false
	}
	if isLoopbackHostname(host) {
		return true
	}
	for _, pattern := range patterns {
		if pattern == "*" {
			return true
		}
		if strings.HasPrefix(pattern, "*.") {
			suffix := pattern[1:] // ".example.com"
			if len(host) > len(suffix) && strings.HasSuffix(host, suffix) {
				return true
			}
			continue
		}
		if host == pattern {
			return true
		}
	}
	return false
}

func extractHostname(rawHost string) (string, error) {
	trimmed := strings.TrimSpace(rawHost)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n/@\\") {
		return "", fmt.Errorf("empty or malformed host %q", rawHost)
	}
	host := trimmed
	if strings.HasPrefix(trimmed, "[") {
		if strings.HasSuffix(trimmed, "]") {
			host = trimmed[1 : len(trimmed)-1]
		} else {
			h, _, err := net.SplitHostPort(trimmed)
			if err != nil {
				return "", err
			}
			host = h
		}
	} else if strings.Count(trimmed, ":") == 1 {
		h, _, err := net.SplitHostPort(trimmed)
		if err != nil {
			return "", err
		}
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if addr, err := netip.ParseAddr(host); err == nil {
		host = addr.Unmap().String()
	}
	return host, nil
}

func isLoopbackHostname(host string) bool {
	if host == "localhost" {
		return true
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().IsLoopback()
	}
	return false
}

func withAllowedHosts(next http.Handler, allowed []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !MatchAllowedHost(r.Host, allowed) {
			http.Error(w, fmt.Sprintf("Forbidden: Host %q is not in --allowed-hosts", r.Host), http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withRFC6750BearerHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&bearerChallengeWriter{ResponseWriter: w}, r)
	})
}

type bearerChallengeWriter struct {
	http.ResponseWriter
}

func (w *bearerChallengeWriter) WriteHeader(code int) {
	if code == http.StatusUnauthorized && w.Header().Get("WWW-Authenticate") == "" {
		w.Header().Set("WWW-Authenticate", `Bearer realm="omf.mcp"`)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *bearerChallengeWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func withMCPProxyResponseHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodOptions {
			// Prevent reverse proxies (frp, nginx, ngrok intermediaries) from buffering SSE frames.
			w.Header().Set("X-Accel-Buffering", "no")
			w.Header().Set("Cache-Control", "no-cache, no-transform")
		}
		next.ServeHTTP(w, r)
	})
}

func withMCPPostConcurrencyLimit(next http.Handler, maxConcurrent int) http.Handler {
	sem := make(chan struct{}, maxConcurrent)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Gate POST JSON-RPC tool/resource calls while letting long-lived standalone
		// GET SSE streams and DELETE session teardown requests proceed without
		// starving tool-execution slots.
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
			next.ServeHTTP(w, r)
		case <-r.Context().Done():
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.MarshalWrite(w, map[string]any{
				"jsonrpc": "2.0",
				"error": map[string]any{
					"code":    -32000,
					"message": "request canceled while waiting for MCP concurrency slot",
				},
			})
		}
	})
}
