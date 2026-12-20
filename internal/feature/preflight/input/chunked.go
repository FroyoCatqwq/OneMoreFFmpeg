package input

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/alitto/pond/v2"
)

// CopyFileChunked transfers srcPath to dstPath using concurrent ReadAt/WriteAt
// chunks managed by github.com/alitto/pond/v2, enforcing a per-chunk read
// timeout so stalled or disconnected SMB links abort cleanly.
func CopyFileChunked(ctx context.Context, srcPath, dstPath string, totalSize, chunkSize int64, workers int, chunkTimeout time.Duration) (int, int64, error) {
	if chunkSize <= 0 {
		chunkSize = defaultInputChunkSize
	}
	if workers <= 0 {
		workers = maxInputChunkWorkers
	}
	if chunkTimeout <= 0 {
		chunkTimeout = DefaultSMBChunkTimeout
	}
	// #nosec G304 -- opens user-supplied media input for chunked local staging
	src, err := os.Open(srcPath)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = src.Close() }()

	// #nosec G304 -- creates private (0o600) staged copy in preflight temp directory
	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = dst.Close() }()

	if err := dst.Truncate(totalSize); err != nil {
		return 0, 0, err
	}

	numChunks := int((totalSize + chunkSize - 1) / chunkSize)
	if numChunks < 1 {
		numChunks = 1
	}
	if workers > numChunks {
		workers = numChunks
	}

	chunkCtx, cancelChunks := context.WithCancel(ctx)
	defer cancelChunks()

	pool := pond.NewPool(workers)
	defer pool.StopAndWait()
	group := pool.NewGroupContext(chunkCtx)

	var (
		mu       sync.Mutex
		firstErr error
		written  int64
	)

	for i := range numChunks {
		offset := int64(i) * chunkSize
		length := min(chunkSize, totalSize-offset)
		group.Submit(func() {
			if chunkCtx.Err() != nil {
				return
			}
			buf := make([]byte, length)
			n, rErr := readFullAtWithTimeout(chunkCtx, src, buf, offset, chunkTimeout)
			if rErr != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = rErr
				}
				mu.Unlock()
				cancelChunks()
				return
			}
			if _, wErr := dst.WriteAt(buf[:n], offset); wErr != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = wErr
				}
				mu.Unlock()
				cancelChunks()
				return
			}
			mu.Lock()
			written += int64(n)
			mu.Unlock()
		})
	}
	_ = group.Wait()
	if firstErr != nil {
		return 0, 0, firstErr
	}
	return numChunks, written, nil
}

func readFullAtWithTimeout(ctx context.Context, r *os.File, buf []byte, off int64, timeout time.Duration) (int, error) {
	type res struct {
		n   int
		err error
	}
	ch := make(chan res, 1)
	go func() {
		n, err := readFullAt(r, buf, off)
		ch <- res{n: n, err: err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case out := <-ch:
		return out.n, out.err
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-timer.C:
		return 0, fmt.Errorf("chunk read timed out after %s at offset %d", timeout, off)
	}
}

func readFullAt(r io.ReaderAt, buf []byte, off int64) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.ReadAt(buf[total:], off+int64(total))
		total += n
		if err != nil {
			if err == io.EOF && total == len(buf) {
				return total, nil
			}
			return total, err
		}
		if n == 0 {
			return total, io.ErrUnexpectedEOF
		}
	}
	return total, nil
}

// VerifyFileHeadTailChunks verifies head and tail readability of a media file.
func VerifyFileHeadTailChunks(path string, totalSize, chunkSize int64) (int, int64, error) {
	// #nosec G304 -- opens user-supplied media file for chunked read-throughput probe
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()

	headLen := min(chunkSize, totalSize)
	buf := make([]byte, headLen)
	nHead, err := readFullAt(f, buf, 0)
	if err != nil {
		return 0, 0, err
	}
	chunks := 1
	totalRead := int64(nHead)

	if totalSize > headLen {
		tailLen := min(chunkSize/2, totalSize-headLen)
		if tailLen > 0 {
			tailBuf := make([]byte, tailLen)
			nTail, err := readFullAt(f, tailBuf, totalSize-tailLen)
			if err != nil {
				return chunks, totalRead, err
			}
			chunks++
			totalRead += int64(nTail)
		}
	}
	return chunks, totalRead, nil
}

func extractSampleClip(
	ctx context.Context,
	runnerFn func(timeout time.Duration) ffexec.Runner,
	ffmpeg, srcPath, dstPath string,
	timeout time.Duration,
	removeFile func(string),
) (int64, error) {
	if runnerFn == nil || ffmpeg == "" {
		return 0, fmt.Errorf("ffmpeg runner unavailable for clip extraction")
	}
	clipTimeout := max(timeout, 15*time.Second)
	runner := runnerFn(clipTimeout)
	attempts := [][]string{
		{"-hide_banner", "-loglevel", "error", "-y", "-t", "2", "-i", srcPath, "-map", "0:v?", "-map", "0:a?", "-map", "0:s?", "-c", "copy", dstPath},
		{"-hide_banner", "-loglevel", "error", "-y", "-t", "2", "-i", srcPath, "-c", "copy", dstPath},
	}
	for _, args := range attempts {
		res, err := runner.Run(ffexec.WithCommandPhase(ctx, "input_stage_clip"), ffmpeg, args...)
		if err == nil && res.ExitCode == 0 {
			if info, stErr := os.Stat(dstPath); stErr == nil && info.Size() > 0 {
				return info.Size(), nil
			}
		}
		removeFile(dstPath)
	}
	return 0, fmt.Errorf("stream-copy clip extraction did not succeed for %s", filepath.Base(srcPath))
}
