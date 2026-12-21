package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/download"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func oneKeyInstallCommand() *urfave.Command {
	flags := providerFlags()
	flags = append(flags,
		&urfave.StringFlag{Name: "release", Usage: "offline release JSON (skips resolve)"},
		&urfave.StringFlag{Name: "artifact", Usage: "downloaded archive path (absolute)"},
		&urfave.Int64Flag{Name: "min-speed", Usage: "minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables)"},
		&urfave.BoolFlag{Name: "speed-test", Usage: "probe live GitHub mirrors and direct connection by real download throughput before downloading"},
		&urfave.BoolFlag{Name: "force", Usage: "replace an existing install directory"},
		&urfave.BoolFlag{Name: "emit-trio-lock", Usage: "write ffmpeg-trio.lock inside the install directory"},
		&urfave.BoolFlag{Name: "dry-run", Usage: "preview changes without downloading, installing, or modifying environment"},
		&urfave.BoolFlag{Name: "no-env", Usage: "skip PATH, variable, shim and shell rc updates"},
		&urfave.BoolFlag{Name: "no-path", Usage: "do not modify PATH during environment setup"},
		&urfave.BoolFlag{Name: "no-variables", Usage: "do not set ONE_MORE_FFMPEG_* variables"},
		&urfave.BoolFlag{Name: "no-shell-rc", Usage: "do not update shell profile on Unix"},
		&urfave.BoolFlag{Name: "system", Usage: "write system environment scope (requires elevation)"},
		&urfave.BoolFlag{Name: "authorize-system", Usage: "permit system-scope dry-run preview when not elevated"},
		&urfave.BoolFlag{Name: "overwrite-system-ffmpeg", Usage: "replace system-level ffmpeg/ffprobe/ffplay binaries after backup (requires --system --authorize-system and Administrator/root)"},
	)
	return &urfave.Command{
		Name:    "one-key-install-ffmpeg",
		Aliases: []string{"one-install", "one-key-install"},
		Usage:   "resolve, download, install FFmpeg and configure environment in one command",
		Flags:   flags,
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
			netCfg, err := networkConfigFor(ctx, cmd)
			if err != nil {
				return err
			}
			var release model.Release
			if path := strings.TrimSpace(cmd.String("release")); path != "" {
				release, err = loadReleaseFile(path)
			} else {
				release, err = resolveRelease(ctx, cmd)
			}
			if err != nil {
				return err
			}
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
			apply := !cmd.Bool("dry-run")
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
					Apply:                 apply,
					Force:                 cmd.Bool("force"),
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
				NoEnv:           cmd.Bool("no-env"),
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
				human.WriteString("dry-run (omit --dry-run to apply)\n")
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
			} else if res.EnvSkipped {
				human.WriteString("env: skipped (--no-env)\n")
			} else {
				fmt.Fprintf(&human, "env: applied=%v journal=%s\n", res.Env.Applied, emptyAs(res.Env.JournalID, "-"))
				for _, op := range res.Env.Operations {
					human.WriteString("- " + op + "\n")
				}
				for _, warning := range res.Env.Warnings {
					fmt.Fprintf(&human, "warning: %s: %s\n", warning.Code, warning.Message)
				}
				if res.Env.Applied {
					human.WriteString("open a new shell to use ffmpeg and one-more-ffmpeg\n")
					human.WriteString("tip: run \"one-more-ffmpeg completion install\" to enable dynamic shell completion\n")
				}
			}
			return writeResult(cmd, "one-key-install-ffmpeg", res.Install, human.String())
		},
	}
}

func oneKeyUninstallCommand() *urfave.Command {
	return &urfave.Command{
		Name:          "one-key-uninstall-ffmpeg",
		Aliases:       []string{"one-uninstall", "one-key-uninstall"},
		Usage:         "unset environment and uninstall the active managed FFmpeg in one command",
		ShellComplete: completeManagedInstallationID,
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "root", Usage: "explicit installation root under <data-root>/apps (defaults to current or sole install)"},
			&urfave.StringFlag{Name: "installation-id", Usage: "installation_id reported by detect or install"},
			&urfave.BoolFlag{Name: "purge", Usage: "permanently delete the installation instead of moving it to quarantine (cannot be rolled back)"},
			&urfave.BoolFlag{Name: "dry-run", Usage: "preview environment cleanup and uninstall without modifying files"},
			&urfave.BoolFlag{Name: "no-env", Usage: "skip removing PATH, variables, shims and shell rc entries"},
			&urfave.BoolFlag{Name: "no-path", Usage: "do not modify PATH during cleanup"},
			&urfave.BoolFlag{Name: "no-variables", Usage: "do not unset ONE_MORE_FFMPEG_* variables"},
			&urfave.BoolFlag{Name: "no-shell-rc", Usage: "do not update shell profile on Unix"},
			&urfave.BoolFlag{Name: "system", Usage: "remove system environment scope (requires elevation)"},
			&urfave.BoolFlag{Name: "authorize-system", Usage: "permit system-scope dry-run preview when not elevated"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			dataRoot, err := paths.DataRootForScope(cmd.Bool("system"))
			if err != nil {
				return err
			}
			purgeFlag := cmd.Bool("purge")
			res, err := app.OneKeyUninstall(ctx, app.OneKeyUninstallRequest{
				DataRoot:        dataRoot,
				Root:            strings.TrimSpace(cmd.String("root")),
				InstallationID:  strings.TrimSpace(cmd.String("installation-id")),
				SelfExecutable:  resolveSelfExecutable(),
				Apply:           !cmd.Bool("dry-run"),
				Purge:           purgeFlag,
				NoEnv:           cmd.Bool("no-env"),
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
			if res.Uninstall.DryRun {
				human.WriteString("dry-run (omit --dry-run to apply)\n")
				if res.Uninstall.InstallationID != "" {
					fmt.Fprintf(&human, "installation: %s\n", res.Uninstall.InstallationID)
				}
				fmt.Fprintf(&human, "root: %s\n", res.Uninstall.RootDir)
				if purgeFlag {
					human.WriteString("mode: purge (permanent delete; cannot be rolled back)\n")
				}
			} else if res.Uninstall.Purged {
				fmt.Fprintf(&human, "purged %s (permanent delete; journal=%s)\n",
					res.Uninstall.RootDir, res.Uninstall.JournalID)
			} else {
				fmt.Fprintf(&human, "quarantined %s (rollback: journal rollback --journal %s --apply)\n",
					res.Uninstall.RootDir, res.Uninstall.JournalID)
			}
			if res.EnvSkipped {
				fmt.Fprintf(&human, "env: skipped (%s)\n", emptyAs(res.EnvSkippedReason, "--no-env"))
			} else {
				fmt.Fprintf(&human, "env: applied=%v journal=%s\n", res.Env.Applied, emptyAs(res.Env.JournalID, "-"))
				for _, op := range res.Env.Operations {
					human.WriteString("- " + op + "\n")
				}
			}
			return writeResult(cmd, "one-key-uninstall-ffmpeg", res.Uninstall, human.String())
		},
	}
}
