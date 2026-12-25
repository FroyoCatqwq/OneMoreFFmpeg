package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	appmcp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/mcp"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type headerInjectRoundTripper struct {
	base    http.RoundTripper
	headers map[string]string
	host    string
}

func (rt *headerInjectRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for k, v := range rt.headers {
		clone.Header.Set(k, v)
	}
	if rt.host != "" {
		clone.Host = rt.host
	}
	return rt.base.RoundTrip(clone)
}

func newTestStreamableServer(t *testing.T, eng engine.Service, cfg appmcp.StreamableHTTPConfig) *httptest.Server {
	t.Helper()
	srv, err := appmcp.NewServer(appmcp.Config{
		Engine:  eng,
		Version: eng.BuildInfo(),
	})
	require.NoError(t, err)
	h, err := srv.StreamableHTTPHandler(cfg)
	require.NoError(t, err)
	mux := http.NewServeMux()
	mux.Handle(appmcp.DefaultMCPPath, h)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts
}

func TestStreamableHTTPStatefulRoundTrip(t *testing.T) {
	stub := enginetest.NewStub()
	ts := newTestStreamableServer(t, stub, appmcp.StreamableHTTPConfig{})

	client := sdkmcp.NewClient(&sdkmcp.Implementation{
		Name:    "streamable-http-test",
		Version: "1.0.0",
	}, nil)
	session, err := client.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   ts.URL + appmcp.DefaultMCPPath,
		HTTPClient: ts.Client(),
	}, nil)
	require.NoError(t, err)
	defer func() { _ = session.Close() }()

	assert.NotEmpty(t, session.ID(), "stateful mode should assign Mcp-Session-Id")

	tools, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 12)

	resources, err := session.ListResources(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, resources.Resources, 3)

	readRes, err := session.ReadResource(t.Context(), &sdkmcp.ReadResourceParams{
		URI: "omf://server/info",
	})
	require.NoError(t, err)
	require.Len(t, readRes.Contents, 1)
	assert.Contains(t, readRes.Contents[0].Text, "OneMoreFFmpeg")

	callRes, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_version",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	assert.False(t, callRes.IsError)
	env := decodeToolEnvelope(t, callRes)
	assert.Equal(t, "omf.version/v2", env["schema"])
	assert.Equal(t, true, env["ok"])
}

func TestStreamableHTTPStatelessAndJSONResponse(t *testing.T) {
	stub := enginetest.NewStub()
	ts := newTestStreamableServer(t, stub, appmcp.StreamableHTTPConfig{
		Stateless:    true,
		JSONResponse: true,
	})

	// In stateless mode, GET /mcp must return 405 Method Not Allowed.
	getResp, err := ts.Client().Get(ts.URL + appmcp.DefaultMCPPath)
	require.NoError(t, err)
	_ = getResp.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, getResp.StatusCode)

	// Direct initialize POST should return application/json and proxy anti-buffering headers.
	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1.0"}}}`
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+appmcp.DefaultMCPPath, strings.NewReader(initBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := ts.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Type"), "application/json")
	assert.Equal(t, "no", resp.Header.Get("X-Accel-Buffering"))
	assert.Empty(t, resp.Header.Get("Mcp-Session-Id"))

	// Official client also succeeds in stateless + JSONResponse mode.
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "stateless-client", Version: "1.0.0"}, nil)
	session, err := client.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:             ts.URL + appmcp.DefaultMCPPath,
		HTTPClient:           ts.Client(),
		DisableStandaloneSSE: true,
	}, nil)
	require.NoError(t, err)
	defer func() { _ = session.Close() }()

	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_detect",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	assert.False(t, res.IsError)
}

