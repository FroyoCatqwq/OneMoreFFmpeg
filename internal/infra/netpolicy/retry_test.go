package netpolicy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

func TestWrapRetryClientRetriesTransientGET(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		if n < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	client := WrapRetryClient(srv.Client(), RetryOptions{
		MaxAttempts: 3,
		WaitMin:     5 * time.Millisecond,
		WaitMax:     10 * time.Millisecond,
	})
	body, err := FetchLimited(t.Context(), srv.URL, FetchOptions{
		Client:      client,
		MaxAttempts: 1, // already wrapped
	})
	require.NoError(t, err)
	require.Equal(t, "recovered", string(body))
	require.Equal(t, int32(3), hits.Load())
}

func TestWrapRetryClientDoesNotRetry404POSTOrPolicyErrors(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/post":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	base := *srv.Client()
	base.CheckRedirect = NewCustomRedirectPolicy(RedirectOptions{
		MaxRedirects:         1,
		RedirectLimitCode:    apperrors.E4003,
		RedirectLimitMessage: "redirect limit exceeded",
	}).Check

	client := WrapRetryClient(&base, RetryOptions{
		MaxAttempts: 3,
		WaitMin:     5 * time.Millisecond,
		WaitMax:     10 * time.Millisecond,
	})

	// 404 is not retried.
	hits.Store(0)
	resp, err := client.Get(srv.URL + "/missing")
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	require.Equal(t, int32(1), hits.Load())

	// Non-idempotent POST is not retried even on 503.
	hits.Store(0)
	resp, err = client.Post(srv.URL+"/post", "text/plain", nil)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	require.Equal(t, int32(1), hits.Load())

	// Redirect policy domain error fails immediately without retry.
	hits.Store(0)
	_, err = client.Get(srv.URL + "/loop")
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E4003, typed.Code)
	require.Equal(t, int32(2), hits.Load()) // initial + 1 allowed hop, then rejected

	// Exhausted 500 preserves status code via PassthroughErrorHandler.
	hits.Store(0)
	resp, err = client.Get(srv.URL + "/boom")
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusInternalServerError, resp.StatusCode)
	require.Equal(t, int32(3), hits.Load())

	// Context cancellation stops immediately.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/boom", nil)
	require.NoError(t, err)
	_, err = client.Do(req)
	require.Error(t, err)
}
