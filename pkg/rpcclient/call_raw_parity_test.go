package rpcclient

import (
	"context"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectgzip"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/require"
)

func TestNewRequestAndResponseTargetCoversAllCatalogUnaryProcedures(t *testing.T) {
	t.Parallel()

	unaryCount := 0
	for _, m := range MethodCatalog() {
		if m.Streaming {
			continue
		}
		unaryCount++
		spec, ok := ResolveSpec(m.Procedure)
		require.True(t, ok, "catalog method %s must resolve", m.Procedure)
		require.NotNil(t, newRequestTarget(spec), "missing newRequestTarget for %s", m.Procedure)
		require.NotNil(t, newResponseTarget(spec), "missing newResponseTarget for %s", m.Procedure)
	}
	require.Equal(t, 17, unaryCount)

	_, okOptReq := newRequestTarget(SpecCapabilitiesOptions).(*CapabilitiesOptionsParams)
	require.True(t, okOptReq)
	_, okOptRes := newResponseTarget(SpecCapabilitiesOptions).(*ExecResult)
	require.True(t, okOptRes)

	_, okProfReq := newRequestTarget(SpecCapabilitiesProfile).(*CapabilitiesProfileParams)
	require.True(t, okProfReq)
	_, okProfRes := newResponseTarget(SpecCapabilitiesProfile).(*ExecResult)
	require.True(t, okProfRes)
}

func TestCallRawCapabilitiesOptionsAndProfileOverJSONAndCBOR(t *testing.T) {
	t.Parallel()

	srv := connect.NewServer()
	srv.Register(
		connect.Method{
			Spec: SpecCapabilitiesOptions,
			Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
				var req CapabilitiesOptionsParams
				if err := stream.Receive(&req); err != nil {
					return err
				}
				payload, err := jsonv2.Marshal(map[string]any{
					"scope": req.Scope,
					"match": req.Match,
					"count": 42,
				})
				if err != nil {
					return err
				}
				return stream.Send(&ExecResult{
					ExitCode: 0,
					Format:   "json",
					Payload:  RawPayload(payload),
				})
			},
		},
		connect.Method{
			Spec: SpecCapabilitiesProfile,
			Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
				var req CapabilitiesProfileParams
				if err := stream.Receive(&req); err != nil {
					return err
				}
				payload, err := jsonv2.Marshal(map[string]any{
					"schema":  "omf.capabilities.profile/v1",
					"refresh": req.Refresh,
				})
				if err != nil {
					return err
				}
				return stream.Send(&ExecResult{
					ExitCode: 0,
					Format:   "json",
					Payload:  RawPayload(payload),
				})
			},
		},
	)

	mux := http.NewServeMux()
	connecthttp.Mount(
		mux,
		srv,
		connecthttp.WithCodecs(ConnectCodecs()...),
		connecthttp.WithCompressors(connectgzip.New()),
	)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	ep, err := ParseEndpoint(ts.URL, "")
	require.NoError(t, err)

	for _, codec := range []string{CodecJSON, CodecCBOR} {
		t.Run(codec, func(t *testing.T) {
			cli, err := New(Config{
				Endpoint:   ep,
				Codec:      codec,
				HTTPClient: ts.Client(),
			})
			require.NoError(t, err)
			defer cli.Close()

			// CallRaw with raw JSON bytes for CapabilitiesOptions.
			rawOpt, err := cli.CallRaw(t.Context(), "capabilities.options", jsontext.Value(`{"scope":"full","match":"bufsize"}`))
			require.NoError(t, err)
			var optRes ExecResult
			require.NoError(t, jsonv2.Unmarshal(rawOpt, &optRes))
			require.Equal(t, "json", optRes.Format)
			var optPayload map[string]any
			require.NoError(t, jsonv2.Unmarshal(optRes.Payload, &optPayload))
			require.Equal(t, "full", optPayload["scope"])
			require.Equal(t, "bufsize", optPayload["match"])
			require.Equal(t, float64(42), optPayload["count"])

			// Call with typed struct for CapabilitiesProfile.
			var profRes ExecResult
			require.NoError(t, cli.Call(t.Context(), SpecCapabilitiesProfile.Procedure, CapabilitiesProfileParams{Refresh: true}, &profRes))
			var profPayload map[string]any
			require.NoError(t, jsonv2.Unmarshal(profRes.Payload, &profPayload))
			require.Equal(t, "omf.capabilities.profile/v1", profPayload["schema"])
			require.Equal(t, true, profPayload["refresh"])
		})
	}
}

