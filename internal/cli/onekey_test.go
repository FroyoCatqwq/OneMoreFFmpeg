package cli_test

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func buildCLIReleaseAndArchive(t *testing.T, fake *testutil.FakeFFmpeg) (releaseFile, archivePath string) {
	t.Helper()
	workDir := t.TempDir()
	archivePath = filepath.Join(workDir, "ffmpeg-onekey.zip")
	f, err := os.Create(archivePath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	for _, src := range []string{fake.FFmpegPath, fake.FFprobePath, fake.FFplayPath} {
		data, readErr := os.ReadFile(src)
		require.NoError(t, readErr)
		w, createErr := zw.Create("ffmpeg-build/bin/" + filepath.Base(src))
		require.NoError(t, createErr)
		_, writeErr := w.Write(data)
		require.NoError(t, writeErr)
	}
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	payload, err := os.ReadFile(archivePath)
	require.NoError(t, err)
	sha := checksum.SumHex(payload)

	target := "linux64"
	if runtime.GOOS == "windows" {
		target = "win64"
	}
	release := model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "custom",
		Repository:      "custom",
		Channel:         "daily",
		ReleaseTag:      "direct-" + sha[:12],
		ReleaseID:       sha[:12],
		PublishedAt:     "2026-12-07T00:00:00Z",
		AssetName:       "ffmpeg-onekey.zip",
		AssetURL:        "https://example.invalid/ffmpeg-onekey.zip",
		AssetSHA256:     sha,
		Variant:         "gpl",
		Linkage:         "static",
		Target:          target,
		LicenseHint:     "gpl",
		Redistributable: true,
	}
	raw, err := json.MarshalIndent(release, "", "  ")
	require.NoError(t, err)
	releaseFile = filepath.Join(workDir, "release.json")
	require.NoError(t, os.WriteFile(releaseFile, raw, 0o644))
	return releaseFile, archivePath
}

func setVersionEnv(t *testing.T, fake *testutil.FakeFFmpeg) {
	t.Helper()
	for _, pair := range fake.VersionEnv("n9.0.2", "n9.0.2", "n9.0.2") {
		if key, value, ok := strings.Cut(pair, "="); ok {
			t.Setenv(key, value)
		}
	}
}

func TestResolveWithoutTargetDefaultsPlatformAndSucceeds(t *testing.T) {
	expectedTarget, assetName := "", ""
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		expectedTarget = "win64"
		assetName = "ffmpeg-master-latest-win64-gpl.zip"
	case "linux/amd64":
		expectedTarget = "linux64"
		assetName = "ffmpeg-master-latest-linux64-gpl.tar.xz"
	default:
		t.Skipf("unsupported host %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body, _ := json.Marshal(map[string]any{
			"tag_name":     "latest",
			"name":         "Latest Auto-Build",
			"draft":        false,
			"prerelease":   false,
			"published_at": "2026-12-07T00:00:00Z",
			"id":           1,
			"assets": []any{map[string]any{
				"name":                 assetName,
				"digest":               "sha256:" + digest,
				"browser_download_url": "https://example.invalid/" + assetName,
			}},
		})
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	dataRoot := t.TempDir()
	cfgTOML := fmt.Sprintf("schema = \"onemoreffmpeg.config/v1\"\n[network]\ngithub_api = %q\n", srv.URL)
	require.NoError(t, os.WriteFile(filepath.Join(dataRoot, "config.toml"), []byte(cfgTOML), 0o644))
	t.Setenv(paths.HomeEnv, dataRoot)

	opts, stdout, stderr := testOptions("resolve", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())

	var result struct {
		Schema  string        `json:"schema"`
		OK      bool          `json:"ok"`
		Command string        `json:"command"`
		Data    model.Release `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
	require.True(t, result.OK)
	require.Equal(t, "resolve", result.Command)
	require.Equal(t, expectedTarget, result.Data.Target)
	require.Equal(t, assetName, result.Data.AssetName)
}

func TestOneKeyInstallAndUninstallCommands(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	releaseFile, archivePath := buildCLIReleaseAndArchive(t, fake)

	// Dry-run one-key install does not create files.
	opts, stdout, stderr := testOptions("one-key-install-ffmpeg", "--no-env", "--release", releaseFile, "--artifact", archivePath, "--dry-run", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var installEnv struct {
		OK      bool              `json:"ok"`
		Command string            `json:"command"`
		Data    model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &installEnv))
	require.Equal(t, "one-key-install-ffmpeg", installEnv.Command)
	require.True(t, installEnv.Data.DryRun)
	_, statErr := os.Stat(installEnv.Data.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Real one-key install (applies by default).
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--no-env", "--release", releaseFile, "--artifact", archivePath, "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &installEnv))
	require.True(t, installEnv.OK)
	require.False(t, installEnv.Data.DryRun)
	require.FileExists(t, filepath.Join(installEnv.Data.RootDir, "install.json"))

	// Dry-run one-key uninstall finds installed root automatically.
	opts, stdout, stderr = testOptions("one-key-uninstall-ffmpeg", "--no-env", "--dry-run", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var uninstallEnv struct {
		OK      bool                `json:"ok"`
		Command string              `json:"command"`
		Data    model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &uninstallEnv))
	require.Equal(t, "one-key-uninstall-ffmpeg", uninstallEnv.Command)
	require.True(t, uninstallEnv.Data.DryRun)
	require.False(t, uninstallEnv.Data.Applied)
	require.Equal(t, installEnv.Data.RootDir, uninstallEnv.Data.RootDir)

	// Real one-key uninstall removes it.
	opts, stdout, stderr = testOptions("one-key-uninstall-ffmpeg", "--no-env", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &uninstallEnv))
	require.True(t, uninstallEnv.OK)
	require.False(t, uninstallEnv.Data.DryRun)
	require.True(t, uninstallEnv.Data.Applied)
	_, statErr = os.Stat(installEnv.Data.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Running one-key-uninstall-ffmpeg again fails cleanly with E1002.
	opts, stdout, _ = testOptions("one-key-uninstall-ffmpeg", "--no-env", "--json")
	require.Equal(t, 1, appcli.Run(t.Context(), opts))
	var errObj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.False(t, errObj.OK)
	require.Equal(t, string(apperrors.E1002), errObj.Code)
}

func TestOneKeyInstallAndUninstallWithUnixEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shim test runs on Unix")
	}
	t.Setenv("HOME", t.TempDir())
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	releaseFile, archivePath := buildCLIReleaseAndArchive(t, fake)

	opts, _, stderr := testOptions("one-key-install-ffmpeg", "--release", releaseFile, "--artifact", archivePath, "--no-shell-rc", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	shim := filepath.Join(os.Getenv("HOME"), ".local", "bin", "ffmpeg")
	require.FileExists(t, shim)

	opts, _, stderr = testOptions("one-key-uninstall-ffmpeg", "--no-shell-rc", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	_, err := os.Stat(shim)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.True(t, strings.HasPrefix(shim, os.Getenv("HOME")))
}
