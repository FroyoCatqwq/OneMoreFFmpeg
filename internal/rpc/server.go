package rpc

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
)

const (
	defaultMaxBodyBytes    = 4 * 1024 * 1024 // 4 MiB
	defaultMaxConcurrent   = 16
	defaultRequestTimeout  = 60 * time.Second
	defaultReadHeaderTime  = 10 * time.Second
	maxCapturedStderrBytes = 16 * 1024
)

// ServerConfig configures a unified Connect-RPC v2 server over local IPC
// (Named Pipe / Unix Domain Socket), plaintext HTTP/1.1+h2c, or TLS 1.3
// dual-stack HTTP/3 + HTTP/2 + HTTP/1.1.
type ServerConfig struct {
	Listen          string
	InsecureHTTP    bool
	TLSCertFile     string
	TLSKeyFile      string
	TLSSelfSigned   bool
	TLSCAOut        string
	DisableHTTP3    bool
	DisableHTTP2    bool
	DisableHTTP1    bool
	AuthToken       string
	MaxConcurrent   int
	RequestTimeout  time.Duration
	IdleTimeout     time.Duration
	MaxBodyBytes    int64
	ReadyFile       string
	Version         buildinfo.Info
	Engine          engine.Service
	Executor        CommandExecutor
	DefaultTarget   engine.DefaultTarget
	Stderr          io.Writer
	DisableRPC      bool
	MCPHandler      http.Handler
	MCPPath         string
	MCPStateless    bool
	MCPJSONResponse bool
	MCPAllowedHosts []string
	MCPAuthHandled  bool
}

// Server serves Connect-RPC v2 (/omf.v2.Service/*) with JSON and CBOR codecs,
// plus GET /healthz over Named Pipe, Unix Domain Socket, plaintext HTTP/1.1+h2c,
// or TLS 1.3 dual-stack HTTP/3 + HTTP/2 + HTTP/1.1.
type Server struct {
	cfg            ServerConfig
	ep             Endpoint
	connectSrv     *connect.Server
	boundEndpoint  string
	boundHTTPURL   string
	activeProtos   []string
	tlsFingerprint string
	h3HeaderSetter func(http.Header) error
	h2cBridge      *h2cUpgradeBridge
	sem            chan struct{}
	lastActivity   atomic.Int64
	stateMu        sync.RWMutex
}

// NewServer validates configuration and builds a Server ready to Serve(ctx).
func NewServer(cfg ServerConfig) (*Server, error) {
	if runtime.GOOS == "darwin" {
		return nil, apperrors.New(apperrors.E1001,
			"one-more-ffmpeg serve is not supported on macOS (client-only platform); run serve on Linux or Windows and connect with one-more-ffmpeg client")
	}
	if cfg.DisableRPC && cfg.MCPHandler == nil {
		return nil, apperrors.New(apperrors.E9001, "server requires MCPHandler when DisableRPC is set")
	}
	if !cfg.DisableRPC && cfg.Engine == nil && cfg.Executor == nil {
		return nil, apperrors.New(apperrors.E9001, "rpc server requires a non-nil Engine or CommandExecutor")
	}
	if err := cfg.DefaultTarget.Validate(); err != nil {
		return nil, err
	}
	cfg.DefaultTarget = cfg.DefaultTarget.Normalize()
	if cfg.MCPHandler != nil {
		normPath, err := normalizeMCPPath(cfg.MCPPath)
		if err != nil {
			return nil, err
		}
		cfg.MCPPath = normPath
	}
	ep, err := ParseEndpoint(cfg.Listen)
	if err != nil {
		return nil, err
	}
	if ep.Kind == TransportHTTP && !cfg.InsecureHTTP {
		return nil, apperrors.New(apperrors.E1001,
			"plaintext HTTP server requires explicit --insecure-http (or OMF_INSECURE_HTTP=1); use https:// with TLS 1.3 or --listen local for local IPC")
	}
	if ep.Kind == TransportHTTPS {
		if cfg.TLSCertFile == "" && cfg.TLSKeyFile == "" && !cfg.TLSSelfSigned {
			return nil, apperrors.New(apperrors.E7001,
				"https:// server requires --tls-cert and --tls-key, or --tls-self-signed for ephemeral TLS 1.3 testing")
		}
		if (cfg.TLSCertFile == "") != (cfg.TLSKeyFile == "") {
			return nil, apperrors.New(apperrors.E7001, "both --tls-cert and --tls-key must be specified together")
		}
		if ep.ForceProtocol == "h3" && (cfg.DisableHTTP3 || isServerHTTP3Disabled()) {
			return nil, apperrors.New(apperrors.E7005, "h3:///quic:// listener conflicts with --disable-http3 / OMF_DISABLE_HTTP3")
		}
		if cfg.DisableHTTP3 && cfg.DisableHTTP2 && cfg.DisableHTTP1 {
			return nil, apperrors.New(apperrors.E7005, "cannot disable HTTP/3, HTTP/2, and HTTP/1.1 simultaneously")
		}
	}
	if ep.Kind == TransportHTTP {
		if ep.ForceProtocol == "h2c" && cfg.DisableHTTP2 {
			return nil, apperrors.New(apperrors.E7005, "h2c:// listener conflicts with --disable-http2")
		}
		if cfg.DisableHTTP2 && (cfg.DisableHTTP1 || ep.ForceProtocol == "h2c") {
			return nil, apperrors.New(apperrors.E7005, "cannot disable both HTTP/2 (h2c) and HTTP/1.1 on plaintext TCP listener")
		}
	}
	if ep.Kind == TransportPipe || ep.Kind == TransportUnix {
		if cfg.DisableHTTP2 && cfg.DisableHTTP1 {
			return nil, apperrors.New(apperrors.E7005, "cannot disable both HTTP/2 (h2c) and HTTP/1.1 on local IPC listener")
		}
	}
	cfg.AuthToken = strings.TrimSpace(cfg.AuthToken)
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = defaultMaxConcurrent
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = defaultRequestTimeout
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = defaultMaxBodyBytes
	}
	if cfg.Stderr == nil {
		cfg.Stderr = os.Stderr
	}
	s := &Server{
		cfg: cfg,
		ep:  ep,
		sem: make(chan struct{}, cfg.MaxConcurrent),
	}
	if !cfg.DisableRPC {
		s.connectSrv = s.newConnectServer()
	}
	s.touchActivity()
	return s, nil
}

