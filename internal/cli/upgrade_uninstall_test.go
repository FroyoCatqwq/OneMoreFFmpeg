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
	"strings"
	"sync/atomic"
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

func buildDistinctPlatformArchiveBytes(t *testing.T, fake *testutil.FakeFFmpeg, assetName, marker string) []byte {
	t.Helper()
	workDir := t.TempDir()
	archivePath := filepath.Join(workDir, assetName)
	f, err := os.Create(archivePath)
	require.NoError(t, err)
	if strings.HasSuffix(assetName, ".zip") {
		zw := zip.NewWriter(f)
		for _, src := range []string{fake.FFmpegPath, fake.FFprobePath, fake.FFplayPath} {
			data, readErr := os.ReadFile(src)
			require.NoError(t, readErr)
			w, createErr := zw.Create("ffmpeg-build/bin/" + filepath.Base(src))
			require.NoError(t, createErr)
			_, writeErr := w.Write(data)
			require.NoError(t, writeErr)
		}
		w, createErr := zw.Create("ffmpeg-build/README-" + marker + ".txt")
		require.NoError(t, createErr)
		_, writeErr := w.Write([]byte("marker=" + marker + "\n"))
		require.NoError(t, writeErr)
		require.NoError(t, zw.Close())
		require.NoError(t, f.Close())
	} else {
		xw, xwErr := (xz.WriterConfig{DictCap: 16 << 20}).NewWriter(f)
		require.NoError(t, xwErr)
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
		note := []byte("marker=" + marker + "\n")
		require.NoError(t, tw.WriteHeader(&tar.Header{
			Name: "ffmpeg-build/README-" + marker + ".txt",
			Mode: 0o644,
			Size: int64(len(note)),
		}))
		_, writeErr := tw.Write(note)
		require.NoError(t, writeErr)
		require.NoError(t, tw.Close())
		require.NoError(t, xw.Close())
		require.NoError(t, f.Close())
	}
	payload, err := os.ReadFile(archivePath)
	require.NoError(t, err)
	return payload
}

