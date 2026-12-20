package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/download"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// UpgradeRequest configures an FFmpeg upgrade transaction:
// inspect current managed installation -> install & verify new release ->
// switch `current` -> refresh env -> remove previous version unless SaveOld.
type UpgradeRequest struct {
	DataRoot              string
	Root                  string
	InstallationID        string
	Release               model.Release
	ArtifactPath          string
	DownloadDir           string
	MaxBytes              int64
	MaxRedirects          int
	MinSpeedBytesPerSec   int64
	Timeout               time.Duration
	Proxy                 string
	GitHubMirror          string
	SpeedTest             bool
	CAPath                string
	DisableHTTP3          bool
	Apply                 bool
	Force                 bool
	SaveOld               bool
	EmitLock              bool
	AllowNonfree          bool
	SelfExecutable        string
	NoEnv                 bool
	NoPath                bool
	NoVariables           bool
	NoShellRC             bool
	System                bool
	AuthorizeSystem       bool
	OverwriteSystemFFmpeg bool
	EnvStore              platform.EnvStore
	Warn                  func(string)
	Progress              download.ProgressFactory
	Stage                 func(string)
	Notice                func(string)
	Runner                ffexec.Runner
}

// UpgradeResult captures both the upgrade outcome and optional environment refresh.
type UpgradeResult struct {
	Upgrade    model.UpgradeData
	Env        model.EnvSetData
	EnvSkipped bool
}

// ResolveUpgradeCurrent locates the managed installation to upgrade from:
// explicit root or installation-id first, then active `current`, then the sole
// managed installation under <data-root>/apps.
func ResolveUpgradeCurrent(dataRoot, explicitRoot, installationID string) (ManagedInstallation, error) {
	if strings.TrimSpace(explicitRoot) != "" && strings.TrimSpace(installationID) != "" {
		return ManagedInstallation{}, apperrors.New(apperrors.E7001, "use at most one of --root or --installation-id")
	}
	var root string
	var err error
	switch {
	case strings.TrimSpace(explicitRoot) != "":
		root = filepath.Clean(strings.TrimSpace(explicitRoot))
	case strings.TrimSpace(installationID) != "":
		root, err = resolveRootByInstallationID(dataRoot, strings.TrimSpace(installationID))
	default:
		root, err = ResolveOneKeyUninstallRoot(dataRoot, "")
		if err != nil {
			if typed, ok := apperrors.As(err); ok && typed.Code == apperrors.E1002 {
				return ManagedInstallation{}, apperrors.New(apperrors.E1002, "no managed FFmpeg installation found to upgrade").
					WithDetails(map[string]any{
						"apps_root": filepath.Join(dataRoot, "apps"),
						"hint":      "install FFmpeg first with `one-more-ffmpeg one-key-install-ffmpeg`",
					})
			}
			return ManagedInstallation{}, err
		}
	}
	if err != nil {
		return ManagedInstallation{}, err
	}
	appsRoot := filepath.Join(dataRoot, "apps")
	if err := validateUninstallRoot(appsRoot, root); err != nil {
		return ManagedInstallation{}, err
	}
	meta, ok := InspectManagedInstallation(dataRoot, root)
	if !ok {
		return ManagedInstallation{}, apperrors.New(apperrors.E1002, "managed installation metadata cannot be read").
			WithDetails(map[string]any{"root": root})
	}
	return meta, nil
}