// ConnectServer returns the underlying *connect.Server for in-process testing
// (e.g. connectinprocess.New) or custom mux mounting.
func (s *Server) ConnectServer() *connect.Server {
	return s.connectSrv
}

// Handler returns the configured HTTP handler (Connect-RPC v2 + /healthz + CORS).
func (s *Server) Handler() http.Handler {
	return s.newHTTPHandler()
}

func (s *Server) touchActivity() {
	s.lastActivity.Store(time.Now().UnixNano())
}

func (s *Server) effectiveTimeout(timeoutMS int) time.Duration {
	timeout := s.cfg.RequestTimeout
	if timeoutMS > 0 {
		if reqT := time.Duration(timeoutMS) * time.Millisecond; reqT < timeout {
			timeout = reqT
		}
	}
	return timeout
}

func (s *Server) acquireSlot(ctx context.Context) bool {
	select {
	case s.sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *Server) releaseSlot() {
	<-s.sem
}

func (s *Server) setTLSFingerprint(fp string) {
	s.stateMu.Lock()
	s.tlsFingerprint = fp
	s.stateMu.Unlock()
}

// Serve binds the listener(s), emits startup/security notices, optionally writes
// --ready-file, and serves until ctx is cancelled or idle timeout fires.
func (s *Server) Serve(ctx context.Context) error {
	listeners, err := s.setupListeners()
	if err != nil {
		return err
	}
	defer func() {
		if listeners.cleanup != nil {
			listeners.cleanup()
		}
	}()

	s.stateMu.Lock()
	s.boundEndpoint = listeners.bound
	s.boundHTTPURL = listeners.httpURL
	s.activeProtos = listeners.protos
	if listeners.h3Srv != nil {
		s.h3HeaderSetter = listeners.h3Srv.SetQUICHeaders
	}
	s.stateMu.Unlock()

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	innerHandler := s.newInnerHTTPHandler()
	var h2cBridge *h2cUpgradeBridge
	if listeners.ln != nil && s.supportsH2CUpgrade() {
		h2cBridge = newH2CUpgradeBridge(innerHandler, listeners.ln.Addr(), serveCtx)
		s.stateMu.Lock()
		s.h2cBridge = h2cBridge
		s.stateMu.Unlock()
	}
	handler := s.withH2CUpgrade(innerHandler)
	if listeners.h3Srv != nil {
		listeners.h3Srv.Handler = innerHandler
	}
	var httpSrv *http.Server
	if listeners.ln != nil {
		httpSrv = s.newHTTPServer(handler, listeners.tcpTLS)
		httpSrv.BaseContext = func(net.Listener) context.Context { return serveCtx }
	}
	if httpSrv == nil && listeners.h3Srv == nil {
		listeners.closeAll()
		return apperrors.New(apperrors.E9001, "no active RPC listeners configured")
	}

	s.emitStartupNotices()

	if s.cfg.ReadyFile != "" {
		if err := s.writeReadyFile(listeners.bound); err != nil {
			listeners.closeAll()
			return err
		}
		defer func() { _ = os.Remove(s.cfg.ReadyFile) }()
	}

	errCh := make(chan error, 3)
	var serveWG sync.WaitGroup
	s.startIdleWatcher(&serveWG, serveCtx, cancelServe)
	if h2cBridge != nil {
		serveWG.Go(func() {
			if err := h2cBridge.serve(); err != nil {
				errCh <- err
			}
		})
	}
	if httpSrv != nil && listeners.ln != nil {
		serveWG.Go(func() {
			if err := httpSrv.Serve(listeners.ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- err
			}
		})
	}
	if listeners.h3Srv != nil && listeners.udpConn != nil {
		serveWG.Go(func() {
			if err := listeners.h3Srv.Serve(listeners.udpConn); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
				errCh <- err
			}
		})
	}

	var serveErr error
	select {
	case <-serveCtx.Done():
	case serveErr = <-errCh:
		cancelServe()
	}

	shutCtx, cancelShut := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShut()
	if httpSrv != nil {
		_ = httpSrv.Shutdown(shutCtx)
	}
	if h2cBridge != nil {
		h2cBridge.shutdown(shutCtx)
	}
	if listeners.h3Srv != nil {
		_ = listeners.h3Srv.Shutdown(shutCtx)
		_ = listeners.h3Srv.Close()
	}
	if listeners.udpConn != nil {
		_ = listeners.udpConn.Close()
	}
	serveWG.Wait()
	return serveErr
}

