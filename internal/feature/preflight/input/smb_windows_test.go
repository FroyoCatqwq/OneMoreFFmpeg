//go:build windows

package input_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight/input"
)

func TestExtractUNCShareRoot(t *testing.T) {
	root, ok := input.ExtractUNCShareRoot(`\\10.54.74.238\share\folder\movie.mkv`)
	require.True(t, ok)
	require.Equal(t, `\\10.54.74.238\share`, root)
	require.Equal(t, `\\10.54.74.238\`, input.UNCServerPrefix(root))

	root2, ok := input.ExtractUNCShareRoot(`\\dh4300p-frcat\FroyoSMB\音乐库\test.flac`)
	require.True(t, ok)
	require.Equal(t, `\\dh4300p-frcat\FroyoSMB`, root2)

	for _, bad := range []string{
		`\\server-only`,
		`\\server\`,
		`\\.\PhysicalDrive0`,
		`\\?\C:\Windows\win.ini`,
		`I:\local\file.mkv`,
	} {
		_, ok := input.ExtractUNCShareRoot(bad)
		require.False(t, ok, bad)
	}
}
