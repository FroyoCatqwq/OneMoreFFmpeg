package rpcclient

import (
	"context"
	"slices"
	"strings"
)

// ServerCapabilities is a dynamically discovered snapshot of a remote
// OneMoreFFmpeg Connect-RPC v2 server's version, protocols, features, and
// exported methods. Callers can inspect it to adapt gracefully across OMF
// versions without hardcoding version numbers.
type ServerCapabilities struct {
	Version                 string
	Protocol                string
	Endpoint                string
	HTTPURL                 string
	MCPURL                  string
	MCPMode                 string
	HTTPProtocol            string
	SIMDBaseline            string
	H2CUpgrade              bool
	AuthRequired            bool
	DefaultTargetConfigured bool
	DefaultTargetKind       string
	Protocols               []string
	DeprecatedProtocols     []string
	Codecs                  []string
	Features                []string
	Methods                 []MethodInfo

	methodSet  map[string]struct{}
	featureSet map[string]struct{}
}

// HasMethod reports whether the remote server advertises the given procedure
// path, short name, or dot alias (e.g. "CapabilitiesBatch", "omf.validate",
// or "/omf.v2.Service/Validate").
func (s *ServerCapabilities) HasMethod(nameOrProcedure string) bool {
	if s == nil {
		return false
	}
	trimmed := strings.TrimSpace(nameOrProcedure)
	if trimmed == "" {
		return false
	}
	if spec, ok := ResolveSpec(trimmed); ok {
		if _, found := s.methodSet[spec.Procedure]; found {
			return true
		}
	}
	_, found := s.methodSet[trimmed]
	return found
}

// HasFeature reports whether the remote server advertises a given capability
// token (e.g. "h2c-upgrade", "raw-ndjson", "unified-prefixes", "bearer-auth",
// "rpc-header-target", "mcp-streamable-http", "mcp-header-target").
func (s *ServerCapabilities) HasFeature(feature string) bool {
	if s == nil {
		return false
	}
	_, ok := s.featureSet[strings.ToLower(strings.TrimSpace(feature))]
	return ok
}

// SupportsMCP reports whether the server advertises an MCP Streamable HTTP endpoint.
func (s *ServerCapabilities) SupportsMCP() bool {
	if s == nil {
		return false
	}
	return s.MCPURL != "" || s.HasFeature("mcp-streamable-http")
}

// IsMCPOnly reports whether the server runs in pure MCP Streamable HTTP mode
// without exposing Connect-RPC procedures.
func (s *ServerCapabilities) IsMCPOnly() bool {
	return s != nil && s.Protocol == MCPProtocolVersion
}

// DiscoverCapabilities returns the cached remote server capability snapshot,
// probing /omf.v2.Service/Ping and /omf.v2.Service/Methods on first call.
func (c *Client) DiscoverCapabilities(ctx context.Context) (*ServerCapabilities, error) {
	c.capsMu.RLock()
	cached := c.caps
	c.capsMu.RUnlock()
	if cached != nil {
		return cached, nil
	}
	return c.RefreshCapabilities(ctx)
}

// RefreshCapabilities re-probes the remote server's Ping and Methods endpoints
// and updates the cached ServerCapabilities snapshot (useful after remote OMF upgrades).
func (c *Client) RefreshCapabilities(ctx context.Context) (*ServerCapabilities, error) {
	ping, err := c.Ping(ctx)
	if err != nil {
		return nil, err
	}
	methods, err := c.Methods(ctx)
	if err != nil {
		return nil, err
	}
	caps := buildServerCapabilities(ping, methods)
	c.capsMu.Lock()
	c.caps = caps
	c.capsMu.Unlock()
	return caps, nil
}

// SupportsMethod reports whether the connected OMF server supports nameOrProcedure.
func (c *Client) SupportsMethod(ctx context.Context, nameOrProcedure string) (bool, error) {
	caps, err := c.DiscoverCapabilities(ctx)
	if err != nil {
		return false, err
	}
	return caps.HasMethod(nameOrProcedure), nil
}

// SupportsFeature reports whether the connected OMF server advertises feature.
func (c *Client) SupportsFeature(ctx context.Context, feature string) (bool, error) {
	caps, err := c.DiscoverCapabilities(ctx)
	if err != nil {
		return false, err
	}
	return caps.HasFeature(feature), nil
}

func buildServerCapabilities(ping *PingResult, methods []MethodInfo) *ServerCapabilities {
	featCap := 4
	if ping != nil {
		featCap += len(ping.Features)
	}
	caps := &ServerCapabilities{
		Methods:    slices.Clone(methods),
		methodSet:  make(map[string]struct{}, len(methods)*2),
		featureSet: make(map[string]struct{}, featCap),
	}
	if ping != nil {
		caps.Version = ping.Version
		caps.Protocol = ping.Protocol
		caps.Endpoint = ping.Endpoint
		caps.HTTPURL = ping.HTTPURL
		caps.MCPURL = ping.MCPURL
		caps.MCPMode = ping.MCPMode
		caps.HTTPProtocol = ping.HTTPProtocol
		caps.SIMDBaseline = ping.SIMDBaseline
		caps.H2CUpgrade = ping.H2CUpgrade
		caps.AuthRequired = ping.AuthRequired
		caps.DefaultTargetConfigured = ping.DefaultTargetConfigured
		caps.DefaultTargetKind = ping.DefaultTargetKind
		caps.Protocols = slices.Clone(ping.Protocols)
		caps.DeprecatedProtocols = slices.Clone(ping.DeprecatedProtocols)
		caps.Codecs = slices.Clone(ping.Codecs)
		caps.Features = slices.Clone(ping.Features)
		for _, f := range ping.Features {
			if k := strings.ToLower(strings.TrimSpace(f)); k != "" {
				caps.featureSet[k] = struct{}{}
			}
		}
		if ping.H2CUpgrade {
			caps.featureSet["h2c-upgrade"] = struct{}{}
		}
	}
	for _, m := range methods {
		if m.Procedure != "" {
			caps.methodSet[m.Procedure] = struct{}{}
		}
		if m.Name != "" {
			caps.methodSet[m.Name] = struct{}{}
		}
	}
	return caps
}
