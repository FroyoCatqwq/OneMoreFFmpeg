package rpcclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestClientValidationErrorsDoNotRetryAndReturnInvalidArgument(t *testing.T) {
	t.Parallel()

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
	ts := httptest.NewServer(mux)
	defer ts.Close()

	var rtCalls atomic.Int32
	countingHTTP := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rtCalls.Add(1)
			return ts.Client().Transport.RoundTrip(r)
		}),
	}
	ep, err := ParseEndpoint(ts.URL, "")
	require.NoError(t, err)

	cli, err := New(Config{
		Endpoint:      ep,
		HTTPClient:    countingHTTP,
		DefaultTarget: DefaultTarget{Dir: "/client/dir"},
		MaxRetries:    3,
		RetryDelay:    time.Millisecond,
	})
	require.NoError(t, err)
	defer cli.Close()

	_, err = cli.Ping(WithDefaultTarget(t.Context(), DefaultTarget{FFmpeg: "bad\r\n"}))
	require.Error(t, err)
	var wireErr *WireError
	require.ErrorAs(t, err, &wireErr)
	require.Equal(t, connect.CodeInvalidArgument, wireErr.Code)

	_, err = cli.Ping(WithRequestID(t.Context(), "bad\x00id"))
	require.Error(t, err)
	require.ErrorAs(t, err, &wireErr)
	require.Equal(t, connect.CodeInvalidArgument, wireErr.Code)

	require.Equal(t, int32(0), rtCalls.Load(), "invalid client-side context overrides must not hit network or retry")
}

