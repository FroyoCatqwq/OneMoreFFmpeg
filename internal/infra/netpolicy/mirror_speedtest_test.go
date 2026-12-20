package netpolicy

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"
)

func compressBrotli(t *testing.T, raw []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := brotli.NewWriter(&buf)
	_, err := w.Write(raw)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func TestDiscoverDynamicGitHubMirrorsBrotliHiwikiAndAkamsNextJSChunks(t *testing.T) {
	hiwikiHTML := []byte(`<html><script>const cfg={proxyNodeKeys:["hiwiki-a.example.test","shared.example.test"]};</script></html>`)
	hiwikiBr := compressBrotli(t, hiwikiHTML)

	akamsHTML := []byte(`<!doctype html><script src="/_next/static/chunks/abc123.js" async></script>`)
	akamsChunkJS := []byte(`const nodes=[{label:"contribute",value:"akams-a.example.test"},{label:"search",value:"shared.example.test"},{label:"search",value:"akams-b.example.test"}];`)
	akamsChunkBr := compressBrotli(t, akamsChunkJS)

	client := &http.Client{Transport: http.DefaultTransport}
	httpmock.ActivateNonDefault(client)
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder(http.MethodGet, HiwikiMirrorPageEndpoint, func(req *http.Request) (*http.Response, error) {
		resp := httpmock.NewBytesResponse(http.StatusOK, hiwikiBr)
		resp.Header.Set("Content-Encoding", "br")
		return resp, nil
	})
	httpmock.RegisterResponder(http.MethodGet, AkamsMirrorPageEndpoint, func(req *http.Request) (*http.Response, error) {
		resp := httpmock.NewBytesResponse(http.StatusOK, akamsHTML)
		return resp, nil
	})
	httpmock.RegisterResponder(http.MethodGet, AkamsMirrorPageEndpoint+"_next/static/chunks/abc123.js", func(req *http.Request) (*http.Response, error) {
		resp := httpmock.NewBytesResponse(http.StatusOK, akamsChunkBr)
		resp.Header.Set("Content-Encoding", "br")
		return resp, nil
	})

	mirrors := DiscoverDynamicGitHubMirrors(context.Background(), client)
	require.Equal(t, []string{
		"https://hiwiki-a.example.test",
		"https://shared.example.test",
		"https://akams-a.example.test",
		"https://akams-b.example.test",
	}, func() []string {
		// Sort-independent check since Hiwiki and Akams run concurrently.
		require.Len(t, mirrors, 4)
		require.Contains(t, mirrors, "https://hiwiki-a.example.test")
		require.Contains(t, mirrors, "https://shared.example.test")
		require.Contains(t, mirrors, "https://akams-a.example.test")
		require.Contains(t, mirrors, "https://akams-b.example.test")
		return []string{
			"https://hiwiki-a.example.test",
			"https://shared.example.test",
			"https://akams-a.example.test",
			"https://akams-b.example.test",
		}
	}())
}

func TestSpeedTestGitHubCandidatesRanksByThroughputAndRejectsHTML(t *testing.T) {
	payload := bytes.Repeat([]byte{0xfd, 0x37, 0x7a, 0x58, 0x5a, 0x00, 0x01, 0x02}, 16*1024) // 128 KiB binary

	fastSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload)
	}))
	defer fastSrv.Close()

	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(120 * time.Millisecond)
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload)
	}))
	defer slowSrv.Close()

	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html><body>502 Bad Gateway</body></html>"))
	}))
	defer htmlSrv.Close()

	ghURL := "https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-linux64-gpl.tar.xz"
	// Pass explicit loopback servers via comma-separated mirror setting so the
	// test runs completely offline without touching external networks.
	mirrorSetting := htmlSrv.URL + "," + slowSrv.URL + "," + fastSrv.URL
	client := &http.Client{Timeout: 2 * time.Second}

	ordered, results := SpeedTestGitHubCandidates(context.Background(), client, ghURL, mirrorSetting, 2*time.Second)
	require.NotEmpty(t, ordered)
	require.Equal(t, FormatMirrorURL(fastSrv.URL, ghURL), ordered[0], "fastest valid mirror must be ranked first")

	// Verify HTML fake-200 server was marked unreachable.
	var htmlResult, fastResult MirrorSpeedResult
	for _, r := range results {
		switch r.Candidate {
		case FormatMirrorURL(htmlSrv.URL, ghURL):
			htmlResult = r
		case FormatMirrorURL(fastSrv.URL, ghURL):
			fastResult = r
		}
	}
	require.False(t, htmlResult.Reachable, "HTML error page must be rejected")
	require.True(t, fastResult.Reachable)
	require.Greater(t, fastResult.BytesPerSec, 0.0)
}
