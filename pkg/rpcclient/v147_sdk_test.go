package rpcclient_test

import (
	jsonv2 "encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeDataWithMetaPreservesCursorAndWarnings(t *testing.T) {
	t.Parallel()

	okRes := &rpcclient.ExecResult{
		ExitCode: 0,
		Format:   "json",
		Payload: rpcclient.RawPayload(
			`{"schema":"omf.capabilities/v2","ok":true,"command":"capabilities","detail":"compact","cursor":"cur-page-2","warnings":[{"code":"OMF-W1001","message":"ffplay missing"}],"data":{"kind":"encoders","count":1,"total":10,"next_cursor":"cur-page-2"}}`,
		),
	}
	decoded, err := rpcclient.DecodeDataWithMeta[map[string]any](okRes)
	require.NoError(t, err)
	assert.Equal(t, "omf.capabilities/v2", decoded.Schema)
	assert.Equal(t, "capabilities", decoded.Command)
	assert.Equal(t, "compact", decoded.Detail)
	assert.Equal(t, "cur-page-2", decoded.Cursor)
	require.Len(t, decoded.Warnings, 1)
	assert.Equal(t, "OMF-W1001", decoded.Warnings[0].Code)
	assert.Equal(t, "cur-page-2", decoded.Data["next_cursor"])

	errRes := &rpcclient.ExecResult{
		ExitCode: 1,
		Format:   "json",
		Payload:  rpcclient.RawPayload(`{"schema":"omf.error/v2","ok":false,"command":"capabilities","error":{"code":"OMF-E7001","message":"ambiguous"}}`),
	}
	_, err = rpcclient.DecodeDataWithMeta[map[string]any](errRes)
	require.Error(t, err)
	var ep *rpcclient.ErrorPayload
	require.ErrorAs(t, err, &ep)
	assert.Equal(t, "OMF-E7001", ep.Code)
}

func TestStringListJSONAndCBORDualCompatibility(t *testing.T) {
	t.Parallel()

	// 1. JSON array + legacy CSV string + null
	var pArr rpcclient.PreflightParams
	require.NoError(t, jsonv2.Unmarshal([]byte(`{"codecs":["libx264","aac"]}`), &pArr))
	assert.Equal(t, rpcclient.StringList{"libx264", "aac"}, pArr.Codecs)

	var pCSV rpcclient.PreflightParams
	require.NoError(t, jsonv2.Unmarshal([]byte(`{"codecs":" libx264 , aac , "}`), &pCSV))
	assert.Equal(t, rpcclient.StringList{"libx264", "aac"}, pCSV.Codecs)

	// Re-marshaling always emits canonical JSON array.
	marshaled, err := jsonv2.Marshal(pCSV)
	require.NoError(t, err)
	assert.Contains(t, string(marshaled), `["libx264","aac"]`)

	var pNull rpcclient.PreflightParams
	require.NoError(t, jsonv2.Unmarshal([]byte(`{"codecs":null}`), &pNull))
	assert.Nil(t, pNull.Codecs)

	var pBad rpcclient.PreflightParams
	require.Error(t, jsonv2.Unmarshal([]byte(`{"codecs":123}`), &pBad))

	// 2. CBOR array + legacy CSV text string
	cborArr, err := cbor.Marshal(map[string]any{"codecs": []string{"libx265", "opus"}})
	require.NoError(t, err)
	var cpArr rpcclient.PreflightParams
	require.NoError(t, cbor.Unmarshal(cborArr, &cpArr))
	assert.Equal(t, rpcclient.StringList{"libx265", "opus"}, cpArr.Codecs)

	cborStr, err := cbor.Marshal(map[string]any{"codecs": "libx265, opus"})
	require.NoError(t, err)
	var cpStr rpcclient.PreflightParams
	require.NoError(t, cbor.Unmarshal(cborStr, &cpStr))
	assert.Equal(t, rpcclient.StringList{"libx265", "opus"}, cpStr.Codecs)

	// CBOR round-trip emits canonical array.
	rtBytes, err := cbor.Marshal(cpStr)
	require.NoError(t, err)
	var rtOut map[string]any
	require.NoError(t, cbor.Unmarshal(rtBytes, &rtOut))
	assert.Equal(t, []any{"libx265", "opus"}, rtOut["codecs"])
}

func TestSmartProxyFromEnvironmentBypassesPrivateLANAndTailscale(t *testing.T) {
	t.Setenv("http_proxy", "")
	t.Setenv("https_proxy", "")
	t.Setenv("no_proxy", "")
	t.Setenv("all_proxy", "")
	t.Setenv("ALL_PROXY", "")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:7890")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:7890")
	t.Setenv("NO_PROXY", "")

	directURLs := []string{
		"http://127.0.0.1:9999/healthz",
		"https://[::1]:9999/healthz",
		"http://localhost:9999/healthz",
		"http://sub.localhost:9999/healthz",
		"http://192.168.1.115:9999/healthz",
		"https://10.0.0.42:9999/healthz",
		"http://172.16.10.8:9999/healthz",
		"http://169.254.1.10:9999/healthz",
		"http://[fd00::1]:9999/healthz",
		"http://[fe80::1%25eth0]:9999/healthz",
		"http://100.64.0.1:9999/healthz",
		"https://100.127.255.254:9999/healthz",
		"https://worker.local:9999/healthz",
		"https://gpu-box.tailnet.ts.net:9999/healthz",
	}
	for _, raw := range directURLs {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		require.NoError(t, err, raw)
		p, perr := rpcclient.SmartProxyFromEnvironment(req)
		require.NoError(t, perr, raw)
		assert.Nil(t, p, "expected direct bypass for %s, got proxy %v", raw, p)
	}

	proxiedURLs := []string{
		"http://example.com:9999/healthz",
		"https://8.8.8.8:9999/healthz",
		"https://100.128.0.1:9999/healthz", // outside 100.64.0.0/10 CGNAT
	}
	for _, raw := range proxiedURLs {
		req, err := http.NewRequest(http.MethodGet, raw, nil)
		require.NoError(t, err, raw)
		p, perr := rpcclient.SmartProxyFromEnvironment(req)
		require.NoError(t, perr, raw)
		require.NotNil(t, p, "expected proxy for public URL %s", raw)
		assert.Equal(t, "http://127.0.0.1:7890", p.String())
	}

	// NoProxy always returns nil.
	pubReq, err := http.NewRequest(http.MethodGet, "https://example.com/healthz", nil)
	require.NoError(t, err)
	p, err := rpcclient.NoProxy(pubReq)
	require.NoError(t, err)
	assert.Nil(t, p)

	// Custom Config.Proxy is wired into the actual HTTP transport.
	var proxyHits atomic.Int32
	mockProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxyHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"protocol":"omf.rpc/v2","version":"test-proxy"}`))
	}))
	defer mockProxy.Close()

	proxyURL, err := url.Parse(mockProxy.URL)
	require.NoError(t, err)
	ep, err := rpcclient.ParseEndpoint("http://omf-public.example:9999", "")
	require.NoError(t, err)
	cl, err := rpcclient.New(rpcclient.Config{
		Endpoint: ep,
		Proxy:    http.ProxyURL(proxyURL),
	})
	require.NoError(t, err)
	defer cl.Close()

	hz, err := cl.Healthz(t.Context())
	require.NoError(t, err)
	assert.True(t, hz.OK)
	assert.Equal(t, "test-proxy", hz.Version)
	assert.EqualValues(t, 1, proxyHits.Load())
}
