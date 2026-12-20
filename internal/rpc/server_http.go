package rpc

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"time"

	"connectrpc.com/connect/v2/connectgzip"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

func (s *Server) newHTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealthz)
	connecthttp.Mount(
		mux,
		s.connectSrv,
		connecthttp.WithCodecs(rpcclient.ConnectCodecs()...),
		connecthttp.WithCompressors(connectgzip.New()),
		connecthttp.WithReadMaxBytes(int(s.cfg.MaxBodyBytes)),
	)
	return s.withMiddleware(mux)
}

func (s *Server) newHTTPServer(handler http.Handler, tlsCfg *tls.Config) *http.Server {
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	switch s.ep.Kind {
	case TransportHTTPS:
		if !s.cfg.DisableHTTP2 {
			protocols.SetHTTP2(true)
		}
	case TransportHTTP:
		if !s.cfg.DisableHTTP2 {
			protocols.SetUnencryptedHTTP2(true)
		}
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

		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept, Connect-Protocol-Version, Connect-Timeout-Ms, Content-Encoding, Accept-Encoding")
		w.Header().Set("Access-Control-Expose-Headers", "Connect-Protocol-Version, Content-Encoding, Alt-Svc")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Body != nil && s.cfg.MaxBodyBytes > 0 {
			r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)
		}
		next.ServeHTTP(w, r)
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
	_ = json.NewEncoder(w).Encode(s.pingPayload(r.Proto))
}

func (s *Server) pingPayload(httpProto string) PingResult {
	s.stateMu.RLock()
	bound := s.boundEndpoint
	protos := append([]string(nil), s.activeProtos...)
	s.stateMu.RUnlock()

	return PingResult{
		OK:           true,
		Status:       "ready",
		Protocol:     ProtocolVersion,
		Version:      s.cfg.Version.Version,
		Transport:    s.ep.Kind,
		Endpoint:     bound,
		Protocols:    protos,
		Codecs:       []string{rpcclient.CodecJSON, rpcclient.CodecCBOR},
		HTTPProtocol: httpProto,
		ServerTime:   time.Now().UTC().Format(time.RFC3339),
	}
}
