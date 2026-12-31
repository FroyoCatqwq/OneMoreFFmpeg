package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	appmcp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/mcp"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

type multiHeaderRT struct {
	base    http.RoundTripper
	headers http.Header
	host    string
}

func (rt *multiHeaderRT) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for k, vals := range rt.headers {
		clone.Header.Del(k)
		for _, v := range vals {
			clone.Header.Add(k, v)
		}
	}
	if rt.host != "" {
		clone.Host = rt.host
	}
	return rt.base.RoundTrip(clone)
}

func newConfiguredStreamableServer(
	t *testing.T,
	eng engine.Service,
	defaultTarget engine.DefaultTarget,
	cfg appmcp.StreamableHTTPConfig,
) *httptest.Server {
	t.Helper()
	srv, err := appmcp.NewServer(appmcp.Config{
		Engine:        eng,
		Version:       eng.BuildInfo(),
		DefaultTarget: defaultTarget,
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

func callProfileOverHTTP(t *testing.T, url string, client *http.Client, args map[string]any) *sdkmcp.CallToolResult {
	t.Helper()
	c := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "hdr-test", Version: "1.0"}, nil)
	sess, err := c.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   url + appmcp.DefaultMCPPath,
		HTTPClient: client,
	}, nil)
	require.NoError(t, err)
	defer func() { _ = sess.Close() }()

	res, err := sess.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_capabilities_profile",
		Arguments: args,
	})
	require.NoError(t, err)
	return res
}

func TestStreamableHTTPHeaderDefaultTargetPrecedenceValidationAndIsolation(t *testing.T) {
	baseStub := enginetest.NewStub()
	stub := enginetest.NewStub()
	var mu sync.Mutex
	var lastSpec engine.TargetSpec
	stub.OnCapabilitiesProfile = func(ctx context.Context, req engine.CapabilitiesRequest) (model.CapabilityProfileData, error) {
		mu.Lock()
		lastSpec = req.Target
		mu.Unlock()
		data, err := baseStub.CapabilitiesProfile(ctx, req)
		if err == nil {
			// Echo the resolved target into InstallationID so concurrent callers can verify zero cross-talk.
			if req.Target.Dir != "" {
				data.InstallationID = "dir:" + req.Target.Dir
			} else if req.Target.FFmpegPath != "" {
				data.InstallationID = "ffmpeg:" + req.Target.FFmpegPath
			} else if req.Target.InstallationID != "" {
				data.InstallationID = "id:" + req.Target.InstallationID
			}
		}
		return data, err
	}

	ts := newConfiguredStreamableServer(
		t, stub, engine.DefaultTarget{Dir: "/server-default-dir"},
		appmcp.StreamableHTTPConfig{Stateless: true, JSONResponse: true},
	)

	// 1. Server default target applies when neither args nor headers specify a target.
	resServer := callProfileOverHTTP(t, ts.URL, ts.Client(), map[string]any{})
	require.False(t, resServer.IsError)
	mu.Lock()
	require.Equal(t, "/server-default-dir", lastSpec.Dir)
	mu.Unlock()

	// 2. X-OMF-Default-FFmpeg overrides server default target.
	hdrClient := &http.Client{Transport: &multiHeaderRT{
		base:    ts.Client().Transport,
		headers: http.Header{appmcp.HeaderDefaultFFmpeg: []string{"/opt/hdr/ffmpeg"}},
	}}
	resHdr := callProfileOverHTTP(t, ts.URL, hdrClient, map[string]any{})
	require.False(t, resHdr.IsError)
	mu.Lock()
	require.Equal(t, "/opt/hdr/ffmpeg", lastSpec.FFmpegPath)
	require.Empty(t, lastSpec.Dir)
	mu.Unlock()

	// 3. Explicit tool TargetInput overrides X-OMF-Default-* header.
	resArg := callProfileOverHTTP(t, ts.URL, hdrClient, map[string]any{"dir": "/arg-dir"})
	require.False(t, resArg.IsError)
	mu.Lock()
	require.Equal(t, "/arg-dir", lastSpec.Dir)
	require.Empty(t, lastSpec.FFmpegPath)
	mu.Unlock()

	// 4. Mutually exclusive headers fail fast with OMF-E7001 even when tool args specify dir.
	conflictClient := &http.Client{Transport: &multiHeaderRT{
		base: ts.Client().Transport,
		headers: http.Header{
			appmcp.HeaderDefaultFFmpeg: []string{"/opt/a/ffmpeg"},
			appmcp.HeaderDefaultDir:    []string{"/opt/b"},
		},
	}}
	resConflict := callProfileOverHTTP(t, ts.URL, conflictClient, map[string]any{"dir": "/arg-dir"})
	require.True(t, resConflict.IsError)
	envConflict := decodeToolEnvelope(t, resConflict)
	require.Equal(t, "OMF-E7001", envConflict["error"].(map[string]any)["code"])

	// 5. Duplicate conflicting header values fail with OMF-E7001.
	dupClient := &http.Client{Transport: &multiHeaderRT{
		base:    ts.Client().Transport,
		headers: http.Header{appmcp.HeaderDefaultDir: []string{"/opt/a", "/opt/b"}},
	}}
	resDup := callProfileOverHTTP(t, ts.URL, dupClient, map[string]any{})
	require.True(t, resDup.IsError)
	envDup := decodeToolEnvelope(t, resDup)
	require.Equal(t, "OMF-E7001", envDup["error"].(map[string]any)["code"])

	// 6. UNC (including mixed-slash /\ and \/) & remote URL schemes rejected on both headers and tool TargetInput (OMF-E1001).
	for _, unc := range []string{`\\attacker\share`, `/\attacker\share`, `\/attacker\share`} {
		uncHdrClient := &http.Client{Transport: &multiHeaderRT{
			base:    ts.Client().Transport,
			headers: http.Header{appmcp.HeaderDefaultDir: []string{unc}},
		}}
		resUNC := callProfileOverHTTP(t, ts.URL, uncHdrClient, map[string]any{})
		require.True(t, resUNC.IsError, "expected UNC header %q to fail", unc)
		require.Equal(t, "OMF-E1001", decodeToolEnvelope(t, resUNC)["error"].(map[string]any)["code"])
	}

	resArgUNC := callProfileOverHTTP(t, ts.URL, ts.Client(), map[string]any{"ffmpeg": `\/attacker\share\ffmpeg.exe`})
	require.True(t, resArgUNC.IsError)
	require.Equal(t, "OMF-E1001", decodeToolEnvelope(t, resArgUNC)["error"].(map[string]any)["code"])

	// 7. Concurrent Stateful & Stateless sessions with distinct X-OMF-Default-Dir headers have zero cross-talk.
	for _, stateless := range []bool{false, true} {
		tsConc := newConfiguredStreamableServer(t, stub, engine.DefaultTarget{}, appmcp.StreamableHTTPConfig{
			Stateless:    stateless,
			JSONResponse: stateless,
		})
		var wg sync.WaitGroup
		for i := range 6 {
			wg.Add(1)
			go func(n int) {
				defer wg.Done()
				wantDir := fmt.Sprintf("/tenant-%d/bin", n)
				cl := &http.Client{Transport: &multiHeaderRT{
					base:    tsConc.Client().Transport,
					headers: http.Header{appmcp.HeaderDefaultDir: []string{wantDir}},
				}}
				res := callProfileOverHTTP(t, tsConc.URL, cl, map[string]any{})
				assert.False(t, res.IsError)
				env := decodeToolEnvelope(t, res)
				dataObj := env["data"].(map[string]any)
				assert.Equal(t, "dir:"+wantDir, dataObj["installation_id"])
			}(i)
		}
		wg.Wait()
	}

	// 8. omf://server/info exposes default_target_configured and default_target_kind.
	c := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "info-test", Version: "1.0"}, nil)
	sess, err := c.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   ts.URL + appmcp.DefaultMCPPath,
		HTTPClient: ts.Client(),
	}, nil)
	require.NoError(t, err)
	defer func() { _ = sess.Close() }()
	infoRes, err := sess.ReadResource(t.Context(), &sdkmcp.ReadResourceParams{URI: "omf://server/info"})
	require.NoError(t, err)
	var infoDoc map[string]any
	require.NoError(t, json.Unmarshal([]byte(infoRes.Contents[0].Text), &infoDoc))
	require.Equal(t, true, infoDoc["default_target_configured"])
	require.Equal(t, "dir", infoDoc["default_target_kind"])
}

