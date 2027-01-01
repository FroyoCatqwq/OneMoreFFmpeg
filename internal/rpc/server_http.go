package rpc

import (
	"context"
	"crypto/tls"
	"encoding/json/v2"
	"net/http"
	"slices"
	"time"

	"connectrpc.com/connect/v2/connectgzip"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

type httpProtoContextKey struct{}

func normalizedWireHTTPProto(r *http.Request) string {
	if r == nil {
		return ""
	}
	switch r.ProtoMajor {
	case 3:
		return "h3"
	case 2:
		if r.TLS != nil {
			return "h2"
		}
		return "h2c"
	case 1:
		return "http/1.1"
	default:
		return r.Proto
	}
}

func withHTTPProto(ctx context.Context, proto string) context.Context {
	if proto == "" {
		return ctx
	}
	return context.WithValue(ctx, httpProtoContextKey{}, proto)
}

func httpProtoFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(httpProtoContextKey{}).(string); ok {
		return v
	}
	return ""
}

const http11DeprecationWarning = `299 - "OMF-W1009: HTTP/1.1 RPC transport is deprecated and will be removed in a future release; migrate to HTTP/3 (QUIC), HTTP/2, or h2c"`

func deprecatedProtocolsFor(protos []string) []string {
	if slices.Contains(protos, "http/1.1") {
		return []string{"http/1.1"}
	}
	return nil
}

func (s *Server) activeDeprecatedProtocols(protos []string) []string {
	if s.cfg.DisableRPC && s.cfg.MCPHandler != nil {
		return nil
	}
	return deprecatedProtocolsFor(protos)
}

func (s *Server) newHTTPHandler() http.Handler {
	return s.withH2CUpgrade(s.newInnerHTTPHandler())
}

func (s *Server) newInnerHTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealthz)
	if !s.cfg.DisableRPC && s.connectSrv != nil {
		connecthttp.Mount(
			mux,
			s.connectSrv,
			connecthttp.WithCodecs(rpcclient.ConnectCodecs()...),
			connecthttp.WithCompressors(connectgzip.New()),
			connecthttp.WithReadMaxBytes(int(s.cfg.MaxBodyBytes)),
		)
	}
	if s.cfg.MCPHandler != nil {
		mux.Handle(s.mcpPath(), s.cfg.MCPHandler)
	}
	var h http.Handler = mux
	if !s.cfg.DisableRPC {
		h = s.withRawNDJSON(h)
	}
	return s.withMiddleware(s.withAuth(h))
}

