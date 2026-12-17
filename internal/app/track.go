package app

import (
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
