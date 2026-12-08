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
		Name:  "uninstall",
		Usage: "remove one managed installation (defaults to current or sole install; dry-run by default)",
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "root", Usage: "installation root under <data-root>/apps"},
			&urfave.StringFlag{Name: "release", Usage: "release JSON used to locate the install directory"},
			&urfave.StringFlag{Name: "provider", Usage: "provider id (with --release-tag)"},
			&urfave.StringFlag{Name: "release-tag", Usage: "release tag (with --provider)"},
			&urfave.StringFlag{Name: "installation-id", Usage: "installation_id reported by detect/install"},
			&urfave.BoolFlag{Name: "current", Usage: "uninstall the active current installation"},
			&urfave.BoolFlag{Name: "unset-env", Usage: "also unset managed PATH, variables and shims"},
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
			}

			var data model.UninstallData
			var envCleared bool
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
				})
				if err != nil {
					return err
				}
				data = res.Uninstall
				envCleared = res.Env.Applied
			} else {
				var err error
				data, err = app.Uninstall(req)
				if err != nil {
					return err
				}
			}
			if data.DryRun {
				human := "dry-run (use --apply to delete)\nroot: " + data.RootDir + "\n"
				if cmd.Bool("unset-env") {
					human += "env: will also unset managed entries (--unset-env)\n"
				} else {
					human += "tip: pass --unset-env (or run `one-key-uninstall-ffmpeg`) to also clean PATH/env\n"
				}
				return writeResult(cmd, "uninstall", data, human)
			}
			human := fmt.Sprintf("quarantined %s (rollback: journal rollback --journal %s --apply)\n", data.RootDir, data.JournalID)
			if envCleared {
				human += "env: unset managed PATH/variables/shims\n"
			}
			return writeResult(cmd, "uninstall", data, human)
		},
	}
}
