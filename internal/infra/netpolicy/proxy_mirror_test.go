package netpolicy

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

func TestValidateProxyURL(t *testing.T) {
	valid := []string{
		"",
		"   ",
		"http://127.0.0.1:7890",
		"https://proxy.example.com:8443",
		"socks5://127.0.0.1:1080",
		"socks5h://user:secret@127.0.0.1:1080",
		"SOCKS5://[::1]:1080",
	}
	for _, raw := range valid {
		u, err := ValidateProxyURL(raw)
		require.NoError(t, err, raw)
		if raw == "" || raw == "   " {
			require.Nil(t, u)
		} else {
			require.NotNil(t, u)
		}
	}

	invalid := []string{
		"ftp://127.0.0.1:21",
		"socks4://127.0.0.1:1080",
		"http://",
		"://bad",
		"127.0.0.1:7890",
	}
	for _, raw := range invalid {
		_, err := ValidateProxyURL(raw)
		typed, ok := apperrors.As(err)
		require.True(t, ok, raw)
		require.Equal(t, apperrors.E7005, typed.Code, raw)
	}
}

func TestProxyFromEnvironmentSupportsAllProxyAndNoProxy(t *testing.T) {
	t.Setenv("OMF_NO_SYSTEM_PROXY", "1")
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("http_proxy", "")
	t.Setenv("HTTPS_PROXY", "")
	t.Setenv("https_proxy", "")
	t.Setenv("all_proxy", "")
	t.Setenv("no_proxy", "")
	t.Setenv("ALL_PROXY", "socks5://127.0.0.1:1080")
	t.Setenv("NO_PROXY", "internal.local,*.corp.example,10.0.0.0/8")

	req, err := http.NewRequest(http.MethodGet, "https://github.com/FFmpeg-Builds/FFmpeg-Builds", nil)
	require.NoError(t, err)
	u, err := ProxyFromEnvironment(req)
	require.NoError(t, err)
	require.NotNil(t, u)
	require.Equal(t, "socks5://127.0.0.1:1080", u.String())

	// Loopback must be bypassed by env proxy.
	loopReq, err := http.NewRequest(http.MethodGet, "http://127.0.0.1:8080/asset", nil)
	require.NoError(t, err)
	u, err = ProxyFromEnvironment(loopReq)
	require.NoError(t, err)
	require.Nil(t, u)

	// NO_PROXY match must bypass ALL_PROXY (including *.domain wildcard and CIDR).
	for _, target := range []string{"https://internal.local/a", "https://sub.internal.local/a", "https://api.corp.example/a", "https://10.1.2.3/a"} {
		r, reqErr := http.NewRequest(http.MethodGet, target, nil)
		require.NoError(t, reqErr)
		got, pErr := ProxyFromEnvironment(r)
		require.NoError(t, pErr)
		require.Nil(t, got, target)
	}

	// NO_PROXY with an explicit non-default port must NOT bypass default port 443.
	t.Setenv("NO_PROXY", "ported.example:8443")
	r443, err := http.NewRequest(http.MethodGet, "https://ported.example/file", nil)
	require.NoError(t, err)
	got443, err := ProxyFromEnvironment(r443)
	require.NoError(t, err)
	require.NotNil(t, got443, "port 443 must not match NO_PROXY entry for port 8443")

	r8443, err := http.NewRequest(http.MethodGet, "https://ported.example:8443/file", nil)
	require.NoError(t, err)
	got8443, err := ProxyFromEnvironment(r8443)
	require.NoError(t, err)
	require.Nil(t, got8443, "explicit port 8443 must match NO_PROXY entry")
}

func TestNewTransportWithCAInvalidFiles(t *testing.T) {
	_, err := NewTransportWithCA(0, "", "/nonexistent/omf-ca.pem")
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7007, typed.Code)
}

func TestValidateGitHubMirror(t *testing.T) {
	for _, okVal := range []string{
		"", "auto", "AUTO", "fast", "FAST", "off", "none", "direct", "gh-proxy", "proxy", "on",
		"https://gh-proxy.com",
		"https://gh-proxy.com,https://hk.gh-proxy.org",
		"http://127.0.0.1:8080",
	} {
		require.NoError(t, ValidateGitHubMirror(okVal), okVal)
	}
	for _, bad := range []string{
		"invalid-mode",
		"http://gh-proxy.com", // non-loopback plain HTTP rejected
		"ftp://gh-proxy.com",
		"https://user:pass@gh-proxy.com",
	} {
		err := ValidateGitHubMirror(bad)
		typed, ok := apperrors.As(err)
		require.True(t, ok, bad)
		require.Equal(t, apperrors.E7005, typed.Code, bad)
	}
}

func TestGitHubDownloadCandidates(t *testing.T) {
	ghURL := "https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/ffmpeg-master-latest-linux64-gpl.tar.xz"

	// auto: direct first, then DefaultGitHubMirrors
	auto := GitHubDownloadCandidates(ghURL, "auto")
	expectedAuto := make([]string, 0, 1+len(DefaultGitHubMirrors))
	expectedAuto = append(expectedAuto, ghURL)
	for _, m := range DefaultGitHubMirrors {
		expectedAuto = append(expectedAuto, m+"/"+ghURL)
	}
	require.Equal(t, expectedAuto, auto)

	// gh-proxy: mirrors first, then direct
	proxyFirst := GitHubDownloadCandidates(ghURL, "gh-proxy")
	expectedProxy := make([]string, 0, 1+len(DefaultGitHubMirrors))
	for _, m := range DefaultGitHubMirrors {
		expectedProxy = append(expectedProxy, m+"/"+ghURL)
	}
	expectedProxy = append(expectedProxy, ghURL)
	require.Equal(t, expectedProxy, proxyFirst)

	// off: direct only
	require.Equal(t, []string{ghURL}, GitHubDownloadCandidates(ghURL, "off"))

	// custom explicit mirror
	custom := GitHubDownloadCandidates(ghURL, "https://hk.gh-proxy.org/")
	require.Equal(t, []string{
		"https://hk.gh-proxy.org/" + ghURL,
		ghURL,
	}, custom)

	// api.github.com and non-GitHub URLs must NEVER be rewritten
	apiURL := "https://api.github.com/repos/FFmpeg-Builds/FFmpeg-Builds/releases/tags/latest"
	require.Equal(t, []string{apiURL}, GitHubDownloadCandidates(apiURL, "gh-proxy"))
	privateURL := "https://files.example.com/ffmpeg.zip"
	require.Equal(t, []string{privateURL}, GitHubDownloadCandidates(privateURL, "gh-proxy"))
	loopURL := "http://127.0.0.1:9999/ffmpeg.zip"
	require.Equal(t, []string{loopURL}, GitHubDownloadCandidates(loopURL, "auto"))

	// Ensure URLHostForDisplay never leaks query/credentials.
	u, _ := url.Parse("https://user:pass@gh-proxy.com/secret?token=abc")
	require.Equal(t, "gh-proxy.com", URLHostForDisplay(u.String()))
}
