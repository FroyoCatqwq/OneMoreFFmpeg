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
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/martinriedl/parser"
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

// Resolver queries ffmpeg.martin-riedl.de and returns a pinned multi-asset Release.
type Resolver struct {
	BaseURL     string
	HTTPClient  *http.Client
	MaxAttempts int
	Now         func() time.Time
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
	detail := r.fetchDetailBestEffort(ctx, hc, base, upOS, upArch, buildID)
	if versionTag == "" && detail.Release != "" {
		versionTag = detail.Release
	}

	isNonfree, variant, err := r.resolveLicenseVariant(ctx, hc, base, downloadBase, detail, upOS, norm)
	if err != nil {
		return model.Release{}, err
	}
	norm.Variant = variant

	ffmpegAsset, companions, err := r.pinAllToolArchives(ctx, hc, base, downloadBase, detail)
	if err != nil {
		return model.Release{}, err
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
		Warnings:        buildResolveWarnings(norm.Target, isNonfree),
	}, nil
}

func (r *Resolver) fetchDetailBestEffort(ctx context.Context, hc *http.Client, base, upOS, upArch, buildID string) parser.DetailPage {
	detailURL := fmt.Sprintf("%s/info/detail/%s/%s/%s", base, upOS, upArch, url.PathEscape(buildID))
	detailBody, detailErr := r.fetchText(ctx, hc, detailURL, maxMetadataBytes, "martin-riedl detail")
	if detailErr != nil {
		return parser.DetailPage{}
	}
	parsedDetail, parseErr := parser.ParseDetailPage(detailBody, upOS, upArch, buildID)
	if parseErr != nil {
		return parser.DetailPage{}
	}
	return parsedDetail
}

func (r *Resolver) resolveLicenseVariant(
	ctx context.Context,
	hc *http.Client,
	base, downloadBase string,
	detail parser.DetailPage,
	upOS string,
	norm Request,
) (bool, string, error) {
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
			return false, "", apperrors.New(apperrors.E7001,
				"martin-riedl Linux builds include nonfree components (--enable-nonfree); pass --allow-nonfree (local use only)").
				WithDetails(map[string]any{"provider": ProviderID, "target": norm.Target, "variant": "nonfree"})
		}
		return true, "nonfree", nil
	}
	if norm.Variant == "nonfree" {
		return false, "", apperrors.New(apperrors.E3003,
			"martin-riedl macOS builds are GPLv3 only (no nonfree variant)").
			WithDetails(map[string]any{"provider": ProviderID, "target": norm.Target, "variant": norm.Variant})
	}
	return false, "gpl", nil
}

func (r *Resolver) pinAllToolArchives(
	ctx context.Context,
	hc *http.Client,
	base, downloadBase string,
	detail parser.DetailPage,
) (model.CompanionAsset, []model.CompanionAsset, error) {
	ffmpegAsset, err := r.pinToolArchive(ctx, hc, base, downloadBase, detail, "ffmpeg", false)
	if err != nil {
		return model.CompanionAsset{}, nil, err
	}
	ffprobeAsset, err := r.pinToolArchive(ctx, hc, base, downloadBase, detail, "ffprobe", false)
	if err != nil {
		return model.CompanionAsset{}, nil, err
	}
	companions := []model.CompanionAsset{ffprobeAsset}
	if ffplayAsset, playErr := r.pinToolArchive(ctx, hc, base, downloadBase, detail, "ffplay", true); playErr != nil {
		return model.CompanionAsset{}, nil, playErr
	} else if ffplayAsset.AssetSHA256 != "" {
		companions = append(companions, ffplayAsset)
	}
	return ffmpegAsset, companions, nil
}

func buildResolveWarnings(target string, isNonfree bool) []model.Warning {
	warnings := []model.Warning{{
		Code:    string(apperrors.W1003),
		Message: "check upstream build info and OS requirements before installing: " + DefaultBaseURL,
		Details: map[string]any{"homepage": DefaultBaseURL, "target": target},
	}}
	if isNonfree {
		warnings = append(warnings, model.Warning{
			Code:    string(apperrors.W1006),
			Message: "nonfree build is for local use only and is not redistributable",
			Details: map[string]any{"provider": ProviderID, "variant": "nonfree", "target": target},
		})
	}
	return warnings
}
