package martinriedl

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

const (
	shaFFmpeg  = "1111111111111111111111111111111111111111111111111111111111111111"
	shaFFprobe = "2222222222222222222222222222222222222222222222222222222222222222"
	shaFFplay  = "3333333333333333333333333333333333333333333333333333333333333333"
)

func newMockMartinRiedl(t *testing.T, opts struct {
	macosReleaseRedirect404 bool
	omitFFplay              bool
}) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect/latest/macos/arm64/snapshot/ffmpeg.zip":
			w.Header().Set("Location", "/download/macos/arm64/1797088830_N-129895-g2e35c08f41/ffmpeg.zip")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case "/redirect/latest/macos/arm64/release/ffmpeg.zip":
			if opts.macosReleaseRedirect404 {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Location", "/download/macos/arm64/1795207104_9.1/ffmpeg.zip")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case "/redirect/latest/linux/amd64/release/ffmpeg.zip":
			w.Header().Set("Location", "/download/linux/amd64/1795205506_9.1/ffmpeg.zip")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case "/redirect/latest/linux/arm64/snapshot/ffmpeg.zip":
			w.Header().Set("Location", "/download/linux/arm64/1797088800_N-129895-g2e35c08f41/ffmpeg.zip")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case "/info/history/macos/arm64/release":
			_, _ = fmt.Fprint(w, `<table><tbody>
				<tr><td><a href="/info/detail/macos/arm64/1795207104_9.1">9.1</a></td></tr>
				<tr><td><a href="/info/detail/macos/arm64/1789931890_9.0.2">9.0.2</a></td></tr>
			</tbody></table>`)
		case "/download/macos/arm64/1797088830_N-129895-g2e35c08f41/versions.txt",
			"/download/macos/arm64/1795207104_9.1/versions.txt",
			"/download/macos/arm64/1789931890_9.0.2/versions.txt":
			_, _ = fmt.Fprint(w, "ffmpeg version 9.1\nconfiguration: --enable-version3 --enable-gpl --enable-openssl\n")
		case "/download/linux/amd64/1795205506_9.1/versions.txt",
			"/download/linux/arm64/1797088800_N-129895-g2e35c08f41/versions.txt":
			_, _ = fmt.Fprint(w, "ffmpeg version 9.1\nconfiguration: --enable-nonfree --enable-version3 --enable-gpl --enable-decklink\n")
		default:
			if strings.HasSuffix(r.URL.Path, "/ffmpeg.zip.sha256") {
				_, _ = fmt.Fprintf(w, "%s  ffmpeg.zip\n", shaFFmpeg)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/ffprobe.zip.sha256") {
				_, _ = fmt.Fprintf(w, "%s  ffprobe.zip\n", shaFFprobe)
				return
			}
			if strings.HasSuffix(r.URL.Path, "/ffplay.zip.sha256") {
				if opts.omitFFplay {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_, _ = fmt.Fprintf(w, "%s  ffplay.zip\n", shaFFplay)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestResolveMacOSSnapshotGPLWithCompanions(t *testing.T) {
	srv := newMockMartinRiedl(t, struct {
		macosReleaseRedirect404 bool
		omitFFplay              bool
	}{})
	res := &Resolver{BaseURL: srv.URL, HTTPClient: srv.Client(), MaxAttempts: 1}
	rel, err := res.Resolve(t.Context(), Request{Target: "macos-arm64", Channel: "daily"})
	require.NoError(t, err)
	require.Equal(t, ProviderID, rel.Provider)
	require.Equal(t, "daily", rel.Channel)
	require.Equal(t, "N-129895-g2e35c08f41", rel.ReleaseTag)
	require.Equal(t, "1797088830_N-129895-g2e35c08f41", rel.ReleaseID)
	require.Equal(t, "gpl", rel.Variant)
	require.Equal(t, "gpl", rel.LicenseHint)
	require.True(t, rel.Redistributable)
	require.Equal(t, "ffmpeg.zip", rel.AssetName)
	require.Equal(t, shaFFmpeg, rel.AssetSHA256)
	require.Len(t, rel.CompanionAssets, 2)
	require.Equal(t, "ffprobe", rel.CompanionAssets[0].Name)
	require.Equal(t, shaFFprobe, rel.CompanionAssets[0].AssetSHA256)
	require.Equal(t, "ffplay", rel.CompanionAssets[1].Name)
	require.Equal(t, shaFFplay, rel.CompanionAssets[1].AssetSHA256)
}

func TestResolveMacOSRelease404RedirectFallsBackToHistory(t *testing.T) {
	srv := newMockMartinRiedl(t, struct {
		macosReleaseRedirect404 bool
		omitFFplay              bool
	}{macosReleaseRedirect404: true, omitFFplay: true})
	res := &Resolver{BaseURL: srv.URL, HTTPClient: srv.Client(), MaxAttempts: 1}

	rel, err := res.Resolve(t.Context(), Request{Target: "macos-arm64", Channel: "stable"})
	require.NoError(t, err)
	require.Equal(t, "stable", rel.Channel)
	require.Equal(t, "9.1", rel.ReleaseTag)
	require.Equal(t, "1795207104_9.1", rel.ReleaseID)
	require.Len(t, rel.CompanionAssets, 1, "missing ffplay.zip.sha256 must be tolerated")
	require.Equal(t, "ffprobe", rel.CompanionAssets[0].Name)

	// Explicit older line via n9.0 prefix matches 9.0.2 from history.
	relOld, err := res.Resolve(t.Context(), Request{Target: "macos-arm64", Line: "n9.0"})
	require.NoError(t, err)
	require.Equal(t, "stable", relOld.Channel)
	require.Equal(t, "9.0.2", relOld.ReleaseTag)
}

func TestResolveLinuxRequiresAllowNonfreeAndEmitsW1006(t *testing.T) {
	srv := newMockMartinRiedl(t, struct {
		macosReleaseRedirect404 bool
		omitFFplay              bool
	}{})
	res := &Resolver{BaseURL: srv.URL, HTTPClient: srv.Client(), MaxAttempts: 1}

	_, err := res.Resolve(t.Context(), Request{Target: "linux64", Channel: "stable"})
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)

	rel, err := res.Resolve(t.Context(), Request{Target: "linux64", Channel: "stable", AllowNonfree: true})
	require.NoError(t, err)
	require.Equal(t, "nonfree", rel.Variant)
	require.Equal(t, "nonfree", rel.LicenseHint)
	require.False(t, rel.Redistributable)
	var codes []string
	for _, w := range rel.Warnings {
		codes = append(codes, w.Code)
	}
	require.Contains(t, codes, string(apperrors.W1006))

	// Also verify linuxarm64 daily snapshot.
	relArm, err := res.Resolve(t.Context(), Request{Target: "linuxarm64", Channel: "daily", AllowNonfree: true})
	require.NoError(t, err)
	require.Equal(t, "linuxarm64", relArm.Target)
	require.Equal(t, "daily", relArm.Channel)
	require.False(t, relArm.Redistributable)
}

func TestResolveRejectsInvalidCombinations(t *testing.T) {
	res := &Resolver{BaseURL: "https://example.invalid"}
	cases := []struct {
		name string
		req  Request
		code apperrors.Code
	}{
		{"win64 unsupported", Request{Target: "win64"}, apperrors.E3003},
		{"shared linkage unsupported", Request{Target: "macos-arm64", Linkage: "shared"}, apperrors.E3003},
		{"lgpl variant unsupported", Request{Target: "macos-arm64", Variant: "lgpl"}, apperrors.E3003},
		{"daily + stable line conflict", Request{Target: "macos-arm64", Channel: "daily", Line: "n9.1"}, apperrors.E7001},
		{"stable + master line conflict", Request{Target: "macos-arm64", Channel: "stable", Line: "master"}, apperrors.E7001},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := res.Resolve(t.Context(), tc.req)
			require.Error(t, err)
			typed, ok := apperrors.As(err)
			require.True(t, ok)
			require.Equal(t, tc.code, typed.Code)
		})
	}
}
