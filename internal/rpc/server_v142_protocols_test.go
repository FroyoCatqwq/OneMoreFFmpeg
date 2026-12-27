package rpc_test

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

func TestNDJSONWireCodecAndRawNDJSONStreaming(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "ndjson-ready.json")
	var stderrBuf bytes.Buffer
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Stderr:       &stderrBuf,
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
	require.Contains(t, info.Codecs, rpcclient.CodecNDJSON)
	require.Contains(t, info.Protocols, "h2c")
	require.Equal(t, []string{"http/1.1"}, info.DeprecatedProtocols)
	require.Contains(t, stderrBuf.String(), "OMF-W1009")

	t.Run("Connect-RPC v2 ndjson wire codec negotiates h2c for unary and streaming", func(t *testing.T) {
		cl, cerr := rpc.NewClient(rpc.ClientConfig{
			Endpoint: info.Endpoint,
			Codec:    rpcclient.CodecNDJSON,
		})
		require.NoError(t, cerr)
		defer cl.Close()

		ping, perr := cl.Ping(t.Context())
		require.NoError(t, perr)
		require.True(t, ping.OK)
		require.Contains(t, ping.Codecs, rpcclient.CodecNDJSON)
		require.Equal(t, "h2c", cl.NegotiatedProtocol())

		hw, herr := cl.Hardware(t.Context(), rpc.SimpleQueryParams{
			OutputFormat: "ndjson",
			Detail:       "standard",
			Where:        `vendor == "nvidia"`,
		})
		require.NoError(t, herr)
		require.Equal(t, 0, hw.ExitCode)
		require.Equal(t, "ndjson", hw.Format)
		require.GreaterOrEqual(t, len(hw.Frames), 3)

		var streamCount int
		for frame, ferr := range cl.PreflightStream(t.Context(), rpc.PreflightParams{Codecs: rpcclient.StringList{"libx264"}, Detail: "standard"}) {
			require.NoError(t, ferr)
			require.NotEmpty(t, frame)
			streamCount++
		}
		require.GreaterOrEqual(t, streamCount, 3)
	})

	t.Run("raw Accept: application/x-ndjson emits newline-delimited frames directly", func(t *testing.T) {
		h := srv.Handler()
		req := httptest.NewRequest(
			http.MethodPost,
			rpcclient.SpecHardware.Procedure,
			strings.NewReader(`{"detail":"standard","where":"vendor == 'nvidia'"}`),
		)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/x-ndjson")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, rec.Header().Get("Content-Type"), "application/x-ndjson")
		// httptest.NewRequest uses HTTP/1.1 -> must emit deprecation headers.
		require.Equal(t, "true", rec.Header().Get("Deprecation"))
		require.Equal(t, "http/1.1", rec.Header().Get("X-OMF-Deprecated-Protocol"))
		require.Contains(t, rec.Header().Get("Warning"), "OMF-W1009")

		var frames []contractv2.StreamFrame
		sc := bufio.NewScanner(bytes.NewReader(rec.Body.Bytes()))
		for sc.Scan() {
			var f contractv2.StreamFrame
			require.NoError(t, json.Unmarshal(sc.Bytes(), &f))
			frames = append(frames, f)
		}
		require.NoError(t, sc.Err())
		require.GreaterOrEqual(t, len(frames), 3)
		require.Equal(t, contractv2.FrameMeta, frames[0].Type)
		require.Equal(t, contractv2.FrameEnd, frames[len(frames)-1].Type)
	})
}

