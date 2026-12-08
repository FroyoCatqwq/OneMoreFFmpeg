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

	"github.com/stretchr/testify/require"
	"github.com/ulikunitz/xz"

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

func currentPlatformAsset(t *testing.T) (target, assetName string) {
	t.Helper()
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "win64", "ffmpeg-master-latest-win64-gpl.zip"
	case "linux/amd64":
		return "linux64", "ffmpeg-master-latest-linux64-gpl.tar.xz"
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
	opts, stdout, stderr := testOptions("one-key-install-ffmpeg", "--no-env", "--json")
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
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--no-env", "--json")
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
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--no-env", "--force", "--json")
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
	var errObj model.ErrorObject
	opts, stdout, _ = testOptions("one-key-install-ffmpeg", "--variant", "nonfree", "--no-env", "--json")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7001), errObj.Code)

	// 5. --variant nonfree --allow-nonfree --force succeeds.
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--variant", "nonfree", "--allow-nonfree", "--force", "--no-env", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &installEnv))
	require.Equal(t, "nonfree", installEnv.Data.LicenseHint)

	// 6. one-key-uninstall-ffmpeg removes active current; journal rollback restores it.
	opts, stdout, stderr = testOptions("one-key-uninstall-ffmpeg", "--no-env", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var uninstallEnv struct {
		OK   bool                `json:"ok"`
		Data model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &uninstallEnv))
	require.True(t, uninstallEnv.Data.Applied)
	require.NotEmpty(t, uninstallEnv.Data.JournalID)

	opts, _, stderr = testOptions("journal", "rollback", "--journal", uninstallEnv.Data.JournalID, "--apply", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.DirExists(t, installEnv.Data.RootDir)

	// 7. uninstall --current dry-run & uninstall --installation-id --apply work seamlessly.
	opts, _, stderr = testOptions("uninstall", "--current", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())

	opts, stdout, stderr = testOptions("uninstall", "--installation-id", installEnv.Data.InstallationID, "--apply", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &uninstallEnv))
	require.True(t, uninstallEnv.Data.Applied)
	_, statErr := os.Stat(installEnv.Data.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestOneKeyFlagValidationAndHumanOutput(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	releaseFile, archivePath := buildCLIReleaseAndArchive(t, fake)

	// Extra positional arguments rejected on both one-key commands.
	for _, cmdName := range []string{"one-key-install-ffmpeg", "one-key-uninstall-ffmpeg"} {
		opts, stdout, _ := testOptions(cmdName, "unexpected-arg", "--json")
		require.Equal(t, 2, appcli.Run(t.Context(), opts), cmdName)
		var errObj model.ErrorObject
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
		require.Equal(t, string(apperrors.E7001), errObj.Code)

		// --help exits 0 and no longer labels [experimental].
		opts, outBuf, _ := testOptions(cmdName, "--help")
		require.Equal(t, 0, appcli.Run(t.Context(), opts), cmdName)
		require.NotContains(t, strings.ToLower(outBuf.String()), "experimental")
	}

	// Conflicting --release + --provider -> E1001.
	opts, stdout, _ := testOptions("one-key-install-ffmpeg", "--release", releaseFile, "--provider", "official", "--json")
	require.Equal(t, 1, appcli.Run(t.Context(), opts))
	var errObj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E1001), errObj.Code)

	// Invalid --proxy and --github-mirror rejected with E7005.
	opts, stdout, _ = testOptions("one-install", "--proxy", "ftp://127.0.0.1:21", "--release", releaseFile, "--artifact", archivePath, "--dry-run", "--json")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7005), errObj.Code)

	opts, stdout, _ = testOptions("one-install", "--github-mirror", "http://bad.example", "--release", releaseFile, "--artifact", archivePath, "--dry-run", "--json")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7005), errObj.Code)

	// Conflicting --root + --installation-id on one-key-uninstall-ffmpeg -> E7001.
	opts, stdout, _ = testOptions("one-uninstall", "--root", dataRoot, "--installation-id", "inst-0000000000000000", "--no-env", "--json")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7001), errObj.Code)

	// Conflicting uninstall locators -> E7001.
	opts, stdout, _ = testOptions("uninstall", "--current", "--root", dataRoot, "--json")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7001), errObj.Code)

	// Human-mode output check (no --json) for one-key install & uninstall, including --emit-trio-lock.
	opts, humanOut, humanErr := testOptions("one-key-install-ffmpeg", "--no-env", "--emit-trio-lock", "--release", releaseFile, "--artifact", archivePath)
	require.Equal(t, 0, appcli.Run(t.Context(), opts), humanErr.String())
	require.NotContains(t, strings.ToLower(humanOut.String()), "experimental")
	require.Contains(t, humanOut.String(), "installation: inst-")
	require.Contains(t, humanOut.String(), "env: skipped (--no-env)")

	opts, humanOut, humanErr = testOptions("one-key-uninstall-ffmpeg", "--no-env")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), humanErr.String())
	require.NotContains(t, strings.ToLower(humanOut.String()), "experimental")
	require.Contains(t, humanOut.String(), "quarantined ")

	// Aliases `one-install` and `one-uninstall` work and emit canonical JSON command names.
	opts, aliasOut, aliasErr := testOptions("one-install", "--no-env", "--emit-trio-lock", "--release", releaseFile, "--artifact", archivePath, "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), aliasErr.String())
	var installEnv struct {
		OK      bool              `json:"ok"`
		Command string            `json:"command"`
		Data    model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(aliasOut.Bytes(), &installEnv))
	require.True(t, installEnv.OK)
	require.Equal(t, "one-key-install-ffmpeg", installEnv.Command)
	require.NotEmpty(t, installEnv.Data.LockPath)
	require.FileExists(t, installEnv.Data.LockPath)

	opts, aliasOut, aliasErr = testOptions("one-uninstall", "--installation-id", installEnv.Data.InstallationID, "--no-env", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), aliasErr.String())
	var uninstallEnv struct {
		OK      bool                `json:"ok"`
		Command string              `json:"command"`
		Data    model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(aliasOut.Bytes(), &uninstallEnv))
	require.True(t, uninstallEnv.OK)
	require.Equal(t, "one-key-uninstall-ffmpeg", uninstallEnv.Command)
	require.True(t, uninstallEnv.Data.Applied)
}

