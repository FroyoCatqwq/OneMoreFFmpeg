package download

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/moby/sys/sequential"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

type partialMeta struct {
	ExpectedSHA256 string `json:"expected_sha256"`
	TotalBytes     int64  `json:"total_bytes,omitempty"`
}

type partialState struct {
	Offset     int64
	TotalBytes int64
}

func partPaths(finalPath string) (partPath, metaPath string) {
	partPath = finalPath + ".part"
	metaPath = partPath + ".meta"
	return partPath, metaPath
}

// inspectPartial validates any existing deterministic .part file for finalPath.
// Symlinks, directories, mismatched SHA metadata, or oversized files are
// discarded fail-closed so resume never appends to untrusted or stale bytes.
func inspectPartial(finalPath, expectedSHA string, maxBytes int64) partialState {
	partPath, metaPath := partPaths(finalPath)
	info, err := os.Lstat(partPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			cleanupPartial(finalPath)
		}
		return partialState{}
	}
	if info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		cleanupPartial(finalPath)
		return partialState{}
	}
	size := info.Size()
	if size <= 0 || (maxBytes > 0 && size > maxBytes) {
		cleanupPartial(finalPath)
		return partialState{}
	}
	// #nosec G304 -- reads .omfmeta partial-download sidecar in download directory
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		// Legacy or orphaned .part without matching SHA metadata: start clean.
		cleanupPartial(finalPath)
		return partialState{}
	}
	var meta partialMeta
	if err := json.Unmarshal(raw, &meta); err != nil || !strings.EqualFold(strings.TrimSpace(meta.ExpectedSHA256), expectedSHA) {
		cleanupPartial(finalPath)
		return partialState{}
	}
	if meta.TotalBytes > 0 && size > meta.TotalBytes {
		cleanupPartial(finalPath)
		return partialState{}
	}
	return partialState{Offset: size, TotalBytes: meta.TotalBytes}
}

func savePartialMeta(finalPath, expectedSHA string, totalBytes int64) {
	_, metaPath := partPaths(finalPath)
	raw, err := json.Marshal(partialMeta{
		ExpectedSHA256: expectedSHA,
		TotalBytes:     totalBytes,
	})
	if err != nil {
		return
	}
	_ = fsatomic.WriteFile(metaPath, raw, 0o644)
}

func cleanupPartial(finalPath string) {
	partPath, metaPath := partPaths(finalPath)
	_ = os.Remove(partPath)
	_ = os.Remove(metaPath)
}

// parseContentRange validates an HTTP 206 Content-Range header of the form
// "bytes <start>-<end>/<total|*>". It succeeds only when <start> == wantOffset.
func parseContentRange(header string, wantOffset int64) (total int64, ok bool) {
	raw := strings.TrimSpace(header)
	if !strings.HasPrefix(strings.ToLower(raw), "bytes ") {
		return 0, false
	}
	spec := strings.TrimSpace(raw[6:])
	rangePart, totalPart, found := strings.Cut(spec, "/")
	if !found {
		return 0, false
	}
	startStr, endStr, found := strings.Cut(rangePart, "-")
	if !found {
		return 0, false
	}
	start, err1 := strconv.ParseInt(strings.TrimSpace(startStr), 10, 64)
	end, err2 := strconv.ParseInt(strings.TrimSpace(endStr), 10, 64)
	if err1 != nil || err2 != nil || start != wantOffset || end < start {
		return 0, false
	}
	totalPart = strings.TrimSpace(totalPart)
	if totalPart == "*" {
		return -1, true
	}
	total, err := strconv.ParseInt(totalPart, 10, 64)
	if err != nil || total <= end {
		return 0, false
	}
	return total, true
}

func hashPartialFile(ctx context.Context, path string) (string, error) {
	file, err := sequential.Open(path)
	if err != nil {
		return "", apperrors.New(apperrors.E4005, "cannot read partial download").WithCause(err.Error())
	}
	defer file.Close()
	sum, _, err := checksum.StreamSHA256(ctx, file)
	if err != nil {
		return "", err
	}
	return sum, nil
}
