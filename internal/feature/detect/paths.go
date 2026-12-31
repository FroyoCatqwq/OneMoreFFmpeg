package detect

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

const (
	sourceExplicitDir = "explicit_dir"
	sourceManaged     = "managed"
	sourceEnv         = "env"
	sourcePATH        = "PATH"
	sourceCommonDir   = "common_dir"
	sourceScan        = "scan"
)

var sourcePriority = map[string]int{
	sourceExplicitDir: 0,
	sourceManaged:     1,
	sourceEnv:         2,
	sourcePATH:        3,
	sourceCommonDir:   4,
	sourceScan:        5,
}

var versionPattern = regexp.MustCompile(`(?im)^(?:ffmpeg|ffprobe|ffplay)\s+version\s+(\S+)`)

func canonicalRoot(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	if resolved, err := resolvePathChain(abs); err == nil {
		abs = resolved
	}
	return filepath.Clean(abs)
}

// resolveManagedShimDir checks whether dir contains a OneMoreFFmpeg-managed
// POSIX ffmpeg shim (`# OneMoreFFmpeg managed shim`) and, if its target binary
// exists, returns the target binary's directory so the shim and underlying
// managed installation deduplicate to a single installation.
func resolveManagedShimDir(dir string) string {
	if runtime.GOOS == "windows" {
		return ""
	}
	shimPath := filepath.Join(dir, "ffmpeg")
	// #nosec G703 -- read-only Lstat of candidate managed shim in PATH directory
	info, err := os.Lstat(shimPath)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Size() == 0 || info.Size() > 4096 {
		return ""
	}
	// #nosec G304,G703 -- reads bounded (<=4 KiB) regular shim file verified by Lstat above
	raw, err := os.ReadFile(shimPath)
	if err != nil {
		return ""
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.Contains(content, "# OneMoreFFmpeg managed shim") {
		return ""
	}
	for line := range strings.SplitSeq(content, "\n") {
		trimmed := strings.TrimSpace(line)
		rest, ok := strings.CutPrefix(trimmed, "exec ")
		if !ok {
			continue
		}
		quoted, ok := strings.CutSuffix(strings.TrimSpace(rest), ` "$@"`)
		if !ok || len(quoted) < 2 || quoted[0] != '\'' || quoted[len(quoted)-1] != '\'' {
			continue
		}
		target := strings.ReplaceAll(quoted[1:len(quoted)-1], `'\''`, `'`)
		if !filepath.IsAbs(target) {
			return ""
		}
		fi, statErr := os.Stat(target)
		if statErr != nil || fi.IsDir() {
			return ""
		}
		return filepath.Dir(target)
	}
	return ""
}

// resolvePathChain resolves both symlinks and Windows NTFS junctions along the
// path so a managed `current/bin` junction and its target `apps/.../bin`
// deduplicate to the same canonical root.
func resolvePathChain(path string) (string, error) {
	cur := filepath.Clean(path)
	for range 16 {
		if real, err := filepath.EvalSymlinks(cur); err == nil && real != "" {
			cur = filepath.Clean(real)
		}
		resolved, changed := resolveAncestorJunction(cur)
		if !changed {
			return cur, nil
		}
		cur = resolved
	}
	return cur, nil
}

func resolveAncestorJunction(path string) (string, bool) {
	// Walk from path upward to catch junctions on parent segments (e.g.
	// <data-root>/current/bin where `current` is a junction).
	cur := filepath.Clean(path)
	var tail []string
	for {
		if platform.IsLink(cur) {
			if target, err := platform.ResolveLink(cur); err == nil && target != "" {
				parts := make([]string, 0, len(tail)+1)
				parts = append(parts, filepath.Clean(target))
				for _, t := range slices.Backward(tail) {
					parts = append(parts, t)
				}
				return filepath.Join(parts...), true
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return path, false
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func rootKey(path string) string {
	key := canonicalRoot(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(key)
	}
	return key
}

func resolveDirs(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return nil, err
	}
	if real, err := resolvePathChain(abs); err == nil {
		abs = real
	}
	// #nosec G703 -- read-only Stat of user/PATH-supplied ffmpeg directory after filepath.Abs
	fi, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() {
		return []string{filepath.Dir(abs)}, nil
	}
	dirs := []string{abs}
	binDir := filepath.Join(abs, "bin")
	// #nosec G703 -- read-only Stat of bin subdirectory under validated candidate root
	if binInfo, err := os.Stat(binDir); err == nil && binInfo.IsDir() {
		dirs = append(dirs, binDir)
	}
	return dirs, nil
}

func binaryNames(base string) []string {
	if runtime.GOOS == "windows" {
		// .com is a valid executable extension on Windows and the scanner
		// accepts ffmpeg.com as a binary name, so lookup must find it too.
		return []string{base + ".exe", base + ".com", base}
	}
	return []string{base}
}

func findBinary(dir, base string) string {
	for _, name := range binaryNames(base) {
		path := filepath.Join(dir, name)
		// #nosec G703 -- read-only Stat of candidate ffmpeg/ffprobe binary in search directory
		fi, err := os.Stat(path)
		if err != nil || fi.IsDir() {
			continue
		}
		// On POSIX an existing but non-executable ffmpeg must still be
		// discovered so validation can report status=unusable instead of
		// pretending the installation does not exist (E1002).
		if runtime.GOOS != "windows" || isExecutable(path, fi) {
			return path
		}
	}
	return ""
}

func isExecutable(path string, fi os.FileInfo) bool {
	if fi.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(path))
		// Extensionless files on Windows are almost never PE binaries; a
		// stray file named "ffmpeg" must not shadow a real ffmpeg.exe.
		return ext == ".exe" || ext == ".com"
	}
	return fi.Mode().Perm()&0o111 != 0
}

// hashFile hashes a binary and stays responsive to cancellation so a stale
// context cannot leave detection blocked on a large or network-bound file.
func hashFile(ctx context.Context, path string) (string, error) {
	// #nosec G304 -- read-only header inspection of discovered executable candidate
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum, _, err := checksum.StreamSHA256(ctx, f)
	return sum, err
}

// pathError maps filesystem failures to stable codes instead of reporting
// every unreadable path as "does not exist".
func pathError(err error) (apperrors.Code, string) {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return apperrors.E1001, "source path does not exist"
	case errors.Is(err, os.ErrPermission):
		return apperrors.E1005, "source path is not readable"
	default:
		return apperrors.E1009, "source path is invalid or unreadable"
	}
}

func versionFromOutput(output string) string {
	match := versionPattern.FindStringSubmatch(output)
	if len(match) < 2 {
		return ""
	}
	return match[1]
}

func newWarning(code apperrors.Code, message string) model.Warning {
	return model.Warning{Code: string(code), Message: message, Details: map[string]any{}}
}

func newDetectError(code apperrors.Code, message string, details map[string]any) model.DetectError {
	return model.DetectError{Code: string(code), Message: message, Details: details}
}

func sourceList(sources map[string]bool) []string {
	ordered := []string{sourceExplicitDir, sourceManaged, sourceEnv, sourcePATH, sourceCommonDir, sourceScan}
	out := make([]string, 0, len(sources))
	for _, source := range ordered {
		if sources[source] {
			out = append(out, source)
		}
	}
	return out
}

func commonDirs() []string {
	var dirs []string
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		dirs = append(dirs,
			`C:\ffmpeg\bin`,
			`C:\Program Files\ffmpeg\bin`,
		)
		if localAppData != "" {
			dirs = append(dirs, filepath.Join(localAppData, "Programs", "ffmpeg", "bin"))
		}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "bin"))
		}
		return dirs
	}
	dirs = append(dirs,
		"/usr/bin",
		"/usr/local/bin",
		"/opt/ffmpeg/bin",
	)
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".local", "bin"))
	}
	return dirs
}

