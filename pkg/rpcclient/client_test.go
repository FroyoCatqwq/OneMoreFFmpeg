package rpcclient_test

import (
	"bytes"
	"context"
	"encoding/json"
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

	local := rpcclient.DefaultLocalEndpoint(t.TempDir())
	require.True(t, local.IsLoopback)
	require.NotEmpty(t, local.Address)

	// Verify both pure-Go JSON and CBOR Connect-RPC v2 codecs round-trip cleanly.
	sample := rpcclient.ExecResult{
		ExitCode:   0,
		Format:     "json",
		Payload:    json.RawMessage(`{"ok":true,"schema":"omf.version/v2"}`),
		DurationMS: 7,
	}
	for _, codec := range rpcclient.ConnectCodecs() {
		var buf bytes.Buffer
		require.NoError(t, codec.MarshalWrite(t.Context(), &buf, &sample), codec.Name())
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
				if err := stream.Send(&rpcclient.StreamFrameMessage{Frame: json.RawMessage(raw)}); err != nil {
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
	for _, codecName := range []string{rpcclient.CodecJSON, rpcclient.CodecCBOR} {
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
