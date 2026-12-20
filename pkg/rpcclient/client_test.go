package rpcclient_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/stretchr/testify/require"
)

func TestParseEndpointAndDefaults(t *testing.T) {
	ep, err := rpcclient.ParseEndpoint("http://127.0.0.1:9455", "")
	require.NoError(t, err)
	require.Equal(t, rpcclient.TransportHTTP, ep.Kind)
	require.True(t, ep.IsLoopback)
	require.Equal(t, "http://127.0.0.1:9455", ep.BaseURL)

	_, err = rpcclient.ParseEndpoint("https://127.0.0.1:9455", "")
	require.ErrorIs(t, err, rpcclient.ErrUnsupportedHTTPS)

	local := rpcclient.DefaultLocalEndpoint(t.TempDir())
	require.True(t, local.IsLoopback)
	require.NotEmpty(t, local.Address)
}

func TestClientRetryRecoversTransientTransportError(t *testing.T) {
	var attempts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := attempts.Add(1)
		if n == 1 {
			// Force an abrupt EOF on first attempt to simulate transient socket drop.
			hj, ok := w.(http.Hijacker)
			if ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
		}
		payload, _ := json.Marshal(rpcclient.PingResult{OK: true, Status: "ready", Protocol: rpcclient.ProtocolVersion})
		id, _ := jsonrpc.MakeID(float64(n))
		wire, _ := jsonrpc.EncodeMessage(&jsonrpc.Response{ID: id, Result: payload})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(wire)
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
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/stream", r.URL.Path)
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = w.Write([]byte("{\"type\":\"meta\"}\n{\"type\":\"item\",\"seq\":1}\n{\"type\":\"item\",\"seq\":2}\n{\"type\":\"end\"}\n"))
	}))
	defer srv.Close()

	ep, err := rpcclient.ParseEndpoint(srv.URL, "")
	require.NoError(t, err)
	client, err := rpcclient.New(rpcclient.Config{Endpoint: ep, Timeout: 5 * time.Second})
	require.NoError(t, err)
	defer client.Close()

	var collected [][]byte
	for frame, err := range client.StreamFrames(context.Background(), rpcclient.ExecParams{Args: []string{"version"}}) {
		require.NoError(t, err)
		collected = append(collected, frame)
		if len(collected) == 2 {
			break
		}
	}
	require.Len(t, collected, 2)
}
