// Package official resolves the FFmpeg-Builds "latest" release into a pinned
// asset. All naming rules live in Rules (data, not code) so a future change to
// the upstream repository's asset names requires only a rules update.
package official

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"text/template"
	"time"

	gh "github.com/google/go-github/v93/github"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

const (
	DefaultOwner = "FFmpeg-Builds"
	DefaultRepo  = "FFmpeg-Builds"
	DefaultTag   = "latest"
	ProviderID   = "official"
)

// Rules is the configurable description of an upstream GitHub release layout.
// Defaults() mirrors FFmpeg-Builds; callers can override any field.
type Rules struct {
	Owner   string
	Repo    string
	Tag     string
	APIBase string
	// AssetTemplate renders a snapshot asset base name from the variables below.
	// Default follows "ffmpeg-<line>-latest-<target>-<variant><suffix><ext>".
	AssetTemplate string
	// StableAssetTemplate renders a stable-line asset base name.
	// Default follows "ffmpeg-<line>-latest-<target>-<variant><suffix>-<version><ext>".
	StableAssetTemplate string
	// TargetDir maps a logical target to the token used in asset names.
	TargetDir map[string]string
	// Extensions maps a target to its archive extension.
	Extensions map[string]string
	// SnapshotLine is the line token for the floating master snapshot.
	SnapshotLine string
	// StableLinePattern matches explicit stable release lines (e.g. "n9.1").
	StableLinePattern string
}

// DefaultRules returns the FFmpeg-Builds rules. It is the single place where
// upstream naming conventions are encoded.
func DefaultRules() Rules {
	return Rules{
		Owner: DefaultOwner, Repo: DefaultRepo, Tag: DefaultTag,
		APIBase:             "https://api.github.com",
		AssetTemplate:       `ffmpeg-{{.Line}}-latest-{{.Target}}-{{.Variant}}{{.LinkageSuffix}}{{.Ext}}`,
		StableAssetTemplate: `ffmpeg-{{.Line}}-latest-{{.Target}}-{{.Variant}}{{.LinkageSuffix}}-{{.Version}}{{.Ext}}`,
		TargetDir:           map[string]string{"win64": "win64", "linux64": "linux64", "linuxarm64": "linuxarm64"},
		Extensions:          map[string]string{"win64": ".zip", "linux64": ".tar.xz", "linuxarm64": ".tar.xz"},
		SnapshotLine:        "master",
		StableLinePattern:   `^n[0-9]+\.[0-9]+$`,
	}
}

// Request selects one asset from the official release.
type Request struct {
	Target       string // "" => current platform (win64|linux64|linuxarm64)
	Channel      string // "" | daily | stable
	Variant      string // gpl | lgpl | nonfree
	Linkage      string // static | shared
	Line         string // "" | master | stable | nX.Y (experimental)
	AllowNonfree bool
}

func defaultTarget() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "win64", nil
	case "linux/amd64":
		return "linux64", nil
	case "linux/arm64":
		return "linuxarm64", nil
	case "darwin/arm64":
		return "", apperrors.New(apperrors.E3003,
			"official FFmpeg-Builds provider does not publish macOS binaries (win64|linux64|linuxarm64); use --provider martin-riedl (macOS default) or register a custom provider via `provider add`").
			WithDetails(map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH})
	default:
		return "", apperrors.New(apperrors.E3003, "official provider supports win64|linux64|linuxarm64 only").
			WithDetails(map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH})
	}
}