func (s *Server) newHTTPServer(handler http.Handler, tlsCfg *tls.Config) *http.Server {
	protocols := new(http.Protocols)
	switch s.ep.Kind {
	case TransportHTTPS:
		if !s.cfg.DisableHTTP1 && s.ep.ForceProtocol != "h3" {
			protocols.SetHTTP1(true)
		}
		if !s.cfg.DisableHTTP2 && s.ep.ForceProtocol != "h3" {
			protocols.SetHTTP2(true)
		}
	case TransportHTTP:
		if !s.cfg.DisableHTTP1 && s.ep.ForceProtocol != "h2c" {
			protocols.SetHTTP1(true)
		}
		if !s.cfg.DisableHTTP2 {
			protocols.SetUnencryptedHTTP2(true)
		}
	case TransportPipe, TransportUnix:
		if !s.cfg.DisableHTTP2 {
			protocols.SetUnencryptedHTTP2(true)
		}
		if !s.cfg.DisableHTTP1 {
			protocols.SetHTTP1(true)
		}
	default:
		protocols.SetHTTP1(true)
	}

	return &http.Server{
		Handler:           handler,
		TLSConfig:         tlsCfg,
		ReadHeaderTimeout: defaultReadHeaderTime,
		Protocols:         protocols,
	}
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.touchActivity()

		s.stateMu.RLock()
		setQUIC := s.h3HeaderSetter
		s.stateMu.RUnlock()
		if setQUIC != nil && r.ProtoMajor < 3 {
			_ = setQUIC(w.Header())
		}
		isMCP := s.isMCPRequest(r)
		if r.ProtoMajor == 1 && !s.cfg.DisableRPC && !isMCP {
			w.Header().Set("Deprecation", "true")
			w.Header().Set("Warning", http11DeprecationWarning)
			w.Header().Set("X-OMF-Deprecated-Protocol", "http/1.1")
			if s.supportsH2CUpgrade() {
				w.Header().Set("Upgrade", "h2c")
				w.Header().Set("X-OMF-H2C-Upgrade", "supported")
			}
		}

		reqID := resolveRequestID(r)
		w.Header().Set("X-Request-Id", reqID)
		w.Header().Set("X-OMF-Protocol-Version", s.activeProtocolVersion())
		if ver := s.cfg.Version.Version; ver != "" {
			w.Header().Set("X-OMF-Server-Version", ver)
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept, Connect-Protocol-Version, Connect-Timeout-Ms, Content-Encoding, Accept-Encoding, X-Request-Id, Mcp-Session-Id, MCP-Protocol-Version, Last-Event-ID, X-OMF-Default-FFmpeg, X-OMF-Default-Dir, X-OMF-Default-Installation-Id")
		w.Header().Set("Access-Control-Expose-Headers", "Connect-Protocol-Version, Content-Encoding, Alt-Svc, Deprecation, Warning, X-OMF-Deprecated-Protocol, X-OMF-H2C-Upgrade, X-OMF-Protocol-Version, X-OMF-Server-Version, Upgrade, X-Request-Id, Mcp-Session-Id, MCP-Protocol-Version")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Body != nil && s.cfg.MaxBodyBytes > 0 && !isMCP {
			r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)
		}
		next.ServeHTTP(w, r.WithContext(withHTTPProto(r.Context(), normalizedWireHTTPProto(r))))
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	s.touchActivity()
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.MarshalWrite(w, s.pingPayload(r.Proto))
}

func (s *Server) serverFeatures(protos []string) []string {
	var feats []string
	if !s.cfg.DisableRPC {
		feats = append(feats,
			"typed-rpc-v2",
			"raw-ndjson",
			"unified-prefixes",
			"cbor-raw",
			"ndjson-codec",
			"rpc-header-target",
		)
	}
	if s.cfg.MCPHandler != nil {
		feats = append(feats, "mcp-streamable-http", "mcp-read-only", "mcp-header-target")
		if s.cfg.MCPStateless {
			feats = append(feats, "mcp-stateless")
		} else {
			feats = append(feats, "mcp-stateful")
		}
		if s.cfg.MCPJSONResponse {
			feats = append(feats, "mcp-json-response")
		}
	}
	feats = append(feats, "bearer-auth", "simd-baseline")
	if s.supportsH2CUpgrade() {
		feats = append(feats, "h2c-upgrade")
	}
	if slices.Contains(protos, "h3") {
		feats = append(feats, "http3")
	}
	return feats
}

func (s *Server) pingPayload(httpProto string) PingResult {
	s.stateMu.RLock()
	bound := s.boundEndpoint
	httpURL := s.boundHTTPURL
	protos := append([]string(nil), s.activeProtos...)
	s.stateMu.RUnlock()

	return PingResult{
		OK:                      true,
		Status:                  "ready",
		Protocol:                s.activeProtocolVersion(),
		Version:                 s.cfg.Version.Version,
		Transport:               s.ep.Kind,
		Endpoint:                bound,
		HTTPURL:                 httpURL,
		MCPURL:                  s.mcpURL(httpURL),
		MCPMode:                 s.mcpMode(),
		Protocols:               protos,
		DeprecatedProtocols:     s.activeDeprecatedProtocols(protos),
		H2CUpgrade:              s.supportsH2CUpgrade(),
		Codecs:                  s.activeCodecs(),
		Features:                s.serverFeatures(protos),
		SIMDBaseline:            simd.ActiveProfile().Baseline,
		AuthRequired:            s.cfg.AuthToken != "",
		DefaultTargetConfigured: !s.cfg.DefaultTarget.IsZero(),
		DefaultTargetKind:       s.cfg.DefaultTarget.Kind(),
		HTTPProtocol:            httpProto,
		ServerTime:              time.Now().UTC().Format(time.RFC3339),
	}
}
