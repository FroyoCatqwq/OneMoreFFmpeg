// Package app orchestrates cross-module write transactions and owns the
// DataRoot transaction lock. Single-module commands call features directly
// without passing through this layer.
package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/download"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// InstallRequest describes a full install use case (optional download + install).
type InstallRequest struct {
	DataRoot                  string
	Release                   model.Release
	ArtifactPath              string
	DownloadDir               string
	MaxBytes                  int64
	MaxRedirects              int
	MinSpeedBytesPerSec       int64
	Timeout                   time.Duration
	Proxy                     string
	GitHubMirror              string
	SpeedTest                 bool
	CAPath                    string
	DisableHTTP3              bool
	Apply                     bool
	Force                     bool
	NoCurrent                 bool
	EmitLock                  bool
	AllowNonfree              bool
	AllowTrackSwitch          bool
	DeferOpposingTrackCleanup bool
	System                    bool
	AuthorizeSystem           bool
	OverwriteSystemFFmpeg     bool
	SystemBinDir              string
	Warn                      func(string)
	Progress                  download.ProgressFactory
	InstallProgress           install.ProgressFactory
	Stage                     func(string)
	Runner                    ffexec.Runner
}

// InstallRelease coordinates consent checks, archive resolution/download,
// the single DataRoot transaction lock (when Apply is true), and installation.
func InstallRelease(ctx context.Context, req InstallRequest) (model.InstallData, error) {
	if err := ValidateHostInstallTarget(req.Release.Target); err != nil {
		return model.InstallData{}, err
	}
	if req.OverwriteSystemFFmpeg {
		if _, err := install.ValidateSystemOverwriteGates(install.SystemOverwriteOptions{
			DataRoot:        req.DataRoot,
			TargetDir:       req.SystemBinDir,
			System:          req.System,
			AuthorizeSystem: req.AuthorizeSystem,
			Force:           req.Force,
			Apply:           req.Apply,
		}); err != nil {
			return model.InstallData{}, err
		}
	}
	if req.Release.LicenseHint == "nonfree" || provider.IsNonfreeVariant(req.Release.Variant) {
		if !req.AllowNonfree {
			return model.InstallData{}, apperrors.New(apperrors.E7001, "nonfree binaries require --allow-nonfree").WithDetails(map[string]any{
				"provider": req.Release.Provider,
				"asset":    req.Release.AssetName,
			})
		}
	}
	if !req.AllowTrackSwitch {
		if err := CheckTrackConflict(req.DataRoot, req.Release.Channel, install.TargetDir(req.DataRoot, req.Release)); err != nil {
			return model.InstallData{}, err
		}
	}
	if req.Apply && req.NoCurrent {
		opposing, err := FindOpposingTrackInstallations(req.DataRoot, req.Release.Channel, install.TargetDir(req.DataRoot, req.Release))
		if err != nil {
			return model.InstallData{}, err
		}
		if len(opposing) > 0 {
			return model.InstallData{}, apperrors.New(apperrors.E7001,
				"cannot use --no-current when switching between daily and stable tracks (daily and stable builds cannot coexist)").
				WithDetails(map[string]any{
					"target_channel":        NormalizeTrack(req.Release.Channel),
					"opposing_installation": opposing[0].Summary(),
				})
		}
	}
	// Fast path: if this exact release (matching AssetSHA256) is already installed
	// and healthy under DataRoot, skip downloading and re-extracting unless --force.
	if !req.Force && strings.TrimSpace(req.ArtifactPath) == "" {
		existing, found, err := checkAlreadyInstalled(ctx, req)
		if err != nil {
			return model.InstallData{}, err
		}
		if found {
			if req.Apply && !req.DeferOpposingTrackCleanup {
				removed, rmErr := RemoveOpposingTrackInstallations(req.DataRoot, req.Release.Channel, existing.RootDir)
				if rmErr != nil {
					return model.InstallData{}, rmErr
				}
				existing.RemovedOpposingTracks = removed
			}
			return existing, nil
		}
		if req.Apply && req.Warn != nil {
			if unmanaged := findUnmanagedPathFFmpeg(req.DataRoot); unmanaged != "" {
				req.Warn(fmt.Sprintf("unmanaged ffmpeg already exists on PATH at %s; installing OneMoreFFmpeg-managed latest build alongside it", unmanaged))
			}
		}
	}
	archivePath, companionPaths, err := resolveInstallArchive(ctx, req)
	if err != nil {
		return model.InstallData{}, err
	}
	if req.Apply {
		unlock, err := lock.DataRoot(req.DataRoot)
		if err != nil {
			return model.InstallData{}, err
		}
		defer unlock()
	}
	instProgress := req.InstallProgress
	if instProgress == nil && req.Progress != nil {
		instProgress = func(label string, total int64) output.Progress {
			return req.Progress(label, total)
		}
	}
	installed, err := install.Run(ctx, install.Options{
		DataRoot:          req.DataRoot,
		Release:           req.Release,
		ArchivePath:       archivePath,
		CompanionArchives: companionPaths,
		Apply:             req.Apply,
		Force:             req.Force,
		NoCurrent:         req.NoCurrent,
		EmitLock:          req.EmitLock,
		System:            req.System,
		Runner:            req.Runner,
		Progress:          instProgress,
		Stage:             req.Stage,
	})
	if err != nil {
		return model.InstallData{}, err
	}
	if req.Apply && !req.DeferOpposingTrackCleanup {
		removed, rmErr := removeOpposingTracksUnlocked(req.DataRoot, req.Release.Channel, installed.RootDir)
		if rmErr != nil {
			return model.InstallData{}, rmErr
		}
		installed.RemovedOpposingTracks = removed
	}
	if req.OverwriteSystemFFmpeg {
		sourceBinDir := filepath.Join(installed.RootDir, "bin")
		sysRes, sysErr := install.OverwriteSystemFFmpegTrio(ctx, install.SystemOverwriteOptions{
			DataRoot:        req.DataRoot,
			SourceBinDir:    sourceBinDir,
			TargetDir:       req.SystemBinDir,
			System:          req.System,
			AuthorizeSystem: req.AuthorizeSystem,
			Force:           req.Force,
			Apply:           req.Apply,
		})
		if sysErr != nil {
			return model.InstallData{}, sysErr
		}
		installed.SystemOverwrite = sysRes
	}
	return installed, nil
}