func TestDefaultTargetValidationAndNewConfigGuards(t *testing.T) {
	t.Parallel()

	require.True(t, (DefaultTarget{}).IsZero())
	require.True(t, (DefaultTarget{FFmpeg: "   "}).IsZero())
	hdrs, err := (DefaultTarget{}).Headers()
	require.NoError(t, err)
	require.Nil(t, hdrs)

	hdrs, err = (DefaultTarget{FFmpeg: " /usr/bin/ffmpeg "}).Headers()
	require.NoError(t, err)
	require.Equal(t, map[string]string{HeaderDefaultFFmpeg: "/usr/bin/ffmpeg"}, hdrs)

	hdrs, err = (DefaultTarget{Dir: "/opt/ffmpeg"}).Headers()
	require.NoError(t, err)
	require.Equal(t, map[string]string{HeaderDefaultDir: "/opt/ffmpeg"}, hdrs)

	hdrs, err = (DefaultTarget{InstallationID: "inst-1"}).Headers()
	require.NoError(t, err)
	require.Equal(t, map[string]string{HeaderDefaultInstallationID: "inst-1"}, hdrs)

	// Multiple selectors must fail.
	_, err = (DefaultTarget{InstallationID: "inst-1", FFmpeg: "/bin/ffmpeg"}).Headers()
	require.Error(t, err)
	_, err = (DefaultTarget{Dir: "/opt", FFmpeg: "/bin/ffmpeg"}).Headers()
	require.Error(t, err)

	// Raw untrimmed control characters must fail even if otherwise whitespace-only.
	for _, bad := range []DefaultTarget{
		{FFmpeg: "\r\n"},
		{Dir: " \x00 "},
		{InstallationID: "inst\ninjected"},
		{FFmpeg: "/bin/ffmpeg\rX-Evil: 1"},
	} {
		require.Error(t, bad.Validate(), "expected control char rejection for %+v", bad)
		_, err = bad.Headers()
		require.Error(t, err)
	}

	ep, err := ParseEndpoint("http://127.0.0.1:18080", "")
	require.NoError(t, err)

	// New() validates DefaultTarget unconditionally, even when ConnectTransport != nil.
	dummyTransport := connecthttp.NewTransport(http.DefaultClient, ep.BaseURL)
	_, err = New(Config{
		Endpoint:         ep,
		DefaultTarget:    DefaultTarget{FFmpeg: "\r\n"},
		ConnectTransport: dummyTransport,
	})
	require.Error(t, err)

	// Conflicting case-variant X-OMF-Default-* headers in Config.Headers must fail.
	_, err = New(Config{
		Endpoint:      ep,
		DefaultTarget: DefaultTarget{FFmpeg: "/bin/ffmpeg"},
		Headers:       map[string]string{"x-omf-default-dir": "/opt/ffmpeg"},
	})
	require.Error(t, err)

	_, err = New(Config{
		Endpoint: ep,
		Headers: map[string]string{
			"x-omf-default-dir":    "/opt/a",
			"X-OMF-Default-FFmpeg": "/opt/b/ffmpeg",
		},
	})
	require.Error(t, err)

	// Whitespace-only case-variant default target headers must be ignored deterministically,
	// including when Config.DefaultTarget is also configured (while control chars still fail).
	for range 20 {
		merged, merr := mergeClientHeaders(map[string]string{
			"x-omf-default-dir":      " /opt/ff ",
			"X-OMF-Default-Dir":      "   ",
			" x-omf-default-ffmpeg ": "  ",
			" X-Custom-Key ":         "v1",
		}, DefaultTarget{})
		require.NoError(t, merr)
		require.Equal(t, map[string]string{
			http.CanonicalHeaderKey(HeaderDefaultDir): "/opt/ff",
			"X-Custom-Key": "v1",
		}, merged)
	}

	mergedWithDT, err := mergeClientHeaders(map[string]string{
		"X-OMF-Default-FFmpeg": "",
		"x-omf-default-dir":    "   ",
	}, DefaultTarget{Dir: "/opt/from-dt"})
	require.NoError(t, err)
	require.Equal(t, map[string]string{HeaderDefaultDir: "/opt/from-dt"}, mergedWithDT)

	_, err = mergeClientHeaders(map[string]string{
		"X-OMF-Default-FFmpeg": "\r\n",
	}, DefaultTarget{Dir: "/opt/from-dt"})
	require.Error(t, err)
}

