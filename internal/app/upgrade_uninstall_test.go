package app_test

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func buildTaggedArchive(t *testing.T, fake *testutil.FakeFFmpeg, marker string) (string, string) {
	t.Helper()
	archivePath := filepath.Join(t.TempDir(), "ffmpeg-"+marker+".zip")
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
	// Add a distinct README marker so each archive has a unique SHA-256 while
	// keeping real executable fake binaries intact.
	w, err := zw.Create("ffmpeg-build/README-" + marker + ".txt")
	require.NoError(t, err)
	_, err = w.Write([]byte("build marker: " + marker + "\n"))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	raw, err := os.ReadFile(archivePath)
	require.NoError(t, err)
	return archivePath, checksum.SumHex(raw)
}

func taggedRelease(providerID, tag, assetName, sha, variant, linkage string) model.Release {
	target := "linux64"
	if runtime.GOOS == "windows" {
		target = "win64"
	}
	return model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        providerID,
		Repository:      "FFmpeg-Builds/FFmpeg-Builds",
		Channel:         "daily",
		ReleaseTag:      tag,
		ReleaseID:       sha[:12],
		PublishedAt:     "2026-12-13T00:00:00Z",
		AssetName:       assetName,
		AssetURL:        "https://example.invalid/" + assetName,
		AssetSHA256:     sha,
		Variant:         variant,
		Linkage:         linkage,
		Target:          target,
		LicenseHint:     variant,
		Redistributable: variant != "nonfree",
	}
}

