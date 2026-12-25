package rpcclient_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

func TestDynamicServerCapabilitiesAndOnDeprecatedPrefix(t *testing.T) {
	connectSrv := connect.NewServer()
	connectSrv.Register(
		connect.Method{
			Spec: rpcclient.SpecPing,
			Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
				var req rpcclient.PingRequest
				if err := stream.Receive(&req); err != nil {
					return err
				}
				return stream.Send(&rpcclient.PingResult{
					OK:           true,
					Status:       "ready",
					Protocol:     rpcclient.ProtocolVersion,
					Version:      "1.4.4",
					Transport:    rpcclient.TransportHTTP,
					Endpoint:     "http://127.0.0.1:9999",
					HTTPURL:      "http://127.0.0.1:9999",
					H2CUpgrade:   true,
					SIMDBaseline: "x86-64-v2+avx",
					Features:     []string{"typed-rpc-v2", "raw-ndjson", "unified-prefixes", "h2c-upgrade"},
				})
			},
		},
		connect.Method{
			Spec: rpcclient.SpecMethods,
			Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
				var req rpcclient.MethodsRequest
				if err := stream.Receive(&req); err != nil {
					return err
				}
				return stream.Send(&rpcclient.MethodsResult{
					Protocol: rpcclient.ProtocolVersion,
					Methods:  rpcclient.MethodCatalog(),
				})
			},
		},
	)

	mux := http.NewServeMux()
	connecthttp.Mount(mux, connectSrv, connecthttp.WithCodecs(rpcclient.ConnectCodecs()...))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ep, err := rpcclient.ParseEndpoint(srv.URL, "")
	require.NoError(t, err)
	cl, err := rpcclient.New(rpcclient.Config{Endpoint: ep, Timeout: 5 * time.Second})
	require.NoError(t, err)
	defer cl.Close()

	caps, err := cl.DiscoverCapabilities(t.Context())
	require.NoError(t, err)
	require.Equal(t, "1.4.4", caps.Version)
	require.Equal(t, "x86-64-v2+avx", caps.SIMDBaseline)
	require.True(t, caps.H2CUpgrade)
	require.True(t, caps.HasFeature("h2c-upgrade"))
	require.True(t, caps.HasFeature("unified-prefixes"))
	require.False(t, caps.HasFeature("nonexistent-feature"))

	hasBatch, err := cl.SupportsMethod(t.Context(), "omf.capabilities.batch")
	require.NoError(t, err)
	require.True(t, hasBatch)
	hasFuture, err := cl.SupportsMethod(t.Context(), "/omf.v2.Service/FutureV2Method")
	require.NoError(t, err)
	require.False(t, hasFuture)

	// Verify OnDeprecatedPrefix fires on legacy h2c:// alias.
	legacyEP, err := rpcclient.ParseEndpoint("h2c://127.0.0.1:9999", "")
	require.NoError(t, err)
	var gotPrefix, gotCanonical, gotNotice string
	legacyCl, err := rpcclient.New(rpcclient.Config{
		Endpoint: legacyEP,
		OnDeprecatedPrefix: func(prefix, canonical, notice string) {
			gotPrefix, gotCanonical, gotNotice = prefix, canonical, notice
		},
	})
	require.NoError(t, err)
	legacyCl.Close()
	require.Equal(t, "h2c://", gotPrefix)
	require.Equal(t, "http://127.0.0.1:9999", gotCanonical)
	require.Contains(t, gotNotice, "OMF-W1010")
}

