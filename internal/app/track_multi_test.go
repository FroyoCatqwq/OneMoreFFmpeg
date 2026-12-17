package app_test

import (
	"archive/zip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func buildSingleBinaryZip(t *testing.T, dir, zipName, binPath string) (string, string, []byte) {
	t.Helper()
	outPath := filepath.Join(dir, zipName)
	f, err := os.Create(outPath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)
	data, err := os.ReadFile(binPath)
	require.NoError(t, err)
	w, err := zw.Create(filepath.Base(binPath))
	require.NoError(t, err)
	_, err = w.Write(data)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	raw, err := os.ReadFile(outPath)
	require.NoError(t, err)
	return outPath, checksum.SumHex(raw), raw
}

func TestMultiArchiveDownloadAndInstallTrio(t *testing.T) {
	dataRoot := t.TempDir()
	downloadDir := t.TempDir()
	zipSrcDir := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)

	fake := testutil.NewFakeFFmpeg(t)
	_, shaFFmpeg, rawFFmpeg := buildSingleBinaryZip(t, zipSrcDir, "ffmpeg.zip", fake.FFmpegPath)
	_, shaFFprobe, rawFFprobe := buildSingleBinaryZip(t, zipSrcDir, "ffprobe.zip", fake.FFprobePath)
	_, shaFFplay, rawFFplay := buildSingleBinaryZip(t, zipSrcDir, "ffplay.zip", fake.FFplayPath)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ffmpeg.zip":
			_, _ = w.Write(rawFFmpeg)
		case "/ffmpeg.zip.sha256":
			_, _ = fmt.Fprintf(w, "%s  ffmpeg.zip\n", shaFFmpeg)
		case "/ffprobe.zip":
			_, _ = w.Write(rawFFprobe)
		case "/ffprobe.zip.sha256":
			_, _ = fmt.Fprintf(w, "%s  ffprobe.zip\n", shaFFprobe)
		case "/ffplay.zip":
			_, _ = w.Write(rawFFplay)
		case "/ffplay.zip.sha256":
			_, _ = fmt.Fprintf(w, "%s  ffplay.zip\n", shaFFplay)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	target := "linux64"
	if runtime.GOOS == "windows" {
		target = "win64"
	}
	release := model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "martin-riedl",
		Repository:      "ffmpeg.martin-riedl.de",
		Channel:         "stable",
		ReleaseTag:      "9.1",
		ReleaseID:       "1795207104_9.1",
		PublishedAt:     "2026-11-20T20:38:24Z",
		AssetName:       "ffmpeg.zip",
		AssetURL:        srv.URL + "/ffmpeg.zip",
		AssetSHA256:     shaFFmpeg,
		ChecksumsURL:    srv.URL + "/ffmpeg.zip.sha256",
		Variant:         "gpl",
		Linkage:         "static",
		Target:          target,
		LicenseHint:     "gpl",
		Redistributable: true,
		CompanionAssets: []model.CompanionAsset{
			{Name: "ffprobe", AssetName: "ffprobe.zip", AssetURL: srv.URL + "/ffprobe.zip", AssetSHA256: shaFFprobe, ChecksumsURL: srv.URL + "/ffprobe.zip.sha256"},
			{Name: "ffplay", AssetName: "ffplay.zip", AssetURL: srv.URL + "/ffplay.zip", AssetSHA256: shaFFplay, ChecksumsURL: srv.URL + "/ffplay.zip.sha256", Optional: true},
		},
	}

	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("9.1", "9.1", "9.1")}
	inst, err := app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot:    dataRoot,
		Release:     release,
		DownloadDir: downloadDir,
		Apply:       true,
		Runner:      runner,
	})
	require.NoError(t, err)
	require.Equal(t, "stable", inst.Channel)
	require.NotEmpty(t, inst.Binaries.FFmpegSHA256)
	require.NotEmpty(t, inst.Binaries.FFprobeSHA256)
	require.NotEmpty(t, inst.Binaries.FFplaySHA256)
	require.NotEmpty(t, ffexec.FindBinary(filepath.Join(inst.RootDir, "bin"), "ffmpeg"))
	require.NotEmpty(t, ffexec.FindBinary(filepath.Join(inst.RootDir, "bin"), "ffprobe"))
	require.NotEmpty(t, ffexec.FindBinary(filepath.Join(inst.RootDir, "bin"), "ffplay"))
}