// Normalize validates and applies defaults (current platform + gpl + static + snapshot).
func (r Request) Normalize() (Request, error) {
	r.Target = strings.ToLower(strings.TrimSpace(r.Target))
	if r.Target == "" {
		target, err := defaultTarget()
		if err != nil {
			return Request{}, err
		}
		r.Target = target
	}
	r.Variant = cmp.Or(strings.ToLower(strings.TrimSpace(r.Variant)), "gpl")
	r.Linkage = cmp.Or(strings.ToLower(strings.TrimSpace(r.Linkage)), "static")
	r.Channel = strings.ToLower(strings.TrimSpace(r.Channel))
	r.Line = strings.ToLower(strings.TrimSpace(r.Line))
	// Default channel/line are applied in Resolve using configurable Rules.
	if r.Channel != "" && r.Channel != "daily" && r.Channel != "stable" {
		return Request{}, apperrors.New(apperrors.E3004, "unsupported release track; use daily or stable").
			WithDetails(map[string]any{"channel": r.Channel})
	}
	if r.Target != "win64" && r.Target != "linux64" && r.Target != "linuxarm64" {
		return Request{}, apperrors.New(apperrors.E3003, "official provider supports win64|linux64|linuxarm64 only").
			WithDetails(map[string]any{"target": r.Target})
	}
	switch r.Variant {
	case "gpl", "lgpl", "nonfree":
	default:
		return Request{}, apperrors.New(apperrors.E7001, "unsupported variant").WithDetails(map[string]any{"variant": r.Variant})
	}
	switch r.Linkage {
	case "static", "shared":
	default:
		return Request{}, apperrors.New(apperrors.E7001, "unsupported linkage").WithDetails(map[string]any{"linkage": r.Linkage})
	}
	return r, nil
}

// Resolver queries GitHub and selects an asset from a release.
type Resolver struct {
	Rules       Rules
	HTTPClient  *http.Client
	Client      *gh.Client
	Token       string
	MaxAttempts int
	Now         func() time.Time
}

// rules returns the effective rules: every non-zero field of the caller's
// Rules overrides the default. This makes partial overrides (e.g. only
// APIBase) work, which the previous all-or-nothing Owner check broke.
func (r *Resolver) rules() Rules {
	out := DefaultRules()
	if r == nil {
		return out
	}
	c := r.Rules
	out.Owner = cmp.Or(c.Owner, out.Owner)
	out.Repo = cmp.Or(c.Repo, out.Repo)
	out.Tag = cmp.Or(c.Tag, out.Tag)
	out.APIBase = cmp.Or(c.APIBase, out.APIBase)
	out.AssetTemplate = cmp.Or(c.AssetTemplate, out.AssetTemplate)
	out.StableAssetTemplate = cmp.Or(c.StableAssetTemplate, out.StableAssetTemplate)
	if len(c.TargetDir) > 0 {
		out.TargetDir = c.TargetDir
	}
	if len(c.Extensions) > 0 {
		out.Extensions = c.Extensions
	}
	out.SnapshotLine = cmp.Or(c.SnapshotLine, out.SnapshotLine)
	out.StableLinePattern = cmp.Or(c.StableLinePattern, out.StableLinePattern)
	return out
}

