package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func phase5HostTarget(t *testing.T) string {
	t.Helper()
	target, err := app.HostInstallTarget()
	require.NoError(t, err)
	return target
}

func TestInstallDryRunJSON(t *testing.T) {
	phase4Home(t)
	release := model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "btbn",
		Repository:      "FFmpeg-Builds/FFmpeg-Builds",
		Channel:         "daily",
		ReleaseTag:      "autobuild-2026-11-12-12-00",
		ReleaseID:       "1",
		PublishedAt:     "2026-11-12T12:00:00Z",
		AssetName:       "ffmpeg.zip",
		AssetURL:        "https://example.invalid/ffmpeg.zip",
		AssetSHA256:     strings.Repeat("a", 64),
		Variant:         "gpl",
		Linkage:         "static",
		Target:          phase5HostTarget(t),
		LicenseHint:     "gpl",
		Redistributable: true,
	}
	raw, err := json.Marshal(release)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "release.json")
	require.NoError(t, os.WriteFile(path, raw, 0o644))

	code, object, out := runJSON(t, "install", "--release", path, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, code, out)
	data := object["data"].(map[string]any)
	require.Equal(t, model.InstallSchema, data["schema"])
	require.Equal(t, true, data["dry_run"])
	require.Equal(t, "missing", data["current_pointer"])
	require.Contains(t, data["root_dir"], filepath.Join("apps", "btbn"))
	require.NotEmpty(t, data["installation_id"])
}

func TestEnvStatusAndDoctorJSON(t *testing.T) {
	phase4Home(t)

	code, object, out := runJSON(t, "env", "status", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, code, out)
	data := object["data"].(map[string]any)
	require.Equal(t, "omf.env/v2", object["schema"])
	require.Equal(t, "missing", data["current_type"])

	code, object, out = runJSON(t, "doctor", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, code, out)
	report := object["data"].(map[string]any)
	require.Equal(t, "omf.doctor/v2", object["schema"])
	require.Equal(t, false, report["healthy"])
	require.Len(t, report["checks"], 7)
}

func TestEnvSetDryRunAndUninstallDryRun(t *testing.T) {
	home := phase4Home(t)
	code, object, out := runJSON(t, "env", "set", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, code, out)
	data := object["data"].(map[string]any)
	require.Equal(t, true, data["dry_run"])
	require.Equal(t, false, data["applied"])
	require.NotEmpty(t, data["operations"])

	root := filepath.Join(home, "apps", "btbn", "tag", strings.Repeat("a", 16))
	require.NoError(t, os.MkdirAll(root, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "install.json"), []byte(`{"schema":"onemoreffmpeg.install-record/v1"}`), 0o644))
	code, object, out = runJSON(t, "uninstall", "--root", root, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, code, out)
	require.Equal(t, true, object["data"].(map[string]any)["dry_run"])
	require.DirExists(t, root)
}

func TestInstallRejectsNonfreeWithoutConsent(t *testing.T) {
	phase4Home(t)
	release := model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "bnqdzj-nonfree",
		Repository:      "BnqDzj/FFmpeg-Builds-nonfree",
		Channel:         "daily",
		ReleaseTag:      "autobuild-2026-11-12-12-00",
		ReleaseID:       "1",
		PublishedAt:     "2026-11-12T12:00:00Z",
		AssetName:       "ffmpeg.zip",
		AssetURL:        "https://example.invalid/ffmpeg.zip",
		AssetSHA256:     strings.Repeat("b", 64),
		Variant:         "nonfree",
		Linkage:         "static",
		Target:          phase5HostTarget(t),
		LicenseHint:     "nonfree",
		Redistributable: false,
	}
	raw, err := json.Marshal(release)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "release.json")
	require.NoError(t, os.WriteFile(path, raw, 0o644))

	code, object, _ := runJSON(t, "install", "--release", path, "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, code)
	require.Equal(t, "OMF-E7001", v2ErrCode(object))
}

func TestInstallSystemApplyRequiresElevation(t *testing.T) {
	phase4Home(t)
	release := model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        "btbn",
		Repository:      "FFmpeg-Builds/FFmpeg-Builds",
		Channel:         "daily",
		ReleaseTag:      "autobuild-2026-11-12-12-00",
		ReleaseID:       "1",
		PublishedAt:     "2026-11-12T12:00:00Z",
		AssetName:       "ffmpeg.zip",
		AssetURL:        "https://example.invalid/ffmpeg.zip",
		AssetSHA256:     strings.Repeat("a", 64),
		Variant:         "gpl",
		Linkage:         "static",
		Target:          phase5HostTarget(t),
		LicenseHint:     "gpl",
		Redistributable: true,
	}
	raw, err := json.Marshal(release)
	require.NoError(t, err)
	path := filepath.Join(t.TempDir(), "release.json")
	require.NoError(t, os.WriteFile(path, raw, 0o644))

	code, object, _ := runJSON(t, "install", "--release", path, "--system", "--apply", "--output-format", "json", "--detail", "full")
	if code != 0 {
		require.Equal(t, 2, code)
		require.Equal(t, "OMF-E6003", v2ErrCode(object))
	}
}
