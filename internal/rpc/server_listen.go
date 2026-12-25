package rpc

import (
	"crypto/tls"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

type serverListeners struct {
	ln      net.Listener
	tcpTLS  *tls.Config
	udpConn net.PacketConn
	h3Srv   *http3.Server
	bound   string
	httpURL string
	protos  []string
	cleanup func()
}

func (l *serverListeners) closeAll() {
	if l.ln != nil {
		_ = l.ln.Close()
	}
	if l.udpConn != nil {
		_ = l.udpConn.Close()
	}
	if l.cleanup != nil {
		l.cleanup()
	}
}

func defaultServerQUICConfig() *quic.Config {
	return &quic.Config{
		HandshakeIdleTimeout:  5 * time.Second,
		MaxIdleTimeout:        45 * time.Second,
		KeepAlivePeriod:       15 * time.Second,
		MaxIncomingStreams:    256,
		MaxIncomingUniStreams: 128,
		Allow0RTT:             false,
	}
}

func isServerHTTP3Disabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("OMF_DISABLE_HTTP3")))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func formatBoundNetworkEndpoint(ep Endpoint, addr string) string {
	switch ep.CanonicalScheme {
	case "quic":
		return "quic://" + addr
	case "https":
		return "https://" + addr
	case "http":
		return "http://" + addr
	default:
		if ep.Kind == TransportHTTPS {
			return "https://" + addr
		}
		return "http://" + addr
	}
}

func formatBoundHTTPURL(ep Endpoint, addr string) string {
	switch ep.Kind {
	case TransportHTTPS:
		return "https://" + addr
	case TransportHTTP:
		return "http://" + addr
	default:
		return ""
	}
}

func (s *Server) setupListeners() (*serverListeners, error) {
	switch s.ep.Kind {
	case TransportHTTPS:
		return s.setupHTTPSListeners()
	case TransportHTTP:
		return s.setupPlaintextHTTPListener()
	case TransportPipe, TransportUnix:
		return s.setupLocalIPCListener()
	default:
		return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("unsupported transport %q", s.ep.Kind))
	}
}

