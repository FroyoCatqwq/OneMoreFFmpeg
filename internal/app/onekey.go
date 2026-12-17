package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appenv "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/env"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// OneKeyInstallRequest configures the one-key install flow:
// download + install + optional environment setup.
type OneKeyInstallRequest struct {
	Install         InstallRequest
	SelfExecutable  string
	NoEnv           bool
	NoPath          bool
	NoVariables     bool
	NoShellRC       bool
	LAECompat       bool
	System          bool
	AuthorizeSystem bool
	EnvStore        platform.EnvStore
}

// OneKeyInstallResult captures both the installation result and optional env update.
type OneKeyInstallResult struct {
	Install              model.InstallData
	Env                  model.EnvSetData
	EnvSkipped           bool
	EnvAlreadyConfigured bool
}

// OneKeyInstall performs InstallRelease followed by WriteEnv (unless NoEnv is true).
func OneKeyInstall(ctx context.Context, req OneKeyInstallRequest) (OneKeyInstallResult, error) {
	if !req.NoEnv && req.System {
		if err := platform.AuthorizeSystemScope(req.AuthorizeSystem, req.Install.Apply); err != nil {
			return OneKeyInstallResult{}, err
		}
	}
	installReq := req.Install
	installReq.DeferOpposingTrackCleanup = true
	installed, err := InstallRelease(ctx, installReq)
	if err != nil {
		return OneKeyInstallResult{}, err
	}
	res := OneKeyInstallResult{Install: installed, EnvSkipped: req.NoEnv}
	cleanupOpposing := func() error {
		if !req.Install.Apply {
			return nil
		}
		removed, rmErr := RemoveOpposingTrackInstallations(req.Install.DataRoot, req.Install.Release.Channel, installed.RootDir)
		if rmErr != nil {
			return rmErr
		}
		res.Install.RemovedOpposingTracks = removed
		return nil
	}
	if req.NoEnv {
		if err := cleanupOpposing(); err != nil {
			return OneKeyInstallResult{}, err
		}
		return res, nil
	}
	if installed.AlreadyInstalled && req.Install.Apply && !req.System && !req.LAECompat && req.EnvStore == nil {
		status := appenv.Status(appenv.Options{DataRoot: req.Install.DataRoot})
		if status.PathContainsCurrent && status.ResolvedFFmpeg != "" {
			res.EnvSkipped = true
			res.EnvAlreadyConfigured = true
			if err := cleanupOpposing(); err != nil {
				return OneKeyInstallResult{}, err
			}
			return res, nil
		}
	}
	envRes, err := WriteEnv(ctx, EnvWriteRequest{
		DataRoot:        req.Install.DataRoot,
		SelfExecutable:  req.SelfExecutable,
		Add:             true,
		Apply:           req.Install.Apply,
		NoPath:          req.NoPath,
		NoVariables:     req.NoVariables,
		NoShellRC:       req.NoShellRC,
		LAECompat:       req.LAECompat,
		System:          req.System,
		AuthorizeSystem: req.AuthorizeSystem,
		Store:           req.EnvStore,
	})
	if err != nil {
		if req.Install.Apply && installed.JournalID != "" {
			if _, rbErr := RollbackJournal(context.Background(), req.Install.DataRoot, installed.JournalID, true); rbErr != nil {
				typed := apperrors.From(err)
				details := map[string]any{
					"install_journal_id": installed.JournalID,
					"root_dir":           installed.RootDir,
					"rollback_error":     rbErr.Error(),
				}
				return OneKeyInstallResult{}, apperrors.New(typed.Code, typed.Message).WithDetails(details).WithCause(typed.Cause)
			}
		}
		return OneKeyInstallResult{}, err
	}
	res.Env = envRes
	if err := cleanupOpposing(); err != nil {
		return OneKeyInstallResult{}, err
	}
	return res, nil
}

// OneKeyUninstallRequest configures the one-key uninstall flow:
// resolve target automatically (explicit root, installation id, active current,
// or sole managed install) + unset env + uninstall.
type OneKeyUninstallRequest struct {
	DataRoot        string
	Root            string
	InstallationID  string
	SelfExecutable  string
	Apply           bool
	Purge           bool
	NoEnv           bool
	NoPath          bool
	NoVariables     bool
	NoShellRC       bool
	LAECompat       bool
	System          bool
	AuthorizeSystem bool
	EnvStore        platform.EnvStore
}

// OneKeyUninstallResult captures both env cleanup and installation quarantine results.
type OneKeyUninstallResult struct {
	Uninstall        model.UninstallData
	Env              model.EnvSetData
	EnvSkipped       bool
	EnvSkippedReason string
}

