package cli_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cliHeaderRT struct {
	base    http.RoundTripper
	headers map[string]string
	host    string
}

func (rt *cliHeaderRT) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for k, v := range rt.headers {
		clone.Header.Set(k, v)
	}
	if rt.host != "" {
		clone.Host = rt.host
	}
	return rt.base.RoundTrip(clone)
}

func waitReady(t *testing.T, path string) (rpcclient.ReadyInfo, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	return rpcclient.WaitReadyFile(ctx, path)
}

func TestCLIMCPHTTPOnlyFlagsRejectedInStdioMode(t *testing.T) {
	for _, args := range [][]string{
		{"mcp", "serve", "--stateless"},
		{"mcp", "serve", "--allowed-hosts", "*.ngrok-free.app"},
		{"mcp", "serve", "--auth-token", "secret"},
		{"mcp", "serve", "--mcp-path", "/custom"},
	} {
		opts, _, stderr := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		assert.NotEqual(t, 0, code, "args=%v", args)
		assert.Contains(t, stderr.String(), "OMF-E7001", "args=%v", args)
	}
}

func TestCLIMCPServeStreamableHTTPPureReadOnly(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("HTTP listener is Linux/Windows only")
	}
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "mcp-ready.json")
	var stdout, stderr bytes.Buffer

	runCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	exitCh := make(chan int, 1)
	go func() {
		exitCh <- appcli.Run(runCtx, appcli.RunOptions{
			Args: []string{
				"one-more-ffmpeg", "mcp", "serve",
				"--listen", "http://127.0.0.1:0",
				"--insecure-http",
				"--auth-token", "omf-cli-mcp-secret",
				"--allowed-hosts", "*.ngrok-free.app",
				"--ready-file", readyPath,
			},
			Stdout: &stdout,
			Stderr: &stderr,
			Engine: stub,
		})
	}()

	ready, err := waitReady(t, readyPath)
	require.NoError(t, err, "stderr=%s", stderr.String())
	assert.Equal(t, "omf.mcp/streamable-http", ready.Protocol)
	assert.Equal(t, "stateful", ready.MCPMode)
	assert.True(t, ready.AuthRequired)
	assert.NotEmpty(t, ready.MCPURL)
	assert.True(t, strings.HasSuffix(ready.MCPURL, "/mcp"))
	assert.Contains(t, ready.Features, "mcp-streamable-http")
	assert.Contains(t, ready.Features, "mcp-read-only")
	assert.Contains(t, ready.Features, "mcp-stateful")
	assert.NotContains(t, ready.Features, "typed-rpc-v2", "pure MCP HTTP must not advertise Connect-RPC")
	assert.Empty(t, ready.DeprecatedProtocols, "HTTP/1.1 must not be marked deprecated in pure MCP mode")

	httpClient := &http.Client{Timeout: 5 * time.Second}

	// 1. /healthz is unauthenticated, includes mcp_url, and emits NO OMF-W1009 header.
	hResp, err := httpClient.Get(ready.HTTPURL + "/healthz")
	require.NoError(t, err)
	var ping rpcclient.PingResult
	require.NoError(t, json.NewDecoder(hResp.Body).Decode(&ping))
	_ = hResp.Body.Close()
	assert.Equal(t, http.StatusOK, hResp.StatusCode)
	assert.Equal(t, ready.MCPURL, ping.MCPURL)
	assert.Equal(t, "stateful", ping.MCPMode)
	assert.Empty(t, hResp.Header.Get("Deprecation"))
	assert.Empty(t, hResp.Header.Get("X-OMF-Deprecated-Protocol"))

	// 2. Connect-RPC endpoints MUST NOT be exposed (404 Not Found).
	rpcReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ready.HTTPURL+"/omf.v2.Service/Ping", strings.NewReader(`{}`))
	require.NoError(t, err)
	rpcReq.Header.Set("Content-Type", "application/json")
	rpcReq.Header.Set("Authorization", "Bearer omf-cli-mcp-secret")
	rpcResp, err := httpClient.Do(rpcReq)
	require.NoError(t, err)
	_ = rpcResp.Body.Close()
	assert.Equal(t, http.StatusNotFound, rpcResp.StatusCode, "Connect-RPC must not be exposed on mcp serve --listen")

	// 3. CORS preflight exposes Mcp-Session-Id & allows DELETE.
	optReq, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, ready.MCPURL, nil)
	require.NoError(t, err)
	optResp, err := httpClient.Do(optReq)
	require.NoError(t, err)
	_ = optResp.Body.Close()
	assert.Equal(t, http.StatusNoContent, optResp.StatusCode)
	assert.Contains(t, optResp.Header.Get("Access-Control-Allow-Methods"), "DELETE")
	assert.Contains(t, optResp.Header.Get("Access-Control-Allow-Headers"), "Mcp-Session-Id")
	assert.Contains(t, optResp.Header.Get("Access-Control-Expose-Headers"), "Mcp-Session-Id")

	// 4. Full official MCP Streamable HTTP round-trip simulating ngrok Host + Bearer token.
	tunnelClient := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &cliHeaderRT{
			base:    http.DefaultTransport,
			headers: map[string]string{"Authorization": "Bearer omf-cli-mcp-secret"},
			host:    "ffmpeg-lab.ngrok-free.app",
		},
	}
	mcpClient := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "cli-streamable-test", Version: "1.0.0"}, nil)
	session, err := mcpClient.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   ready.MCPURL,
		HTTPClient: tunnelClient,
	}, nil)
	require.NoError(t, err)

	tools, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 14)

	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_version",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.NoError(t, session.Close())

	cancel()
	assert.Equal(t, 0, <-exitCh, "stderr=%s", stderr.String())
	assert.Contains(t, stderr.String(), "one-more-ffmpeg mcp serve ready:")
	assert.NotContains(t, stderr.String(), "OMF-W1009")
	assert.NotContains(t, stderr.String(), "OMF-W1011")
}