// Upgrade updates a managed FFmpeg installation to req.Release.
// When Apply is true and SaveOld is false, the previous installation directory
// is permanently removed ONLY after the new release is verified, switched to
// `current`, and environment updates succeed.
func Upgrade(ctx context.Context, req UpgradeRequest) (UpgradeResult, error) {
	if err := validateUpgradePreconditions(req); err != nil {
		return UpgradeResult{}, err
	}

	prev, err := ResolveUpgradeCurrent(req.DataRoot, req.Root, req.InstallationID)
	if err != nil {
		return UpgradeResult{}, err
	}

	prevChannel := prev.EffectiveChannel()
	newChannel := NormalizeTrack(req.Release.Channel)
	trackSwitched := prevChannel != newChannel
	currentKind, _ := install.InspectCurrent(req.DataRoot)
	newAssetSHA := strings.ToLower(strings.TrimSpace(req.Release.AssetSHA256))
	sameAsset := prev.AssetSHA256 != "" && newAssetSHA != "" && strings.EqualFold(prev.AssetSHA256, newAssetSHA)
	newTargetDir := install.TargetDir(req.DataRoot, req.Release)

	opposing, err := FindOpposingTrackInstallations(req.DataRoot, newChannel, newTargetDir)
	if err != nil {
		return UpgradeResult{}, err
	}
	if req.SaveOld && (trackSwitched || len(opposing) > 0) {
		return UpgradeResult{}, apperrors.New(apperrors.E7001,
			"--save-old cannot be used when switching between daily and stable tracks (daily and stable builds cannot coexist)").
			WithDetails(map[string]any{
				"previous_channel": prevChannel,
				"new_channel":      newChannel,
			})
	}

	baseData := buildUpgradeBaseData(req, prev, prevChannel, newChannel, trackSwitched, newAssetSHA)
	if sameAsset && !req.Force {
		baseData.NewInstallationID = prev.InstallationID
		baseData.NewRootDir = prev.RootDir
		baseData.CurrentPointer = currentKind
		baseData.UpToDate = true
		baseData.DryRun = !req.Apply
		return UpgradeResult{Upgrade: baseData, EnvSkipped: true}, nil
	}

	installForce := shouldForceUpgradeInstall(req.Force, newTargetDir, prev.RootDir)
	if !req.Apply {
		previewRes, err := OneKeyInstall(ctx, buildUpgradeOneKeyRequest(req, false, installForce))
		if err != nil {
			return UpgradeResult{}, err
		}
		baseData.NewInstallationID = previewRes.Install.InstallationID
		baseData.NewRootDir = previewRes.Install.RootDir
		baseData.CurrentPointer = previewRes.Install.CurrentPointer
		baseData.UpdateAvailable = !sameAsset
		baseData.UpToDate = sameAsset
		baseData.DryRun = true
		baseData.LockPath = previewRes.Install.LockPath
		return UpgradeResult{Upgrade: baseData, Env: previewRes.Env, EnvSkipped: previewRes.EnvSkipped}, nil
	}

	notifyUpgradeTrackSwitch(req, prev, prevChannel, newChannel, trackSwitched || len(opposing) > 0)

	installRes, err := OneKeyInstall(ctx, buildUpgradeOneKeyRequest(req, true, installForce))
	if err != nil {
		return UpgradeResult{}, err
	}

	journalID, oldRemoved, err := finalizeUpgradeAndCleanupOld(req, prev, installRes.Install, installForce)
	if err != nil {
		return UpgradeResult{}, err
	}

	baseData.NewInstallationID = installRes.Install.InstallationID
	baseData.NewRootDir = installRes.Install.RootDir
	baseData.NewAssetSHA256 = installRes.Install.AssetSHA256
	baseData.CurrentPointer = installRes.Install.CurrentPointer
	baseData.UpdateAvailable = !sameAsset
	baseData.OldRemoved = oldRemoved
	baseData.RemovedOpposingTracks = installRes.Install.RemovedOpposingTracks
	baseData.Applied = true
	baseData.JournalID = journalID
	baseData.InstallJournalID = installRes.Install.JournalID
	baseData.LockPath = installRes.Install.LockPath
	return UpgradeResult{Upgrade: baseData, Env: installRes.Env, EnvSkipped: installRes.EnvSkipped}, nil
}

func validateUpgradePreconditions(req UpgradeRequest) error {
	if err := ValidateHostInstallTarget(req.Release.Target); err != nil {
		return err
	}
	if !req.NoEnv && req.System {
		if err := platform.AuthorizeSystemScope(req.AuthorizeSystem, req.Apply); err != nil {
			return err
		}
	}
	if req.Release.LicenseHint == "nonfree" || provider.IsNonfreeVariant(req.Release.Variant) {
		if !req.AllowNonfree {
			return apperrors.New(apperrors.E7001, "nonfree binaries require --allow-nonfree").WithDetails(map[string]any{
				"provider": req.Release.Provider,
				"asset":    req.Release.AssetName,
			})
		}
	}
	return nil
}

func shouldForceUpgradeInstall(force bool, newTargetDir, prevRootDir string) bool {
	if !force {
		return false
	}
	if samePath(newTargetDir, prevRootDir) {
		return true
	}
	_, statErr := os.Stat(newTargetDir)
	return statErr == nil
}

func buildUpgradeBaseData(req UpgradeRequest, prev ManagedInstallation, prevChannel, newChannel string, trackSwitched bool, newAssetSHA string) model.UpgradeData {
	return model.UpgradeData{
		Schema:                 model.UpgradeSchema,
		Provider:               req.Release.Provider,
		Repository:             req.Release.Repository,
		PreviousChannel:        prevChannel,
		NewChannel:             newChannel,
		TrackSwitched:          trackSwitched,
		PreviousInstallationID: prev.InstallationID,
		PreviousRootDir:        prev.RootDir,
		PreviousReleaseTag:     prev.ReleaseTag,
		PreviousAssetSHA256:    prev.AssetSHA256,
		NewReleaseTag:          req.Release.ReleaseTag,
		NewAssetName:           req.Release.AssetName,
		NewAssetSHA256:         newAssetSHA,
		SaveOld:                req.SaveOld,
	}
}

