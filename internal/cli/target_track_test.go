package cli_test

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func foreignTargetForHost(t *testing.T) (hostTarget, foreignTarget string) {
	t.Helper()
	var err error
	hostTarget, err = app.HostInstallTarget()
	require.NoError(t, err)
	foreignTarget = "macos-arm64"
	if hostTarget == "macos-arm64" {
		foreignTarget = "linux64"
	}
	return hostTarget, foreignTarget
}

func TestCLIInstallAndUpgradeRejectForeignTargetBeforeNetwork(t *testing.T) {
	phase4Home(t)
	_, foreignTarget := foreignTargetForHost(t)

	for _, args := range [][]string{
		{"one-install", "--track", "stable", "--provider", "martin-riedl", "--target", foreignTarget, "--allow-nonfree", "--output-format", "json", "--detail", "full"},
		{"install", "--target", foreignTarget, "--output-format", "json", "--detail", "full"},
		{"upgrade", "--target", foreignTarget, "--output-format", "json", "--detail", "full"},
	} {
		t.Run(strings.Join(args[:2], " "), func(t *testing.T) {
			code, obj, out := runJSON(t, args...)
			require.Equal(t, 1, code, out)
			require.Equal(t, "OMF-E3003", v2ErrCode(obj), out)
			require.Contains(t, obj["error"].(map[string]any)["message"], foreignTarget)
		})
	}

	// Offline release JSON with foreign target must also be rejected.
	rel := model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "martin-riedl",
		Repository:      "ffmpeg.martin-riedl.de",
		Channel:         "stable",
		ReleaseTag:      "9.1",
		ReleaseID:       "1795207104_9.1",
		PublishedAt:     "2026-11-20T20:38:24Z",
		AssetName:       "ffmpeg.zip",
		AssetURL:        "https://example.invalid/ffmpeg.zip",
		AssetSHA256:     strings.Repeat("a", 64),
		Variant:         "gpl",
		Linkage:         "static",
		Target:          foreignTarget,
		LicenseHint:     "gpl",
		Redistributable: true,
	}
	raw, err := json.Marshal(rel)
	require.NoError(t, err)
	relPath := filepath.Join(t.TempDir(), "foreign-release.json")
	require.NoError(t, os.WriteFile(relPath, raw, 0o644))

	for _, cmd := range []string{"one-install", "install"} {
		code, obj, out := runJSON(t, cmd, "--release", relPath, "--output-format", "json", "--detail", "full")
		require.Equal(t, 1, code, out)
		require.Equal(t, "OMF-E3003", v2ErrCode(obj), out)
	}
}

