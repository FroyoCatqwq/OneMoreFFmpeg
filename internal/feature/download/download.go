// Package download fetches one pinned release asset, verifies it against the
// SHA-256 pin and records an artifact.json next to the file.
package download

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

const (
	defaultMaxBytes      = int64(512 << 20)
	defaultChecksumsSize = int64(4 << 20)
	defaultMaxRedirects  = 5
	defaultTimeout       = 30 * time.Second
	artifactFileName     = "artifact.json"
)

var chunkSize = 256 * 1024

// Progress reports byte-transfer progress. Close releases resources only and
// must never mark an incomplete transfer as complete.
type Progress interface {
	Update(n int64)
	Complete()
	Fail(err error)
	Abort()
	Close()
}

// ProgressFactory creates a Progress instance for a transfer.
type ProgressFactory func(label string, total int64) Progress

// Options controls one download run.
type Options struct {
	Dir          string
	MaxBytes     int64
	MaxRedirects int
	MaxAttempts  int // HTTP GET retry attempts per candidate URL (0 uses default 2; 1 disables retry)
	Timeout      time.Duration
	Proxy        string // optional http(s):// or socks5(h):// proxy URL
	GitHubMirror string // auto (default), fast, gh-proxy, off, or comma-separated https:// mirror URLs
	SpeedTest    bool   // probe live GitHub mirrors + direct via Range throughput before downloading
	CAPath       string // optional PEM bundle for private CA custom URLs
	DisableHTTP3 bool   // disable opportunistic HTTP/3 (QUIC) fallback (also via OMF_DISABLE_HTTP3=1)
	HTTPClient   *http.Client
	Now          func() time.Time

	// MinSpeedBytesPerSec sets the sustained speed floor before switching to the
	// next mirror (0 uses DefaultMinSpeedBytesPerSec = 512 KiB/s; < 0 disables).
	MinSpeedBytesPerSec int64
	// IdleTimeout cancels a stalled download stream receiving zero bytes (0 uses 20s).
	IdleTimeout time.Duration
	// SpeedGracePeriod and SpeedWindow tune rolling speed monitoring (0 uses 8s each).
	SpeedGracePeriod time.Duration
	SpeedWindow      time.Duration
	// DirectProbeTimeout caps direct GitHub connect/header wait when mirror
	// fallbacks exist so users in regions with slow/blocked GitHub switch quickly.
	DirectProbeTimeout time.Duration

	// Warn receives non-fatal degradations. A release that ships no checksums
	// file still verifies against the pinned sha256, but the second, independent
	// source is missing -- the run must say so instead of silently downgrading.
	Warn func(string)

	// Progress, when non-nil, creates a progress reporter for byte transfers.
	// CLI callers leave it nil under --json so stdout stays pure JSON.
	Progress ProgressFactory
}

// Downloader is safe for reuse; each Fetch is independent.
type Downloader struct {
	options          Options
	defaultTransport http.RoundTripper
}

// New validates options and applies safe defaults.
func New(options Options) (*Downloader, error) {
	if strings.TrimSpace(options.Dir) == "" {
		return nil, apperrors.New(apperrors.E4005, "download directory is required")
	}
	if !filepath.IsAbs(options.Dir) {
		return nil, apperrors.New(apperrors.E4005, "download directory must be absolute").WithDetails(map[string]any{"dir": options.Dir})
	}
	if err := netpolicy.ValidateGitHubMirror(options.GitHubMirror); err != nil {
		return nil, err
	}
	if options.MaxBytes <= 0 {
		options.MaxBytes = defaultMaxBytes
	}
	if options.MaxRedirects < 0 {
		options.MaxRedirects = defaultMaxRedirects
	}
	if options.Timeout <= 0 {
		options.Timeout = defaultTimeout
	}
	if options.MinSpeedBytesPerSec == 0 {
		options.MinSpeedBytesPerSec = DefaultMinSpeedBytesPerSec
	}
	if options.IdleTimeout <= 0 {
		options.IdleTimeout = defaultIdleTimeout
	}
	if options.SpeedGracePeriod <= 0 {
		options.SpeedGracePeriod = defaultSpeedGracePeriod
	}
	if options.SpeedWindow <= 0 {
		options.SpeedWindow = defaultSpeedWindow
	}
	if options.DirectProbeTimeout <= 0 {
		options.DirectProbeTimeout = defaultDirectProbeTimeout
	}
	var tr http.RoundTripper
	if options.HTTPClient == nil {
		var err error
		tr, err = netpolicy.NewRoundTripperWithConfig(options.Timeout, options.Proxy, options.CAPath, !options.DisableHTTP3)
		if err != nil {
			return nil, err
		}
	} else if _, err := netpolicy.ValidateProxyURL(options.Proxy); err != nil {
		return nil, err
	}
	return &Downloader{options: options, defaultTransport: tr}, nil
}