func TestResolveEffectiveAllowedHostsAndExplicitLANBind(t *testing.T) {
	t.Parallel()

	// Loopback and wildcard addresses are NOT auto-added.
	got, err := appmcp.ResolveEffectiveAllowedHosts(nil, "127.0.0.1")
	require.NoError(t, err)
	require.Empty(t, got)

	for _, wild := range []string{"0.0.0.0", "::", "0:0:0:0:0:0:0:0", "::ffff:0.0.0.0", "::ffff:127.0.0.1"} {
		got, err = appmcp.ResolveEffectiveAllowedHosts(nil, wild)
		require.NoError(t, err)
		require.Empty(t, got, "wildcard/mapped loopback %s must not disable loopback protection", wild)
	}

	// Non-canonical IPv6 listen host canonicalizes and matches canonical Host headers.
	gotV6, err := appmcp.ResolveEffectiveAllowedHosts(nil, "[fd00:0:0:0::1]:8443")
	require.NoError(t, err)
	require.Equal(t, []string{"fd00::1"}, gotV6)
	require.True(t, appmcp.MatchAllowedHost("[fd00::1]:8443", gotV6))
	require.True(t, appmcp.MatchAllowedHost("[fd00:0:0:0::1]:8443", gotV6))
	require.True(t, appmcp.MatchAllowedHost("[::ffff:127.0.0.1]:8443", nil))
	require.False(t, appmcp.MatchAllowedHost("[fd00::2]:8443", gotV6))

	// Explicit LAN IP is auto-added and allows itself (200) while blocking spoofed Host (403).
	got, err = appmcp.ResolveEffectiveAllowedHosts(nil, "192.168.1.115")
	require.NoError(t, err)
	require.Equal(t, []string{"192.168.1.115"}, got)

	stub := enginetest.NewStub()
	ts := newConfiguredStreamableServer(t, stub, engine.DefaultTarget{}, appmcp.StreamableHTTPConfig{
		Stateless:    true,
		JSONResponse: true,
		AllowedHosts: got,
	})

	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"lan","version":"1.0"}}}`
	sendWithHost := func(host string) int {
		bodyReq, berr := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+appmcp.DefaultMCPPath, strings.NewReader(initBody))
		require.NoError(t, berr)
		bodyReq.Host = host
		bodyReq.Header.Set("Content-Type", "application/json")
		bodyReq.Header.Set("Accept", "application/json, text/event-stream")
		resp, derr := ts.Client().Do(bodyReq)
		require.NoError(t, derr)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	require.Equal(t, http.StatusOK, sendWithHost("192.168.1.115:8443"))
	require.Equal(t, http.StatusForbidden, sendWithHost("evil.example:8443"))
}

func TestMCPCheckArgsProbeSubtitleForwardingAndValidation(t *testing.T) {
	t.Parallel()

	baseStub := enginetest.NewStub()
	stub := enginetest.NewStub()
	var gotSub string
	stub.OnCapabilitiesCheckArgs = func(ctx context.Context, req engine.CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error) {
		gotSub = req.Options.ProbeSubtitle
		return baseStub.CapabilitiesCheckArgs(ctx, req)
	}

	ts := newConfiguredStreamableServer(t, stub, engine.DefaultTarget{}, appmcp.StreamableHTTPConfig{
		Stateless:    true,
		JSONResponse: true,
	})
	c := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "sub-test", Version: "1.0"}, nil)
	sess, err := c.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   ts.URL + appmcp.DefaultMCPPath,
		HTTPClient: ts.Client(),
	}, nil)
	require.NoError(t, err)
	defer func() { _ = sess.Close() }()

	resOK, err := sess.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name: "ffmpeg_capabilities_check_args",
		Arguments: map[string]any{
			"commands":       []string{"ffmpeg -i a.mkv out.mkv"},
			"probe_subtitle": "bitmap",
		},
	})
	require.NoError(t, err)
	require.False(t, resOK.IsError)
	require.Equal(t, "bitmap", gotSub)

	for _, bad := range []string{"bogus", "text\r\n"} {
		resBad, callErr := sess.CallTool(t.Context(), &sdkmcp.CallToolParams{
			Name: "ffmpeg_capabilities_check_args",
			Arguments: map[string]any{
				"commands":       []string{"ffmpeg -i a.mkv out.mkv"},
				"probe_subtitle": bad,
			},
		})
		require.NoError(t, callErr)
		require.True(t, resBad.IsError, "expected invalid probe_subtitle %q to fail", bad)
		require.Equal(t, "OMF-E1001", decodeToolEnvelope(t, resBad)["error"].(map[string]any)["code"])
	}
}

func TestStreamableHTTPHeaderControlCharAndOversizedWhitespaceRejected(t *testing.T) {
	t.Parallel()

	stub := enginetest.NewStub()
	srv, err := appmcp.NewServer(appmcp.Config{Engine: stub, Version: stub.BuildInfo()})
	require.NoError(t, err)
	h, err := srv.StreamableHTTPHandler(appmcp.StreamableHTTPConfig{Stateless: true, JSONResponse: true})
	require.NoError(t, err)

	callBody := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"ffmpeg_capabilities_profile","arguments":{}}}`
	for _, tc := range []struct {
		name   string
		header string
		value  string
	}{
		{"leading/trailing CRLF", appmcp.HeaderDefaultDir, "\n/opt/ffmpeg\r\n"},
		{"CRLF only", appmcp.HeaderDefaultDir, "\r\n"},
		{"NUL byte", appmcp.HeaderDefaultFFmpeg, "/opt/ffmpeg\x00"},
		{"oversized whitespace + path", appmcp.HeaderDefaultDir, strings.Repeat(" ", 5000) + "/opt/ffmpeg"},
		{"oversized whitespace only", appmcp.HeaderDefaultInstallationID, strings.Repeat(" ", 5000)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, appmcp.DefaultMCPPath, strings.NewReader(callBody))
			req.Host = "127.0.0.1:8080"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			// Set via Header.Set so key is canonicalized while raw value retains control chars/whitespace.
			req.Header.Set(tc.header, tc.value)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)

			var rpcResp struct {
				Result struct {
					IsError bool `json:"isError"`
					Content []struct {
						Text string `json:"text"`
					} `json:"content"`
				} `json:"result"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rpcResp))
			require.True(t, rpcResp.Result.IsError, "expected OMF-E1001 tool error for %s", tc.name)
			require.NotEmpty(t, rpcResp.Result.Content)
			var env map[string]any
			require.NoError(t, json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &env))
			require.Equal(t, "OMF-E1001", env["error"].(map[string]any)["code"])
		})
	}
}
