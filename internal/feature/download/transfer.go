package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

const maxResumeRetriesPerCandidate = 3

func (d *Downloader) resolveDownloadCandidates(ctx context.Context, rawURL string) []string {
	if d.options.SpeedTest {
		probeClient := d.options.HTTPClient
		if probeClient == nil {
			probeClient = &http.Client{
				Transport: d.defaultTransport,
				Timeout:   5 * time.Second,
			}
		}
		ordered, results := netpolicy.SpeedTestGitHubCandidates(ctx, probeClient, rawURL, d.options.GitHubMirror, 1500*time.Millisecond)
		if len(results) > 0 && results[0].Reachable {
			logging.FromContext(ctx).Info("mirror speed-test selected fastest candidate",
				"host", results[0].Host,
				"direct", results[0].Direct,
				"kib_per_sec", int(results[0].BytesPerSec/1024),
				"latency_ms", results[0].Latency.Milliseconds(),
			)
		}
		return ordered
	}
	if d.options.HTTPClient != nil {
		return netpolicy.GitHubDownloadCandidates(rawURL, d.options.GitHubMirror)
	}
	probeClient := &http.Client{
		Transport: d.defaultTransport,
		Timeout:   3 * time.Second,
	}
	return netpolicy.ResolveDynamicGitHubCandidates(ctx, probeClient, rawURL, d.options.GitHubMirror, 1500*time.Millisecond)
}

func (d *Downloader) download(ctx context.Context, rawURL, finalPath, expected string) error {
	candidates := d.resolveDownloadCandidates(ctx, rawURL)
	var lastErr error
	for idx, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return contextError(err)
		}
		hasMore := idx < len(candidates)-1
		err := d.downloadCandidate(ctx, candidate, finalPath, expected, len(candidates) == 1, hasMore)
		if err == nil {
			return nil
		}
		lastErr = err
		var slowErr *slowDownloadError
		if errors.As(err, &slowErr) && hasMore {
			if d.options.Warn != nil {
				d.options.Warn(fmt.Sprintf("%s; switching to %s and resuming",
					slowErr.Error(),
					netpolicy.URLHostForDisplay(candidates[idx+1])))
			}
			continue
		}
		if !hasMore || !shouldFallbackDownload(ctx, err) {
			return err
		}
		if d.options.Warn != nil {
			d.options.Warn(fmt.Sprintf("download from %s failed (%s); falling back to %s",
				netpolicy.URLHostForDisplay(candidate),
				apperrors.From(err).Message,
				netpolicy.URLHostForDisplay(candidates[idx+1])))
		}
	}
	return lastErr
}

func (d *Downloader) downloadCandidate(ctx context.Context, rawURL, finalPath, expected string, allowDefaultRetry, hasMore bool) error {
	for resumeTry := 0; resumeTry < maxResumeRetriesPerCandidate; resumeTry++ {
		before := inspectPartial(finalPath, expected, d.options.MaxBytes).Offset
		err := d.downloadOnce(ctx, rawURL, finalPath, expected, allowDefaultRetry, hasMore)
		if err == nil {
			return nil
		}
		var slowErr *slowDownloadError
		if errors.As(err, &slowErr) {
			return err
		}
		var incErr *incompleteStreamError
		if errors.As(err, &incErr) {
			after := inspectPartial(finalPath, expected, d.options.MaxBytes).Offset
			if after > before && resumeTry+1 < maxResumeRetriesPerCandidate && ctx.Err() == nil {
				if d.options.Warn != nil {
					d.options.Warn(fmt.Sprintf("download stream from %s interrupted at %s; resuming...",
						netpolicy.URLHostForDisplay(rawURL), formatBytesRate(after)))
				}
				continue
			}
			return apperrors.New(apperrors.E4001, "download stream incomplete").
				WithDetails(map[string]any{"received": incErr.Received, "expected": incErr.Expected}).
				WithCause(incErr.Cause)
		}
		return err
	}
	return apperrors.New(apperrors.E4001, "download stream incomplete after resume retries")
}

func shouldFallbackDownload(ctx context.Context, err error) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	typed, ok := apperrors.As(err)
	if !ok {
		return true
	}
	switch typed.Code {
	case apperrors.E4005, apperrors.E4006, apperrors.E9004:
		return false
	default:
		return true
	}
}

