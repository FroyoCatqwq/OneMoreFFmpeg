package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/download"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func installCommand() *urfave.Command {
	flags := providerFlags()
	flags = append(flags,
		&urfave.StringFlag{Name: "release", Usage: "offline release JSON (skips resolve)"},
		&urfave.StringFlag{Name: "artifact", Usage: "downloaded archive path (absolute)"},
		&urfave.BoolFlag{Name: "apply", Usage: "actually install (default is dry-run)"},
		&urfave.BoolFlag{Name: "force", Usage: "replace an existing install directory"},
		&urfave.BoolFlag{Name: "no-current", Usage: "do not update the current pointer"},
		&urfave.BoolFlag{Name: "emit-trio-lock", Usage: "write ffmpeg-trio.lock inside the install directory"},
	)
	return &urfave.Command{
		Name:  "install",
		Usage: "extract a downloaded archive into a versioned directory (dry-run by default)",
		Flags: flags,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			if err := rejectOfflineResolveFlags(cmd); err != nil {
				return err
			}
			var release model.Release
			var err error
			if path := strings.TrimSpace(cmd.String("release")); path != "" {
				release, err = loadReleaseFile(path)
			} else {
				release, err = resolveRelease(ctx, cmd)
			}
			if err != nil {
				return err
			}
			return installRelease(ctx, cmd, release)
		},
	}
}

func installRelease(ctx context.Context, cmd *urfave.Command, release model.Release) error {
	dataRoot, err := paths.DataRoot()
	if err != nil {
		return err
	}
	cfg := configFrom(ctx)
	downloadDir := strings.TrimSpace(cfg.Download.Dir)
	if downloadDir == "" && strings.TrimSpace(cmd.String("artifact")) == "" {
		downloadDir, err = paths.DownloadsDir()
		if err != nil {
			return err
		}
	}
	timeout, _ := time.ParseDuration(cfg.Network.Timeout)
	var progress download.ProgressFactory
	if !jsonEnabled(cmd) {
		stderr := stderrFrom(ctx)
		progress = func(label string, total int64) download.Progress {
			return output.NewProgress(stderr, label, total)
		}
	}
	result, err := app.InstallRelease(ctx, app.InstallRequest{
		DataRoot:     dataRoot,
		Release:      release,
		ArtifactPath: strings.TrimSpace(cmd.String("artifact")),
		DownloadDir:  downloadDir,
		MaxBytes:     cfg.Download.MaxBytes,
		MaxRedirects: cfg.Download.MaxRedirects,
		Timeout:      timeout,
		Apply:        cmd.Bool("apply"),
		Force:        cmd.Bool("force"),
		NoCurrent:    cmd.Bool("no-current"),
		EmitLock:     cmd.Bool("emit-trio-lock"),
		AllowNonfree: cmd.Bool("allow-nonfree"),
		Warn:         warnToStderr(ctx),
		Progress:     progress,
		Runner:       newInstallRunner(),
	})
	if err != nil {
		return err
	}
	human := fmt.Sprintf("root: %s\ncurrent: %s\ninstallation: %s\n",
		result.RootDir, result.CurrentPointer, result.InstallationID)
	if result.DryRun {
		human = "dry-run (use --apply to install)\n" + human
	}
	return writeResult(cmd, "install", result, human)
}

func newInstallRunner() ffexec.Runner {
	return ffexec.Runner{Timeout: 15 * time.Second}
}
