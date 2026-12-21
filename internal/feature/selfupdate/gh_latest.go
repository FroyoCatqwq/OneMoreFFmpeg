package selfupdate

import (
	"context"
	"errors"
	"strings"
	"time"

	gh "github.com/google/go-github/v93/github"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

// releaseInfo is the provider-agnostic release view used by Check. Both the
// in-house github client (test injection) and go-github (production) map into
// it so the selection logic has a single implementation.
type releaseInfo struct {
	Tag        string
	Draft      bool
	Prerelease bool
	Assets     []assetInfo
}

type assetInfo struct {
	Name     string
	Digest   string
	Download string
}

// listReleasesViaGoGitHub queries GitHub Releases using the official
// github.com/google/go-github client. This is the production path and the
// foundation for future "fetch FFmpeg release assets from GitHub" features.
func (o Options) listReleasesViaGoGitHub(ctx context.Context) ([]releaseInfo, error) {
	base := strings.TrimRight(strings.TrimSpace(o.GitHubAPI), "/")
	if base == "" {
		base = defaultGitHubAPI
	}
	httpClient := o.HTTPClient
	if httpClient == nil {
		var err error
		httpClient, err = netpolicy.NewHTTPClient(5*time.Minute, o.Proxy)
		if err != nil {
			return nil, err
		}
	} else {
		clone := *httpClient
		httpClient = &clone
	}
	// network.max_attempts must govern the GitHub API too.
	httpClient = withRetry(httpClient, o.MaxAttempts)
	opts := []gh.ClientOptionsFunc{gh.WithHTTPClient(httpClient)}
	// The public API is the go-github default. Only override for a custom base
	// (e.g. GitHub Enterprise), where WithEnterpriseURLs is the supported way.
	if base != defaultGitHubAPI {
		normalized := strings.TrimSuffix(base, "/api/v3")
		normalized = strings.TrimRight(normalized, "/")
		opts = append(opts, gh.WithEnterpriseURLs(normalized, normalized))
	}
	ghc, err := gh.NewClient(opts...)
	if err != nil {
		return nil, err
	}

	listOpts := &gh.ListOptions{PerPage: 10}
	var out []releaseInfo
	for range 5 {
		releases, resp, err := ghc.Repositories.ListReleases(ctx, o.Owner, o.Repo, listOpts)
		if err != nil {
			return nil, classifyReleaseFetchError(err)
		}
		for _, r := range releases {
			if r == nil {
				continue
			}
			info := releaseInfo{
				Tag: r.GetTagName(), Draft: r.GetDraft(), Prerelease: r.GetPrerelease(),
			}
			for _, a := range r.GetAssets() {
				if a == nil {
					continue
				}
				info.Assets = append(info.Assets, assetInfo{
					Name: a.GetName(), Digest: a.GetDigest(), Download: a.GetBrowserDownloadURL(),
				})
			}
			out = append(out, info)
		}
		if resp == nil || resp.NextPage == 0 {
			break
		}
		listOpts.Page = resp.NextPage
	}
	return out, nil
}

func classifyReleaseFetchError(err error) error {
	if rlErr, ok := errors.AsType[*gh.RateLimitError](err); ok {
		details := map[string]any{
			"hint": "GitHub API rate limit reached; please wait a few minutes and try again later.",
		}
		if reset := rlErr.Rate.Reset.Time; !reset.IsZero() {
			details["reset_at"] = reset.UTC().Format(time.RFC3339)
			if wait := time.Until(reset).Round(time.Second); wait > 0 {
				details["retry_after"] = wait.String()
			}
		}
		return apperrors.New(apperrors.E3006, "GitHub API rate limit reached; please try again later").
			WithDetails(details).
			WithCause(err.Error())
	}
	if abuseErr, ok := errors.AsType[*gh.AbuseRateLimitError](err); ok {
		details := map[string]any{
			"hint": "GitHub API rate limit reached; please wait a moment and try again later.",
		}
		if abuseErr.RetryAfter != nil && *abuseErr.RetryAfter > 0 {
			details["retry_after"] = abuseErr.RetryAfter.Round(time.Second).String()
		}
		return apperrors.New(apperrors.E3006, "GitHub API rate limit reached; please try again later").
			WithDetails(details).
			WithCause(err.Error())
	}
	return apperrors.New(apperrors.E3007, "releases cannot be fetched").
		WithDetails(map[string]any{"hint": "Check your network or proxy (--proxy) and try again later."}).
		WithCause(err.Error())
}
