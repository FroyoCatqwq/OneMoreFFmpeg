package selfupdate

import (
	"context"
	"fmt"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
)

func assetName(goos, goarch, version string) string {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return fmt.Sprintf("one-more-ffmpeg-v%s-windows-amd64.exe", version)
	case "linux/amd64":
		return fmt.Sprintf("one-more-ffmpeg-v%s-linux-amd64", version)
	case "linux/arm64":
		return fmt.Sprintf("one-more-ffmpeg-v%s-linux-arm64", version)
	case "darwin/arm64":
		return fmt.Sprintf("one-more-ffmpeg-v%s-darwin-arm64", version)
	default:
		return ""
	}
}

// Check returns an Update when a newer eligible release exists on the active
// channel (stable or prerelease), without downloading, locking, or writing files.
func (o Options) Check(ctx context.Context) (*Update, error) {
	o = o.normalized()
	if _, err := NormalizeChannel(o.Channel); err != nil {
		return nil, err
	}
	includePre := o.EffectiveChannel() == ChannelPrerelease

	var releases []releaseInfo
	var err error
	if o.Client != nil {
		raw, e := o.Client.ListReleases(ctx, o.Owner, o.Repo, 20)
		if e != nil {
			return nil, apperrors.New(apperrors.E3007, "releases cannot be fetched").WithCause(e.Error())
		}
		for _, r := range raw {
			info := releaseInfo{Tag: r.TagName, Draft: r.Draft, Prerelease: r.Prerelease}
			for _, a := range r.Assets {
				info.Assets = append(info.Assets, assetInfo{Name: a.Name, Digest: a.Digest, Download: a.BrowserDownloadURL})
			}
			releases = append(releases, info)
		}
	} else {
		releases, err = o.listReleasesViaGoGitHub(ctx)
		if err != nil {
			return nil, err
		}
	}
	current := strings.TrimPrefix(strings.TrimSpace(o.CurrentVersion), "v")
	var bestRel *releaseInfo
	var bestVersion string
	for i := range releases {
		rel := &releases[i]
		if rel.Draft {
			continue
		}
		version := strings.TrimPrefix(strings.TrimSpace(rel.Tag), "v")
		isPre := rel.Prerelease || IsPrereleaseVersion(version)
		if includePre {
			if !validSemVer(version) {
				continue
			}
		} else {
			if isPre || !validVersion(version) {
				continue
			}
		}
		if !isNewer(version, current) {
			continue
		}
		if bestRel == nil || isNewer(version, bestVersion) {
			bestRel = rel
			bestVersion = version
		}
	}
	if bestRel == nil {
		return nil, nil
	}
	name := assetName(o.GOOS, o.GOARCH, bestVersion)
	if name == "" {
		return nil, apperrors.New(apperrors.E3007, "unsupported platform for self-update").
			WithDetails(map[string]any{"os": o.GOOS, "arch": o.GOARCH})
	}
	for _, asset := range bestRel.Assets {
		if asset.Name != name {
			continue
		}
		sum := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(asset.Digest)), "sha256:")
		if !checksum.IsHex64(sum) {
			return nil, apperrors.New(apperrors.E3007, "release asset has no valid sha256 digest").
				WithDetails(map[string]any{"asset": name})
		}
		return &Update{
			Version:    bestVersion,
			Prerelease: bestRel.Prerelease || IsPrereleaseVersion(bestVersion),
			AssetName:  name,
			AssetURL:   asset.Download,
			SHA256:     sum,
			ReleaseURL: fmt.Sprintf("https://github.com/%s/%s/releases/tag/v%s", o.Owner, o.Repo, bestVersion),
		}, nil
	}
	return nil, apperrors.New(apperrors.E3007, "release has no asset for this platform").
		WithDetails(map[string]any{"asset": name})
}
