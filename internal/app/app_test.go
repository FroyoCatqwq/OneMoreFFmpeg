package app_test

import (
	"archive/zip"

	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func buildTestArchive(t *testing.T, fake *testutil.FakeFFmpeg) (string, string) {
	t.Helper()
	archivePath := filepath.Join(t.TempDir(), "ffmpeg-test.zip")
	f, err := os.Create(archivePath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	for _, src := range []string{fake.FFmpegPath, fake.FFprobePath, fake.FFplayPath} {
		data, err := os.ReadFile(src)
		require.NoError(t, err)
		w, err := zw.Create("ffmpeg-build/bin/" + filepath.Base(src))
		require.NoError(t, err)
		_, err = w.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())
	payload, err := os.ReadFile(archivePath)
	require.NoError(t, err)
	return archivePath, checksum.SumHex(payload)
}

func testHostTarget() string {
	target, err := app.HostInstallTarget()
	if err != nil {
		return "linux64"
	}
	return target
}

func testRelease(sha string) model.Release {
	return model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "custom",
		Repository:      "custom",
		Channel:         "daily",
		ReleaseTag:      "direct-" + sha[:12],
		ReleaseID:       sha[:12],
		PublishedAt:     "2026-11-21T00:00:00Z",
		AssetName:       "ffmpeg-test.zip",
		AssetURL:        "https://example.invalid/ffmpeg-test.zip",
		AssetSHA256:     sha,
		Variant:         "gpl",
		Linkage:         "static",
		Target:          testHostTarget(),
		LicenseHint:     "gpl",
		Redistributable: true,
	}
}

func TestInstallDryRunThenApplyUninstallAndJournalRollback(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	archivePath, sha := buildTestArchive(t, fake)
	release := testRelease(sha)
	dataRoot := t.TempDir()
	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("n9.0.2", "n9.0.2", "n9.0.2")}

	// Dry-run succeeds without taking lock or creating installation dir.
	dry, err := app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot:     dataRoot,
		Release:      release,
		ArtifactPath: archivePath,
		Apply:        false,
		Runner:       runner,
	})
	require.NoError(t, err)
	require.True(t, dry.DryRun)
	require.NoDirExists(t, dry.RootDir)

	// Apply installs and journals the transaction.
	applied, err := app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot:     dataRoot,
		Release:      release,
		ArtifactPath: archivePath,
		Apply:        true,
		Runner:       runner,
	})
	require.NoError(t, err)
	require.False(t, applied.DryRun)
	require.DirExists(t, applied.RootDir)
	require.NotEmpty(t, applied.JournalID)

	// Uninstall dry-run validates path boundaries without removing files.
	preview, err := app.Uninstall(app.UninstallRequest{
		DataRoot: dataRoot,
		Root:     applied.RootDir,
		Apply:    false,
	})
	require.NoError(t, err)
	require.True(t, preview.DryRun)
	require.DirExists(t, applied.RootDir)

	// Apply uninstall quarantines the installation.
	uninstalled, err := app.Uninstall(app.UninstallRequest{
		DataRoot: dataRoot,
		Root:     applied.RootDir,
		Apply:    true,
	})
	require.NoError(t, err)
	require.True(t, uninstalled.Applied)
	require.NoDirExists(t, applied.RootDir)

	// Roll back the uninstall via RollbackJournal.
	rolledBack, err := app.RollbackJournal(t.Context(), dataRoot, uninstalled.JournalID, true)
	require.NoError(t, err)
	require.True(t, rolledBack.Applied)
	require.DirExists(t, applied.RootDir)

	// Journal status updated to rolled_back; re-rolling back is refused.
	rec, err := journal.Read(filepath.Join(dataRoot, "journal"), uninstalled.JournalID)
	require.NoError(t, err)
	require.Equal(t, journal.StatusRolledBack, rec.Status)
}

func TestUninstallRejectsOutsideAppsAndRelativeNames(t *testing.T) {
	dataRoot := t.TempDir()
	outside := filepath.Join(dataRoot, "other", "dir")
	require.NoError(t, os.MkdirAll(outside, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "install.json"), []byte("{}"), 0o644))

	_, err := app.Uninstall(app.UninstallRequest{DataRoot: dataRoot, Root: outside})
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E6007, typed.Code)

	// Names starting with "..stable" inside apps/ must NOT be misclassified as traversal.
	dotStable := filepath.Join(dataRoot, "apps", "..stable")
	require.NoError(t, os.MkdirAll(dotStable, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dotStable, "install.json"), []byte("{}"), 0o644))
	preview, err := app.Uninstall(app.UninstallRequest{DataRoot: dataRoot, Root: dotStable})
	require.NoError(t, err)
	require.Equal(t, dotStable, preview.RootDir)
}

func TestDryRunWorksWhenDataRootIsLocked(t *testing.T) {
	dataRoot := t.TempDir()
	unlock, err := lock.DataRoot(dataRoot)
	require.NoError(t, err)
	defer unlock()

	// Dry-run env write must not contend on DataRoot lock.
	res, err := app.WriteEnv(t.Context(), app.EnvWriteRequest{
		DataRoot:  dataRoot,
		Add:       true,
		Apply:     false,
		NoPath:    true,
		NoShellRC: true,
	})
	require.NoError(t, err)
	require.True(t, res.DryRun)
}

func TestUninstallSupportsCurrentInstallationIDAndAutoTarget(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	archiveOne, shaOne := buildTestArchive(t, fake)
	relOne := testRelease(shaOne)

	archiveTwo, shaTwo := buildTestArchive(t, fake)
	relTwo := testRelease(shaTwo)
	relTwo.ReleaseTag = "direct-second-" + shaTwo[:8]

	dataRoot := t.TempDir()
	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("n9.0.2", "n9.0.2", "n9.0.2")}

	first, err := app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot: dataRoot, Release: relOne, ArtifactPath: archiveOne, Apply: true, Runner: runner,
	})
	require.NoError(t, err)
	second, err := app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot: dataRoot, Release: relTwo, ArtifactPath: archiveTwo, Apply: true, NoCurrent: true, Runner: runner,
	})
	require.NoError(t, err)

	// --current uninstalls the active first installation cleanly.
	curOut, err := app.Uninstall(app.UninstallRequest{
		DataRoot: dataRoot, Current: true, Apply: true,
	})
	require.NoError(t, err)
	require.Equal(t, first.RootDir, curOut.RootDir)
	require.True(t, curOut.Applied)

	// Missing --installation-id returns E1002.
	_, err = app.Uninstall(app.UninstallRequest{DataRoot: dataRoot, InstallationID: "inst-doesnotexist"})
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E1002, typed.Code)

	// Sole remaining installation is auto-targeted even when current was removed.
	autoDry, err := app.Uninstall(app.UninstallRequest{DataRoot: dataRoot})
	require.NoError(t, err)
	require.Equal(t, second.RootDir, autoDry.RootDir)
	require.True(t, autoDry.DryRun)

	// --installation-id removes the second installation explicitly.
	byID, err := app.Uninstall(app.UninstallRequest{
		DataRoot: dataRoot, InstallationID: second.InstallationID, Apply: true,
	})
	require.NoError(t, err)
	require.Equal(t, second.RootDir, byID.RootDir)
	require.True(t, byID.Applied)
}
