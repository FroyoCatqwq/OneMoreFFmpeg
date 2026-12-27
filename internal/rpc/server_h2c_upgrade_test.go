package rpc_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

func TestPlaintextHTTP11AutoUpgradeToH2CAndPreservedHTTP11(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "h2c-upgrade-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Stderr:       io.Discard,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-done)
	}()

	info := waitReadyFile(t, readyPath)
	require.True(t, strings.HasPrefix(info.Endpoint, "http://"))
	require.Equal(t, info.Endpoint, info.HTTPURL)
	require.True(t, info.H2CUpgrade)
	require.Equal(t, []string{"h2c", "http/1.1"}, info.Protocols)
	hostPort := strings.TrimPrefix(info.Endpoint, "http://")

	t.Run("plain HTTP/1.1 without Upgrade header stays preserved with OMF-W1009 and Upgrade hint", func(t *testing.T) {
		h1Protos := new(http.Protocols)
		h1Protos.SetHTTP1(true)
		hc := &http.Client{Transport: &http.Transport{Protocols: h1Protos}, Timeout: 5 * time.Second}
		resp, rerr := hc.Get(info.HTTPURL + "/healthz")
		require.NoError(t, rerr)
		defer resp.Body.Close()

		require.Equal(t, http.StatusOK, resp.StatusCode)
		require.Equal(t, "HTTP/1.1", resp.Proto)
		require.Equal(t, "true", resp.Header.Get("Deprecation"))
		require.Contains(t, resp.Header.Get("Warning"), "OMF-W1009")
		require.Equal(t, "h2c", resp.Header.Get("Upgrade"))
		require.Equal(t, "supported", resp.Header.Get("X-OMF-H2C-Upgrade"))
	})

	t.Run("RFC 7540 HTTP/1.1 Upgrade: h2c on POST /omf.v2.Service/Ping upgrades in-place to h2c", func(t *testing.T) {
		conn, derr := net.DialTimeout("tcp", hostPort, 5*time.Second)
		require.NoError(t, derr)
		defer conn.Close()
		require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))

		// Empty valid HTTP2-Settings payload (base64url encoded 0 bytes).
		settingsB64 := base64.RawURLEncoding.EncodeToString([]byte{0x00, 0x03, 0x00, 0x00, 0x00, 0x64})
		reqBody := `{}`
		rawReq := fmt.Sprintf(
			"POST %s HTTP/1.1\r\n"+
				"Host: %s\r\n"+
				"Content-Type: application/json\r\n"+
				"Connect-Protocol-Version: 1\r\n"+
				"Content-Length: %d\r\n"+
				"Connection: Upgrade, HTTP2-Settings\r\n"+
				"Upgrade: h2c\r\n"+
				"HTTP2-Settings: %s\r\n\r\n%s",
			rpcclient.SpecPing.Procedure, hostPort, len(reqBody), settingsB64, reqBody,
		)
		_, werr := io.WriteString(conn, rawReq)
		require.NoError(t, werr)

		br := bufio.NewReader(conn)
		statusLine, serr := br.ReadString('\n')
		require.NoError(t, serr)
		require.Contains(t, statusLine, "101 Switching Protocols")

		// Drain remaining 101 response headers.
		for {
			line, lerr := br.ReadString('\n')
			require.NoError(t, lerr)
			if line == "\r\n" {
				break
			}
		}

		// Send HTTP/2 client connection preface + empty client SETTINGS frame.
		var clientH2 bytes.Buffer
		clientH2.WriteString("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")
		clientH2.Write([]byte{0x00, 0x00, 0x00, 0x04, 0x00, 0x00, 0x00, 0x00, 0x00})
		_, werr = conn.Write(clientH2.Bytes())
		require.NoError(t, werr)

		// Read HTTP/2 frames until stream 1 DATA with END_STREAM arrives.
		var stream1Body bytes.Buffer
		var sawStream1End bool
		for !sawStream1End {
			var hdr [9]byte
			_, rerr := io.ReadFull(br, hdr[:])
			require.NoError(t, rerr)
			frameLen := int(hdr[0])<<16 | int(hdr[1])<<8 | int(hdr[2])
			frameType := hdr[3]
			flags := hdr[4]
			streamID := binary.BigEndian.Uint32(hdr[5:9]) & 0x7fffffff

			payload := make([]byte, frameLen)
			if frameLen > 0 {
				_, rerr = io.ReadFull(br, payload)
				require.NoError(t, rerr)
			}
			// ACK server SETTINGS frame (type 0x04 without ACK flag).
			if frameType == 0x04 && flags&0x01 == 0 {
				_, _ = conn.Write([]byte{0x00, 0x00, 0x00, 0x04, 0x01, 0x00, 0x00, 0x00, 0x00})
			}
			if streamID == 1 && frameType == 0x00 {
				stream1Body.Write(payload)
				if flags&0x01 != 0 {
					sawStream1End = true
				}
			}
			if streamID == 1 && frameType == 0x01 && flags&0x01 != 0 {
				sawStream1End = true
			}
		}

		var ping rpcclient.PingResult
		require.NoError(t, json.Unmarshal(stream1Body.Bytes(), &ping), stream1Body.String())
		require.True(t, ping.OK)
		require.Equal(t, "h2c", ping.HTTPProtocol)
		require.True(t, ping.H2CUpgrade)
		require.Equal(t, info.HTTPURL, ping.HTTPURL)
	})
}

