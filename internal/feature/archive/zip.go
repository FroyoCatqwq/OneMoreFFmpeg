package archive

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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

	// Phase 1: Validate every entry and reject duplicate/case-colliding paths
	// BEFORE creating any directories on disk so rejected archives leave zero files.
	jobs := make([]zipExtractJob, 0, len(reader.File))
	parentSet := map[string]struct{}{".": {}}
	var parentsToCreate []string
	seenFiles := make(map[string]struct{}, len(reader.File))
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
		dedupKey := strings.ToLower(filepath.ToSlash(cleanRel))
		if _, dup := seenFiles[dedupKey]; dup {
			return apperrors.New(apperrors.E5002, "archive contains duplicate file entry").WithDetails(map[string]any{"entry": entry.Name})
		}
		seenFiles[dedupKey] = struct{}{}
		parent := filepath.Dir(cleanRel)
		if _, ok := parentSet[parent]; !ok {
			if !platform.NoSymlinkComponents(destDir, target) {
				return apperrors.New(apperrors.E5002, "archive path contains a symbolic link").WithDetails(map[string]any{"entry": entry.Name})
			}
			parentSet[parent] = struct{}{}
			if parent != "." {
				parentsToCreate = append(parentsToCreate, parent)
			}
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
	for _, parent := range parentsToCreate {
		if err := destRoot.MkdirAll(parent, 0o755); err != nil {
			return apperrors.New(apperrors.E5009, "archive directory cannot be created").WithCause(err.Error())
		}
	}

	// Phase 2: Extract validated files with bounded concurrency and live atomic
	// global byte-budget enforcement (blocks lying zip headers mid-stream).
	workers := min(max(runtime.NumCPU(), 1), 4, max(len(jobs), 1))
	maxBudget := min(globalCap, maxTotal)
	var actualTotal atomic.Int64
	var progressMu sync.Mutex
	var lastReported int64
	reportProgress := func(done int64) {
		if onProgress == nil {
			return
		}
		progressMu.Lock()
		if done > lastReported && (done-lastReported >= 256*1024 || (declared > 0 && done >= declared)) {
			lastReported = done
			onProgress(done, declared)
		}
		progressMu.Unlock()
	}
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
			src := &atomicBudgetReader{
				ctx:        gctx,
				r:          source,
				entryName:  job.entry.Name,
				counter:    &actualTotal,
				maxBudget:  maxBudget,
				onProgress: reportProgress,
			}
			buf := make([]byte, ioBufSize)
			if _, copyErr := writeFileInRootBuf(destRoot, job.cleanRel, src, job.entry.Mode().Perm(), job.limit, buf); copyErr != nil {
				return copyErr
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}
	if onProgress != nil && declared > 0 {
		progressMu.Lock()
		if lastReported < declared {
			lastReported = declared
			onProgress(declared, declared)
		}
		progressMu.Unlock()
	}
	return nil
}

type atomicBudgetReader struct {
	ctx        context.Context
	r          io.Reader
	entryName  string
	counter    *atomic.Int64
	maxBudget  int64
	onProgress func(done int64)
}

func (a *atomicBudgetReader) Read(p []byte) (int, error) {
	if err := a.ctx.Err(); err != nil {
		return 0, apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
	}
	n, err := a.r.Read(p)
	if n > 0 {
		done := a.counter.Add(int64(n))
		if done > a.maxBudget {
			return 0, apperrors.New(apperrors.E5002, "archive exceeds expansion ratio limit").WithDetails(map[string]any{"entry": a.entryName})
		}
		if a.onProgress != nil {
			a.onProgress(done)
		}
	}
	return n, err
}
