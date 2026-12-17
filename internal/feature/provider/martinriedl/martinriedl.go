// Package martinriedl resolves static FFmpeg builds published by Martin Riedl
// (https://ffmpeg.martin-riedl.de/) for macOS Apple Silicon (darwin/arm64,
// GPLv3 redistributable) and Linux (amd64/arm64, nonfree with --enable-nonfree).
//
// Upstream distributes ffmpeg.zip, ffprobe.zip, and ffplay.zip as separate
// archives, each with its own `.sha256` file. This resolver pins the primary
// ffmpeg.zip and attaches ffprobe.zip / ffplay.zip as companion assets.
package martinriedl

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/martinriedl/parser"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

const (
	ProviderID     = "martin-riedl"
	DefaultBaseURL = "https://ffmpeg.martin-riedl.de"
	RepositoryName = "ffmpeg.martin-riedl.de"

	maxMetadataBytes = 2 << 20
	maxChecksumBytes = 64 << 10
)

// Summary returns the offline provider catalog entry for `provider list`.
func Summary() model.ProviderSummary {
	return model.ProviderSummary{
		ID:              ProviderID,
		Repository:      RepositoryName,
		Channels:        []string{"daily", "stable"},
		Variants:        []string{"gpl", "nonfree"},
		Linkages:        []string{"static"},
		Redistributable: true,
	}
}

// Request selects one build from ffmpeg.martin-riedl.de.
type Request struct {
	Target       string // "" => host platform (macos-arm64|linux64|linuxarm64)
	Channel      string // "" | daily | stable
	Variant      string // "" | gpl | nonfree (linux builds are always nonfree)
	Linkage      string // "" | static
	Line         string // "" | master | stable | explicit version (e.g. 9.1 / n9.1)
	AllowNonfree bool
}

// Resolver queries ffmpeg.martin-riedl.de and returns a pinned multi-asset Release.
type Resolver struct {
	BaseURL     string
	HTTPClient  *http.Client
	MaxAttempts int
	Now         func() time.Time
}

func defaultTarget() (string, error) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64":
		return "macos-arm64", nil
	case "linux/amd64":
		return "linux64", nil
	case "linux/arm64":
		return "linuxarm64", nil
	default:
		return "", apperrors.New(apperrors.E3003,
			"martin-riedl provider supports macos-arm64, linux64, and linuxarm64 only").
			WithDetails(map[string]any{"os": runtime.GOOS, "arch": runtime.GOARCH})
	}
}

func targetToUpstream(target string) (canonical, upOS, upArch string, err error) {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "macos-arm64", "darwin-arm64", "darwinarm64", "macosarm64":
		return "macos-arm64", "macos", "arm64", nil
	case "linux64", "linux-amd64":
		return "linux64", "linux", "amd64", nil
	case "linuxarm64", "linux-arm64":
		return "linuxarm64", "linux", "arm64", nil
	default:
		return "", "", "", apperrors.New(apperrors.E3003,
			"martin-riedl provider supports macos-arm64, linux64, and linuxarm64 only").
			WithDetails(map[string]any{"target": target})
	}
}

// Normalize validates and normalizes a martin-riedl resolution request.
func (r Request) Normalize() (Request, string, string, error) {
	target := strings.TrimSpace(r.Target)
	if target == "" {
		def, err := defaultTarget()
		if err != nil {
			return Request{}, "", "", err
		}
		target = def
	}
	canonical, upOS, upArch, err := targetToUpstream(target)
	if err != nil {
		return Request{}, "", "", err
	}
	r.Target = canonical

	r.Line = strings.TrimSpace(r.Line)
	ch := strings.ToLower(strings.TrimSpace(r.Channel))
	switch ch {
	case "snapshot":
		ch = "daily"
	case "release":
		ch = "stable"
	case "":
		if strings.EqualFold(r.Line, "stable") || parser.IsStableVersionLine(r.Line) {
			ch = "stable"
		} else {
			ch = "daily"
		}
	case "daily", "stable":
	default:
		return Request{}, "", "", apperrors.New(apperrors.E3004, "unsupported release track; use daily or stable").
			WithDetails(map[string]any{"channel": r.Channel})
	}
	r.Channel = ch

	if r.Channel == "daily" && (strings.EqualFold(r.Line, "stable") || parser.IsStableVersionLine(r.Line)) {
		return Request{}, "", "", apperrors.New(apperrors.E7001,
			"stable release line cannot be combined with --track daily").
			WithDetails(map[string]any{"channel": r.Channel, "release_line": r.Line})
	}
	if r.Channel == "stable" && strings.EqualFold(r.Line, "master") {
		return Request{}, "", "", apperrors.New(apperrors.E7001,
			"master release line cannot be combined with --track stable").
			WithDetails(map[string]any{"channel": r.Channel, "release_line": r.Line})
	}

	r.Linkage = cmp.Or(strings.ToLower(strings.TrimSpace(r.Linkage)), "static")
	if r.Linkage != "static" {
		return Request{}, "", "", apperrors.New(apperrors.E3003,
			"martin-riedl provider publishes static binaries only").
			WithDetails(map[string]any{"linkage": r.Linkage})
	}

	r.Variant = strings.ToLower(strings.TrimSpace(r.Variant))
	switch r.Variant {
	case "", "gpl", "nonfree":
	case "lgpl":
		return Request{}, "", "", apperrors.New(apperrors.E3003,
			"martin-riedl provider does not publish LGPL builds").
			WithDetails(map[string]any{"variant": r.Variant})
	default:
		return Request{}, "", "", apperrors.New(apperrors.E7001, "unsupported variant").
			WithDetails(map[string]any{"variant": r.Variant})
	}
	return r, upOS, upArch, nil
}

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