func TestWithDefaultTargetAndRequestIDHeaderOverrides(t *testing.T) {
	t.Parallel()

	var (
		mu          sync.Mutex
		seenHeaders []http.Header
	)
	recordHeaders := func(h http.Header) {
		mu.Lock()
		defer mu.Unlock()
		seenHeaders = append(seenHeaders, h.Clone())
	}

	srv := connect.NewServer()
	srv.Register(connect.Method{
		Spec: SpecPing,
		Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
			var req PingRequest
			if err := stream.Receive(&req); err != nil {
				return err
			}
			return stream.Send(&PingResult{OK: true})
		},
	})

	mux := http.NewServeMux()
	connecthttp.Mount(mux, srv, connecthttp.WithCodecs(ConnectCodecs()...))
	mux.HandleFunc(SpecExecStream.Procedure, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		_, _ = w.Write([]byte(`{"type":"done","seq":1}` + "\n"))
	})

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recordHeaders(r.Header)
		mux.ServeHTTP(w, r)
	}))
	defer ts.Close()

	ep, err := ParseEndpoint(ts.URL, "")
	require.NoError(t, err)

	cli, err := New(Config{
		Endpoint:      ep,
		HTTPClient:    ts.Client(),
		DefaultTarget: DefaultTarget{Dir: "/client/dir"},
		Headers:       map[string]string{HeaderRequestID: "client-default-req"},
	})
	require.NoError(t, err)
	defer cli.Close()

	// 1. Default client headers apply when context has no override.
	_, err = cli.Ping(t.Context())
	require.NoError(t, err)

	// 2. Per-request WithDefaultTarget strips client-wide X-OMF-Default-Dir and sets X-OMF-Default-FFmpeg only.
	ctxOverride := WithRequestID(WithDefaultTarget(t.Context(), DefaultTarget{FFmpeg: "/override/ffmpeg"}), "req-override-42")
	_, err = cli.Ping(ctxOverride)
	require.NoError(t, err)

	// 3. Per-request zero WithDefaultTarget suppresses client-wide default target completely.
	ctxClear := WithDefaultTarget(t.Context(), DefaultTarget{})
	_, err = cli.Ping(ctxClear)
	require.NoError(t, err)

	// 4. StreamRawNDJSON also honors WithDefaultTarget and WithRequestID without 2-header conflicts.
	ctxStream := WithRequestID(WithDefaultTarget(t.Context(), DefaultTarget{InstallationID: "inst-stream"}), "req-stream-99")
	frames := 0
	for _, serr := range cli.StreamRawNDJSON(ctxStream, SpecExecStream.Procedure, ExecParams{Args: []string{"version"}}) {
		require.NoError(t, serr)
		frames++
	}
	require.Equal(t, 1, frames)

	// 5. Per-call connect.NewClientContext X-OMF-Default-* suppresses client-wide DefaultTarget (no 2-header conflict).
	callCtx, callInfo := connect.NewClientContext(t.Context())
	callInfo.RequestHeader().Set(HeaderDefaultFFmpeg, "/callinfo/ffmpeg")
	_, err = cli.Ping(callCtx)
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, seenHeaders, 5, "invalid context overrides must not hit the server")

	// Request 1: client-wide defaults
	require.Equal(t, "/client/dir", seenHeaders[0].Get(HeaderDefaultDir))
	require.Empty(t, seenHeaders[0].Get(HeaderDefaultFFmpeg))
	require.Equal(t, "client-default-req", seenHeaders[0].Get(HeaderRequestID))

	// Request 2: overridden FFmpeg + Request-ID; client-wide Dir stripped
	require.Empty(t, seenHeaders[1].Get(HeaderDefaultDir))
	require.Equal(t, "/override/ffmpeg", seenHeaders[1].Get(HeaderDefaultFFmpeg))
	require.Empty(t, seenHeaders[1].Get(HeaderDefaultInstallationID))
	require.Equal(t, "req-override-42", seenHeaders[1].Get(HeaderRequestID))

	// Request 3: suppressed default target
	require.Empty(t, seenHeaders[2].Get(HeaderDefaultDir))
	require.Empty(t, seenHeaders[2].Get(HeaderDefaultFFmpeg))
	require.Empty(t, seenHeaders[2].Get(HeaderDefaultInstallationID))

	// Request 4: StreamRawNDJSON override
	require.Empty(t, seenHeaders[3].Get(HeaderDefaultDir))
	require.Equal(t, "inst-stream", seenHeaders[3].Get(HeaderDefaultInstallationID))
	require.Equal(t, "req-stream-99", seenHeaders[3].Get(HeaderRequestID))

	// Request 5: connect.NewClientContext override suppresses client-wide Dir
	require.Empty(t, seenHeaders[4].Get(HeaderDefaultDir))
	require.Equal(t, "/callinfo/ffmpeg", seenHeaders[4].Get(HeaderDefaultFFmpeg))
}
