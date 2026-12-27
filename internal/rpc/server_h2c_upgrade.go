package rpc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http2/hpack"
)

const (
	http2ClientPreface = "PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n"
	h2FrameData        = 0x0
	h2FrameHeaders     = 0x1
	h2FrameSettings    = 0x4
	h2FlagEndStream    = 0x1
	h2FlagEndHeaders   = 0x4
	h2MaxDataChunk     = 16384
)

type chanListener struct {
	addr   net.Addr
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newChanListener(addr net.Addr) *chanListener {
	return &chanListener{
		addr:   addr,
		conns:  make(chan net.Conn, 64),
		closed: make(chan struct{}),
	}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c, ok := <-l.conns:
		if !ok {
			return nil, net.ErrClosed
		}
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error {
	l.once.Do(func() {
		close(l.closed)
		for {
			select {
			case c := <-l.conns:
				if c != nil {
					_ = c.Close()
				}
			default:
				return
			}
		}
	})
	return nil
}

func (l *chanListener) Addr() net.Addr {
	if l.addr != nil {
		return l.addr
	}
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}
}

func (l *chanListener) handOff(c net.Conn) bool {
	select {
	case <-l.closed:
		return false
	case l.conns <- c:
		return true
	}
}

type prefixConn struct {
	net.Conn
	reader io.Reader
}

func (c *prefixConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

type h2cUpgradeBridge struct {
	ln  *chanListener
	srv *http.Server
}

func newH2CUpgradeBridge(handler http.Handler, addr net.Addr, baseCtx context.Context) *h2cUpgradeBridge {
	protos := new(http.Protocols)
	protos.SetUnencryptedHTTP2(true)
	ln := newChanListener(addr)
	return &h2cUpgradeBridge{
		ln: ln,
		srv: &http.Server{
			Handler:           handler,
			Protocols:         protos,
			ReadHeaderTimeout: defaultReadHeaderTime,
			BaseContext:       func(net.Listener) context.Context { return baseCtx },
		},
	}
}

func (b *h2cUpgradeBridge) serve() error {
	err := b.srv.Serve(b.ln)
	if errors.Is(err, http.ErrServerClosed) || errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (b *h2cUpgradeBridge) shutdown(ctx context.Context) {
	_ = b.ln.Close()
	_ = b.srv.Shutdown(ctx)
}

func (s *Server) supportsH2CUpgrade() bool {
	if s.cfg.DisableHTTP2 {
		return false
	}
	switch s.ep.Kind {
	case TransportHTTP:
		return !s.cfg.DisableHTTP1 && s.ep.ForceProtocol != "h2c"
	case TransportPipe, TransportUnix:
		return !s.cfg.DisableHTTP1
	default:
		return false
	}
}

// withH2CUpgrade transparently upgrades RFC 7540 Section 3.2 HTTP/1.1 requests
// carrying `Connection: Upgrade, HTTP2-Settings`, `Upgrade: h2c`, and
// `HTTP2-Settings` into full unencrypted HTTP/2 (h2c) connections served by Go
// 1.27's native net/http unencrypted HTTP/2 engine (zero deprecated packages).
// Plain HTTP/1.1 requests without Upgrade headers continue through HTTP/1.1.
func (s *Server) withH2CUpgrade(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 1 || !s.supportsH2CUpgrade() {
			next.ServeHTTP(w, r)
			return
		}
		settingsPayload, ok := parseH2CUpgradeHeaders(r)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		_ = settingsPayload

		s.stateMu.RLock()
		bridge := s.h2cBridge
		s.stateMu.RUnlock()
		if bridge == nil {
			next.ServeHTTP(w, r)
			return
		}

		body, bodyStatus, bodyErr := readBoundedUpgradeBody(r, s.cfg.MaxBodyBytes)
		if bodyErr != nil {
			http.Error(w, bodyErr.Error(), bodyStatus)
			return
		}

		rc := http.NewResponseController(w)
		conn, brw, err := rc.Hijack()
		if err != nil {
			if body != nil {
				r.Body = io.NopCloser(bytes.NewReader(body))
			}
			next.ServeHTTP(w, r)
			return
		}

		if _, err := brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: h2c\r\n\r\n"); err != nil {
			_ = conn.Close()
			return
		}
		if err := brw.Flush(); err != nil {
			_ = conn.Close()
			return
		}

		_ = conn.SetReadDeadline(time.Now().Add(defaultReadHeaderTime))
		preface := make([]byte, len(http2ClientPreface))
		if _, err := io.ReadFull(brw, preface); err != nil || string(preface) != http2ClientPreface {
			_ = conn.Close()
			return
		}
		// Read the client's actual initial SETTINGS frame (RFC 7540 §3.5) so we
		// forward exactly one client SETTINGS frame (never a duplicate from
		// HTTP2-Settings, which would cause strict nghttp2 peers to send
		// PROTOCOL_ERROR on a second SETTINGS ACK).
		clientSettingsFrame, err := readInitialClientSettingsFrame(brw)
		if err != nil {
			_ = conn.Close()
			return
		}
		_ = conn.SetReadDeadline(time.Time{})

		synthetic, err := buildH2CUpgradeStream1(r, clientSettingsFrame, body)
		if err != nil {
			_ = conn.Close()
			return
		}

		upgraded := &prefixConn{
			Conn:   conn,
			reader: io.MultiReader(bytes.NewReader(synthetic), brw.Reader, conn),
		}
		if !bridge.ln.handOff(upgraded) {
			_ = conn.Close()
		}
	})
}

