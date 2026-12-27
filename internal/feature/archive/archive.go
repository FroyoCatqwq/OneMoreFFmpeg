// Package archive extracts FFmpeg release archives without ever trusting
// entry names or links.
package archive

import (
	"cmp"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

const (
	maxEntries  = 100000
	maxFileSize = 2 << 30
	maxTotal    = 8 << 30
	// maxRatio caps uncompressed:compressed expansion to blunt zip/tar bombs.
	// FFmpeg archives expand well under 100x; 1000x is a generous safety margin.
	maxRatio  = 1000
	ioBufSize = 512 * 1024
)

// ProgressFunc receives extraction byte progress (done out of total).
// For compressed tar streams done/total track compressed bytes read; for zip
// archives they track uncompressed bytes written.
type ProgressFunc func(done, total int64)

// FormatFor returns the archive format implied by a file name.
func FormatFor(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		return "zip"
	case strings.HasSuffix(lower, ".tar.xz"):
		return "tar.xz"
	case strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"):
		return "tar.gz"
	case strings.HasSuffix(lower, ".tar.zst"):
		return "tar.zst"
	default:
		return ""
	}
}

// Extract unpacks archivePath into destDir. destDir must exist and be empty.
func Extract(ctx context.Context, archivePath, destDir string) error {
	return ExtractWithProgress(ctx, archivePath, destDir, nil)
}

// ExtractWithProgress unpacks archivePath into destDir while reporting byte
// progress to onProgress when non-nil.
func ExtractWithProgress(ctx context.Context, archivePath, destDir string, onProgress ProgressFunc) error {
	format := FormatFor(archivePath)
	if format == "" {
		return apperrors.New(apperrors.E5001, "unsupported archive format").WithDetails(map[string]any{"archive": filepath.Base(archivePath)})
	}
	if err := ensureEmptyDir(destDir); err != nil {
		return err
	}
	// Fail closed: stat error must never silently disable the zip/tar bomb ceiling.
	info, statErr := os.Stat(archivePath)
	if statErr != nil {
		return apperrors.New(apperrors.E5009, "archive cannot be inspected").
			WithCause(statErr.Error())
	}
	compressed := info.Size()
	switch format {
	case "zip":
		return extractZip(ctx, archivePath, destDir, compressed, onProgress)
	default:
		return extractTar(ctx, archivePath, destDir, format, compressed, onProgress)
	}
}

// checkDiskSpace fails early when the volume clearly cannot hold the expected
// extraction. It is best-effort: an unavailable estimate never blocks extraction.
func checkDiskSpace(destDir string, need int64) error {
	if need <= 0 {
		return nil
	}
	available, err := platform.AvailableBytes(destDir)
	if err != nil {
		return nil
	}
	if available < uint64(need) {
		return apperrors.New(apperrors.E5009, "insufficient disk space for extraction").WithDetails(map[string]any{
			"available": available, "needed": need,
		})
	}
	return nil
}

// ratioExceeded reports whether actual expansion blows past the bomb ceiling.
func ratioExceeded(total, compressed int64) bool {
	return compressed > 0 && total > compressed*maxRatio
}

// expansionCap returns the per-entry byte budget implied by the bomb ceiling.
func expansionCap(compressed int64) int64 {
	if compressed <= 0 || compressed > int64(maxFileSize)/maxRatio {
		return maxFileSize
	}
	return compressed * maxRatio
}

// globalExpansionCap is the bomb ceiling for the whole archive.
func globalExpansionCap(compressed int64) int64 {
	if compressed <= 0 || compressed > int64(maxTotal)/maxRatio {
		return maxTotal
	}
	return min(compressed*maxRatio, maxTotal)
}

func entryWriteBudget(compressed, globalCap, total int64, entryName string) (int64, error) {
	limit := min(expansionCap(compressed), maxFileSize)
	remaining := globalCap - total
	if remaining <= 0 {
		return 0, apperrors.New(apperrors.E5002, "archive exceeds expansion ratio limit").WithDetails(map[string]any{"entry": entryName})
	}
	return min(limit, remaining), nil
}

func ensureEmptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return apperrors.New(apperrors.E5001, "archive destination is not readable").WithCause(err.Error())
	}
	if len(entries) > 0 {
		return apperrors.New(apperrors.E5001, "archive destination must be empty").WithDetails(map[string]any{"dir": dir})
	}
	return nil
}