func TestCLIUpgradeOnlineAndUninstallByDetectID(t *testing.T) {
	_, assetName := currentPlatformAsset(t)
	lgplAsset := strings.Replace(assetName, "-gpl.", "-lgpl.", 1)

	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)

	v1Payload := buildDistinctPlatformArchiveBytes(t, fake, assetName, "build-v1")
	v2Payload := buildDistinctPlatformArchiveBytes(t, fake, assetName, "build-v2")
	v3Payload := buildDistinctPlatformArchiveBytes(t, fake, assetName, "build-v3")
	v1LGPLPayload := buildDistinctPlatformArchiveBytes(t, fake, lgplAsset, "build-lgpl-v1")
	v2LGPLPayload := buildDistinctPlatformArchiveBytes(t, fake, lgplAsset, "build-lgpl-v2")

	var activePhase atomic.Int32
	activePhase.Store(1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		phase := activePhase.Load()
		var gplBytes, lgplBytes []byte
		switch phase {
		case 1:
			gplBytes, lgplBytes = v1Payload, v1LGPLPayload
		case 2:
			gplBytes, lgplBytes = v2Payload, v2LGPLPayload
		default:
			gplBytes, lgplBytes = v3Payload, v2LGPLPayload
		}
		if r.URL.Path == "/assets/"+assetName {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(gplBytes)
			return
		}
		if r.URL.Path == "/assets/"+lgplAsset {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(lgplBytes)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		body, _ := json.Marshal(map[string]any{
			"tag_name":     "latest",
			"name":         fmt.Sprintf("Build phase %d", phase),
			"draft":        false,
			"prerelease":   false,
			"published_at": "2026-12-13T00:00:00Z",
			"id":           phase,
			"assets": []any{
				map[string]any{
					"name":                 assetName,
					"digest":               "sha256:" + checksum.SumHex(gplBytes),
					"browser_download_url": "http://" + r.Host + "/assets/" + assetName,
				},
				map[string]any{
					"name":                 lgplAsset,
					"digest":               "sha256:" + checksum.SumHex(lgplBytes),
					"browser_download_url": "http://" + r.Host + "/assets/" + lgplAsset,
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

	// 0. Upgrade before anything is installed -> E1002.
	opts, stdout, _ := testOptions("upgrade", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 1, appcli.Run(t.Context(), opts))
	errObj := parseV2Error(t, stdout.Bytes())
	require.Equal(t, string(apperrors.E1002), errObj.Error.Code)

	// 1. Install v1 (gpl).
	opts, stdout, stderr := testOptions("one-key-install-ffmpeg", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var inst1Env struct {
		OK   bool              `json:"ok"`
		Data model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &inst1Env))
	require.DirExists(t, inst1Env.Data.RootDir)

	// 2. Upgrade when upstream has not changed -> already up to date.
	opts, stdout, stderr = testOptions("upgrade", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var upEnv struct {
		OK      bool              `json:"ok"`
		Command string            `json:"command"`
		Data    model.UpgradeData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &upEnv))
	require.Equal(t, "upgrade", upEnv.Command)
	require.True(t, upEnv.Data.UpToDate)
	require.False(t, upEnv.Data.UpdateAvailable)
	require.False(t, upEnv.Data.Applied)

	// 3. Upstream publishes v2. `--check` previews without mutating.
	activePhase.Store(2)
	opts, stdout, stderr = testOptions("upgrade", "--check", "--no-env")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.Contains(t, stdout.String(), "dry-run")
	require.Contains(t, stdout.String(), "will be deleted after switch")

	// 4. `upgrade --save-old` installs v2 and preserves v1.
	opts, stdout, stderr = testOptions("upgrade", "--save-old", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &upEnv))
	require.True(t, upEnv.Data.Applied)
	require.True(t, upEnv.Data.SaveOld)
	require.False(t, upEnv.Data.OldRemoved)
	require.DirExists(t, inst1Env.Data.RootDir, "v1 must remain with --save-old")
	require.DirExists(t, upEnv.Data.NewRootDir)
	v2Root := upEnv.Data.NewRootDir

	// 5. `detect` discovers both v1 and v2; `uninstall --installation-id <detect-id-of-v1>` works!
	opts, stdout, stderr = testOptions("detect", "--no-path", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var detEnv struct {
		OK   bool             `json:"ok"`
		Data model.DetectData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &detEnv))
	var v1DetectID string
	for _, item := range detEnv.Data.Installations {
		if strings.EqualFold(filepath.Clean(filepath.Dir(item.RootDir)), filepath.Clean(inst1Env.Data.RootDir)) {
			v1DetectID = item.ID
			break
		}
	}
	require.NotEmpty(t, v1DetectID, "detect must report v1 managed installation")

	// Verify `validate --installation-id <install.json ID>` also resolves seamlessly.
	opts, _, stderr = testOptions("validate", "--no-path", "--no-env", "--installation-id", upEnv.Data.NewInstallationID, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())

	// Dynamic completion for `uninstall --installation-id` returns managed IDs.
	origArgs := os.Args
	os.Args = []string{"one-more-ffmpeg", "uninstall", "--installation-id", "--generate-shell-completion"}
	opts, compOut, compErr := testOptions(os.Args[1:]...)
	compCode := appcli.Run(t.Context(), opts)
	os.Args = origArgs
	require.Equal(t, 0, compCode, compErr.String())
	require.Contains(t, compOut.String(), v1DetectID)

	// Uninstall v1 using its detect ID + --purge --apply!
	opts, stdout, stderr = testOptions("uninstall", "--installation-id", v1DetectID, "--purge", "--apply", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var unEnv struct {
		OK   bool                `json:"ok"`
		Data model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &unEnv))
	require.True(t, unEnv.Data.Applied)
	require.True(t, unEnv.Data.Purged)
	require.Equal(t, filepath.Clean(inst1Env.Data.RootDir), filepath.Clean(unEnv.Data.RootDir))
	_, statErr := os.Stat(inst1Env.Data.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
	require.DirExists(t, v2Root)

	// 6. Upstream publishes v3. Direct `upgrade` (no --save-old) upgrades to v3 AND deletes v2!
	activePhase.Store(3)
	opts, stdout, stderr = testOptions("upgrade", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &upEnv))
	require.True(t, upEnv.Data.Applied)
	require.False(t, upEnv.Data.SaveOld)
	require.True(t, upEnv.Data.OldRemoved)
	require.DirExists(t, upEnv.Data.NewRootDir)
	_, statErr = os.Stat(v2Root)
	require.ErrorIs(t, statErr, os.ErrNotExist, "v2 must be deleted by direct upgrade")

	// 7. Auto-inheritance test: switch to lgpl on phase 1, then upgrade on phase 2 without --variant.
	activePhase.Store(1)
	opts, stdout, stderr = testOptions("upgrade", "--variant", "lgpl", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &upEnv))
	require.Equal(t, lgplAsset, upEnv.Data.NewAssetName)

	activePhase.Store(2)
	opts, stdout, stderr = testOptions("upgrade", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &upEnv))
	require.True(t, upEnv.Data.Applied)
	require.Equal(t, lgplAsset, upEnv.Data.NewAssetName, "upgrade without --variant must inherit lgpl from current install")
	require.Equal(t, checksum.SumHex(v2LGPLPayload), upEnv.Data.NewAssetSHA256)
}
