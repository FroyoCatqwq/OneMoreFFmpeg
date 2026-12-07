package env

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// safeRollbackPath reports whether a path recorded in a journal may be touched
// during a rollback.
func safeRollbackPath(path, dataRoot string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) {
		return false
	}
	if dataRoot != "" {
		root := filepath.Clean(dataRoot)
		if rel, err := filepath.Rel(root, clean); err == nil {
			if rel == "." {
				return true
			}
			if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return true
			}
		}
	}
	return safeShellProfile(clean)
}

// safeBackupPath verifies that a shell rc backup file lives strictly inside
// <dataRoot>/journal with no symlink components or symlink escapes.
func safeBackupPath(path, dataRoot string) bool {
	if strings.TrimSpace(path) == "" || strings.TrimSpace(dataRoot) == "" {
		return false
	}
	clean := filepath.Clean(path)
	if !filepath.IsAbs(clean) || !filepath.IsAbs(dataRoot) {
		return false
	}
	journalDir := filepath.Join(filepath.Clean(dataRoot), "journal")
	return platform.LexicallyInside(journalDir, clean) &&
		platform.ResolvedInside(journalDir, clean) &&
		platform.NoSymlinkComponents(journalDir, clean)
}

// safeShellProfile is the narrower check for callers that only know the profile
// path (the uninstall rollback path has no data root in scope).
func safeShellProfile(path string) bool {
	return safeShellProfileForScope(path, false) || safeShellProfileForScope(path, true)
}

func safeShellProfileForScope(path string, systemScope bool) bool {
	clean := filepath.Clean(path)
	if clean == "" || !filepath.IsAbs(clean) {
		return false
	}
	if systemScope {
		return samePath(clean, "/etc/profile.d/onemoreffmpeg.sh")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return samePath(clean, filepath.Join(home, ".profile"))
	}
	return false
}

// safeShimDir accepts exactly the directories shimDirectory() can produce:
// ~/.local/bin (user scope) and /usr/local/bin (system scope).
func safeShimDir(path string) bool {
	return safeShimDirForScope(path, false) || safeShimDirForScope(path, true)
}

func safeShimDirForScope(path string, systemScope bool) bool {
	clean := filepath.Clean(path)
	if clean == "" || !filepath.IsAbs(clean) {
		return false
	}
	if systemScope {
		return samePath(clean, "/usr/local/bin")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return samePath(clean, filepath.Join(home, ".local", "bin"))
	}
	return false
}