// Fetch downloads, verifies and records one artifact.
func (d *Downloader) Fetch(ctx context.Context, release model.Release) (model.Artifact, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	logging.FromContext(ctx).Debug("download start", "asset", release.AssetName, "sha256", release.AssetSHA256)

	sha := strings.ToLower(strings.TrimSpace(release.AssetSHA256))
	if !checksum.IsLowerHex64(sha) {
		return model.Artifact{}, apperrors.New(apperrors.E4002, "asset sha256 is invalid").WithDetails(map[string]any{"asset_sha256": release.AssetSHA256})
	}
	name := strings.TrimSpace(release.AssetName)
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name || strings.ContainsAny(name, "/\\") || strings.EqualFold(name, artifactFileName) {
		return model.Artifact{}, apperrors.New(apperrors.E4005, "asset name is unsafe").WithDetails(map[string]any{"asset": release.AssetName})
	}
	if !netpolicy.IsCustomURL(release.AssetURL) {
		return model.Artifact{}, apperrors.New(apperrors.E4001, "asset url must be http(s)").WithDetails(map[string]any{"url": release.AssetURL})
	}

	targetDir := filepath.Join(d.options.Dir, sha[:16])
	if !platform.NoSymlinkComponents(d.options.Dir, targetDir) {
		return model.Artifact{}, apperrors.New(apperrors.E4005,
			"download path contains a symbolic link").WithDetails(map[string]any{"dir": targetDir})
	}
	_, statErr := os.Stat(targetDir)
	createdDir := errors.Is(statErr, os.ErrNotExist)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return model.Artifact{}, apperrors.New(apperrors.E4005, "cannot create download directory").WithCause(err.Error())
	}

	var ownerMarker string
	if createdDir {
		marker, err := os.CreateTemp(targetDir, ".owner-*")
		if err == nil {
			ownerMarker = marker.Name()
			_ = marker.Close()
		}
	}
	cleanupDir := func() {
		if ownerMarker == "" {
			return
		}
		_ = os.Remove(ownerMarker)
		ownerMarker = ""
		_ = os.Remove(targetDir)
	}
	clearOwnerMarker := func() {
		if ownerMarker != "" {
			_ = os.Remove(ownerMarker)
			ownerMarker = ""
		}
	}
	finalPath := filepath.Join(targetDir, name)

	if err := d.verifyChecksumsFile(ctx, release); err != nil {
		cleanupDir()
		return model.Artifact{}, err
	}

	downloaded := false
	if matches, err := fileMatches(ctx, finalPath, sha); err != nil {
		clearOwnerMarker()
		return model.Artifact{}, err
	} else if !matches {
		if err := d.download(ctx, release.AssetURL, finalPath, sha); err != nil {
			cleanupDir()
			return model.Artifact{}, err
		}
		downloaded = true
	}

	var companionPaths map[string]string
	var downloadedCompanions []string
	if len(release.CompanionAssets) > 0 {
		companionPaths = make(map[string]string, len(release.CompanionAssets))
		seenNames := map[string]struct{}{strings.ToLower(name): {}}
		for _, comp := range release.CompanionAssets {
			compKey := strings.TrimSpace(comp.Name)
			compSHA := strings.ToLower(strings.TrimSpace(comp.AssetSHA256))
			compName := strings.TrimSpace(comp.AssetName)
			if compKey == "" || !checksum.IsLowerHex64(compSHA) {
				cleanupDownloaded(downloaded, finalPath, downloadedCompanions)
				cleanupDir()
				return model.Artifact{}, apperrors.New(apperrors.E4002, "companion asset metadata is invalid").
					WithDetails(map[string]any{"companion": comp.Name, "asset": comp.AssetName})
			}
			if compName == "" || compName == "." || compName == ".." || filepath.Base(compName) != compName ||
				strings.ContainsAny(compName, "/\\") || strings.EqualFold(compName, artifactFileName) {
				cleanupDownloaded(downloaded, finalPath, downloadedCompanions)
				cleanupDir()
				return model.Artifact{}, apperrors.New(apperrors.E4005, "companion asset name is unsafe").
					WithDetails(map[string]any{"asset": comp.AssetName})
			}
			if _, dup := seenNames[strings.ToLower(compName)]; dup {
				cleanupDownloaded(downloaded, finalPath, downloadedCompanions)
				cleanupDir()
				return model.Artifact{}, apperrors.New(apperrors.E4005, "duplicate asset name in release").
					WithDetails(map[string]any{"asset": compName})
			}
			seenNames[strings.ToLower(compName)] = struct{}{}
			if !netpolicy.IsCustomURL(comp.AssetURL) {
				cleanupDownloaded(downloaded, finalPath, downloadedCompanions)
				cleanupDir()
				return model.Artifact{}, apperrors.New(apperrors.E4001, "companion asset url must be http(s)").
					WithDetails(map[string]any{"url": comp.AssetURL})
			}
			if strings.TrimSpace(comp.ChecksumsURL) != "" {
				if err := d.verifyAssetChecksumsFile(ctx, comp.ChecksumsURL, "", compName, compSHA); err != nil {
					cleanupDownloaded(downloaded, finalPath, downloadedCompanions)
					cleanupDir()
					return model.Artifact{}, err
				}
			}
			compPath := filepath.Join(targetDir, compName)
			if matches, err := fileMatches(ctx, compPath, compSHA); err != nil {
				clearOwnerMarker()
				return model.Artifact{}, err
			} else if !matches {
				if err := d.download(ctx, comp.AssetURL, compPath, compSHA); err != nil {
					cleanupDownloaded(downloaded, finalPath, downloadedCompanions)
					cleanupDir()
					return model.Artifact{}, err
				}
				downloadedCompanions = append(downloadedCompanions, compPath)
			}
			companionPaths[compKey] = compPath
		}
	}

	artifact, err := d.record(targetDir, release, finalPath, sha, companionPaths)
	if err != nil {
		cleanupDownloaded(downloaded, finalPath, downloadedCompanions)
		cleanupDir()
		return model.Artifact{}, err
	}
	clearOwnerMarker()
	return artifact, nil
}

func cleanupDownloaded(primaryDownloaded bool, primaryPath string, companions []string) {
	if primaryDownloaded {
		_ = os.Remove(primaryPath)
	}
	for _, p := range companions {
		_ = os.Remove(p)
	}
}

func (d *Downloader) record(targetDir string, release model.Release, finalPath, sha string, companionPaths map[string]string) (model.Artifact, error) {
	now := time.Now
	if d.options.Now != nil {
		now = d.options.Now
	}
	artifact := model.Artifact{
		Schema:         model.ArtifactSchema,
		ArtifactID:     "art-" + sha[:16],
		Provider:       release.Provider,
		ReleaseTag:     release.ReleaseTag,
		AssetName:      filepath.Base(finalPath),
		AssetSHA256:    sha,
		LocalPath:      finalPath,
		CompanionPaths: companionPaths,
		Verified:       true,
		DownloadedAt:   now().UTC().Format(time.RFC3339),
		Warnings:       release.Warnings,
	}
	if err := writeArtifact(filepath.Join(targetDir, artifactFileName), artifact); err != nil {
		return model.Artifact{}, err
	}
	return artifact, nil
}
