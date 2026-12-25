package rpcclient_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

func TestParseEndpointAndCodecs(t *testing.T) {
	ep, err := rpcclient.ParseEndpoint("http://127.0.0.1:9455", "")
	require.NoError(t, err)
	require.Equal(t, rpcclient.TransportHTTP, ep.Kind)
	require.True(t, ep.IsLoopback)
	require.Equal(t, "http://127.0.0.1:9455", ep.BaseURL)

	httpsEP, err := rpcclient.ParseEndpoint("https://127.0.0.1:9455", "")
	require.NoError(t, err)
	require.Equal(t, rpcclient.TransportHTTPS, httpsEP.Kind)
	require.True(t, httpsEP.IsLoopback)
	require.Equal(t, "https://127.0.0.1:9455", httpsEP.BaseURL)
	require.Empty(t, httpsEP.ForceProtocol)

	for _, tc := range []struct {
		raw            string
		wantKind       rpcclient.TransportKind
		wantBase       string
		wantForce      string
		wantCanonical  string
		wantDeprecated string
		wantLoopbk     bool
	}{
		{"h3://127.0.0.1:8443", rpcclient.TransportHTTPS, "https://127.0.0.1:8443", "h3", "quic://127.0.0.1:8443", "h3://", true},
		{"h2://127.0.0.1:8443", rpcclient.TransportHTTPS, "https://127.0.0.1:8443", "", "https://127.0.0.1:8443", "h2://", true},
		{"quic://127.0.0.1:8443", rpcclient.TransportHTTPS, "https://127.0.0.1:8443", "h3", "quic://127.0.0.1:8443", "", true},
		{"h2c://127.0.0.1:9998", rpcclient.TransportHTTP, "http://127.0.0.1:9998", "h2c", "http://127.0.0.1:9998", "h2c://", true},
		{"quic://192.168.1.20:8443", rpcclient.TransportHTTPS, "https://192.168.1.20:8443", "h3", "quic://192.168.1.20:8443", "", false},
	} {
		parsed, perr := rpcclient.ParseEndpoint(tc.raw, "")
		require.NoError(t, perr, tc.raw)
		require.Equal(t, tc.wantKind, parsed.Kind, tc.raw)
		require.Equal(t, tc.wantBase, parsed.BaseURL, tc.raw)
		require.Equal(t, tc.wantBase, parsed.HTTPURL(), tc.raw)
		require.Equal(t, tc.wantForce, parsed.ForceProtocol, tc.raw)
		require.Equal(t, tc.wantCanonical, parsed.CanonicalEndpoint(), tc.raw)
		require.Equal(t, tc.wantDeprecated, parsed.DeprecatedPrefix, tc.raw)
		if tc.wantDeprecated != "" {
			require.Contains(t, parsed.DeprecationNotice(), "OMF-W1010", tc.raw)
		} else {
			require.Empty(t, parsed.DeprecationNotice(), tc.raw)
		}
		require.Equal(t, tc.raw, parsed.Raw, tc.raw)
		require.Equal(t, tc.wantLoopbk, parsed.IsLoopback, tc.raw)
	}

	local := rpcclient.DefaultLocalEndpoint(t.TempDir())
	require.True(t, local.IsLoopback)
	require.NotEmpty(t, local.Address)

	// Verify pure-Go JSON, CBOR, and NDJSON Connect-RPC v2 codecs round-trip cleanly.
	sample := rpcclient.ExecResult{
		ExitCode:   0,
		Format:     "json",
		Payload:    rpcclient.RawPayload(`{"ok":true,"schema":"omf.version/v2"}`),
		DurationMS: 7,
	}
	codecs := rpcclient.ConnectCodecs()
	require.Len(t, codecs, 3)
	for _, codec := range codecs {
		var buf bytes.Buffer
		require.NoError(t, codec.MarshalWrite(t.Context(), &buf, &sample), codec.Name())
		if codec.Name() == rpcclient.CodecNDJSON {
			require.True(t, bytes.HasSuffix(buf.Bytes(), []byte("\n")), "ndjson codec must terminate with newline")
		}
		var decoded rpcclient.ExecResult
		require.NoError(t, codec.UnmarshalRead(t.Context(), &buf, &decoded), codec.Name())
		require.Equal(t, sample.ExitCode, decoded.ExitCode, codec.Name())
		require.Equal(t, sample.DurationMS, decoded.DurationMS, codec.Name())
		require.JSONEq(t, string(sample.Payload), string(decoded.Payload), codec.Name())
	}

	spec, ok := rpcclient.ResolveSpec("omf.ping")
	require.True(t, ok)
	require.Equal(t, rpcclient.SpecPing.Procedure, spec.Procedure)
}

func TestClientRetryRecoversTransientTransportError(t *testing.T) {
	var attempts atomic.Int32
	connectSrv := connect.NewServer()
	connectSrv.Register(connect.Method{
		Spec: rpcclient.SpecPing,
		Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
			var req rpcclient.PingRequest
			if err := stream.Receive(&req); err != nil {
				return err
			}
			return stream.Send(&rpcclient.PingResult{
				OK:       true,
				Status:   "ready",
				Protocol: rpcclient.ProtocolVersion,
			})
		},
	})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, connectSrv, connecthttp.WithCodecs(rpcclient.ConnectCodecs()...))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
		}
		mux.ServeHTTP(w, r)
	}))
	defer srv.Close()

	ep, err := rpcclient.ParseEndpoint(srv.URL, "")
	require.NoError(t, err)
	client, err := rpcclient.New(rpcclient.Config{
		Endpoint:   ep,
		Timeout:    5 * time.Second,
		MaxRetries: 2,
		RetryDelay: 10 * time.Millisecond,
	})
	require.NoError(t, err)
	defer client.Close()

	res, err := client.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, res.OK)
	require.GreaterOrEqual(t, attempts.Load(), int32(2))
}

