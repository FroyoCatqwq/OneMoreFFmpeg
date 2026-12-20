package rpc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

const (
	defaultMaxBodyBytes    = 4 * 1024 * 1024 // 4 MiB
	defaultMaxConcurrent   = 16
	defaultRequestTimeout  = 60 * time.Second
	defaultReadHeaderTime  = 10 * time.Second
	maxCapturedStderrBytes = 16 * 1024
)

// ServerConfig configures a unified local IPC / plaintext HTTP JSON-RPC 2.0 server.
type ServerConfig struct {
	Listen         string
	InsecureHTTP   bool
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

// Server serves JSON-RPC 2.0 (/rpc), NDJSON streaming (/stream), and health (/healthz)
// over Named Pipe, Unix Domain Socket, or plaintext HTTP/1.1 + h2c.
type Server struct {
	cfg           ServerConfig
	ep            Endpoint
	boundEndpoint string
	sem           chan struct{}
	lastActivity  atomic.Int64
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
			"plaintext HTTP server requires explicit --insecure-http (or OMF_INSECURE_HTTP=1); TLS 1.3 + HTTP/3 will be added before stable v1.4.0. For local-only IPC, use --listen local")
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
	s.touchActivity()
	return s, nil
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

// Serve binds the listener, emits startup/security notices, optionally writes
// --ready-file, and serves until ctx is cancelled or idle timeout fires.
func (s *Server) Serve(ctx context.Context) error {
	ln, bound, cleanup, err := ListenEndpoint(s.ep)
	if err != nil {
		return err
	}
	defer cleanup()
	s.boundEndpoint = bound

	s.emitStartupNotices()

	if s.cfg.ReadyFile != "" {
		if err := s.writeReadyFile(bound); err != nil {
			_ = ln.Close()
			return err
		}
		defer func() { _ = os.Remove(s.cfg.ReadyFile) }()
	}

	httpSrv := s.newHTTPServer()

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	s.startIdleWatcher(serveCtx, cancelServe)

	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-serveCtx.Done():
		shutCtx, cancelShut := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelShut()
		_ = httpSrv.Shutdown(shutCtx)
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func (s *Server) writeReadyFile(bound string) error {
	ready := ReadyInfo{
		Protocol:  ProtocolVersion,
		Version:   s.cfg.Version.Version,
		Transport: s.ep.Kind,
		Endpoint:  bound,
		PID:       os.Getpid(),
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.MarshalIndent(ready, "", "  ")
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
	if s.ep.Kind == TransportHTTP {
		if !s.ep.IsLoopback {
			_, _ = fmt.Fprintf(s.cfg.Stderr,
				"SECURITY WARNING [OMF-W1008]: Plaintext HTTP server listening on non-loopback address %s.\n"+
					"  DO NOT expose this port on the public internet! Traffic is UNENCRYPTED and UNAUTHENTICATED.\n"+
					"  Use only on trusted private LANs or behind a TLS reverse proxy until TLS 1.3 + HTTP/3 and auth land in future releases.\n",
				s.boundEndpoint)
		} else {
			_, _ = fmt.Fprintf(s.cfg.Stderr,
				"WARNING [OMF-W1008]: Running plaintext HTTP server on %s (development/testing mode; no TLS encryption and no authentication).\n",
				s.boundEndpoint)
		}
	}
	_, _ = fmt.Fprintf(s.cfg.Stderr, "one-more-ffmpeg serve ready: endpoint=%s transport=%s protocol=%s\n",
		s.boundEndpoint, s.ep.Kind, ProtocolVersion)
}