func TestDeprecatedRPCPrefixAliasesEmitOMFW1010(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()

	t.Run("h3:// alias normalizes to quic:// with https:// http_url and OMF-W1010", func(t *testing.T) {
		dir := t.TempDir()
		readyPath := filepath.Join(dir, "h3-alias-ready.json")
		caPath := filepath.Join(dir, "h3-alias-ca.pem")
		var stderrBuf bytes.Buffer
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:        "h3://127.0.0.1:0",
			TLSSelfSigned: true,
			TLSCAOut:      caPath,
			ReadyFile:     readyPath,
			Version:       stub.BuildInfo(),
			Engine:        stub,
			Stderr:        &stderrBuf,
		})
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- srv.Serve(ctx) }()
		defer func() {
			cancel()
			require.NoError(t, <-done)
		}()

		info := waitReadyFile(t, readyPath)
		require.True(t, strings.HasPrefix(info.Endpoint, "quic://"))
		require.True(t, strings.HasPrefix(info.HTTPURL, "https://"))
		require.Contains(t, stderrBuf.String(), "OMF-W1010")
	})

	t.Run("h2:// alias normalizes to https:// with OMF-W1010", func(t *testing.T) {
		dir := t.TempDir()
		readyPath := filepath.Join(dir, "h2-alias-ready.json")
		caPath := filepath.Join(dir, "h2-alias-ca.pem")
		var stderrBuf bytes.Buffer
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:        "h2://127.0.0.1:0",
			TLSSelfSigned: true,
			TLSCAOut:      caPath,
			ReadyFile:     readyPath,
			Version:       stub.BuildInfo(),
			Engine:        stub,
			Stderr:        &stderrBuf,
		})
		require.NoError(t, err)

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- srv.Serve(ctx) }()
		defer func() {
			cancel()
			require.NoError(t, <-done)
		}()

		info := waitReadyFile(t, readyPath)
		require.True(t, strings.HasPrefix(info.Endpoint, "https://"))
		require.Equal(t, info.Endpoint, info.HTTPURL)
		require.Contains(t, stderrBuf.String(), "OMF-W1010")
	})
}

func TestH2CUpgradeOversizedBodyReturns413AndNonHijackRestoresBody(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "h2c-edge-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		MaxBodyBytes: 64,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Stderr:       io.Discard,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-done)
	}()

	info := waitReadyFile(t, readyPath)
	hostPort := strings.TrimPrefix(info.Endpoint, "http://")
	settingsB64 := base64.RawURLEncoding.EncodeToString([]byte{0x00, 0x03, 0x00, 0x00, 0x00, 0x64})

	// 1. Oversized Upgrade: h2c body must return 413 instead of falling through with drained body.
	conn, err := net.DialTimeout("tcp", hostPort, 5*time.Second)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	oversized := `{"pad":"` + strings.Repeat("a", 256) + `"}`
	rawReq := fmt.Sprintf(
		"POST %s HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nConnect-Protocol-Version: 1\r\nContent-Length: %d\r\nConnection: Upgrade, HTTP2-Settings\r\nUpgrade: h2c\r\nHTTP2-Settings: %s\r\n\r\n%s",
		rpcclient.SpecPing.Procedure, hostPort, len(oversized), settingsB64, oversized,
	)
	_, err = io.WriteString(conn, rawReq)
	require.NoError(t, err)
	statusLine, err := bufio.NewReader(conn).ReadString('\n')
	require.NoError(t, err)
	require.Contains(t, statusLine, "413")

	// 2. Non-hijackable ResponseWriter (httptest.ResponseRecorder) must restore r.Body intact.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, rpcclient.SpecPing.Procedure, strings.NewReader(`{}`))
	req.ProtoMajor = 1
	req.ProtoMinor = 1
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("Connection", "Upgrade, HTTP2-Settings")
	req.Header.Set("Upgrade", "h2c")
	req.Header.Set("HTTP2-Settings", settingsB64)
	srv.Handler().ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var ping rpcclient.PingResult
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ping))
	require.True(t, ping.OK)
}
