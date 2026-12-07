package netpolicy_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	return u
}

func TestIsLoopbackHost(t *testing.T) {
	for _, host := range []string{"localhost", "LOCALHOST", "127.0.0.1", "127.0.0.2", "::1", "[::1]"} {
		require.True(t, netpolicy.IsLoopbackHost(host), host)
	}
	for _, host := range []string{"", "example.com", "10.0.0.1", "192.168.1.1", "localhost.example"} {
		require.False(t, netpolicy.IsLoopbackHost(host), host)
	}
}

func TestStrictVsCustomURLAcceptance(t *testing.T) {
	require.True(t, netpolicy.IsStrictURL("https://example.com/a"))
	require.True(t, netpolicy.IsStrictURL("http://localhost:8080/a"))
	require.True(t, netpolicy.IsStrictURL("http://127.0.0.2:9000/a"))
	require.True(t, netpolicy.IsStrictURL("http://[::1]:8080/a"))

	for _, bad := range []string{
		"http://example.com/a",
		"ftp://localhost/a",
		"ftp://example.com/a",
		"https://user:pass@example.com/a",
		"http://user@localhost/a",
		"https:///a",
		"",
	} {
		require.False(t, netpolicy.IsStrictURL(bad), bad)
	}

	require.True(t, netpolicy.IsCustomURL("http://mirror.internal/a"))
	require.True(t, netpolicy.IsCustomURL("HTTPS://example.com/a"))
	for _, bad := range []string{
		"ftp://example.com/a",
		"ftp://localhost/a",
		"https://user:pass@example.com/a",
		"http:///a",
		"",
	} {
		require.False(t, netpolicy.IsCustomURL(bad), bad)
	}
}

func TestZeroValueRedirectPolicyFailsClosed(t *testing.T) {
	var p netpolicy.RedirectPolicy
	req, err := http.NewRequest(http.MethodGet, "https://example.com/next", nil)
	require.NoError(t, err)
	err = p.Check(req, nil)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E9001, typed.Code)
}

func TestRedirectPolicyHandlesNilRequestSafely(t *testing.T) {
	p := netpolicy.NewStrictRedirectPolicy(netpolicy.RedirectOptions{MaxRedirects: 5})
	require.NotPanics(t, func() {
		require.Error(t, p.Check(nil, nil))
		require.Error(t, p.Check(&http.Request{}, nil))
	})
}

func TestStrictRedirectRejectsNonHTTPSchemeOnLocalhost(t *testing.T) {
	p := netpolicy.NewStrictRedirectPolicy(netpolicy.RedirectOptions{MaxRedirects: 5})
	req := &http.Request{URL: mustURL(t, "ftp://localhost/file")}
	err := p.Check(req, nil)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E3008, typed.Code)
}

func TestRedirectChainCatchesHTTPToHTTPSToHTTPDowngrade(t *testing.T) {
	p := netpolicy.NewCustomRedirectPolicy(netpolicy.RedirectOptions{
		MaxRedirects:       5,
		RequireStickyHTTPS: true,
	})
	req := &http.Request{URL: mustURL(t, "http://cdn.example.com/file")}
	via := []*http.Request{
		{URL: mustURL(t, "http://mirror.example.com/start")},
		{URL: mustURL(t, "https://cdn.example.com/mid")},
	}
	err := p.Check(req, via)
	require.Error(t, err)
	require.Contains(t, err.Error(), "downgrade")
}

func TestRedirectMaxHopsBoundary(t *testing.T) {
	runCases := func(max int, shouldPassAt, shouldFailAt int) {
		t.Helper()
		p := netpolicy.NewCustomRedirectPolicy(netpolicy.RedirectOptions{MaxRedirects: max})
		req := &http.Request{URL: mustURL(t, "https://example.com/next")}
		if shouldPassAt > 0 {
			via := make([]*http.Request, shouldPassAt)
			require.NoError(t, p.Check(req, via), "max=%d via=%d", max, shouldPassAt)
		}
		via := make([]*http.Request, shouldFailAt)
		err := p.Check(req, via)
		typed, ok := apperrors.As(err)
		require.True(t, ok)
		require.Equal(t, apperrors.E3007, typed.Code, "max=%d via=%d", max, shouldFailAt)
	}

	runCases(0, 0, 1)
	runCases(1, 1, 2)
	runCases(5, 5, 6)
}

func TestRedirectRevalidatesURLAfterCallbackAndPreservesErrUseLastResponse(t *testing.T) {
	p := netpolicy.NewStrictRedirectPolicy(netpolicy.RedirectOptions{
		MaxRedirects: 5,
		Callback: func(req *http.Request, via []*http.Request) error {
			req.URL = mustURL(t, "http://evil.example/hijacked")
			return nil
		},
	})
	req := &http.Request{URL: mustURL(t, "https://safe.example/ok")}
	err := p.Check(req, nil)
	require.Error(t, err)

	pStop := netpolicy.NewStrictRedirectPolicy(netpolicy.RedirectOptions{
		MaxRedirects: 5,
		Callback: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
	err = pStop.Check(&http.Request{URL: mustURL(t, "https://safe.example/ok")}, nil)
	require.ErrorIs(t, err, http.ErrUseLastResponse)
}

func TestFetchLimitedBoundsResponseAndPreservesClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/big" {
			_, _ = w.Write([]byte(strings.Repeat("x", 128)))
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	client := srv.Client()
	origCheck := client.CheckRedirect

	body, err := netpolicy.FetchLimited(context.Background(), srv.URL+"/ok", netpolicy.FetchOptions{
		Client:   client,
		MaxBytes: 64,
	})
	require.NoError(t, err)
	require.Equal(t, []byte("ok"), body)
	require.Nil(t, origCheck)
	require.Nil(t, client.CheckRedirect, "FetchLimited must not mutate caller client")

	_, err = netpolicy.FetchLimited(context.Background(), srv.URL+"/big", netpolicy.FetchOptions{
		Client:   client,
		MaxBytes: 64,
	})
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E4004, typed.Code)
}
