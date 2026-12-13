package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func uninstallCommand() *urfave.Command {
	return &urfave.Command{
		Name:          "uninstall",
		Usage:         "remove one managed installation (defaults to current or sole install; dry-run by default)",
		ShellComplete: completeManagedInstallationID,
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "root", Usage: "installation root under <data-root>/apps"},
			&urfave.StringFlag{Name: "release", Usage: "release JSON used to locate the install directory"},
			&urfave.StringFlag{Name: "provider", Usage: "provider id (with --release-tag)"},
			&urfave.StringFlag{Name: "release-tag", Usage: "release tag (with --provider)"},
			&urfave.StringFlag{Name: "installation-id", Usage: "installation_id reported by detect or install"},
			&urfave.BoolFlag{Name: "current", Usage: "uninstall the active current installation"},
			&urfave.BoolFlag{Name: "unset-env", Usage: "also unset managed PATH, variables and shims (skipped when another current install remains)"},
			&urfave.BoolFlag{Name: "purge", Usage: "permanently delete the installation instead of moving it to quarantine (cannot be rolled back)"},
			&urfave.BoolFlag{Name: "apply", Usage: "actually delete (default is dry-run)"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			dataRoot, err := paths.DataRoot()
			if err != nil {
				return err
			}
			rootFlag := strings.TrimSpace(cmd.String("root"))
			releaseFlag := strings.TrimSpace(cmd.String("release"))
			providerFlag := strings.TrimSpace(cmd.String("provider"))
			tagFlag := strings.TrimSpace(cmd.String("release-tag"))
			idFlag := strings.TrimSpace(cmd.String("installation-id"))
			currentFlag := cmd.Bool("current")
			purgeFlag := cmd.Bool("purge")

			locators := 0
			if rootFlag != "" {
				locators++
			}
			if releaseFlag != "" {
				locators++
			}
			if providerFlag != "" || tagFlag != "" {
				locators++
			}
			if idFlag != "" {
				locators++
			}
			if currentFlag {
				locators++
			}
			if locators > 1 {
				return apperrors.New(apperrors.E7001,
					"use at most one of --root, --release, --installation-id, --current, or --provider with --release-tag")
			}

			var release *model.Release
			if releaseFlag != "" {
				loaded, err := loadReleaseFile(releaseFlag)
				if err != nil {
					return err
				}
				release = &loaded
			}

			req := app.UninstallRequest{
				DataRoot:       dataRoot,
				Root:           rootFlag,
				Release:        release,
				Provider:       providerFlag,
				ReleaseTag:     tagFlag,
				InstallationID: idFlag,
				Current:        currentFlag,
				Apply:          cmd.Bool("apply"),
				Purge:          purgeFlag,
			}

			var data model.UninstallData
			var envCleared bool
			var envSkipReason string
			if cmd.Bool("unset-env") {
				resolvedRoot, err := app.ResolveUninstallRoot(req)
				if err != nil {
					return err
				}
				res, err := app.OneKeyUninstall(ctx, app.OneKeyUninstallRequest{
					DataRoot:       dataRoot,
					Root:           resolvedRoot,
					SelfExecutable: resolveSelfExecutable(),
					Apply:          req.Apply,
					Purge:          purgeFlag,
				})
				if err != nil {
					return err
				}
				data = res.Uninstall
				envCleared = res.Env.Applied
				if res.EnvSkipped {
					envSkipReason = res.EnvSkippedReason
				}
			} else {
				var err error
				data, err = app.Uninstall(req)
				if err != nil {
					return err
				}
			}
			if data.DryRun {
				var human strings.Builder
				human.WriteString("dry-run (use --apply to delete)\n")
				if data.InstallationID != "" {
					fmt.Fprintf(&human, "installation: %s\n", data.InstallationID)
				}
				fmt.Fprintf(&human, "root: %s\n", data.RootDir)
				if purgeFlag {
					human.WriteString("mode: purge (permanent delete; cannot be rolled back)\n")
				} else {
					human.WriteString("mode: quarantine (reversible via journal rollback)\n")
				}
				if cmd.Bool("unset-env") {
					if envSkipReason != "" {
						fmt.Fprintf(&human, "env: skipped (%s)\n", envSkipReason)
					} else {
						human.WriteString("env: will also unset managed entries (--unset-env)\n")
					}
				} else {
					human.WriteString("tip: pass --unset-env (or run `one-key-uninstall-ffmpeg`) to also clean PATH/env\n")
				}
				return writeResult(cmd, "uninstall", data, human.String())
			}
			var human strings.Builder
			if data.Purged {
				fmt.Fprintf(&human, "purged %s (permanent delete; journal=%s)\n", data.RootDir, data.JournalID)
			} else {
				fmt.Fprintf(&human, "quarantined %s (rollback: journal rollback --journal %s --apply)\n", data.RootDir, data.JournalID)
			}
			if data.InstallationID != "" {
				fmt.Fprintf(&human, "installation: %s\n", data.InstallationID)
			}
			if envCleared {
				human.WriteString("env: unset managed PATH/variables/shims\n")
			} else if envSkipReason != "" {
				fmt.Fprintf(&human, "env: skipped (%s)\n", envSkipReason)
			}
			return writeResult(cmd, "uninstall", data, human.String())
		},
	}
}

func completeManagedInstallationID(ctx context.Context, cmd *urfave.Command) {
	prev, last := completionLastArgs(cmd)
	if prev == "--installation-id" {
		dataRoot, err := paths.DataRoot()
		if err != nil {
			return
		}
		managed, err := app.ListManagedInstallations(dataRoot)
		if err != nil {
			return
		}
		prefix := last
		if strings.HasPrefix(prefix, "-") {
			prefix = ""
		}
		seen := map[string]bool{}
		var items [][2]string
		for _, m := range managed {
			desc := fmt.Sprintf("%s/%s", emptyAs(m.Provider, "managed"), emptyAs(m.ReleaseTag, "-"))
			if m.IsCurrent {
				desc += " (current)"
			}
			for _, id := range []string{m.DetectID, m.InstallationID} {
				if id != "" && !seen[id] {
					seen[id] = true
					items = append(items, [2]string{id, desc})
				}
			}
		}
		printCompletionItems(cmd, prefix, items)
		return
	}
	urfave.DefaultCompleteWithFlags(ctx, cmd)
}
