package selfupdate

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListReleasesViaGoGitHubDoesNotSendAuthHeader(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "ghp_should_not_be_forwarded")
	t.Setenv("GH_TOKEN", "ghp_should_not_be_forwarded")

	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	opts := Options{
		Owner:       "FroyoCatqwq",
		Repo:        "OneMoreFFmpeg",
		GitHubAPI:   srv.URL,
		HTTPClient:  srv.Client(),
		MaxAttempts: 1,
	}
	rels, err := opts.listReleasesViaGoGitHub(t.Context())
	require.NoError(t, err)
	assert.Empty(t, rels)
	assert.Empty(t, gotAuth)
}

func TestListReleasesViaGoGitHubMapsRateLimitToE3006(t *testing.T) {
	resetAt := strconv.FormatInt(time.Now().Add(5*time.Minute).Unix(), 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Limit", "60")
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", resetAt)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	}))
	defer srv.Close()

	opts := Options{
		Owner:       "FroyoCatqwq",
		Repo:        "OneMoreFFmpeg",
		GitHubAPI:   srv.URL,
		HTTPClient:  srv.Client(),
		MaxAttempts: 1,
	}
	_, err := opts.listReleasesViaGoGitHub(t.Context())
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok, "expected structured AppError, got %v", err)
	assert.Equal(t, apperrors.E3006, typed.Code)
}
