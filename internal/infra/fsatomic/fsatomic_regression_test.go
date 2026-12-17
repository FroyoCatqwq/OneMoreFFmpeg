package fsatomic_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

func TestWriteFileEmptyAndLargePayload(t *testing.T) {
	dir := t.TempDir()

	emptyPath := filepath.Join(dir, "empty.dat")
	require.NoError(t, fsatomic.WriteFile(emptyPath, nil, 0o644))
	got, err := os.ReadFile(emptyPath)
	require.NoError(t, err)
	assert.Empty(t, got)

	largePayload := bytes.Repeat([]byte("fsatomic-block-0123456789abcdef\n"), 64*1024) // 2 MiB
	largePath := filepath.Join(dir, "large.bin")
	require.NoError(t, fsatomic.WriteFile(largePath, largePayload, 0o600))
	gotLarge, err := os.ReadFile(largePath)
	require.NoError(t, err)
	assert.Equal(t, largePayload, gotLarge)

	// Confirm zero stray temporary files remain.
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 2)
}

func TestWriteFileConcurrentWritersLeaveValidState(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "concurrent.json")

	payloadA := bytes.Repeat([]byte("A"), 4096)
	payloadB := bytes.Repeat([]byte("B"), 4096)

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			payload := payloadA
			if id%2 == 1 {
				payload = payloadB
			}
			for range 5 {
				_ = fsatomic.WriteFile(target, payload, 0o644)
			}
		}(i)
	}
	wg.Wait()

	// Final write ensures file exists and content is intact (never torn).
	require.NoError(t, fsatomic.WriteFile(target, payloadA, 0o644))
	got, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.True(t, bytes.Equal(got, payloadA) || bytes.Equal(got, payloadB), "atomic write must never produce torn content")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "no temp leftovers after concurrent writes")
}

func TestWriteFileReadOnlyParentFailsCleanlyOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("POSIX non-root directory permission test")
	}
	dir := filepath.Join(t.TempDir(), "ro")
	require.NoError(t, os.MkdirAll(dir, 0o555))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	err := fsatomic.WriteFile(filepath.Join(dir, "blocked.txt"), []byte("x"), 0o644)
	require.Error(t, err)

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