func parseH2CUpgradeHeaders(r *http.Request) ([]byte, bool) {
	if !headerContainsToken(r.Header.Values("Upgrade"), "h2c") {
		return nil, false
	}
	connVals := r.Header.Values("Connection")
	if !headerContainsToken(connVals, "upgrade") || !headerContainsToken(connVals, "http2-settings") {
		return nil, false
	}
	settingsVals := r.Header.Values("HTTP2-Settings")
	if len(settingsVals) != 1 {
		return nil, false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(settingsVals[0]))
	if err != nil || len(decoded)%6 != 0 {
		return nil, false
	}
	return decoded, true
}

func headerContainsToken(values []string, target string) bool {
	for _, v := range values {
		for part := range strings.SplitSeq(v, ",") {
			if strings.EqualFold(strings.TrimSpace(part), target) {
				return true
			}
		}
	}
	return false
}

func readBoundedUpgradeBody(r *http.Request, maxBytes int64) ([]byte, int, error) {
	if r.Body == nil || r.ContentLength == 0 {
		return nil, http.StatusOK, nil
	}
	if maxBytes <= 0 {
		maxBytes = defaultMaxBodyBytes
	}
	if r.ContentLength > maxBytes {
		return nil, http.StatusRequestEntityTooLarge, errors.New("request body exceeds maximum allowed size")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return nil, http.StatusRequestEntityTooLarge, errors.New("request body exceeds maximum allowed size")
		}
		return nil, http.StatusBadRequest, errors.New("failed to read HTTP/1.1 upgrade request body")
	}
	if int64(len(data)) > maxBytes {
		return nil, http.StatusRequestEntityTooLarge, errors.New("request body exceeds maximum allowed size")
	}
	return data, http.StatusOK, nil
}

func readInitialClientSettingsFrame(r io.Reader) ([]byte, error) {
	var hdr [9]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	frameLen := int(hdr[0])<<16 | int(hdr[1])<<8 | int(hdr[2])
	if hdr[3] != h2FrameSettings || frameLen > 16384 {
		return nil, errors.New("expected initial HTTP/2 client SETTINGS frame")
	}
	frame := make([]byte, 9+frameLen)
	copy(frame[:9], hdr[:])
	if frameLen > 0 {
		if _, err := io.ReadFull(r, frame[9:]); err != nil {
			return nil, err
		}
	}
	return frame, nil
}

func buildH2CUpgradeStream1(r *http.Request, clientSettingsFrame, body []byte) ([]byte, error) {
	var wire bytes.Buffer
	wire.WriteString(http2ClientPreface)
	wire.Write(clientSettingsFrame)

	var hbuf bytes.Buffer
	enc := hpack.NewEncoder(&hbuf)
	path := r.URL.RequestURI()
	if path == "" {
		path = "/"
	}
	host := r.Host
	if host == "" {
		host = "localhost"
	}
	for _, f := range []hpack.HeaderField{
		{Name: ":method", Value: r.Method},
		{Name: ":scheme", Value: "http"},
		{Name: ":authority", Value: host},
		{Name: ":path", Value: path},
	} {
		if err := enc.WriteField(f); err != nil {
			return nil, err
		}
	}
	for name, vals := range r.Header {
		low := strings.ToLower(name)
		switch low {
		case "connection", "upgrade", "http2-settings", "keep-alive", "proxy-connection", "transfer-encoding", "host":
			continue
		case "te":
			if !strings.EqualFold(strings.TrimSpace(strings.Join(vals, ",")), "trailers") {
				continue
			}
		}
		for _, v := range vals {
			if err := enc.WriteField(hpack.HeaderField{Name: low, Value: v}); err != nil {
				return nil, err
			}
		}
	}

	var hdrFlags byte = h2FlagEndHeaders
	if len(body) == 0 {
		hdrFlags |= h2FlagEndStream
	}
	writeH2Frame(&wire, h2FrameHeaders, hdrFlags, 1, hbuf.Bytes())

	for off := 0; off < len(body); off += h2MaxDataChunk {
		end := min(off+h2MaxDataChunk, len(body))
		var dataFlags byte
		if end == len(body) {
			dataFlags = h2FlagEndStream
		}
		writeH2Frame(&wire, h2FrameData, dataFlags, 1, body[off:end])
	}
	return wire.Bytes(), nil
}

func writeH2Frame(dst *bytes.Buffer, frameType, flags byte, streamID uint32, payload []byte) {
	n := min(len(payload), 0xffffff)
	var hdr [9]byte
	hdr[0] = byte((n >> 16) & 0xff)
	hdr[1] = byte((n >> 8) & 0xff)
	hdr[2] = byte(n & 0xff)
	hdr[3] = frameType
	hdr[4] = flags
	binary.BigEndian.PutUint32(hdr[5:9], streamID&0x7fffffff)
	dst.Write(hdr[:])
	dst.Write(payload[:n])
}