func buildUpgradeOneKeyRequest(req UpgradeRequest, apply, installForce bool) OneKeyInstallRequest {
	return OneKeyInstallRequest{
		Install: InstallRequest{
			DataRoot:              req.DataRoot,
			Release:               req.Release,
			ArtifactPath:          req.ArtifactPath,
			DownloadDir:           req.DownloadDir,
			MaxBytes:              req.MaxBytes,
			MaxRedirects:          req.MaxRedirects,
			MinSpeedBytesPerSec:   req.MinSpeedBytesPerSec,
			Timeout:               req.Timeout,
			Proxy:                 req.Proxy,
			GitHubMirror:          req.GitHubMirror,
			SpeedTest:             req.SpeedTest,
			CAPath:                req.CAPath,
			DisableHTTP3:          req.DisableHTTP3,
			Apply:                 apply,
			Force:                 installForce,
			NoCurrent:             false,
			EmitLock:              req.EmitLock,
			AllowNonfree:          req.AllowNonfree,
			AllowTrackSwitch:      true,
			System:                req.System,
			AuthorizeSystem:       req.AuthorizeSystem,
			OverwriteSystemFFmpeg: req.OverwriteSystemFFmpeg,
			Warn:                  req.Warn,
			Progress:              req.Progress,
			Stage:                 req.Stage,
			Runner:                req.Runner,
		},
		SelfExecutable:  req.SelfExecutable,
		NoEnv:           req.NoEnv,
		NoPath:          req.NoPath,
		NoVariables:     req.NoVariables,
		NoShellRC:       req.NoShellRC,
		System:          req.System,
		AuthorizeSystem: req.AuthorizeSystem,
		EnvStore:        req.EnvStore,
	}
}

func notifyUpgradeTrackSwitch(req UpgradeRequest, prev ManagedInstallation, prevChannel, newChannel string, switched bool) {
	if !switched {
		return
	}
	notify := req.Notice
	if notify == nil {
		notify = req.Stage
	}
	if notify == nil {
		return
	}
	prevID := prev.InstallationID
	if prevID == "" {
		prevID = prev.RootDir
	}
	notify(fmt.Sprintf("switching track: %s -> %s (mutually exclusive; existing %s installation %s will be removed after verification)",
		prevChannel, newChannel, prevChannel, prevID))
}

func finalizeUpgradeAndCleanupOld(req UpgradeRequest, prev ManagedInstallation, newInst model.InstallData, installForce bool) (string, bool, error) {
	journalID := journal.NewID()
	unlock, err := lock.DataRoot(req.DataRoot)
	if err != nil {
		return "", false, err
	}
	defer unlock()

	journalDir := filepath.Join(req.DataRoot, "journal")
	record := journal.Record{
		ID:       journalID,
		Action:   "upgrade",
		Status:   journal.StatusPending,
		Target:   newInst.RootDir,
		Previous: prev.RootDir,
		Details: map[string]string{
			"provider":                 req.Release.Provider,
			"previous_root":            prev.RootDir,
			"previous_installation_id": prev.InstallationID,
			"new_root":                 newInst.RootDir,
			"new_installation_id":      newInst.InstallationID,
			"install_journal_id":       newInst.JournalID,
			"save_old":                 fmt.Sprintf("%t", req.SaveOld),
		},
	}
	if err := journal.Write(journalDir, record); err != nil {
		return "", false, err
	}

	oldRemoved := false
	if !req.SaveOld {
		removed, rmErr := removePreviousAfterUpgrade(req.DataRoot, prev.RootDir, newInst, installForce)
		if rmErr != nil {
			record.Status = journal.StatusFailed
			record.Details["error"] = rmErr.Error()
			_ = journal.Write(journalDir, record)
			return "", false, rmErr
		}
		oldRemoved = removed
	}

	record.Details["old_removed"] = fmt.Sprintf("%t", oldRemoved)
	record.Status = journal.StatusCommitted
	if err := journal.Write(journalDir, record); err != nil {
		return "", false, apperrors.New(apperrors.E5009, "upgrade journal cannot be written").WithCause(err.Error())
	}
	return journalID, oldRemoved, nil
}

func removePreviousAfterUpgrade(dataRoot, prevRoot string, newInst model.InstallData, installForce bool) (bool, error) {
	appsRoot := filepath.Join(dataRoot, "apps")
	if !samePath(prevRoot, newInst.RootDir) {
		if _, statErr := os.Stat(prevRoot); errors.Is(statErr, os.ErrNotExist) {
			return true, nil
		}
		_, activeTarget := install.InspectCurrent(dataRoot)
		if activeTarget != "" && samePath(activeTarget, prevRoot) {
			return false, apperrors.New(apperrors.E5004, "current pointer still targets previous installation")
		}
		if err := validateUninstallRoot(appsRoot, prevRoot); err != nil {
			return false, err
		}
		if err := os.RemoveAll(prevRoot); err != nil {
			return false, apperrors.New(apperrors.E5007, "previous FFmpeg installation cannot be deleted").
				WithDetails(map[string]any{"previous_root": prevRoot, "new_root": newInst.RootDir}).
				WithCause(err.Error())
		}
		pruneEmptyAppsParents(appsRoot, prevRoot)
		return true, nil
	}
	if installForce && newInst.JournalID != "" {
		qDir := filepath.Join(dataRoot, "quarantine", newInst.JournalID)
		if _, statErr := os.Stat(qDir); statErr == nil {
			_ = os.RemoveAll(qDir)
			return true, nil
		}
	}
	return false, nil
}