func TestStrictH2CAndQUICEndpointsAndDisableHTTP1(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()

	t.Run("strict h2c:// server disables deprecated HTTP/1.1", func(t *testing.T) {
		readyPath := filepath.Join(t.TempDir(), "h2c-ready.json")
		var stderrBuf bytes.Buffer
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:       "h2c://127.0.0.1:0",
			InsecureHTTP: true,
			ReadyFile:    readyPath,
			Version:      stub.BuildInfo(),
			Engine:       stub,
			Stderr:       &stderrBuf,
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
		require.Equal(t, []string{"h2c"}, info.Protocols)
		require.Empty(t, info.DeprecatedProtocols)
		require.True(t, strings.HasPrefix(info.Endpoint, "http://"), "expected normalized http:// endpoint, got %s", info.Endpoint)
		require.Equal(t, info.Endpoint, info.HTTPURL)
		require.Contains(t, stderrBuf.String(), "OMF-W1010")
		require.NotContains(t, stderrBuf.String(), "OMF-W1009")

		cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint, Codec: rpcclient.CodecCBOR})
		require.NoError(t, err)
		defer cl.Close()

		ping, err := cl.Ping(t.Context())
		require.NoError(t, err)
		require.True(t, ping.OK)
		require.Equal(t, "h2c", cl.NegotiatedProtocol())
	})

	t.Run("strict quic:// and h3:// server serves QUIC HTTP/3 without HTTP/1.1", func(t *testing.T) {
		dir := t.TempDir()
		readyPath := filepath.Join(dir, "quic-ready.json")
		caPath := filepath.Join(dir, "quic-ca.pem")
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:        "quic://127.0.0.1:0",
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
		require.Equal(t, []string{"h3"}, info.Protocols)
		require.Empty(t, info.DeprecatedProtocols)
		require.True(t, strings.HasPrefix(info.Endpoint, "quic://"), "expected quic:// endpoint, got %s", info.Endpoint)
		require.True(t, strings.HasPrefix(info.HTTPURL, "https://"), "expected https:// http_url, got %s", info.HTTPURL)

		for _, scheme := range []string{"h3://", "quic://"} {
			ep := strings.Replace(info.Endpoint, "quic://", scheme, 1)
			cl, cerr := rpc.NewClient(rpc.ClientConfig{
				Endpoint: ep,
				CAFile:   caPath,
				Codec:    rpcclient.CodecNDJSON,
			})
			require.NoError(t, cerr, scheme)
			ping, perr := cl.Ping(t.Context())
			require.NoError(t, perr, scheme)
			require.True(t, ping.OK, scheme)
			require.Equal(t, "h3", cl.NegotiatedProtocol(), scheme)
			cl.Close()
		}
	})

	t.Run("raw NDJSON supports gzip request body and returns 413 on oversized body", func(t *testing.T) {
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:       "http://127.0.0.1:0",
			InsecureHTTP: true,
			MaxBodyBytes: 512,
			Version:      stub.BuildInfo(),
			Engine:       stub,
			Stderr:       io.Discard,
		})
		require.NoError(t, err)
		h := srv.Handler()

		var gzBuf bytes.Buffer
		gw := gzip.NewWriter(&gzBuf)
		_, err = gw.Write([]byte(`{"detail":"compact"}`))
		require.NoError(t, err)
		require.NoError(t, gw.Close())

		req := httptest.NewRequest(http.MethodPost, rpcclient.SpecVersion.Procedure, &gzBuf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Content-Encoding", "gzip")
		req.Header.Set("Accept", "application/x-ndjson")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), `"type":"end"`)

		big := bytes.Repeat([]byte("a"), 1024)
		bigReq := httptest.NewRequest(http.MethodPost, rpcclient.SpecVersion.Procedure, bytes.NewReader(big))
		bigReq.Header.Set("Content-Type", "application/json")
		bigReq.Header.Set("Accept", "application/x-ndjson")
		bigRec := httptest.NewRecorder()
		h.ServeHTTP(bigRec, bigReq)
		require.Equal(t, http.StatusRequestEntityTooLarge, bigRec.Code, bigRec.Body.String())
		require.Contains(t, bigRec.Body.String(), `"resource_exhausted"`)
	})

	t.Run("local IPC falls back to HTTP/1.1 when server disables HTTP/2", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("ONE_MORE_FFMPEG_HOME", home)
		readyPath := filepath.Join(home, "ipc-h1-ready.json")
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:       "local",
			DisableHTTP2: true,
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
		require.Equal(t, []string{"http/1.1"}, info.Protocols)
		cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint, Codec: rpcclient.CodecNDJSON})
		require.NoError(t, err)
		defer cl.Close()
		ping, err := cl.Ping(t.Context())
		require.NoError(t, err)
		require.True(t, ping.OK)
	})

	t.Run("https with --disable-http1 serves H3+H2 and rejects HTTP/1.1", func(t *testing.T) {
		dir := t.TempDir()
		readyPath := filepath.Join(dir, "noh1-ready.json")
		caPath := filepath.Join(dir, "noh1-ca.pem")
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:        "https://127.0.0.1:0",
			TLSSelfSigned: true,
			TLSCAOut:      caPath,
			DisableHTTP1:  true,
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
		require.Equal(t, []string{"h3", "h2"}, info.Protocols)
		require.Empty(t, info.DeprecatedProtocols)

		h2Cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint, CAFile: caPath, DisableHTTP3: true, Codec: rpcclient.CodecNDJSON})
		require.NoError(t, err)
		defer h2Cl.Close()
		ping, err := h2Cl.Ping(t.Context())
		require.NoError(t, err)
		require.True(t, ping.OK)
		require.Equal(t, "h2", h2Cl.NegotiatedProtocol())

		h1Cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint, CAFile: caPath, DisableHTTP3: true, DisableHTTP2: true})
		require.NoError(t, err)
		defer h1Cl.Close()
		_, err = h1Cl.Ping(t.Context())
		require.Error(t, err, "HTTP/1.1-only client must fail against --disable-http1 server")
	})

	t.Run("raw NDJSON covers PreflightStream, ExecStream, and ExecStream non-zero exit error frame", func(t *testing.T) {
		srv, err := rpc.NewServer(rpc.ServerConfig{
			Listen:       "http://127.0.0.1:0",
			InsecureHTTP: true,
			Version:      stub.BuildInfo(),
			Engine:       stub,
			Executor: func(_ context.Context, _ []string, _, stderr io.Writer) int {
				_, _ = io.WriteString(stderr, "simulated executor failure\n")
				return 1
			},
			Stderr: io.Discard,
		})
		require.NoError(t, err)
		h := srv.Handler()

		pfReq := httptest.NewRequest(http.MethodPost, rpcclient.SpecPreflightStream.Procedure, strings.NewReader(`{"codecs":"libx264","detail":"standard"}`))
		pfReq.Header.Set("Content-Type", "application/json")
		pfReq.Header.Set("Accept", "application/x-ndjson")
		pfRec := httptest.NewRecorder()
		h.ServeHTTP(pfRec, pfReq)
		require.Equal(t, http.StatusOK, pfRec.Code, pfRec.Body.String())
		require.Contains(t, pfRec.Body.String(), `"type":"meta"`)
		require.Contains(t, pfRec.Body.String(), `"type":"end"`)

		// ExecStream hitting Executor with non-zero exit and zero stdout frames must emit OMF-E1007 error frame.
		exReq := httptest.NewRequest(http.MethodPost, rpcclient.SpecExecStream.Procedure, strings.NewReader(`{"args":["validate","--dir","/missing"]}`))
		exReq.Header.Set("Content-Type", "application/json")
		exReq.Header.Set("Accept", "application/x-ndjson")
		exRec := httptest.NewRecorder()
		h.ServeHTTP(exRec, exReq)
		require.Equal(t, http.StatusOK, exRec.Code, exRec.Body.String())
		require.Contains(t, exRec.Body.String(), `"type":"error"`)
		require.Contains(t, exRec.Body.String(), `"OMF-E1007"`)
		require.Contains(t, exRec.Body.String(), `simulated executor failure`)
	})
}