func TestCLIMCPServeHTTPUnauthenticatedEmitsW1011AndStarts(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("HTTP listener is Linux/Windows only")
	}
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "mcp-noauth-ready.json")
	var stderr bytes.Buffer

	runCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	exitCh := make(chan int, 1)
	go func() {
		exitCh <- appcli.Run(runCtx, appcli.RunOptions{
			Args: []string{
				"one-more-ffmpeg", "mcp", "serve",
				"--listen", "http://127.0.0.1:0",
				"--insecure-http",
				"--allowed-hosts", "*.ngrok-free.app",
				"--ready-file", readyPath,
			},
			Stderr: &stderr,
			Engine: stub,
		})
	}()

	ready, err := waitReady(t, readyPath)
	require.NoError(t, err, "stderr=%s", stderr.String())
	assert.False(t, ready.AuthRequired)

	cancel()
	assert.Equal(t, 0, <-exitCh)
	assert.Contains(t, stderr.String(), "OMF-W1011")
}

func TestCLIMCPServeHTTPSWithSelfSignedTLS(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("HTTP listener is Linux/Windows only")
	}
	stub := enginetest.NewStub()
	tmpDir := t.TempDir()
	readyPath := filepath.Join(tmpDir, "mcp-tls-ready.json")
	caPath := filepath.Join(tmpDir, "omf-ca.pem")
	var stderr bytes.Buffer

	runCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	exitCh := make(chan int, 1)
	go func() {
		exitCh <- appcli.Run(runCtx, appcli.RunOptions{
			Args: []string{
				"one-more-ffmpeg", "mcp", "serve",
				"--listen", "https://127.0.0.1:0",
				"--tls-self-signed",
				"--tls-ca-out", caPath,
				"--disable-http3",
				"--ready-file", readyPath,
			},
			Stderr: &stderr,
			Engine: stub,
		})
	}()

	ready, err := waitReady(t, readyPath)
	require.NoError(t, err, "stderr=%s", stderr.String())
	assert.NotEmpty(t, ready.TLSFingerprint)
	assert.True(t, strings.HasPrefix(ready.MCPURL, "https://"))

	caPEM, err := os.ReadFile(caPath)
	require.NoError(t, err)
	pool := x509.NewCertPool()
	require.True(t, pool.AppendCertsFromPEM(caPEM))

	tlsHTTPClient := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				RootCAs:    pool,
				MinVersion: tls.VersionTLS13,
			},
		},
	}

	mcpClient := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "tls-mcp-client", Version: "1.0.0"}, nil)
	session, err := mcpClient.Connect(t.Context(), &sdkmcp.StreamableClientTransport{
		Endpoint:   ready.MCPURL,
		HTTPClient: tlsHTTPClient,
	}, nil)
	require.NoError(t, err)

	readRes, err := session.ReadResource(t.Context(), &sdkmcp.ReadResourceParams{URI: "omf://hardware/profile"})
	require.NoError(t, err)
	require.Len(t, readRes.Contents, 1)
	require.NoError(t, session.Close())

	cancel()
	assert.Equal(t, 0, <-exitCh, "stderr=%s", stderr.String())
}

