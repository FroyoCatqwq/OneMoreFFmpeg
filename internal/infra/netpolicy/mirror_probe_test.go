package netpolicy

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime/pprof"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gkampitakis/go-snaps/snaps"
	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"
)

func TestParseAkamsMirrorListWithJSONv2(t *testing.T) {
	m0 := "https://node-a.example.test"
	m1 := "https://node-b.example.test"
	m2 := "https://node-c.example.test"
	m3Host := "node-d.example.test"
	plainHTTP := "http://insecure.example.test"
	nestedTarget := m2 + "/https://github.com/FFmpeg-Builds/FFmpeg-Builds"

	payload := fmt.Appendf(nil, `{
		"data": [
			{"url": "%s/"},
			{"url": "%s/?ref=test"},
			{"url": "%s"},
			{"host": "%s"},
			{"url": "%s"},
			{"url": "%s"}
		]
	}`, m0, m1, nestedTarget, m3Host, plainHTTP, m0)

	got, err := ParseAkamsMirrorList(payload)
	require.NoError(t, err)
	require.Equal(t, []string{m0, m1, m2, "https://" + m3Host}, got)

	// Go 1.27 encoding/json/v2 strictly rejects duplicate object member names.
	dupPayload := fmt.Appendf(nil, `{"mirrors": [%q], "mirrors": [%q]}`, m0, m1)
	_, err = ParseAkamsMirrorList(dupPayload)
	require.Error(t, err)
}

func TestParseHiwikiMirrorPageAndDynamicDiscoveryWithHTTPMock(t *testing.T) {
	html := []byte(`<html><script>const cfg={proxyNodeKeys:["fast-a.example.test","fast-b.example.test"]};</script></html>`)
	parsed, err := ParseHiwikiMirrorPage(html)
	require.NoError(t, err)
	require.Equal(t, []string{"https://fast-a.example.test", "https://fast-b.example.test"}, parsed)

	client := &http.Client{Transport: http.DefaultTransport}
	httpmock.ActivateNonDefault(client)
	defer httpmock.DeactivateAndReset()

	httpmock.RegisterResponder(http.MethodGet, HiwikiMirrorPageEndpoint,
		httpmock.NewBytesResponder(http.StatusOK, html))
	httpmock.RegisterResponder(http.MethodGet, AkamsMirrorListEndpoint,
		httpmock.NewStringResponder(http.StatusOK, `{"mirrors": ["https://fast-b.example.test", "https://fast-c.example.test"]}`))

	mirrors := DiscoverDynamicGitHubMirrors(context.Background(), client)
	require.Len(t, mirrors, 3)
	require.Contains(t, mirrors, "https://fast-a.example.test")
	require.Contains(t, mirrors, "https://fast-b.example.test")
	require.Contains(t, mirrors, "https://fast-c.example.test")
	require.Equal(t, 2, httpmock.GetTotalCallCount())
}

func TestSystemProxyParsers(t *testing.T) {
	require.Equal(t, "http://127.0.0.1:7890", ParseWindowsProxyServer("https", "127.0.0.1:7890"))
	require.Equal(t, "http://127.0.0.1:7890", ParseWindowsProxyServer("https", "http=127.0.0.1:7890;socks=127.0.0.1:7891"))
	require.Equal(t, "socks5://127.0.0.1:7891", ParseWindowsProxyServer("socks", "http=127.0.0.1:7890;socks=127.0.0.1:7891"))
	require.Equal(t, "localhost,127.*,*.internal", ConvertWindowsProxyOverride("localhost;127.*;*.internal;<local>"))
	require.True(t, hasLocalBypass("localhost;<local>"))
}

func TestRankGitHubMirrorsWithGo127SynctestAndInMemoryServer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/slow/", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(150 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc("/fast/", func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(10 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		})
		mux.HandleFunc("/down/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		})

		// Go 1.27 httptest.NewTestServer uses an in-memory fake network (no TCP port).
		srv := httptest.NewTestServer(t, mux)
		client := srv.Client()

		downURL := srv.URL + "/down"
		slowURL := srv.URL + "/slow"
		fastURL := srv.URL + "/fast"

		ranked := RankGitHubMirrors(context.Background(), client, []string{
			downURL,
			slowURL,
			fastURL,
		}, 500*time.Millisecond)

		require.Equal(t, []string{fastURL, slowURL, downURL}, ranked)
	})

	// Go 1.27 runtime/pprof includes the GA goroutineleak profile.
	require.NotNil(t, pprof.Lookup("goroutineleak"))
}

func TestDefaultGitHubMirrorsSnapshotWithGoSnaps(t *testing.T) {
	ghURL := "https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-linux64-gpl.tar.xz"
	candidates := GitHubDownloadCandidates(ghURL, "fast")
	snaps.WithConfig(snaps.Dir("__snapshots__")).MatchSnapshot(t, candidates)
}
