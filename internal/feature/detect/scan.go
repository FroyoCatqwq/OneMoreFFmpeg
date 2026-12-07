package detect

import (
	"cmp"
	"context"
	stderrors "errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

var errScanLimit = stderrors.New("scan limit exceeded")

type emitError func(model.DetectError)
type addCandidate func(dir, source string)

// scanRoots walks roots with a shared MaxFiles budget. When budget is nil a
// local counter is used; pass the same *int across multiple scanRoots calls in
// one detect run so --dir --recursive and --scan cannot double the limit.
func scanRoots(ctx context.Context, opts Options, add addCandidate, errs *[]model.DetectError, budget *int) {
	roots := opts.Roots
	if len(roots) == 0 {
		roots = defaultScanRoots(opts)
	}
	// Scan shallower roots first so a parent is visited before its children;
	// isUnderAny then skips the nested child regardless of user-supplied order.
	roots = slices.Clone(roots)
	slices.SortStableFunc(roots, func(a, b string) int {
		return cmp.Compare(pathDepth(canonicalRoot(a)), pathDepth(canonicalRoot(b)))
	})
	if budget == nil {
		budget = new(int)
	}
	seenErrors := map[string]bool{}
	emit := func(err model.DetectError) {
		key := err.Code + "|" + err.Message + "|" + strings.TrimSpace(joinDetails(err.Details))
		if seenErrors[key] {
			return
		}
		seenErrors[key] = true
		*errs = append(*errs, err)
	}

	scannedRoots := make([]string, 0, len(roots))
	// MaxFiles is a global budget shared across all roots and scanRoots calls
	// in this detect run.
	files := budget
	for _, root := range roots {
		if ctx.Err() != nil {
			// Detect reports the overall timeout once; per-root duplicates
			// only made errors[] noisy.
			return
		}
		canon := canonicalRoot(root)
		if isUnderAny(scannedRoots, canon, opts.MaxDepth) {
			continue
		}
		err := scanOne(ctx, root, opts, add, emit, files)
		if err == nil {
			scannedRoots = append(scannedRoots, canon)
		} else {
			switch {
			case stderrors.Is(err, errScanLimit):
				emit(newDetectError(apperrors.E1008, "scan limit exceeded", map[string]any{"root": root, "max_files": opts.MaxFiles}))
			case ctx.Err() != nil:
				return
			case stderrors.Is(err, os.ErrNotExist):
				emit(newDetectError(apperrors.E1001, "scan root does not exist", map[string]any{"root": root}))
			case stderrors.Is(err, os.ErrPermission):
				emit(newDetectError(apperrors.E1005, "scan permission denied", map[string]any{"root": root}))
			default:
				emit(newDetectError(apperrors.E1009, "scan root invalid or unreadable", map[string]any{"root": root, "cause": err.Error()}))
			}
		}
	}
}

func scanOne(ctx context.Context, root string, opts Options, add addCandidate, emit emitError, files *int) error {
	abs := canonicalRoot(root)
	fi, err := os.Stat(abs)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return os.ErrInvalid
	}
	visitedDirs := map[string]bool{}
	return filepath.WalkDir(abs, func(path string, entry fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if stderrors.Is(walkErr, os.ErrPermission) {
				emit(newDetectError(apperrors.E1005, "scan permission denied", map[string]any{"path": path}))
				return nil
			}
			emit(newDetectError(apperrors.E1009, "scan path unreadable", map[string]any{"path": path, "cause": walkErr.Error()}))
			return nil
		}
		if entry.IsDir() {
			if isExcludedDir(abs, path) || entry.Type()&os.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			if opts.MaxDepth >= 0 && relativeDepth(abs, path) > opts.MaxDepth {
				return filepath.SkipDir
			}
			// Count directories against MaxFiles too: a huge tree of empty
			// directories could otherwise be traversed while the file-only
			// counter never trips.
			*files++
			if opts.MaxFiles > 0 && *files > opts.MaxFiles {
				return errScanLimit
			}
			// WalkDir never follows symlinks, so a cheap lexical key is enough;
			// EvalSymlinks per directory dominated full-disk scan time.
			key := cheapKey(path)
			if visitedDirs[key] {
				return filepath.SkipDir
			}
			visitedDirs[key] = true
			return nil
		}
		*files++
		if opts.MaxFiles > 0 && *files > opts.MaxFiles {
			return errScanLimit
		}
		if isFFmpegBinaryName(entry.Name()) {
			add(filepath.Dir(path), sourceScan)
		}
		return nil
	})
}

func cheapKey(path string) string {
	key := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(key)
	}
	return key
}

func isFFmpegBinaryName(name string) bool {
	base := name
	if runtime.GOOS == "windows" {
		lower := strings.ToLower(name)
		base = strings.TrimSuffix(lower, ".exe")
		base = strings.TrimSuffix(base, ".com")
	}
	switch base {
	case "ffmpeg", "ffprobe", "ffplay":
		return true
	default:
		return false
	}
}

func pathDepth(path string) int {
	if isFilesystemRoot(path) {
		return 0
	}
	clean := filepath.Clean(path)
	trimmed := strings.TrimPrefix(clean, filepath.VolumeName(clean))
	trimmed = strings.Trim(trimmed, string(filepath.Separator))
	if trimmed == "" {
		return 0
	}
	return strings.Count(trimmed, string(filepath.Separator)) + 1
}

func relativeDepth(root, path string) int {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return 0
	}
	rel = filepath.Clean(rel)
	if rel == "." {
		return 0
	}
	return len(strings.Split(rel, string(os.PathSeparator)))
}

func isExcludedDir(root, path string) bool {
	cleanRoot := filepath.Clean(root)
	cleanPath := filepath.Clean(path)
	if cleanRoot == cleanPath {
		return false
	}
	base := strings.ToLower(filepath.Base(path))
	switch base {
	case ".git", "node_modules", "$recycle.bin", "system volume information", "winsxs":
		return true
	}
	normalized := strings.ReplaceAll(strings.ToLower(cleanPath), `\`, "/")
	normalizedRoot := strings.ReplaceAll(strings.ToLower(cleanRoot), `\`, "/")
	for _, prefix := range []string{"/proc", "/sys", "/dev", "/run", "/tmp", "/var/lib/docker"} {
		if normalized != prefix && !strings.HasPrefix(normalized, prefix+"/") {
			continue
		}
		// An explicit root that itself lives under a system prefix is a
		// deliberate opt-in (e.g. --roots /tmp/my-builds); do not exclude its
		// subtree because of that prefix.
		if normalizedRoot == prefix || strings.HasPrefix(normalizedRoot, prefix+"/") {
			continue
		}
		return true
	}
	return false
}

func isUnderAny(roots []string, candidate string, maxDepth int) bool {
	for _, root := range roots {
		rel, err := filepath.Rel(root, candidate)
		if err != nil {
			continue
		}
		if rel == "." {
			return true
		}
		if rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			if isExcludedDir(root, candidate) {
				continue
			}
			if maxDepth >= 0 && relativeDepth(root, candidate) > maxDepth {
				continue
			}
			return true
		}
	}
	return false
}

func joinDetails(details map[string]any) string {
	parts := make([]string, 0, len(details))
	for _, key := range slices.Sorted(maps.Keys(details)) {
		parts = append(parts, key+"="+strings.TrimSpace(fmt.Sprint(details[key])))
	}
	return strings.Join(parts, ",")
}
