package rpc

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
)

func (s *Server) defaultTargetNoticeLabel() string {
	if kind := s.cfg.DefaultTarget.Kind(); kind != "" {
		return kind
	}
	return "none"
}

func (s *Server) allowedHostsNoticeLabel() string {
	if len(s.cfg.MCPAllowedHosts) == 0 {
		return "loopback-only"
	}
	return strings.Join(s.cfg.MCPAllowedHosts, ",")
}

func (s *Server) writeReadyFile(bound string) error {
	s.stateMu.RLock()
	httpURL := s.boundHTTPURL
	protos := append([]string(nil), s.activeProtos...)
	fp := s.tlsFingerprint
	s.stateMu.RUnlock()

	ready := ReadyInfo{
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
		TLSFingerprint:          fp,
		PID:                     os.Getpid(),
		StartedAt:               time.Now().UTC().Format(time.RFC3339),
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
	_, _ = fmt.Fprintf(s.cfg.Stderr, "one-more-ffmpeg serve ready: endpoint=%s%s transport=%s protocol=%s http=%s codecs=json,cbor,ndjson auth=%s default_target=%s\n",
		bound, urlPart, s.ep.Kind, ProtocolVersion, strings.Join(protos, ","), authMode, s.defaultTargetNoticeLabel())
}
