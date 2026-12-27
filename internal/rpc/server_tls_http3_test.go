package rpc_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

// TestTLS13HTTP3AndAutomaticFallbackChain verifies the full transport fallback chain:
//  1. TLS 1.3 dual-stack UDP+TCP -> negotiates HTTP/3 ("h3") with JSON & CBOR codecs + streaming.
//  2. TCP-only TLS 1.3 (HTTP/3 disabled/blocked) -> automatically falls back to HTTP/2 ("h2").
//  3. HTTP/1.1-only TLS 1.3 -> automatically falls back to HTTP/1.1 ("http/1.1").
//  4. In-process Connect transport (zero network) -> identical typed & streaming results.
func TestTLS13HTTP3AndAutomaticFallbackChain(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()

	t.Run("TLS 1.3 dual-stack negotiates HTTP/3 with JSON and CBOR + streaming", func(t *testing.T) {
		dir := t.TempDir()
		readyPath := filepath.Join(dir, "h3-ready.json")
		caPath := filepath.Join(dir, "server-ca.pem")

		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:        "https://127.0.0.1:0",
			TLSSelfSigned: true,
			TLSCAOut:      caPath,
			ReadyFile:     readyPath,
			Version:       stub.BuildInfo(),
			Engine:        stub,
			Stderr:        io.Discard,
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
		require.Equal(t, rpc.TransportHTTPS, info.Transport)
		require.NotEmpty(t, info.TLSFingerprint)
		require.Contains(t, info.Protocols, "h3")
		require.Contains(t, info.Protocols, "h2")
		require.Contains(t, info.Protocols, "http/1.1")

		for _, codecName := range []string{rpcclient.CodecJSON, rpcclient.CodecCBOR} {
			cl, cerr := rpc.NewClient(rpc.ClientConfig{
				Endpoint: info.Endpoint,
				Codec:    codecName,
				CAFile:   caPath,
			})
			require.NoError(t, cerr, codecName)

			ping, perr := cl.Ping(t.Context())
			require.NoError(t, perr, codecName)
			require.True(t, ping.OK, codecName)
			require.Equal(t, "h3", cl.NegotiatedProtocol(), "expected HTTP/3 negotiation for codec=%s", codecName)

			hw, herr := cl.Hardware(t.Context(), rpc.SimpleQueryParams{Detail: "standard", Where: `vendor == "nvidia"`})
			require.NoError(t, herr, codecName)
			require.Equal(t, 0, hw.ExitCode, codecName)
			require.NoError(t, contractv2.ValidateEnvelopeJSON(hw.Payload), codecName)

			var pfFrames int
			for _, ferr := range cl.PreflightStream(t.Context(), rpc.PreflightParams{Codecs: rpcclient.StringList{"libx264"}, Detail: "standard"}) {
				require.NoError(t, ferr, codecName)
				pfFrames++
			}
			require.GreaterOrEqual(t, pfFrames, 3, "expected meta+item+end over HTTP/3 stream (%s)", codecName)
			cl.Close()
		}

		// Verify TCP H2 client receives Alt-Svc header advertising HTTP/3.
		h2Client, err := rpc.NewClient(rpc.ClientConfig{
			Endpoint:     info.Endpoint,
			CAFile:       caPath,
			DisableHTTP3: true,
		})
		require.NoError(t, err)
		defer h2Client.Close()
		p, err := h2Client.Ping(t.Context())
		require.NoError(t, err)
		require.True(t, p.OK)
		require.Equal(t, "h2", h2Client.NegotiatedProtocol())

		// Verify direct TCP HTTP/2 healthz response carries Alt-Svc h3 header.
		ep, err := rpcclient.ParseEndpoint(info.Endpoint, "")
		require.NoError(t, err)
		hc, _, err := rpcclient.NewHTTPClientWithOptions(ep, rpcclient.TransportOptions{CAFile: caPath, DisableHTTP3: true})
		require.NoError(t, err)
		resp, err := hc.Get(info.Endpoint + "/healthz")
		require.NoError(t, err)
		_ = resp.Body.Close()
		require.Contains(t, resp.Header.Get("Alt-Svc"), "h3=")
	})

	t.Run("automatic fallback HTTP/3 -> HTTP/2 when server UDP/H3 is disabled", func(t *testing.T) {
		dir := t.TempDir()
		readyPath := filepath.Join(dir, "h2-ready.json")
		caPath := filepath.Join(dir, "server-ca.pem")

		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:        "https://127.0.0.1:0",
			TLSSelfSigned: true,
			TLSCAOut:      caPath,
			DisableHTTP3:  true,
			ReadyFile:     readyPath,
			Version:       stub.BuildInfo(),
			Engine:        stub,
			Stderr:        io.Discard,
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
		require.NotContains(t, info.Protocols, "h3")
		require.Contains(t, info.Protocols, "h2")

		// Client has HTTP/3 enabled by default; must seamlessly fall back to HTTP/2.
		cl, err := rpc.NewClient(rpc.ClientConfig{
			Endpoint: info.Endpoint,
			CAFile:   caPath,
		})
		require.NoError(t, err)
		defer cl.Close()

		res, err := cl.Version(t.Context(), rpc.SimpleQueryParams{Detail: "full"})
		require.NoError(t, err)
		require.Equal(t, 0, res.ExitCode)
		require.Equal(t, "h2", cl.NegotiatedProtocol())
	})

	t.Run("automatic fallback HTTP/3 -> HTTP/2 -> HTTP/1.1 when server only speaks HTTP/1.1", func(t *testing.T) {
		dir := t.TempDir()
		readyPath := filepath.Join(dir, "h1-ready.json")
		caPath := filepath.Join(dir, "server-ca.pem")

		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:        "https://127.0.0.1:0",
			TLSSelfSigned: true,
			TLSCAOut:      caPath,
			DisableHTTP3:  true,
			DisableHTTP2:  true,
			ReadyFile:     readyPath,
			Version:       stub.BuildInfo(),
			Engine:        stub,
			Stderr:        io.Discard,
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
		require.Equal(t, []string{"http/1.1"}, info.Protocols)

		cl, err := rpc.NewClient(rpc.ClientConfig{
			Endpoint: info.Endpoint,
			CAFile:   caPath,
		})
		require.NoError(t, err)
		defer cl.Close()

		res, err := cl.Doctor(t.Context(), rpc.SimpleQueryParams{Detail: "standard"})
		require.NoError(t, err)
		require.Equal(t, 0, res.ExitCode)
		require.Equal(t, "http/1.1", cl.NegotiatedProtocol())
	})

	t.Run("connectinprocess zero-network transport", func(t *testing.T) {
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:       "http://127.0.0.1:0",
			InsecureHTTP: true,
			Version:      stub.BuildInfo(),
			Engine:       stub,
			Stderr:       io.Discard,
		})
		require.NoError(t, err)

		inproc := connectinprocess.New(srv.ConnectServer(), connectinprocess.WithCopyFunc(rpcclient.JSONCopy))
		cl, err := rpcclient.New(rpcclient.Config{
			Endpoint:         rpcclient.Endpoint{Kind: rpcclient.TransportHTTP, BaseURL: "http://inprocess"},
			ConnectTransport: inproc,
		})
		require.NoError(t, err)
		defer cl.Close()

		res, err := cl.Version(t.Context(), rpcclient.SimpleQueryParams{Detail: "compact"})
		require.NoError(t, err)
		require.Equal(t, 0, res.ExitCode)
		var env map[string]any
		require.NoError(t, json.Unmarshal(res.Payload, &env))
		require.Equal(t, contractv2.SchemaVersion, env["schema"])
		require.Equal(t, true, env["ok"])
	})
}

func TestConnectProtocolOversizedAndMalformedHTTPHandling(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		MaxBodyBytes: 1024,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Stderr:       io.Discard,
	})
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, rpcclient.SpecPing.Procedure, strings.NewReader(`{"pad":"`+strings.Repeat("a", 2048)+`"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	rec := newBufferRecorder()
	srv.Handler().ServeHTTP(rec, req)
	require.GreaterOrEqual(t, rec.code, 400)
}

type bufferRecorder struct {
	header http.Header
	body   strings.Builder
	code   int
}

func newBufferRecorder() *bufferRecorder {
	return &bufferRecorder{header: make(http.Header), code: http.StatusOK}
}

func (r *bufferRecorder) Header() http.Header         { return r.header }
func (r *bufferRecorder) WriteHeader(code int)        { r.code = code }
func (r *bufferRecorder) Write(p []byte) (int, error) { return r.body.Write(p) }
