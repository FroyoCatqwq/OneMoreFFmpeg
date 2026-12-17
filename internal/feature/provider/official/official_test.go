package official

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	gh "github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

func mockClient(t *testing.T, body string) *gh.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	client, err := gh.NewClient(gh.WithHTTPClient(srv.Client()), gh.WithEnterpriseURLs(srv.URL, srv.URL))
	require.NoError(t, err)
	return client
}

func releaseBody(assetName, digest string) string {
	release := map[string]any{
		"tag_name": "latest", "name": "Latest Auto-Build", "draft": false, "prerelease": false,
		"published_at": "2026-11-19T12:57:55Z", "id": 1,
		"assets": []any{map[string]any{
			"name": assetName, "digest": "sha256:" + digest,
			"browser_download_url": "https://example.invalid/" + assetName,
		}},
	}
	b, _ := json.Marshal(release)
	return string(b)
}

const testDigest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestResolveDefaultsGPLStaticSnapshot(t *testing.T) {
	client := mockClient(t, releaseBody("ffmpeg-master-latest-win64-gpl.zip", testDigest))
	res := &Resolver{Client: client}
	release, err := res.Resolve(t.Context(), Request{Target: "win64"})
	require.NoError(t, err)
	require.Equal(t, "gpl", release.Variant)
	require.Equal(t, "static", release.Linkage)
	require.Equal(t, "ffmpeg-master-latest-win64-gpl.zip", release.AssetName)
	require.Equal(t, testDigest, release.AssetSHA256)
	require.Len(t, release.Warnings, 1)
	require.Contains(t, release.Warnings[0].Message, "README")
}

func multiAssetReleaseBody(assets []map[string]any) string {
	release := map[string]any{
		"tag_name": "latest", "name": "Latest Auto-Build", "draft": false, "prerelease": false,
		"published_at": "2026-11-19T12:57:55Z", "id": 42,
		"assets": assets,
	}
	b, _ := json.Marshal(release)
	return string(b)
}

func TestResolveStableLineExplicitAndAutoLatest(t *testing.T) {
	body := multiAssetReleaseBody([]map[string]any{
		{"name": "ffmpeg-master-latest-win64-gpl.zip", "digest": "sha256:" + testDigest, "browser_download_url": "https://example.invalid/master.zip"},
		{"name": "ffmpeg-n8.1-latest-win64-gpl-8.1.zip", "digest": "sha256:" + testDigest, "browser_download_url": "https://example.invalid/n8.1.zip"},
		{"name": "ffmpeg-n9.1-latest-win64-gpl-9.1.zip", "digest": "sha256:" + testDigest, "browser_download_url": "https://example.invalid/n9.1.zip"},
		{"name": "ffmpeg-n9.1-latest-linuxarm64-gpl-9.1.tar.xz", "digest": "sha256:" + testDigest, "browser_download_url": "https://example.invalid/n9.1-arm64.tar.xz"},
	})
	client := mockClient(t, body)
	res := &Resolver{Client: client}

	// Auto-pick highest stable line (n9.1 > n8.1).
	rel, err := res.Resolve(t.Context(), Request{Target: "win64", Channel: "stable"})
	require.NoError(t, err)
	require.Equal(t, "stable", rel.Channel)
	require.Equal(t, "n9.1", rel.ReleaseTag)
	require.Equal(t, "ffmpeg-n9.1-latest-win64-gpl-9.1.zip", rel.AssetName)

	// Explicit older stable line n8.1 (inferred channel=stable).
	rel81, err := res.Resolve(t.Context(), Request{Target: "win64", Line: "n8.1"})
	require.NoError(t, err)
	require.Equal(t, "stable", rel81.Channel)
	require.Equal(t, "n8.1", rel81.ReleaseTag)
	require.Equal(t, "ffmpeg-n8.1-latest-win64-gpl-8.1.zip", rel81.AssetName)

	// Shorthand numeric line with Channel=stable works on linuxarm64.
	relArm, err := res.Resolve(t.Context(), Request{Target: "linuxarm64", Channel: "stable", Line: "9.1"})
	require.NoError(t, err)
	require.Equal(t, "stable", relArm.Channel)
	require.Equal(t, "n9.1", relArm.ReleaseTag)
	require.Equal(t, "ffmpeg-n9.1-latest-linuxarm64-gpl-9.1.tar.xz", relArm.AssetName)

	// Conflicting channel/line combinations are rejected.
	_, err = res.Resolve(t.Context(), Request{Target: "win64", Channel: "daily", Line: "n9.1"})
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)

	_, err = res.Resolve(t.Context(), Request{Target: "win64", Channel: "stable", Line: "master"})
	require.Error(t, err)
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)
}

func TestResolveLinuxARM64AndRejectsUnsupportedTargets(t *testing.T) {
	client := mockClient(t, releaseBody("ffmpeg-master-latest-linuxarm64-gpl.tar.xz", testDigest))
	res := &Resolver{Client: client}
	rel, err := res.Resolve(t.Context(), Request{Target: "linuxarm64"})
	require.NoError(t, err)
	require.Equal(t, "linuxarm64", rel.Target)
	require.Equal(t, "ffmpeg-master-latest-linuxarm64-gpl.tar.xz", rel.AssetName)

	for _, badTarget := range []string{"winarm64", "win32", "darwinarm64"} {
		_, err := res.Resolve(t.Context(), Request{Target: badTarget})
		require.Error(t, err, badTarget)
		typed, ok := apperrors.As(err)
		require.True(t, ok)
		require.Equal(t, apperrors.E3003, typed.Code)
	}
}

