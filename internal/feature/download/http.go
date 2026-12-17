package download

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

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
	return d.verifyAssetChecksumsFile(ctx, release.ChecksumsURL, release.ChecksumsSHA256, release.AssetName, release.AssetSHA256)
}

func (d *Downloader) verifyAssetChecksumsFile(ctx context.Context, checksumsURL, checksumsSHA256, assetName, assetSHA256 string) error {
	if !netpolicy.IsCustomURL(checksumsURL) {
		return apperrors.New(apperrors.E4001, "checksums url must be http(s)").WithDetails(map[string]any{"url": checksumsURL})
	}
	candidates := netpolicy.GitHubDownloadCandidates(checksumsURL, d.options.GitHubMirror)
	var lastErr error
	for idx, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return contextError(err)
		}
		err := d.verifyChecksumsOnce(ctx, candidate, checksumsSHA256, assetName, assetSHA256, len(candidates) == 1)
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

func (d *Downloader) verifyChecksumsOnce(ctx context.Context, rawURL, checksumsSHA256, assetName, assetSHA256 string, allowDefaultRetry bool) error {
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
	expectedChecksumsSHA := strings.ToLower(strings.TrimSpace(checksumsSHA256))
	if expectedChecksumsSHA != "" {
		sum, _, err := checksum.StreamSHA256(ctx, bytes.NewReader(body))
		if err != nil {
			return err
		}
		if sum != expectedChecksumsSHA {
			return apperrors.New(apperrors.E4002, "checksums file sha256 mismatch").WithDetails(map[string]any{
				"expected": checksumsSHA256,
				"actual":   sum,
			})
		}
	}
	digest, err := checksum.ParseChecksums(bytes.NewReader(body), assetName)
	if err != nil {
		return err
	}
	if digest != strings.ToLower(strings.TrimSpace(assetSHA256)) {
		return apperrors.New(apperrors.E4002, "checksums file and pinned sha256 disagree").WithDetails(map[string]any{
			"pinned":    assetSHA256,
			"checksums": digest,
		})
	}
	return nil
}

func (d *Downloader) get(ctx context.Context, rawURL string, allowDefaultRetry bool) (*http.Response, error) {
	resp, err := d.getRange(ctx, rawURL, 0, allowDefaultRetry, d.options.Timeout)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, apperrors.New(apperrors.E4001, "download request failed").WithDetails(map[string]any{"status": resp.StatusCode})
	}
	return resp, nil
}

func (d *Downloader) getRange(ctx context.Context, rawURL string, offset int64, allowDefaultRetry bool, timeout time.Duration) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, apperrors.New(apperrors.E4001, "download url is invalid").WithCause(err.Error())
	}
	if offset > 0 {
		request.Header.Set("Range", "bytes="+strconv.FormatInt(offset, 10)+"-")
	}
	client := d.options.HTTPClient
	if client == nil {
		tr := d.defaultTransport
		if tr == nil || (timeout > 0 && timeout != d.options.Timeout) {
			tr, err = netpolicy.NewRoundTripperWithConfig(timeout, d.options.Proxy, d.options.CAPath, !d.options.DisableHTTP3)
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
	switch response.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusRequestedRangeNotSatisfiable:
		return response, nil
	default:
		_ = response.Body.Close()
		return nil, apperrors.New(apperrors.E4001, "download request failed").WithDetails(map[string]any{"status": response.StatusCode})
	}
}
