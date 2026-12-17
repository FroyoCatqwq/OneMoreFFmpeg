package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
)

var (
	stableTagPattern   = regexp.MustCompile(`^n?[0-9]+\.[0-9]+(?:\.[0-9]+)?$`)
	stableAssetPattern = regexp.MustCompile(`-n[0-9]+\.[0-9]+-`)
)

// NormalizeTrack maps provider channel/track tokens into the two mutually
// exclusive managed tracks: "daily" or "stable".
func NormalizeTrack(channel string) string {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "stable", "release":
		return "stable"
	default:
		return "daily"
	}
}

// ValidateTrackFlag validates an explicit CLI --track value before preflight
// mutual-exclusivity checks run. Empty means omitted (default).
func ValidateTrackFlag(channel string) error {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "", "daily", "snapshot", "stable", "release":
		return nil
	default:
		return apperrors.New(apperrors.E3004, "unsupported release track; use daily or stable").
			WithDetails(map[string]any{"channel": channel})
	}
}

// InferRequestedTrack derives the effective managed track ("daily" or "stable")
// from raw CLI --track and --release-line flags prior to online resolution.
func InferRequestedTrack(channel, releaseLine string) string {
	if strings.TrimSpace(channel) != "" {
		return NormalizeTrack(channel)
	}
	line := strings.TrimSpace(releaseLine)
	if strings.EqualFold(line, "stable") || stableTagPattern.MatchString(line) {
		return "stable"
	}
	return "daily"
}

// CheckTrackConflict fails fast when an opposing managed release track
// ("daily" vs "stable") is already installed under <data-root>/apps.
// Install / one-install call this before resolving or downloading so users
// never start downloading an opposing track unexpectedly.
func CheckTrackConflict(dataRoot, targetChannel, excludeRoot string) error {
	opposing, err := FindOpposingTrackInstallations(dataRoot, targetChannel, excludeRoot)
	if err != nil {
		return err
	}
	if len(opposing) == 0 {
		return nil
	}
	want := NormalizeTrack(targetChannel)
	existing := opposing[0].EffectiveChannel()
	hint := fmt.Sprintf("run `one-more-ffmpeg upgrade --track %s` to switch tracks, or `one-more-ffmpeg one-uninstall` first", want)
	return apperrors.New(apperrors.E7001,
		fmt.Sprintf("cannot install %s track while %s track is installed (mutually exclusive); use `upgrade --track %s` or `one-uninstall` first",
			want, existing, want)).
		WithDetails(map[string]any{
			"requested_track":        want,
			"existing_track":         existing,
			"opposing_installations": managedSummaries(opposing),
			"hint":                   hint,
		})
}

// FindOpposingTrackInstallations returns managed installations under
// <data-root>/apps whose track opposes targetChannel (excluding excludeRoot).
func FindOpposingTrackInstallations(dataRoot, targetChannel, excludeRoot string) ([]ManagedInstallation, error) {
	want := NormalizeTrack(targetChannel)
	managed, err := ListManagedInstallations(dataRoot)
	if err != nil {
		return nil, err
	}
	var opposing []ManagedInstallation
	for _, item := range managed {
		if excludeRoot != "" && samePath(item.RootDir, excludeRoot) {
			continue
		}
		if item.EffectiveChannel() != want {
			opposing = append(opposing, item)
		}
	}
	return opposing, nil
}

// RemoveOpposingTrackInstallations acquires the DataRoot transaction lock and
// deletes any managed installations belonging to the opposing release track
// so daily and stable builds never coexist.
func RemoveOpposingTrackInstallations(dataRoot, targetChannel, activeRoot string) ([]string, error) {
	unlock, err := lock.DataRoot(dataRoot)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return removeOpposingTracksUnlocked(dataRoot, targetChannel, activeRoot)
}

func removeOpposingTracksUnlocked(dataRoot, targetChannel, activeRoot string) ([]string, error) {
	opposing, err := FindOpposingTrackInstallations(dataRoot, targetChannel, activeRoot)
	if err != nil {
		return nil, err
	}
	if len(opposing) == 0 {
		return nil, nil
	}
	appsRoot := filepath.Join(dataRoot, "apps")
	_, currentTarget := install.InspectCurrent(dataRoot)
	var removed []string
	for _, item := range opposing {
		if activeRoot != "" && samePath(item.RootDir, activeRoot) {
			continue
		}
		if currentTarget != "" && samePath(item.RootDir, currentTarget) {
			return removed, apperrors.New(apperrors.E5004,
				"current pointer still references an opposing-track installation").
				WithDetails(map[string]any{"root": item.RootDir, "channel": item.EffectiveChannel()})
		}
		if err := validateUninstallRoot(appsRoot, item.RootDir); err != nil {
			return removed, err
		}
		if err := os.RemoveAll(item.RootDir); err != nil {
			return removed, apperrors.New(apperrors.E5007,
				"opposing-track FFmpeg installation cannot be removed").
				WithDetails(map[string]any{"root": item.RootDir, "channel": item.EffectiveChannel()}).
				WithCause(err.Error())
		}
		pruneEmptyAppsParents(appsRoot, item.RootDir)
		removed = append(removed, item.RootDir)
	}
	return removed, nil
}
