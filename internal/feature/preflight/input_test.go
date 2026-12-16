package preflight

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRejectUnmountedSMBURL(t *testing.T) {
	_, err := inspectInputTransport("smb://nas/share/movie.mkv", "smb://nas/share/movie.mkv")
	require.Error(t, err)
	require.Contains(t, err.Error(), "smb://")
}

func TestIsAuthenticatedSMBUser(t *testing.T) {
	require.False(t, isAuthenticatedSMBUser(""))
	require.False(t, isAuthenticatedSMBUser("guest"))
	require.False(t, isAuthenticatedSMBUser("Guest"))
	require.False(t, isAuthenticatedSMBUser("ANONYMOUS"))
	require.True(t, isAuthenticatedSMBUser("fr0yo"))
	require.True(t, isAuthenticatedSMBUser("actual-deploy"))
}

func TestCopyFileChunkedIntegrity(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.bin")
	dst := filepath.Join(dir, "staged.bin")

	payload := bytes.Repeat([]byte("OneMoreFFmpeg-SMB-Chunk-Test-0123456789!"), 4096)
	require.NoError(t, os.WriteFile(src, payload, 0o600))

	chunks, written, err := copyFileChunked(context.Background(), src, dst, int64(len(payload)), 32*1024, 4)
	require.NoError(t, err)
	require.GreaterOrEqual(t, chunks, 4)
	require.Equal(t, int64(len(payload)), written)

	got, err := os.ReadFile(dst)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}
