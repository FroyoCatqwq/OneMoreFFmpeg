//go:build windows

package preflight

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestExtractUNCShareRoot(t *testing.T) {
	root, ok := extractUNCShareRoot(`\\10.54.74.238\share\folder\movie.mkv`)
	require.True(t, ok)
	require.Equal(t, `\\10.54.74.238\share`, root)
	require.Equal(t, `\\10.54.74.238\`, uncServerPrefix(root))

	root2, ok := extractUNCShareRoot(`\\dh4300p-frcat\FroyoSMB\音乐库\test.flac`)
	require.True(t, ok)
	require.Equal(t, `\\dh4300p-frcat\FroyoSMB`, root2)

	for _, bad := range []string{
		`\\server-only`,
		`\\server\`,
		`\\.\PhysicalDrive0`,
		`\\?\C:\Windows\win.ini`,
		`I:\local\file.mkv`,
	} {
		_, ok := extractUNCShareRoot(bad)
		require.False(t, ok, bad)
	}
}
