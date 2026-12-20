package archive

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	kflate "github.com/klauspost/compress/flate"
	"golang.org/x/sync/errgroup"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

type zipExtractJob struct {
	entry    *zip.File
	cleanRel string
	limit    int64
}

func extractZip(ctx context.Context, archivePath, destDir string, compressed int64, onProgress ProgressFunc) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return apperrors.New(apperrors.E5001, "archive cannot be opened").WithCause(err.Error())
	}
	defer reader.Close()
	reader.RegisterDecompressor(zip.Deflate, func(r io.Reader) io.ReadCloser {
		return kflate.NewReader(r)
	})
	if len(reader.File) > maxEntries {
		return apperrors.New(apperrors.E5002, "archive has too many entries").WithDetails(map[string]any{"entries": len(reader.File)})
	}
	var declared int64
	for _, entry := range reader.File {
		if entry.UncompressedSize64 > uint64(maxTotal-declared) {
			return apperrors.New(apperrors.E5002, "archive exceeds extraction size limit").
				WithDetails(map[string]any{"entry": entry.Name, "limit": maxTotal})
		}
		// #nosec G115 -- entry.UncompressedSize64 is bounded by maxTotal (int64) check above
		declared += int64(entry.UncompressedSize64)
	}
	globalCap := globalExpansionCap(compressed)
	if declared > globalCap {
		return apperrors.New(apperrors.E5002, "archive exceeds expansion ratio limit").
			WithDetails(map[string]any{"declared": declared, "limit": globalCap})
	}
	if err := checkDiskSpace(destDir, declared); err != nil {
		return err
	}
	destRoot, err := os.OpenRoot(destDir)
	if err != nil {
		return apperrors.New(apperrors.E5009, "archive destination cannot be opened").WithCause(err.Error())
	}
	defer destRoot.Close()

	// Phase 1: Validate every entry and create parent directories sequentially
	// before spawning parallel decompression workers.
	jobs := make([]zipExtractJob, 0, len(reader.File))
	createdDirs := map[string]struct{}{".": {}}
	var plannedTotal int64
	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return apperrors.New(apperrors.E5002, "archive symlink is not allowed").WithDetails(map[string]any{"entry": entry.Name})
		}
		if entry.FileInfo().IsDir() {
			if _, err := safePath(destDir, entry.Name); err != nil {
				return err
			}
			continue
		}
		rel, err := safeRelPath(entry.Name)
		if err != nil {
			return err
		}
		target, err := safePath(destDir, entry.Name)
		if err != nil {
			return err
		}
		cleanRel := filepath.Clean(rel)
		parent := filepath.Dir(cleanRel)
		if _, ok := createdDirs[parent]; !ok {
			if !platform.NoSymlinkComponents(destDir, target) {
				return apperrors.New(apperrors.E5002, "archive path contains a symbolic link").WithDetails(map[string]any{"entry": entry.Name})
			}
			if parent != "." {
				if err := destRoot.MkdirAll(parent, 0o755); err != nil {
					return apperrors.New(apperrors.E5009, "archive directory cannot be created").WithCause(err.Error())
				}
			}
			createdDirs[parent] = struct{}{}
		}
		if entry.UncompressedSize64 > maxFileSize || plannedTotal+int64(entry.UncompressedSize64) > maxTotal {
			return apperrors.New(apperrors.E5002, "archive exceeds extraction size limit").WithDetails(map[string]any{"entry": entry.Name})
		}
		limit, budgetErr := entryWriteBudget(compressed, globalCap, plannedTotal, entry.Name)
		if budgetErr != nil {
			return budgetErr
		}
		plannedTotal += int64(entry.UncompressedSize64)
		jobs = append(jobs, zipExtractJob{entry: entry, cleanRel: cleanRel, limit: limit})
	}

	// Phase 2: Extract validated files with bounded concurrency and atomic
	// global byte-budget enforcement (handles lying zip uncompressed headers).
	workers := min(max(runtime.NumCPU(), 1), 4, max(len(jobs), 1))
	var actualTotal atomic.Int64
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(workers)

	for _, job := range jobs {
		job := job
		g.Go(func() error {
			if err := gctx.Err(); err != nil {
				return apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
			}
			source, err := job.entry.Open()
			if err != nil {
				return apperrors.New(apperrors.E5001, "archive entry cannot be read").WithCause(err.Error())
			}
			defer source.Close()
			var src io.Reader = source
			if onProgress != nil {
				src = &atomicProgressReader{
					r:          source,
					counter:    &actualTotal,
					total:      declared,
					onProgress: onProgress,
				}
			}
			buf := make([]byte, ioBufSize)
			written, copyErr := writeFileInRootBuf(destRoot, job.cleanRel, src, job.entry.Mode().Perm(), job.limit, buf)
			if copyErr != nil {
				return copyErr
			}
			newTotal := actualTotal.Load()
			if onProgress == nil {
				newTotal = actualTotal.Add(written)
			}
			if newTotal > globalCap || newTotal > maxTotal {
				return apperrors.New(apperrors.E5002, "archive exceeds expansion ratio limit").WithDetails(map[string]any{"entry": job.entry.Name})
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	if onProgress != nil && declared > 0 {
		onProgress(declared, declared)
	}
	return nil
}

type atomicProgressReader struct {
	r          io.Reader
	counter    *atomic.Int64
	total      int64
	onProgress ProgressFunc
}

func (a *atomicProgressReader) Read(p []byte) (int, error) {
	n, err := a.r.Read(p)
	if n > 0 {
		done := a.counter.Add(int64(n))
		if a.onProgress != nil {
			a.onProgress(done, a.total)
		}
	}
	return n, err
}