// ResolveOneKeyUninstallRoot locates the managed FFmpeg directory to uninstall:
// explicitRoot first, then active `current` symlink/junction/pointer, then the
// sole managed installation containing install.json under <data-root>/apps.
func ResolveOneKeyUninstallRoot(dataRoot, explicitRoot string) (string, error) {
	if trimmed := strings.TrimSpace(explicitRoot); trimmed != "" {
		return trimmed, nil
	}
	if _, target := install.InspectCurrent(dataRoot); target != "" {
		if _, err := os.Stat(filepath.Join(target, "install.json")); err == nil {
			return target, nil
		}
	}
	appsRoot := filepath.Join(dataRoot, "apps")
	var roots []string
	walkErr := filepath.WalkDir(appsRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() || entry.Name() != "install.json" {
			return nil
		}
		roots = append(roots, filepath.Dir(path))
		return filepath.SkipDir
	})
	if walkErr != nil {
		return "", apperrors.New(apperrors.E5009, "managed installations cannot be scanned").WithCause(walkErr.Error())
	}
	slices.Sort(roots)
	roots = slices.Compact(roots)
	switch len(roots) {
	case 0:
		return "", apperrors.New(apperrors.E1002, "no managed FFmpeg installation found to uninstall").
			WithDetails(map[string]any{"apps_root": appsRoot})
	case 1:
		return roots[0], nil
	default:
		return "", apperrors.New(apperrors.E7001, "multiple managed FFmpeg installations found and no active current pointer; pass --root").
			WithDetails(map[string]any{"roots": roots})
	}
}

// OneKeyUninstall resolves the installation to remove, validates uninstall bounds
// fail-closed, unsets managed env entries (unless NoEnv), and quarantines the installation.
func OneKeyUninstall(ctx context.Context, req OneKeyUninstallRequest) (OneKeyUninstallResult, error) {
	if !req.NoEnv && req.System {
		if err := platform.AuthorizeSystemScope(req.AuthorizeSystem, req.Apply); err != nil {
			return OneKeyUninstallResult{}, err
		}
	}
	if strings.TrimSpace(req.Root) != "" && strings.TrimSpace(req.InstallationID) != "" {
		return OneKeyUninstallResult{}, apperrors.New(apperrors.E7001, "use at most one of --root or --installation-id")
	}
	var root string
	var err error
	if id := strings.TrimSpace(req.InstallationID); id != "" {
		root, err = ResolveUninstallRoot(UninstallRequest{DataRoot: req.DataRoot, InstallationID: id})
	} else {
		root, err = ResolveOneKeyUninstallRoot(req.DataRoot, req.Root)
	}
	if err != nil {
		return OneKeyUninstallResult{}, err
	}
	dryData, err := Uninstall(UninstallRequest{
		DataRoot: req.DataRoot,
		Root:     root,
		Apply:    false,
		Purge:    req.Purge,
	})
	if err != nil {
		return OneKeyUninstallResult{}, err
	}
	skipEnv := req.NoEnv
	skipReason := ""
	if req.NoEnv {
		skipReason = "--no-env"
	} else {
		// Preserve active PATH/variables/shims when removing a non-current managed
		// installation while another valid active `current` installation remains.
		if _, currentTarget := install.InspectCurrent(req.DataRoot); currentTarget != "" && !samePath(currentTarget, root) {
			if _, statErr := os.Stat(filepath.Join(currentTarget, "install.json")); statErr == nil {
				skipEnv = true
				skipReason = "preserved for active current installation"
			}
		}
	}
	res := OneKeyUninstallResult{Uninstall: dryData, EnvSkipped: skipEnv, EnvSkippedReason: skipReason}
	if !skipEnv {
		envRes, err := WriteEnv(ctx, EnvWriteRequest{
			DataRoot:        req.DataRoot,
			SelfExecutable:  req.SelfExecutable,
			Add:             false,
			Apply:           req.Apply,
			NoPath:          req.NoPath,
			NoVariables:     req.NoVariables,
			NoShellRC:       req.NoShellRC,
			LAECompat:       req.LAECompat,
			System:          req.System,
			AuthorizeSystem: req.AuthorizeSystem,
			Store:           req.EnvStore,
		})
		if err != nil {
			return OneKeyUninstallResult{}, err
		}
		res.Env = envRes
	}
	if !req.Apply {
		return res, nil
	}
	uninstalled, err := Uninstall(UninstallRequest{
		DataRoot: req.DataRoot,
		Root:     root,
		Apply:    true,
		Purge:    req.Purge,
	})
	if err != nil {
		if !skipEnv && res.Env.Applied && res.Env.JournalID != "" {
			if _, rbErr := RollbackEnvWithStore(context.Background(), req.DataRoot, res.Env.JournalID, true, req.EnvStore); rbErr != nil {
				typed := apperrors.From(err)
				details := map[string]any{
					"env_journal_id": res.Env.JournalID,
					"rollback_error": rbErr.Error(),
				}
				return OneKeyUninstallResult{}, apperrors.New(typed.Code, typed.Message).WithDetails(details).WithCause(typed.Cause)
			}
		}
		return OneKeyUninstallResult{}, err
	}
	res.Uninstall = uninstalled
	return res, nil
}
