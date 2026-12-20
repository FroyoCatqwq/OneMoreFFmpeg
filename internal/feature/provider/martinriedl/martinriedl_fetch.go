package martinriedl

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/martinriedl/parser"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

func (r *Resolver) baseURL() (string, error) {
	base := strings.TrimRight(cmp.Or(strings.TrimSpace(r.BaseURL), DefaultBaseURL), "/")
	if err := netpolicy.ValidateStrictURL(base); err != nil {
		return "", apperrors.New(apperrors.E3008, "martin-riedl base url is invalid").WithCause(err.Error())
	}
	return base, nil
}

func (r *Resolver) now() time.Time {
	if r != nil && r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Resolver) httpClient() (*http.Client, error) {
	if r != nil && r.HTTPClient != nil {
		cloned := *r.HTTPClient
		return &cloned, nil
	}
	return netpolicy.NewHTTPClient(30*time.Second, "")
}

func (r *Resolver) attempts() int {
	if r != nil && r.MaxAttempts > 0 {
		return r.MaxAttempts
	}
	return 2
}

func (r *Resolver) resolveBuild(ctx context.Context, hc *http.Client, base, upOS, upArch, upstreamChannel, line string) (string, string, error) {
	useLatestRedirect := line == "" || strings.EqualFold(line, "master") || strings.EqualFold(line, "stable")
	if useLatestRedirect {
		redirectURL := fmt.Sprintf("%s/redirect/latest/%s/%s/%s/ffmpeg.zip", base, upOS, upArch, upstreamChannel)
		if buildID, ok, err := r.probeRedirect(ctx, hc, redirectURL, upOS, upArch); err != nil {
			return "", "", err
		} else if ok {
			_, ver := parser.ParseBuildID(buildID)
			return buildID, ver, nil
		}
	}

	// Fallback when `/redirect/latest/...` returns 404 (observed live on
	// macos/arm64/release) or when an explicit version line was requested.
	historyURL := fmt.Sprintf("%s/info/history/%s/%s/%s", base, upOS, upArch, upstreamChannel)
	body, err := r.fetchText(ctx, hc, historyURL, maxMetadataBytes, "martin-riedl history")
	if err != nil {
		return "", "", err
	}
	entries, err := parser.ParseHistoryPage(body, upOS, upArch)
	if err != nil {
		return "", "", err
	}
	entry, ok := parser.MatchHistoryEntry(entries, line)
	if !ok {
		return "", "", apperrors.New(apperrors.E3002, "matching build not found in martin-riedl history").
			WithDetails(map[string]any{"os": upOS, "arch": upArch, "channel": upstreamChannel, "line": line})
	}
	return entry.BuildID, entry.Version, nil
}

func (r *Resolver) probeRedirect(ctx context.Context, hc *http.Client, rawURL, upOS, upArch string) (string, bool, error) {
	noFollow := *hc
	noFollow.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	client := netpolicy.WrapRetryClient(&noFollow, netpolicy.RetryOptions{MaxAttempts: r.attempts()})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", false, apperrors.New(apperrors.E3008, "martin-riedl redirect url is invalid").WithCause(err.Error())
	}
	req.Header.Set("User-Agent", "OneMoreFFmpeg")
	resp, err := client.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", false, apperrors.ContextError(ctxErr, apperrors.E3007, apperrors.E9004,
				"upstream redirect probe timed out", "context canceled")
		}
		return "", false, apperrors.New(apperrors.E3007, "martin-riedl redirect probe failed").WithCause(err.Error())
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return "", false, nil
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if buildID, ok := parser.ParseRedirectLocation(resp.Header.Get("Location"), upOS, upArch); ok {
			return buildID, true, nil
		}
	}
	return "", false, nil
}

func (r *Resolver) pinToolArchive(ctx context.Context, hc *http.Client, base, downloadBase string, detail parser.DetailPage, tool string, optional bool) (model.CompanionAsset, error) {
	assetName := tool + ".zip"
	assetURL := downloadBase + "/" + assetName
	if p := detail.Archives[tool]; p != "" {
		assetURL = base + p
	}
	checksumURL := assetURL + ".sha256"
	if p := detail.Checksums[tool]; p != "" {
		checksumURL = base + p
	}
	if optional && len(detail.Archives) > 0 && detail.Archives[tool] == "" && detail.Checksums[tool] == "" {
		return model.CompanionAsset{}, nil
	}
	if err := netpolicy.ValidateStrictURL(assetURL); err != nil {
		return model.CompanionAsset{}, apperrors.New(apperrors.E3008, "upstream asset url is invalid").WithCause(err.Error())
	}
	body, err := r.fetchText(ctx, hc, checksumURL, maxChecksumBytes, assetName+" sha256")
	if err != nil {
		if optional {
			if typed, ok := apperrors.As(err); ok && typed.Details != nil {
				if status, ok := typed.Details["status"].(int); ok && status == http.StatusNotFound {
					return model.CompanionAsset{}, nil
				}
			}
		}
		return model.CompanionAsset{}, err
	}
	digest, err := parser.ParseSingleSHA256(body, assetName)
	if err != nil {
		return model.CompanionAsset{}, err
	}
	return model.CompanionAsset{
		Name:         tool,
		AssetName:    assetName,
		AssetURL:     assetURL,
		AssetSHA256:  digest,
		ChecksumsURL: checksumURL,
		Optional:     optional,
	}, nil
}

func (r *Resolver) fetchText(ctx context.Context, hc *http.Client, rawURL string, maxBytes int64, label string) ([]byte, error) {
	if err := netpolicy.ValidateStrictURL(rawURL); err != nil {
		return nil, apperrors.New(apperrors.E3008, label+" url is invalid").WithCause(err.Error())
	}
	cloned := *hc
	cloned.CheckRedirect = netpolicy.NewStrictRedirectPolicy(netpolicy.RedirectOptions{
		MaxRedirects:         5,
		RequireStickyHTTPS:   true,
		InvalidURLCode:       apperrors.E3007,
		InvalidURLMessage:    "redirect target must be https",
		RedirectLimitCode:    apperrors.E4003,
		RedirectLimitMessage: "redirect limit exceeded",
		RedactDetailsURL:     true,
	}).Check
	return netpolicy.FetchLimited(ctx, rawURL, netpolicy.FetchOptions{
		Client:           &cloned,
		MaxAttempts:      r.attempts(),
		MaxBytes:         maxBytes,
		RequestErrorCode: apperrors.E3007,
		StatusErrorCode:  apperrors.E3007,
		SizeErrorCode:    apperrors.E4004,
		TargetLabel:      label,
	})
}