// Resolve queries ffmpeg.martin-riedl.de and pins ffmpeg.zip (+ ffprobe.zip and
// optional ffplay.zip) with their independent SHA-256 digests.
func (r *Resolver) Resolve(ctx context.Context, req Request) (model.Release, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	norm, upOS, upArch, err := req.Normalize()
	if err != nil {
		return model.Release{}, err
	}
	base, err := r.baseURL()
	if err != nil {
		return model.Release{}, err
	}
	hc, err := r.httpClient()
	if err != nil {
		return model.Release{}, err
	}

	upstreamChannel := "snapshot"
	if norm.Channel == "stable" {
		upstreamChannel = "release"
	}

	buildID, versionTag, err := r.resolveBuild(ctx, hc, base, upOS, upArch, upstreamChannel, norm.Line)
	if err != nil {
		return model.Release{}, err
	}

	publishedAt, parsedVersion := parser.ParseBuildID(buildID)
	if versionTag == "" {
		versionTag = cmp.Or(parsedVersion, buildID)
	}
	if publishedAt.IsZero() {
		publishedAt = r.now().UTC()
	}

	downloadBase := fmt.Sprintf("%s/download/%s/%s/%s", base, upOS, upArch, url.PathEscape(buildID))

	// Best-effort parse of `/info/detail/<os>/<arch>/<build_id>` via x/net/html + htmlquery XPath
	// to discover advertised archive/checksum/versions.txt paths directly from upstream HTML.
	var detail parser.DetailPage
	detailURL := fmt.Sprintf("%s/info/detail/%s/%s/%s", base, upOS, upArch, url.PathEscape(buildID))
	if detailBody, detailErr := r.fetchText(ctx, hc, detailURL, maxMetadataBytes, "martin-riedl detail"); detailErr == nil {
		if parsedDetail, parseErr := parser.ParseDetailPage(detailBody, upOS, upArch, buildID); parseErr == nil {
			detail = parsedDetail
			if versionTag == "" && detail.Release != "" {
				versionTag = detail.Release
			}
		}
	}

	// Inspect versions.txt to determine whether this build enables --enable-nonfree.
	versionsURL := downloadBase + "/versions.txt"
	if detail.VersionsURL != "" {
		versionsURL = base + detail.VersionsURL
	}
	isNonfree := upOS == "linux" // fail-closed default on Linux
	if versionsBody, fetchErr := r.fetchText(ctx, hc, versionsURL, maxMetadataBytes, "versions metadata"); fetchErr == nil {
		if nonfree, ok := parser.DetectNonfreeFromVersionsTxt(versionsBody); ok {
			isNonfree = nonfree
		}
	}

	if isNonfree {
		if !norm.AllowNonfree {
			return model.Release{}, apperrors.New(apperrors.E7001,
				"martin-riedl Linux builds include nonfree components (--enable-nonfree); pass --allow-nonfree (local use only)").
				WithDetails(map[string]any{"provider": ProviderID, "target": norm.Target, "variant": "nonfree"})
		}
		norm.Variant = "nonfree"
	} else {
		if norm.Variant == "nonfree" {
			return model.Release{}, apperrors.New(apperrors.E3003,
				"martin-riedl macOS builds are GPLv3 only (no nonfree variant)").
				WithDetails(map[string]any{"provider": ProviderID, "target": norm.Target, "variant": norm.Variant})
		}
		norm.Variant = "gpl"
	}

	// Pin primary ffmpeg.zip and companion ffprobe.zip (required) + ffplay.zip (optional).
	ffmpegAsset, err := r.pinToolArchive(ctx, hc, base, downloadBase, detail, "ffmpeg", false)
	if err != nil {
		return model.Release{}, err
	}
	ffprobeAsset, err := r.pinToolArchive(ctx, hc, base, downloadBase, detail, "ffprobe", false)
	if err != nil {
		return model.Release{}, err
	}
	companions := []model.CompanionAsset{ffprobeAsset}
	if ffplayAsset, playErr := r.pinToolArchive(ctx, hc, base, downloadBase, detail, "ffplay", true); playErr != nil {
		return model.Release{}, playErr
	} else if ffplayAsset.AssetSHA256 != "" {
		companions = append(companions, ffplayAsset)
	}

	warnings := []model.Warning{{
		Code:    string(apperrors.W1003),
		Message: "check upstream build info and OS requirements before installing: " + DefaultBaseURL,
		Details: map[string]any{"homepage": DefaultBaseURL, "target": norm.Target},
	}}
	if isNonfree {
		warnings = append(warnings, model.Warning{
			Code:    string(apperrors.W1006),
			Message: "nonfree build is for local use only and is not redistributable",
			Details: map[string]any{"provider": ProviderID, "variant": "nonfree", "target": norm.Target},
		})
	}

	return model.Release{
		Schema:          model.ReleaseSchema,
		Provider:        ProviderID,
		Repository:      RepositoryName,
		Channel:         norm.Channel,
		ReleaseTag:      versionTag,
		ReleaseID:       buildID,
		PublishedAt:     publishedAt.UTC().Format(time.RFC3339),
		PinnedAt:        r.now().UTC().Format(time.RFC3339),
		AssetName:       ffmpegAsset.AssetName,
		AssetURL:        ffmpegAsset.AssetURL,
		AssetSHA256:     ffmpegAsset.AssetSHA256,
		ChecksumsURL:    ffmpegAsset.ChecksumsURL,
		CompanionAssets: companions,
		Variant:         norm.Variant,
		Linkage:         norm.Linkage,
		Target:          norm.Target,
		LicenseHint:     norm.Variant,
		Redistributable: !isNonfree,
		Warnings:        warnings,
	}, nil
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
	// If the detail page explicitly enumerated archives and omitted this optional tool, skip fetching 404.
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
