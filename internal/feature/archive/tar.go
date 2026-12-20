package archive

import (
	"archive/tar"
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/klauspost/compress/gzip"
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

type progressReader struct {
	r            io.Reader
	total        int64
	read         int64
	lastReported int64
	onProgress   ProgressFunc
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.read += int64(n)
		if p.onProgress != nil && (p.read-p.lastReported >= 256*1024 || p.read >= p.total) {
			p.lastReported = p.read
			p.onProgress(p.read, p.total)
		}
	}
	return n, err
}

func openTarStream(src io.Reader, format string) (io.Reader, func(), error) {
	// Buffer underlying file reads so byte-oriented decompressors (notably
	// ulikunitz/xz) do not issue tiny per-byte read() syscalls.
	buffered := bufio.NewReaderSize(src, ioBufSize)
	switch format {
	case "tar.xz":
		reader, err := (xz.ReaderConfig{DictCap: maxXZDictCap}).NewReader(buffered)
		return reader, nil, err
	case "tar.gz":
		gzipReader, err := gzip.NewReader(buffered)
		if err != nil {
			return nil, nil, err
		}
		return gzipReader, func() { _ = gzipReader.Close() }, nil
	case "tar.zst":
		zstdReader, err := zstd.NewReader(buffered)
		if err != nil {
			return nil, nil, err
		}
		return zstdReader, zstdReader.Close, nil
	default:
		return buffered, nil, nil
	}
}

func extractTar(ctx context.Context, archivePath, destDir, format string, compressed int64, onProgress ProgressFunc) error {
	// #nosec G304 -- opens downloaded or user-supplied tar archive for validated extraction
	file, err := os.Open(archivePath)
	if err != nil {
		return apperrors.New(apperrors.E5001, "archive cannot be opened").WithCause(err.Error())
	}
	defer file.Close()

	var src io.Reader = file
	if onProgress != nil {
		src = &progressReader{r: file, total: compressed, onProgress: onProgress}
	}
	reader, closeReader, err := openTarStream(src, format)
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
	if compressed > 0 {
		if err := checkDiskSpace(destDir, min(compressed*4, maxTotal)); err != nil {
			return err
		}
	}
	copyBuf := make([]byte, ioBufSize)
	verifiedParents := map[string]struct{}{".": {}}

	var total int64
	entries := 0
	for {
		if err := ctx.Err(); err != nil {
			return apperrors.New(apperrors.E9004, "context canceled").WithCause(err.Error())
		}
		header, err := tarReader.Next()
		if err == io.EOF {
			if onProgress != nil && compressed > 0 {
				onProgress(compressed, compressed)
			}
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
		cleanRel := filepath.Clean(rel)
		parent := filepath.Dir(cleanRel)
		if _, ok := verifiedParents[parent]; !ok {
			if !platform.NoSymlinkComponents(destDir, target) {
				return apperrors.New(apperrors.E5002, "archive path contains a symbolic link").WithDetails(map[string]any{"entry": header.Name})
			}
			verifiedParents[parent] = struct{}{}
		}
		switch header.Typeflag {
		case tar.TypeDir:
			if cleanRel != "." {
				if err := destRoot.MkdirAll(cleanRel, 0o755); err != nil {
					return apperrors.New(apperrors.E5009, "archive directory cannot be created").WithCause(err.Error())
				}
				verifiedParents[cleanRel] = struct{}{}
			}
		case tar.TypeReg:
			if header.Size > maxFileSize || total+header.Size > maxTotal {
				return apperrors.New(apperrors.E5002, "archive exceeds extraction size limit").WithDetails(map[string]any{"entry": header.Name})
			}
			if header.Size >= 16<<20 {
				if err := checkDiskSpace(destDir, header.Size); err != nil {
					return err
				}
			}
			if parent != "." {
				if err := destRoot.MkdirAll(parent, 0o755); err != nil {
					return apperrors.New(apperrors.E5009, "archive directory cannot be created").WithCause(err.Error())
				}
			}
			limit, budgetErr := entryWriteBudget(compressed, globalCap, total, header.Name)
			if budgetErr != nil {
				return budgetErr
			}
			written, writeErr := writeFileInRootBuf(destRoot, cleanRel, tarReader, os.FileMode(header.Mode&0o777), limit, copyBuf)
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
