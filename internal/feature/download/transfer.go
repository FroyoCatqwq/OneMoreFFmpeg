package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

func (d *Downloader) download(ctx context.Context, rawURL, finalPath, expected string) error {
	candidates := netpolicy.GitHubDownloadCandidates(rawURL, d.options.GitHubMirror)
	var lastErr error
	for idx, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return contextError(err)
		}
		err := d.downloadOnce(ctx, candidate, finalPath, expected, len(candidates) == 1)
		if err == nil {
			return nil
		}
		lastErr = err
		if idx == len(candidates)-1 || !shouldFallbackDownload(ctx, err) {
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

func (d *Downloader) downloadOnce(ctx context.Context, rawURL, finalPath, expected string, allowDefaultRetry bool) error {
	response, err := d.get(ctx, rawURL, allowDefaultRetry)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.ContentLength > d.options.MaxBytes {
		return apperrors.New(apperrors.E4004, "download exceeds size limit").WithDetails(map[string]any{
			"content_length": response.ContentLength,
			"limit":          d.options.MaxBytes,
		})
	}

	tmp, err := os.CreateTemp(filepath.Dir(finalPath), filepath.Base(finalPath)+".*.part")
	if err != nil {
		return apperrors.New(apperrors.E4005, "cannot create temporary file").WithCause(err.Error())
	}
	tmpPath := tmp.Name()
	var progressBar Progress
	if d.options.Progress != nil {
		progressBar = d.options.Progress(filepath.Base(finalPath), response.ContentLength)
		if progressBar != nil {
			defer progressBar.Close()
		}
	}
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	failProgress := func(err error) {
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
	fail := func(err error) error {
		cleanup()
		failProgress(err)
		return err
	}

	actual, err := d.streamToFile(ctx, response.Body, tmp, progressBar)
	if err != nil {
		return fail(err)
	}
	if actual != expected {
		return fail(apperrors.New(apperrors.E4002, "asset sha256 mismatch").WithDetails(map[string]any{
			"expected": expected,
			"actual":   actual,
		}))
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		failProgress(err)
		return apperrors.New(apperrors.E4005, "cannot close temporary file").WithCause(err.Error())
	}
	_ = os.Chmod(tmpPath, 0o644)
	if err := commitFile(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		failProgress(err)
		return apperrors.New(apperrors.E4005, "cannot commit downloaded file").WithCause(err.Error())
	}
	if progressBar != nil {
		progressBar.Complete()
	}
	return nil
}

func (d *Downloader) streamToFile(ctx context.Context, body io.Reader, tmp *os.File, progressBar Progress) (string, error) {
	hasher := sha256.New()
	buffer := make([]byte, chunkSize)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", contextError(err)
		}
		read, readErr := body.Read(buffer)
		if read > 0 {
			total += int64(read)
			if progressBar != nil {
				progressBar.Update(total)
			}
			if total > d.options.MaxBytes {
				return "", apperrors.New(apperrors.E4004, "download exceeds size limit").WithDetails(map[string]any{"limit": d.options.MaxBytes})
			}
			if _, writeErr := tmp.Write(buffer[:read]); writeErr != nil {
				return "", apperrors.New(apperrors.E4005, "cannot write temporary file").WithCause(writeErr.Error())
			}
			_, _ = hasher.Write(buffer[:read])
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			if ctxErr := ctx.Err(); ctxErr != nil {
				return "", contextError(ctxErr)
			}
			return "", apperrors.New(apperrors.E4001, "download stream failed").WithCause(readErr.Error())
		}
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// verifyChecksumsFile performs the second, independent check required by
// PROVIDER_RESOLVER §6: the released checksums file must still name the same
// digest.
func (d *Downloader) verifyChecksumsFile(ctx context.Context, release model.Release) error {
	if strings.TrimSpace(release.ChecksumsURL) == "" {
		if d.options.Warn != nil {
			d.options.Warn("no independent checksums file for this release; " +
				"only the pinned sha256 was verified")
		}
		return nil
	}
	if !netpolicy.IsCustomURL(release.ChecksumsURL) {
		return apperrors.New(apperrors.E4001, "checksums url must be http(s)").WithDetails(map[string]any{"url": release.ChecksumsURL})
	}
	candidates := netpolicy.GitHubDownloadCandidates(release.ChecksumsURL, d.options.GitHubMirror)
	var lastErr error
	for idx, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return contextError(err)
		}
		err := d.verifyChecksumsOnce(ctx, candidate, release, len(candidates) == 1)
		if err == nil {
			return nil
		}
		lastErr = err
		if idx == len(candidates)-1 || !shouldFallbackDownload(ctx, err) {
			return err
		}
		if d.options.Warn != nil {
			d.options.Warn(fmt.Sprintf("checksums fetch from %s failed (%s); falling back to %s",
				netpolicy.URLHostForDisplay(candidate),
				apperrors.From(err).Message,
				netpolicy.URLHostForDisplay(candidates[idx+1])))
		}
	}
	return lastErr
}