func TestUninstallByDetectIDInstallIDAndUnmanagedRejection(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("n9.0.2", "n9.0.2", "n9.0.2")}

	arch1, sha1 := buildTaggedArchive(t, fake, "v1")
	arch2, sha2 := buildTaggedArchive(t, fake, "v2")
	rel1 := taggedRelease("official", "latest", "ffmpeg-v1.zip", sha1, "gpl", "static")
	rel2 := taggedRelease("official", "latest", "ffmpeg-v2.zip", sha2, "gpl", "static")

	inst1, err := app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot: dataRoot, Release: rel1, ArtifactPath: arch1, Apply: true, Runner: runner,
	})
	require.NoError(t, err)
	inst2, err := app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot: dataRoot, Release: rel2, ArtifactPath: arch2, Apply: true, Runner: runner,
	})
	require.NoError(t, err)

	// Run real detect on inst1's bin directory to obtain the exact ID that
	// `one-more-ffmpeg detect` prints to users.
	det := detect.New()
	det.Runner = runner
	detRes, err := det.Detect(t.Context(), detect.Options{
		Dir: filepath.Join(inst1.RootDir, "bin"), NoPath: true, NoEnv: true, NoCommon: true,
	})
	require.NoError(t, err)
	require.Len(t, detRes.Installations, 1)
	detectID1 := detRes.Installations[0].ID
	require.NotEqual(t, inst1.InstallationID, detectID1, "detect ID and install.json ID use distinct formulas")

	// 1. Uninstall inst1 using the detect ID -> must succeed!
	un1, err := app.Uninstall(app.UninstallRequest{
		DataRoot:       dataRoot,
		InstallationID: detectID1,
		Apply:          true,
	})
	require.NoError(t, err)
	require.True(t, un1.Applied)
	require.Equal(t, inst1.RootDir, un1.RootDir)
	require.Equal(t, inst1.InstallationID, un1.InstallationID)
	_, statErr := os.Stat(inst1.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	// Active current (inst2) must remain intact!
	require.DirExists(t, inst2.RootDir)

	// 2. Uninstall inst2 using its install.json ID with --purge -> permanent delete, no rollback!
	un2, err := app.Uninstall(app.UninstallRequest{
		DataRoot:       dataRoot,
		InstallationID: inst2.InstallationID,
		Apply:          true,
		Purge:          true,
	})
	require.NoError(t, err)
	require.True(t, un2.Applied)
	require.True(t, un2.Purged)
	_, statErr = os.Stat(inst2.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	_, qErr := os.Stat(filepath.Join(dataRoot, "quarantine", un2.JournalID))
	require.ErrorIs(t, qErr, os.ErrNotExist)
	// Empty parent dirs under apps/ should be pruned while apps/ remains.
	_, tagErr := os.Stat(filepath.Dir(inst2.RootDir))
	require.ErrorIs(t, tagErr, os.ErrNotExist)

	// Rolling back a purged uninstall must fail cleanly with E6005.
	_, rbErr := app.RollbackJournal(t.Context(), dataRoot, un2.JournalID, true)
	typed, ok := apperrors.As(rbErr)
	require.True(t, ok)
	require.Equal(t, apperrors.E6005, typed.Code)

	// 3. Passing an unmanaged (external) FFmpeg detect ID must fail with E6007.
	t.Setenv("ONE_MORE_FFMPEG_DIR", fake.Dir)
	extRes, err := det.Detect(t.Context(), detect.Options{
		Dir: fake.Dir, NoPath: true, NoEnv: true, NoCommon: true,
	})
	require.NoError(t, err)
	require.Len(t, extRes.Installations, 1)
	_, extErr := app.Uninstall(app.UninstallRequest{
		DataRoot:       dataRoot,
		InstallationID: extRes.Installations[0].ID,
		Apply:          false,
	})
	typed, ok = apperrors.As(extErr)
	require.True(t, ok)
	require.Equal(t, apperrors.E6007, typed.Code)

	// 4. Unknown ID returns E1002.
	_, missingErr := app.Uninstall(app.UninstallRequest{
		DataRoot:       dataRoot,
		InstallationID: "inst-deadbeefcafebabe",
		Apply:          false,
	})
	typed, ok = apperrors.As(missingErr)
	require.True(t, ok)
	require.Equal(t, apperrors.E1002, typed.Code)
}

func TestOneKeyUninstallPreservesEnvWhenRemovingNonCurrent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("n9.0.2", "n9.0.2", "n9.0.2")}
	store := newMemoryEnvStore()

	arch1, sha1 := buildTaggedArchive(t, fake, "old")
	arch2, sha2 := buildTaggedArchive(t, fake, "new")
	rel1 := taggedRelease("official", "latest", "ffmpeg-old.zip", sha1, "gpl", "static")
	rel2 := taggedRelease("official", "latest", "ffmpeg-new.zip", sha2, "gpl", "static")

	res1, err := app.OneKeyInstall(t.Context(), app.OneKeyInstallRequest{
		Install:   app.InstallRequest{DataRoot: dataRoot, Release: rel1, ArtifactPath: arch1, Apply: true, Runner: runner},
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)
	res2, err := app.OneKeyInstall(t.Context(), app.OneKeyInstallRequest{
		Install:   app.InstallRequest{DataRoot: dataRoot, Release: rel2, ArtifactPath: arch2, Apply: true, Runner: runner},
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)

	// Uninstalling the OLD non-current installation must preserve active env!
	unOld, err := app.OneKeyUninstall(t.Context(), app.OneKeyUninstallRequest{
		DataRoot:  dataRoot,
		Root:      res1.Install.RootDir,
		Apply:     true,
		Purge:     true,
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)
	require.True(t, unOld.Uninstall.Applied)
	require.True(t, unOld.Uninstall.Purged)
	require.True(t, unOld.EnvSkipped, "env must not be unset while another current installation remains")
	require.Contains(t, unOld.EnvSkippedReason, "active current")
	if runtime.GOOS == "windows" {
		require.NotEmpty(t, store.vars, "Windows env store entries must remain set")
	}

	// Uninstalling the ACTIVE current installation now cleans env normally.
	unCur, err := app.OneKeyUninstall(t.Context(), app.OneKeyUninstallRequest{
		DataRoot:  dataRoot,
		Root:      res2.Install.RootDir,
		Apply:     true,
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)
	require.True(t, unCur.Uninstall.Applied)
	require.False(t, unCur.EnvSkipped)
	require.True(t, unCur.Env.Applied)
}

func TestUpgradeDeletesOldByDefaultAndSaveOldKeepsPrevious(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("n9.0.2", "n9.0.2", "n9.0.2")}
	store := newMemoryEnvStore()

	arch1, sha1 := buildTaggedArchive(t, fake, "r1")
	arch2, sha2 := buildTaggedArchive(t, fake, "r2")
	arch3, sha3 := buildTaggedArchive(t, fake, "r3")
	rel1 := taggedRelease("official", "latest", "ffmpeg-r1.zip", sha1, "gpl", "static")
	rel2 := taggedRelease("official", "latest", "ffmpeg-r2.zip", sha2, "gpl", "static")
	rel3 := taggedRelease("official", "latest", "ffmpeg-r3.zip", sha3, "gpl", "static")

	// Initial install r1.
	inst1, err := app.OneKeyInstall(t.Context(), app.OneKeyInstallRequest{
		Install:   app.InstallRequest{DataRoot: dataRoot, Release: rel1, ArtifactPath: arch1, Apply: true, Runner: runner},
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)

	// 1. Dry-run upgrade to r2 leaves filesystem unchanged.
	dryRes, err := app.Upgrade(t.Context(), app.UpgradeRequest{
		DataRoot:     dataRoot,
		Release:      rel2,
		ArtifactPath: arch2,
		Apply:        false,
		SaveOld:      false,
		NoShellRC:    true,
		EnvStore:     store,
		Runner:       runner,
	})
	require.NoError(t, err)
	require.True(t, dryRes.Upgrade.DryRun)
	require.False(t, dryRes.Upgrade.Applied)
	require.True(t, dryRes.Upgrade.UpdateAvailable)
	require.False(t, dryRes.Upgrade.OldRemoved)
	require.DirExists(t, inst1.Install.RootDir)
	_, statErr := os.Stat(dryRes.Upgrade.NewRootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// 2. Upgrade r1 -> r2 with SaveOld=true keeps r1 and switches current to r2.
	upSave, err := app.Upgrade(t.Context(), app.UpgradeRequest{
		DataRoot:     dataRoot,
		Release:      rel2,
		ArtifactPath: arch2,
		Apply:        true,
		SaveOld:      true,
		NoShellRC:    true,
		EnvStore:     store,
		Runner:       runner,
	})
	require.NoError(t, err)
	require.True(t, upSave.Upgrade.Applied)
	require.True(t, upSave.Upgrade.SaveOld)
	require.False(t, upSave.Upgrade.OldRemoved)
	require.DirExists(t, inst1.Install.RootDir, "previous install must be kept under --save-old")
	require.DirExists(t, upSave.Upgrade.NewRootDir)
	_, curTarget := install.InspectCurrent(dataRoot)
	require.Equal(t, filepath.Clean(upSave.Upgrade.NewRootDir), filepath.Clean(curTarget))

	// 3. Upgrade r2 -> r3 with SaveOld=false (default) permanently deletes r2 after switching to r3.
	upDel, err := app.Upgrade(t.Context(), app.UpgradeRequest{
		DataRoot:     dataRoot,
		Release:      rel3,
		ArtifactPath: arch3,
		Apply:        true,
		SaveOld:      false,
		NoShellRC:    true,
		EnvStore:     store,
		Runner:       runner,
	})
	require.NoError(t, err)
	require.True(t, upDel.Upgrade.Applied)
	require.False(t, upDel.Upgrade.SaveOld)
	require.True(t, upDel.Upgrade.OldRemoved)
	require.DirExists(t, upDel.Upgrade.NewRootDir)
	_, statErr = os.Stat(upSave.Upgrade.NewRootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist, "previous r2 directory must be deleted")
	// Earlier saved r1 stays untouched (only previous active r2 was deleted).
	require.DirExists(t, inst1.Install.RootDir)
	_, curTarget = install.InspectCurrent(dataRoot)
	require.Equal(t, filepath.Clean(upDel.Upgrade.NewRootDir), filepath.Clean(curTarget))

	// 4. Upgrading again to the same r3 release reports already up to date.
	upSame, err := app.Upgrade(t.Context(), app.UpgradeRequest{
		DataRoot:     dataRoot,
		Release:      rel3,
		ArtifactPath: arch3,
		Apply:        true,
		SaveOld:      false,
		NoShellRC:    true,
		EnvStore:     store,
		Runner:       runner,
	})
	require.NoError(t, err)
	require.True(t, upSame.Upgrade.UpToDate)
	require.False(t, upSame.Upgrade.UpdateAvailable)
	require.False(t, upSame.Upgrade.Applied)
	require.False(t, upSame.Upgrade.OldRemoved)
	require.DirExists(t, upDel.Upgrade.NewRootDir)

	// 5. Failed upgrade (SHA mismatch) must never delete r3 or alter current.
	badRel := taggedRelease("official", "latest", "ffmpeg-bad.zip", "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff", "gpl", "static")
	_, failErr := app.Upgrade(t.Context(), app.UpgradeRequest{
		DataRoot:     dataRoot,
		Release:      badRel,
		ArtifactPath: arch3,
		Apply:        true,
		SaveOld:      false,
		NoShellRC:    true,
		EnvStore:     store,
		Runner:       runner,
	})
	require.Error(t, failErr)
	require.DirExists(t, upDel.Upgrade.NewRootDir)
	_, curTarget = install.InspectCurrent(dataRoot)
	require.Equal(t, filepath.Clean(upDel.Upgrade.NewRootDir), filepath.Clean(curTarget))
}