func (d *Downloader) downloadOnce(ctx context.Context, rawURL, finalPath, expected string, allowDefaultRetry, hasMore bool) error {
	partPath, _ := partPaths(finalPath)
	partial := inspectPartial(finalPath, expected, d.options.MaxBytes)
	if partial.Offset > 0 && partial.TotalBytes > 0 && partial.Offset == partial.TotalBytes {
		if sum, err := hashPartialFile(ctx, partPath); err == nil && sum == expected {
			if err := commitPartial(partPath, finalPath); err != nil {
				return err
			}
			return nil
		}
		cleanupPartial(finalPath)
		partial = partialState{}
	}

	reqTimeout := d.options.Timeout
	if hasMore && netpolicy.IsGitHubDownloadURL(rawURL) && d.options.DirectProbeTimeout > 0 && d.options.DirectProbeTimeout < reqTimeout {
		reqTimeout = d.options.DirectProbeTimeout
	}

	response, err := d.getRange(ctx, rawURL, partial.Offset, allowDefaultRetry, reqTimeout)
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusRequestedRangeNotSatisfiable && partial.Offset > 0 {
		_ = response.Body.Close()
		// Server rejected Range; either already complete or stale partial.
		if sum, hashErr := hashPartialFile(ctx, partPath); hashErr == nil && sum == expected {
			return commitPartial(partPath, finalPath)
		}
		cleanupPartial(finalPath)
		partial = partialState{}
		response, err = d.getRange(ctx, rawURL, 0, allowDefaultRetry, reqTimeout)
		if err != nil {
			return err
		}
	}
	defer response.Body.Close()

	var resumeOffset int64
	var totalExpected int64 = -1
	switch response.StatusCode {
	case http.StatusPartialContent:
		if partial.Offset <= 0 {
			return apperrors.New(apperrors.E4001, "unexpected partial content response")
		}
		total, ok := parseContentRange(response.Header.Get("Content-Range"), partial.Offset)
		if !ok {
			cleanupPartial(finalPath)
			return apperrors.New(apperrors.E4001, "invalid Content-Range header on resumed download")
		}
		resumeOffset = partial.Offset
		if total > 0 {
			totalExpected = total
		} else if response.ContentLength >= 0 {
			totalExpected = resumeOffset + response.ContentLength
		}
	case http.StatusOK:
		resumeOffset = 0
		if response.ContentLength >= 0 {
			totalExpected = response.ContentLength
		}
	default:
		return apperrors.New(apperrors.E4001, "download request failed").WithDetails(map[string]any{"status": response.StatusCode})
	}

	if totalExpected > d.options.MaxBytes {
		cleanupPartial(finalPath)
		return apperrors.New(apperrors.E4004, "download exceeds size limit").WithDetails(map[string]any{
			"content_length": totalExpected,
			"limit":          d.options.MaxBytes,
		})
	}

	openFlags := os.O_CREATE | os.O_WRONLY
	if resumeOffset > 0 {
		openFlags |= os.O_APPEND
	} else {
		openFlags |= os.O_TRUNC
	}
	// #nosec G304 -- opens .part download staging file under validated download directory
	tmp, err := os.OpenFile(partPath, openFlags, 0o600)
	if err != nil {
		return apperrors.New(apperrors.E4005, "cannot open temporary file").WithCause(err.Error())
	}
	savePartialMeta(finalPath, expected, totalExpected)

	var progressBar Progress
	if d.options.Progress != nil {
		progressBar = d.options.Progress(filepath.Base(finalPath), totalExpected)
		if progressBar != nil {
			defer progressBar.Close()
			if resumeOffset > 0 {
				progressBar.Update(resumeOffset)
			}
		}
	}

	failAndClean := func(err error) error {
		_ = tmp.Close()
		cleanupPartial(finalPath)
		reportTerminalProgress(ctx, progressBar, err)
		return err
	}
	failKeepPartial := func(err error) error {
		_ = tmp.Sync()
		_ = tmp.Close()
		reportTerminalProgress(ctx, progressBar, err)
		return err
	}

	streamRes, err := d.streamToFile(ctx, rawURL, response.Body, tmp, progressBar, resumeOffset, totalExpected, hasMore)
	if err != nil {
		var slowErr *slowDownloadError
		if errors.As(err, &slowErr) {
			_ = tmp.Sync()
			_ = tmp.Close()
			// Close progress bar silently before switching to next mirror.
			return slowErr
		}
		var incErr *incompleteStreamError
		if errors.As(err, &incErr) {
			_ = tmp.Sync()
			_ = tmp.Close()
			return incErr
		}
		if errors.Is(ctx.Err(), context.Canceled) {
			if d.options.Warn != nil && streamRes.TotalOffset > 0 {
				d.options.Warn(fmt.Sprintf("download canceled; partial file saved at %s (%s) — rerun to resume",
					partPath, formatBytesRate(streamRes.TotalOffset)))
			}
			return failKeepPartial(err)
		}
		if typed, ok := apperrors.As(err); ok && (typed.Code == apperrors.E4004 || typed.Code == apperrors.E4005) {
			return failAndClean(err)
		}
		return failKeepPartial(err)
	}

	if err := tmp.Close(); err != nil {
		cleanupPartial(finalPath)
		reportTerminalProgress(ctx, progressBar, err)
		return apperrors.New(apperrors.E4005, "cannot close temporary file").WithCause(err.Error())
	}

	actual := streamRes.SHA256
	if actual == "" {
		var hashErr error
		actual, hashErr = hashPartialFile(ctx, partPath)
		if hashErr != nil {
			reportTerminalProgress(ctx, progressBar, hashErr)
			return hashErr
		}
	}
	if actual != expected {
		cleanupPartial(finalPath)
		mismatch := apperrors.New(apperrors.E4002, "asset sha256 mismatch").WithDetails(map[string]any{
			"expected": expected,
			"actual":   actual,
		})
		reportTerminalProgress(ctx, progressBar, mismatch)
		return mismatch
	}
	if err := commitPartial(partPath, finalPath); err != nil {
		reportTerminalProgress(ctx, progressBar, err)
		return err
	}
	if progressBar != nil {
		progressBar.Complete()
	}
	return nil
}