func TestTLSFingerprintPinning(t *testing.T) {
	connectSrv := connect.NewServer()
	connectSrv.Register(connect.Method{
		Spec: rpcclient.SpecPing,
		Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
			var req rpcclient.PingRequest
			if err := stream.Receive(&req); err != nil {
				return err
			}
			return stream.Send(&rpcclient.PingResult{OK: true, Status: "ready", Protocol: rpcclient.ProtocolVersion})
		},
	})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, connectSrv, connecthttp.WithCodecs(rpcclient.ConnectCodecs()...))
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()

	cert := srv.Certificate()
	sum := sha256.Sum256(cert.Raw)
	fp := "sha256:" + hex.EncodeToString(sum[:])

	ep, err := rpcclient.ParseEndpoint(srv.URL, "")
	require.NoError(t, err)

	// Matching fingerprint succeeds without CA file.
	goodCl, err := rpcclient.New(rpcclient.Config{
		Endpoint:               ep,
		ExpectedTLSFingerprint: fp,
		DisableHTTP3:           true,
		Timeout:                5 * time.Second,
	})
	require.NoError(t, err)
	defer goodCl.Close()
	ping, err := goodCl.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, ping.OK)

	// Mismatched fingerprint is rejected.
	badCl, err := rpcclient.New(rpcclient.Config{
		Endpoint:               ep,
		ExpectedTLSFingerprint: "0000000000000000000000000000000000000000000000000000000000000000",
		DisableHTTP3:           true,
		Timeout:                5 * time.Second,
	})
	require.NoError(t, err)
	defer badCl.Close()
	_, err = badCl.Ping(t.Context())
	require.Error(t, err)
	require.Contains(t, err.Error(), "fingerprint mismatch")
}

func TestV145MCPDiscoveryReadyFileAndHealthzProbe(t *testing.T) {
	// 1. Pure MCP Streamable HTTP ready-file is detected cleanly by NewFromReadyFile.
	readyPath := filepath.Join(t.TempDir(), "mcp-ready.json")
	rawReady, err := json.Marshal(rpcclient.ReadyInfo{
		Protocol:       rpcclient.MCPProtocolVersion,
		Version:        "1.4.5",
		Transport:      rpcclient.TransportHTTPS,
		Endpoint:       "https://127.0.0.1:8443",
		HTTPURL:        "https://127.0.0.1:8443",
		MCPURL:         "https://127.0.0.1:8443/mcp",
		MCPMode:        "stateful",
		Features:       []string{"mcp-streamable-http", "mcp-read-only", "mcp-stateful"},
		AuthRequired:   true,
		TLSFingerprint: "abcd1234",
		PID:            42,
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(readyPath, rawReady, 0o600))

	cl, info, err := rpcclient.NewFromReadyFile(t.Context(), readyPath, rpcclient.Config{})
	require.Nil(t, cl)
	require.ErrorIs(t, err, rpcclient.ErrMCPOnlyEndpoint)
	require.True(t, info.IsMCPOnly())
	require.Equal(t, "https://127.0.0.1:8443/mcp", info.MCPURL)
	require.Equal(t, "stateful", info.MCPMode)
	require.Equal(t, "abcd1234", info.TLSFingerprint)

	// 2. ProbeHealthz works against pure MCP /healthz over TLS with fingerprint pinning.
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(rpcclient.PingResult{
			OK:           true,
			Status:       "ready",
			Protocol:     rpcclient.MCPProtocolVersion,
			Version:      "1.4.5",
			Transport:    rpcclient.TransportHTTPS,
			Endpoint:     "https://127.0.0.1:8443",
			HTTPURL:      "https://127.0.0.1:8443",
			MCPURL:       "https://127.0.0.1:8443/mcp",
			MCPMode:      "stateful",
			Features:     []string{"mcp-streamable-http", "mcp-read-only", "mcp-stateful"},
			AuthRequired: true,
		})
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()

	sum := sha256.Sum256(srv.Certificate().Raw)
	ep, err := rpcclient.ParseEndpoint(srv.URL, "")
	require.NoError(t, err)
	ping, err := rpcclient.ProbeHealthz(t.Context(), rpcclient.Config{
		Endpoint:               ep,
		ExpectedTLSFingerprint: hex.EncodeToString(sum[:]),
		DisableHTTP3:           true,
		Timeout:                5 * time.Second,
	})
	require.NoError(t, err)
	require.True(t, ping.OK)
	require.True(t, ping.IsMCPOnly())
	require.Equal(t, "https://127.0.0.1:8443/mcp", ping.MCPURL)
	require.Equal(t, "stateful", ping.MCPMode)
	require.False(t, errors.Is(nil, rpcclient.ErrMCPOnlyEndpoint))
}
