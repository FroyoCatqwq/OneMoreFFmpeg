package rpc

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

// MCPProtocolVersion identifies OneMoreFFmpeg's pure read-only MCP Streamable HTTP mode.
const MCPProtocolVersion = rpcclient.MCPProtocolVersion

func normalizeMCPPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "/mcp", nil
	}
	if !strings.HasPrefix(p, "/") {
		return "", apperrors.New(apperrors.E7005, fmt.Sprintf("invalid MCP path %q: must start with '/'", raw))
	}
	if strings.ContainsAny(p, " \t\r\n?#\\") {
		return "", apperrors.New(apperrors.E7005, fmt.Sprintf("invalid MCP path %q: contains forbidden characters", raw))
	}
	p = strings.TrimRight(p, "/")
	if p == "" || p == "/healthz" || strings.HasPrefix(p, "/omf.") {
		return "", apperrors.New(apperrors.E7005, fmt.Sprintf("invalid MCP path %q: conflicts with reserved route", raw))
	}
	return p, nil
}

func (s *Server) mcpPath() string {
	if s.cfg.MCPPath != "" {
		return s.cfg.MCPPath
	}
	return "/mcp"
}

func (s *Server) isMCPRequest(r *http.Request) bool {
	if s.cfg.MCPHandler == nil || r == nil || r.URL == nil {
		return false
	}
	target := s.mcpPath()
	return r.URL.Path == target || strings.HasPrefix(r.URL.Path, target+"/")
}

func (s *Server) mcpURL(httpURL string) string {
	if s.cfg.MCPHandler == nil || httpURL == "" {
		return ""
	}
	return strings.TrimRight(httpURL, "/") + s.mcpPath()
}

func (s *Server) mcpMode() string {
	if s.cfg.MCPHandler == nil {
		return ""
	}
	if s.cfg.MCPStateless {
		return "stateless"
	}
	return "stateful"
}

func (s *Server) activeProtocolVersion() string {
	if s.cfg.DisableRPC && s.cfg.MCPHandler != nil {
		return MCPProtocolVersion
	}
	return ProtocolVersion
}

func (s *Server) activeCodecs() []string {
	if s.cfg.DisableRPC && s.cfg.MCPHandler != nil {
		if s.cfg.MCPJSONResponse {
			return []string{"json"}
		}
		return []string{"json", "sse"}
	}
	return []string{rpcclient.CodecJSON, rpcclient.CodecCBOR, rpcclient.CodecNDJSON}
}

func (s *Server) emitMCPStartupNotices(bound, httpURL string, protos []string) {
	if s.cfg.AuthToken == "" && (!s.ep.IsLoopback || len(s.cfg.MCPAllowedHosts) > 0) {
		_, _ = fmt.Fprintf(s.cfg.Stderr,
			"SECURITY WARNING [OMF-W1011]: MCP Streamable HTTP server is running WITHOUT Bearer token authentication on %s (allowed_hosts=%d).\n"+
				"  Remote callers (including via ngrok/frp tunnels) can inspect host hardware/FFmpeg paths and run FFmpeg preflight probes.\n"+
				"  Set --auth-token or OMF_MCP_TOKEN before exposing this endpoint outside a trusted local environment.\n",
			bound, len(s.cfg.MCPAllowedHosts))
	}
	authMode := "none"
	if s.cfg.AuthToken != "" {
		authMode = "bearer"
	}
	respFormat := "sse"
	if s.cfg.MCPJSONResponse {
		respFormat = "json"
	}
	if s.ep.Kind == TransportHTTP || s.ep.Kind == TransportHTTPS {
		if host, _, err := net.SplitHostPort(s.ep.Address); err == nil {
			if addr, parseErr := netip.ParseAddr(strings.Trim(host, "[]")); parseErr == nil && addr.Unmap().IsUnspecified() && len(s.cfg.MCPAllowedHosts) == 0 {
				_, _ = fmt.Fprintf(s.cfg.Stderr,
					"NOTE: MCP Streamable HTTP is bound to wildcard address %s without --allowed-hosts; Host header protection remains loopback-only. Pass --allowed-hosts <host,...> or bind a specific LAN IP for remote clients.\n",
					s.ep.Address)
			}
		}
	}
	mcpPart := ""
	if u := s.mcpURL(httpURL); u != "" {
		mcpPart = " mcp_url=" + u
	}
	_, _ = fmt.Fprintf(s.cfg.Stderr,
		"one-more-ffmpeg mcp serve ready: endpoint=%s%s path=%s transport=%s protocol=%s http=%s mode=%s response=%s auth=%s default_target=%s allowed_hosts=%s\n",
		bound, mcpPart, s.mcpPath(), s.ep.Kind, MCPProtocolVersion, strings.Join(protos, ","), s.mcpMode(), respFormat, authMode, s.defaultTargetNoticeLabel(), s.allowedHostsNoticeLabel())
}
