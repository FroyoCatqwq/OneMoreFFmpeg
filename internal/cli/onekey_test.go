package cli_test

import (
	"archive/tar"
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

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
	"github.com/ulikunitz/xz"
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

	target, err := app.HostInstallTarget()
	require.NoError(t, err)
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
	case "linux/arm64":
		expectedTarget = "linuxarm64"
		assetName = "ffmpeg-master-latest-linuxarm64-gpl.tar.xz"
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

	opts, stdout, stderr := testOptions("resolve", "--output-format", "json", "--detail", "full")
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

func currentPlatformAsset(t *testing.T) (target, assetName string) {
	t.Helper()
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "win64", "ffmpeg-master-latest-win64-gpl.zip"
	case "linux/amd64":
		return "linux64", "ffmpeg-master-latest-linux64-gpl.tar.xz"
	case "linux/arm64":
		return "linuxarm64", "ffmpeg-master-latest-linuxarm64-gpl.tar.xz"
	default:
		t.Skipf("unsupported host %s/%s", runtime.GOOS, runtime.GOARCH)
		return "", ""
	}
}

func buildPlatformArchiveBytes(t *testing.T, fake *testutil.FakeFFmpeg, assetName string) []byte {
	t.Helper()
	if strings.HasSuffix(assetName, ".zip") {
		_, archivePath := buildCLIReleaseAndArchive(t, fake)
		payload, err := os.ReadFile(archivePath)
		require.NoError(t, err)
		return payload
	}
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, assetName)
	f, err := os.Create(archivePath)
	require.NoError(t, err)
	// Use 256 MiB dictionary to match upstream FFmpeg-Builds Linux .tar.xz archives.
	xw, err := (xz.WriterConfig{DictCap: 256 << 20}).NewWriter(f)
	require.NoError(t, err)
	tw := tar.NewWriter(xw)
	for _, src := range []string{fake.FFmpegPath, fake.FFprobePath, fake.FFplayPath} {
		data, readErr := os.ReadFile(src)
		require.NoError(t, readErr)
		require.NoError(t, tw.WriteHeader(&tar.Header{
			Name: "ffmpeg-build/bin/" + filepath.Base(src),
			Mode: 0o755,
			Size: int64(len(data)),
		}))
		_, writeErr := tw.Write(data)
		require.NoError(t, writeErr)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, xw.Close())
	require.NoError(t, f.Close())
	payload, err := os.ReadFile(archivePath)
	require.NoError(t, err)
	return payload
}

