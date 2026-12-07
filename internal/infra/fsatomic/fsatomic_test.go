package fsatomic_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

func TestWriteFileCreatesAndOverwritesWithoutTempLeftovers(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "nested", "manifest.json")

	require.NoError(t, fsatomic.WriteFile(target, []byte("v1"), 0o644))
	got, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, []byte("v1"), got)

	require.NoError(t, fsatomic.WriteFile(target, []byte("v2"), 0o600))
	got, err = os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, []byte("v2"), got)

	if runtime.GOOS != "windows" {
		info, err := os.Stat(target)
		require.NoError(t, err)
		require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	entries, err := os.ReadDir(filepath.Dir(target))
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestWriteFileRejectsDirectoryTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "existing-dir")
	require.NoError(t, os.MkdirAll(target, 0o755))

	err := fsatomic.WriteFile(target, []byte("payload"), 0o644)
	require.Error(t, err)

	// No stray .tmp files left behind on error.
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestReservePathProducesUniqueNonExistentPath(t *testing.T) {
	dir := t.TempDir()
	p1, err := fsatomic.ReservePath(dir, "item.*.bak")
	require.NoError(t, err)
	p2, err := fsatomic.ReservePath(dir, "item.*.bak")
	require.NoError(t, err)
	require.NotEqual(t, p1, p2)
	_, err = os.Lstat(p1)
	require.ErrorIs(t, err, os.ErrNotExist)
}
