package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

type memoryEnvStore struct {
	vars map[string]string
}

func newMemoryEnvStore() *memoryEnvStore {
	return &memoryEnvStore{vars: map[string]string{}}
}

func (s *memoryEnvStore) Get(name string) (string, bool, error) {
	v, ok := s.vars[name]
	return v, ok, nil
}

func (s *memoryEnvStore) Set(name, value string) error {
	s.vars[name] = value
	return nil
}

func (s *memoryEnvStore) Remove(name string) error {
	delete(s.vars, name)
	return nil
}

var _ platform.EnvStore = (*memoryEnvStore)(nil)

func TestOneKeyInstallAndUninstallWithActiveCurrent(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	fake := testutil.NewFakeFFmpeg(t)
	archivePath, sha := buildTestArchive(t, fake)
	release := testRelease(sha)
	dataRoot := t.TempDir()
	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("n9.0.2", "n9.0.2", "n9.0.2")}
	store := newMemoryEnvStore()

	dryInstall, err := app.OneKeyInstall(t.Context(), app.OneKeyInstallRequest{
		Install: app.InstallRequest{
			DataRoot:     dataRoot,
			Release:      release,
			ArtifactPath: archivePath,
			Apply:        false,
			Runner:       runner,
		},
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)
	require.True(t, dryInstall.Install.DryRun)
	require.True(t, dryInstall.Env.DryRun)
	require.Empty(t, store.vars)

	installed, err := app.OneKeyInstall(t.Context(), app.OneKeyInstallRequest{
		Install: app.InstallRequest{
			DataRoot:     dataRoot,
			Release:      release,
			ArtifactPath: archivePath,
			Apply:        true,
			Runner:       runner,
		},
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)
	require.False(t, installed.Install.DryRun)
	require.FileExists(t, filepath.Join(installed.Install.RootDir, "install.json"))
	require.True(t, installed.Env.Applied)
	require.NotEmpty(t, installed.Env.Operations)

	dryUninstall, err := app.OneKeyUninstall(t.Context(), app.OneKeyUninstallRequest{
		DataRoot:  dataRoot,
		Apply:     false,
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)
	require.True(t, dryUninstall.Uninstall.DryRun)
	require.Equal(t, installed.Install.RootDir, dryUninstall.Uninstall.RootDir)
	require.DirExists(t, installed.Install.RootDir)

	uninstalled, err := app.OneKeyUninstall(t.Context(), app.OneKeyUninstallRequest{
		DataRoot:  dataRoot,
		Apply:     true,
		NoShellRC: true,
		EnvStore:  store,
	})
	require.NoError(t, err)
	require.True(t, uninstalled.Uninstall.Applied)
	require.Equal(t, installed.Install.RootDir, uninstalled.Uninstall.RootDir)
	require.NotEmpty(t, uninstalled.Uninstall.JournalID)
	require.True(t, uninstalled.Env.Applied)
	_, statErr := os.Stat(installed.Install.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestResolveOneKeyUninstallRootFallbackAndErrors(t *testing.T) {
	dataRoot := t.TempDir()

	// 0 installations -> E1002
	_, err := app.ResolveOneKeyUninstallRoot(dataRoot, "")
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E1002, typed.Code)

	// 1 installation without active `current` -> auto-selected
	first := filepath.Join(dataRoot, "apps", "official", "latest", "aaaa1111")
	require.NoError(t, os.MkdirAll(first, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(first, "install.json"), []byte(`{}`), 0o644))

	found, err := app.ResolveOneKeyUninstallRoot(dataRoot, "")
	require.NoError(t, err)
	require.Equal(t, first, found)

	// >1 installations without active `current` -> E7001 ambiguous
	second := filepath.Join(dataRoot, "apps", "custom", "tag2", "bbbb2222")
	require.NoError(t, os.MkdirAll(second, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(second, "install.json"), []byte(`{}`), 0o644))

	_, err = app.ResolveOneKeyUninstallRoot(dataRoot, "")
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)

	// Active `current` resolves ambiguity cleanly.
	require.NoError(t, os.WriteFile(filepath.Join(dataRoot, "current.pointer"), []byte(first+"\n"), 0o644))
	kind, target := install.InspectCurrent(dataRoot)
	require.Equal(t, model.CurrentPointerFile, kind)
	require.Equal(t, first, target)

	found, err = app.ResolveOneKeyUninstallRoot(dataRoot, "")
	require.NoError(t, err)
	require.Equal(t, first, found)
}

type failingEnvStore struct{}

func (failingEnvStore) Get(string) (string, bool, error) { return "", false, nil }
func (failingEnvStore) Set(string, string) error         { return errors.New("env store failure") }
func (failingEnvStore) Remove(string) error              { return errors.New("env store failure") }

func TestOneKeyInstallRollsBackOnEnvFailure(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	archivePath, sha := buildTestArchive(t, fake)
	release := testRelease(sha)
	dataRoot := t.TempDir()
	runner := ffexec.Runner{Timeout: 5 * time.Second, Env: fake.VersionEnv("n9.0.2", "n9.0.2", "n9.0.2")}
	if runtime.GOOS != "windows" {
		// On POSIX, WriteEnv writes shims into HOME/.local/bin instead of using EnvStore.
		// Set HOME after NewFakeFFmpeg so `go build` still sees a valid build cache, and
		// make .local/bin read-only so shim creation fails reliably for non-root users.
		homeDir := t.TempDir()
		binDir := filepath.Join(homeDir, ".local", "bin")
		require.NoError(t, os.MkdirAll(binDir, 0o755))
		require.NoError(t, os.Chmod(binDir, 0o555))
		t.Cleanup(func() { _ = os.Chmod(binDir, 0o755) })
		t.Setenv("HOME", homeDir)
	}

	_, err := app.OneKeyInstall(t.Context(), app.OneKeyInstallRequest{
		Install: app.InstallRequest{
			DataRoot:     dataRoot,
			Release:      release,
			ArtifactPath: archivePath,
			Apply:        true,
			Runner:       runner,
		},
		NoShellRC: true,
		EnvStore:  failingEnvStore{},
	})
	require.Error(t, err)

	// The failed env write must roll back the freshly installed directory and current pointer.
	kind, target := install.InspectCurrent(dataRoot)
	require.Equal(t, model.CurrentMissing, kind)
	require.Empty(t, target)
}
