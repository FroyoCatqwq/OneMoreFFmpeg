//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestJunctionSubstituteName(t *testing.T) {
	require.Equal(t, `\??\C:\ffmpeg`, junctionSubstituteName(`C:\ffmpeg`))
	// UNC targets must use the \??\UNC\ prefix, not \??\ directly.
	require.Equal(t, `\??\UNC\server\share\ffmpeg`, junctionSubstituteName(`\\server\share\ffmpeg`))
	require.Equal(t, `\??\UNC\server\share\ffmpeg`, junctionSubstituteName(`//server/share/ffmpeg`))
}

func TestCreateJunctionCleansUpUntrustedMountPoint(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	require.NoError(t, os.Mkdir(target, 0o755))

	// Win32 ERROR_UNTRUSTED_MOUNT_POINT (648): "An untrusted mount point was encountered."
	const errorUntrustedMountPoint = windows.Errno(648)
	orig := statJunctionTarget
	statJunctionTarget = func(string) (os.FileInfo, error) {
		return nil, errorUntrustedMountPoint
	}
	t.Cleanup(func() { statJunctionTarget = orig })

	link := filepath.Join(dir, "current")
	err := createJunction(link, target)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not traversable")

	// The untrusted junction directory must be removed so CreateLink's
	// os.Symlink fallback (or install's pointer_file fallback) is not blocked.
	_, lstatErr := os.Lstat(link)
	require.ErrorIs(t, lstatErr, os.ErrNotExist)
}