func TestCustomConnectTransportPropagatesDefaultTargetAndContextHeaders(t *testing.T) {
	t.Parallel()

	var (
		mu       sync.Mutex
		seenHdrs []map[string]string
	)
	record := func(ctx context.Context) {
		info, _ := connect.CallInfoForServerContext(ctx)
		m := map[string]string{}
		if info != nil && info.RequestHeader() != nil {
			for k, vals := range info.RequestHeader().All() {
				if len(vals) > 0 {
					m[k] = vals[0]
				}
			}
		}
		mu.Lock()
		seenHdrs = append(seenHdrs, m)
		mu.Unlock()
	}

	srv := connect.NewServer()
	srv.Register(
		connect.Method{
			Spec: SpecPing,
			Handler: func(ctx context.Context, _ connect.Spec, stream connect.ServerStream) error {
				record(ctx)
				if info, ok := connect.CallInfoForServerContext(ctx); ok && info != nil {
					info.ResponseHeader().Set("X-Server-Echo", "pong-ok")
				}
				var req PingRequest
				if err := stream.Receive(&req); err != nil {
					return err
				}
				return stream.Send(&PingResult{OK: true})
			},
		},
		connect.Method{
			Spec: SpecPreflightStream,
			Handler: func(ctx context.Context, _ connect.Spec, stream connect.ServerStream) error {
				record(ctx)
				var req PreflightParams
				if err := stream.Receive(&req); err != nil {
					return err
				}
				return stream.Send(&StreamFrameMessage{Frame: RawPayload(`{"type":"done","seq":1}`)})
			},
		},
	)

	inproc := connectinprocess.New(srv, connectinprocess.WithCopyFunc(JSONCopy))
	ep, err := ParseEndpoint("http://127.0.0.1:0", "")
	require.NoError(t, err)

	cli, err := New(Config{
		Endpoint:         ep,
		ConnectTransport: inproc,
		AuthToken:        "tok-inproc",
		DefaultTarget:    DefaultTarget{Dir: "/inproc/default"},
		MaxRetries:       2,
		RetryDelay:       time.Millisecond,
	})
	require.NoError(t, err)

	// 1. DefaultTarget + AuthToken propagated on unary.
	_, err = cli.Ping(t.Context())
	require.NoError(t, err)

	// 2. Per-request WithDefaultTarget + WithRequestID override client default on server-stream.
	sCtx := WithRequestID(WithDefaultTarget(t.Context(), DefaultTarget{FFmpeg: "/inproc/stream/ff"}), "req-inproc-7")
	frames := 0
	for _, serr := range cli.PreflightStream(sCtx, PreflightParams{}) {
		require.NoError(t, serr)
		frames++
	}
	require.Equal(t, 1, frames)

	// 3. Reusing caller-owned connect.NewClientContext must NEVER leak one-shot
	// WithDefaultTarget / WithRequestID / AuthToken mutations or erase caller headers.
	reusedCtx, reusedInfo := connect.NewClientContext(t.Context())
	_, err = cli.Ping(WithRequestID(WithDefaultTarget(reusedCtx, DefaultTarget{FFmpeg: "/oneshot/ff"}), "req-oneshot"))
	require.NoError(t, err)
	require.Equal(t, "pong-ok", reusedInfo.ResponseHeader().Get("X-Server-Echo"), "response headers must sync back to caller CallInfo")
	require.Empty(t, reusedInfo.RequestHeader().Get(HeaderDefaultFFmpeg), "one-shot WithDefaultTarget must not mutate caller CallInfo")
	require.Empty(t, reusedInfo.RequestHeader().Get(HeaderRequestID), "one-shot WithRequestID must not mutate caller CallInfo")
	require.Empty(t, reusedInfo.RequestHeader().Get("Authorization"), "client AuthToken must not mutate caller CallInfo")

	// Subsequent plain call on reusedCtx must revert to client-wide DefaultTarget (/inproc/default).
	_, err = cli.Ping(reusedCtx)
	require.NoError(t, err)

	// Reusing reusedCtx on a second client with different AuthToken must send tok-b, never leaked tok-inproc.
	cliB, err := New(Config{
		Endpoint:         ep,
		ConnectTransport: inproc,
		AuthToken:        "tok-b",
		DefaultTarget:    DefaultTarget{Dir: "/inproc/b"},
	})
	require.NoError(t, err)
	_, err = cliB.Ping(reusedCtx)
	require.NoError(t, err)

	// Caller-set HeaderDefaultDir on CallInfo suppressed once via zero WithDefaultTarget must survive for the next call.
	callerDirCtx, callerDirInfo := connect.NewClientContext(t.Context())
	callerDirInfo.RequestHeader().Set(HeaderDefaultDir, "/caller/dir")
	_, err = cli.Ping(WithDefaultTarget(callerDirCtx, DefaultTarget{}))
	require.NoError(t, err)
	require.Equal(t, "/caller/dir", callerDirInfo.RequestHeader().Get(HeaderDefaultDir), "zero WithDefaultTarget must not delete caller header")
	_, err = cli.Ping(callerDirCtx)
	require.NoError(t, err)

	// 4. Invalid WithDefaultTarget fails with CodeInvalidArgument without hitting server.
	_, err = cli.Ping(WithDefaultTarget(t.Context(), DefaultTarget{Dir: "/bad\x00"}))
	require.Error(t, err)
	var wireErr *WireError
	require.ErrorAs(t, err, &wireErr)
	require.Equal(t, connect.CodeInvalidArgument, wireErr.Code)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, seenHdrs, 7)
	require.Equal(t, "Bearer tok-inproc", seenHdrs[0][http.CanonicalHeaderKey("Authorization")])
	require.Equal(t, "/inproc/default", seenHdrs[0][http.CanonicalHeaderKey(HeaderDefaultDir)])
	require.Empty(t, seenHdrs[1][http.CanonicalHeaderKey(HeaderDefaultDir)])
	require.Equal(t, "/inproc/stream/ff", seenHdrs[1][http.CanonicalHeaderKey(HeaderDefaultFFmpeg)])
	require.Equal(t, "req-inproc-7", seenHdrs[1][http.CanonicalHeaderKey(HeaderRequestID)])
	// [2]: one-shot override on reusedCtx
	require.Equal(t, "/oneshot/ff", seenHdrs[2][http.CanonicalHeaderKey(HeaderDefaultFFmpeg)])
	require.Equal(t, "req-oneshot", seenHdrs[2][http.CanonicalHeaderKey(HeaderRequestID)])
	// [3]: plain call on reusedCtx reverts cleanly to client default without stale override
	require.Equal(t, "/inproc/default", seenHdrs[3][http.CanonicalHeaderKey(HeaderDefaultDir)])
	require.Empty(t, seenHdrs[3][http.CanonicalHeaderKey(HeaderDefaultFFmpeg)])
	require.Empty(t, seenHdrs[3][http.CanonicalHeaderKey(HeaderRequestID)])
	// [4]: reusedCtx on cliB uses tok-b and /inproc/b (zero cross-client bleed)
	require.Equal(t, "Bearer tok-b", seenHdrs[4][http.CanonicalHeaderKey("Authorization")])
	require.Equal(t, "/inproc/b", seenHdrs[4][http.CanonicalHeaderKey(HeaderDefaultDir)])
	// [5]: zero WithDefaultTarget suppresses callerDirCtx for that single call
	require.Empty(t, seenHdrs[5][http.CanonicalHeaderKey(HeaderDefaultDir)])
	// [6]: subsequent plain call on callerDirCtx still sends /caller/dir
	require.Equal(t, "/caller/dir", seenHdrs[6][http.CanonicalHeaderKey(HeaderDefaultDir)])
}
