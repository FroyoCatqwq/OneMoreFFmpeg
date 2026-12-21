package official

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	gh "github.com/google/go-github/v93/github"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

func (r *Resolver) resolveUpstreamRelease(ctx context.Context, client *gh.Client, rules Rules, assetName string) (*gh.RepositoryRelease, *gh.ReleaseAsset, error) {
	release, resp, err := client.Repositories.GetReleaseByTag(ctx, rules.Owner, rules.Repo, rules.Tag)
	if err != nil {
		// During daily upstream rebuilds, the floating "latest" tag can briefly
		// return 404; fall back to GetLatestRelease and recent published releases.
		if resp != nil && resp.StatusCode == http.StatusNotFound && rules.Tag == DefaultTag {
			if fbRel, fbAsset, ok := r.fallbackLatestRelease(ctx, client, rules, assetName); ok {
				return fbRel, fbAsset, nil
			}
		}
		return nil, nil, classifyGitHubError(ctx, rules, resp, err)
	}
	if release.GetDraft() || release.GetPrerelease() {
		return nil, nil, apperrors.New(apperrors.E3007, "upstream release is not stable")
	}
	if release.GetID() <= 0 || release.GetPublishedAt().IsZero() {
		return nil, nil, apperrors.New(apperrors.E3010, "upstream release metadata is incomplete").
			WithDetails(map[string]any{"tag": release.GetTagName()})
	}
	if chosen := findAssetByName(release.Assets, assetName); chosen != nil {
		return release, chosen, nil
	}
	// If the floating "latest" tag is mid-upload and temporarily lacks this asset,
	// try the newest complete published release that already contains it.
	if rules.Tag == DefaultTag {
		if fbRel, fbAsset, ok := r.fallbackLatestRelease(ctx, client, rules, assetName); ok {
			return fbRel, fbAsset, nil
		}
	}
	return nil, nil, apperrors.New(apperrors.E3003, "asset not found in upstream release").
		WithDetails(map[string]any{"asset": assetName, "release": rules.Tag})
}

func (r *Resolver) fallbackLatestRelease(ctx context.Context, client *gh.Client, rules Rules, assetName string) (*gh.RepositoryRelease, *gh.ReleaseAsset, bool) {
	if latest, _, err := client.Repositories.GetLatestRelease(ctx, rules.Owner, rules.Repo); err == nil && isUsableRelease(latest) {
		if asset := findAssetByName(latest.Assets, assetName); asset != nil {
			return latest, asset, true
		}
	}
	releases, _, err := client.Repositories.ListReleases(ctx, rules.Owner, rules.Repo, &gh.ListOptions{PerPage: 10})
	if err != nil {
		return nil, nil, false
	}
	for _, rel := range releases {
		if !isUsableRelease(rel) {
			continue
		}
		if asset := findAssetByName(rel.Assets, assetName); asset != nil {
			return rel, asset, true
		}
	}
	return nil, nil, false
}

func isUsableRelease(rel *gh.RepositoryRelease) bool {
	return rel != nil && !rel.GetDraft() && !rel.GetPrerelease() && rel.GetID() > 0 && !rel.GetPublishedAt().IsZero()
}

func findAssetByName(assets []*gh.ReleaseAsset, name string) *gh.ReleaseAsset {
	for _, a := range assets {
		if a != nil && a.GetName() == name {
			return a
		}
	}
	return nil
}

func (r *Resolver) resolveLatestStableRelease(ctx context.Context, client *gh.Client, rules Rules, req Request) (*gh.RepositoryRelease, *gh.ReleaseAsset, string, error) {
	matcher, err := stableAssetMatcher(rules, req)
	if err != nil {
		return nil, nil, "", err
	}
	release, resp, err := client.Repositories.GetReleaseByTag(ctx, rules.Owner, rules.Repo, rules.Tag)
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusNotFound && rules.Tag == DefaultTag {
			if fbRel, fbAsset, fbLine, ok := r.fallbackLatestStableRelease(ctx, client, rules, matcher); ok {
				return fbRel, fbAsset, fbLine, nil
			}
		}
		return nil, nil, "", classifyGitHubError(ctx, rules, resp, err)
	}
	if release.GetDraft() || release.GetPrerelease() {
		return nil, nil, "", apperrors.New(apperrors.E3007, "upstream release is not stable")
	}
	if release.GetID() <= 0 || release.GetPublishedAt().IsZero() {
		return nil, nil, "", apperrors.New(apperrors.E3010, "upstream release metadata is incomplete").
			WithDetails(map[string]any{"tag": release.GetTagName()})
	}
	if chosen, line := pickHighestStableAsset(release.Assets, matcher); chosen != nil {
		return release, chosen, line, nil
	}
	if rules.Tag == DefaultTag {
		if fbRel, fbAsset, fbLine, ok := r.fallbackLatestStableRelease(ctx, client, rules, matcher); ok {
			return fbRel, fbAsset, fbLine, nil
		}
	}
	return nil, nil, "", apperrors.New(apperrors.E3003, "no matching stable release asset found in upstream release").
		WithDetails(map[string]any{"target": req.Target, "variant": req.Variant, "linkage": req.Linkage, "release": rules.Tag})
}