func TestCLIServeKeepsMCPOffByDefault(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("HTTP listener is Linux/Windows only")
	}
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "rpc-ready.json")
	var stderr bytes.Buffer

	runCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	exitCh := make(chan int, 1)
	go func() {
		exitCh <- appcli.Run(runCtx, appcli.RunOptions{
			Args: []string{
				"one-more-ffmpeg", "serve",
				"--listen", "http://127.0.0.1:0",
				"--insecure-http",
				"--ready-file", readyPath,
			},
			Stderr: &stderr,
			Engine: stub,
		})
	}()

	ready, err := waitReady(t, readyPath)
	require.NoError(t, err, "stderr=%s", stderr.String())
	assert.Empty(t, ready.MCPURL)
	assert.NotContains(t, ready.Features, "mcp-streamable-http")

	resp, err := http.Post(ready.HTTPURL+"/mcp", "application/json", strings.NewReader(`{}`))
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode, "serve must keep /mcp disabled by default")
	assert.NotContains(t, ready.Features, "mcp-header-target", "pure Connect-RPC serve must not advertise mcp-header-target")

	cancel()
	assert.Equal(t, 0, <-exitCh)
}

func TestCLIMCPServeDefaultTargetObservabilityAndHeaderCORS(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("HTTP listener is Linux/Windows only")
	}
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "mcp-dt-ready.json")
	var stderr bytes.Buffer

	runCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	exitCh := make(chan int, 1)
	go func() {
		exitCh <- appcli.Run(runCtx, appcli.RunOptions{
			Args: []string{
				"one-more-ffmpeg", "mcp", "serve",
				"--listen", "http://127.0.0.1:0",
				"--insecure-http",
				"--default-ffmpeg", "/opt/demo/ffmpeg",
				"--ready-file", readyPath,
			},
			Stderr: &stderr,
			Engine: stub,
		})
	}()

	ready, err := waitReady(t, readyPath)
	require.NoError(t, err, "stderr=%s", stderr.String())
	assert.True(t, ready.DefaultTargetConfigured)
	assert.Equal(t, "ffmpeg", ready.DefaultTargetKind)
	assert.Contains(t, ready.Features, "mcp-header-target")

	hResp, err := http.Get(ready.HTTPURL + "/healthz")
	require.NoError(t, err)
	var ping rpcclient.PingResult
	require.NoError(t, json.NewDecoder(hResp.Body).Decode(&ping))
	_ = hResp.Body.Close()
	assert.True(t, ping.DefaultTargetConfigured)
	assert.Equal(t, "ffmpeg", ping.DefaultTargetKind)
	assert.Contains(t, ping.Features, "mcp-header-target")

	optReq, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, ready.MCPURL, nil)
	require.NoError(t, err)
	optResp, err := http.DefaultClient.Do(optReq)
	require.NoError(t, err)
	_ = optResp.Body.Close()
	allowHeaders := optResp.Header.Get("Access-Control-Allow-Headers")
	assert.Contains(t, allowHeaders, "X-OMF-Default-FFmpeg")
	assert.Contains(t, allowHeaders, "X-OMF-Default-Dir")
	assert.Contains(t, allowHeaders, "X-OMF-Default-Installation-Id")

	cancel()
	assert.Equal(t, 0, <-exitCh)
	assert.Contains(t, stderr.String(), "default_target=ffmpeg")
	assert.Contains(t, stderr.String(), "allowed_hosts=loopback-only")
}
