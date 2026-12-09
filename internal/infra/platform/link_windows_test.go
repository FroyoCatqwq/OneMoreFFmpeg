//go:build windows

package platform_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

func skipIfNoWindowsLinkSupport(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	if typed, ok := apperrors.As(err); ok {
		lower := strings.ToLower(typed.Cause)
		if strings.Contains(lower, "required privilege is not held") {
			t.Skipf("sandbox blocks junctions and host lacks symlink privilege: %v", err)
		}
	}
}

func canonicalWindowsPath(t *testing.T, p string) string {
	t.Helper()
	cleaned := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		cleaned = resolved
	} else if abs, err := filepath.Abs(cleaned); err == nil {
		cleaned = abs
	}
	return strings.ToLower(cleaned)
}

// The sandbox may block junction reparse points; CreateLink must still succeed
// via the directory-symlink fallback (developer mode / sudo / gsudo).
func TestCreateLinkFallsBackToSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	require.NoError(t, os.Mkdir(target, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(target, "marker.txt"), []byte("ok"), 0o644))

	link := filepath.Join(dir, "current")
	err := platform.CreateLink(link, target)
	skipIfNoWindowsLinkSupport(t, err)
	require.NoError(t, err)

	resolved, err := platform.ResolveLink(link)
	require.NoError(t, err)
	require.Equal(t, canonicalWindowsPath(t, target), canonicalWindowsPath(t, resolved))
	body, err := os.ReadFile(filepath.Join(link, "marker.txt"))
	require.NoError(t, err)
	require.Equal(t, "ok", string(body))
}

func TestReplaceLinkReportsActualKind(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	require.NoError(t, os.Mkdir(target, 0o755))

	link := filepath.Join(dir, "current")
	kind, err := platform.ReplaceLink(link, target)
	skipIfNoWindowsLinkSupport(t, err)
	require.NoError(t, err)
	require.Contains(t, []platform.LinkKind{platform.LinkKindSymlink, platform.LinkKindJunction}, kind)

	resolved, err := platform.ResolveLink(link)
	require.NoError(t, err)
	require.Equal(t, canonicalWindowsPath(t, target), canonicalWindowsPath(t, resolved))

	other := filepath.Join(dir, "other")
	require.NoError(t, os.Mkdir(other, 0o755))
	kind2, err := platform.ReplaceLink(link, other)
	require.NoError(t, err)
	require.Contains(t, []platform.LinkKind{platform.LinkKindSymlink, platform.LinkKindJunction}, kind2)
	resolved, err = platform.ResolveLink(link)
	require.NoError(t, err)
	require.Equal(t, canonicalWindowsPath(t, other), canonicalWindowsPath(t, resolved))
}
