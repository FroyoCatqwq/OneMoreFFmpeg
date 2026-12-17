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
		CurrentVersion: "1.0.2", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Client: client,
	}).Check(t.Context())
	require.NoError(t, err)
	require.NotNil(t, u)
	require.Equal(t, "1.0.3", u.Version)
	require.Equal(t, "https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/CHANGELOG.md", (selfupdate.Options{}).ChangelogURL())
	require.Equal(t, "https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases", (selfupdate.Options{}).ReleasesURL())
}

func TestCheckSupportsARM64LinuxAndMacOSRejectsDarwinAMD64(t *testing.T) {
	digest := sha256.Sum256([]byte("arm64-bin"))
	sum := hex.EncodeToString(digest[:])
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"tag_name":"v1.3.1","draft":false,"prerelease":false,"assets":[
			{"name":"one-more-ffmpeg-v1.3.1-linux-arm64","digest":"sha256:` + sum + `","browser_download_url":"https://example.invalid/linux-arm64"},
			{"name":"one-more-ffmpeg-v1.3.1-darwin-arm64","digest":"sha256:` + sum + `","browser_download_url":"https://example.invalid/darwin-arm64"}
		]}]`))
	}))
	defer api.Close()
	client, err := ggithub.NewClient(api.URL, "")
	require.NoError(t, err)

	uLin, err := (selfupdate.Options{CurrentVersion: "1.3.0", GOOS: "linux", GOARCH: "arm64", Client: client}).Check(t.Context())
	require.NoError(t, err)
	require.NotNil(t, uLin)
	require.Equal(t, "one-more-ffmpeg-v1.3.1-linux-arm64", uLin.AssetName)

	uMac, err := (selfupdate.Options{CurrentVersion: "1.3.0", GOOS: "darwin", GOARCH: "arm64", Client: client}).Check(t.Context())
	require.NoError(t, err)
	require.NotNil(t, uMac)
	require.Equal(t, "one-more-ffmpeg-v1.3.1-darwin-arm64", uMac.AssetName)

	_, err = (selfupdate.Options{CurrentVersion: "1.3.0", GOOS: "darwin", GOARCH: "amd64", Client: client}).Check(t.Context())
	require.Error(t, err)
}

func TestCheckNoUpdateWhenCurrentIsLatest(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"tag_name":"v1.0.3","draft":false,"prerelease":false,"assets":[]}]`))
	}))
	defer api.Close()
	client, err := ggithub.NewClient(api.URL, "")
	require.NoError(t, err)
	u, err := (selfupdate.Options{
		CurrentVersion: "1.0.3", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Client: client,
	}).Check(t.Context())
	require.NoError(t, err)
	require.Nil(t, u)
}

func selfupdateAssetName(t *testing.T, version string) string {
	t.Helper()
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "one-more-ffmpeg-v" + version + "-windows-amd64.exe"
	case "linux/amd64":
		return "one-more-ffmpeg-v" + version + "-linux-amd64"
	case "linux/arm64":
		return "one-more-ffmpeg-v" + version + "-linux-arm64"
	case "darwin/arm64":
		return "one-more-ffmpeg-v" + version + "-darwin-arm64"
	default:
		return "one-more-ffmpeg-v" + version + "-linux-amd64"
	}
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

func TestCheckPrereleaseAndStableChannels(t *testing.T) {
	pre1Name := selfupdateAssetName(t, "1.2.14-pre1")
	pre2Name := selfupdateAssetName(t, "1.2.14-pre2")
	stableName := selfupdateAssetName(t, "1.2.14")
	digest := sha256.Sum256([]byte("fake-bin"))
	sum := hex.EncodeToString(digest[:])

	makeServer := func(body string) (*httptest.Server, *ggithub.Client) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}))
		client, err := ggithub.NewClient(srv.URL, "")
		require.NoError(t, err)
		return srv, client
	}

	preOnlyJSON := `[
		{"tag_name":"v1.2.14-pre2","draft":false,"prerelease":true,"assets":[{"name":"` + pre2Name + `","digest":"sha256:` + sum + `","browser_download_url":"https://example.invalid/pre2"}]},
		{"tag_name":"v1.2.14-pre1","draft":false,"prerelease":true,"assets":[{"name":"` + pre1Name + `","digest":"sha256:` + sum + `","browser_download_url":"https://example.invalid/pre1"}]},
		{"tag_name":"v1.2.13","draft":false,"prerelease":false,"assets":[]}
	]`
	srv1, client1 := makeServer(preOnlyJSON)
	defer srv1.Close()

	// 1) Stable user on default channel ignores prereleases.
	u, err := (selfupdate.Options{
		CurrentVersion: "1.2.13", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Client: client1,
	}).Check(t.Context())
	require.NoError(t, err)
	require.Nil(t, u)

	// 2) Stable user with IncludePrerelease gets highest prerelease (v1.2.14-pre2).
	u, err = (selfupdate.Options{
		CurrentVersion: "1.2.13", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Client: client1, IncludePrerelease: true,
	}).Check(t.Context())
	require.NoError(t, err)
	require.NotNil(t, u)
	require.Equal(t, "1.2.14-pre2", u.Version)
	require.True(t, u.Prerelease)

	// 3) User already on v1.2.14-pre1 defaults to prerelease channel and sees v1.2.14-pre2.
	optsPre := selfupdate.Options{
		CurrentVersion: "1.2.14-pre1", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Client: client1,
	}
	require.Equal(t, selfupdate.ChannelPrerelease, optsPre.EffectiveChannel())
	u, err = optsPre.Check(t.Context())
	require.NoError(t, err)
	require.NotNil(t, u)
	require.Equal(t, "1.2.14-pre2", u.Version)
	require.True(t, u.Prerelease)

	// 4) Prerelease user explicitly forcing --channel stable skips v1.2.14-pre2 when no stable exists yet.
	u, err = (selfupdate.Options{
		CurrentVersion: "1.2.14-pre1", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Client: client1, Channel: selfupdate.ChannelStable,
	}).Check(t.Context())
	require.NoError(t, err)
	require.Nil(t, u)

	// 5) Once v1.2.14 stable ships, both stable and prerelease channels prefer v1.2.14 over v1.2.14-pre2.
	withStableJSON := `[
		{"tag_name":"v1.2.14","draft":false,"prerelease":false,"assets":[{"name":"` + stableName + `","digest":"sha256:` + sum + `","browser_download_url":"https://example.invalid/stable"}]},
		{"tag_name":"v1.2.14-pre2","draft":false,"prerelease":true,"assets":[{"name":"` + pre2Name + `","digest":"sha256:` + sum + `","browser_download_url":"https://example.invalid/pre2"}]}
	]`
	srv2, client2 := makeServer(withStableJSON)
	defer srv2.Close()

	u, err = (selfupdate.Options{
		CurrentVersion: "1.2.14-pre1", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Client: client2,
	}).Check(t.Context())
	require.NoError(t, err)
	require.NotNil(t, u)
	require.Equal(t, "1.2.14", u.Version)
	require.False(t, u.Prerelease)

	// 6) Invalid channel returns OMF-E7005.
	_, err = (selfupdate.Options{
		CurrentVersion: "1.2.13", GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Client: client2, Channel: "nightly",
	}).Check(t.Context())
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7005, typed.Code)
}
