package download_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/download"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

func withTestDefaultMirrors(t *testing.T, mirrors ...string) {
	t.Helper()
	prev := netpolicy.DefaultGitHubMirrors
	netpolicy.DefaultGitHubMirrors = mirrors
	t.Cleanup(func() { netpolicy.DefaultGitHubMirrors = prev })
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestFetchFallsBackToGHProxyOnDirectFailure(t *testing.T) {
	withTestDefaultMirrors(t, "https://gh-proxy.com", "https://gh-proxy.org")
	payload := []byte("real-ffmpeg-tarball-bytes")
	sha := shaOf(payload)
	ghURL := "https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/" + assetName

	var seen []string
	var warnings []string
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			seen = append(seen, r.URL.String())
			if r.URL.Host == "github.com" {
				return &http.Response{
					StatusCode: http.StatusBadGateway,
					Body:       io.NopCloser(strings.NewReader("upstream unavailable")),
					Header:     make(http.Header),
				}, nil
			}
			if r.URL.Host == "gh-proxy.com" && strings.Contains(r.URL.String(), ghURL) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: int64(len(payload)),
					Body:          io.NopCloser(bytes.NewReader(payload)),
					Header:        make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("not found")),
				Header:     make(http.Header),
			}, nil
		}),
	}

	dl, err := download.New(download.Options{
		Dir:          t.TempDir(),
		MaxBytes:     1 << 20,
		GitHubMirror: "auto",
		HTTPClient:   client,
		Warn:         func(msg string) { warnings = append(warnings, msg) },
	})
	require.NoError(t, err)

	release := model.Release{
		Schema:      model.ReleaseSchema,
		Provider:    "official",
		ReleaseTag:  "latest",
		AssetName:   assetName,
		AssetURL:    ghURL,
		AssetSHA256: sha,
	}
	art, err := dl.Fetch(t.Context(), release)
	require.NoError(t, err)
	require.True(t, art.Verified)
	require.Equal(t, []string{ghURL, "https://gh-proxy.com/" + ghURL}, seen)
	require.True(t, strings.Contains(strings.Join(warnings, "\n"), "falling back to gh-proxy.com"))
}

func TestFetchGHProxyFirstFallsBackOnCorruptMirrorBody(t *testing.T) {
	withTestDefaultMirrors(t, "https://gh-proxy.com", "https://gh-proxy.org")
	payload := []byte("verified-ffmpeg-archive")
	sha := shaOf(payload)
	ghURL := "https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/" + assetName

	var seen []string
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			seen = append(seen, r.URL.Host)
			if r.URL.Host == "gh-proxy.com" {
				// Simulate a mirror returning a wrong/HTML payload with HTTP 200.
				// SHA-256 verification must reject it and try the next candidate.
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: 10,
					Body:          io.NopCloser(strings.NewReader("<html>bad!")),
					Header:        make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: int64(len(payload)),
				Body:          io.NopCloser(bytes.NewReader(payload)),
				Header:        make(http.Header),
			}, nil
		}),
	}

	dl, err := download.New(download.Options{
		Dir:          t.TempDir(),
		MaxBytes:     1 << 20,
		GitHubMirror: "gh-proxy",
		HTTPClient:   client,
	})
	require.NoError(t, err)

	art, err := dl.Fetch(t.Context(), model.Release{
		Schema:      model.ReleaseSchema,
		Provider:    "official",
		ReleaseTag:  "latest",
		AssetName:   assetName,
		AssetURL:    ghURL,
		AssetSHA256: sha,
	})
	require.NoError(t, err)
	require.True(t, art.Verified)
	require.Equal(t, []string{"gh-proxy.com", "gh-proxy.org"}, seen)
}

func TestFetchUsesExplicitHTTPProxy(t *testing.T) {
	payload := []byte("proxied-ffmpeg-payload")
	sha := shaOf(payload)

	proxyHits := 0
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits++
		require.Contains(t, r.RequestURI, "http://example.invalid/ffmpeg.zip")
		_, _ = w.Write(payload)
	}))
	defer proxySrv.Close()

	dl, err := download.New(download.Options{
		Dir:          t.TempDir(),
		MaxBytes:     1 << 20,
		Proxy:        proxySrv.URL,
		GitHubMirror: "off",
	})
	require.NoError(t, err)

	art, err := dl.Fetch(t.Context(), model.Release{
		Schema:      model.ReleaseSchema,
		Provider:    "custom",
		ReleaseTag:  "v1",
		AssetName:   assetName,
		AssetURL:    "http://example.invalid/ffmpeg.zip",
		AssetSHA256: sha,
	})
	require.NoError(t, err)
	require.True(t, art.Verified)
	require.Equal(t, 1, proxyHits)
}

func TestNewRejectsInvalidProxyAndMirror(t *testing.T) {
	_, err := download.New(download.Options{Dir: t.TempDir(), Proxy: "ftp://127.0.0.1:21"})
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7005, typed.Code)

	_, err = download.New(download.Options{Dir: t.TempDir(), GitHubMirror: "http://insecure.example"})
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7005, typed.Code)
}