func TestClientStreamFramesIteratorEarlyBreak(t *testing.T) {
	connectSrv := connect.NewServer()
	connectSrv.Register(connect.Method{
		Spec: rpcclient.SpecExecStream,
		Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
			var req rpcclient.ExecParams
			if err := stream.Receive(&req); err != nil {
				return err
			}
			for _, raw := range []string{
				`{"type":"meta","seq":1}`,
				`{"type":"item","seq":2}`,
				`{"type":"item","seq":3}`,
				`{"type":"end","seq":4}`,
			} {
				if err := stream.Send(&rpcclient.StreamFrameMessage{Frame: rpcclient.RawPayload(raw)}); err != nil {
					return err
				}
			}
			return nil
		},
	})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, connectSrv, connecthttp.WithCodecs(rpcclient.ConnectCodecs()...))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ep, err := rpcclient.ParseEndpoint(srv.URL, "")
	require.NoError(t, err)
	for _, codecName := range []string{rpcclient.CodecJSON, rpcclient.CodecCBOR, rpcclient.CodecNDJSON} {
		client, err := rpcclient.New(rpcclient.Config{
			Endpoint: ep,
			Codec:    codecName,
			Timeout:  5 * time.Second,
		})
		require.NoError(t, err)

		var collected [][]byte
		for frame, ferr := range client.StreamFrames(context.Background(), rpcclient.ExecParams{Args: []string{"version"}}) {
			require.NoError(t, ferr, codecName)
			collected = append(collected, frame)
			if len(collected) == 2 {
				break
			}
		}
		client.Close()
		require.Len(t, collected, 2, codecName)
	}
}

func TestTransportOptionConflictsAndUnsupportedCodec(t *testing.T) {
	epH3, err := rpcclient.ParseEndpoint("h3://127.0.0.1:8443", "")
	require.NoError(t, err)
	_, err = rpcclient.New(rpcclient.Config{Endpoint: epH3, DisableHTTP3: true})
	require.Error(t, err)

	epHTTPS, err := rpcclient.ParseEndpoint("https://127.0.0.1:8443", "")
	require.NoError(t, err)
	_, err = rpcclient.New(rpcclient.Config{Endpoint: epHTTPS, DisableHTTP3: true, DisableHTTP2: true, DisableHTTP1: true})
	require.Error(t, err)

	epH2C, err := rpcclient.ParseEndpoint("h2c://127.0.0.1:9998", "")
	require.NoError(t, err)
	_, err = rpcclient.New(rpcclient.Config{Endpoint: epH2C, DisableHTTP2: true})
	require.Error(t, err)

	epHTTP, err := rpcclient.ParseEndpoint("http://127.0.0.1:9998", "")
	require.NoError(t, err)
	_, err = rpcclient.New(rpcclient.Config{Endpoint: epHTTP, DisableHTTP2: true, DisableHTTP1: true})
	require.Error(t, err)

	localEP := rpcclient.DefaultLocalEndpoint(t.TempDir())
	_, err = rpcclient.New(rpcclient.Config{Endpoint: localEP, DisableHTTP2: true, DisableHTTP1: true})
	require.Error(t, err)

	_, err = rpcclient.New(rpcclient.Config{Endpoint: epHTTP, Codec: "msgpack"})
	require.Error(t, err)
}

func TestDecodeHelpersAndAll17Specs(t *testing.T) {
	catalog := rpcclient.MethodCatalog()
	require.Len(t, catalog, 17)
	for _, m := range catalog {
		s1, ok1 := rpcclient.ResolveSpec(m.Procedure)
		require.True(t, ok1, m.Procedure)
		require.Equal(t, m.Procedure, s1.Procedure)
		s2, ok2 := rpcclient.ResolveSpec(m.Name)
		require.True(t, ok2, m.Name)
		require.Equal(t, m.Procedure, s2.Procedure)
	}

	okRes := &rpcclient.ExecResult{
		ExitCode: 0,
		Format:   "json",
		Payload:  rpcclient.RawPayload(`{"schema":"omf.version/v2","ok":true,"command":"version","data":{"name":"OneMoreFFmpeg","version":"1.4.2"}}`),
	}
	got, err := rpcclient.DecodeData[map[string]string](okRes)
	require.NoError(t, err)
	require.Equal(t, "1.4.2", got["version"])

	errRes := &rpcclient.ExecResult{
		ExitCode: 2,
		Format:   "json",
		Payload:  rpcclient.RawPayload(`{"schema":"omf.error/v2","ok":false,"command":"validate","error":{"code":"OMF-E7001","message":"bad input","cause":"missing dir"}}`),
	}
	_, err = rpcclient.DecodeData[map[string]any](errRes)
	require.Error(t, err)
	var ep *rpcclient.ErrorPayload
	require.ErrorAs(t, err, &ep)
	require.Equal(t, "OMF-E7001", ep.Code)
	require.Contains(t, ep.Error(), "missing dir")

	frame, err := rpcclient.DecodeStreamFrame([]byte(`{"type":"meta","seq":1,"schema":"omf.version/v2","command":"version"}`))
	require.NoError(t, err)
	require.Equal(t, "meta", frame.Type)
	require.Equal(t, uint64(1), frame.Seq)
}