// managedDirs returns OneMoreFFmpeg-managed installation bin directories under
// <data-root>/current and <data-root>/apps/<provider>/<tag> so auto-discovery
// finds managed installations even before a shell restarts with updated PATH.
func managedDirs() []string {
	dataRoot, err := paths.DataRoot()
	if err != nil || strings.TrimSpace(dataRoot) == "" {
		return nil
	}
	var out []string
	addIfDir := func(candidate string) {
		if fi, err := os.Stat(candidate); err == nil && fi.IsDir() {
			out = append(out, candidate)
		}
	}
	currentDir := filepath.Join(dataRoot, "current")
	addIfDir(filepath.Join(currentDir, "bin"))
	addIfDir(currentDir)
	appsDir := filepath.Join(dataRoot, "apps")
	providers, err := os.ReadDir(appsDir)
	if err != nil {
		return out
	}
	for _, prov := range providers {
		if !prov.IsDir() {
			continue
		}
		provDir := filepath.Join(appsDir, prov.Name())
		tags, err := os.ReadDir(provDir)
		if err != nil {
			continue
		}
		for _, tag := range tags {
			if !tag.IsDir() {
				continue
			}
			tagDir := filepath.Join(provDir, tag.Name())
			addIfDir(filepath.Join(tagDir, "bin"))
			addIfDir(tagDir)
			// Managed installs live at <data-root>/apps/<provider>/<tag>/<short-sha>/bin.
			shas, err := os.ReadDir(tagDir)
			if err != nil {
				continue
			}
			for _, sha := range shas {
				if !sha.IsDir() || sha.Name() == "bin" {
					continue
				}
				installDir := filepath.Join(tagDir, sha.Name())
				addIfDir(filepath.Join(installDir, "bin"))
				addIfDir(installDir)
			}
		}
	}
	return out
}
