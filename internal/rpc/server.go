package rpc

import (
	"context"
	"crypto/tls"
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
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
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
	Listen         string
	InsecureHTTP   bool
	TLSCertFile    string
	TLSKeyFile     string
	TLSSelfSigned  bool
	TLSCAOut       string
	DisableHTTP3   bool
	DisableHTTP2   bool
	MaxConcurrent  int
	RequestTimeout time.Duration
	IdleTimeout    time.Duration
	MaxBodyBytes   int64
	ReadyFile      string
	Version        buildinfo.Info
	Engine         engine.Service
	Executor       CommandExecutor
	Stderr         io.Writer
}

// Server serves Connect-RPC v2 (/omf.v2.Service/*) with JSON and CBOR codecs,
// plus GET /healthz over Named Pipe, Unix Domain Socket, plaintext HTTP/1.1+h2c,
// or TLS 1.3 dual-stack HTTP/3 + HTTP/2 + HTTP/1.1.
type Server struct {
	cfg            ServerConfig
	ep             Endpoint
	connectSrv     *connect.Server
	boundEndpoint  string
	activeProtos   []string
	tlsFingerprint string
	h3HeaderSetter func(http.Header) error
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
	if cfg.Engine == nil && cfg.Executor == nil {
		return nil, apperrors.New(apperrors.E9001, "rpc server requires a non-nil Engine or CommandExecutor")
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
	}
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
	s.connectSrv = s.newConnectServer()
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

// Serve binds the listener(s), emits startup/security notices, optionally writes
// --ready-file, and serves until ctx is cancelled or idle timeout fires.
func (s *Server) Serve(ctx context.Context) error {
	ln, bound, cleanup, err := ListenEndpoint(s.ep)
	if err != nil {
		return err
	}
	defer cleanup()

	var (
		tcpTLS  *tls.Config
		h3Srv   *http3.Server
		udpConn net.PacketConn
		protos  []string
	)

	switch s.ep.Kind {
	case TransportHTTPS:
		baseTLS, fp, tlsErr := resolveServerTLSConfig(s.cfg, ln.Addr().String())
		if tlsErr != nil {
			_ = ln.Close()
			return tlsErr
		}
		s.stateMu.Lock()
		s.tlsFingerprint = fp
		s.stateMu.Unlock()

		tcpTLS = baseTLS.Clone()
		if s.cfg.DisableHTTP2 {
			tcpTLS.NextProtos = []string{"http/1.1"}
			protos = []string{"http/1.1"}
		} else {
			tcpTLS.NextProtos = []string{"h2", "http/1.1"}
			protos = []string{"h2", "http/1.1"}
		}

		if !s.cfg.DisableHTTP3 && !isServerHTTP3Disabled() {
			ln, bound, udpConn, err = bindDualStackUDP(s.ep, ln, bound)
			if err == nil && udpConn != nil {
				if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
					h3TLS := http3.ConfigureTLSConfig(baseTLS.Clone())
					h3Srv = &http3.Server{
						Port:              tcpAddr.Port,
						TLSConfig:         h3TLS,
						ReadHeaderTimeout: defaultReadHeaderTime,
						QUICConfig: &quic.Config{
							MaxIdleTimeout: 30 * time.Second,
						},
					}
					protos = append([]string{"h3"}, protos...)
				}
			} else if err != nil {
				_, _ = fmt.Fprintf(s.cfg.Stderr, "warning: HTTP/3 UDP listener on %s unavailable (%v); serving TCP %s\n",
					ln.Addr().String(), err, strings.Join(protos, "/"))
			}
		}
		ln = tls.NewListener(ln, tcpTLS)

	case TransportHTTP:
		if s.cfg.DisableHTTP2 {
			protos = []string{"http/1.1"}
		} else {
			protos = []string{"h2c", "http/1.1"}
		}
	case TransportPipe:
		protos = []string{"http/1.1"}
	case TransportUnix:
		protos = []string{"http/1.1"}
	}

	s.stateMu.Lock()
	s.boundEndpoint = bound
	s.activeProtos = protos
	if h3Srv != nil {
		s.h3HeaderSetter = h3Srv.SetQUICHeaders
	}
	s.stateMu.Unlock()

	handler := s.newHTTPHandler()
	if h3Srv != nil {
		h3Srv.Handler = handler
	}
	httpSrv := s.newHTTPServer(handler, tcpTLS)

	s.emitStartupNotices()

	if s.cfg.ReadyFile != "" {
		if err := s.writeReadyFile(bound); err != nil {
			_ = ln.Close()
			if udpConn != nil {
				_ = udpConn.Close()
			}
			return err
		}
		defer func() { _ = os.Remove(s.cfg.ReadyFile) }()
	}

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	s.startIdleWatcher(serveCtx, cancelServe)

	errCh := make(chan error, 2)
	var serveWG sync.WaitGroup
	serveWG.Go(func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	})
	if h3Srv != nil && udpConn != nil {
		serveWG.Go(func() {
			if err := h3Srv.Serve(udpConn); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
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
	_ = httpSrv.Shutdown(shutCtx)
	if h3Srv != nil {
		_ = h3Srv.Shutdown(shutCtx)
		_ = h3Srv.Close()
	}
	if udpConn != nil {
		_ = udpConn.Close()
	}
	serveWG.Wait()
	return serveErr
}

func (s *Server) writeReadyFile(bound string) error {
	s.stateMu.RLock()
	protos := append([]string(nil), s.activeProtos...)
	fp := s.tlsFingerprint
	s.stateMu.RUnlock()

	ready := ReadyInfo{
		Protocol:       ProtocolVersion,
		Version:        s.cfg.Version.Version,
		Transport:      s.ep.Kind,
		Endpoint:       bound,
		Protocols:      protos,
		Codecs:         []string{rpcclient.CodecJSON, rpcclient.CodecCBOR},
		TLSFingerprint: fp,
		PID:            os.Getpid(),
		StartedAt:      time.Now().UTC().Format(time.RFC3339),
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

func (s *Server) startIdleWatcher(ctx context.Context, cancel context.CancelFunc) {
	if s.cfg.IdleTimeout <= 0 {
		return
	}
	go func() {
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
	}()
}

func (s *Server) emitStartupNotices() {
	s.stateMu.RLock()
	bound := s.boundEndpoint
	protos := append([]string(nil), s.activeProtos...)
	s.stateMu.RUnlock()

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
	_, _ = fmt.Fprintf(s.cfg.Stderr, "one-more-ffmpeg serve ready: endpoint=%s transport=%s protocol=%s http=%s codecs=json,cbor\n",
		bound, s.ep.Kind, ProtocolVersion, strings.Join(protos, ","))
}

func isServerHTTP3Disabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("OMF_DISABLE_HTTP3")))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// bindDualStackUDP binds a UDP socket matching ln's TCP address. When the user
// requested an ephemeral port (:0) and the first chosen port's UDP side is already
// occupied or excluded (e.g. Windows Hyper-V UDP excluded port ranges), it binds
// UDP :0 first so the OS picks an available UDP port, then binds TCP on that
// exact port (retrying up to 16 times).
func bindDualStackUDP(ep Endpoint, ln net.Listener, bound string) (net.Listener, string, net.PacketConn, error) {
	if pc, err := net.ListenPacket("udp", ln.Addr().String()); err == nil {
		return ln, bound, pc, nil
	} else if !strings.HasSuffix(ep.Address, ":0") {
		return ln, bound, nil, err
	}
	var lastErr error
	for range 16 {
		pc, uerr := net.ListenPacket("udp", ep.Address)
		if uerr != nil {
			lastErr = uerr
			continue
		}
		udpAddr := pc.LocalAddr().String()
		nextLn, lerr := net.Listen("tcp", udpAddr)
		if lerr == nil {
			_ = ln.Close()
			return nextLn, "https://" + nextLn.Addr().String(), pc, nil
		}
		lastErr = lerr
		_ = pc.Close()
	}
	return ln, bound, nil, lastErr
}
