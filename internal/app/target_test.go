package app_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestValidateHostInstallTargetFor(t *testing.T) {
	cases := []struct {
		name      string
		goos      string
		goarch    string
		target    string
		wantError bool
	}{
		{"linux amd64 accepts empty", "linux", "amd64", "", false},
		{"linux amd64 accepts linux64", "linux", "amd64", "linux64", false},
		{"linux amd64 accepts linux-amd64 alias", "linux", "amd64", "linux-amd64", false},
		{"linux amd64 rejects macos-arm64", "linux", "amd64", "macos-arm64", true},
		{"linux amd64 rejects win64", "linux", "amd64", "win64", true},
		{"linux amd64 rejects linuxarm64", "linux", "amd64", "linuxarm64", true},
		{"linux arm64 accepts linuxarm64", "linux", "arm64", "linuxarm64", false},
		{"linux arm64 accepts linux-arm64", "linux", "arm64", "linux-arm64", false},
		{"linux arm64 rejects linux64", "linux", "arm64", "linux64", true},
		{"linux arm64 rejects macos-arm64", "linux", "arm64", "macos-arm64", true},
		{"windows amd64 accepts win64", "windows", "amd64", "win64", false},
		{"windows amd64 rejects macos-arm64", "windows", "amd64", "macos-arm64", true},
		{"windows amd64 rejects linux64", "windows", "amd64", "linux64", true},
		{"darwin arm64 accepts macos-arm64", "darwin", "arm64", "macos-arm64", false},
		{"darwin arm64 accepts darwin-arm64 alias", "darwin", "arm64", "darwin-arm64", false},
		{"darwin arm64 rejects linux64", "darwin", "arm64", "linux64", true},
		{"darwin amd64 unsupported host", "darwin", "amd64", "macos-arm64", true},
		{"windows 386 unsupported host", "windows", "386", "win64", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := app.ValidateHostInstallTargetFor(tc.goos, tc.goarch, tc.target)
			if tc.wantError {
				require.Error(t, err)
				typed, ok := apperrors.As(err)
				require.True(t, ok)
				require.Equal(t, apperrors.E3003, typed.Code)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestValidateHostProviderFor(t *testing.T) {
	require.NoError(t, app.ValidateHostProviderFor("linux", "amd64", "official"))
	require.NoError(t, app.ValidateHostProviderFor("linux", "amd64", "martin-riedl"))
	require.NoError(t, app.ValidateHostProviderFor("linux", "arm64", "martin-riedl"))
	require.NoError(t, app.ValidateHostProviderFor("windows", "amd64", "official"))
	require.NoError(t, app.ValidateHostProviderFor("darwin", "arm64", "martin-riedl"))
	require.NoError(t, app.ValidateHostProviderFor("windows", "amd64", "my-custom"))

	err := app.ValidateHostProviderFor("windows", "amd64", "martin-riedl")
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E3003, typed.Code)

	err = app.ValidateHostProviderFor("darwin", "arm64", "official")
	require.Error(t, err)
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E3003, typed.Code)
}

func TestInstallAndUpgradeRejectForeignReleaseBeforeDownload(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	hostTarget, err := app.HostInstallTarget()
	require.NoError(t, err)
	foreignTarget := "macos-arm64"
	if hostTarget == "macos-arm64" {
		foreignTarget = "linux64"
	}

	rel := model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "martin-riedl",
		Repository:      "ffmpeg.martin-riedl.de",
		Channel:         "stable",
		ReleaseTag:      "9.1",
		ReleaseID:       "1795207104_9.1",
		PublishedAt:     "2026-11-20T20:38:24Z",
		AssetName:       "ffmpeg.zip",
		AssetURL:        srv.URL + "/ffmpeg.zip",
		AssetSHA256:     "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Variant:         "gpl",
		Linkage:         "static",
		Target:          foreignTarget,
		LicenseHint:     "gpl",
		Redistributable: true,
	}

	_, err = app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot:    t.TempDir(),
		DownloadDir: t.TempDir(),
		Release:     rel,
		Apply:       true,
	})
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E3003, typed.Code)
	require.Zero(t, hits, "foreign target must be rejected before any HTTP request")

	_, err = app.Upgrade(t.Context(), app.UpgradeRequest{
		DataRoot:    t.TempDir(),
		DownloadDir: t.TempDir(),
		Release:     rel,
		Apply:       true,
	})
	require.Error(t, err)
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E3003, typed.Code)
	require.Zero(t, hits, "foreign target upgrade must be rejected before any HTTP request")
}
