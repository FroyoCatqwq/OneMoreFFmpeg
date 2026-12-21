package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/download"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func upgradeCommand() *urfave.Command {
	flags := providerFlags()
	flags = append(flags,
		&urfave.BoolFlag{Name: "save-old", Usage: "keep the previous FFmpeg installation directory instead of deleting it"},
		&urfave.BoolFlag{Name: "dry-run", Usage: "preview upgrade without downloading, installing, or deleting the previous version"},
		&urfave.BoolFlag{Name: "check", Usage: "only check whether a newer FFmpeg release is available (no changes)"},
		&urfave.BoolFlag{Name: "force", Usage: "reinstall even if the latest release matches the current asset sha256"},
		&urfave.StringFlag{Name: "root", Usage: "explicit managed installation root to upgrade from (defaults to current or sole install)"},
		&urfave.StringFlag{Name: "installation-id", Usage: "installation_id (from detect or install) to upgrade from"},
		&urfave.StringFlag{Name: "release", Usage: "offline release JSON (skips online resolve)"},
		&urfave.StringFlag{Name: "artifact", Usage: "downloaded archive path (absolute)"},
		&urfave.Int64Flag{Name: "min-speed", Usage: "minimum sustained speed in KiB/s before switching mirror (default 512; 0 disables)"},
		&urfave.BoolFlag{Name: "speed-test", Usage: "probe live GitHub mirrors and direct connection by real download throughput before downloading"},
		&urfave.BoolFlag{Name: "emit-trio-lock", Usage: "write ffmpeg-trio.lock inside the new install directory"},
		&urfave.BoolFlag{Name: "no-env", Usage: "skip PATH, variable, shim and shell rc refresh"},
		&urfave.BoolFlag{Name: "no-path", Usage: "do not modify PATH during environment refresh"},
		&urfave.BoolFlag{Name: "no-variables", Usage: "do not update ONE_MORE_FFMPEG_* variables"},
		&urfave.BoolFlag{Name: "no-shell-rc", Usage: "do not update shell profile on Unix"},
		&urfave.BoolFlag{Name: "system", Usage: "write system environment scope (requires elevation)"},
		&urfave.BoolFlag{Name: "authorize-system", Usage: "permit system-scope dry-run preview when not elevated"},
		&urfave.BoolFlag{Name: "overwrite-system-ffmpeg", Usage: "replace system-level ffmpeg/ffprobe/ffplay binaries after backup (requires --system --authorize-system and Administrator/root)"},
	)
	return &urfave.Command{
		Name:          "upgrade",
		Usage:         "upgrade managed FFmpeg to the latest release (deletes old version unless --save-old)",
		ShellComplete: completeManagedInstallationID,
		Flags:         flags,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			if err := rejectOfflineResolveFlags(cmd); err != nil {
				return err
			}
			if err := app.ValidateHostInstallTarget(cmd.String("target")); err != nil {
				return err
			}
			if err := app.ValidateHostProvider(cmd.String("provider")); err != nil {
				return err
			}
			systemScope := cmd.Bool("system")
			dataRoot, err := paths.DataRootForScope(systemScope)
			if err != nil {
				return err
			}
			rootFlag := strings.TrimSpace(cmd.String("root"))
			idFlag := strings.TrimSpace(cmd.String("installation-id"))
			if rootFlag != "" && idFlag != "" {
				return apperrors.New(apperrors.E7001, "use at most one of --root or --installation-id")
			}

			// Locate the current managed installation first so omitted provider
			// flags inherit its provider, variant, linkage, and target.
			prev, err := app.ResolveUpgradeCurrent(dataRoot, rootFlag, idFlag)
			if err != nil {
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
				req := upgradeProviderRequest(ctx, cmd, prev)
				if err := app.ValidateHostInstallTarget(req.Target); err != nil {
					return err
				}
				if err := app.ValidateHostProvider(req.Provider); err != nil {
					return err
				}
				release, err = resolveReleaseForRequest(ctx, cmd, req)
			}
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
			var notice func(string)
			if !v2FormatEnabled(cmd) && !quietEnabled(cmd) {
				stderr := stderrFrom(ctx)
				notice = func(msg string) {
					_, _ = fmt.Fprintln(stderr, msg)
				}
			}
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
			apply := !cmd.Bool("dry-run") && !cmd.Bool("check")
			res, err := app.Upgrade(ctx, app.UpgradeRequest{
				DataRoot:              dataRoot,
				Root:                  prev.RootDir,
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
				SaveOld:               cmd.Bool("save-old"),
				EmitLock:              cmd.Bool("emit-trio-lock"),
				AllowNonfree:          cmd.Bool("allow-nonfree"),
				SelfExecutable:        resolveSelfExecutable(),
				NoEnv:                 cmd.Bool("no-env"),
				NoPath:                cmd.Bool("no-path"),
				NoVariables:           cmd.Bool("no-variables"),
				NoShellRC:             cmd.Bool("no-shell-rc"),
				System:                cmd.Bool("system"),
				AuthorizeSystem:       cmd.Bool("authorize-system"),
				OverwriteSystemFFmpeg: cmd.Bool("overwrite-system-ffmpeg"),
				Warn:                  warnToStderr(ctx),
				Progress:              progress,
				Stage:                 stage,
				Notice:                notice,
				Runner:                newInstallRunner(),
			})
			if err != nil {
				return err
			}
			return writeResult(cmd, "upgrade", res.Upgrade, formatUpgradeHuman(res))
		},
	}
}