func TestStreamableHTTPBearerAuth(t *testing.T) {
	stub := enginetest.NewStub()
	ts := newTestStreamableServer(t, stub, appmcp.StreamableHTTPConfig{
		AuthToken: "mcp-secret-token-2026",
	})

	initBody := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"auth-test","version":"1.0"}}}`)

	// Missing Authorization header -> 401 with WWW-Authenticate: Bearer.
	reqNoAuth, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+appmcp.DefaultMCPPath, bytes.NewReader(initBody))
	require.NoError(t, err)
	reqNoAuth.Header.Set("Content-Type", "application/json")
	reqNoAuth.Header.Set("Accept", "application/json, text/event-stream")
	respNoAuth, err := ts.Client().Do(reqNoAuth)
	require.NoError(t, err)
	_ = respNoAuth.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, respNoAuth.StatusCode)
	assert.Contains(t, respNoAuth.Header.Get("WWW-Authenticate"), "Bearer")

	// Wrong token -> 401.
	reqBad, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+appmcp.DefaultMCPPath, bytes.NewReader(initBody))
	require.NoError(t, err)
	reqBad.Header.Set("Content-Type", "application/json")
	reqBad.Header.Set("Accept", "application/json, text/event-stream")
	reqBad.Header.Set("Authorization", "Bearer wrong-token")
	respBad, err := ts.Client().Do(reqBad)
	require.NoError(t, err)
	_ = respBad.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, respBad.StatusCode)

	// Valid Bearer token -> full SDK session succeeds.
	authClient := &http.Client{
		Transport: &headerInjectRoundTripper{
			base:    ts.Client().Transport,
			headers: map[string]string{"Authorization": "Bearer mcp-secret-token-2026"},
		},
	}
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "auth-ok", Version: "1.0.0"}, nil)
	session, err := client.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   ts.URL + appmcp.DefaultMCPPath,
		HTTPClient: authClient,
	}, nil)
	require.NoError(t, err)
	defer func() { _ = session.Close() }()

	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: "ffmpeg_version", Arguments: map[string]any{}})
	require.NoError(t, err)
	assert.False(t, res.IsError)
}

func TestStreamableHTTPHostAllowlistAndCrossOriginProtection(t *testing.T) {
	stub := enginetest.NewStub()
	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"proxy-test","version":"1.0"}}}`

	t.Run("default blocks non-localhost Host from ngrok", func(t *testing.T) {
		ts := newTestStreamableServer(t, stub, appmcp.StreamableHTTPConfig{})
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+appmcp.DefaultMCPPath, strings.NewReader(initBody))
		require.NoError(t, err)
		req.Host = "demo123.ngrok-free.app"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := ts.Client().Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		assert.Equal(t, http.StatusForbidden, resp.StatusCode)
	})

	t.Run("allowed-hosts permits ngrok/frp host and blocks evil host & cross-origin CSRF", func(t *testing.T) {
		ts := newTestStreamableServer(t, stub, appmcp.StreamableHTTPConfig{
			AllowedHosts:   []string{"*.ngrok-free.app", "mcp.example.com"},
			TrustedOrigins: []string{"http://localhost:6274"},
			JSONResponse:   true,
			Stateless:      true,
		})

		send := func(host, origin, secFetchSite string) int {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+appmcp.DefaultMCPPath, strings.NewReader(initBody))
			require.NoError(t, err)
			if host != "" {
				req.Host = host
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			if origin != "" {
				req.Header.Set("Origin", origin)
			}
			if secFetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", secFetchSite)
			}
			resp, err := ts.Client().Do(req)
			require.NoError(t, err)
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			return resp.StatusCode
		}

		assert.Equal(t, http.StatusOK, send("demo123.ngrok-free.app", "", ""))
		assert.Equal(t, http.StatusOK, send("sub.demo123.ngrok-free.app:443", "", ""))
		assert.Equal(t, http.StatusOK, send("mcp.example.com:8443", "", ""))
		assert.Equal(t, http.StatusOK, send("localhost:8080", "", ""))
		assert.Equal(t, http.StatusForbidden, send("ngrok-free.app", "", ""), "bare domain must not match *.ngrok-free.app")
		assert.Equal(t, http.StatusForbidden, send("evil.attacker.test", "", ""))

		// Browser cross-origin request blocked by Go 1.27 http.CrossOriginProtection.
		assert.Equal(t, http.StatusForbidden, send("demo123.ngrok-free.app", "https://evil.example", "cross-site"))
		// Trusted browser origin (e.g. MCP Inspector) allowed.
		assert.Equal(t, http.StatusOK, send("demo123.ngrok-free.app", "http://localhost:6274", "cross-site"))
	})
}

func TestStreamableHTTPPostConcurrencyLimit(t *testing.T) {
	stub := enginetest.NewStub()
	release := make(chan struct{})
	var inFlight atomic.Int32
	var maxSeen atomic.Int32

	stub.OnDoctor = func(ctx context.Context, _ engine.DoctorRequest) (model.DoctorData, error) {
		cur := inFlight.Add(1)
		for {
			prev := maxSeen.Load()
			if cur <= prev || maxSeen.CompareAndSwap(prev, cur) {
				break
			}
		}
		defer inFlight.Add(-1)
		select {
		case <-release:
			return model.DoctorData{Schema: model.DoctorSchema, Healthy: true}, nil
		case <-ctx.Done():
			return model.DoctorData{}, ctx.Err()
		}
	}

	ts := newTestStreamableServer(t, stub, appmcp.StreamableHTTPConfig{
		Stateless:     true,
		JSONResponse:  true,
		MaxConcurrent: 2,
	})

	callDoctor := func(ctx context.Context) int {
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ffmpeg_doctor","arguments":{}}}`
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+appmcp.DefaultMCPPath, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		resp, err := ts.Client().Do(req)
		if err != nil {
			return 0
		}
		defer func() { _ = resp.Body.Close() }()
		var parsed map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&parsed)
		return resp.StatusCode
	}

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			assert.Equal(t, http.StatusOK, callDoctor(t.Context()))
		})
	}
	require.Eventually(t, func() bool { return inFlight.Load() == 2 }, 3*time.Second, 10*time.Millisecond)

	// Third POST blocks on semaphore and returns gracefully if its context expires.
	shortCtx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
	defer cancel()
	_ = callDoctor(shortCtx)
	assert.LessOrEqual(t, maxSeen.Load(), int32(2))

	close(release)
	wg.Wait()
}

func TestMatchAllowedHostAndParseCommaList(t *testing.T) {
	assert.Equal(t, []string{"*.ngrok-free.app", "mcp.example.com"},
		appmcp.ParseCommaList(" *.ngrok-free.app , , mcp.example.com "))
	assert.Nil(t, appmcp.ParseCommaList("   "))

	patterns := []string{"*.ngrok-free.app", "mcp.example.com"}
	assert.True(t, appmcp.MatchAllowedHost("127.0.0.1:8080", patterns))
	assert.True(t, appmcp.MatchAllowedHost("[::1]:8080", patterns))
	assert.True(t, appmcp.MatchAllowedHost("LOCALHOST.", patterns))
	assert.True(t, appmcp.MatchAllowedHost("Foo.Ngrok-Free.App:443", patterns))
	assert.True(t, appmcp.MatchAllowedHost("mcp.example.com", patterns))
	assert.False(t, appmcp.MatchAllowedHost("ngrok-free.app", patterns))
	assert.False(t, appmcp.MatchAllowedHost("evil.com", patterns))
	assert.False(t, appmcp.MatchAllowedHost("", patterns))
	assert.True(t, appmcp.MatchAllowedHost("any.tunnel.dev", []string{"*"}))
}
