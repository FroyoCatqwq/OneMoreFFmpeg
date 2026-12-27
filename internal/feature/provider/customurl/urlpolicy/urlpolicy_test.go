package urlpolicy

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

func TestValidateURL(t *testing.T) {
	require.NoError(t, ValidateURL("https://example.com/a"))
	require.NoError(t, ValidateURL("http://192.168.1.10:8080/a"))
	for _, bad := range []string{"ftp://x/a", "https://user:pass@x/a", "https:///a", "not-a-url"} {
		require.Error(t, ValidateURL(bad), bad)
	}
}

func TestNewClientTLS12(t *testing.T) {
	client, err := NewClient(nil, Policy{})
	require.NoError(t, err)
	transport, ok := client.Transport.(*http.Transport)
	require.True(t, ok)
	require.Equal(t, uint16(0x0303), transport.TLSClientConfig.MinVersion) // TLS 1.2
	require.False(t, transport.TLSClientConfig.InsecureSkipVerify)
}

func TestRedirectChainNoDowngrade(t *testing.T) {
	client, err := NewClient(nil, Policy{})
	require.NoError(t, err)
	// Simulate the CheckRedirect with a chain that already saw https.
	req, err := http.NewRequest("GET", "http://example.com/a", nil)
	require.NoError(t, err)
	via := []*http.Request{{URL: mustParse(t, "https://example.com/start")}}
	err = client.CheckRedirect(req, via)
	require.Error(t, err)
	require.Contains(t, err.Error(), "downgrade")
}

func TestCAPath(t *testing.T) {
	_, err := NewClient(nil, Policy{CAPath: "C:\\nonexistent\\ca.pem"})
	require.Error(t, err)
}

func TestNewClientWithHTTP3FallbackTransportAndCustomCA(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IsCA:         true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)
	caFile := filepath.Join(t.TempDir(), "custom-ca.pem")
	require.NoError(t, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))

	baseHTTP3, err := netpolicy.NewHTTPClientWithConfig(5*time.Second, "", "", true)
	require.NoError(t, err)
	if closer, ok := baseHTTP3.Transport.(interface{ Close() error }); ok {
		defer func() { _ = closer.Close() }()
	}

	client, err := NewClient(baseHTTP3, Policy{CAPath: caFile})
	require.NoError(t, err, "urlpolicy.NewClient must unwrap netpolicy HTTP/3 transport when CAPath is set")
	tr, ok := client.Transport.(*http.Transport)
	require.True(t, ok)
	require.NotNil(t, tr.TLSClientConfig)
	require.NotNil(t, tr.TLSClientConfig.RootCAs)
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	return u
}