func upgradeProviderRequest(ctx context.Context, cmd *urfave.Command, prev app.ManagedInstallation) provider.Request {
	target := prev.EffectiveTarget()
	if cmd.IsSet("target") {
		target = strings.TrimSpace(cmd.String("target"))
	}

	prov := strings.ToLower(strings.TrimSpace(prev.Provider))
	if cmd.IsSet("provider") {
		prov = strings.ToLower(strings.TrimSpace(cmd.String("provider")))
	} else if prov == "" || prov == "custom" {
		defProv := defaultProviderID(target)
		if prov == "custom" {
			warnToStderr(ctx)(fmt.Sprintf("current installation was installed from an offline release; resolving latest from %s provider (pass --provider or --release to override)", defProv))
		}
		prov = defProv
	}

	variant := prev.EffectiveVariant()
	if cmd.IsSet("variant") {
		variant = strings.TrimSpace(cmd.String("variant"))
	}

	linkage := prev.EffectiveLinkage()
	if cmd.IsSet("linkage") {
		linkage = strings.TrimSpace(cmd.String("linkage"))
	}

	channel := prev.EffectiveChannel()
	if cmd.IsSet("track") {
		channel = strings.TrimSpace(cmd.String("track"))
	} else if cmd.IsSet("release-line") {
		// Let the provider infer daily vs stable from the explicit --release-line.
		channel = ""
	}

	return provider.Request{
		Provider:     prov,
		Channel:      channel,
		Target:       target,
		Variant:      variant,
		Linkage:      linkage,
		AllowNonfree: cmd.Bool("allow-nonfree"),
		ReleaseLine:  cmd.String("release-line"),
	}
}

func formatUpgradeHuman(res app.UpgradeResult) string {
	u := res.Upgrade
	var b strings.Builder
	if u.UpToDate && !u.Applied {
		fmt.Fprintf(&b, "already up to date (%s/%s)\n", u.Provider, u.NewReleaseTag)
		if u.NewInstallationID != "" {
			fmt.Fprintf(&b, "installation: %s\n", u.NewInstallationID)
		}
		fmt.Fprintf(&b, "root: %s\n", u.NewRootDir)
		return b.String()
	}
	if u.DryRun {
		b.WriteString("dry-run (omit --dry-run/--check to upgrade)\n")
		fmt.Fprintf(&b, "current: %s (%s)\n", emptyAs(u.PreviousInstallationID, "-"), u.PreviousRootDir)
		fmt.Fprintf(&b, "target:  %s/%s -> %s\n", u.Provider, u.NewReleaseTag, u.NewRootDir)
		if u.TrackSwitched {
			fmt.Fprintf(&b, "track:   %s -> %s (opposing track will be removed after switch)\n", u.PreviousChannel, u.NewChannel)
		}
		if u.NewAssetName != "" {
			fmt.Fprintf(&b, "asset:   %s (sha256=%s)\n", u.NewAssetName, shortDigest(u.NewAssetSHA256))
		}
		if u.SaveOld {
			b.WriteString("old version: will be kept (--save-old)\n")
		} else if u.TrackSwitched {
			b.WriteString("old version: will be deleted after switch (--save-old is not allowed across tracks)\n")
		} else {
			b.WriteString("old version: will be deleted after switch (pass --save-old to keep)\n")
		}
		return b.String()
	}
	fmt.Fprintf(&b, "upgraded %s/%s\n", u.Provider, u.NewReleaseTag)
	if u.TrackSwitched {
		fmt.Fprintf(&b, "track:    %s -> %s\n", u.PreviousChannel, u.NewChannel)
	}
	oldStatus := "kept (--save-old)"
	if u.OldRemoved {
		oldStatus = "deleted"
	} else if !u.SaveOld {
		oldStatus = "retained (same directory)"
	}
	fmt.Fprintf(&b, "previous: %s (%s) [%s]\n", emptyAs(u.PreviousInstallationID, "-"), u.PreviousRootDir, oldStatus)
	fmt.Fprintf(&b, "current:  %s (%s)\n", emptyAs(u.NewInstallationID, "-"), u.NewRootDir)
	fmt.Fprintf(&b, "pointer:  %s\n", u.CurrentPointer)
	for _, removed := range u.RemovedOpposingTracks {
		if removed != u.PreviousRootDir {
			fmt.Fprintf(&b, "removed opposing track: %s\n", removed)
		}
	}
	if res.EnvSkipped {
		b.WriteString("env: skipped (--no-env)\n")
	} else {
		fmt.Fprintf(&b, "env: applied=%v journal=%s\n", res.Env.Applied, emptyAs(res.Env.JournalID, "-"))
		for _, op := range res.Env.Operations {
			b.WriteString("- " + op + "\n")
		}
	}
	return b.String()
}

func shortDigest(sha string) string {
	if len(sha) > 16 {
		return sha[:16]
	}
	return sha
}
