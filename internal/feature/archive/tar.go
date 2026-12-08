package archive

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// maxXZDictCap bounds the LZMA2 dictionary size accepted from an XZ block
// header. ulikunitz/xz defaults to 128 MiB when DictCap is 0, which rejects
// official FFmpeg-Builds Linux .tar.xz archives compressed with a 256 MiB
// dictionary. 512 MiB accommodates upstream builds while still bounding memory
// against malicious multi-GiB dictionary headers.
const maxXZDictCap = 512 << 20

func openTarStream(file *os.File, format string) (io.Reader, func(), error) {
	switch format {
	case "tar.xz":
		reader, err := (xz.ReaderConfig{DictCap: maxXZDictCap}).NewReader(file)
		return reader, nil, err
	case "tar.gz":
		gzipReader, err := gzip.NewReader(file)
		if err != nil {
			return nil, nil, err
		}
		return gzipReader, func() { _ = gzipReader.Close() }, nil
	case "tar.zst":
		zstdReader, err := zstd.NewReader(file)
		if err != nil {
			return nil, nil, err
		}
		return zstdReader, zstdReader.Close, nil
	default:
		return file, nil, nil
	}
}

func extractTar(ctx context.Context, archivePath, destDir, format string, compressed int64) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return apperrors.New(apperrors.E5001, "archive cannot be opened").WithCause(err.Error())
	}
	defer file.Close()

	reader, closeReader, err := openTarStream(file, format)
	if err != nil {
		return apperrors.New(apperrors.E5001, "archive cannot be decompressed").WithCause(err.Error())
	}
	if closeReader != nil {
		defer closeReader()
	}

	tarReader := tar.NewReader(reader)
	destRoot, err := os.OpenRoot(destDir)
	if err != nil {
		return apperrors.New(apperrors.E5009, "archive destination cannot be opened").WithCause(err.Error())
	}
	defer destRoot.Close()

	globalCap := globalExpansionCap(compressed)
	var total int64
	entries := 0
	for {
		if err := ctx.Err(); err != nil {
			return apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
		}
		header, err := tarReader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return apperrors.New(apperrors.E5001, "archive is corrupt").WithCause(err.Error())
		}
		entries++
		if entries > maxEntries {
			return apperrors.New(apperrors.E5002, "archive has too many entries").WithDetails(map[string]any{"entries": entries})
		}
		rel, relErr := safeRelPath(header.Name)
		if relErr != nil {
			return relErr
		}
		target, pathErr := safePath(destDir, header.Name)
		if pathErr != nil {
			return pathErr
		}
		if !platform.NoSymlinkComponents(destDir, target) {
			return apperrors.New(apperrors.E5002, "archive path contains a symbolic link").WithDetails(map[string]any{"entry": header.Name})
		}
		cleanRel := filepath.Clean(rel)
		switch header.Typeflag {
		case tar.TypeDir:
			if cleanRel != "." {
				if err := destRoot.MkdirAll(cleanRel, 0o755); err != nil {
					return apperrors.New(apperrors.E5009, "archive directory cannot be created").WithCause(err.Error())
				}
			}
		case tar.TypeReg:
			if header.Size > maxFileSize || total+header.Size > maxTotal {
				return apperrors.New(apperrors.E5002, "archive exceeds extraction size limit").WithDetails(map[string]any{"entry": header.Name})
			}
			if err := checkDiskSpace(destDir, header.Size); err != nil {
				return err
			}
			if parent := filepath.Dir(cleanRel); parent != "." {
				if err := destRoot.MkdirAll(parent, 0o755); err != nil {
					return apperrors.New(apperrors.E5009, "archive directory cannot be created").WithCause(err.Error())
				}
			}
			limit, budgetErr := entryWriteBudget(compressed, globalCap, total, header.Name)
			if budgetErr != nil {
				return budgetErr
			}
			written, writeErr := writeFileInRoot(destRoot, cleanRel, tarReader, os.FileMode(header.Mode).Perm(), limit)
			total += written
			if writeErr != nil {
				return writeErr
			}
		default:
			return apperrors.New(apperrors.E5002, "archive contains a non-regular entry").WithDetails(map[string]any{
				"entry": header.Name,
				"type":  fmt.Sprintf("%c", header.Typeflag),
			})
		}
	}
}