func TestDailyAndStableTracksAreMutuallyExclusive(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("n9.1", "n9.1", "n9.1")}

	dailyArchive, dailySHA := buildTaggedArchive(t, fake, "daily-master")
	stableArchive, stableSHA := buildTaggedArchive(t, fake, "stable-n9.1")

	dailyRel := taggedRelease("official", "latest", filepath.Base(dailyArchive), dailySHA, "gpl", "static")
	dailyRel.Channel = "daily"
	stableRel := taggedRelease("official", "n9.1", filepath.Base(stableArchive), stableSHA, "gpl", "static")
	stableRel.Channel = "stable"

	// 1) Install daily build.
	resDaily, err := app.OneKeyInstall(t.Context(), app.OneKeyInstallRequest{
		Install: app.InstallRequest{
			DataRoot:     dataRoot,
			Release:      dailyRel,
			ArtifactPath: dailyArchive,
			Apply:        true,
			Runner:       runner,
		},
		NoEnv: true,
	})
	require.NoError(t, err)
	require.Equal(t, "daily", resDaily.Install.Channel)
	require.DirExists(t, resDaily.Install.RootDir)

	// 2) Switching via upgrade --save-old across opposing tracks is forbidden.
	_, err = app.Upgrade(t.Context(), app.UpgradeRequest{
		DataRoot:     dataRoot,
		Release:      stableRel,
		ArtifactPath: stableArchive,
		Apply:        true,
		SaveOld:      true,
		NoEnv:        true,
		Runner:       runner,
	})
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)
	require.DirExists(t, resDaily.Install.RootDir, "rejected switch must leave daily untouched")

	// 3) Switching via install --no-current across opposing tracks is forbidden.
	_, err = app.InstallRelease(t.Context(), app.InstallRequest{
		DataRoot:     dataRoot,
		Release:      stableRel,
		ArtifactPath: stableArchive,
		Apply:        true,
		NoCurrent:    true,
		Runner:       runner,
	})
	require.Error(t, err)
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)

	// 4) Switch from daily -> stable via OneKeyInstall; daily must be removed automatically.
	resStable, err := app.OneKeyInstall(t.Context(), app.OneKeyInstallRequest{
		Install: app.InstallRequest{
			DataRoot:     dataRoot,
			Release:      stableRel,
			ArtifactPath: stableArchive,
			Apply:        true,
			Runner:       runner,
		},
		NoEnv: true,
	})
	require.NoError(t, err)
	require.Equal(t, "stable", resStable.Install.Channel)
	require.Equal(t, []string{resDaily.Install.RootDir}, resStable.Install.RemovedOpposingTracks)
	require.NoDirExists(t, resDaily.Install.RootDir)
	require.DirExists(t, resStable.Install.RootDir)

	managed, err := app.ListManagedInstallations(dataRoot)
	require.NoError(t, err)
	require.Len(t, managed, 1)
	require.Equal(t, "stable", managed[0].EffectiveChannel())

	// 5) Switch back stable -> daily via Upgrade; stable must be removed cleanly.
	upRes, err := app.Upgrade(t.Context(), app.UpgradeRequest{
		DataRoot:     dataRoot,
		Release:      dailyRel,
		ArtifactPath: dailyArchive,
		Apply:        true,
		NoEnv:        true,
		Runner:       runner,
	})
	require.NoError(t, err)
	require.True(t, upRes.Upgrade.TrackSwitched)
	require.Equal(t, "stable", upRes.Upgrade.PreviousChannel)
	require.Equal(t, "daily", upRes.Upgrade.NewChannel)
	require.True(t, upRes.Upgrade.OldRemoved)
	require.NoDirExists(t, resStable.Install.RootDir)
	require.DirExists(t, upRes.Upgrade.NewRootDir)

	managed, err = app.ListManagedInstallations(dataRoot)
	require.NoError(t, err)
	require.Len(t, managed, 1)
	require.Equal(t, "daily", managed[0].EffectiveChannel())
}
