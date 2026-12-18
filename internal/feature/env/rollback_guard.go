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
		return samePath(clean, "/etc/profile.d/onemoreffmpeg.sh") ||
			samePath(clean, "/etc/fish/conf.d/onemoreffmpeg.fish") ||
			samePath(clean, "/etc/zsh/zshenv")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return samePath(clean, filepath.Join(home, ".profile")) ||
			samePath(clean, filepath.Join(home, ".bashrc")) ||
			samePath(clean, filepath.Join(home, ".zshrc")) ||
			samePath(clean, filepath.Join(home, ".zprofile")) ||
			samePath(clean, filepath.Join(home, ".config", "fish", "conf.d", "onemoreffmpeg.fish"))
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

// safeWindowsSelfShimPath allows rollback only of a managed `one-more-ffmpeg.cmd`
// file at an absolute path with no symlink escape.
func safeWindowsSelfShimPath(path string) bool {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || !filepath.IsAbs(clean) {
		return false
	}
	if !strings.EqualFold(filepath.Base(clean), "one-more-ffmpeg.cmd") {
		return false
	}
	if info, err := os.Lstat(clean); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	return true
}

// safeWindowsSelfAliasPath allows rollback only of a managed `one-more-ffmpeg.exe`
// hardlink alias at an absolute path with no symlink escape.
func safeWindowsSelfAliasPath(path string) bool {
	clean := filepath.Clean(strings.TrimSpace(path))
	if clean == "" || !filepath.IsAbs(clean) {
		return false
	}
	if !strings.EqualFold(filepath.Base(clean), "one-more-ffmpeg.exe") {
		return false
	}
	if info, err := os.Lstat(clean); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	return true
}

// safeWindowsSelfAliasTarget verifies that a journaled hardlink target is a
// sibling `.exe` file inside the same directory as aliasPath.
func safeWindowsSelfAliasTarget(aliasPath, targetPath string) bool {
	cleanAlias := filepath.Clean(strings.TrimSpace(aliasPath))
	cleanTarget := filepath.Clean(strings.TrimSpace(targetPath))
	if cleanTarget == "" || !filepath.IsAbs(cleanTarget) {
		return false
	}
	if !strings.EqualFold(filepath.Dir(cleanAlias), filepath.Dir(cleanTarget)) {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(filepath.Base(cleanTarget)), ".exe") {
		return false
	}
	if info, err := os.Lstat(cleanTarget); err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return false
	}
	return true
}
