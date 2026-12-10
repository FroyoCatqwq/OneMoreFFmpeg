package selfupdate_test

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	ggithub "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/github"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/selfupdate"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
)

func TestCheckFindsNewerStable(t *testing.T) {
	version := "1.0.3"
	name := selfupdateAssetName(t, version)
	digest := sha256.Sum256([]byte("fake")) // digest value only checked for length
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"tag_name":"v1.0.3","draft":false,"prerelease":false,
		  "assets":[{"name":"` + name + `","digest":"sha256:` + hex.EncodeToString(digest[:]) + `",
		  "browser_download_url":"https://example.invalid/x"}]}]`))
	}))
	defer api.Close()
	client, err := ggithub.NewClient(api.URL, "")
	require.NoError(t, err)

	u, err := (selfupdate.Options{
		CurrentVersion: "1.0.2", GOOS: runtime.GOOS, GOARCH: "amd64", Client: client,
	}).Check(t.Context())
	require.NoError(t, err)
	require.NotNil(t, u)
	require.Equal(t, "1.0.3", u.Version)
	require.Equal(t, "https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/main/docs/releases/CHANGELOG.md", (selfupdate.Options{}).ChangelogURL())
	require.Equal(t, "https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases", (selfupdate.Options{}).ReleasesURL())
}

func TestCheckNoUpdateWhenCurrentIsLatest(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"tag_name":"v1.0.3","draft":false,"prerelease":false,"assets":[]}]`))
	}))
	defer api.Close()
	client, err := ggithub.NewClient(api.URL, "")
	require.NoError(t, err)
	u, err := (selfupdate.Options{
		CurrentVersion: "1.0.3", GOOS: runtime.GOOS, GOARCH: "amd64", Client: client,
	}).Check(t.Context())
	require.NoError(t, err)
	require.Nil(t, u)
}

func selfupdateAssetName(t *testing.T, version string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		return "one-more-ffmpeg-v" + version + "-windows-amd64.exe"
	}
	return "one-more-ffmpeg-v" + version + "-linux-amd64"
}

func TestUpdateLockPreventsConcurrentApplyAndRecoverWhileCheckRemainsUnlocked(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "omf")
	require.NoError(t, os.WriteFile(exe, []byte("old"), 0o755))
	lockPath := exe + ".update.lock"

	releaseLock, err := lock.FilePath(lockPath)
	require.NoError(t, err)
	defer releaseLock()

	// Check must not require the update lock.
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[]`))
	}))
	defer api.Close()
	client, err := ggithub.NewClient(api.URL, "")
	require.NoError(t, err)

	opts := selfupdate.Options{
		CurrentVersion: "1.0.2",
		Executable:     exe,
		LockPath:       lockPath,
		LockTimeout:    40 * time.Millisecond,
		Client:         client,
	}
	_, err = opts.Check(t.Context())
	require.NoError(t, err, "Check must never block on update lock")

	// Apply must fail with OMF-E6009 when lock is held.
	err = opts.Apply(t.Context(), &selfupdate.Update{
		Version:   "1.0.3",
		AssetName: selfupdateAssetName(t, "1.0.3"),
		AssetURL:  "https://example.invalid/omf",
		SHA256:    "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	typed, ok := apperrors.As(err)
	require.True(t, ok, "expected typed error, got %v", err)
	require.Equal(t, apperrors.E6009, typed.Code)

	// Recover must also respect the same lock.
	_, err = opts.Recover()
	typed, ok = apperrors.As(err)
	require.True(t, ok, "expected typed error, got %v", err)
	require.Equal(t, apperrors.E6009, typed.Code)
}

func TestApplyRejectsUnsafeRedirectWithTypedError(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "omf")
	require.NoError(t, os.WriteFile(exe, []byte("old"), 0o755))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "ftp://localhost/evil.bin", http.StatusFound)
	}))
	defer srv.Close()

	err := (selfupdate.Options{
		Executable: exe,
		Dir:        dir,
		HTTPClient: srv.Client(),
	}).Apply(t.Context(), &selfupdate.Update{
		Version:   "1.0.3",
		AssetName: "one-more-ffmpeg-v1.0.3-linux-amd64",
		AssetURL:  srv.URL + "/start",
		SHA256:    "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	typed, ok := apperrors.As(err)
	require.True(t, ok, "expected typed error, got %v", err)
	require.Equal(t, apperrors.E4001, typed.Code)
}
