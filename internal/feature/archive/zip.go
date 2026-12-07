package archive

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

func extractZip(ctx context.Context, archivePath, destDir string, compressed int64) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return apperrors.New(apperrors.E5001, "archive cannot be opened").WithCause(err.Error())
	}
	defer reader.Close()
	if len(reader.File) > maxEntries {
		return apperrors.New(apperrors.E5002, "archive has too many entries").WithDetails(map[string]any{"entries": len(reader.File)})
	}
	var declared int64
	for _, entry := range reader.File {
		if entry.UncompressedSize64 > uint64(maxTotal-declared) {
			return apperrors.New(apperrors.E5002, "archive exceeds extraction size limit").
				WithDetails(map[string]any{"entry": entry.Name, "limit": maxTotal})
		}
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
	var total int64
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
		if !platform.NoSymlinkComponents(destDir, target) {
			return apperrors.New(apperrors.E5002, "archive path contains a symbolic link").WithDetails(map[string]any{"entry": entry.Name})
		}
		if entry.UncompressedSize64 > maxFileSize || total+int64(entry.UncompressedSize64) > maxTotal {
			return apperrors.New(apperrors.E5002, "archive exceeds extraction size limit").WithDetails(map[string]any{"entry": entry.Name})
		}
		cleanRel := filepath.Clean(rel)
		if parent := filepath.Dir(cleanRel); parent != "." {
			if err := destRoot.MkdirAll(parent, 0o755); err != nil {
				return apperrors.New(apperrors.E5009, "archive directory cannot be created").WithCause(err.Error())
			}
		}
		limit, budgetErr := entryWriteBudget(compressed, globalCap, total, entry.Name)
		if budgetErr != nil {
			return budgetErr
		}
		source, err := entry.Open()
		if err != nil {
			return apperrors.New(apperrors.E5001, "archive entry cannot be read").WithCause(err.Error())
		}
		written, copyErr := writeFileInRoot(destRoot, cleanRel, source, entry.Mode().Perm(), limit)
		_ = source.Close()
		total += written
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}
