package preflight

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

const (
	probeTempDirPrefix = "omf-preflight-"
	staleProbeMaxAge   = time.Hour
)

func createProbeTempDir(opts Options, prefix string) (string, error) {
	if dir, err := os.MkdirTemp("", prefix); err == nil {
		return dir, nil
	}
	var fallbacks []string
	if strings.TrimSpace(opts.CacheDir) != "" {
		fallbacks = append(fallbacks, opts.CacheDir)
	}
	if strings.TrimSpace(opts.DataRoot) != "" {
		fallbacks = append(fallbacks, filepath.Join(opts.DataRoot, "tmp"))
	}
	if base, err := paths.CacheDir(); err == nil && base != "" {
		fallbacks = append(fallbacks, filepath.Join(base, "tmp"))
	}
	var lastErr error
	for _, base := range fallbacks {
		if err := os.MkdirAll(base, 0o750); err != nil {
			lastErr = err
			continue
		}
		if dir, err := os.MkdirTemp(base, prefix); err == nil {
			return dir, nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no writable temporary directory available")
	}
	return "", apperrors.New(apperrors.E5009, "cannot create temporary directory for preflight probe").WithCause(lastErr.Error())
}

// removeProbeFile removes a single temporary probe artifact with short retries
// so Windows subprocess file-handle release races never leak probe files.
func removeProbeFile(path string) {
	if strings.TrimSpace(path) == "" {
		return
	}
	for _, delay := range []time.Duration{0, 20 * time.Millisecond, 60 * time.Millisecond, 150 * time.Millisecond} {
		if delay > 0 {
			time.Sleep(delay)
		}
		err := os.Remove(path)
		if err == nil || os.IsNotExist(err) {
			return
		}
	}
}

// cleanupProbeDir recursively deletes a probe temp directory with short retries
// for lingering Windows file handles after timeout/cancellation kills.
func cleanupProbeDir(dir string) {
	if strings.TrimSpace(dir) == "" {
		return
	}
	for _, delay := range []time.Duration{0, 25 * time.Millisecond, 75 * time.Millisecond, 200 * time.Millisecond} {
		if delay > 0 {
			time.Sleep(delay)
		}
		err := os.RemoveAll(dir)
		if err == nil || os.IsNotExist(err) {
			return
		}
	}
}

// sweepStaleProbeTempDirs cleans orphaned omf-preflight-* directories left over
// by prior hard crashes or SIGKILL runs older than staleProbeMaxAge.
func sweepStaleProbeTempDirs(ctx context.Context, opts Options, now time.Time) int {
	roots := []string{os.TempDir()}
	if strings.TrimSpace(opts.CacheDir) != "" {
		roots = appendUnique(roots, opts.CacheDir)
	}
	if strings.TrimSpace(opts.DataRoot) != "" {
		roots = appendUnique(roots, filepath.Join(opts.DataRoot, "tmp"))
	}
	if base, err := paths.CacheDir(); err == nil && base != "" {
		roots = appendUnique(roots, filepath.Join(base, "tmp"))
	}

	removed := 0
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() || !strings.HasPrefix(entry.Name(), probeTempDirPrefix) {
				continue
			}
			info, statErr := entry.Info()
			if statErr != nil {
				continue
			}
			if now.Sub(info.ModTime()) < staleProbeMaxAge {
				continue
			}
			full := filepath.Join(root, entry.Name())
			if rmErr := os.RemoveAll(full); rmErr == nil {
				removed++
			}
		}
	}
	if removed > 0 {
		logging.LogProbe(ctx, "swept stale preflight temp directories", "tool", "preflight", "phase", "cleanup", "removed", removed)
	}
	return removed
}