func (r *Resolver) now() time.Time {
	if r != nil && r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// assetName renders the expected asset name from the rules template.
func (r *Resolver) assetName(req Request) (string, error) {
	rules := r.rules()
	tmplSrc := rules.AssetTemplate
	version := ""
	if req.Channel == "stable" {
		tmplSrc = rules.StableAssetTemplate
		version = strings.TrimPrefix(req.Line, "n")
	}
	tmpl, err := template.New("asset").Parse(tmplSrc)
	if err != nil {
		return "", apperrors.New(apperrors.E9003, "invalid asset naming rule").WithCause(err.Error())
	}
	linkageSuffix := ""
	if req.Linkage == "shared" {
		linkageSuffix = "-shared"
	}
	target, ok := rules.TargetDir[req.Target]
	if !ok {
		return "", apperrors.New(apperrors.E3003, "target not allowed by rules").WithDetails(map[string]any{"target": req.Target})
	}
	ext, ok := rules.Extensions[req.Target]
	if !ok {
		return "", apperrors.New(apperrors.E3003, "extension not configured for target").WithDetails(map[string]any{"target": req.Target})
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, map[string]any{
		"Line": req.Line, "Version": version, "Target": target, "Variant": req.Variant,
		"LinkageSuffix": linkageSuffix, "Ext": ext,
	}); err != nil {
		return "", apperrors.New(apperrors.E9003, "cannot render asset rule").WithCause(err.Error())
	}
	return buf.String(), nil
}

// enterpriseBase strips a trailing /api/v3 so go-github's WithEnterpriseURLs
// does not append it twice (users commonly configure the full REST base), while
// preserving /api/v3 on api.* hosts where go-github skips re-appending it.
func enterpriseBase(base string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if parsed, err := url.Parse(b); err == nil {
		host := strings.ToLower(parsed.Hostname())
		if strings.HasPrefix(host, "api.") || strings.Contains(host, ".api.") {
			return b
		}
	}
	b = strings.TrimSuffix(b, "/api/v3")
	return strings.TrimRight(b, "/")
}

// Resolve queries the upstream latest release and returns a pinned model.Release.
func (r *Resolver) Resolve(ctx context.Context, req Request) (model.Release, error) {
	req, err := req.Normalize()
	if err != nil {
		return model.Release{}, err
	}
	if req.Variant == "nonfree" && !req.AllowNonfree {
		return model.Release{}, apperrors.New(apperrors.E7001, "nonfree binaries require --allow-nonfree").
			WithDetails(map[string]any{"provider": ProviderID, "variant": req.Variant})
	}
	rules := r.rules()
	stableRe, compileErr := regexp.Compile(rules.StableLinePattern)
	if compileErr != nil {
		return model.Release{}, apperrors.New(apperrors.E7005,
			"invalid stable-line rule in provider configuration").WithCause(compileErr.Error())
	}
	// Normalize shorthand numeric version (e.g. "9.1" -> "n9.1") when stable track is active.
	if req.Channel == "stable" && req.Line != "" && req.Line != "stable" && req.Line != rules.SnapshotLine && !strings.HasPrefix(req.Line, "n") {
		if stableRe.MatchString("n" + req.Line) {
			req.Line = "n" + req.Line
		}
	}
	if req.Channel == "" {
		if req.Line == "stable" || stableRe.MatchString(req.Line) {
			req.Channel = "stable"
		} else {
			req.Channel = "daily"
		}
	}
	if req.Channel == "daily" {
		if req.Line == "" {
			req.Line = rules.SnapshotLine
		}
		if req.Line != rules.SnapshotLine {
			if req.Line == "stable" || stableRe.MatchString(req.Line) {
				return model.Release{}, apperrors.New(apperrors.E7001,
					"stable release line cannot be combined with --track daily").
					WithDetails(map[string]any{"channel": req.Channel, "line": req.Line})
			}
			return model.Release{}, apperrors.New(apperrors.E7001, "unsupported release line").WithDetails(map[string]any{"line": req.Line})
		}
	} else {
		if req.Line == "" {
			req.Line = "stable"
		}
		if req.Line == rules.SnapshotLine {
			return model.Release{}, apperrors.New(apperrors.E7001,
				"master release line cannot be combined with --track stable").
				WithDetails(map[string]any{"channel": req.Channel, "line": req.Line})
		}
		if req.Line != "stable" && !stableRe.MatchString(req.Line) {
			return model.Release{}, apperrors.New(apperrors.E7001, "unsupported stable release line (expected stable or n<major>.<minor>, e.g. n9.1)").
				WithDetails(map[string]any{"line": req.Line})
		}
	}

	client := r.Client
	if client == nil {
		baseURL := strings.TrimRight(strings.TrimSpace(rules.APIBase), "/")
		if baseURL != "" {
			if err := netpolicy.ValidateStrictURL(baseURL); err != nil {
				return model.Release{}, apperrors.New(apperrors.E3008, "official api_base url is invalid").WithCause(err.Error())
			}
		}
		var hc *http.Client
		if r.HTTPClient != nil {
			cloned := *r.HTTPClient
			hc = &cloned
		} else {
			hc, err = netpolicy.NewHTTPClient(30*time.Second, "")
			if err != nil {
				return model.Release{}, err
			}
		}
		hc.CheckRedirect = netpolicy.NewStrictRedirectPolicy(netpolicy.RedirectOptions{
			MaxRedirects:         5,
			RequireStickyHTTPS:   true,
			InvalidURLCode:       apperrors.E3007,
			InvalidURLMessage:    "redirect target must be https",
			RedirectLimitCode:    apperrors.E4003,
			RedirectLimitMessage: "redirect limit exceeded",
			RedactDetailsURL:     true,
		}).Check
		attempts := r.MaxAttempts
		if attempts <= 0 {
			attempts = 3
		}
		if attempts > 1 {
			hc = netpolicy.WrapRetryClient(hc, netpolicy.RetryOptions{MaxAttempts: attempts})
		}
		opts := []gh.ClientOptionsFunc{gh.WithHTTPClient(hc)}
		if token := strings.TrimSpace(r.Token); token != "" {
			opts = append(opts, gh.WithAuthToken(token))
		}
		if baseURL != "" && baseURL != "https://api.github.com" {
			base := enterpriseBase(baseURL)
			opts = append(opts, gh.WithEnterpriseURLs(base, base))
		}
		client, err = gh.NewClient(opts...)
		if err != nil {
			return model.Release{}, err
		}
	}
	var (
		release      *gh.RepositoryRelease
		chosen       *gh.ReleaseAsset
		name         string
		resolvedLine = req.Line
	)
	if req.Channel == "stable" && req.Line == "stable" {
		release, chosen, resolvedLine, err = r.resolveLatestStableRelease(ctx, client, rules, req)
		if err != nil {
			return model.Release{}, err
		}
		name = chosen.GetName()
	} else {
		name, err = r.assetName(req)
		if err != nil {
			return model.Release{}, err
		}
		release, chosen, err = r.resolveUpstreamRelease(ctx, client, rules, name)
		if err != nil {
			return model.Release{}, err
		}
	}
	rawDigest := strings.TrimSpace(chosen.GetDigest())
	digest := strings.ToLower(rawDigest)
	digest = strings.TrimPrefix(digest, "sha256:")
	if !checksum.IsLowerHex64(digest) {
		return model.Release{}, apperrors.New(apperrors.E3005, "upstream asset has no valid sha256 digest").
			WithDetails(map[string]any{"asset": name})
	}
	assetURL := strings.TrimSpace(chosen.GetBrowserDownloadURL())
	if err := netpolicy.ValidateStrictURL(assetURL); err != nil {
		return model.Release{}, apperrors.New(apperrors.E3008, "upstream asset download url is invalid").
			WithDetails(map[string]any{"asset": name}).WithCause(err.Error())
	}

	releaseTag := release.GetTagName()
	if req.Channel == "stable" && resolvedLine != "" {
		releaseTag = resolvedLine
	}

	out := model.Release{
		Schema: model.ReleaseSchema, Provider: ProviderID,
		Repository: rules.Owner + "/" + rules.Repo, Channel: req.Channel,
		ReleaseTag: releaseTag, ReleaseID: fmt.Sprintf("%d", release.GetID()),
		PublishedAt: release.GetPublishedAt().UTC().Format(time.RFC3339), PinnedAt: r.now().UTC().Format(time.RFC3339),
		AssetName: name, AssetURL: assetURL, AssetSHA256: digest,
		Variant: req.Variant, Linkage: req.Linkage, Target: req.Target,
		LicenseHint: strings.ToLower(req.Variant), Redistributable: req.Variant != "nonfree",
	}
	// System requirements are derived from the upstream README, not hardcoded.
	out.Warnings = r.requirementsWarning()
	if req.Variant == "nonfree" {
		out.Warnings = append(out.Warnings, model.Warning{
			Code:    string(apperrors.W1006),
			Message: "nonfree build is for local use only and is not redistributable",
			Details: map[string]any{"provider": ProviderID, "variant": req.Variant},
		})
	}
	return out, nil
}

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
			return typed.WithDetails(map[string]any{"hint": "check network/proxy (--proxy) or set GITHUB_TOKEN / network.github_api"})
		}
		return base
	}
	if typed, ok := apperrors.As(err); ok {
		return typed
	}
	if _, ok := errors.AsType[*gh.RateLimitError](err); ok {
		return apperrors.New(apperrors.E3006, "upstream API rate limit exceeded").
			WithDetails(map[string]any{"hint": "set GITHUB_TOKEN or GH_TOKEN to raise GitHub API rate limit"}).
			WithCause(err.Error())
	}
	if _, ok := errors.AsType[*gh.AbuseRateLimitError](err); ok {
		return apperrors.New(apperrors.E3006, "upstream API rate limit exceeded").
			WithDetails(map[string]any{"hint": "set GITHUB_TOKEN or GH_TOKEN to raise GitHub API rate limit"}).
			WithCause(err.Error())
	}
	if resp != nil && resp.StatusCode == http.StatusNotFound {
		return apperrors.New(apperrors.E3002, "upstream release not found").
			WithDetails(map[string]any{"tag": rules.Tag, "repo": rules.Owner + "/" + rules.Repo})
	}
	return apperrors.New(apperrors.E3007, "upstream release cannot be fetched").
		WithDetails(map[string]any{"hint": "check network/proxy (--proxy), set GITHUB_TOKEN, or retry later"}).
		WithCause(err.Error())
}
