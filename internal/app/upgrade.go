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
	DataRoot            string
	Root                string
	InstallationID      string
	Release             model.Release
	ArtifactPath        string
	DownloadDir         string
	MaxBytes            int64
	MaxRedirects        int
	MinSpeedBytesPerSec int64
	Timeout             time.Duration
	Proxy               string
	GitHubMirror        string
	CAPath              string
	DisableHTTP3        bool
	Apply               bool
	Force               bool
	SaveOld             bool
	EmitLock            bool
	AllowNonfree        bool
	SelfExecutable      string
	NoEnv               bool
	NoPath              bool
	NoVariables         bool
	NoShellRC           bool
	LAECompat           bool
	System              bool
	AuthorizeSystem     bool
	EnvStore            platform.EnvStore
	Warn                func(string)
	Progress            download.ProgressFactory
	Stage               func(string)
	Notice              func(string)
	Runner              ffexec.Runner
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
	if err := ValidateHostInstallTarget(req.Release.Target); err != nil {
		return UpgradeResult{}, err
	}
	if !req.NoEnv && req.System {
		if err := platform.AuthorizeSystemScope(req.AuthorizeSystem, req.Apply); err != nil {
			return UpgradeResult{}, err
		}
	}
	if req.Release.LicenseHint == "nonfree" || provider.IsNonfreeVariant(req.Release.Variant) {
		if !req.AllowNonfree {
			return UpgradeResult{}, apperrors.New(apperrors.E7001, "nonfree binaries require --allow-nonfree").WithDetails(map[string]any{
				"provider": req.Release.Provider,
				"asset":    req.Release.AssetName,
			})
		}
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

	if sameAsset && !req.Force {
		return UpgradeResult{
			Upgrade: model.UpgradeData{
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
				NewInstallationID:      prev.InstallationID,
				NewRootDir:             prev.RootDir,
				NewReleaseTag:          req.Release.ReleaseTag,
				NewAssetName:           req.Release.AssetName,
				NewAssetSHA256:         newAssetSHA,
				CurrentPointer:         currentKind,
				UpdateAvailable:        false,
				UpToDate:               true,
				SaveOld:                req.SaveOld,
				OldRemoved:             false,
				DryRun:                 !req.Apply,
				Applied:                false,
			},
			EnvSkipped: true,
		}, nil
	}

	// Only pass Force to install.Run when targeting the exact same directory
	// (or an existing directory that must be overwritten). Passing Force on a
	// different sibling short-SHA directory would cause install.Run to
	// quarantine sibling installs under the same <provider>/<tag>, which would
	// conflict with --save-old.
	installForce := false
	if req.Force {
		if samePath(newTargetDir, prev.RootDir) {
			installForce = true
		} else if _, statErr := os.Stat(newTargetDir); statErr == nil {
			installForce = true
		}
	}

	if !req.Apply {
		previewRes, err := OneKeyInstall(ctx, OneKeyInstallRequest{
			Install: InstallRequest{
				DataRoot:            req.DataRoot,
				Release:             req.Release,
				ArtifactPath:        req.ArtifactPath,
				DownloadDir:         req.DownloadDir,
				MaxBytes:            req.MaxBytes,
				MaxRedirects:        req.MaxRedirects,
				MinSpeedBytesPerSec: req.MinSpeedBytesPerSec,
				Timeout:             req.Timeout,
				Proxy:               req.Proxy,
				GitHubMirror:        req.GitHubMirror,
				CAPath:              req.CAPath,
				DisableHTTP3:        req.DisableHTTP3,
				Apply:               false,
				Force:               installForce,
				NoCurrent:           false,
				EmitLock:            req.EmitLock,
				AllowNonfree:        req.AllowNonfree,
				AllowTrackSwitch:    true,
				Warn:                req.Warn,
				Progress:            req.Progress,
				Stage:               req.Stage,
				Runner:              req.Runner,
			},
			SelfExecutable:  req.SelfExecutable,
			NoEnv:           req.NoEnv,
			NoPath:          req.NoPath,
			NoVariables:     req.NoVariables,
			NoShellRC:       req.NoShellRC,
			LAECompat:       req.LAECompat,
			System:          req.System,
			AuthorizeSystem: req.AuthorizeSystem,
			EnvStore:        req.EnvStore,
		})
		if err != nil {
			return UpgradeResult{}, err
		}
		return UpgradeResult{
			Upgrade: model.UpgradeData{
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
				NewInstallationID:      previewRes.Install.InstallationID,
				NewRootDir:             previewRes.Install.RootDir,
				NewReleaseTag:          req.Release.ReleaseTag,
				NewAssetName:           req.Release.AssetName,
				NewAssetSHA256:         newAssetSHA,
				CurrentPointer:         previewRes.Install.CurrentPointer,
				UpdateAvailable:        !sameAsset,
				UpToDate:               sameAsset,
				SaveOld:                req.SaveOld,
				OldRemoved:             false,
				DryRun:                 true,
				Applied:                false,
				LockPath:               previewRes.Install.LockPath,
			},
			Env:        previewRes.Env,
			EnvSkipped: previewRes.EnvSkipped,
		}, nil
	}

	// Notify the user upfront before downloading when switching between
	// mutually exclusive daily/stable tracks.
	if trackSwitched || len(opposing) > 0 {
		notify := req.Notice
		if notify == nil {
			notify = req.Stage
		}
		if notify != nil {
			prevID := prev.InstallationID
			if prevID == "" {
				prevID = prev.RootDir
			}
			notify(fmt.Sprintf("switching track: %s -> %s (mutually exclusive; existing %s installation %s will be removed after verification)",
				prevChannel, newChannel, prevChannel, prevID))
		}
	}

	// Step 1: Download, verify, extract, validate binaries, switch `current`, and refresh env.
	// If anything fails here, OneKeyInstall rolls back cleanly and prev.RootDir remains untouched.
	installRes, err := OneKeyInstall(ctx, OneKeyInstallRequest{
		Install: InstallRequest{
			DataRoot:            req.DataRoot,
			Release:             req.Release,
			ArtifactPath:        req.ArtifactPath,
			DownloadDir:         req.DownloadDir,
			MaxBytes:            req.MaxBytes,
			MaxRedirects:        req.MaxRedirects,
			MinSpeedBytesPerSec: req.MinSpeedBytesPerSec,
			Timeout:             req.Timeout,
			Proxy:               req.Proxy,
			GitHubMirror:        req.GitHubMirror,
			CAPath:              req.CAPath,
			DisableHTTP3:        req.DisableHTTP3,
			Apply:               true,
			Force:               installForce,
			NoCurrent:           false,
			EmitLock:            req.EmitLock,
			AllowNonfree:        req.AllowNonfree,
			AllowTrackSwitch:    true,
			Warn:                req.Warn,
			Progress:            req.Progress,
			Stage:               req.Stage,
			Runner:              req.Runner,
		},
		SelfExecutable:  req.SelfExecutable,
		NoEnv:           req.NoEnv,
		NoPath:          req.NoPath,
		NoVariables:     req.NoVariables,
		NoShellRC:       req.NoShellRC,
		LAECompat:       req.LAECompat,
		System:          req.System,
		AuthorizeSystem: req.AuthorizeSystem,
		EnvStore:        req.EnvStore,
	})
	if err != nil {
		return UpgradeResult{}, err
	}

	// Step 2: Only after the new installation is verified and active, delete the
	// previous version directory when SaveOld is false.
	oldRemoved := false
	journalID := journal.NewID()
	unlock, err := lock.DataRoot(req.DataRoot)
	if err != nil {
		return UpgradeResult{}, err
	}
	defer unlock()

	journalDir := filepath.Join(req.DataRoot, "journal")
	record := journal.Record{
		ID:       journalID,
		Action:   "upgrade",
		Status:   journal.StatusPending,
		Target:   installRes.Install.RootDir,
		Previous: prev.RootDir,
		Details: map[string]string{
			"provider":                 req.Release.Provider,
			"previous_root":            prev.RootDir,
			"previous_installation_id": prev.InstallationID,
			"new_root":                 installRes.Install.RootDir,
			"new_installation_id":      installRes.Install.InstallationID,
			"install_journal_id":       installRes.Install.JournalID,
			"save_old":                 fmt.Sprintf("%t", req.SaveOld),
		},
	}
	if err := journal.Write(journalDir, record); err != nil {
		return UpgradeResult{}, err
	}

	if !req.SaveOld {
		appsRoot := filepath.Join(req.DataRoot, "apps")
		if !samePath(prev.RootDir, installRes.Install.RootDir) {
			if _, statErr := os.Stat(prev.RootDir); errors.Is(statErr, os.ErrNotExist) {
				// Already removed during opposing-track cleanup in OneKeyInstall.
				oldRemoved = true
			} else {
				_, activeTarget := install.InspectCurrent(req.DataRoot)
				if activeTarget != "" && samePath(activeTarget, prev.RootDir) {
					record.Status = journal.StatusFailed
					record.Details["error"] = "refusing to delete previous installation still referenced by current"
					_ = journal.Write(journalDir, record)
					return UpgradeResult{}, apperrors.New(apperrors.E5004, "current pointer still targets previous installation")
				}
				if err := validateUninstallRoot(appsRoot, prev.RootDir); err != nil {
					record.Status = journal.StatusFailed
					record.Details["error"] = err.Error()
					_ = journal.Write(journalDir, record)
					return UpgradeResult{}, err
				}
				if err := os.RemoveAll(prev.RootDir); err != nil {
					record.Status = journal.StatusFailed
					record.Details["error"] = err.Error()
					_ = journal.Write(journalDir, record)
					return UpgradeResult{}, apperrors.New(apperrors.E5007, "previous FFmpeg installation cannot be deleted").
						WithDetails(map[string]any{"previous_root": prev.RootDir, "new_root": installRes.Install.RootDir}).
						WithCause(err.Error())
				}
				pruneEmptyAppsParents(appsRoot, prev.RootDir)
				oldRemoved = true
			}
		} else if installForce && installRes.Install.JournalID != "" {
			// Forced same-directory reinstall quarantined the previous copy under
			// <data-root>/quarantine/<installJournalID>/; clean it up when not saving old.
			qDir := filepath.Join(req.DataRoot, "quarantine", installRes.Install.JournalID)
			if _, statErr := os.Stat(qDir); statErr == nil {
				_ = os.RemoveAll(qDir)
				oldRemoved = true
			}
		}
	}

	record.Details["old_removed"] = fmt.Sprintf("%t", oldRemoved)
	record.Status = journal.StatusCommitted
	if err := journal.Write(journalDir, record); err != nil {
		return UpgradeResult{}, apperrors.New(apperrors.E5009, "upgrade journal cannot be written").WithCause(err.Error())
	}

	return UpgradeResult{
		Upgrade: model.UpgradeData{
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
			NewInstallationID:      installRes.Install.InstallationID,
			NewRootDir:             installRes.Install.RootDir,
			NewReleaseTag:          req.Release.ReleaseTag,
			NewAssetName:           req.Release.AssetName,
			NewAssetSHA256:         installRes.Install.AssetSHA256,
			CurrentPointer:         installRes.Install.CurrentPointer,
			UpdateAvailable:        !sameAsset,
			UpToDate:               false,
			SaveOld:                req.SaveOld,
			OldRemoved:             oldRemoved,
			RemovedOpposingTracks:  installRes.Install.RemovedOpposingTracks,
			DryRun:                 false,
			Applied:                true,
			JournalID:              journalID,
			InstallJournalID:       installRes.Install.JournalID,
			LockPath:               installRes.Install.LockPath,
		},
		Env:        installRes.Env,
		EnvSkipped: installRes.EnvSkipped,
	}, nil
}