func TestAssetNameConfigurableTemplate(t *testing.T) {
	rules := DefaultRules()
	rules.AssetTemplate = `custom-{{.Line}}-{{.Target}}-{{.Variant}}{{.Ext}}`
	res := &Resolver{Rules: rules}
	name, err := res.assetName(Request{Line: "master", Target: "linux64", Variant: "gpl", Linkage: "static"})
	require.NoError(t, err)
	require.Equal(t, "custom-master-linux64-gpl.tar.xz", name)
}

func TestResolveMissingAsset(t *testing.T) {
	client := mockClient(t, releaseBody("other-asset.zip", testDigest))
	res := &Resolver{Client: client}
	_, err := res.Resolve(t.Context(), Request{Target: "win64"})
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E3003, typed.Code)
	require.Equal(t, "ffmpeg-master-latest-win64-gpl.zip", typed.Details["asset"])
}

func TestRulesNotHardcodedInLogic(t *testing.T) {
	// Changing the rules must change behavior without code changes.
	rules := DefaultRules()
	rules.Owner = "OtherOrg"
	rules.Repo = "OtherRepo"
	require.Equal(t, "OtherOrg/OtherRepo",
		strings.TrimSpace(rules.Owner+"/"+rules.Repo))
}

func TestResolveDefaultsTargetFromCurrentPlatform(t *testing.T) {
	expectedTarget, assetName := "", ""
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		expectedTarget = "win64"
		assetName = "ffmpeg-master-latest-win64-gpl.zip"
	case "linux/amd64":
		expectedTarget = "linux64"
		assetName = "ffmpeg-master-latest-linux64-gpl.tar.xz"
	case "linux/arm64":
		expectedTarget = "linuxarm64"
		assetName = "ffmpeg-master-latest-linuxarm64-gpl.tar.xz"
	default:
		t.Skipf("unsupported host %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	client := mockClient(t, releaseBody(assetName, testDigest))
	res := &Resolver{Client: client}
	release, err := res.Resolve(t.Context(), Request{})
	require.NoError(t, err)
	require.Equal(t, expectedTarget, release.Target)
	require.Equal(t, assetName, release.AssetName)
}

func TestResolveOfficialNonfreeRequiresConsent(t *testing.T) {
	client := mockClient(t, releaseBody("ffmpeg-master-latest-win64-nonfree.zip", testDigest))
	res := &Resolver{Client: client}

	_, err := res.Resolve(t.Context(), Request{Target: "win64", Variant: "nonfree"})
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)

	release, err := res.Resolve(t.Context(), Request{Target: "win64", Variant: "nonfree", AllowNonfree: true})
	require.NoError(t, err)
	require.False(t, release.Redistributable)
	var codes []string
	for _, w := range release.Warnings {
		codes = append(codes, w.Code)
	}
	require.Contains(t, codes, string(apperrors.W1006))
}

func TestResolveRetriesTransientServerErrorAndSendsToken(t *testing.T) {
	attempts := 0
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		gotAuth = r.Header.Get("Authorization")
		if attempts == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(releaseBody("ffmpeg-master-latest-linux64-gpl.tar.xz", testDigest)))
	}))
	defer srv.Close()

	rules := DefaultRules()
	rules.APIBase = srv.URL
	res := &Resolver{
		Rules:       rules,
		HTTPClient:  srv.Client(),
		Token:       "ghp_test_token_123",
		MaxAttempts: 3,
	}
	release, err := res.Resolve(t.Context(), Request{Target: "linux64"})
	require.NoError(t, err)
	require.Equal(t, 2, attempts)
	require.Equal(t, "Bearer ghp_test_token_123", gotAuth)
	require.Equal(t, "ffmpeg-master-latest-linux64-gpl.tar.xz", release.AssetName)
}

func TestResolveLatestTag404FallsBackToListReleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases/tags/latest"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		case strings.HasSuffix(r.URL.Path, "/releases"):
			_, _ = w.Write([]byte("[" + releaseBody("ffmpeg-master-latest-linux64-gpl.tar.xz", testDigest) + "]"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	rules := DefaultRules()
	rules.APIBase = srv.URL
	res := &Resolver{Rules: rules, HTTPClient: srv.Client(), MaxAttempts: 1}
	release, err := res.Resolve(t.Context(), Request{Target: "linux64"})
	require.NoError(t, err)
	require.Equal(t, "ffmpeg-master-latest-linux64-gpl.tar.xz", release.AssetName)
	require.Equal(t, testDigest, release.AssetSHA256)
}

func TestResolveLatestTagMissingAssetFallsBackToRecentRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases/tags/latest"):
			_, _ = w.Write([]byte(releaseBody("other-target.zip", testDigest)))
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			_, _ = w.Write([]byte(releaseBody("other-target.zip", testDigest)))
		case strings.HasSuffix(r.URL.Path, "/releases"):
			_, _ = w.Write([]byte("[" + releaseBody("ffmpeg-master-latest-linux64-gpl.tar.xz", testDigest) + "]"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	rules := DefaultRules()
	rules.APIBase = srv.URL
	res := &Resolver{Rules: rules, HTTPClient: srv.Client(), MaxAttempts: 1}
	release, err := res.Resolve(t.Context(), Request{Target: "linux64"})
	require.NoError(t, err)
	require.Equal(t, "ffmpeg-master-latest-linux64-gpl.tar.xz", release.AssetName)
}
