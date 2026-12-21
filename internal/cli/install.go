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
		&urfave.Int64Flag{Name: "min-speed", Usage: "minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables)"},
		&urfave.BoolFlag{Name: "speed-test", Usage: "probe live GitHub mirrors and direct connection by real download throughput before downloading"},
		&urfave.BoolFlag{Name: "apply", Usage: "actually install and configure PATH/env (default is dry-run)"},
		&urfave.BoolFlag{Name: "force", Usage: "replace an existing install directory"},
		&urfave.BoolFlag{Name: "no-current", Usage: "do not update the current pointer (also skips env updates)"},
		&urfave.BoolFlag{Name: "emit-trio-lock", Usage: "write ffmpeg-trio.lock inside the install directory"},
		&urfave.BoolFlag{Name: "no-env", Usage: "skip PATH, variable, shim and shell rc updates"},
		&urfave.BoolFlag{Name: "no-path", Usage: "do not modify PATH during environment setup"},
		&urfave.BoolFlag{Name: "no-variables", Usage: "do not set ONE_MORE_FFMPEG_* variables"},
		&urfave.BoolFlag{Name: "no-shell-rc", Usage: "do not update shell profiles on POSIX"},
		&urfave.BoolFlag{Name: "system", Usage: "write system-level environment scope (requires Administrator/root)"},
		&urfave.BoolFlag{Name: "authorize-system", Usage: "permit system-scope dry-run preview when not elevated"},
		&urfave.BoolFlag{Name: "overwrite-system-ffmpeg", Usage: "replace system-level ffmpeg/ffprobe/ffplay binaries after backup (requires --system --authorize-system and Administrator/root)"},
	)
	return &urfave.Command{
		Name:  "install",
		Usage: "extract a downloaded archive and configure PATH for ffmpeg & one-more-ffmpeg (dry-run by default)",
		Flags: flags,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			if err := rejectOfflineResolveFlags(cmd); err != nil {
				return err
			}
			if err := preflightInstallFlags(cmd); err != nil {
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
	systemScope := cmd.Bool("system")
	dataRoot, err := paths.DataRootForScope(systemScope)
	if err != nil {
		return err
	}
	var downloadDir string
	if strings.TrimSpace(cmd.String("artifact")) == "" {
		downloadDir, err = paths.DownloadsDirForScope(systemScope)
		if err != nil {
			return err
		}
	}
	netCfg, err := networkConfigFor(ctx, cmd)
	if err != nil {
		return err
	}
	timeout := netCfg.Timeout
	var progress download.ProgressFactory
	var stage func(string)
	if shouldEmitStderrProgress(cmd) {
		stderr := stderrFrom(ctx)
		progress = func(label string, total int64) download.Progress {
			return output.NewProgress(stderr, label, total)
		}
		stage = func(msg string) {
			_, _ = fmt.Fprintln(stderr, msg)
		}
	}
	minSpeedBps, err := resolveMinSpeedBytesPerSec(cmd, defaultDownloadMinSpeedBps)
	if err != nil {
		return err
	}
	noCurrent := cmd.Bool("no-current")
	skipEnv := cmd.Bool("no-env") || noCurrent

	res, err := app.OneKeyInstall(ctx, app.OneKeyInstallRequest{
		Install: app.InstallRequest{
			DataRoot:              dataRoot,
			Release:               release,
			ArtifactPath:          strings.TrimSpace(cmd.String("artifact")),
			DownloadDir:           downloadDir,
			MaxBytes:              defaultDownloadMaxBytes,
			MaxRedirects:          defaultDownloadMaxRedirects,
			MinSpeedBytesPerSec:   minSpeedBps,
			Timeout:               timeout,
			Proxy:                 netCfg.Proxy,
			GitHubMirror:          netCfg.GitHubMirror,
			SpeedTest:             cmd.Bool("speed-test"),
			CAPath:                netCfg.CAPath,
			DisableHTTP3:          !netCfg.HTTP3Enabled(),
			Apply:                 cmd.Bool("apply"),
			Force:                 cmd.Bool("force"),
			NoCurrent:             noCurrent,
			EmitLock:              cmd.Bool("emit-trio-lock"),
			AllowNonfree:          cmd.Bool("allow-nonfree"),
			System:                cmd.Bool("system"),
			AuthorizeSystem:       cmd.Bool("authorize-system"),
			OverwriteSystemFFmpeg: cmd.Bool("overwrite-system-ffmpeg"),
			Warn:                  warnToStderr(ctx),
			Progress:              progress,
			Stage:                 stage,
			Runner:                newInstallRunner(),
		},
		SelfExecutable:  resolveSelfExecutable(),
		NoEnv:           skipEnv,
		NoPath:          cmd.Bool("no-path"),
		NoVariables:     cmd.Bool("no-variables"),
		NoShellRC:       cmd.Bool("no-shell-rc"),
		System:          cmd.Bool("system"),
		AuthorizeSystem: cmd.Bool("authorize-system"),
	})
	if err != nil {
		return err
	}
	var human strings.Builder
	if res.Install.DryRun {
		human.WriteString("dry-run (use --apply to install)\n")
	}
	if res.Install.AlreadyInstalled {
		fmt.Fprintf(&human, "already installed: FFmpeg %s/%s is already up to date (use --force to reinstall)\n",
			res.Install.Provider, res.Install.ReleaseTag)
	}
	fmt.Fprintf(&human, "root: %s\ncurrent: %s\ninstallation: %s\n",
		res.Install.RootDir, res.Install.CurrentPointer, res.Install.InstallationID)
	if res.Install.Channel != "" {
		fmt.Fprintf(&human, "track: %s\n", res.Install.Channel)
	}
	for _, removed := range res.Install.RemovedOpposingTracks {
		fmt.Fprintf(&human, "removed opposing track: %s\n", removed)
	}
	if res.EnvAlreadyConfigured {
		human.WriteString("env: already configured\n")
	} else if !res.EnvSkipped {
		fmt.Fprintf(&human, "env: applied=%v journal=%s\n", res.Env.Applied, emptyAs(res.Env.JournalID, "-"))
		for _, op := range res.Env.Operations {
			human.WriteString("- " + op + "\n")
		}
		if res.Env.Applied {
			human.WriteString("open a new shell to use ffmpeg and one-more-ffmpeg\n")
		}
	}
	return writeResult(cmd, "install", res.Install, human.String())
}

func newInstallRunner() ffexec.Runner {
	return ffexec.Runner{Timeout: 15 * time.Second}
}

// preflightInstallFlags fails fast before any network call when install or
// one-install is invoked with a foreign target, an incompatible built-in
// provider, or a release track opposing an already-installed managed build.
func preflightInstallFlags(cmd *urfave.Command) error {
	if err := app.ValidateHostInstallTarget(cmd.String("target")); err != nil {
		return err
	}
	if err := app.ValidateHostProvider(cmd.String("provider")); err != nil {
		return err
	}
	if strings.TrimSpace(cmd.String("release")) != "" {
		return nil
	}
	if err := app.ValidateTrackFlag(cmd.String("track")); err != nil {
		return err
	}
	dataRoot, err := paths.DataRootForScope(cmd.Bool("system"))
	if err != nil {
		return err
	}
	return app.CheckTrackConflict(dataRoot, app.InferRequestedTrack(cmd.String("track"), cmd.String("release-line")), "")
}
