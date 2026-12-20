package download_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/download"
)

func TestFetchCancelPreservesPartAndResumesWithRange(t *testing.T) {
	payload := bytes.Repeat([]byte("ffmpeg-resumable-data-"), 4096) // ~90 KiB
	sha := shaOf(payload)
	splitAt := len(payload) / 2

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var ranges []string
	var mu sync.Mutex

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeHdr := r.Header.Get("Range")
		mu.Lock()
		ranges = append(ranges, rangeHdr)
		mu.Unlock()
		if rangeHdr == "" {
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload[:splitAt])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
			return
		}
		offsetStr := strings.TrimSuffix(strings.TrimPrefix(rangeHdr, "bytes="), "-")
		offset, err := strconv.Atoi(offsetStr)
		require.NoError(t, err)
		rest := payload[offset:]
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(payload)-1, len(payload)))
		w.Header().Set("Content-Length", strconv.Itoa(len(rest)))
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(rest)
	}))
	defer srv.Close()

	dir := t.TempDir()
	var warnings []string
	var cancelOnce sync.Once
	cancelOnHalf := &cancelProgress{onUpdate: func(n int64) {
		if n >= int64(splitAt) {
			cancelOnce.Do(cancel)
		}
	}}
	dl, err := download.New(download.Options{
		Dir:                 dir,
		MaxBytes:            1 << 20,
		GitHubMirror:        "off",
		MinSpeedBytesPerSec: -1,
		Warn:                func(msg string) { warnings = append(warnings, msg) },
		Progress: func(string, int64) download.Progress {
			return cancelOnHalf
		},
	})
	require.NoError(t, err)

	release := model.Release{
		Schema:      model.ReleaseSchema,
		Provider:    "custom",
		ReleaseTag:  "v1",
		AssetName:   assetName,
		AssetURL:    srv.URL + "/" + assetName,
		AssetSHA256: sha,
	}

	_, err = dl.Fetch(ctx, release)
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E4006, typed.Code)

	partPath := filepath.Join(dir, sha[:16], assetName+".part")
	info, statErr := os.Stat(partPath)
	require.NoError(t, statErr)
	require.Greater(t, info.Size(), int64(0))
	require.True(t, strings.Contains(strings.Join(warnings, "\n"), "rerun to resume"))

	// Second run resumes via HTTP Range and produces the exact verified file.
	art, err := dl.Fetch(t.Context(), release)
	require.NoError(t, err)
	require.True(t, art.Verified)
	got, err := os.ReadFile(art.LocalPath)
	require.NoError(t, err)
	require.Equal(t, payload, got)
	require.NoFileExists(t, partPath)
	require.Len(t, ranges, 2)
	require.True(t, strings.HasPrefix(ranges[1], "bytes="))
}

func TestFetchAutoResumesIncompleteStream(t *testing.T) {
	payload := bytes.Repeat([]byte("incomplete-stream-payload-"), 1024)
	sha := shaOf(payload)
	cut := len(payload) / 3

	attempts := 0
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			attempts++
			rangeHdr := r.Header.Get("Range")
			if rangeHdr == "" {
				// Lie about Content-Length and stop early (simulated TCP drop).
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: int64(len(payload)),
					Body:          io.NopCloser(bytes.NewReader(payload[:cut])),
					Header:        make(http.Header),
				}, nil
			}
			offsetStr := strings.TrimSuffix(strings.TrimPrefix(rangeHdr, "bytes="), "-")
			offset, err := strconv.Atoi(offsetStr)
			if err != nil {
				return nil, err
			}
			rest := payload[offset:]
			hdr := make(http.Header)
			hdr.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(payload)-1, len(payload)))
			return &http.Response{
				StatusCode:    http.StatusPartialContent,
				ContentLength: int64(len(rest)),
				Body:          io.NopCloser(bytes.NewReader(rest)),
				Header:        hdr,
			}, nil
		}),
	}

	dl, err := download.New(download.Options{
		Dir:                 t.TempDir(),
		MaxBytes:            1 << 20,
		GitHubMirror:        "off",
		MinSpeedBytesPerSec: -1,
		HTTPClient:          client,
	})
	require.NoError(t, err)

	art, err := dl.Fetch(t.Context(), model.Release{
		Schema:      model.ReleaseSchema,
		Provider:    "custom",
		ReleaseTag:  "v1",
		AssetName:   assetName,
		AssetURL:    "https://example.invalid/" + assetName,
		AssetSHA256: sha,
	})
	require.NoError(t, err)
	require.True(t, art.Verified)
	require.Equal(t, 2, attempts)
	got, err := os.ReadFile(art.LocalPath)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

type throttledReader struct {
	data      []byte
	pos       int
	chunkSize int
	delay     time.Duration
}

func (r *throttledReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	if r.delay > 0 {
		time.Sleep(r.delay)
	}
	n := min(len(p), r.chunkSize, len(r.data)-r.pos)
	copy(p[:n], r.data[r.pos:r.pos+n])
	r.pos += n
	return n, nil
}