func (s *Server) writeReadyFile(bound string) error {
	s.stateMu.RLock()
	httpURL := s.boundHTTPURL
	protos := append([]string(nil), s.activeProtos...)
	fp := s.tlsFingerprint
	s.stateMu.RUnlock()

	ready := ReadyInfo{
		Protocol:            s.activeProtocolVersion(),
		Version:             s.cfg.Version.Version,
		Transport:           s.ep.Kind,
		Endpoint:            bound,
		HTTPURL:             httpURL,
		MCPURL:              s.mcpURL(httpURL),
		MCPMode:             s.mcpMode(),
		Protocols:           protos,
		DeprecatedProtocols: s.activeDeprecatedProtocols(protos),
		H2CUpgrade:          s.supportsH2CUpgrade(),
		Codecs:              s.activeCodecs(),
		Features:            s.serverFeatures(protos),
		SIMDBaseline:        simd.ActiveProfile().Baseline,
		AuthRequired:        s.cfg.AuthToken != "",
		TLSFingerprint:      fp,
		PID:                 os.Getpid(),
		StartedAt:           time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.Marshal(ready, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	if err := fsatomic.WriteFile(s.cfg.ReadyFile, append(raw, '\n'), 0o644); err != nil {
		return apperrors.New(apperrors.E1001, fmt.Sprintf("write ready-file %s failed: %v", s.cfg.ReadyFile, err))
	}
	return nil
}

func (s *Server) startIdleWatcher(wg *sync.WaitGroup, ctx context.Context, cancel context.CancelFunc) {
	if s.cfg.IdleTimeout <= 0 {
		return
	}
	wg.Go(func() {
		ticker := time.NewTicker(max(s.cfg.IdleTimeout/4, 100*time.Millisecond))
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				last := time.Unix(0, s.lastActivity.Load())
				if time.Since(last) >= s.cfg.IdleTimeout {
					_, _ = fmt.Fprintf(s.cfg.Stderr, "one-more-ffmpeg serve: idle timeout (%s) reached, shutting down\n", s.cfg.IdleTimeout)
					cancel()
					return
				}
			}
		}
	})
}

func (s *Server) emitStartupNotices() {
	s.stateMu.RLock()
	bound := s.boundEndpoint
	httpURL := s.boundHTTPURL
	protos := append([]string(nil), s.activeProtos...)
	s.stateMu.RUnlock()

	if notice := s.ep.DeprecationNotice(); notice != "" {
		_, _ = fmt.Fprintln(s.cfg.Stderr, notice)
	}
	if s.ep.Kind == TransportHTTP {
		if !s.ep.IsLoopback {
			_, _ = fmt.Fprintf(s.cfg.Stderr,
				"SECURITY WARNING [OMF-W1008]: Plaintext HTTP server listening on non-loopback address %s.\n"+
					"  DO NOT expose this port on the public internet! Traffic is UNENCRYPTED and UNAUTHENTICATED.\n"+
					"  Use https:// with TLS 1.3 (--tls-cert/--tls-key) or a TLS reverse proxy for untrusted networks.\n",
				bound)
		} else {
			_, _ = fmt.Fprintf(s.cfg.Stderr,
				"WARNING [OMF-W1008]: Running plaintext HTTP server on %s (development/testing mode; no TLS encryption and no authentication).\n",
				bound)
		}
	}
	if s.cfg.DisableRPC && s.cfg.MCPHandler != nil {
		s.emitMCPStartupNotices(bound, httpURL, protos)
		return
	}
	if len(deprecatedProtocolsFor(protos)) > 0 {
		_, _ = fmt.Fprintf(s.cfg.Stderr,
			"DEPRECATION WARNING [OMF-W1009]: HTTP/1.1 RPC transport is deprecated and will be removed in a future release; prefer HTTP/3 (QUIC), HTTP/2, or h2c (HTTP/1.1 Upgrade: h2c auto-upgrade is active; pass --disable-http1 to disable HTTP/1.1 now).\n")
	}
	authMode := "none"
	if s.cfg.AuthToken != "" {
		authMode = "bearer"
	}
	urlPart := ""
	if httpURL != "" {
		urlPart = " http_url=" + httpURL
	}
	_, _ = fmt.Fprintf(s.cfg.Stderr, "one-more-ffmpeg serve ready: endpoint=%s%s transport=%s protocol=%s http=%s codecs=json,cbor,ndjson auth=%s\n",
		bound, urlPart, s.ep.Kind, ProtocolVersion, strings.Join(protos, ","), authMode)
}