func (d *Downloader) verifyChecksumsOnce(ctx context.Context, rawURL string, release model.Release, allowDefaultRetry bool) error {
	response, err := d.get(ctx, rawURL, allowDefaultRetry)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, defaultChecksumsSize+1))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return contextError(ctxErr)
		}
		return apperrors.New(apperrors.E4001, "checksums download failed").WithCause(err.Error())
	}
	if int64(len(body)) > defaultChecksumsSize {
		return apperrors.New(apperrors.E4004, "checksums file exceeds size limit").WithDetails(map[string]any{"limit": defaultChecksumsSize})
	}
	expectedChecksumsSHA := strings.ToLower(strings.TrimSpace(release.ChecksumsSHA256))
	if expectedChecksumsSHA != "" {
		sum, _, err := checksum.StreamSHA256(ctx, bytes.NewReader(body))
		if err != nil {
			return err
		}
		if sum != expectedChecksumsSHA {
			return apperrors.New(apperrors.E4002, "checksums file sha256 mismatch").WithDetails(map[string]any{
				"expected": release.ChecksumsSHA256,
				"actual":   sum,
			})
		}
	}
	digest, err := checksum.ParseChecksums(bytes.NewReader(body), release.AssetName)
	if err != nil {
		return err
	}
	if digest != strings.ToLower(strings.TrimSpace(release.AssetSHA256)) {
		return apperrors.New(apperrors.E4002, "checksums file and pinned sha256 disagree").WithDetails(map[string]any{
			"pinned":    release.AssetSHA256,
			"checksums": digest,
		})
	}
	return nil
}

func (d *Downloader) get(ctx context.Context, rawURL string, allowDefaultRetry bool) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, apperrors.New(apperrors.E4001, "download url is invalid").WithCause(err.Error())
	}
	client := d.options.HTTPClient
	if client == nil {
		tr := d.defaultTransport
		if tr == nil {
			tr, err = netpolicy.NewRoundTripperWithConfig(d.options.Timeout, d.options.Proxy, d.options.CAPath, !d.options.DisableHTTP3)
			if err != nil {
				return nil, err
			}
		}
		client = &http.Client{Transport: tr}
	} else {
		clone := *client
		client = &clone
	}
	client.CheckRedirect = netpolicy.NewCustomRedirectPolicy(netpolicy.RedirectOptions{
		MaxRedirects:         d.options.MaxRedirects,
		RequireStickyHTTPS:   true,
		InitialScheme:        request.URL.Scheme,
		InvalidURLCode:       apperrors.E4001,
		InvalidURLMessage:    "redirect target must be http(s)",
		DowngradeMessage:     "redirect must not downgrade https",
		RedirectLimitCode:    apperrors.E4003,
		RedirectLimitMessage: "redirect limit exceeded",
		RedactDetailsURL:     true,
	}).Check
	attempts := d.options.MaxAttempts
	if attempts <= 0 {
		if allowDefaultRetry {
			attempts = 2
		} else {
			attempts = 1
		}
	}
	client = netpolicy.WrapRetryClient(client, netpolicy.RetryOptions{MaxAttempts: attempts})
	response, err := client.Do(request)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, contextError(ctxErr)
		}
		if typed, ok := apperrors.As(err); ok {
			return nil, typed
		}
		return nil, apperrors.New(apperrors.E4001, "download request failed").WithCause(err.Error())
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		return nil, apperrors.New(apperrors.E4001, "download request failed").WithDetails(map[string]any{"status": response.StatusCode})
	}
	return response, nil
}

func contextError(err error) error {
	return apperrors.ContextError(err, apperrors.E4001, apperrors.E4006, "download timed out", "download canceled")
}