func TestOneKeyOnlineFlowDownloadInstallForceNonfreeAndRollback(t *testing.T) {
	target, assetName := currentPlatformAsset(t)
	nonfreeAsset := strings.Replace(assetName, "-gpl.", "-nonfree.", 1)

	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	payload := buildPlatformArchiveBytes(t, fake, assetName)
	digest := checksum.SumHex(payload)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(payload)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		body, _ := json.Marshal(map[string]any{
			"tag_name":     "latest",
			"name":         "Latest Auto-Build",
			"draft":        false,
			"prerelease":   false,
			"published_at": "2026-12-07T00:00:00Z",
			"id":           1,
			"assets": []any{
				map[string]any{
					"name":                 assetName,
					"digest":               "sha256:" + digest,
					"browser_download_url": "http://" + r.Host + "/assets/" + assetName,
				},
				map[string]any{
					"name":                 nonfreeAsset,
					"digest":               "sha256:" + digest,
					"browser_download_url": "http://" + r.Host + "/assets/" + nonfreeAsset,
				},
			},
		})
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	dataRoot := t.TempDir()
	cfgTOML := fmt.Sprintf("schema = \"onemoreffmpeg.config/v1\"\n[network]\ngithub_api = %q\n", srv.URL)
	require.NoError(t, os.WriteFile(filepath.Join(dataRoot, "config.toml"), []byte(cfgTOML), 0o644))
	t.Setenv(paths.HomeEnv, dataRoot)

	// 1. Full online one-key-install-ffmpeg (resolve -> download -> extract -> install).
	opts, stdout, stderr := testOptions("one-key-install-ffmpeg", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())

	var installEnv struct {
		OK      bool              `json:"ok"`
		Command string            `json:"command"`
		Data    model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &installEnv))
	require.Equal(t, "one-key-install-ffmpeg", installEnv.Command)
	require.Equal(t, "official", installEnv.Data.Provider)
	require.False(t, installEnv.Data.DryRun)
	require.FileExists(t, filepath.Join(installEnv.Data.RootDir, "install.json"))
	_ = target

	// 2. Re-installing without --force succeeds idempotently with a reuse journal.
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String()+" "+stdout.String())
	var reuseEnv struct {
		OK   bool              `json:"ok"`
		Data model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &reuseEnv))
	require.True(t, reuseEnv.OK)
	require.Equal(t, installEnv.Data.InstallationID, reuseEnv.Data.InstallationID)
	require.NotEmpty(t, reuseEnv.Data.JournalID)
	require.FileExists(t, filepath.Join(installEnv.Data.RootDir, "install.json"))

	// 3. Re-installing with --force performs a fresh extract and new journal.
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--no-env", "--force", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String()+" "+stdout.String())
	var forceEnv struct {
		OK   bool              `json:"ok"`
		Data model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &forceEnv))
	require.True(t, forceEnv.OK)
	require.NotEmpty(t, forceEnv.Data.JournalID)
	require.NotEqual(t, reuseEnv.Data.JournalID, forceEnv.Data.JournalID)

	// 4. --variant nonfree without --allow-nonfree fails with E7001.
	opts, stdout, _ = testOptions("one-key-install-ffmpeg", "--variant", "nonfree", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	errObj := parseV2Error(t, stdout.Bytes())
	require.Equal(t, string(apperrors.E7001), errObj.Error.Code)

	// 5. --variant nonfree --allow-nonfree --force succeeds.
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--variant", "nonfree", "--allow-nonfree", "--force", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &installEnv))
	require.Equal(t, "nonfree", installEnv.Data.LicenseHint)

	// 6. one-key-uninstall-ffmpeg removes active current; journal rollback restores it.
	opts, stdout, stderr = testOptions("one-key-uninstall-ffmpeg", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var uninstallEnv struct {
		OK   bool                `json:"ok"`
		Data model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &uninstallEnv))
	require.True(t, uninstallEnv.Data.Applied)
	require.NotEmpty(t, uninstallEnv.Data.JournalID)

	opts, _, stderr = testOptions("journal", "rollback", "--journal", uninstallEnv.Data.JournalID, "--apply", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.DirExists(t, installEnv.Data.RootDir)

	// 7. uninstall --current dry-run & uninstall --installation-id --apply work seamlessly.
	opts, _, stderr = testOptions("uninstall", "--current", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())

	opts, stdout, stderr = testOptions("uninstall", "--installation-id", installEnv.Data.InstallationID, "--apply", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &uninstallEnv))
	require.True(t, uninstallEnv.Data.Applied)
	_, statErr := os.Stat(installEnv.Data.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestOneKeyAlreadyInstalledSkipsDownloadEvenWithoutCachedArchive(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	_, assetName := currentPlatformAsset(t)
	archiveBytes := buildPlatformArchiveBytes(t, fake, assetName)
	sha := checksum.SumHex(archiveBytes)

	assetDownloads := 0
	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/releases/tags/latest"):
			w.Header().Set("Content-Type", "application/json")
			body, _ := json.Marshal(map[string]any{
				"tag_name":     "latest",
				"name":         "Latest Auto-Build",
				"draft":        false,
				"prerelease":   false,
				"published_at": "2026-12-17T00:00:00Z",
				"id":           42,
				"assets": []any{map[string]any{
					"name":                 assetName,
					"digest":               "sha256:" + sha,
					"browser_download_url": srvURL + "/downloads/" + assetName,
				}},
			})
			_, _ = w.Write(body)
		case strings.HasPrefix(r.URL.Path, "/downloads/"):
			assetDownloads++
			_, _ = w.Write(archiveBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	dataRoot := t.TempDir()
	cfgTOML := fmt.Sprintf("schema = \"onemoreffmpeg.config/v1\"\n[network]\ngithub_api = %q\n", srv.URL)
	require.NoError(t, os.WriteFile(filepath.Join(dataRoot, "config.toml"), []byte(cfgTOML), 0o644))
	t.Setenv(paths.HomeEnv, dataRoot)

	// 1. Initial install downloads archive once.
	opts, stdout, stderr := testOptions("one-key-install-ffmpeg", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String()+" "+stdout.String())
	require.Equal(t, 1, assetDownloads)

	// Remove cached downloads to prove the second run skips downloading entirely.
	require.NoError(t, os.RemoveAll(filepath.Join(dataRoot, "downloads")))

	// 2. Re-running one-install skips download & reinstall and reports already_installed=true.
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String()+" "+stdout.String())
	require.Equal(t, 1, assetDownloads, "already-installed latest must not re-download the archive")

	var second struct {
		OK   bool              `json:"ok"`
		Data model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &second))
	require.True(t, second.OK)
	require.True(t, second.Data.AlreadyInstalled)
}