func TestFetchSlowDirectSwitchesToMirrorAndResumes(t *testing.T) {
	payload := bytes.Repeat([]byte("slow-to-fast-mirror-bytes-"), 2048) // ~53 KiB
	sha := shaOf(payload)
	ghURL := "https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/" + assetName

	var hosts []string
	var mirrorRange string
	var warnings []string
	withTestDefaultMirrors(t, "https://gh-proxy.com", "https://gh-proxy.org")

	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			hosts = append(hosts, r.URL.Host)
			if r.URL.Host == "github.com" {
				// Drip 256 bytes every 25ms (~10 KiB/s << 512 KiB/s).
				return &http.Response{
					StatusCode:    http.StatusOK,
					ContentLength: int64(len(payload)),
					Body:          io.NopCloser(&throttledReader{data: payload, chunkSize: 256, delay: 25 * time.Millisecond}),
					Header:        make(http.Header),
				}, nil
			}
			mirrorRange = r.Header.Get("Range")
			offset := 0
			if strings.HasPrefix(mirrorRange, "bytes=") {
				offsetStr := strings.TrimSuffix(strings.TrimPrefix(mirrorRange, "bytes="), "-")
				offset, _ = strconv.Atoi(offsetStr)
			}
			rest := payload[offset:]
			hdr := make(http.Header)
			status := http.StatusOK
			if offset > 0 {
				status = http.StatusPartialContent
				hdr.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(payload)-1, len(payload)))
			}
			return &http.Response{
				StatusCode:    status,
				ContentLength: int64(len(rest)),
				Body:          io.NopCloser(bytes.NewReader(rest)),
				Header:        hdr,
			}, nil
		}),
	}

	dl, err := download.New(download.Options{
		Dir:                 t.TempDir(),
		MaxBytes:            1 << 20,
		GitHubMirror:        "auto",
		MinSpeedBytesPerSec: 512 * 1024,
		SpeedGracePeriod:    50 * time.Millisecond,
		SpeedWindow:         60 * time.Millisecond,
		HTTPClient:          client,
		Warn:                func(msg string) { warnings = append(warnings, msg) },
	})
	require.NoError(t, err)

	art, err := dl.Fetch(t.Context(), model.Release{
		Schema:      model.ReleaseSchema,
		Provider:    "official",
		ReleaseTag:  "latest",
		AssetName:   assetName,
		AssetURL:    ghURL,
		AssetSHA256: sha,
	})
	require.NoError(t, err)
	require.True(t, art.Verified)
	require.Equal(t, []string{"github.com", "gh-proxy.com"}, hosts)
	require.True(t, strings.HasPrefix(mirrorRange, "bytes="), "expected mirror to resume with Range, got %q", mirrorRange)
	require.True(t, strings.Contains(strings.Join(warnings, "\n"), "switching to gh-proxy.com and resuming"))
	got, err := os.ReadFile(art.LocalPath)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

func TestFetchSlowLastCandidateWarnsAndContinues(t *testing.T) {
	payload := bytes.Repeat([]byte("slow-single-source-"), 64) // ~1.2 KiB
	sha := shaOf(payload)
	var warnings []string

	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode:    http.StatusOK,
				ContentLength: int64(len(payload)),
				Body:          io.NopCloser(&throttledReader{data: payload, chunkSize: 128, delay: 20 * time.Millisecond}),
				Header:        make(http.Header),
			}, nil
		}),
	}

	dl, err := download.New(download.Options{
		Dir:                 t.TempDir(),
		MaxBytes:            1 << 20,
		GitHubMirror:        "off",
		MinSpeedBytesPerSec: 512 * 1024,
		SpeedGracePeriod:    40 * time.Millisecond,
		SpeedWindow:         50 * time.Millisecond,
		HTTPClient:          client,
		Warn:                func(msg string) { warnings = append(warnings, msg) },
	})
	require.NoError(t, err)

	art, err := dl.Fetch(t.Context(), model.Release{
		Schema:      model.ReleaseSchema,
		Provider:    "custom",
		ReleaseTag:  "v1",
		AssetName:   assetName,
		AssetURL:    "https://example.invalid/" + assetName,
		AssetSHA256: sha,
	})
	require.NoError(t, err)
	require.True(t, art.Verified)
	require.True(t, strings.Contains(strings.Join(warnings, "\n"), "no faster mirror left, continuing"))
}

type cancelProgress struct {
	onUpdate func(int64)
}

func (c *cancelProgress) Update(n int64) {
	if c.onUpdate != nil {
		c.onUpdate(n)
	}
}
func (c *cancelProgress) Complete()  {}
func (c *cancelProgress) Fail(error) {}
func (c *cancelProgress) Abort()     {}
func (c *cancelProgress) Close()     {}