func (r *Resolver) fallbackLatestStableRelease(ctx context.Context, client *gh.Client, rules Rules, matcher *regexp.Regexp) (*gh.RepositoryRelease, *gh.ReleaseAsset, string, bool) {
	if latest, _, err := client.Repositories.GetLatestRelease(ctx, rules.Owner, rules.Repo); err == nil && isUsableRelease(latest) {
		if asset, line := pickHighestStableAsset(latest.Assets, matcher); asset != nil {
			return latest, asset, line, true
		}
	}
	releases, _, err := client.Repositories.ListReleases(ctx, rules.Owner, rules.Repo, &gh.ListOptions{PerPage: 10})
	if err != nil {
		return nil, nil, "", false
	}
	for _, rel := range releases {
		if !isUsableRelease(rel) {
			continue
		}
		if asset, line := pickHighestStableAsset(rel.Assets, matcher); asset != nil {
			return rel, asset, line, true
		}
	}
	return nil, nil, "", false
}

func stableAssetMatcher(rules Rules, req Request) (*regexp.Regexp, error) {
	target, ok := rules.TargetDir[req.Target]
	if !ok {
		return nil, apperrors.New(apperrors.E3003, "target not allowed by rules").WithDetails(map[string]any{"target": req.Target})
	}
	ext, ok := rules.Extensions[req.Target]
	if !ok {
		return nil, apperrors.New(apperrors.E3003, "extension not configured for target").WithDetails(map[string]any{"target": req.Target})
	}
	linkageSuffix := ""
	if req.Linkage == "shared" {
		linkageSuffix = "-shared"
	}
	pattern := fmt.Sprintf(`^ffmpeg-n([0-9]+)\.([0-9]+)-latest-%s-%s%s-([0-9]+)\.([0-9]+)%s$`,
		regexp.QuoteMeta(target), regexp.QuoteMeta(req.Variant), regexp.QuoteMeta(linkageSuffix), regexp.QuoteMeta(ext))
	return regexp.Compile(pattern)
}

func pickHighestStableAsset(assets []*gh.ReleaseAsset, matcher *regexp.Regexp) (*gh.ReleaseAsset, string) {
	var (
		bestAsset *gh.ReleaseAsset
		bestLine  string
		bestMaj   = -1
		bestMin   = -1
	)
	for _, a := range assets {
		if a == nil {
			continue
		}
		m := matcher.FindStringSubmatch(a.GetName())
		if len(m) != 5 {
			continue
		}
		if m[1] != m[3] || m[2] != m[4] {
			continue
		}
		maj, err1 := strconv.Atoi(m[1])
		min, err2 := strconv.Atoi(m[2])
		if err1 != nil || err2 != nil {
			continue
		}
		if maj > bestMaj || (maj == bestMaj && min > bestMin) {
			bestMaj, bestMin = maj, min
			bestAsset = a
			bestLine = fmt.Sprintf("n%d.%d", maj, min)
		}
	}
	return bestAsset, bestLine
}

func classifyGitHubError(ctx context.Context, rules Rules, resp *gh.Response, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		base := apperrors.ContextError(ctxErr, apperrors.E3007, apperrors.E9004,
			"upstream release fetch timed out", "context canceled")
		if typed, ok := apperrors.As(base); ok && typed.Code == apperrors.E3007 {
			return typed.WithDetails(map[string]any{"hint": "Check your network or proxy (--proxy) and try again later."})
		}
		return base
	}
	if typed, ok := apperrors.As(err); ok {
		return typed
	}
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
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return apperrors.New(apperrors.E3002, "upstream release not found").
			WithDetails(map[string]any{"tag": rules.Tag, "repo": rules.Owner + "/" + rules.Repo})
	}
	return apperrors.New(apperrors.E3007, "upstream release cannot be fetched").
		WithDetails(map[string]any{"hint": "Check your network or proxy (--proxy) and try again later."}).
		WithCause(err.Error())
}