func commitPartial(partPath, finalPath string) error {
	_ = os.Chmod(partPath, 0o600)
	if err := commitFile(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		return apperrors.New(apperrors.E4005, "cannot commit downloaded file").WithCause(err.Error())
	}
	_, metaPath := partPaths(finalPath)
	_ = os.Remove(metaPath)
	return nil
}

func reportTerminalProgress(ctx context.Context, progressBar Progress, err error) {
	if progressBar == nil {
		return
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		progressBar.Abort()
	} else {
		progressBar.Fail(err)
	}
}

type streamResult struct {
	SHA256      string
	TotalOffset int64
}

func (d *Downloader) streamToFile(
	ctx context.Context,
	rawURL string,
	body io.ReadCloser,
	tmp *os.File,
	progressBar Progress,
	resumeOffset int64,
	totalExpected int64,
	hasMore bool,
) (streamResult, error) {
	var hasher io.Writer
	var shaHash = sha256.New()
	if resumeOffset == 0 {
		hasher = shaHash
	}
	buffer := make([]byte, chunkSize)
	total := resumeOffset
	var sessionBytes int64
	host := netpolicy.URLHostForDisplay(rawURL)

	watchdog := startIdleWatchdog(ctx, d.options.IdleTimeout)
	defer watchdog.Stop()
	// Close body on idle timeout or cancellation so blocked Read() unblocks immediately.
	stopBodyClose := context.AfterFunc(watchdog.ctx, func() {
		_ = body.Close()
	})
	defer stopBodyClose()

	monitor := newSpeedMonitor(time.Now(), d.options.MinSpeedBytesPerSec, d.options.SpeedGracePeriod, d.options.SpeedWindow)
	warnedLastSlow := false

	for {
		if err := ctx.Err(); err != nil {
			return streamResult{TotalOffset: total}, contextError(err)
		}
		read, readErr := body.Read(buffer)
		if read > 0 {
			watchdog.Touch()
			total += int64(read)
			sessionBytes += int64(read)
			if progressBar != nil {
				progressBar.Update(total)
			}
			if total > d.options.MaxBytes {
				return streamResult{TotalOffset: total}, apperrors.New(apperrors.E4004, "download exceeds size limit").
					WithDetails(map[string]any{"limit": d.options.MaxBytes})
			}
			if _, writeErr := tmp.Write(buffer[:read]); writeErr != nil {
				return streamResult{TotalOffset: total}, apperrors.New(apperrors.E4005, "cannot write temporary file").WithCause(writeErr.Error())
			}
			if hasher != nil {
				_, _ = hasher.Write(buffer[:read])
			}
			if slow, rate := monitor.Record(time.Now(), sessionBytes); slow {
				if hasMore {
					return streamResult{TotalOffset: total}, &slowDownloadError{
						Host:         host,
						RateBps:      rate,
						ThresholdBps: d.options.MinSpeedBytesPerSec,
					}
				}
				if !warnedLastSlow {
					warnedLastSlow = true
					if d.options.Warn != nil {
						d.options.Warn(fmt.Sprintf("download from %s is slow (%s/s < %s/s); no faster mirror left, continuing",
							host, formatBytesRate(rate), formatBytesRate(d.options.MinSpeedBytesPerSec)))
					}
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				if totalExpected > 0 && total < totalExpected {
					return streamResult{TotalOffset: total}, &incompleteStreamError{
						Received: total,
						Expected: totalExpected,
						Cause:    "unexpected EOF before Content-Length",
					}
				}
				break
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return streamResult{TotalOffset: total}, contextError(ctxErr)
			}
			if watchdog.TimedOut() {
				return streamResult{TotalOffset: total}, &incompleteStreamError{
					Received: total,
					Expected: totalExpected,
					Cause:    fmt.Sprintf("download stalled with no data for %s", d.options.IdleTimeout),
				}
			}
			return streamResult{TotalOffset: total}, &incompleteStreamError{
				Received: total,
				Expected: totalExpected,
				Cause:    readErr.Error(),
			}
		}
	}
	res := streamResult{TotalOffset: total}
	if hasher != nil {
		res.SHA256 = hex.EncodeToString(shaHash.Sum(nil))
	}
	return res, nil
}

func contextError(err error) error {
	return apperrors.ContextError(err, apperrors.E4001, apperrors.E4006, "download timed out", "download canceled")
}