func (s *Server) setupHTTPSListeners() (*serverListeners, error) {
	wantH2 := !s.cfg.DisableHTTP2 && s.ep.ForceProtocol != "h3"
	wantH1 := !s.cfg.DisableHTTP1 && s.ep.ForceProtocol != "h3"
	wantH3 := !s.cfg.DisableHTTP3 && !isServerHTTP3Disabled()

	// Strict QUIC-only mode: bind UDP directly without opening a throwaway TCP socket.
	if !wantH2 && !wantH1 {
		if !wantH3 {
			return nil, apperrors.New(apperrors.E7005, "no TLS protocols enabled (HTTP/3, HTTP/2, and HTTP/1.1 are all disabled)")
		}
		udpConn, err := net.ListenPacket("udp", s.ep.Address)
		if err != nil {
			return nil, apperrors.New(apperrors.E1001, fmt.Sprintf("strict QUIC/HTTP/3 UDP listen on %s failed: %v", s.ep.Address, err))
		}
		udpAddr, ok := udpConn.LocalAddr().(*net.UDPAddr)
		if !ok {
			_ = udpConn.Close()
			return nil, apperrors.New(apperrors.E9001, "unexpected UDP listener address type")
		}
		baseTLS, fp, tlsErr := resolveServerTLSConfig(s.cfg, udpAddr.String())
		if tlsErr != nil {
			_ = udpConn.Close()
			return nil, tlsErr
		}
		s.setTLSFingerprint(fp)
		h3Srv := &http3.Server{
			Port:              udpAddr.Port,
			TLSConfig:         http3.ConfigureTLSConfig(baseTLS.Clone()),
			ReadHeaderTimeout: defaultReadHeaderTime,
			QUICConfig:        defaultServerQUICConfig(),
		}
		return &serverListeners{
			udpConn: udpConn,
			h3Srv:   h3Srv,
			bound:   formatBoundNetworkEndpoint(s.ep, udpAddr.String()),
			httpURL: formatBoundHTTPURL(s.ep, udpAddr.String()),
			protos:  []string{"h3"},
			cleanup: func() {},
		}, nil
	}

	ln, bound, cleanup, err := ListenEndpoint(s.ep)
	if err != nil {
		return nil, err
	}
	baseTLS, fp, tlsErr := resolveServerTLSConfig(s.cfg, ln.Addr().String())
	if tlsErr != nil {
		_ = ln.Close()
		cleanup()
		return nil, tlsErr
	}
	s.setTLSFingerprint(fp)

	tcpTLS := baseTLS.Clone()
	var protos []string
	if wantH2 {
		tcpTLS.NextProtos = append(tcpTLS.NextProtos, "h2")
		protos = append(protos, "h2")
	}
	if wantH1 {
		tcpTLS.NextProtos = append(tcpTLS.NextProtos, "http/1.1")
		protos = append(protos, "http/1.1")
	}

	var udpConn net.PacketConn
	var h3Srv *http3.Server
	if wantH3 {
		ln, _, udpConn, err = bindDualStackUDP(s.ep, ln, bound)
		if err == nil && udpConn != nil {
			if tcpAddr, ok := ln.Addr().(*net.TCPAddr); ok {
				h3Srv = &http3.Server{
					Port:              tcpAddr.Port,
					TLSConfig:         http3.ConfigureTLSConfig(baseTLS.Clone()),
					ReadHeaderTimeout: defaultReadHeaderTime,
					QUICConfig:        defaultServerQUICConfig(),
				}
				protos = append([]string{"h3"}, protos...)
			}
		} else if err != nil {
			_, _ = fmt.Fprintf(s.cfg.Stderr, "warning: HTTP/3 UDP listener on %s unavailable (%v); serving TCP %s\n",
				ln.Addr().String(), err, strings.Join(protos, "/"))
		}
	}

	bound = formatBoundNetworkEndpoint(s.ep, ln.Addr().String())
	return &serverListeners{
		ln:      tls.NewListener(ln, tcpTLS),
		tcpTLS:  tcpTLS,
		udpConn: udpConn,
		h3Srv:   h3Srv,
		bound:   bound,
		httpURL: formatBoundHTTPURL(s.ep, ln.Addr().String()),
		protos:  protos,
		cleanup: cleanup,
	}, nil
}

func (s *Server) setupPlaintextHTTPListener() (*serverListeners, error) {
	ln, _, cleanup, err := ListenEndpoint(s.ep)
	if err != nil {
		return nil, err
	}
	var protos []string
	if !s.cfg.DisableHTTP2 {
		protos = append(protos, "h2c")
	}
	if !s.cfg.DisableHTTP1 && s.ep.ForceProtocol != "h2c" {
		protos = append(protos, "http/1.1")
	}
	return &serverListeners{
		ln:      ln,
		bound:   formatBoundNetworkEndpoint(s.ep, ln.Addr().String()),
		httpURL: formatBoundHTTPURL(s.ep, ln.Addr().String()),
		protos:  protos,
		cleanup: cleanup,
	}, nil
}

func (s *Server) setupLocalIPCListener() (*serverListeners, error) {
	ln, bound, cleanup, err := ListenEndpoint(s.ep)
	if err != nil {
		return nil, err
	}
	var protos []string
	if !s.cfg.DisableHTTP2 {
		protos = append(protos, "h2c")
	}
	if !s.cfg.DisableHTTP1 {
		protos = append(protos, "http/1.1")
	}
	return &serverListeners{
		ln:      ln,
		bound:   bound,
		protos:  protos,
		cleanup: cleanup,
	}, nil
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
			return nextLn, formatBoundNetworkEndpoint(ep, nextLn.Addr().String()), pc, nil
		}
		lastErr = lerr
		_ = pc.Close()
	}
	return ln, bound, nil, lastErr
}