func TestCLITrackExclusivityBlocksOneInstallAndNotifiesOnUpgrade(t *testing.T) {
	phase4Home(t)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)

	dailyRelPath, dailyArchive := buildCLIReleaseAndArchive(t, fake)

	// Install daily build first.
	code, obj, out := runJSON(t, "one-install", "--release", dailyRelPath, "--artifact", dailyArchive, "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, code, out)
	dailyRoot := obj["data"].(map[string]any)["root_dir"].(string)
	require.DirExists(t, dailyRoot)

	// Online one-install --track stable and install --track stable must fail fast
	// BEFORE any network call because daily is already installed.
	for _, args := range [][]string{
		{"one-install", "--track", "stable", "--output-format", "json", "--detail", "full"},
		{"one-install", "--track", "stable", "--dry-run", "--output-format", "json", "--detail", "full"},
		{"install", "--track", "stable", "--output-format", "json", "--detail", "full"},
		{"install", "--release-line", "n9.1", "--output-format", "json", "--detail", "full"},
	} {
		t.Run("block_"+strings.Join(args[:3], "_"), func(t *testing.T) {
			code, errObj, errOut := runJSON(t, args...)
			require.Equal(t, 2, code, errOut)
			require.Equal(t, "OMF-E7001", v2ErrCode(errObj), errOut)
			require.Contains(t, errObj["error"].(map[string]any)["message"], "upgrade --track stable")
			require.DirExists(t, dailyRoot)
		})
	}

	// Build a distinct stable archive + release JSON (unique SHA-256) for offline upgrade verification.
	stableDir := t.TempDir()
	stableArchive := filepath.Join(stableDir, "ffmpeg-stable.zip")
	sf, err := os.Create(stableArchive)
	require.NoError(t, err)
	zw := zip.NewWriter(sf)
	for _, src := range []string{fake.FFmpegPath, fake.FFprobePath, fake.FFplayPath} {
		data, readErr := os.ReadFile(src)
		require.NoError(t, readErr)
		w, createErr := zw.Create("ffmpeg-build/bin/" + filepath.Base(src))
		require.NoError(t, createErr)
		_, writeErr := w.Write(data)
		require.NoError(t, writeErr)
	}
	mw, err := zw.Create("ffmpeg-build/STABLE-MARKER.txt")
	require.NoError(t, err)
	_, err = mw.Write([]byte("stable-n9.1\n"))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	require.NoError(t, sf.Close())
	stablePayload, err := os.ReadFile(stableArchive)
	require.NoError(t, err)
	stableSHA := checksum.SumHex(stablePayload)

	hostTarget, _ := foreignTargetForHost(t)
	stableRel := model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "official",
		Repository:      "FFmpeg-Builds/FFmpeg-Builds",
		Channel:         "stable",
		ReleaseTag:      "n9.1",
		ReleaseID:       "stable-n91",
		PublishedAt:     "2026-12-17T00:00:00Z",
		AssetName:       "ffmpeg-stable.zip",
		AssetURL:        "https://example.invalid/ffmpeg-stable.zip",
		AssetSHA256:     stableSHA,
		Variant:         "gpl",
		Linkage:         "static",
		Target:          hostTarget,
		LicenseHint:     "gpl",
		Redistributable: true,
	}
	updatedRaw, err := json.MarshalIndent(stableRel, "", "  ")
	require.NoError(t, err)
	stableRelPath := filepath.Join(stableDir, "stable.json")
	require.NoError(t, os.WriteFile(stableRelPath, updatedRaw, 0o644))

	// Offline one-install with stable release must also be rejected.
	code, errObj, errOut := runJSON(t, "one-install", "--release", stableRelPath, "--artifact", stableArchive, "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, code, errOut)
	require.Equal(t, "OMF-E7001", v2ErrCode(errObj), errOut)

	// Human-mode upgrade switches daily -> stable and prints upfront switch notice on stderr.
	opts, stdout, stderr := testOptions("upgrade", "--release", stableRelPath, "--artifact", stableArchive, "--no-env")
	exitCode := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, exitCode, "stdout=%s stderr=%s", stdout.String(), stderr.String())
	require.Contains(t, stderr.String(), "switching track: daily -> stable")
	require.Contains(t, stdout.String(), "track:    daily -> stable")
	require.NoDirExists(t, dailyRoot)
}

func TestCLIHostScopedTargetCompletion(t *testing.T) {
	hostTarget, foreignTarget := foreignTargetForHost(t)

	for _, cmd := range []string{"one-install", "install", "upgrade"} {
		opts, stdout, stderr := testOptions(cmd, "--target", "", "--generate-shell-completion")
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, stderr.String())
		require.Contains(t, stdout.String(), hostTarget+":")
		require.NotContains(t, stdout.String(), foreignTarget+":")
	}

	// resolve and download retain cross-platform target completion.
	for _, cmd := range []string{"resolve", "download"} {
		opts, stdout, stderr := testOptions(cmd, "--target", "", "--generate-shell-completion")
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, stderr.String())
		require.Contains(t, stdout.String(), hostTarget+":")
		require.Contains(t, stdout.String(), foreignTarget+":")
	}
}
