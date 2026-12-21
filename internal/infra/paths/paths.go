// Package paths resolves the OneMoreFFmpeg data root and the directories that
// live under it. Every command must use this package instead of assembling
// platform paths locally.
package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// HomeEnv overrides the data root. It must be an absolute path.
const HomeEnv = "ONE_MORE_FFMPEG_HOME"

// SystemDataRootPOSIX is the default FHS data root used on POSIX platforms
// (Linux/macOS) when --system is requested and ONE_MORE_FFMPEG_HOME is unset.
// Storing system-wide installs under /usr/local/share instead of /root/.local/share
// keeps /root strictly private (0550/0700) while allowing non-root users to
// execute /usr/local/bin/ffmpeg shims.
const SystemDataRootPOSIX = "/usr/local/share/onemoreffmpeg"

// Layout is the resolved on-disk layout. All fields are absolute.
type Layout struct {
	DataRoot      string
	CacheDir      string
	DownloadsDir  string
	ProvidersFile string
}

// Resolve returns the layout for the current process (user scope).
func Resolve() (Layout, error) {
	return ResolveForScope(false)
}

// ResolveForScope returns the layout for the current process. When system is
// true on POSIX platforms and ONE_MORE_FFMPEG_HOME is unset, the layout defaults
// to SystemDataRootPOSIX (/usr/local/share/onemoreffmpeg).
func ResolveForScope(system bool) (Layout, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return resolveForScope(runtime.GOOS, home, system, os.Getenv)
}

// DataRoot returns the root of the managed directory tree (user scope).
func DataRoot() (string, error) {
	return DataRootForScope(false)
}

// DataRootForScope returns the root of the managed directory tree for user or
// system scope.
func DataRootForScope(system bool) (string, error) {
	layout, err := ResolveForScope(system)
	if err != nil {
		return "", err
	}
	return layout.DataRoot, nil
}

// CacheDir returns the directory for disposable caches.
func CacheDir() (string, error) {
	layout, err := Resolve()
	if err != nil {
		return "", err
	}
	return layout.CacheDir, nil
}

// DownloadsDir returns the directory for downloaded artifacts (user scope).
func DownloadsDir() (string, error) {
	return DownloadsDirForScope(false)
}

// DownloadsDirForScope returns the directory for downloaded artifacts for user
// or system scope.
func DownloadsDirForScope(system bool) (string, error) {
	layout, err := ResolveForScope(system)
	if err != nil {
		return "", err
	}
	return layout.DownloadsDir, nil
}

// ProvidersFile returns the user provider registry path.
func ProvidersFile() (string, error) {
	layout, err := Resolve()
	if err != nil {
		return "", err
	}
	return layout.ProvidersFile, nil
}

func resolve(goos, home string, getenv func(string) string) (Layout, error) {
	return resolveForScope(goos, home, false, getenv)
}

func resolveForScope(goos, home string, system bool, getenv func(string) string) (Layout, error) {
	if override := strings.TrimSpace(getenv(HomeEnv)); override != "" {
		if !filepath.IsAbs(override) {
			return Layout{}, apperrors.New(apperrors.E7007, "data root override must be an absolute path").WithDetails(map[string]any{"env": HomeEnv, "value": override})
		}
		return layoutFor(filepath.Clean(override)), nil
	}
	switch goos {
	case "windows":
		base := strings.TrimSpace(getenv("LOCALAPPDATA"))
		if !filepath.IsAbs(base) {
			return Layout{}, apperrors.New(apperrors.E9003, "cannot determine LOCALAPPDATA").WithDetails(map[string]any{"env": "LOCALAPPDATA"})
		}
		return layoutFor(filepath.Join(base, "OneMoreFFmpeg")), nil
	default:
		if system {
			return layoutFor(SystemDataRootPOSIX), nil
		}
		if dataHome := strings.TrimSpace(getenv("XDG_DATA_HOME")); filepath.IsAbs(dataHome) {
			return layoutFor(filepath.Join(dataHome, "onemoreffmpeg")), nil
		}
		if !filepath.IsAbs(home) {
			return Layout{}, apperrors.New(apperrors.E9003, "cannot determine home directory")
		}
		return layoutFor(filepath.Join(home, ".local", "share", "onemoreffmpeg")), nil
	}
}

func layoutFor(root string) Layout {
	return Layout{
		DataRoot:      root,
		CacheDir:      filepath.Join(root, "cache"),
		DownloadsDir:  filepath.Join(root, "downloads"),
		ProvidersFile: filepath.Join(root, "providers.toml"),
	}
}