func writeFile(target string, source io.Reader, mode os.FileMode, limit int64) (int64, error) {
	root, err := os.OpenRoot(filepath.Dir(target))
	if err != nil {
		return 0, apperrors.New(apperrors.E5009, "archive destination cannot be opened").WithCause(err.Error())
	}
	defer root.Close()
	return writeFileInRoot(root, filepath.Base(target), source, mode, limit)
}

func writeFileInRoot(root *os.Root, rel string, source io.Reader, mode os.FileMode, limit int64) (int64, error) {
	return writeFileInRootBuf(root, rel, source, mode, limit, nil)
}

func writeFileInRootBuf(root *os.Root, rel string, source io.Reader, mode os.FileMode, limit int64, buf []byte) (int64, error) {
	mode = (cmp.Or(mode, os.FileMode(0o644)) & 0o777) | 0o600
	if limit <= 0 || limit > maxFileSize {
		limit = maxFileSize
	}
	file, err := root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return 0, apperrors.New(apperrors.E5009, "archive file cannot be written").WithCause(err.Error())
	}
	if len(buf) == 0 {
		buf = make([]byte, ioBufSize)
	}
	written, copyErr := io.CopyBuffer(file, io.LimitReader(source, limit+1), buf)
	closeErr := file.Close()
	if copyErr != nil {
		_ = root.Remove(rel)
		if typed, ok := apperrors.As(copyErr); ok {
			return written, typed
		}
		return written, apperrors.New(apperrors.E5009, "archive file cannot be written").WithCause(copyErr.Error())
	}
	if closeErr != nil {
		_ = root.Remove(rel)
		return written, apperrors.New(apperrors.E5009, "archive file cannot be closed").WithCause(closeErr.Error())
	}
	if written > limit {
		_ = root.Remove(rel)
		return written, apperrors.New(apperrors.E5002, "archive entry exceeds size or expansion limit").WithDetails(map[string]any{"file": filepath.Base(rel), "limit": limit})
	}
	return written, nil
}

// safeRelPath validates an archive entry name and returns a relative OS path,
// rejecting escapes, absolute paths and Windows-specific tricks.
func safeRelPath(name string) (string, error) {
	if name == "" {
		return "", apperrors.New(apperrors.E5002, "archive entry has an empty name")
	}
	cleaned := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(cleaned, "/") || strings.Contains(cleaned, "\x00") ||
		strings.Contains(cleaned, ":") || strings.HasPrefix(cleaned, "//") {
		return "", apperrors.New(apperrors.E5002, "archive entry has an unsafe path").WithDetails(map[string]any{"entry": name})
	}
	for part := range strings.SplitSeq(strings.TrimSuffix(cleaned, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			return "", apperrors.New(apperrors.E5002, "archive entry escapes the destination").WithDetails(map[string]any{"entry": name})
		}
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") || isWindowsReservedName(part) {
			return "", apperrors.New(apperrors.E5002, "archive entry has an unsafe path").WithDetails(map[string]any{"entry": name})
		}
	}
	return filepath.FromSlash(cleaned), nil
}

// safePath joins name under destDir and rejects escapes, absolute paths and
// Windows-specific tricks (drive letters, NTFS alternate data streams, reserved
// device names, trailing dot/space aliases).
func safePath(destDir, name string) (string, error) {
	relative, err := safeRelPath(name)
	if err != nil {
		return "", err
	}
	target := filepath.Join(destDir, relative)
	root, err := filepath.Abs(destDir)
	if err != nil {
		return "", apperrors.New(apperrors.E5009, "archive destination is invalid").WithCause(err.Error())
	}
	absolute, err := filepath.Abs(target)
	if err != nil {
		return "", apperrors.New(apperrors.E5002, "archive entry has an unsafe path").WithDetails(map[string]any{"entry": name})
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", apperrors.New(apperrors.E5002, "archive entry escapes the destination").WithDetails(map[string]any{"entry": name})
	}
	return target, nil
}

// isWindowsReservedName reports legacy DOS device names that Windows resolves
// specially regardless of extension (e.g. NUL, NUL.txt, COM1.log).
func isWindowsReservedName(part string) bool {
	base, _, _ := strings.Cut(strings.ToUpper(part), ".")
	base = strings.TrimRight(base, " ")
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		return base[3] >= '1' && base[3] <= '9'
	}
	return false
}