func resolveInstallArchive(ctx context.Context, req InstallRequest) (string, map[string]string, error) {
	if explicit := strings.TrimSpace(req.ArtifactPath); explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", nil, apperrors.New(apperrors.E7001, "--artifact must be an absolute path")
		}
		if err := verifyArchive(ctx, explicit, req.Release.AssetSHA256); err != nil {
			return "", nil, err
		}
		var companions map[string]string
		if len(req.Release.CompanionAssets) > 0 {
			companions = make(map[string]string, len(req.Release.CompanionAssets))
			dir := filepath.Dir(explicit)
			for _, comp := range req.Release.CompanionAssets {
				candidate := filepath.Join(dir, comp.AssetName)
				if _, statErr := os.Stat(candidate); statErr != nil {
					if comp.Optional {
						continue
					}
					return "", nil, apperrors.New(apperrors.E7007, "companion archive file not found next to --artifact").
						WithDetails(map[string]any{"companion": comp.Name, "expected_path": candidate})
				}
				if err := verifyArchive(ctx, candidate, comp.AssetSHA256); err != nil {
					return "", nil, err
				}
				companions[comp.Name] = candidate
			}
		}
		return explicit, companions, nil
	}
	sha := strings.ToLower(strings.TrimSpace(req.Release.AssetSHA256))
	if len(sha) < 16 {
		return "", nil, apperrors.New(apperrors.E3002, "release asset sha256 is too short").WithDetails(map[string]any{
			"asset": req.Release.AssetName, "sha256": req.Release.AssetSHA256,
		})
	}
	expectedDir := filepath.Join(req.DownloadDir, sha[:16])
	expected := filepath.Join(expectedDir, req.Release.AssetName)
	if !req.Apply {
		var companions map[string]string
		if len(req.Release.CompanionAssets) > 0 {
			companions = make(map[string]string, len(req.Release.CompanionAssets))
			for _, comp := range req.Release.CompanionAssets {
				companions[comp.Name] = filepath.Join(expectedDir, comp.AssetName)
			}
		}
		return expected, companions, nil
	}
	instance, err := download.New(download.Options{
		Dir:                 req.DownloadDir,
		MaxBytes:            req.MaxBytes,
		MaxRedirects:        req.MaxRedirects,
		MinSpeedBytesPerSec: req.MinSpeedBytesPerSec,
		Timeout:             req.Timeout,
		Proxy:               req.Proxy,
		GitHubMirror:        req.GitHubMirror,
		SpeedTest:           req.SpeedTest,
		CAPath:              req.CAPath,
		DisableHTTP3:        req.DisableHTTP3,
		Warn:                req.Warn,
		Progress:            req.Progress,
	})
	if err != nil {
		return "", nil, err
	}
	artifact, err := instance.Fetch(ctx, req.Release)
	if err != nil {
		return "", nil, err
	}
	return artifact.LocalPath, artifact.CompanionPaths, nil
}

func verifyArchive(ctx context.Context, path, expected string) error {
	// #nosec G304 -- computes SHA-256 of local archive path supplied by install flow
	file, err := os.Open(path)
	if err != nil {
		return apperrors.New(apperrors.E7007, "archive file cannot be read").WithCause(err.Error())
	}
	defer file.Close()
	if info, statErr := file.Stat(); statErr != nil {
		return apperrors.New(apperrors.E7007, "archive file cannot be inspected").WithCause(statErr.Error())
	} else if info.IsDir() {
		return apperrors.New(apperrors.E7007, "archive path is a directory").WithDetails(map[string]any{"path": path})
	}
	sum, _, err := checksum.StreamSHA256(ctx, file)
	if err != nil {
		return err
	}
	want := strings.ToLower(strings.TrimSpace(expected))
	if sum != want {
		return apperrors.New(apperrors.E4002, "archive does not match the pinned sha256").WithDetails(map[string]any{
			"expected": expected,
			"actual":   sum,
		})
	}
	return nil
}

func checkAlreadyInstalled(ctx context.Context, req InstallRequest) (model.InstallData, bool, error) {
	if req.Apply {
		unlock, err := lock.DataRoot(req.DataRoot)
		if err != nil {
			return model.InstallData{}, false, err
		}
		defer unlock()
	}
	return install.CheckExisting(ctx, install.Options{
		DataRoot:  req.DataRoot,
		Release:   req.Release,
		Apply:     req.Apply,
		Force:     req.Force,
		NoCurrent: req.NoCurrent,
		EmitLock:  req.EmitLock,
		Runner:    req.Runner,
	})
}

func findUnmanagedPathFFmpeg(dataRoot string) string {
	found, err := exec.LookPath("ffmpeg")
	if err != nil || strings.TrimSpace(found) == "" {
		return ""
	}
	resolved := found
	if eval, evalErr := filepath.EvalSymlinks(found); evalErr == nil && eval != "" {
		resolved = eval
	}
	if dataRoot != "" {
		if platform.LexicallyInside(dataRoot, found) || platform.LexicallyInside(dataRoot, resolved) {
			return ""
		}
	}
	return found
}
