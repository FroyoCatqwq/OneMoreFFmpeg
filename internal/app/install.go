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
	DataRoot            string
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
	NoCurrent           bool
	EmitLock            bool
	AllowNonfree        bool
	Warn                func(string)
	Progress            download.ProgressFactory
	InstallProgress     install.ProgressFactory
	Stage               func(string)
	Runner              ffexec.Runner
}

// InstallRelease coordinates consent checks, archive resolution/download,
// the single DataRoot transaction lock (when Apply is true), and installation.
func InstallRelease(ctx context.Context, req InstallRequest) (model.InstallData, error) {
	if req.Release.LicenseHint == "nonfree" || provider.IsNonfreeVariant(req.Release.Variant) {
		if !req.AllowNonfree {
			return model.InstallData{}, apperrors.New(apperrors.E7001, "nonfree binaries require --allow-nonfree").WithDetails(map[string]any{
				"provider": req.Release.Provider,
				"asset":    req.Release.AssetName,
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
			return existing, nil
		}
		if req.Apply && req.Warn != nil {
			if unmanaged := findUnmanagedPathFFmpeg(req.DataRoot); unmanaged != "" {
				req.Warn(fmt.Sprintf("unmanaged ffmpeg already exists on PATH at %s; installing OneMoreFFmpeg-managed latest build alongside it", unmanaged))
			}
		}
	}
	archivePath, err := resolveInstallArchive(ctx, req)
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
	return install.Run(ctx, install.Options{
		DataRoot:    req.DataRoot,
		Release:     req.Release,
		ArchivePath: archivePath,
		Apply:       req.Apply,
		Force:       req.Force,
		NoCurrent:   req.NoCurrent,
		EmitLock:    req.EmitLock,
		Runner:      req.Runner,
		Progress:    instProgress,
		Stage:       req.Stage,
	})
}

func resolveInstallArchive(ctx context.Context, req InstallRequest) (string, error) {
	if explicit := strings.TrimSpace(req.ArtifactPath); explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", apperrors.New(apperrors.E7001, "--artifact must be an absolute path")
		}
		if err := verifyArchive(ctx, explicit, req.Release.AssetSHA256); err != nil {
			return "", err
		}
		return explicit, nil
	}
	sha := strings.ToLower(strings.TrimSpace(req.Release.AssetSHA256))
	if len(sha) < 16 {
		return "", apperrors.New(apperrors.E3002, "release asset sha256 is too short").WithDetails(map[string]any{
			"asset": req.Release.AssetName, "sha256": req.Release.AssetSHA256,
		})
	}
	expected := filepath.Join(req.DownloadDir, sha[:16], req.Release.AssetName)
	if !req.Apply {
		return expected, nil
	}
	instance, err := download.New(download.Options{
		Dir:                 req.DownloadDir,
		MaxBytes:            req.MaxBytes,
		MaxRedirects:        req.MaxRedirects,
		MinSpeedBytesPerSec: req.MinSpeedBytesPerSec,
		Timeout:             req.Timeout,
		Proxy:               req.Proxy,
		GitHubMirror:        req.GitHubMirror,
		CAPath:              req.CAPath,
		DisableHTTP3:        req.DisableHTTP3,
		Warn:                req.Warn,
		Progress:            req.Progress,
	})
	if err != nil {
		return "", err
	}
	artifact, err := instance.Fetch(ctx, req.Release)
	if err != nil {
		return "", err
	}
	return artifact.LocalPath, nil
}

func verifyArchive(ctx context.Context, path, expected string) error {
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