func TestUninstallUnsetEnvAndDryRun(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	releaseFile, archivePath := buildCLIReleaseAndArchive(t, fake)

	opts, _, stderr := testOptions("one-key-install-ffmpeg", "--no-env", "--release", releaseFile, "--artifact", archivePath, "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())

	// Cross-platform dry-run preview with --unset-env in human mode and JSON mode.
	opts, humanOut, humanErr := testOptions("uninstall", "--unset-env")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), humanErr.String())
	require.Contains(t, humanOut.String(), "env: will also unset managed entries (--unset-env)")

	opts, jsonOut, jsonErr := testOptions("uninstall", "--unset-env", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), jsonErr.String())
	var dryEnv struct {
		OK   bool                `json:"ok"`
		Data model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(jsonOut.Bytes(), &dryEnv))
	require.True(t, dryEnv.OK)
	require.True(t, dryEnv.Data.DryRun)
	require.False(t, dryEnv.Data.Applied)
	require.DirExists(t, dryEnv.Data.RootDir)

	if runtime.GOOS != "windows" {
		homeDir := t.TempDir()
		t.Setenv("HOME", homeDir)
		t.Setenv("SHELL", "/bin/bash")
		opts, _, errBuf := testOptions("env", "set", "--apply", "--json")
		require.Equal(t, 0, appcli.Run(t.Context(), opts), errBuf.String())

		opts, outBuf, errBuf := testOptions("uninstall", "--unset-env", "--apply")
		require.Equal(t, 0, appcli.Run(t.Context(), opts), errBuf.String())
		require.Contains(t, outBuf.String(), "env: unset managed PATH/variables/shims")
		_, statErr := os.Stat(dryEnv.Data.RootDir)
		require.ErrorIs(t, statErr, os.ErrNotExist)
	}
}
